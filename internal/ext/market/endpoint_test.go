package market

import (
	"context"
	"errors"
	"net/http"
	"testing"

	"reasonix/internal/platform/endpoint"
)

type refuseDial struct{ t *testing.T }

func (r refuseDial) RoundTrip(req *http.Request) (*http.Response, error) {
	r.t.Errorf("dialed %s with no registry configured", req.URL)
	return nil, errors.New("dialed")
}

func TestNewClientHasNoRegistryAndRefusesBeforeDialing(t *testing.T) {
	c := NewClient(&http.Client{Transport: refuseDial{t}})
	if c.base.Host != "" {
		t.Fatalf("registry host = %q, want none", c.base.Host)
	}
	if _, err := c.List(context.Background(), Query{}); !errors.Is(err, endpoint.ErrUnavailable) || !errors.Is(err, ErrUnreachable) {
		t.Fatalf("List = %v, want endpoint.ErrUnavailable classed as ErrUnreachable", err)
	}
	if _, err := c.Detail(context.Background(), "acme/review-kit"); !errors.Is(err, endpoint.ErrUnavailable) {
		t.Fatalf("Detail = %v, want endpoint.ErrUnavailable", err)
	}
}
