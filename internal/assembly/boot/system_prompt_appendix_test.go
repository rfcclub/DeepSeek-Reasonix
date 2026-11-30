package boot

// Ported from reasonixia 1.x (d0675ee21): the identity appendix, from inline
// config, a workspace file, or the launcher path in Options.AppendixFile.

import (
	"context"
	"path/filepath"
	"strings"
	"testing"
)

func TestBuildSystemPromptAppendixInline(t *testing.T) {
	isolateConfigHome(t)
	dir := robustTempDir(t)
	t.Chdir(dir)

	writeFile(t, dir, "reasonix.toml", `
default_model = "test-model"

[agent]
system_prompt = "BASE PROMPT"
system_prompt_appendix = "You are a test agent."

[[providers]]
name = "test-model"
kind = "openai"
base_url = "https://example.invalid"
model = "x"
api_key_env = "REASONIX_TEST_KEY_UNSET"
`)

	ctrl, err := Build(context.Background(), Options{})
	if err != nil {
		t.Fatalf("Build: %v", err)
	}
	defer ctrl.Close()

	sys := systemMessage(ctrl.History())
	if !strings.Contains(sys, "BASE PROMPT") {
		t.Fatalf("base prompt missing:\n%s", sys)
	}
	if !strings.Contains(sys, "You are a test agent.") {
		t.Fatalf("inline appendix missing from system message:\n%s", sys)
	}
	// Appendix must come after the base prompt.
	if strings.Index(sys, "You are a test agent") < strings.Index(sys, "BASE PROMPT") {
		t.Fatalf("appendix should follow the base prompt:\n%s", sys)
	}
}

func TestBuildSystemPromptAppendixEmpty(t *testing.T) {
	isolateConfigHome(t)
	dir := robustTempDir(t)
	t.Chdir(dir)

	writeFile(t, dir, "reasonix.toml", `
default_model = "test-model"

[agent]
system_prompt = "BASE PROMPT"

[[providers]]
name = "test-model"
kind = "openai"
base_url = "https://example.invalid"
model = "x"
api_key_env = "REASONIX_TEST_KEY_UNSET"
`)

	ctrl, err := Build(context.Background(), Options{})
	if err != nil {
		t.Fatalf("Build: %v", err)
	}
	defer ctrl.Close()

	sys := systemMessage(ctrl.History())
	if !strings.Contains(sys, "BASE PROMPT") {
		t.Fatalf("base prompt missing:\n%s", sys)
	}
	// No appendix content should be present.
	if strings.Contains(sys, "You are a test agent") {
		t.Fatalf("unexpected appendix content in system message:\n%s", sys)
	}
}

func TestBuildSystemPromptAppendixEmptyWhitespaceFile(t *testing.T) {
	isolateConfigHome(t)
	dir := robustTempDir(t)
	t.Chdir(dir)

	// A whitespace-only appendix file must leave the cache-stable prompt
	// byte-identical (trimmed) to a build with no appendix at all.
	writeFile(t, dir, "prompts/agent.md", "   \n\t\n  ")
	writeFile(t, dir, "reasonix.toml", `
default_model = "test-model"

[agent]
system_prompt = "BASE PROMPT"
system_prompt_appendix_file = "prompts/agent.md"

[[providers]]
name = "test-model"
kind = "openai"
base_url = "https://example.invalid"
model = "x"
api_key_env = "REASONIX_TEST_KEY_UNSET"
`)

	withAppendix, err := Build(context.Background(), Options{})
	if err != nil {
		t.Fatalf("Build: %v", err)
	}
	sysWith := strings.TrimSpace(systemMessage(withAppendix.History()))
	withAppendix.Close()

	// Rewrite the same dir without the appendix file and rebuild.
	writeFile(t, dir, "reasonix.toml", `
default_model = "test-model"

[agent]
system_prompt = "BASE PROMPT"

[[providers]]
name = "test-model"
kind = "openai"
base_url = "https://example.invalid"
model = "x"
api_key_env = "REASONIX_TEST_KEY_UNSET"
`)
	withoutAppendix, err := Build(context.Background(), Options{})
	if err != nil {
		t.Fatalf("Build without appendix: %v", err)
	}
	sysWithout := strings.TrimSpace(systemMessage(withoutAppendix.History()))
	withoutAppendix.Close()

	if !strings.Contains(sysWith, "BASE PROMPT") {
		t.Fatalf("base prompt missing:\n%s", sysWith)
	}
	if sysWith != sysWithout {
		t.Fatalf("whitespace-only appendix changed the system message:\n--- with whitespace appendix ---\n%s\n\n--- without appendix ---\n%s", sysWith, sysWithout)
	}
}

