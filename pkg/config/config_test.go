package config_test

import (
	"os"
	"path/filepath"
	"testing"

	"workspace/pkg/config"
)

func TestConfigExpandPath(t *testing.T) {
	home, err := os.UserHomeDir()
	if err != nil {
		t.Fatalf("failed to get home dir: %v", err)
	}

	expanded, err := config.ExpandPath("~/test/path")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	expected := filepath.Join(home, "test", "path")
	if expanded != expected {
		t.Errorf("expected %s, got %s", expected, expanded)
	}
}

func TestConfigLoadAndValidate(t *testing.T) {
	tmpDir := t.TempDir()
	confPath := filepath.Join(tmpDir, ".workspace.conf")
	ssdDir := filepath.Join(tmpDir, "SSD")
	localDir := filepath.Join(tmpDir, "Local")

	if err := os.MkdirAll(ssdDir, 0755); err != nil {
		t.Fatalf("failed creating ssd dir: %v", err)
	}

	content := "LOCAL_DIR=" + localDir + "\nSSD_DIR=" + ssdDir + "\n"
	if err := os.WriteFile(confPath, []byte(content), 0644); err != nil {
		t.Fatalf("failed writing conf file: %v", err)
	}

	t.Setenv("WORKSPACE_CONFIG", confPath)

	cfg, err := config.Load()
	if err != nil {
		t.Fatalf("failed to load config: %v", err)
	}

	if cfg.SSDDir != ssdDir {
		t.Errorf("expected SSDDir %s, got %s", ssdDir, cfg.SSDDir)
	}

	if err := cfg.ValidateSSD(); err != nil {
		t.Errorf("SSD validation failed: %v", err)
	}

	if err := cfg.EnsureLocalDir(); err != nil {
		t.Errorf("EnsureLocalDir failed: %v", err)
	}

	if _, err := os.Stat(localDir); os.IsNotExist(err) {
		t.Errorf("localDir %s was not created", localDir)
	}
}
