package remotecloud

import (
	"context"
	"errors"
	"net"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/gorilla/websocket"

	"reasonix/internal/platform/account"
	"reasonix/internal/platform/endpoint"
)

type refuseDial struct{ t *testing.T }

func (r refuseDial) RoundTrip(req *http.Request) (*http.Response, error) {
	r.t.Errorf("dialed %s with no relay configured", req.URL)
	return nil, errors.New("dialed")
}

func TestRunWithoutARelayRefusesBeforeAnyCall(t *testing.T) {
	dialer := &websocket.Dialer{NetDialContext: func(context.Context, string, string) (net.Conn, error) {
		t.Error("dialed the relay with no relay configured")
		return nil, errors.New("dialed")
	}}
	h := New(account.New("https://id.example.test", "test", &http.Client{Transport: refuseDial{t}}), dialer, "", "test")
	h.token = func() string {
		t.Error("read the account token with no relay configured")
		return "token"
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	done := make(chan struct{})
	go func() { h.Run(ctx); close(done) }()
	select {
	case <-done:
	case <-time.After(3 * time.Second):
		cancel()
		<-done
		t.Fatal("Run kept going with no relay configured")
	}
	st := h.Status()
	if st.Online || st.Reason != unavailableRelayUnreachable || !strings.Contains(st.Error, endpoint.ErrUnavailable.Error()) {
		t.Fatalf("status = %+v, want offline, relay_unreachable and the endpoint refusal", st)
	}
}
