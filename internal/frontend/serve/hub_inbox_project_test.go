package serve

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"reasonix/internal/base/testenv"
)

// A Telegram message that begins with @name goes to that project's runtime.
// The daemon has one identity and many projects, so the sender names where the
// work belongs instead of everything landing on whichever pane opened first.
func TestProjectAddressedInboxGoesToTheNamedProject(t *testing.T) {
	home := testenv.TempDir(t)
	t.Setenv("REASONIX_HOME", home)
	closeSharedCatalogsOnCleanup(t)
	writeLocalProviderConfig(t)
	// Named folders, because a project is addressed by its folder name.
	base := testenv.TempDir(t)
	garden, other := filepath.Join(base, "garden"), filepath.Join(base, "other")
	for _, dir := range []string{garden, other} {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatal(err)
		}
		if err := addRememberedWorkspace(t.Context(), dir); err != nil {
			t.Fatal(err)
		}
	}

	h := NewHub(HubOptions{})
	defer h.Shutdown()
	home_ := hubRuntime(t, h, testenv.TempDir(t))
	project := hubRuntime(t, h, garden)
	next := hubRuntime(t, h, other)

	srv := httptest.NewServer(operatorHandler(h))
	defer srv.Close()

	// Named: "@garden" travels as the envelope's project field.
	status, body := postProjectInbox(t, srv, `{"input":"@garden plant the tulips","project":"garden"}`)
	if status != http.StatusAccepted {
		t.Fatalf("named enqueue = %d %s", status, body)
	}
	assertRouted(t, project, "the named project")
	if queued(t, home_) != 0 || queued(t, next) != 0 {
		t.Fatal("a named message also landed on another project")
	}

	// Unnamed: the home runtime, which is the one the daemon opened first.
	status, body = postProjectInbox(t, srv, `{"input":"good morning"}`)
	if status != http.StatusAccepted {
		t.Fatalf("unnamed enqueue = %d %s", status, body)
	}
	assertRouted(t, home_, "the home runtime")

	// A name nobody has in the list is refused by name, not silently
	// delivered to the home runtime.
	status, body = postProjectInbox(t, srv, `{"input":"@nowhere hello","project":"nowhere"}`)
	if status != http.StatusNotFound {
		t.Fatalf("unknown project = %d %s, want 404", status, body)
	}
	if !strings.Contains(body, "inbox.unknown_project") {
		t.Fatalf("refusal = %s, want inbox.unknown_project", body)
	}
}

func postProjectInbox(t *testing.T, srv *httptest.Server, body string) (int, string) {
	t.Helper()
	resp, err := http.Post(srv.URL+"/inbox/items", "application/json", strings.NewReader(body))
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	var buf json.RawMessage
	_ = json.NewDecoder(resp.Body).Decode(&buf)
	return resp.StatusCode, string(buf)
}

func queued(t *testing.T, rt *Runtime) int {
	t.Helper()
	return len(rt.Server.Controller().InboxSnapshot().Items)
}

func assertRouted(t *testing.T, rt *Runtime, what string) {
	t.Helper()
	if got := queued(t, rt); got != 1 {
		t.Fatalf("%s holds %d queued items, want 1", what, got)
	}
}

// A Telegram bridge prefixes the text instead of setting a field. The prefix is
// addressing, not content: the model must not read it, and a message that only
// looks like an address stays as written.
func TestInboxProjectPrefixIsTakenOffTheInput(t *testing.T) {
	for _, tc := range []struct {
		name, raw, wantSubmit, wantProject string
	}{
		{"plain prefix", "@garden plant tulips", "plant tulips", "garden"},
		{"extra spaces", "  @garden   plant  ", "plant  ", "garden"},
		{"no prefix", "plant tulips", "plant tulips", ""},
		{"bare at-sign", "@ hello", "@ hello", ""},
		{"at-sign alone", "@", "@", ""},
		{"email is not an address", "mail me@example.com", "mail me@example.com", ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			gotRaw, gotSubmit, gotProject := stripProjectPrefix(tc.raw, tc.raw)
			if gotProject != tc.wantProject {
				t.Fatalf("project = %q, want %q", gotProject, tc.wantProject)
			}
			if gotSubmit != tc.wantSubmit {
				t.Fatalf("submit = %q, want %q", gotSubmit, tc.wantSubmit)
			}
			if gotRaw != tc.wantSubmit {
				t.Fatalf("raw = %q, want the addressing removed: %q", gotRaw, tc.wantSubmit)
			}
		})
	}
}
