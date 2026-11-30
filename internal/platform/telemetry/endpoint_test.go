package telemetry

import (
	"context"
	"errors"
	"net/http"
	"testing"

	"reasonix/internal/platform/endpoint"
)

func TestShippedTelemetryHasNoUploadEndpoint(t *testing.T) {
	if shippedUploadBase != "" {
		t.Fatalf("telemetry ships with upload endpoint %q, want none", shippedUploadBase)
	}
}

func TestPostWithoutAnEndpointRefusesBeforeDialing(t *testing.T) {
	c := &Client{http: &http.Client{Transport: roundTripFunc(func(r *http.Request) (*http.Response, error) {
		t.Errorf("dialed %s with no endpoint configured", r.URL)
		return nil, errors.New("dialed")
	})}}
	err := c.postTo(context.Background(), "", "/ping", pingPayload{})
	if !errors.Is(err, endpoint.ErrUnavailable) {
		t.Fatalf("post with no endpoint = %v, want endpoint.ErrUnavailable", err)
	}
}
