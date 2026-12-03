package serve

import (
	"net/http"
	"strings"

	"reasonix/internal/session/control"
)

// projectInboxHeader is the studio/phone way to name a project; the body's
// `project` field and a leading `@name` on the input say the same thing. Three
// spellings because three senders exist and none should have to change: a
// Telegram bridge can prefix text, a mesh envelope carries a field, and a
// client can set a header.
const projectInboxHeader = "X-Reasonix-Project"

// hubInboxEnqueue is POST /inbox/items on the hub itself. An unprefixed client
// reaching a multi-project daemon is otherwise answered by whichever runtime
// happens to be first, which is how every message lands on the home project
// regardless of who it was for.
//
// A named project is resolved against the same list dispatch uses — the
// user's remembered projects and the open panes — so a Telegram sender cannot
// name a folder that is merely writable and have the daemon open it.
func (h *Hub) hubInboxEnqueue(w http.ResponseWriter, r *http.Request) {
	body, req, ok := readInboxEnvelope(w, r)
	if !ok {
		return
	}
	rt, req, ok := h.routeInbox(w, r, body, req)
	if !ok {
		return
	}
	h.openProjectInbox(w, rt, req)
}

// routeInbox picks the runtime the envelope names, defaulting to the home one.
// It reports false when it has already answered the request with a refusal.
func (h *Hub) routeInbox(w http.ResponseWriter, r *http.Request, body inboxBody, req control.InboxRequest) (*Runtime, control.InboxRequest, bool) {
	name := strings.TrimSpace(body.Project)
	if name == "" {
		name = strings.TrimSpace(r.Header.Get(projectInboxHeader))
	}
	// A leading @name on the input names the project the same way, which is what
	// a Telegram sender uses without touching the envelope at all.
	if name == "" {
		req.Raw, req.Submit, name = stripProjectPrefix(req.Raw, req.Submit)
	}
	if name == "" {
		rt := h.homeRuntime()
		if rt == nil {
			refuse(w, http.StatusServiceUnavailable, "hub.no_runtime_open", "no runtime is open", nil)
			return nil, req, false
		}
		return rt, req, true
	}
	root, err := resolveDispatchProject(name, h.inboxProjects())
	if err != nil {
		refuse(w, http.StatusNotFound, "inbox.unknown_project", err.Error(), map[string]any{"project": name})
		return nil, req, false
	}
	rt := h.runtimeForRoot(root)
	if rt == nil {
		var openErr error
		if rt, openErr = h.Open(r.Context(), OpenRequest{Root: root}); openErr != nil {
			writeErr(w, http.StatusInternalServerError, openErr)
			return nil, req, false
		}
	}
	return rt, req, true
}

// openProjectInbox queues the input on rt, taking that pane's session write
// lease first — the same contract the runtime route keeps for itself.
func (h *Hub) openProjectInbox(w http.ResponseWriter, rt *Runtime, req control.InboxRequest) {
	if !rt.Local() {
		refuse(w, http.StatusNotFound, codeDeviceHostOnly, "a paired device cannot use this", nil)
		return
	}
	srv := rt.Server
	srv.bindMu.Lock()
	defer srv.bindMu.Unlock()
	srv.acceptInbox(w, req)
}

// inboxProjects is the set a name may resolve to: the user's projects and the
// open panes, with each folder appearing once. knownRoots repeats a folder that
// is both remembered and open, and a repeated folder would make the name
// ambiguous with itself.
func (h *Hub) inboxProjects() []string {
	seen := map[string]bool{}
	out := make([]string, 0, len(h.order)+8)
	for _, dir := range h.knownRoots() {
		key := projectIdentity(dir)
		if key == "" || seen[key] {
			continue
		}
		seen[key] = true
		out = append(out, dir)
	}
	return out
}

// homeRuntime is the first local pane the daemon opened, which is the one the
// daemon's own conversation runs in.
func (h *Hub) homeRuntime() *Runtime {
	for _, rt := range h.localRuntimes() {
		return rt
	}
	return nil
}

// runtimeForRoot returns the local pane already serving root, if any.
func (h *Hub) runtimeForRoot(root string) *Runtime {
	for _, rt := range h.localRuntimes() {
		if sameFolder(rt.Server.Controller().WorkspaceRoot(), root) {
			return rt
		}
	}
	return nil
}

// stripProjectPrefix takes a leading "@name " off the input. Both spellings are
// rewritten so the model never reads the addressing, and the chips' submit text
// stays what the person actually said.
func stripProjectPrefix(raw, submit string) (string, string, string) {
	name, rest, ok := cutProjectPrefix(raw)
	if !ok {
		return raw, submit, ""
	}
	if sName, sRest, sOK := cutProjectPrefix(submit); sOK && strings.EqualFold(sName, name) {
		submit = sRest
	}
	return rest, submit, name
}

func cutProjectPrefix(text string) (name, rest string, ok bool) {
	trimmed := strings.TrimLeft(text, " \t")
	if !strings.HasPrefix(trimmed, "@") {
		return "", "", false
	}
	body := trimmed[1:]
	end := strings.IndexAny(body, " \t\n")
	if end <= 0 {
		return "", "", false
	}
	return body[:end], strings.TrimLeft(body[end:], " \t"), true
}
