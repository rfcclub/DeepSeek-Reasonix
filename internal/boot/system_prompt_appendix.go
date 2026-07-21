package boot

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"reasonix/internal/config"
)

// appendixFileEnv overrides the configured appendix path so a launcher can pin
// identity text without editing config.toml.
const appendixFileEnv = "REASONIX_APPENDIX_FILE"

// resolveSystemPromptAppendix returns the identity text appended to the pinned
// system message: the appendix file's content (env path wins over config), then
// the inline appendix. Both are trimmed; empty parts contribute nothing.
func resolveSystemPromptAppendix(cfg *config.Config, root string) (string, error) {
	path := cfg.Agent.SystemPromptAppendixFile
	if envFile := os.Getenv(appendixFileEnv); envFile != "" {
		path = envFile
	}
	var parts []string
	if path != "" {
		if !filepath.IsAbs(path) {
			path = filepath.Join(root, path)
		}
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
