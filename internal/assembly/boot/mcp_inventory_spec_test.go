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

// A tool call is authorized against the capability runtime's inventory, so the
// inventory must describe a daemon-level server exactly as the daemon host did
// when it registered the client. Mapping every entry against the runtime root
// instead makes the identity server's WorkspaceRoot and StateDir disagree with
// the prewarmed client, and use_capability refuses it with "identity does not
// match the current runtime configuration".
func TestCapabilityInventoryDescribesIdentityServerLikeTheDaemon(t *testing.T) {
	home := testenv.TempDir(t)
	t.Setenv("REASONIX_HOME", home)
	cfg := &config.Config{Plugins: []config.PluginEntry{
		{Name: "mesh", Command: "mesh-sidecar", Scope: config.PluginScopeIdentity, Source: config.MCPSourceUserConfig},
		{Name: "garden", Command: "garden-mcp", Source: config.MCPSourceUserConfig},
	}}
	runtimeRoot := testenv.TempDir(t)
	// What a serve runtime derives for its own folder: Home unset, so the home
	// root follows REASONIX_HOME, and the policy the daemon anchors identity
	// servers against.
	opts := Options{WorkspaceRoot: runtimeRoot}
	specOptions := pluginspec.Options{
		DefaultStartupTimeout: time.Duration(cfg.MCPStartupTimeoutSeconds()) * time.Second,
		DefaultCallTimeout:    time.Duration(cfg.MCPCallTimeoutSeconds()) * time.Second,
		LaunchManager:         mcplaunch.ForWorkspace(opts.roots().Home(), runtimeRoot),
		ConfigSource:          "workspace_config",
		StateHome:             opts.roots().Home(),
		WriterRoots:           []string{runtimeRoot},
		WritableRoots:         []string{runtimeRoot},
		PackageOwners:         pluginspec.PackageOwners(cfg),
	}

	prewarmed := IdentitySpecs(cfg, home, nil)
	if len(prewarmed) != 1 || prewarmed[0].Name != "mesh" {
		t.Fatalf("prewarm specs = %+v, want just the identity server", prewarmed)
	}
	byName := map[string]plugin.Spec{}
	for _, spec := range specsForEntries(cfg.Plugins, opts, runtimeRoot, specOptions) {
		byName[spec.Name] = spec
	}
	mesh, ok := byName["mesh"]
	if !ok {
		t.Fatalf("the inventory lost the identity server: %+v", byName)
	}
	if !plugin.MCPRuntimeSpecMatches(prewarmed[0], mesh) {
		t.Fatalf("inventory disagrees with the daemon's client:\n prewarm: root=%q state=%q\n inventory: root=%q state=%q",
			prewarmed[0].WorkspaceRoot, prewarmed[0].StateDir, mesh.WorkspaceRoot, mesh.StateDir)
	}

	// The project server keeps following its own folder; that is what keeps it
	// off the daemon host.
	garden, ok := byName["garden"]
	if !ok {
		t.Fatalf("the inventory lost the project server: %+v", byName)
	}
	if garden.WorkspaceRoot != runtimeRoot {
		t.Fatalf("project server resolved against %q, want the runtime root %q", garden.WorkspaceRoot, runtimeRoot)
	}
}
