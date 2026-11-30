package crashreport

import (
	"context"
	"errors"
	"testing"

	"reasonix/internal/base/netclient"
	"reasonix/internal/platform/endpoint"
)

func TestShippedSendRefusesWithTheSharedError(t *testing.T) {
	err := Send(context.Background(), Report{Kind: "crash", Version: "v1.0.0", Message: "x"}, netclient.ProxySpec{})
	if !errors.Is(err, ErrRetired) || !errors.Is(err, endpoint.ErrUnavailable) {
		t.Fatalf("shipped Send = %v, want ErrRetired carrying endpoint.ErrUnavailable", err)
	}
}

func TestSendWithoutAnEndpointRefusesBeforeDialing(t *testing.T) {
	prev := reportsRetired
	reportsRetired = false
	t.Cleanup(func() { reportsRetired = prev })
	err := Send(context.Background(), Report{Kind: "crash", Version: "v1.0.0", Message: "x"}, netclient.ProxySpec{})
	if !errors.Is(err, endpoint.ErrUnavailable) {
		t.Fatalf("Send with no endpoint = %v, want endpoint.ErrUnavailable", err)
	}
}
