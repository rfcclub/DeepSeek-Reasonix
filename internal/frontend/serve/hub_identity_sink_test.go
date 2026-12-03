package serve

import (
	"strings"
	"testing"
	"time"

	"reasonix/internal/base/testenv"
	"reasonix/internal/ext/plugin"
)

// A notice from a daemon-level server is not any one pane's news: the mesh,
// the poller and the memory store outlive every conversation, so what they say
// belongs on every open pane. The case this pins: one shared host with a single
// sink showed the notice in whichever pane built last, and nowhere else.
func TestIdentityNoticeReachesEveryLivePane(t *testing.T) {
	identity, project := newMCPStub(t), newMCPStub(t)
	writeIdentityPluginConfig(t, identity.URL, project.URL)

	h := NewHub(HubOptions{})
	defer h.Shutdown()

	first, err := h.Open(t.Context(), OpenRequest{Root: testenv.TempDir(t)})
	if err != nil {
		t.Fatalf("open first: %v", err)
	}
	second, err := h.Open(t.Context(), OpenRequest{Root: testenv.TempDir(t)})
	if err != nil {
		t.Fatalf("open second: %v", err)
	}

	firstCh, cancelFirst := first.Events.Subscribe()
	defer cancelFirst()
	secondCh, cancelSecond := second.Events.Subscribe()
	defer cancelSecond()

	// A real announcement from the daemon's host, made with both panes live:
	// the server it names is one of the daemon's, not either conversation's.
	h.IdentityHost().RecordLaunchApprovalRequired(plugin.Spec{Name: "mesh", Type: "http"})

	waitForStatusNotice(t, "the first pane", firstCh)
	waitForStatusNotice(t, "the second pane", secondCh)
}

func waitForStatusNotice(t *testing.T, what string, ch <-chan Frame) {
	t.Helper()
	deadline := time.After(10 * time.Second)
	for {
		select {
		case f, ok := <-ch:
			if !ok {
				t.Fatalf("%s: the stream closed before the daemon's notice", what)
			}
			if strings.Contains(string(f.Data), "awaiting approval") {
				return
			}
		case <-deadline:
			t.Fatalf("%s never received the daemon's notice", what)
		}
	}
}
