package git_test

import (
	"os"
	"os/exec"
	"path/filepath"
	"testing"

	"workspace/pkg/git"
)

func TestGitStatus(t *testing.T) {
	tmpDir := t.TempDir()

	// Initially not a git repo
	st, err := git.GetRepoStatus(tmpDir)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if st.IsRepo {
		t.Errorf("expected non-git repo")
	}

	// Initialize git repo
	cmd := exec.Command("git", "init", tmpDir)
	if err := cmd.Run(); err != nil {
		t.Skip("git binary not available or git init failed")
	}

	// Add an uncommitted file
	_ = os.WriteFile(filepath.Join(tmpDir, "dirty.txt"), []byte("dirty data"), 0644)

	st, err = git.GetRepoStatus(tmpDir)
	if err != nil {
		t.Fatalf("failed reading git status: %v", err)
	}

	if !st.IsRepo {
		t.Errorf("expected git repo to be detected")
	}

	if st.DirtyFiles == 0 {
		t.Errorf("expected dirty files count > 0")
	}

	warn := st.FormatWarning()
	if warn == "" {
		t.Errorf("expected non-empty git warning")
	}
}
