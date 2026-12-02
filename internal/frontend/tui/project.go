package tui

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"

	tea "charm.land/bubbletea/v2"

	"reasonix/internal/base/i18n"
)

// projectView is one row of the hub's runtime list: the id a client drives and
// the folder the runtime serves.
type projectView struct {
	ID   string `json:"id"`
	Root string `json:"root"`
}

// hubOrigin is the serve origin behind this window's runtime. The hub's own
// routes (GET/POST /runtimes) sit at the origin, while everything this window
// drives sits under /rt/<id>, so the prefix has to come off.
func hubOrigin(base string) (string, error) {
	i := strings.LastIndex(base, "/rt/")
	if i < 0 {
		return "", errors.New("this window is not attached to a serve hub")
	}
	return strings.TrimRight(base[:i], "/"), nil
}

// hubDo sends one request to a route the hub owns, on the client's own
// transport so the serve token and any origin policy apply unchanged.
func (c *Client) hubDo(ctx context.Context, method, path string, body, out any) error {
	origin, err := hubOrigin(c.Base)
	if err != nil {
		return err
	}
	var rd io.Reader
	if body != nil {
		raw, err := json.Marshal(body)
		if err != nil {
			return err
		}
		rd = strings.NewReader(string(raw))
	}
	req, err := http.NewRequestWithContext(ctx, method, origin+path, rd)
	if err != nil {
		return err
	}
	if rd != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	resp, err := c.HTTP.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode >= 300 {
		return decodeRefusal(resp)
	}
	if out == nil {
		_, _ = io.Copy(io.Discard, resp.Body)
		return nil
	}
	return json.NewDecoder(resp.Body).Decode(out)
}

// Projects lists the runtimes the hub has open.
func (c *Client) Projects(ctx context.Context) ([]projectView, error) {
	var list []projectView
	if err := c.hubDo(ctx, http.MethodGet, "/runtimes", nil, &list); err != nil {
		return nil, err
	}
	return list, nil
}

// OpenProject asks the hub to open a runtime for root, or to focus the one it
// already has for it. The root of this window's own runtime never changes.
func (c *Client) OpenProject(ctx context.Context, root string) (projectView, error) {
	var rt projectView
	if err := c.hubDo(ctx, http.MethodPost, "/runtimes", map[string]string{"root": root}, &rt); err != nil {
		return projectView{}, err
	}
	if strings.TrimSpace(rt.ID) == "" {
		return projectView{}, fmt.Errorf("the hub opened a runtime for %s without an id", root)
	}
	return rt, nil
}

// projectRootArg expands the one shell shorthand a folder argument carries
// here. Everything else is passed through as typed.
func projectRootArg(arg string) (string, error) {
	raw := strings.TrimSpace(arg)
	if raw == "" {
		return "", nil
	}
	if raw == "~" || strings.HasPrefix(raw, "~/") {
		home, err := os.UserHomeDir()
		if err != nil {
			return "", err
		}
		if raw == "~" {
			return home, nil
		}
		return filepath.Join(home, raw[2:]), nil
	}
	return raw, nil
}

// projectCommand answers /project: open or focus the runtime for a folder, or
// list the projects that are open. It is the window's own command: the hub is
// asked, and this conversation keeps its own project.
func projectCommand(ctx context.Context, c *Client, arg string) tea.Msg {
	root, err := projectRootArg(arg)
	if err != nil {
		return slashDoneMsg{level: "warn", text: err.Error()}
	}
	if root == "" {
		list, err := c.Projects(ctx)
		if err != nil {
			return slashDoneMsg{level: "warn", text: fmt.Sprintf(i18n.M.ProjectListFailedFmt, err.Error())}
		}
		if len(list) == 0 {
			return slashDoneMsg{level: "info", text: i18n.M.ProjectNone}
		}
		var b strings.Builder
		b.WriteString(i18n.M.ProjectListHeader)
		for _, rt := range list {
			fmt.Fprintf(&b, "\n  %s  %s", rt.ID, rt.Root)
		}
		return slashDoneMsg{level: "info", text: b.String()}
	}
	rt, err := c.OpenProject(ctx, root)
	if err != nil {
		return slashDoneMsg{level: "warn", text: fmt.Sprintf(i18n.M.ProjectOpenFailedFmt, root, err.Error())}
	}
	return slashDoneMsg{level: "info", text: fmt.Sprintf(i18n.M.ProjectOpenedFmt, rt.Root, rt.ID)}
}
