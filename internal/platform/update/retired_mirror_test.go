package update

import (
	"context"
	"errors"
	"net/http"
	"os"
	"testing"

	"reasonix/internal/platform/endpoint"
)

// stubMirror is where the package's tests aim the hub and the notes reader; their
// transports answer whatever host the address names.
const stubMirror = "https://mirror.example.test"

// shippedMirror is mirrorBase as built, before TestMain points it at stubMirror.
var shippedMirror string

func TestMain(m *testing.M) {
	shippedMirror, mirrorBase = mirrorBase, stubMirror
	os.Exit(m.Run())
}

func refusingClient(t *testing.T) *http.Client {
	return &http.Client{Transport: roundTrip(func(r *http.Request) (*http.Response, error) {
		t.Errorf("dialed %s with no mirror configured", r.URL)
		return nil, errors.New("dialed")
	})}
}

func TestShippedStudioMirrorIsRetired(t *testing.T) {
	if StudioMirror != "" || shippedMirror != "" {
		t.Fatalf("Studio ships with mirror %q / %q, want none", StudioMirror, shippedMirror)
	}
}

func TestReadsOfTheRetiredMirrorRefuseBeforeDialing(t *testing.T) {
	ctx := context.Background()
	if _, err := FetchIndex(ctx, refusingClient(t), StudioCatalog, "test"); !errors.Is(err, endpoint.ErrUnavailable) {
		t.Fatalf("FetchIndex(StudioCatalog) = %v, want endpoint.ErrUnavailable", err)
	}
	u := New(Options{Current: "2.0.0", HTTP: refusingClient(t), IndexURL: StudioCatalog, UserAgent: "test"})
	if _, err := u.Check(ctx); !errors.Is(err, endpoint.ErrUnavailable) {
		t.Fatalf("Check = %v, want endpoint.ErrUnavailable", err)
	}
	_, err := fetchNotes(ctx, refusingClient(t), StudioMirror+"/studio/notes/2.31.0.md", "test")
	if !errors.Is(err, endpoint.ErrUnavailable) || !errors.Is(err, ErrNotesUnreachable) {
		t.Fatalf("fetchNotes = %v, want endpoint.ErrUnavailable classed as ErrNotesUnreachable", err)
	}
}
