package tui

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

// The hub's /runtimes route lives at the serve origin; a window drives one
// runtime under /rt/<id>, so the prefix has to come off before asking.
func TestHubOriginStripsTheRuntimePrefix(t *testing.T) {
	got, err := hubOrigin("http://127.0.0.1:8787/rt/r2")
	if err != nil || got != "http://127.0.0.1:8787" {
		t.Fatalf("hubOrigin = %q, %v", got, err)
	}
	if _, err := hubOrigin("http://127.0.0.1:8787"); err == nil {
		t.Fatal("a base that names no runtime was accepted as a hub origin")
	}
}

// /project opens the folder's runtime. The hub — not this window's root — is
// asked, and the answer names the runtime the hub opened.
func TestProjectOpensAFolderTheHubHasNoRuntimeFor(t *testing.T) {
	var asked struct{ Root string }
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/runtimes" {
			http.NotFound(w, r)
			return
		}
		switch r.Method {
		case http.MethodGet:
			io.WriteString(w, `[{"id":"r1","root":"/work/alpha"}]`)
		case http.MethodPost:
			body, _ := io.ReadAll(r.Body)
			_ = json.Unmarshal(body, &asked)
			io.WriteString(w, `{"id":"r2","root":"/work/beta"}`)
		default:
			t.Errorf("unexpected method %s", r.Method)
		}
	}))
	defer srv.Close()

	c := &Client{HTTP: srv.Client(), Base: srv.URL + "/rt/r1"}
	msg := projectCommand(context.Background(), c, "/work/beta")
	done, ok := msg.(slashDoneMsg)
	if !ok {
		t.Fatalf("projectCommand answered %T, want a notice", msg)
	}
	if asked.Root != "/work/beta" {
		t.Fatalf("the hub was asked for %q", asked.Root)
	}
	if !strings.Contains(done.text, "r2") {
		t.Fatalf("the notice does not name the runtime the hub opened: %q", done.text)
	}
}

// Without a folder, /project lists what is open instead of guessing one.
func TestProjectWithoutAFolderListsWhatIsOpen(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet || r.URL.Path != "/runtimes" {
			http.NotFound(w, r)
			return
		}
		io.WriteString(w, `[{"id":"r1","root":"/work/alpha"},{"id":"r2","root":"/work/beta"}]`)
	}))
	defer srv.Close()

	c := &Client{HTTP: srv.Client(), Base: srv.URL + "/rt/r1"}
	done, ok := projectCommand(context.Background(), c, "  ").(slashDoneMsg)
	if !ok {
		t.Fatal("projectCommand did not answer with a notice")
	}
	for _, want := range []string{"r1", "/work/alpha", "r2", "/work/beta"} {
		if !strings.Contains(done.text, want) {
			t.Fatalf("the listing omits %q: %q", want, done.text)
		}
	}
}

// A hub that refuses is reported, never silently ignored.
func TestProjectReportsARefusal(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodPost {
			w.WriteHeader(http.StatusBadRequest)
			io.WriteString(w, `{"code":"open.bad_root","error":"not a folder"}`)
			return
		}
		io.WriteString(w, `[{"id":"r1","root":"/work/alpha"}]`)
	}))
	defer srv.Close()

	c := &Client{HTTP: srv.Client(), Base: srv.URL + "/rt/r1"}
	done, ok := projectCommand(context.Background(), c, "/nope").(slashDoneMsg)
	if !ok {
		t.Fatal("projectCommand did not answer with a notice")
	}
	if done.level != "warn" || !strings.Contains(done.text, "not a folder") {
		t.Fatalf("the refusal is not reported: level=%q text=%q", done.level, done.text)
	}
}
