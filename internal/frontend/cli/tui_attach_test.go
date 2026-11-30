package cli

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"reasonix/internal/base/testenv"
	"reasonix/internal/frontend/serve"
)

func TestParseAttachURL(t *testing.T) {
	ok := map[string]string{
		"http://127.0.0.1:8787":       "http://127.0.0.1:8787",
		"http://127.0.0.1:8787/":      "http://127.0.0.1:8787",
		"http://localhost:9000":       "http://localhost:9000",
		"http://[::1]:8787":           "http://[::1]:8787",
		"https://agent.example.com/x": "https://agent.example.com/x",
	}
	for in, want := range ok {
		got, err := parseAttachURL(in)
		if err != nil || got != want {
			t.Fatalf("parseAttachURL(%q) = %q, %v; want %q", in, got, err, want)
		}
	}
	for _, in := range []string{"http://192.168.1.5:8787", "http://agent.example.com", "ftp://127.0.0.1", "127.0.0.1:8787", ""} {
		if _, err := parseAttachURL(in); err == nil {
			t.Fatalf("parseAttachURL(%q) should be refused", in)
		}
	}
}

func TestReadAttachToken(t *testing.T) {
	dir := testenv.TempDir(t)
	file := filepath.Join(dir, "token")
	if err := os.WriteFile(file, []byte("  file-token\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	env := func(v string) func(string) string { return func(string) string { return v } }
	if got, err := readAttachToken(file, env("env-token")); err != nil || got != "file-token" {
		t.Fatalf("file should win and be trimmed: %q %v", got, err)
	}
	if got, err := readAttachToken("", env(" env-token ")); err != nil || got != "env-token" {
		t.Fatalf("env fallback: %q %v", got, err)
	}
	if _, err := readAttachToken("", env("")); err == nil {
		t.Fatal("no token at all must be an error")
	}
	empty := filepath.Join(dir, "empty")
	_ = os.WriteFile(empty, []byte("  \n"), 0o600)
	if _, err := readAttachToken(empty, env("env-token")); err == nil {
		t.Fatal("an empty token file must be an error, not a silent env fallback")
	}
	if _, err := readAttachToken(filepath.Join(dir, "missing"), env("env-token")); err == nil {
		t.Fatal("a missing token file must be an error")
	}
}

func TestPickAttachRuntime(t *testing.T) {
	a := serve.RuntimeView{ID: "r1", Base: "/rt/r1", Root: "/work/a"}
	b := serve.RuntimeView{ID: "r2", Base: "/rt/r2", Root: "/work/b"}
	if got, err := pickAttachRuntime([]serve.RuntimeView{a, b}, "r2", "/work/a"); err != nil || got.ID != "r2" {
		t.Fatalf("explicit id: %+v %v", got, err)
	}
	if _, err := pickAttachRuntime([]serve.RuntimeView{a, b}, "r9", ""); err == nil {
		t.Fatal("unknown id must fail")
	}
	if got, err := pickAttachRuntime([]serve.RuntimeView{a, b}, "", "/work/b"); err != nil || got.ID != "r2" {
		t.Fatalf("by workspace root: %+v %v", got, err)
	}
	if got, err := pickAttachRuntime([]serve.RuntimeView{a}, "", "/elsewhere"); err != nil || got.ID != "r1" {
		t.Fatalf("single runtime: %+v %v", got, err)
	}
	_, err := pickAttachRuntime([]serve.RuntimeView{a, b}, "", "/elsewhere")
	if err == nil || !strings.Contains(err.Error(), "r1") || !strings.Contains(err.Error(), "/work/b") {
		t.Fatalf("ambiguous choice must list candidates, got %v", err)
	}
	if _, err := pickAttachRuntime(nil, "", "/work/a"); err == nil {
		t.Fatal("no runtime open must fail")
	}
}

func TestAttachRejectsLocalKernelFlags(t *testing.T) {
	for _, args := range [][]string{
		{"--model", "x"}, {"--resume", "s"}, {"-c"}, {"--copy"}, {"--yolo"},
		{"--permission-mode", "ask"}, {"--preset", "economy"}, {"--max-steps", "3"},
		{"--add-dir", "/tmp"}, {"--allowed-tools", "Read"}, {"--effort", "high"},
	} {
		f := newTUIFlags()
		if err := f.fs.Parse(append([]string{"--attach", "http://127.0.0.1:8787"}, args...)); err != nil {
			t.Fatalf("parse %v: %v", args, err)
		}
		err := f.attachConflict()
		if err == nil || !strings.Contains(err.Error(), strings.TrimLeft(args[0], "-")) {
			t.Fatalf("%v with --attach should be refused naming the flag, got %v", args, err)
		}
	}
	f := newTUIFlags()
	if err := f.fs.Parse([]string{"--attach", "http://127.0.0.1:8787", "--inline", "--runtime", "r1", "--token-file", "/x"}); err != nil {
		t.Fatal(err)
	}
	if err := f.attachConflict(); err != nil {
		t.Fatalf("attach-compatible flags refused: %v", err)
	}
}

// A fake hub: it answers only requests that present the bearer token.
func fakeHub(t *testing.T, token string) *httptest.Server {
	t.Helper()
	mux := http.NewServeMux()
	mux.HandleFunc("GET /runtimes", func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte(`[{"id":"r1","base":"/rt/r1","root":"/work/a","name":"a"}]`))
	})
	mux.HandleFunc("GET /rt/r1/history", func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte(`{"messages":[]}`))
	})
	return httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer "+token {
			http.Error(w, "unauthorized", http.StatusUnauthorized)
			return
		}
		mux.ServeHTTP(w, r)
	}))
}

func TestAttachClientSendsBearerAndResolvesRuntimeBase(t *testing.T) {
	srv := fakeHub(t, "secret")
	defer srv.Close()
	client := newAttachHTTPClient("secret")
	list, err := fetchAttachRuntimes(context.Background(), client, srv.URL)
	if err != nil || len(list) != 1 || list[0].ID != "r1" {
		t.Fatalf("fetch runtimes: %+v %v", list, err)
	}
	base := attachRuntimeBase(srv.URL, list[0])
	if base != srv.URL+"/rt/r1" {
		t.Fatalf("runtime base = %q", base)
	}
	resp, err := client.Get(base + "/history")
	if err != nil || resp.StatusCode != http.StatusOK {
		t.Fatalf("history through the runtime base: %v %v", resp, err)
	}
	resp.Body.Close()
}

func TestAttachClientWithoutTokenIsRefused(t *testing.T) {
	srv := fakeHub(t, "secret")
	defer srv.Close()
	_, err := fetchAttachRuntimes(context.Background(), newAttachHTTPClient("wrong"), srv.URL)
	var unauthorized *attachHTTPError
	if !errors.As(err, &unauthorized) || unauthorized.Status != http.StatusUnauthorized {
		t.Fatalf("a refused token must surface as 401, got %v", err)
	}
}
