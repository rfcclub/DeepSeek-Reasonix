package config

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// pluginScopeConfig writes a project config whose [[plugins]] table carries the
// two scope cases and loads it back.
func pluginScopeConfig(t *testing.T) *Config {
	t.Helper()
	home := t.TempDir()
	t.Setenv("REASONIX_HOME", home)
	root := t.TempDir()
	body := `[[plugins]]
name = "mesh"
command = "mesh-sidecar"
scope = "identity"

[[plugins]]
name = "garden"
command = "garden-mcp"
`
	if err := os.WriteFile(filepath.Join(root, "reasonix.toml"), []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
	cfg, err := LoadForRoot(root)
	if err != nil {
		t.Fatalf("load: %v", err)
	}
	return cfg
}

func TestPluginScopeParses(t *testing.T) {
	cfg := pluginScopeConfig(t)
	byName := map[string]PluginEntry{}
	for _, p := range cfg.Plugins {
		byName[p.Name] = p
	}
	mesh, ok := byName["mesh"]
	if !ok {
		t.Fatalf("mesh entry missing from %+v", cfg.Plugins)
	}
	if mesh.Scope != PluginScopeIdentity {
		t.Fatalf("mesh scope = %q, want %q", mesh.Scope, PluginScopeIdentity)
	}
	if !mesh.IdentityScoped() {
		t.Fatal("a server with scope=identity must report IdentityScoped()")
	}
	garden, ok := byName["garden"]
	if !ok {
		t.Fatalf("garden entry missing from %+v", cfg.Plugins)
	}
	if garden.Scope != "" {
		t.Fatalf("an entry without scope must stay project-level, got %q", garden.Scope)
	}
	if garden.IdentityScoped() {
		t.Fatal("an entry without scope must not be identity-scoped")
	}
}

func TestPluginScopeIsNotAGlobalDefault(t *testing.T) {
	// One server's scope must never move another server into the daemon.
	cfg := pluginScopeConfig(t)
	if _, project := splitPluginsByScope(cfg.Plugins); len(project) != 1 {
		t.Fatalf("one project server expected, got %d", len(project))
	}
}

func TestPluginScopeRenders(t *testing.T) {
	// Source is unknown here on purpose: a caller may construct a Config and
	// save it to either target, and tomlPluginsForScope keeps such an entry in
	// both renders.
	cfg := Default()
	cfg.Plugins = []PluginEntry{{Name: "mesh", Command: "mesh-sidecar", Scope: PluginScopeIdentity}}
	for _, scope := range []RenderScope{RenderScopeUser, RenderScopeProject} {
		out := RenderTOMLForScope(cfg, scope)
		if !strings.Contains(out, `scope = "identity"`) {
			t.Fatalf("%s render dropped the scope: %s", scope, out)
		}
		if strings.Count(out, `scope = "identity"`) != 1 {
			t.Fatalf("%s render wrote the scope more than once: %s", scope, out)
		}
	}
}
