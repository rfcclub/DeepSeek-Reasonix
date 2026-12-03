package cli

import (
	"context"
	"io"
	"os"

	"reasonix/internal/assembly/boot"
	"reasonix/internal/contract/ablation"
	"reasonix/internal/contract/agentcomposition"
	"reasonix/internal/contract/event"
	"reasonix/internal/contract/provider"
	"reasonix/internal/contract/surface"
	"reasonix/internal/ext/plugin"
	"reasonix/internal/platform/browser"
	"reasonix/internal/platform/feedback"
	"reasonix/internal/session/control"
	"reasonix/internal/state/sessiontemp"
)

type cliBuildOverrides struct {
	AgentComposition string
	Composition      *agentcomposition.Binding
	NativeSurfaces   bool
	// Version marks a top-level session of a real installation, which is what
	// lets the assembly record a last-known-good config snapshot. Nested and
	// rebuild paths leave it empty; the snapshot is recorded once per process.
	Version              string
	Effort               *string
	PermissionAllow      []string
	AdditionalDirs       []string
	WorkspaceRoot        string
	HeadlessApprovalMode string
	GoalTurnsUnreachable bool
	Stderr               io.Writer
	DiagnosticSink       event.Sink
	OnSessionRecovered   func(control.SessionRecoveryInfo) error
	Ablation             ablation.Set
	// NewConversation marks an interactive start that is not resuming anything, so the user's default mode applies.
	NewConversation bool
	// SessionTemp carries the previous Controller's private temporary directory
	// manager across model/profile rebuilds so temporary files survive.
	SessionTemp *sessiontemp.Manager
	// BrowserSession carries the previous Controller's browser across the same
	// rebuilds, so its tabs stay open.
	BrowserSession *browser.Session
	// ProviderResolver routes model roles through a caller-owned catalog. A
	// bootstrapped serve sets the broker's; nil keeps the local config path.
	ProviderResolver provider.Resolver
	// IdentityHost is the daemon's plugin host. A serve frontend builds its
	// first pane before the hub exists, so it makes the host here and hands the
	// same one to the hub; nil keeps every server on this build's own host.
	IdentityHost *plugin.Host
}

func setupProfileWithOverrides(ctx context.Context, modelName string, maxStepsOverride int, requireKey bool, sink event.Sink, profile string, overrides cliBuildOverrides) (*control.Controller, error) {
	migrateMCPConfigForCLIWorkspace()
	opts := cliProfileBuildOptions(modelName, maxStepsOverride, requireKey, sink, profile, overrides)
	ctrl, err := boot.Build(ctx, opts)
	if err != nil && !requireKey && opts.Composition != nil && ctx.Err() == nil {
		return boot.BuildCompositionHistory(opts, err).Controller, nil
	}
	return ctrl, err
}

func cliProfileBuildOptions(modelName string, maxStepsOverride int, requireKey bool, sink event.Sink, profile string, overrides cliBuildOverrides) boot.Options {
	// profile is dual-write TokenMode; also set AgentPreset for the new path.
	return boot.Options{
		AgentComposition:     overrides.AgentComposition,
		Composition:          overrides.Composition,
		Version:              overrides.Version,
		Model:                modelName,
		MaxSteps:             maxStepsOverride,
		MaxStepsKey:          "--max-steps",
		RequireKey:           requireKey,
		Sink:                 sink,
		NativeSurfaces:       overrides.NativeSurfaces,
		AgentPreset:          boot.NormalizeAgentPreset(profile),
		TokenMode:            boot.NormalizeTokenMode(profile),
		SessionDir:           resolveCLISessionDirFor(overrides.WorkspaceRoot),
		WorkspaceRoot:        overrides.WorkspaceRoot,
		AppendixFile:         os.Getenv(boot.AppendixFileEnv),
		EffortOverride:       overrides.Effort,
		PermissionAllow:      overrides.PermissionAllow,
		AdditionalDirs:       overrides.AdditionalDirs,
		HeadlessApprovalMode: overrides.HeadlessApprovalMode,
		GoalTurnsUnreachable: overrides.GoalTurnsUnreachable,
		StatsSource:          surface.CLI,
		FeedbackSurface:      feedback.SurfaceTUI,
		Stderr:               overrides.Stderr,
		DiagnosticSink:       overrides.DiagnosticSink,
		OnSessionRecovered:   overrides.OnSessionRecovered,
		Ablation:             overrides.Ablation,
		NewConversation:      overrides.NewConversation,
		SessionTemp:          overrides.SessionTemp,
		BrowserSession:       overrides.BrowserSession,
		ProviderResolver:     overrides.ProviderResolver,
		IdentityHost:         overrides.IdentityHost,
	}
}

// runBuildOverrides assembles the headless `run` build. It executes one task and
// exits, so nothing in this path can reach SetGoal and goal-only tools are left
// out of the provider schema.
func runBuildOverrides(effort *string, allow, dirs []string, workspaceRoot, approval string,
	onRecovered func(control.SessionRecoveryInfo) error, ablated ablation.Set) cliBuildOverrides {
	return cliBuildOverrides{
		Effort:               effort,
		PermissionAllow:      allow,
		AdditionalDirs:       dirs,
		WorkspaceRoot:        workspaceRoot,
		HeadlessApprovalMode: approval,
		GoalTurnsUnreachable: true,
		OnSessionRecovered:   onRecovered,
		Ablation:             ablated,
	}
}
