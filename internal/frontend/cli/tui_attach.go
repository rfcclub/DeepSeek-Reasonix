package cli

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"os"
	"strings"

	"golang.org/x/term"

	"reasonix/internal/base/i18n"
	"reasonix/internal/contract/config"
	"reasonix/internal/frontend/serve"
	"reasonix/internal/frontend/termrender"
	"reasonix/internal/frontend/tui"
)

// attachTokenEnv names the serve token when --token-file is not given.
const attachTokenEnv = "REASONIX_ATTACH_TOKEN"

// attachLocalOnlyFlags shape a kernel this process would build; an attached
// TUI drives a kernel the hub already built, so they cannot apply.
var attachLocalOnlyFlags = []string{
	"model", "preset", "agent-composition", "profile", "continue", "resume", "copy",
	"effort", "permission-mode", "yolo", "dangerously-skip-permissions", "max-steps",
	"add-dir", "allowed-tools", "allowedTools",
}

// attachConflict names the first local-kernel flag given together with --attach.
func (f *tuiFlags) attachConflict() error {
	for _, name := range attachLocalOnlyFlags {
		if fl := f.fs.Lookup(name); fl != nil && fl.Changed {
			return fmt.Errorf("--%s cannot be combined with --attach: the attached runtime already has its own setting", name)
		}
	}
	return nil
}

// parseAttachURL accepts https anywhere and plain http only on loopback, so a
// token is never sent in clear text across a network.
func parseAttachURL(raw string) (string, error) {
	u, err := url.Parse(strings.TrimSpace(raw))
	if err != nil || u.Host == "" {
		return "", fmt.Errorf("--attach needs a URL such as http://127.0.0.1:8787, got %q", raw)
	}
	switch u.Scheme {
	case "https":
	case "http":
		if !loopbackHost(u.Hostname()) {
			return "", fmt.Errorf("--attach over plain http is only allowed to this machine; use https for %s", u.Host)
		}
	default:
		return "", fmt.Errorf("--attach needs an http or https URL, got %q", raw)
	}
	return strings.TrimRight(u.String(), "/"), nil
}

func loopbackHost(host string) bool {
	if strings.EqualFold(host, "localhost") {
		return true
	}
	ip := net.ParseIP(host)
	return ip != nil && ip.IsLoopback()
}

// readAttachToken reads the serve token from tokenFile, or from the
// environment when no file is named. A named file that is missing or empty is
// an error rather than a fallback, so a typo cannot pick up another token.
func readAttachToken(tokenFile string, getenv func(string) string) (string, error) {
	if tokenFile != "" {
		data, err := os.ReadFile(tokenFile)
		if err != nil {
			return "", fmt.Errorf("--token-file: %w", err)
		}
		if token := strings.TrimSpace(string(data)); token != "" {
			return token, nil
		}
		return "", fmt.Errorf("--token-file %s is empty", tokenFile)
	}
	if token := strings.TrimSpace(getenv(attachTokenEnv)); token != "" {
		return token, nil
	}
	return "", fmt.Errorf("--attach needs the serve token: pass --token-file or set %s", attachTokenEnv)
}

// pickAttachRuntime chooses the runtime to drive: the named one, else the one
// serving this workspace, else the only one open.
func pickAttachRuntime(list []serve.RuntimeView, want, root string) (serve.RuntimeView, error) {
	if want != "" {
		for _, rt := range list {
			if rt.ID == want {
				return rt, nil
			}
		}
		return serve.RuntimeView{}, fmt.Errorf("no runtime %q is open on the server%s", want, describeRuntimes(list))
	}
	if root != "" {
		for _, rt := range list {
			if rt.Root == root {
				return rt, nil
			}
		}
	}
	switch len(list) {
	case 0:
		return serve.RuntimeView{}, errors.New("the server has no runtime open")
	case 1:
		return list[0], nil
	}
	return serve.RuntimeView{}, fmt.Errorf("several runtimes are open; pick one with --runtime%s", describeRuntimes(list))
}

func describeRuntimes(list []serve.RuntimeView) string {
	var b strings.Builder
	for _, rt := range list {
		fmt.Fprintf(&b, "\n  %s  %s", rt.ID, rt.Root)
	}
	return b.String()
}

