package tui_test

import (
	"os"
	"path/filepath"
	"testing"

	"workspace/pkg/config"
	"workspace/pkg/logger"
	"workspace/pkg/sync"
	"workspace/pkg/tui"
)

func TestDiscoverReposAndToggleState(t *testing.T) {
	tmpDir := t.TempDir()
	ssdDir := filepath.Join(tmpDir, "SSD")
	localDir := filepath.Join(tmpDir, "Local")

	_ = os.MkdirAll(filepath.Join(ssdDir, "archived-repo"), 0755)
	_ = os.MkdirAll(filepath.Join(localDir, "active-repo"), 0755)

	_ = os.WriteFile(filepath.Join(ssdDir, "archived-repo", "file.txt"), []byte("data"), 0644)
	_ = os.WriteFile(filepath.Join(localDir, "active-repo", "file.txt"), []byte("data"), 0644)

	cfg := &config.Config{
		SSDDir:   ssdDir,
		LocalDir: localDir,
		LockFile: filepath.Join(tmpDir, ".workspace.lock"),
	}

	log := logger.New(filepath.Join(tmpDir, ".workspace.log"))
	syncEngine, err := sync.NewSyncEngine()
	if err != nil {
		t.Fatalf("failed creating sync engine: %v", err)
	}

	mgr := tui.NewManager(cfg, log, syncEngine)

	repos, err := mgr.DiscoverRepos()
	if err != nil {
		t.Fatalf("DiscoverRepos failed: %v", err)
	}

	if len(repos) != 2 {
		t.Fatalf("expected 2 repos, got %d", len(repos))
	}

	// Toggle active-repo to archived
	if err := mgr.ToggleRepoState("active-repo"); err != nil {
		t.Fatalf("failed archiving active-repo: %v", err)
	}

	if _, err := os.Stat(filepath.Join(ssdDir, "active-repo")); os.IsNotExist(err) {
		t.Errorf("expected active-repo to exist on SSD after toggle")
	}

	if _, err := os.Stat(filepath.Join(localDir, "active-repo")); !os.IsNotExist(err) {
		t.Errorf("expected active-repo to be removed from local dir after toggle")
	}
}
