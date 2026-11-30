package serve

import (
	"encoding/json"
	"errors"
	"net/http"
	"strings"
	"testing"

	"reasonix/internal/contract/config"
	"reasonix/internal/ext/market"
)

func useMarket(t *testing.T, registry, browser market.Registry) {
	t.Helper()
	oldReg, oldBrowse := marketRegistry, marketBrowser
	marketRegistry = func(*http.Client) market.Registry { return registry }
	marketBrowser = func(*http.Client) market.Registry { return browser }
	t.Cleanup(func() { marketRegistry, marketBrowser = oldReg, oldBrowse })
}

func marketGetJSON(t *testing.T, u string) (int, map[string]any) {
	t.Helper()
	resp, err := http.Get(u)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	var out map[string]any
	_ = json.NewDecoder(resp.Body).Decode(&out)
	return resp.StatusCode, out
}

const kitDigest = "sha256:abababababababababababababababababababababababababababababababab"

func cachedKit() *fakeRegistry {
	note := &market.CacheNote{CachedAt: "2026-01-02T03:04:05Z", Cause: market.CacheCauseBadResponse}
	return &fakeRegistry{
		page: market.Page{Packages: []market.Package{{Slug: "a/kit", Status: "active", Name: "kit"}}, Limit: 24, Cache: note},
		detail: market.Detail{
			Package:  market.Package{Slug: "a/kit", Status: "active", LatestVersion: "1.0.0"},
			Approved: &market.Version{Version: "1.0.0", Source: "https://example.test/SKILL.md", ContentHash: kitDigest},
			Cache:    note,
		},
	}
}

func TestMarketBrowseLabelsTheLastGoodCopy(t *testing.T) {
	_, _, base := pluginHome(t)
	useMarket(t, &fakeRegistry{err: market.ErrBadResponse}, cachedKit())

	code, list := marketGetJSON(t, base+"/market/packages?q=kit")
	note, _ := list["cache"].(map[string]any)
	if code != 200 || note == nil || note["cause"] != "bad_response" || note["cachedAt"] == "" {
		t.Fatalf("stale list = %d %v", code, list)
	}
	if rows, _ := list["packages"].([]any); len(rows) != 1 {
		t.Fatalf("rows = %v", list["packages"])
	}
	code, detail := marketGetJSON(t, base+"/market/packages/a/kit")
	if dn, _ := detail["cache"].(map[string]any); code != 200 || dn == nil || detail["pinned"] != true {
		t.Fatalf("stale detail = %d %v", code, detail)
	}
}

func TestMarketInstallNeverReadsTheBrowseCache(t *testing.T) {
	_, _, base := pluginHome(t)
	useMarket(t, &fakeRegistry{err: market.ErrBadResponse}, cachedKit())
	if code, _ := marketGetJSON(t, base+"/market/packages/a/kit"); code != 200 {
		t.Fatalf("detail = %d", code)
	}
	resp, err := http.Post(base+"/market/plan", "application/json", strings.NewReader(`{"slug":"a/kit"}`))
	if err != nil {
		t.Fatal(err)
	}
	if got := marketCode(t, resp); got != "market.bad_response" {
		t.Fatalf("plan code = %q, want the registry failure, not a cached detail", got)
	}
}

type refuseMarketDial struct{ t *testing.T }

func (r refuseMarketDial) RoundTrip(req *http.Request) (*http.Response, error) {
	r.t.Errorf("dialed %s with no registry configured", req.URL)
	return nil, errors.New("dialed")
}

func TestMarketWithoutARegistryRefusesBeforeDialing(t *testing.T) {
	_, _, base := pluginHome(t)
	hc := &http.Client{Transport: refuseMarketDial{t}}
	useMarket(t, market.NewClient(hc), market.NewClient(hc).WithCache(config.CacheDir()))
	if code, list := marketGetJSON(t, base+"/market/packages?q=kit"); code != http.StatusBadGateway || list["code"] != "market.unreachable" {
		t.Fatalf("list = %d %v, want market.unreachable", code, list)
	}
	resp, err := http.Post(base+"/market/plan", "application/json", strings.NewReader(`{"slug":"a/kit"}`))
	if err != nil {
		t.Fatal(err)
	}
	if got := marketCode(t, resp); got != "market.unreachable" {
		t.Fatalf("plan code = %q, want market.unreachable", got)
	}
}
