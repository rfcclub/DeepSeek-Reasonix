package boot

import (
	"testing"

	"reasonix/internal/base/testenv"
	"reasonix/internal/contract/config"
	"reasonix/internal/ext/mcplaunch"
	"reasonix/internal/ext/plugin"
	"reasonix/internal/ext/pluginspec"
)

// A daemon-level server is one process. Two runtimes on different folders must
// therefore describe it the same way, or the second one refuses the client the
// first one started ("identity does not match the current runtime
// configuration") and silently spawns a second mesh presence.
func TestIdentitySpecsAreTheSameForEveryRoot(t *testing.T) {
	home := testenv.TempDir(t)
	t.Setenv("REASONIX_HOME", home)
	cfg := &config.Config{Plugins: []config.PluginEntry{
		{Name: "mesh", Command: "mesh-sidecar", Scope: config.PluginScopeIdentity, Source: config.MCPSourceUserConfig},
		{Name: "garden", Command: "garden-mcp", Source: config.MCPSourceUserConfig},
	}}
	opts := Options{Home: home}
	rootA, rootB := testenv.TempDir(t), testenv.TempDir(t)
	planFor := func(root string) mcpSpecPlan {
		specOptions := pluginspec.Options{
			StateHome:     home,
			LaunchManager: mcplaunch.ForWorkspace(home, root),
			WritableRoots: []string{root},
		}
		return resolveMCPSpecs(opts, cfg, root, specOptions)
	}
	mustFind := func(plan mcpSpecPlan, name string) plugin.Spec {
		t.Helper()
		for _, s := range plan.configured {
			if s.Name == name {
				return s
			}
		}
		t.Fatalf("no %q in the plan: %+v", name, plan.configured)
		return plugin.Spec{}
	}

	meshA, meshB := mustFind(planFor(rootA), "mesh"), mustFind(planFor(rootB), "mesh")
	if !plugin.MCPRuntimeSpecMatches(meshA, meshB) {
		t.Fatalf("identity server differs per root:\n a: root=%q state=%q dir=%q\n b: root=%q state=%q dir=%q",
			meshA.WorkspaceRoot, meshA.StateDir, meshA.Dir, meshB.WorkspaceRoot, meshB.StateDir, meshB.Dir)
	}
	if meshA.WorkspaceRoot != home {
		t.Fatalf("identity server resolved against %q, want the daemon root %q", meshA.WorkspaceRoot, home)
	}

	// The project server must keep following its own root: that is the whole
	// point of keeping it off the daemon host.
	gardenA, gardenB := mustFind(planFor(rootA), "garden"), mustFind(planFor(rootB), "garden")
	if plugin.MCPRuntimeSpecMatches(gardenA, gardenB) {
		t.Fatal("two roots described their project server identically")
	}
}
