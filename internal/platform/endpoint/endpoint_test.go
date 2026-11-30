package endpoint

import (
	"errors"
	"fmt"
	"testing"
)

func TestErrUnavailableSaysTheServiceIsGone(t *testing.T) {
	const want = "endpoint not available: the reasonix.io service no longer runs"
	if ErrUnavailable.Error() != want {
		t.Fatalf("ErrUnavailable = %q, want %q", ErrUnavailable.Error(), want)
	}
	if !errors.Is(fmt.Errorf("client: %w", ErrUnavailable), ErrUnavailable) {
		t.Fatal("a wrapped ErrUnavailable is no longer recognised")
	}
}
