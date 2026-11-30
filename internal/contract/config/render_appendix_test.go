package config

// Ported from reasonixia (1.x) commit d0675ee21.

import (
	"strings"
	"testing"
)

func TestRenderTOMLSystemPromptAppendix(t *testing.T) {
	isolateUserConfigHome(t)
	cfg := Default()
	cfg.Agent.SystemPromptAppendix = "You are a test agent."
	cfg.Agent.SystemPromptAppendixFile = "prompts/agent.md"

	out := RenderTOMLForScope(cfg, RenderScopeFull)
	if !strings.Contains(out, `system_prompt_appendix = """`) {
		t.Fatalf("rendered TOML should contain system_prompt_appendix:\n%s", out)
	}
	if !strings.Contains(out, "You are a test agent.") {
		t.Fatalf("rendered TOML should contain the appendix content:\n%s", out)
	}
	if !strings.Contains(out, `system_prompt_appendix_file = "prompts/agent.md"`) {
		t.Fatalf("rendered TOML should contain system_prompt_appendix_file:\n%s", out)
	}
}

func TestRenderTOMLSystemPromptAppendixOmitted(t *testing.T) {
	isolateUserConfigHome(t)
	cfg := Default()
	// Both fields unset — should only appear as comments.
	out := RenderTOMLForScope(cfg, RenderScopeFull)
	agentLines := extractSectionLines(out, "[agent]")
	for _, line := range agentLines {
		trimmed := strings.TrimSpace(line)
		if strings.HasPrefix(trimmed, "system_prompt_appendix") && !strings.HasPrefix(trimmed, "#") {
			t.Fatalf("unset appendix fields should be commented out, got: %s", line)
		}
	}
}

func TestRenderTOMLProjectDeltaIncludesAppendix(t *testing.T) {
	isolateUserConfigHome(t)
	cfg := Default()
	cfg.Agent.SystemPromptAppendix = "Delta appendix content."
	cfg.Agent.SystemPromptAppendixFile = "identity.md"

	delta := RenderTOMLProjectDelta(cfg)
	if !strings.Contains(delta, "system_prompt_appendix") {
		t.Fatalf("project delta should include system_prompt_appendix:\n%s", delta)
	}
	if !strings.Contains(delta, "system_prompt_appendix_file") {
		t.Fatalf("project delta should include system_prompt_appendix_file:\n%s", delta)
	}
}
