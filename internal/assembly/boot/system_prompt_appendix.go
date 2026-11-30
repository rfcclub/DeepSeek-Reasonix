package boot

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"reasonix/internal/contract/config"
)

// AppendixFileEnv names the launcher's appendix path. Hosts read it into
// Options.AppendixFile; the kernel never reads the process environment.
const AppendixFileEnv = "REASONIX_APPENDIX_FILE"

// resolveSystemPromptAppendix returns the appendix file's text, then the inline
// appendix. The launcher's env path may be anywhere; a config path must stay in
// the workspace, so a checkout cannot pull other files into the prompt.
func resolveSystemPromptAppendix(cfg *config.Config, root, launcherFile string) (string, error) {
	path := ""
	if envFile := strings.TrimSpace(launcherFile); envFile != "" {
		path = envFile
		if !filepath.IsAbs(path) {
			path = filepath.Join(root, path)
		}
	} else if configured := strings.TrimSpace(cfg.Agent.SystemPromptAppendixFile); configured != "" {
		resolved, err := workspaceAppendixPath(root, configured)
		if err != nil {
			return "", err
		}
		path = resolved
	}
	var parts []string
	if path != "" {
		data, err := os.ReadFile(path)
		if err != nil {
			return "", fmt.Errorf("system_prompt_appendix_file: %w", err)
		}
		if s := strings.TrimSpace(string(data)); s != "" {
			parts = append(parts, s)
		}
	}
	if s := strings.TrimSpace(cfg.Agent.SystemPromptAppendix); s != "" {
		parts = append(parts, s)
	}
	return strings.Join(parts, "\n\n"), nil
}

// workspaceAppendixPath resolves a configured appendix path against root and
// refuses one that is absolute or climbs out of the workspace.
func workspaceAppendixPath(root, configured string) (string, error) {
	if filepath.IsAbs(configured) {
		return "", fmt.Errorf("system_prompt_appendix_file %q must be a relative path within the workspace (use %s for a path outside it)", configured, AppendixFileEnv)
	}
	absRoot, err := filepath.Abs(root)
	if err != nil {
		return "", fmt.Errorf("system_prompt_appendix_file: %w", err)
	}
	joined := filepath.Join(absRoot, configured)
	rel, err := filepath.Rel(absRoot, joined)
	if err != nil || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
		return "", fmt.Errorf("system_prompt_appendix_file %q must stay within the workspace", configured)
	}
	return joined, nil
}
