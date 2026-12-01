package boot

import (
	"testing"

	"reasonix/internal/ext/plugin"
)

func planWith(specs ...plugin.Spec) mcpSpecPlan {
	plan := mcpSpecPlan{
		configured:  specs,
		enabled:     map[string]bool{},
		alwaysLoad:  map[string]bool{},
		autoConnect: map[string]bool{},
	}
	for _, s := range specs {
		plan.enabled[s.Name] = true
	}
	return plan
}

func TestSplitPlanByScopeWithoutADaemonHostKeepsEverythingHere(t *testing.T) {
	mesh := plugin.Spec{Name: "mesh", Scope: plugin.ScopeIdentity}
	garden := plugin.Spec{Name: "garden"}
	identity, project := splitPlanByScope(planWith(mesh, garden), false)
	if len(identity.configured) != 0 {
		t.Fatalf("without a daemon host nothing may leave the runtime, got %+v", identity.configured)
	}
	if len(project.configured) != 2 {
		t.Fatalf("every server stays with the runtime, got %+v", project.configured)
	}
}

func TestSplitPlanByScopeMovesOnlyTheIdentityServers(t *testing.T) {
	mesh := plugin.Spec{Name: "mesh", Scope: plugin.ScopeIdentity}
	telegram := plugin.Spec{Name: "telegram", Scope: plugin.ScopeIdentity}
	garden := plugin.Spec{Name: "garden"}
	identity, project := splitPlanByScope(planWith(mesh, telegram, garden), true)

	if len(identity.configured) != 2 {
		t.Fatalf("identity servers = %+v", identity.configured)
	}
	if identity.configured[0].Name != "mesh" || identity.configured[1].Name != "telegram" {
		t.Fatalf("declaration order must survive: %+v", identity.configured)
	}
	if len(project.configured) != 1 || project.configured[0].Name != "garden" {
		t.Fatalf("a project server must stay with the runtime: %+v", project.configured)
	}
	// Per-server bookkeeping follows the server, or a daemon server would be
	// connected twice and a project server never.
	if !identity.enabled["mesh"] || identity.enabled["garden"] {
		t.Fatalf("identity enabled map = %+v", identity.enabled)
	}
	if !project.enabled["garden"] || project.enabled["mesh"] {
		t.Fatalf("project enabled map = %+v", project.enabled)
	}
}

func TestSplitPlanByScopeKeepsHostSessionExtrasHere(t *testing.T) {
	// A session-named server is this runtime's, even if it claims identity scope:
	// one session must never hand its server to the daemon.
	extra := plugin.Spec{Name: "session-only", Scope: plugin.ScopeIdentity}
	plan := planWith()
	plan.extra = []plugin.Spec{extra}
	identity, project := splitPlanByScope(plan, true)
	if len(identity.extra) != 0 || len(identity.configured) != 0 {
		t.Fatalf("host-session extras must stay with the runtime: %+v", identity)
	}
	if len(project.extra) != 1 || project.extra[0].Name != "session-only" {
		t.Fatalf("project extras = %+v", project.extra)
	}
}
