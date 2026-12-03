package serve

import (
	"testing"

	"reasonix/internal/base/testenv"
)

// Two conversations in one folder are two sessions, not two sets of project
// servers: the folder's MCP servers run once, and a second folder keeps its
// own — a project server must never answer in another project.
func TestProjectServersAreOneHostPerRoot(t *testing.T) {
	identity, project := newMCPStub(t), newMCPStub(t)
	writeIdentityPluginConfig(t, identity.URL, project.URL)

	h := NewHub(HubOptions{})
	defer h.Shutdown()

	root := testenv.TempDir(t)
	if _, err := h.Open(t.Context(), OpenRequest{Root: root}); err != nil {
		t.Fatalf("open first: %v", err)
	}
	if _, err := h.Open(t.Context(), OpenRequest{Root: root}); err != nil {
		t.Fatalf("open second: %v", err)
	}
	if got := project.connects.Load(); got != 1 {
		t.Fatalf("two sessions in one folder started %d project servers, want 1", got)
	}

	if _, err := h.Open(t.Context(), OpenRequest{Root: testenv.TempDir(t)}); err != nil {
		t.Fatalf("open another folder: %v", err)
	}
	if got := project.connects.Load(); got != 2 {
		t.Fatalf("a second folder started %d project servers in total, want 2 (its own)", got)
	}
	if got := identity.connects.Load(); got != 1 {
		t.Fatalf("the daemon's identity started %d times, want 1", got)
	}
}

// A folder's project host belongs to the panes open on it. The last one
// closing retires the servers; while one pane remains, the next session in
// that folder reuses them.
func TestClosingTheLastRuntimeOfARootClosesItsProjectHost(t *testing.T) {
	identity, project := newMCPStub(t), newMCPStub(t)
	writeIdentityPluginConfig(t, identity.URL, project.URL)

	h := NewHub(HubOptions{})
	defer h.Shutdown()

	root := testenv.TempDir(t)
	first, err := h.Open(t.Context(), OpenRequest{Root: root})
	if err != nil {
		t.Fatalf("open first: %v", err)
	}
	second, err := h.Open(t.Context(), OpenRequest{Root: root})
	if err != nil {
		t.Fatalf("open second: %v", err)
	}
	if got := project.connects.Load(); got != 1 {
		t.Fatalf("project handshakes = %d, want 1", got)
	}

	if err := h.Close(first.ID); err != nil {
		t.Fatalf("close first: %v", err)
	}
	third, err := h.Open(t.Context(), OpenRequest{Root: root})
	if err != nil {
		t.Fatalf("open third: %v", err)
	}
	if got := project.connects.Load(); got != 1 {
		t.Fatalf("a session opened while another was running restarted the project servers: %d handshakes", got)
	}

	if err := h.Close(second.ID); err != nil {
		t.Fatalf("close second: %v", err)
	}
	if err := h.Close(third.ID); err != nil {
		t.Fatalf("close third: %v", err)
	}
	if _, err := h.Open(t.Context(), OpenRequest{Root: root}); err != nil {
		t.Fatalf("open after the folder emptied: %v", err)
	}
	if got := project.connects.Load(); got != 2 {
		t.Fatalf("the folder's project host did not close with its last runtime: %d handshakes, want 2", got)
	}
	if got := identity.connects.Load(); got != 1 {
		t.Fatalf("closing a folder took the daemon's identity down: %d handshakes", got)
	}
}
