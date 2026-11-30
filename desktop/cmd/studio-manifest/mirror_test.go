package main

import (
	"errors"
	"os"
	"path/filepath"
	"testing"

	"reasonix/internal/base/testenv"
	"reasonix/internal/platform/endpoint"
	"reasonix/internal/platform/update"
)

// With no mirror, a manifest that would name mirror addresses refuses instead of
// writing host-less URLs into latest.json.
func TestAMirroredManifestRefusesWithoutAMirror(t *testing.T) {
	t.Setenv("GITHUB_REPOSITORY", "esengine/DeepSeek-Reasonix")
	signedDeltas := func(t *testing.T) string {
		deltaDir := testenv.TempDir(t)
		platform := filepath.Join(deltaDir, "windows-amd64")
		if err := os.MkdirAll(platform, 0o755); err != nil {
			t.Fatal(err)
		}
		for _, name := range []string{update.DeltaIndexName, update.DeltaIndexName + ".minisig"} {
			if err := os.WriteFile(filepath.Join(platform, name), []byte("x"), 0o644); err != nil {
				t.Fatal(err)
			}
		}
		return deltaDir
	}
	for _, tc := range []struct {
		name     string
		mirrored bool
		deltas   bool
	}{
		{"mirrored", true, false},
		{"deltas", false, true},
		{"mirrored with deltas", true, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			dir := testenv.TempDir(t)
			if err := os.WriteFile(filepath.Join(dir, "ReasonixStudio-windows-amd64-installer.exe"), []byte("x"), 0o644); err != nil {
				t.Fatal(err)
			}
			deltaDir := ""
			if tc.deltas {
				deltaDir = signedDeltas(t)
			}
			err := run(dir, "v0.1.0", "studio-v0.1.0", deltaDir, tc.mirrored)
			if !errors.Is(err, endpoint.ErrUnavailable) {
				t.Fatalf("run = %v, want endpoint.ErrUnavailable", err)
			}
			if _, err := os.Stat(filepath.Join(dir, "latest.json")); !errors.Is(err, os.ErrNotExist) {
				t.Fatalf("latest.json was written for a refused release: %v", err)
			}
		})
	}
}