func TestBuildSystemPromptAppendixFile(t *testing.T) {
	isolateConfigHome(t)
	dir := robustTempDir(t)
	t.Chdir(dir)

	writeFile(t, dir, "prompts/agent.md", "# Agent Identity\nYou are a test agent.")
	writeFile(t, dir, "reasonix.toml", `
default_model = "test-model"

[agent]
system_prompt = "BASE PROMPT"
system_prompt_appendix_file = "prompts/agent.md"

[[providers]]
name = "test-model"
kind = "openai"
base_url = "https://example.invalid"
model = "x"
api_key_env = "REASONIX_TEST_KEY_UNSET"
`)

	ctrl, err := Build(context.Background(), Options{})
	if err != nil {
		t.Fatalf("Build: %v", err)
	}
	defer ctrl.Close()

	sys := systemMessage(ctrl.History())
	if !strings.Contains(sys, "You are a test agent.") {
		t.Fatalf("file appendix content missing from system message:\n%s", sys)
	}
	if strings.Index(sys, "test agent") < strings.Index(sys, "BASE PROMPT") {
		t.Fatalf("file appendix should follow the base prompt:\n%s", sys)
	}
}

func TestBuildSystemPromptAppendixFileRelativePath(t *testing.T) {
	isolateConfigHome(t)
	dir := robustTempDir(t)
	t.Chdir(dir)

	// Create a subdirectory structure to verify relative resolution.
	writeFile(t, dir, "identity/agent.md", "Relative path identity content.")
	writeFile(t, dir, "reasonix.toml", `
default_model = "test-model"

[agent]
system_prompt = "BASE PROMPT"
system_prompt_appendix_file = "identity/agent.md"

[[providers]]
name = "test-model"
kind = "openai"
base_url = "https://example.invalid"
model = "x"
api_key_env = "REASONIX_TEST_KEY_UNSET"
`)

	ctrl, err := Build(context.Background(), Options{})
	if err != nil {
		t.Fatalf("Build: %v", err)
	}
	defer ctrl.Close()

	sys := systemMessage(ctrl.History())
	if !strings.Contains(sys, "Relative path identity content.") {
		t.Fatalf("relative path appendix not resolved correctly:\n%s", sys)
	}
}

func TestBuildSystemPromptAppendixFileMissing(t *testing.T) {
	isolateConfigHome(t)
	dir := robustTempDir(t)
	t.Chdir(dir)

	writeFile(t, dir, "reasonix.toml", `
default_model = "test-model"

[agent]
system_prompt = "BASE PROMPT"
system_prompt_appendix_file = "nonexistent.md"

[[providers]]
name = "test-model"
kind = "openai"
base_url = "https://example.invalid"
model = "x"
api_key_env = "REASONIX_TEST_KEY_UNSET"
`)

	_, err := Build(context.Background(), Options{})
	if err == nil {
		t.Fatal("expected error for missing appendix file, got nil")
	}
	if !strings.Contains(err.Error(), "nonexistent.md") {
		t.Fatalf("error should mention the missing file path, got: %v", err)
	}
}

func TestBuildSystemPromptAppendixEnvOverride(t *testing.T) {
	isolateConfigHome(t)
	dir := robustTempDir(t)
	t.Chdir(dir)

	// Config points to one file, env var overrides to another.
	writeFile(t, dir, "config-identity.md", "Config identity (should NOT appear).")
	writeFile(t, dir, "env-identity.md", "Env identity (SHOULD appear).")
	writeFile(t, dir, "reasonix.toml", `
default_model = "test-model"

[agent]
system_prompt = "BASE PROMPT"
system_prompt_appendix_file = "config-identity.md"

[[providers]]
name = "test-model"
kind = "openai"
base_url = "https://example.invalid"
model = "x"
api_key_env = "REASONIX_TEST_KEY_UNSET"
`)

	envFile := filepath.Join(dir, "env-identity.md")

	ctrl, err := Build(context.Background(), Options{AppendixFile: envFile})
	if err != nil {
		t.Fatalf("Build: %v", err)
	}
	defer ctrl.Close()

	sys := systemMessage(ctrl.History())
	if !strings.Contains(sys, "Env identity (SHOULD appear).") {
		t.Fatalf("env override appendix missing:\n%s", sys)
	}
	if strings.Contains(sys, "Config identity (should NOT appear).") {
		t.Fatalf("config file should have been overridden by env var:\n%s", sys)
	}
}

func TestBuildSystemPromptAppendixEnvMissing(t *testing.T) {
	isolateConfigHome(t)
	dir := robustTempDir(t)
	t.Chdir(dir)

	writeFile(t, dir, "reasonix.toml", `
default_model = "test-model"

[agent]
system_prompt = "BASE PROMPT"

[[providers]]
name = "test-model"
kind = "openai"
base_url = "https://example.invalid"
model = "x"
api_key_env = "REASONIX_TEST_KEY_UNSET"
`)

	envFile := filepath.Join(dir, "missing-env-file.md")

	_, err := Build(context.Background(), Options{AppendixFile: envFile})
	if err == nil {
		t.Fatal("expected error for missing env appendix file, got nil")
	}
	if !strings.Contains(err.Error(), "missing-env-file.md") {
		t.Fatalf("error should mention the missing file, got: %v", err)
	}
}

