package main

import (
	"os"
	"path/filepath"
	"testing"

	"reasonix/internal/base/testenv"
	"reasonix/internal/platform/update"
)

// An unsigned delta index fails the release instead of being offered, and the
// chunk store is never listed as a platform. Whether deltas are listed at all
// is run's decision (mirror_test.go): with no mirror, it refuses first.
func TestDeltasListOnlySignedPlatformIndexes(t *testing.T) {
	deltaDir := testenv.TempDir(t)
	platform := filepath.Join(deltaDir, "windows-amd64")
	if err := os.MkdirAll(filepath.Join(deltaDir, "chunks"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(platform, 0o755); err != nil {
		t.Fatal(err)
	}
	index := filepath.Join(platform, update.DeltaIndexName)
	if err := os.WriteFile(index, []byte("index bytes"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := deltas(deltaDir, "studio-v0.1.0"); err == nil {
		t.Fatal("an unsigned delta index was listed")
	}
	if err := os.WriteFile(index+".minisig", []byte("sig"), 0o644); err != nil {
		t.Fatal(err)
	}
	got, err := deltas(deltaDir, "studio-v0.1.0")
	if err != nil {
		t.Fatalf("deltas: %v", err)
	}
	d, ok := got["windows-amd64"]
	if !ok || len(got) != 1 || d.Index.Size != 11 || d.Index.Sig != d.Index.URL+".minisig" || d.Chunks != update.StudioChunks {
		t.Fatalf("deltas = %+v", got)
	}
}
