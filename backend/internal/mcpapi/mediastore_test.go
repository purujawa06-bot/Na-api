package mcpapi

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestCleanupMediaDirRemovesOldFiles(t *testing.T) {
	dir := t.TempDir()
	old := filepath.Join(dir, "old.mp3")
	fresh := filepath.Join(dir, "fresh.mp3")
	if err := os.WriteFile(old, []byte("old"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(fresh, []byte("fresh"), 0o644); err != nil {
		t.Fatal(err)
	}
	// Make "old" look older than maxAge.
	past := time.Now().Add(-11 * time.Minute)
	if err := os.Chtimes(old, past, past); err != nil {
		t.Fatal(err)
	}
	// Make it read-only to simulate a stubborn file; cleanup should chmod+remove.
	if err := os.Chmod(old, 0o444); err != nil {
		t.Fatal(err)
	}

	cleanupMediaDir(dir, 10*time.Minute)

	if _, err := os.Stat(old); !os.IsNotExist(err) {
		t.Fatalf("old file should be deleted, stat err=%v", err)
	}
	if _, err := os.Stat(fresh); err != nil {
		t.Fatalf("fresh file should remain, stat err=%v", err)
	}
}

func TestForceRemoveFileMissingIsNil(t *testing.T) {
	if err := forceRemoveFile(filepath.Join(t.TempDir(), "missing.bin")); err != nil {
		t.Fatalf("missing file remove err=%v", err)
	}
}
