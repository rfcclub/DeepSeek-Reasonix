package boot

import (
	"crypto/rand"
	"reasonix/internal/ext/mcplaunch"
	"reasonix/internal/ext/plugin"
	"reasonix/internal/ext/pluginspec"
	"time"
)

// wireMCP registers the MCP servers and LSP tools and chains their shutdown
// into the controller's cleanup. A caller-supplied shared host lets
// controllers for one workspace reuse running MCP processes; its owner closes it.
func (b *builder) wireMCP() error {
	opts, cfg, root, t := b.opts, b.cfg, b.root, &b.tools
	t.host = opts.SharedHost
	t.identHost = opts.IdentityHost
	if t.host == nil {
		t.host = plugin.NewHost()
	}
	// A lazy server connects in the background; without a status sink every
	// status view keeps showing what it saw at boot.
	t.host.SetStatusSink(opts.Sink)
	t.specOptions = pluginspec.Options{
		DefaultStartupTimeout: time.Duration(cfg.MCPStartupTimeoutSeconds()) * time.Second,
		DefaultCallTimeout:    time.Duration(cfg.MCPCallTimeoutSeconds()) * time.Second,
		LaunchManager:         mcplaunch.ForWorkspace(b.roots.Home(), root),
		ConfigSource:          "workspace_config",
		StateHome:             b.roots.Home(),
		WriterRoots:           t.env.writeRoots,
		WritableRoots:         t.env.writeRoots,
		ForbidReadRoots:       t.env.forbidReadRoots,
		Network:               t.env.network,
		PackageOwners:         pluginspec.PackageOwners(cfg),
		OAuthHTTPClient:       b.balanceClient,
	}
	if opts.Composition != nil {
		t.specOptions.ProcessScope = rand.Text()
	}
	t.mcp = resolveMCPSpecs(opts, cfg, root, t.specOptions)
	// A daemon-owned host takes the identity servers out of this runtime's
	// process set; without one every server stays here, exactly as before.
	idPlan, projPlan := splitPlanByScope(t.mcp, t.identHost != nil)
	b.cleanup = t.host.Close
	if opts.SharedHost != nil {
		b.cleanup = func() {}
	}
	if err := b.isolateCompositionMCPPackages(); err != nil {
		return err
	}
	reportProjectMCPAwaitingApproval(b.sink, cfg, root)
	if opts.Composition.Live() {
		t.configSpecs, t.mcpSchemaKnown = registerLiveCompositionMCP(b.ctx, t.host, t.reg, projPlan)
	} else {
		t.configSpecs, t.mcpSchemaKnown = registerMCPTools(b.ctx, t.host, t.reg, projPlan, b.sink)
	}
	// Identity servers are registered here so the runtime's tools point at them,
	// but their processes belong to the daemon: this build never closes them,
	// and the sink that announces their state is the caller's, not this pane's.
	if len(idPlan.configured) > 0 {
		t.identHost.SetStatusSink(identityStatusSink(opts))
		specs, known := registerMCPTools(b.ctx, t.identHost, t.reg, idPlan, b.sink)
		t.configSpecs = append(t.configSpecs, specs...)
		for name, ok := range known {
			t.mcpSchemaKnown[name] = ok
		}
	}
	registerResourceTool(t.host, t.reg, cfg, t.mcp, opts.Composition.Live())
	// The LSP manager is session-scoped: its servers stop with the controller.
	if t.lsp = registerLSP(t.reg, cfg, root); t.lsp != nil {
		prev, mgr := b.cleanup, t.lsp
		b.cleanup = func() { prev(); mgr.Close() }
	}
	if proxy := t.env.egress; proxy != nil {
		prev := b.cleanup
		b.cleanup = func() { prev(); _ = proxy.Close() }
	}
	b.cleanup = closeAfter(b.cleanup, b.trace)
	return nil
}
