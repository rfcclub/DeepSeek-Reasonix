package account

import (
	"context"
	"errors"
	"net/http"
	"testing"

	"reasonix/internal/platform/endpoint"
)

type refuseDial struct{ t *testing.T }

func (r refuseDial) RoundTrip(req *http.Request) (*http.Response, error) {
	r.t.Errorf("dialed %s with no accounts address configured", req.URL)
	return nil, errors.New("dialed")
}

func TestAClientWithoutAnAddressRefusesBeforeDialing(t *testing.T) {
	c := New("", "test", &http.Client{Transport: refuseDial{t}})
	if _, err := c.StartDevice(context.Background()); !errors.Is(err, endpoint.ErrUnavailable) {
		t.Fatalf("StartDevice = %v, want endpoint.ErrUnavailable", err)
	}
	if _, err := c.Me(context.Background(), "token"); !errors.Is(err, endpoint.ErrUnavailable) {
		t.Fatalf("Me = %v, want endpoint.ErrUnavailable", err)
	}
	if _, _, err := c.ListBackups(context.Background(), "token"); !errors.Is(err, endpoint.ErrUnavailable) {
		t.Fatalf("ListBackups = %v, want endpoint.ErrUnavailable", err)
	}
}

func TestAConfiguredAddressIsUsed(t *testing.T) {
	if c := New(" https://id.example.test/ ", "test", nil); c.BaseURL != "https://id.example.test" {
		t.Fatalf("BaseURL = %q, want the configured address", c.BaseURL)
	}
}
