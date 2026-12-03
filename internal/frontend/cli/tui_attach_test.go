package cli

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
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

func TestSelectAttachRuntime(t *testing.T) {
	a := serve.RuntimeView{ID: "r1", Base: "/rt/r1", Root: "/work/a"}
	b := serve.RuntimeView{ID: "r2", Base: "/rt/r2", Root: "/work/b"}
	list := []serve.RuntimeView{a, b}
	if got, err := selectAttachRuntime(list, "r2", "/work/a"); err != nil || got.ID != "r2" {
		t.Fatalf("explicit id wins over the folder: %+v %v", got, err)
	}
	_, err := selectAttachRuntime(list, "r9", "")
	if err == nil || !strings.Contains(err.Error(), "r9") || !strings.Contains(err.Error(), "/work/b") {
		t.Fatalf("unknown id must name it and list candidates, got %v", err)
	}
	if got, err := selectAttachRuntime(list, "", "/work/b"); err != nil || got.ID != "r2" {
		t.Fatalf("by workspace root: %+v %v", got, err)
	}
	if got, err := selectAttachRuntime(list, "", ""); err != nil || got.ID != "r1" {
		t.Fatalf("no folder means the home runtime, the first one: %+v %v", got, err)
	}
	if _, err := selectAttachRuntime(list, "", "/work/z"); !errors.Is(err, errAttachNoRuntimeForRoot) {
		t.Fatalf("an unserved folder must ask the caller to open one, got %v", err)
	}
	if _, err := selectAttachRuntime(nil, "", ""); err == nil {
		t.Fatal("no runtime open must fail")
	}
	if _, err := selectAttachRuntime(nil, "", "/work/a"); !errors.Is(err, errAttachNoRuntimeForRoot) {
		t.Fatalf("no runtime open with a folder must ask to open one, got %v", err)
	}
}

// attachHub is a serve hub stand-in: it lists the runtimes it holds and
// records every POST /runtimes so a test can count them.
type attachHub struct {
	mu     sync.Mutex
	list   []serve.RuntimeView
	opened []string
	refuse int
}

func (h *attachHub) handler(token string) http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /runtimes", func(w http.ResponseWriter, _ *http.Request) {
		h.mu.Lock()
		defer h.mu.Unlock()
		_ = json.NewEncoder(w).Encode(h.list)
	})
	mux.HandleFunc("POST /runtimes", func(w http.ResponseWriter, r *http.Request) {
		var req serve.OpenRequest
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			http.Error(w, "bad body", http.StatusBadRequest)
			return
		}
		h.mu.Lock()
		defer h.mu.Unlock()
		if h.refuse != 0 {
			http.Error(w, "refused by test", h.refuse)
			return
		}
		h.opened = append(h.opened, req.Root)
		rt := serve.RuntimeView{ID: fmt.Sprintf("r%d", len(h.list)+1), Root: req.Root}
		rt.Base = "/rt/" + rt.ID
		h.list = append(h.list, rt)
		_ = json.NewEncoder(w).Encode(rt)
	})
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer "+token {
			http.Error(w, "unauthorized", http.StatusUnauthorized)
			return
		}
		mux.ServeHTTP(w, r)
	})
}

func (h *attachHub) openedRoots() []string {
	h.mu.Lock()
	defer h.mu.Unlock()
	return append([]string(nil), h.opened...)
}

func TestOpenAttachRuntimeOpensMissingFolder(t *testing.T) {
	hub := &attachHub{}
	srv := httptest.NewServer(hub.handler("secret"))
	defer srv.Close()
	rt, err := openAttachRuntime(context.Background(), newAttachHTTPClient("secret"), srv.URL, "/work/b")
	if err != nil {
		t.Fatalf("open: %v", err)
	}
	if roots := hub.openedRoots(); len(roots) != 1 || roots[0] != "/work/b" {
		t.Fatalf("the hub must be asked for /work/b exactly once, got %v", roots)
	}
	if rt.Root != "/work/b" || rt.ID == "" {
		t.Fatalf("returned runtime: %+v", rt)
	}
	if base := attachRuntimeBase(srv.URL, rt); base != srv.URL+"/rt/"+rt.ID {
		t.Fatalf("base = %q", base)
	}
}

func TestOpenAttachRuntimeRefusal(t *testing.T) {
	hub := &attachHub{refuse: http.StatusConflict}
	srv := httptest.NewServer(hub.handler("secret"))
	defer srv.Close()
	_, err := openAttachRuntime(context.Background(), newAttachHTTPClient("secret"), srv.URL, "/work/b")
	var refused *attachHTTPError
	if !errors.As(err, &refused) || refused.Status != http.StatusConflict {
		t.Fatalf("a refusal must surface as 409, got %v", err)
	}
}

func TestResolveAttachRuntimeDoesNotGuessAnUnrelatedRuntime(t *testing.T) {
	a := serve.RuntimeView{ID: "r1", Base: "/rt/r1", Root: "/work/a"}
	hub := &attachHub{list: []serve.RuntimeView{a}}
	srv := httptest.NewServer(hub.handler("secret"))
	defer srv.Close()
	rt, err := resolveAttachRuntime(context.Background(), newAttachHTTPClient("secret"), srv.URL, "", "/work/b")
	if err != nil {
		t.Fatalf("resolve: %v", err)
	}
	if rt.Root != "/work/b" {
		t.Fatalf("attached to the wrong folder: %+v", rt)
	}
	if roots := hub.openedRoots(); len(roots) != 1 || roots[0] != "/work/b" {
		t.Fatalf("a new runtime for /work/b must be opened, got %v", roots)
	}
}

func TestResolveAttachRuntimeDoesNotOpenWhenFolderIsServed(t *testing.T) {
	a := serve.RuntimeView{ID: "r1", Base: "/rt/r1", Root: "/work/a"}
	b := serve.RuntimeView{ID: "r2", Base: "/rt/r2", Root: "/work/b"}
	hub := &attachHub{list: []serve.RuntimeView{a, b}}
	srv := httptest.NewServer(hub.handler("secret"))
	defer srv.Close()
	rt, err := resolveAttachRuntime(context.Background(), newAttachHTTPClient("secret"), srv.URL, "", "/work/b")
	if err != nil || rt.ID != "r2" {
		t.Fatalf("resolve: %+v %v", rt, err)
	}
	if roots := hub.openedRoots(); len(roots) != 0 {
		t.Fatalf("an existing runtime must be reused, but these were opened: %v", roots)
	}
}

func TestResolveAttachRuntimeWithoutDirUsesHome(t *testing.T) {
	hub := &attachHub{list: []serve.RuntimeView{
		{ID: "r1", Base: "/rt/r1", Root: "/home"},
		{ID: "r2", Base: "/rt/r2", Root: "/work/b"},
	}}
	srv := httptest.NewServer(hub.handler("secret"))
	defer srv.Close()
	rt, err := resolveAttachRuntime(context.Background(), newAttachHTTPClient("secret"), srv.URL, "", "")
	if err != nil || rt.ID != "r1" {
		t.Fatalf("no folder must attach to the home runtime: %+v %v", rt, err)
	}
	if roots := hub.openedRoots(); len(roots) != 0 {
		t.Fatalf("no folder means no runtime is opened, got %v", roots)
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
