package boot

import (
	"testing"
	"time"

	"reasonix/internal/base/testenv"
	"reasonix/internal/contract/config"
	"reasonix/internal/ext/mcplaunch"
	"reasonix/internal/ext/plugin"
	"reasonix/internal/ext/pluginspec"
)

// The hub prewarms the daemon's servers before any runtime exists. That only
// helps if the prewarmed specs are the ones a runtime build will look up — a
// different StateDir or launch manager and ToolsForSpec refuses the client, so
// the runtime starts its own process and the daemon ends up with two.
func TestIdentitySpecsMatchWhatARuntimeBuilds(t *testing.T) {
	home := testenv.TempDir(t)
	t.Setenv("REASONIX_HOME", home)
	cfg := &config.Config{Plugins: []config.PluginEntry{
		{Name: "mesh", Command: "mesh-sidecar", Scope: config.PluginScopeIdentity, Source: config.MCPSourceUserConfig},
		{Name: "garden", Command: "garden-mcp", Source: config.MCPSourceUserConfig},
	}}
	runtimeRoot := testenv.TempDir(t)

	prewarmed := IdentitySpecs(cfg, home, nil)
	if len(prewarmed) != 1 || prewarmed[0].Name != "mesh" {
		t.Fatalf("prewarm specs = %+v, want just the identity server", prewarmed)
	}

	// The same translation a runtime makes, from the options a runtime build
	// derives for its own root.
	specOptions := pluginspec.Options{
		DefaultStartupTimeout: time.Duration(cfg.MCPStartupTimeoutSeconds()) * time.Second,
		DefaultCallTimeout:    time.Duration(cfg.MCPCallTimeoutSeconds()) * time.Second,
		StateHome:             home,
		LaunchManager:         mcplaunch.ForWorkspace(home, runtimeRoot),
		WriterRoots:           []string{runtimeRoot},
		WritableRoots:         []string{runtimeRoot},
		PackageOwners:         pluginspec.PackageOwners(cfg),
	}
	built := configuredSpecs(cfg.EnabledPlugins(runtimeRoot, nil), nil, Options{Home: home}, runtimeRoot, specOptions)
	var runtimeMesh plugin.Spec
	for _, s := range built {
		if s.Name == "mesh" {
			runtimeMesh = s
		}
	}
	if runtimeMesh.Name == "" {
		t.Fatalf("the runtime plan lost the identity server: %+v", built)
	}
	if !plugin.MCPRuntimeSpecMatches(prewarmed[0], runtimeMesh) {
		t.Fatalf("prewarmed spec differs from the runtime's:\n prewarm: state=%q root=%q\n runtime: state=%q root=%q",
			prewarmed[0].StateDir, prewarmed[0].WorkspaceRoot, runtimeMesh.StateDir, runtimeMesh.WorkspaceRoot)
	}
}
