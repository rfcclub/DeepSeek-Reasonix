package serve

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"reasonix/internal/contract/config"
	"reasonix/internal/session/control"
)

func healthHub(t *testing.T, mode string) (*Hub, *Runtime) {
	t.Helper()
	hub := NewHub(HubOptions{Serve: config.ServeConfig{AuthMode: mode, Token: "test-token"}})
	t.Cleanup(hub.Shutdown)
	bc := NewBroadcaster()
	rt, err := hub.Adopt(New(control.New(control.Options{Sink: bc}), bc, config.ServeConfig{}), bc)
	if err != nil {
		t.Fatal(err)
	}
	return hub, rt
}

// The resident agent's turn cannot read the token file, so a loopback
// self-check has to answer without one — otherwise nothing on this machine can
// ask whether the kernel is alive.
func TestHealthzAnswersLoopbackWithoutToken(t *testing.T) {
	hub, rt := healthHub(t, "token")
	req := httptest.NewRequest(http.MethodGet, healthPath, nil)
	req.RemoteAddr = "127.0.0.1:54321"
	req.Host = "127.0.0.1:8787"
	rec := httptest.NewRecorder()
	hub.Handler().ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("%s = %d %s, want 200", healthPath, rec.Code, rec.Body.String())
	}
	var view healthView
	if err := json.NewDecoder(rec.Body).Decode(&view); err != nil {
		t.Fatal(err)
	}
	if !view.OK || view.PID <= 0 {
		t.Fatalf("health view = %+v, want ok with a pid", view)
	}
	if len(view.Runtimes) != 1 || view.Runtimes[0].ID != rt.ID {
		t.Fatalf("health runtimes = %+v, want just %q", view.Runtimes, rt.ID)
	}
}

// The bypass must not become a public read: a caller off the machine keeps
// needing the token, and X-Forwarded-For must not talk us into loopback.
func TestHealthzRefusesRemoteCaller(t *testing.T) {
	hub, _ := healthHub(t, "token")
	for _, c := range []struct {
		name       string
		remoteAddr string
		xff        string
	}{
		{"remote peer", "192.0.2.42:12345", ""},
		{"forwarded loopback", "192.0.2.42:12345", "127.0.0.1"},
	} {
		req := httptest.NewRequest(http.MethodGet, healthPath, nil)
		req.RemoteAddr = c.remoteAddr
		req.Host = "127.0.0.1:8787"
		if c.xff != "" {
			req.Header.Set("X-Forwarded-For", c.xff)
		}
		rec := httptest.NewRecorder()
		hub.Handler().ServeHTTP(rec, req)
		if rec.Code == http.StatusOK {
			t.Errorf("%s: %s answered 200, want a refusal", c.name, healthPath)
		}
	}
}

// A rebound page reaches the listener over loopback but carries a foreign Host;
// it must not read the self-check either.
func TestHealthzCallerRequiresLoopbackHost(t *testing.T) {
	req := httptest.NewRequest(http.MethodGet, healthPath, nil)
	req.RemoteAddr = "127.0.0.1:54321"
	req.Host = "rebind.attacker.example:8787"
	if healthCallerAllowed(req) {
		t.Fatal("a foreign Host on a loopback peer was allowed")
	}
	req.Host = "[::1]:8787"
	if !healthCallerAllowed(req) {
		t.Fatal("IPv6 loopback was refused")
	}
}
