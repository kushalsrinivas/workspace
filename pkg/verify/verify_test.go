package verify_test

import (
	"os"
	"path/filepath"
	"testing"

	"workspace/pkg/verify"
)

func TestCompareTrees(t *testing.T) {
	tmpDir := t.TempDir()
	srcDir := filepath.Join(tmpDir, "src")
	dstDir := filepath.Join(tmpDir, "dst")

	_ = os.MkdirAll(filepath.Join(srcDir, "sub"), 0755)
	_ = os.MkdirAll(filepath.Join(dstDir, "sub"), 0755)

	_ = os.WriteFile(filepath.Join(srcDir, "file1.txt"), []byte("hello world"), 0644)
	_ = os.WriteFile(filepath.Join(srcDir, "sub", "file2.txt"), []byte("foo bar"), 0644)

	_ = os.WriteFile(filepath.Join(dstDir, "file1.txt"), []byte("hello world"), 0644)
	_ = os.WriteFile(filepath.Join(dstDir, "sub", "file2.txt"), []byte("foo bar"), 0644)

	// Standard comparison
	if err := verify.CompareTrees(srcDir, dstDir, false); err != nil {
		t.Errorf("CompareTrees failed on identical directories: %v", err)
	}

	// Paranoid comparison
	if err := verify.CompareTrees(srcDir, dstDir, true); err != nil {
		t.Errorf("Paranoid CompareTrees failed on identical directories: %v", err)
	}

	// Corrupt one file in dst
	_ = os.WriteFile(filepath.Join(dstDir, "file1.txt"), []byte("hello corrupt"), 0644)

	if err := verify.CompareTrees(srcDir, dstDir, true); err == nil {
		t.Errorf("expected checksum verification failure on corrupt file, got nil")
	}
}