// bearerTransport adds the serve token to every request, the event stream included.
type bearerTransport struct {
	token string
	next  http.RoundTripper
}

func (t bearerTransport) RoundTrip(r *http.Request) (*http.Response, error) {
	r = r.Clone(r.Context())
	r.Header.Set("Authorization", "Bearer "+t.token)
	return t.next.RoundTrip(r)
}

func newAttachHTTPClient(token string) *http.Client {
	return &http.Client{Transport: bearerTransport{token: token, next: http.DefaultTransport}}
}

// attachHTTPError is a refusal from the server, kept apart from transport errors.
type attachHTTPError struct {
	Status int
	Body   string
}

func (e *attachHTTPError) Error() string {
	return fmt.Sprintf("server answered %d: %s", e.Status, e.Body)
}

func fetchAttachRuntimes(ctx context.Context, client *http.Client, base string) ([]serve.RuntimeView, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, base+"/runtimes", nil)
	if err != nil {
		return nil, err
	}
	resp, err := client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		body, _ := io.ReadAll(io.LimitReader(resp.Body, 512))
		return nil, &attachHTTPError{Status: resp.StatusCode, Body: strings.TrimSpace(string(body))}
	}
	var list []serve.RuntimeView
	if err := json.NewDecoder(resp.Body).Decode(&list); err != nil {
		return nil, fmt.Errorf("reading the runtime list: %w", err)
	}
	return list, nil
}

// attachRuntimeBase is the route prefix the TUI client drives for rt.
func attachRuntimeBase(server string, rt serve.RuntimeView) string {
	path := rt.Base
	if path == "" {
		path = "/rt/" + url.PathEscape(rt.ID)
	}
	return server + "/" + strings.TrimLeft(path, "/")
}

// runTUIAttach drives an existing runtime of a serve hub. Quitting detaches:
// the runtime, its inbox and anything it is running keep going on the server.
func runTUIAttach(f *tuiFlags, version string) int {
	fail := func(err error) int {
		fmt.Fprintln(os.Stderr, i18n.M.ErrorPrefix, err)
		return 1
	}
	if err := f.attachConflict(); err != nil {
		return tuiUsageError(err)
	}
	if !term.IsTerminal(int(os.Stdin.Fd())) || !term.IsTerminal(int(os.Stdout.Fd())) {
		return fail(errors.New("reasonix tui --attach needs an interactive terminal"))
	}
	server, err := parseAttachURL(*f.attach)
	if err != nil {
		return tuiUsageError(err)
	}
	token, err := readAttachToken(*f.tokenFile, os.Getenv)
	if err != nil {
		return fail(err)
	}
	if rc := chdirTo(*f.dir); rc != 0 {
		return rc
	}
	root, _ := workspaceRootForDir(*f.dir)
	client := newAttachHTTPClient(token)
	ctx := context.Background()
	list, err := fetchAttachRuntimes(ctx, client, server)
	if err != nil {
		return fail(fmt.Errorf("listing runtimes on %s: %w", server, err))
	}
	rt, err := pickAttachRuntime(list, strings.TrimSpace(*f.runtime), root)
	if err != nil {
		return fail(err)
	}
	termrender.ConfigureThemeFromConfigForTTYOutput()
	restoreLog := routeLogsAwayFromTerminal()
	defer restoreLog()
	cfg, _ := config.Load()
	err = tui.Run(ctx, tui.Options{
		Client:        &tui.Client{HTTP: client, Base: attachRuntimeBase(server, rt)},
		Version:       version,
		Prompt:        strings.Join(f.fs.Args(), " "),
		Restore:       true,
		Inline:        *f.inline,
		HideTurnUsage: cfg != nil && !cfg.UI.ShowTurnUsage,
		ShowReceipt:   cfg != nil && cfg.UI.ShowReceipt,
		AutoSubmit:    cfg != nil && cfg.AutoSubmit,
		CommandMode:   cfg != nil && cfg.UICommandMode(),
		QuitCommands:  builtinSlashNames("/quit"),
		Statusline:    statuslineRunner(cfg),
	})
	if err != nil {
		return fail(err)
	}
	return 0
}