func TestBuildSystemPromptAppendixBothFileAndInline(t *testing.T) {
	isolateConfigHome(t)
	dir := robustTempDir(t)
	t.Chdir(dir)

	writeFile(t, dir, "identity.md", "File appendix content.")
	writeFile(t, dir, "reasonix.toml", `
default_model = "test-model"

[agent]
system_prompt = "BASE PROMPT"
system_prompt_appendix = "Inline appendix content."
system_prompt_appendix_file = "identity.md"

[[providers]]
name = "test-model"
kind = "openai"
base_url = "https://example.invalid"
model = "x"
api_key_env = "REASONIX_TEST_KEY_UNSET"
`)

	ctrl, err := Build(context.Background(), Options{})
	if err != nil {
		t.Fatalf("Build: %v", err)
	}
	defer ctrl.Close()

	sys := systemMessage(ctrl.History())
	if !strings.Contains(sys, "File appendix content.") {
		t.Fatalf("file appendix missing:\n%s", sys)
	}
	if !strings.Contains(sys, "Inline appendix content.") {
		t.Fatalf("inline appendix missing:\n%s", sys)
	}
	// File appendix comes before inline appendix (deterministic ordering).
	if strings.Index(sys, "File appendix content.") > strings.Index(sys, "Inline appendix content.") {
		t.Fatalf("file appendix should precede inline appendix:\n%s", sys)
	}
}

// A project config must not reach outside its workspace: an untrusted checkout
// could otherwise pull any readable file into the prompt sent to the provider.
func TestBuildSystemPromptAppendixFileRejectsAbsoluteConfigPath(t *testing.T) {
	isolateConfigHome(t)
	dir := robustTempDir(t)
	t.Chdir(dir)
	outside := robustTempDir(t)
	writeFile(t, outside, "secret.md", "OUTSIDE CONTENT")
	writeFile(t, dir, "reasonix.toml", `
default_model = "test-model"

[agent]
system_prompt = "BASE PROMPT"
system_prompt_appendix_file = "`+filepath.ToSlash(filepath.Join(outside, "secret.md"))+`"

[[providers]]
name = "test-model"
kind = "openai"
base_url = "https://example.invalid"
model = "x"
api_key_env = "REASONIX_TEST_KEY_UNSET"
`)
	ctrl, err := Build(context.Background(), Options{})
	if err == nil {
		defer ctrl.Close()
		if strings.Contains(systemMessage(ctrl.History()), "OUTSIDE CONTENT") {
			t.Fatal("an absolute appendix path from config was read into the prompt")
		}
		t.Fatal("Build should refuse an absolute system_prompt_appendix_file from config")
	}
	if !strings.Contains(err.Error(), "system_prompt_appendix_file") {
		t.Fatalf("error should name the setting, got %v", err)
	}
}

func TestBuildSystemPromptAppendixFileRejectsEscapingRelativePath(t *testing.T) {
	isolateConfigHome(t)
	dir := robustTempDir(t)
	t.Chdir(dir)
	writeFile(t, dir, "reasonix.toml", `
default_model = "test-model"

[agent]
system_prompt = "BASE PROMPT"
system_prompt_appendix_file = "../outside.md"

[[providers]]
name = "test-model"
kind = "openai"
base_url = "https://example.invalid"
model = "x"
api_key_env = "REASONIX_TEST_KEY_UNSET"
`)
	if ctrl, err := Build(context.Background(), Options{}); err == nil {
		ctrl.Close()
		t.Fatal("Build should refuse a system_prompt_appendix_file that leaves the workspace")
	}
}

// The appendix is the last block of the cache-stable prefix: it follows the
// skill index, so identity text is never split by later sections.
func TestBuildSystemPromptAppendixIsLast(t *testing.T) {
	isolateConfigHome(t)
	dir := robustTempDir(t)
	t.Chdir(dir)
	writeFile(t, dir, "reasonix.toml", `
default_model = "test-model"

[agent]
system_prompt = "BASE PROMPT"
system_prompt_appendix = "APPENDIX TAIL"

[[providers]]
name = "test-model"
kind = "openai"
base_url = "https://example.invalid"
model = "x"
api_key_env = "REASONIX_TEST_KEY_UNSET"
`)
	ctrl, err := Build(context.Background(), Options{})
	if err != nil {
		t.Fatalf("Build: %v", err)
	}
	defer ctrl.Close()
	sys := strings.TrimSpace(systemMessage(ctrl.History()))
	if !strings.HasSuffix(sys, "APPENDIX TAIL") {
		t.Fatalf("appendix should end the system message, got tail:\n%s", sys[max(0, len(sys)-300):])
	}
}
