package boot

import (
	"strings"
	"time"

	"reasonix/internal/contract/config"
	"reasonix/internal/contract/event"
	"reasonix/internal/ext/mcplaunch"
	"reasonix/internal/ext/plugin"
	"reasonix/internal/ext/pluginspec"
)

// identityStatusSink picks where the daemon-level servers announce. The caller
// that owns the host decides — its sink outlives this build — and a build with
// no such caller keeps announcing to its own controller's sink.
func identityStatusSink(opts Options) event.Sink {
	if opts.IdentitySink != nil {
		return opts.IdentitySink
	}
	return opts.Sink
}

// mcpSpecPlan is what a build resolves about MCP servers before any process is
// touched: the configured and host-session specs, the names config has
// enabled, and the configured servers whose tools load into the schema.
type mcpSpecPlan struct {
	configured  []plugin.Spec
	extra       []plugin.Spec
	enabled     map[string]bool
	alwaysLoad  map[string]bool
	autoConnect map[string]bool
}

// resolveMCPSpecs resolves the enabled servers and normalizes the host-session
// extras.
func resolveMCPSpecs(opts Options, cfg *config.Config, root string, specOptions pluginspec.Options) mcpSpecPlan {
	autoStart := cfg.EnabledPlugins(root, config.DefaultActivationStore())
	enabled := make(map[string]bool, len(autoStart))
	alwaysLoad := map[string]bool{}
	autoConnect := map[string]bool{}
	for _, e := range autoStart {
		if name := strings.TrimSpace(e.Name); name != "" {
			enabled[name] = true
			if e.AutoStart != nil && *e.AutoStart {
				autoConnect[name] = true
			}
			if cfg.MCPAlwaysLoad(e) {
				alwaysLoad[name] = true
			}
		}
	}
	extra := pluginspec.ApplyDefaultStartupTimeout(
		pluginspec.ApplyDefaultCallTimeout(
			pluginspec.ApplyKnownOverrides(opts.ExtraPlugins, root),
			specOptions.DefaultCallTimeout,
		),
		specOptions.DefaultStartupTimeout,
	)
	for i := range extra {
		if strings.TrimSpace(extra[i].WorkspaceRoot) == "" {
			extra[i].WorkspaceRoot = root
		}
		if len(extra[i].WritableRoots) == 0 {
			extra[i].WritableRoots = append([]string(nil), specOptions.WritableRoots...)
		}
		if extra[i].LaunchManager == nil {
			extra[i].LaunchManager = specOptions.LaunchManager
		}
		if strings.TrimSpace(extra[i].ConfigSource) == "" {
			extra[i].ConfigSource = "host_session"
		}
		if !extra[i].RequireLaunchApproval {
			// Session-scoped MCP specs arrive through an explicit host/user action
			// (for example ACP session/new), so they follow installed-server
			// authorization without another per-tool or per-session prompt.
			extra[i].Authorized = true
		}
		pluginspec.ApplyIsolation(&extra[i], root, specOptions)
	}

	configured := configuredSpecs(autoStart, extra, opts, root, specOptions)
	if opts.Stderr != nil {
		for i := range configured {
			configured[i].Stderr = opts.Stderr
		}
		for i := range extra {
			extra[i].Stderr = opts.Stderr
		}
	}
	return mcpSpecPlan{configured: configured, extra: extra, enabled: enabled, alwaysLoad: alwaysLoad, autoConnect: autoConnect}
}

// specsForEntries maps configured entries to specs, each against the root that
// owns it: a daemon-level server is one process for every runtime and is
// described against the daemon root, while a project server follows this
// runtime's root. Every entry-to-spec mapping that feeds the capability runtime
// must come through here — an inventory that anchored an identity server at the
// runtime root would disagree with the client the daemon host registered, and
// use_capability would refuse every call as an identity mismatch.
func specsForEntries(entries []config.PluginEntry, opts Options, root string, specOptions pluginspec.Options) []plugin.Spec {
	var identity, project []config.PluginEntry
	for _, e := range entries {
		if e.IdentityScoped() {
			identity = append(identity, e)
			continue
		}
		project = append(project, e)
	}
	specs := pluginspec.ForRootWithOptions(project, root, specOptions)
	if len(identity) > 0 {
		daemonRoot := daemonSpecRoot(opts, root)
		specs = append(specs, pluginspec.ForRootWithOptions(identity, daemonRoot, daemonSpecOptions(daemonRoot, specOptions))...)
	}
	return specs
}

// configuredSpecs maps the enabled entries to specs. A daemon-level server is
// translated against the daemon's own root, not the runtime's: the hub hands
// one process to every runtime, and a spec that named the first runtime's
// folder, state directory and launch manager would make the second runtime's
// ToolsForSpec refuse that client and start a duplicate.
func configuredSpecs(autoStart []config.PluginEntry, extra []plugin.Spec, opts Options, root string, specOptions pluginspec.Options) []plugin.Spec {
	specs := specsForEntries(autoStart, opts, root, specOptions)
	// A server the host session named wins over the config entry of the same
	// name, as it always has; without this the name would register twice.
	return withoutSpecs(specs, extra)
}

