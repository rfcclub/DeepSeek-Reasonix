package feedback

import (
	"context"
	"errors"
	"net/http"
	"testing"

	"reasonix/internal/base/testenv"
	"reasonix/internal/platform/endpoint"
)

type refuseDial struct{ t *testing.T }

func (r refuseDial) RoundTrip(req *http.Request) (*http.Response, error) {
	r.t.Errorf("dialed %s with no service address configured", req.URL)
	return nil, errors.New("dialed")
}

func TestWithoutAServiceAddressNothingIsSentOrRecorded(t *testing.T) {
	t.Setenv(baseEnv, "")
	svc, err := New(Config{Home: testenv.TempDir(t), HTTP: &http.Client{Transport: refuseDial{t}}})
	if err != nil {
		t.Fatal(err)
	}
	_, err = svc.Submit(context.Background(), draft())
	if !errors.Is(err, endpoint.ErrUnavailable) || !errors.Is(err, ErrUnavailable) {
		t.Fatalf("Submit = %v, want endpoint.ErrUnavailable classed as ErrUnavailable", err)
	}
	st, err := svc.store.load()
	if err != nil || st.Pending != nil || st.InstallID != "" {
		t.Fatalf("a refused submit left state behind: pending=%+v install=%q err=%v", st.Pending, st.InstallID, err)
	}
	if _, err := svc.Board(context.Background(), ""); !errors.Is(err, endpoint.ErrUnavailable) {
		t.Fatalf("Board = %v, want endpoint.ErrUnavailable", err)
	}
}

func TestTheEnvironmentOverrideStillNamesTheService(t *testing.T) {
	t.Setenv(baseEnv, "http://127.0.0.1:9/")
	svc, err := New(Config{Home: testenv.TempDir(t), HTTP: http.DefaultClient})
	if err != nil || svc.base != "http://127.0.0.1:9" {
		t.Fatalf("base = %q, %v; want the configured override", svc.base, err)
	}
}
