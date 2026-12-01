package serve

import (
	"testing"
	"time"

	"reasonix/internal/contract/config"
)

// A project runtime nobody is watching is memory the daemon does not need to
// hold: a workspace, an LSP manager, MCP child processes and a full tool
// registry. The home runtime is the daemon's own conversation and never closes
// on a timer.
func TestIdleCloseRetiresProjectRuntimesAndLeavesHomeAlone(t *testing.T) {
	t.Setenv("REASONIX_HOME", t.TempDir())
	closeSharedCatalogsOnCleanup(t)
	writeLocalProviderConfig(t)

	h := NewHub(HubOptions{})
	defer h.Shutdown()
	home := hubRuntime(t, h, t.TempDir())
	project := hubRuntime(t, h, t.TempDir())

	// Everything is idle, so one sweep past the threshold retires the project
	// pane and keeps the home one. The threshold is a parameter here so the
	// test does not wait thirty minutes for it.
	h.closeIdleRuntimes(time.Nanosecond, time.Now().Add(time.Hour))

	if h.Get(project.ID) != nil {
		t.Fatal("an idle project runtime was kept")
	}
	if h.Get(home.ID) == nil {
		t.Fatal("the home runtime was closed; it is the daemon's own conversation")
	}
}

// A pane someone is watching is not stale however long it has been quiet.
func TestIdleCloseKeepsAWatchedRuntime(t *testing.T) {
	t.Setenv("REASONIX_HOME", t.TempDir())
	closeSharedCatalogsOnCleanup(t)
	writeLocalProviderConfig(t)

	h := NewHub(HubOptions{})
	defer h.Shutdown()
	home := hubRuntime(t, h, t.TempDir())
	watched := hubRuntime(t, h, t.TempDir())

	// A viewer is a browser tab or a phone: someone is looking.
	watched.Server.noteViewer(1)
	defer watched.Server.noteViewer(-1)

	h.closeIdleRuntimes(time.Nanosecond, time.Now().Add(time.Hour))

	if h.Get(watched.ID) == nil {
		t.Fatal("a runtime with a live viewer was closed")
	}
	if h.Get(home.ID) == nil {
		t.Fatal("the home runtime was closed")
	}
}

// The idle test itself is the clock, and nothing else: a pane the sweep has not
// seen is not stale, and a pane touched inside the window is not stale either.
// The other exemptions (a viewer, work in flight, queued input) each have their
// own test above or in the controller's suite.
func TestIdleIsTheClockAndNothingElse(t *testing.T) {
	t.Setenv("REASONIX_HOME", t.TempDir())
	closeSharedCatalogsOnCleanup(t)
	writeLocalProviderConfig(t)

	h := NewHub(HubOptions{})
	defer h.Shutdown()
	rt := hubRuntime(t, h, t.TempDir())

	// Opening a pane stamps the clock, so a fresh pane is never stale — the
	// sweep must not retire a runtime a moment after somebody asked for it.
	if rt.idle(time.Hour, time.Now()) {
		t.Fatal("a pane that just opened was called idle")
	}
	if !rt.idle(time.Nanosecond, time.Now().Add(time.Hour)) {
		t.Fatal("a pane a hour past its last activity was not called idle")
	}
	if !rt.idle(time.Minute, rt.lastActivity().Add(2*time.Minute)) {
		t.Fatal("a pane two minutes past a one-minute threshold was not called idle")
	}
}

// The threshold comes from config, and zero — the default — means the daemon
// never closes anything on a timer. A user who never asked for this must not
// have panes vanish under them.
func TestIdleCloseIsOffUnlessConfigured(t *testing.T) {
	if got := config.Default().Serve.IdleCloseMinutes(); got != 0 {
		t.Fatalf("default idle close = %d minutes, want 0 (off)", got)
	}
	cfg := &config.Config{Serve: config.ServeConfig{IdleClose: 30}}
	if got := cfg.Serve.IdleCloseMinutes(); got != 30 {
		t.Fatalf("IdleCloseMinutes() = %d, want 30", got)
	}
	// A negative value is a typo, not an instruction to close everything at once.
	cfg.Serve.IdleClose = -5
	if got := cfg.Serve.IdleCloseMinutes(); got != 0 {
		t.Fatalf("negative idle close = %d, want 0", got)
	}
	if got := (config.ServeConfig{}).IdleCloseMinutes(); got != 0 {
		t.Fatalf("unset idle close = %d, want 0", got)
	}
	// Zero also means the sweep is not even started.
	h := NewHub(HubOptions{})
	defer h.Shutdown()
	h.StartIdleSweep(t.Context())
}