// IdentitySpecs translates the daemon-level servers of cfg for a daemon whose
// home is home, without building a runtime. It is what the serve hub prewarms:
// the servers must be up before the first session opens, and they must be
// described exactly as a runtime build will describe them, or the runtime
// refuses the prewarmed client and starts a second process.
//
// include narrows the set (nil keeps every identity server), so a caller can
// warm one server by name.
func IdentitySpecs(cfg *config.Config, home string, include func(config.PluginEntry) bool) []plugin.Spec {
	if cfg == nil {
		return nil
	}
	opts := Options{Home: home}
	root := daemonSpecRoot(opts, home)
	identity := enabledIdentity(cfg, root)
	if include != nil {
		kept := identity[:0]
		for _, e := range identity {
			if include(e) {
				kept = append(kept, e)
			}
		}
		identity = kept
	}
	if len(identity) == 0 {
		return nil
	}
	specOptions := pluginspec.Options{
		DefaultStartupTimeout: time.Duration(cfg.MCPStartupTimeoutSeconds()) * time.Second,
		DefaultCallTimeout:    time.Duration(cfg.MCPCallTimeoutSeconds()) * time.Second,
		LaunchManager:         mcplaunch.ForWorkspace(home, root),
		ConfigSource:          "workspace_config",
		StateHome:             home,
		WriterRoots:           []string{root},
		WritableRoots:         []string{root},
		PackageOwners:         pluginspec.PackageOwners(cfg),
	}
	return pluginspec.ForRootWithOptions(identity, root, daemonSpecOptions(root, specOptions))
}

// enabledIdentity is the daemon-level subset of cfg that is on for root. Both
// the daemon's prewarm and every runtime build resolve it through here, against
// the daemon root, so a server the owner disabled stays off on both sides and a
// project override cannot make the daemon start something the prewarm skipped.
func enabledIdentity(cfg *config.Config, root string) []config.PluginEntry {
	var identity []config.PluginEntry
	for _, e := range cfg.EnabledPlugins(root, config.DefaultActivationStore()) {
		if e.IdentityScoped() {
			identity = append(identity, e)
		}
	}
	return identity
}

// daemonSpecRoot is the folder an identity server is described against. The
// daemon's home is where the process belongs — it outlives every project — and
// falling back to the runtime root keeps a single-runtime build unchanged when
// the caller named no home.
func daemonSpecRoot(opts Options, root string) string {
	if home := strings.TrimSpace(opts.roots().Home()); home != "" {
		return home
	}
	return root
}

// daemonSpecOptions keeps the launch policy of a runtime but re-anchors what
// points at a folder — the launch manager, the workspace guard and the state
// tree — onto the daemon root, so two runtimes describe one process.
func daemonSpecOptions(daemonRoot string, specOptions pluginspec.Options) pluginspec.Options {
	out := specOptions
	if daemonRoot == "" {
		return out
	}
	out.LaunchManager = mcplaunch.ForWorkspace(daemonRoot, daemonRoot)
	out.WritableRoots = []string{daemonRoot}
	out.WriterRoots = []string{daemonRoot}
	out.ForbidReadRoots = nil
	return out
}

// splitPlanByScope separates the servers the daemon owns from the ones this
// runtime owns. With no daemon host every server stays with the runtime, which
// is what single-host frontends have always done.
func splitPlanByScope(plan mcpSpecPlan, daemonOwned bool) (identity, project mcpSpecPlan) {
	if !daemonOwned {
		return mcpSpecPlan{}, plan
	}
	identity = mcpSpecPlan{
		enabled:     map[string]bool{},
		alwaysLoad:  map[string]bool{},
		autoConnect: map[string]bool{},
	}
	project = mcpSpecPlan{
		enabled:     map[string]bool{},
		alwaysLoad:  map[string]bool{},
		autoConnect: map[string]bool{},
	}
	take := func(dst *mcpSpecPlan, s plugin.Spec) {
		if s.Scope == plugin.ScopeIdentity {
			dst.alwaysLoad[s.Name] = plan.alwaysLoad[s.Name]
			dst.autoConnect[s.Name] = plan.autoConnect[s.Name]
			dst.enabled[s.Name] = plan.enabled[s.Name]
			dst.configured = append(dst.configured, s)
			return
		}
		project.alwaysLoad[s.Name] = plan.alwaysLoad[s.Name]
		project.autoConnect[s.Name] = plan.autoConnect[s.Name]
		project.enabled[s.Name] = plan.enabled[s.Name]
		project.configured = append(project.configured, s)
	}
	for _, s := range plan.configured {
		take(&identity, s)
	}
	// Host-session extras are always this runtime's: a daemon-level server is
	// declared in config, never named by a session.
	project.extra = plan.extra
	for _, s := range plan.extra {
		project.enabled[s.Name] = plan.enabled[s.Name]
		project.alwaysLoad[s.Name] = plan.alwaysLoad[s.Name]
		project.autoConnect[s.Name] = plan.autoConnect[s.Name]
	}
	return identity, project
}

// identityServerNames lists the daemon-level servers, for the capability
// runtime's name-to-host routing.
func identityServerNames(plan mcpSpecPlan) []string {
	names := make([]string, 0, len(plan.configured))
	for _, s := range plan.configured {
		if s.Scope == plugin.ScopeIdentity {
			names = append(names, s.Name)
		}
	}
	return names
}
