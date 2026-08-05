package lock_test

import (
	"path/filepath"
	"testing"

	"workspace/pkg/lock"
)

func TestLockAcquireAndRelease(t *testing.T) {
	tmpDir := t.TempDir()
	lockPath := filepath.Join(tmpDir, ".workspace.lock")

	l1, err := lock.Acquire(lockPath)
	if err != nil {
		t.Fatalf("failed acquiring initial lock: %v", err)
	}

	// Second attempt should fail with lock contention
	_, err = lock.Acquire(lockPath)
	if err == nil {
		t.Fatalf("expected lock contention error, got nil")
	}

	// Release first lock
	if err := l1.Release(); err != nil {
		t.Fatalf("failed releasing lock: %v", err)
	}

	// Now acquisition should succeed
	l2, err := lock.Acquire(lockPath)
	if err != nil {
		t.Fatalf("failed acquiring lock after release: %v", err)
	}
	_ = l2.Release()
}
