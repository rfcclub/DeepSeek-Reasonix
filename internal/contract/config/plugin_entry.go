package config

import "strings"

// PluginEntry declares an external MCP server. Type selects the transport:
// "stdio" (default) launches Command/Args/Env as a subprocess; "http"
// (a.k.a. streamable-http) and "sse" connect to a remote URL with optional
// static Headers. String fields support ${VAR} / ${VAR:-default} expansion so
// secrets (bearer tokens, keys) come from the environment, not the file. The
// fields mirror Claude Code's mcpServers spec, so entries can come from either
// reasonix.toml's [[plugins]] or a project-root .mcp.json (see loadMCPJSON).
type PluginEntry struct {
	Name    string            `toml:"name"`
	Type    string            `toml:"type"` // "stdio" (default) | "http" | "sse"
	Command string            `toml:"command"`
	Args    []string          `toml:"args"`
	Env     map[string]string `toml:"env"`
	URL     string            `toml:"url"`
	Headers map[string]string `toml:"headers"`
	// DisabledTools excludes exact raw names returned by this server in tools/list.
	DisabledTools []string `toml:"disabled_tools"`
	// StartupTimeoutSeconds overrides [tools].mcp_startup_timeout_seconds for
	// initialize + tools/list. Zero keeps the global/default cap.
	StartupTimeoutSeconds int `toml:"startup_timeout_seconds"`
	// CallTimeoutSeconds overrides the default per-call deadline for this MCP
	// server. Zero falls back to [tools].mcp_call_timeout_seconds.
	CallTimeoutSeconds int `toml:"call_timeout_seconds"`
	// ToolTimeoutSeconds overrides the per-call deadline for raw MCP tool names
	// from this server. Keys are server-local tool names, not model-visible
	// mcp__server__tool names.
	ToolTimeoutSeconds map[string]int `toml:"tool_timeout_seconds"`
	// OAuthAllowMissingPKCEMetadata lets OAuth proceed with an authorization
	// server that does not advertise code_challenge_methods_supported. PKCE
	// S256 is still sent; it is honoured only from a user-authorized source.
	OAuthAllowMissingPKCEMetadata bool `toml:"oauth_allow_missing_pkce_metadata"`
	// Concurrency is "parallel" (default) or "serial"; see SPEC 3.16.
	Concurrency string `toml:"concurrency"`
	// AutoStart controls whether the server connects during session startup.
	// Nil preserves historical behavior: configured servers start automatically.
	AutoStart *bool `toml:"auto_start"`
	// Load is "always" to put this server's tools in the provider schema from
	// session start, or empty/"deferred" to reach them through use_capability.
	// A [tools.mcp_load] entry for the server overrides it; see MCPAlwaysLoad.
	Load string `toml:"load"`
	// Scope is "identity" for a server that carries the daemon's identity (mesh,
	// Telegram, memory). Such servers run once per daemon, are shared by every
	// runtime and start with the daemon; empty or any other value keeps the
	// server project-level, owned by one root. Defaulting to project is
	// deliberate: a mis-typed key must not move a server between projects.
	Scope string `toml:"scope"`
	// Tier is retired: loading strips it from every config file it reads.
	Tier         string          `toml:"tier"`
	Source       MCPConfigSource `toml:"-" json:"-"`
	expansionEnv map[string]string
}

// PluginScopeIdentity marks a server that carries the daemon's identity rather
// than a project's tools; see PluginEntry.Scope.
const PluginScopeIdentity = "identity"

// IdentityScoped reports whether this server runs once per daemon instead of
// once per runtime.
func (p PluginEntry) IdentityScoped() bool {
	return strings.EqualFold(strings.TrimSpace(p.Scope), PluginScopeIdentity)
}

// splitPluginsByScope partitions entries into the daemon-level and project-level
// sets, keeping declaration order inside each. Anything that is not identity is
// project, so an unclassified server can never leak across folders.
func splitPluginsByScope(entries []PluginEntry) (identity, project []PluginEntry) {
	for _, e := range entries {
		if e.IdentityScoped() {
			identity = append(identity, e)
			continue
		}
		project = append(project, e)
	}
	return identity, project
}
