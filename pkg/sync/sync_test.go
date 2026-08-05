package sync_test

import (
	"os"
	"path/filepath"
	"testing"

	"workspace/pkg/sync"
)

func TestSyncEngine(t *testing.T) {
	engine, err := sync.NewSyncEngine()
	if err != nil {
		t.Fatalf("failed creating sync engine: %v", err)
	}

	tmpDir := t.TempDir()
	srcDir := filepath.Join(tmpDir, "src")
	dstDir := filepath.Join(tmpDir, "dst")

	_ = os.MkdirAll(srcDir, 0755)
	_ = os.MkdirAll(dstDir, 0755)

	_ = os.WriteFile(filepath.Join(srcDir, "test.txt"), []byte("sync data"), 0644)

	opts := sync.SyncOptions{
		Direction: sync.DirectionArchive,
		DryRun:    false,
	}

	_, err = engine.Sync(srcDir, dstDir, opts)
	if err != nil {
		t.Fatalf("sync failed: %v", err)
	}

	syncedData, err := os.ReadFile(filepath.Join(dstDir, "test.txt"))
	if err != nil {
		t.Fatalf("failed reading synced file: %v", err)
	}

	if string(syncedData) != "sync data" {
		t.Errorf("expected 'sync data', got '%s'", string(syncedData))
	}
}
