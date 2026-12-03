package serve

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"sync/atomic"
	"testing"
	"time"

	"reasonix/internal/base/testenv"
	"reasonix/internal/contract/config"
	"reasonix/internal/ext/plugin"
)

// mcpStub is the smallest Streamable-HTTP MCP server a runtime can assemble
// against: one initialize, one tools/list, no state. `connects` counts the
// handshakes it served, which is how a test says "one process, not two".
type mcpStub struct {
	*httptest.Server
	connects atomic.Int64
}

func newMCPStub(t *testing.T) *mcpStub {
	t.Helper()
	s := &mcpStub{}
	s.Server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var req struct {
			ID     *int   `json:"id"`
			Method string `json:"method"`
		}
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			http.Error(w, "bad body", http.StatusBadRequest)
			return
		}
		if req.ID == nil {
			w.WriteHeader(http.StatusAccepted)
			return
		}
		var result any
		switch req.Method {
		case "initialize":
			s.connects.Add(1)
			w.Header().Set("Mcp-Session-Id", "stub")
			result = map[string]any{"protocolVersion": "2025-11-25", "serverInfo": map[string]any{"name": "stub", "version": "0"}}
		case "tools/list":
			result = map[string]any{"tools": []map[string]any{{
				"name": "ping", "description": "Ping.", "inputSchema": map[string]any{"type": "object"},
			}}}
		default:
			result = map[string]any{}
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{"jsonrpc": "2.0", "id": *req.ID, "result": result})
	}))
	t.Cleanup(s.Close)
	return s
}

// writeIdentityPluginConfig gives the hub a user config with one daemon-level
// server and one project-level server, both on demand, plus a provider it can
// assemble against.
func writeIdentityPluginConfig(t *testing.T, identityURL, projectURL string) {
	t.Helper()
	t.Setenv("REASONIX_HOME", testenv.TempDir(t))
	closeSharedCatalogsOnCleanup(t)
	path := config.UserConfigPath()
	if path == "" {
		t.Fatal("user config path is empty")
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	body := fmt.Sprintf(`default_model = "default/shared-chat"

[[providers]]
name = "default"
kind = "openai"
base_url = "http://127.0.0.1:1/v1"
models = ["shared-chat"]
default = "shared-chat"

[[plugins]]
name = "mesh"
type = "http"
url = %q
scope = "identity"
load = "always"

[[plugins]]
name = "garden"
type = "http"
url = %q
load = "always"
`, identityURL, projectURL)
	if err := os.WriteFile(path, []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
}

// A daemon-level server is one process for the whole daemon. Two runtimes on
// different folders must share the host that owns it, and closing one runtime
// must not take the daemon's identity down with it.
func TestOneIdentityPluginHostOutlivesEveryRuntime(t *testing.T) {
	identity, project := newMCPStub(t), newMCPStub(t)
	writeIdentityPluginConfig(t, identity.URL, project.URL)

	h := NewHub(HubOptions{})
	defer h.Shutdown()
	if h.IdentityHost() == nil {
		t.Fatal("the hub owns no identity host")
	}

	first, err := h.Open(t.Context(), OpenRequest{Root: testenv.TempDir(t)})
	if err != nil {
		t.Fatalf("open first: %v", err)
	}
	if got := identity.connects.Load(); got != 1 {
		t.Fatalf("identity server handshakes after one runtime = %d, want 1", got)
	}
	second, err := h.Open(t.Context(), OpenRequest{Root: testenv.TempDir(t)})
	if err != nil {
		t.Fatalf("open second: %v", err)
	}
	if got := identity.connects.Load(); got != 1 {
		t.Fatalf("a second runtime started its own identity server: %d handshakes", got)
	}

	if err := h.Close(first.ID); err != nil {
		t.Fatalf("close first: %v", err)
	}
	if names := h.IdentityHost().ServerNames(); len(names) != 1 || names[0] != "mesh" {
		t.Fatalf("after closing a runtime the identity host holds %v, want [mesh]", names)
	}
	if project.connects.Load() == 0 {
		t.Fatal("the project server never started; the fixture proves nothing")
	}
	if names := h.IdentityHost().ServerNames(); len(names) != 1 {
		t.Fatalf("a project server reached the daemon host: %v", names)
	}

	if err := h.Close(second.ID); err != nil {
		t.Fatalf("close second: %v", err)
	}
	if h.IdentityHost() == nil || len(h.IdentityHost().ServerNames()) != 1 {
		t.Fatal("closing every runtime closed the daemon's identity")
	}
}

// Shutdown is the daemon going away, so it takes the identity host with it.
func TestShutdownClosesTheIdentityHost(t *testing.T) {
	identity, project := newMCPStub(t), newMCPStub(t)
	writeIdentityPluginConfig(t, identity.URL, project.URL)
	h := NewHub(HubOptions{})
	host := h.IdentityHost()
	if host == nil {
		t.Fatal("the hub owns no identity host")
	}
	if _, err := h.Open(t.Context(), OpenRequest{Root: testenv.TempDir(t)}); err != nil {
		t.Fatalf("open: %v", err)
	}
	h.Shutdown()
	if _, err := host.ToolsForSpec(t.Context(), plugin.Spec{Name: "mesh"}); err == nil {
		t.Fatal("the identity host still serves tools after shutdown")
	}
}

// SC-6: a daemon that restarted with no session open still answers. The
// servers are up before any runtime exists, and the runtime that opens later
// adopts those processes instead of starting its own.
func TestIdentityServersRunBeforeAnySessionOpens(t *testing.T) {
	identity, project := newMCPStub(t), newMCPStub(t)
	writeIdentityPluginConfig(t, identity.URL, project.URL)

	h := NewHub(HubOptions{})
	defer h.Shutdown()
	h.PrewarmIdentity(t.Context(), IdentitySpecsFor(config.ReasonixHomeDir()))

	waitFor(t, "the identity server to start with the daemon", func() bool {
		names := h.IdentityHost().ServerNames()
		return len(names) == 1 && names[0] == "mesh"
	})
	if got := identity.connects.Load(); got != 1 {
		t.Fatalf("identity handshakes at prewarm = %d, want 1", got)
	}
	if got := project.connects.Load(); got != 0 {
		t.Fatalf("prewarm started the project server too: %d handshakes", got)
	}

	if _, err := h.Open(t.Context(), OpenRequest{Root: testenv.TempDir(t)}); err != nil {
		t.Fatalf("open: %v", err)
	}
	if got := identity.connects.Load(); got != 1 {
		t.Fatalf("the first runtime started a second identity process: %d handshakes", got)
	}
}

func waitFor(t *testing.T, what string, done func() bool) {
	t.Helper()
	deadline := time.Now().Add(10 * time.Second)
	for time.Now().Before(deadline) {
		if done() {
			return
		}
		time.Sleep(20 * time.Millisecond)
	}
	t.Fatalf("timed out waiting for %s", what)
}
