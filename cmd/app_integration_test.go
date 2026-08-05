package cmd_test

import (
	"os"
	"path/filepath"
	"testing"

	"workspace/cmd"
	"workspace/pkg/state"
)

func TestAppIntegrationSwitchAndRollback(t *testing.T) {
	tmpDir := t.TempDir()
	confPath := filepath.Join(tmpDir, ".workspace.conf")
	ssdDir := filepath.Join(tmpDir, "SSD")
	localDir := filepath.Join(tmpDir, "Local")
	logFile := filepath.Join(tmpDir, ".workspace.log")
	lockFile := filepath.Join(tmpDir, ".workspace.lock")

	_ = os.MkdirAll(ssdDir, 0755)
	_ = os.MkdirAll(localDir, 0755)

	// Create test project A and B on SSD
	projA := filepath.Join(ssdDir, "proj-a")
	projB := filepath.Join(ssdDir, "proj-b")

	_ = os.MkdirAll(projA, 0755)
	_ = os.MkdirAll(projB, 0755)

	_ = os.WriteFile(filepath.Join(projA, "main.go"), []byte("package main\n"), 0644)
	_ = os.WriteFile(filepath.Join(projB, "index.js"), []byte("console.log('hello')\n"), 0644)

	cfgContent := "LOCAL_DIR=" + localDir + "\nSSD_DIR=" + ssdDir + "\nLOG_FILE=" + logFile + "\nLOCK_FILE=" + lockFile + "\n"
	_ = os.WriteFile(confPath, []byte(cfgContent), 0644)

	t.Setenv("WORKSPACE_CONFIG", confPath)

	app, err := cmd.NewApp()
	if err != nil {
		t.Fatalf("failed creating app: %v", err)
	}

	// 1. Activate proj-a
	exitCode := app.Run([]string{"proj-a"})
	if exitCode != cmd.ExitSuccess {
		t.Fatalf("failed activating proj-a, exit code: %d", exitCode)
	}

	st, _ := state.GetActiveProject(localDir)
	if st.ProjectName != "proj-a" {
		t.Errorf("expected active project proj-a, got %s", st.ProjectName)
	}

	if _, err := os.Stat(filepath.Join(localDir, "proj-a", "main.go")); os.IsNotExist(err) {
		t.Errorf("expected proj-a files in local dir")
	}

	// 2. Modify local proj-a file
	_ = os.WriteFile(filepath.Join(localDir, "proj-a", "main.go"), []byte("package main // modified\n"), 0644)

	// 3. Switch to proj-b
	exitCode = app.Run([]string{"proj-b"})
	if exitCode != cmd.ExitSuccess {
		t.Fatalf("failed switching to proj-b, exit code: %d", exitCode)
	}

	st, _ = state.GetActiveProject(localDir)
	if st.ProjectName != "proj-b" {
		t.Errorf("expected active project proj-b, got %s", st.ProjectName)
	}

	// Verify proj-a was archived back to SSD with updated content
	archivedContent, _ := os.ReadFile(filepath.Join(ssdDir, "proj-a", "main.go"))
	if string(archivedContent) != "package main // modified\n" {
		t.Errorf("expected archived proj-a content to be updated on SSD, got %s", string(archivedContent))
	}

	// Verify proj-a local directory was removed
	if _, err := os.Stat(filepath.Join(localDir, "proj-a")); !os.IsNotExist(err) {
		t.Errorf("expected local proj-a directory to be deleted after switch")
	}
}

func TestAppTargetNotFound(t *testing.T) {
	tmpDir := t.TempDir()
	confPath := filepath.Join(tmpDir, ".workspace.conf")
	ssdDir := filepath.Join(tmpDir, "SSD")
	localDir := filepath.Join(tmpDir, "Local")

	_ = os.MkdirAll(ssdDir, 0755)
	_ = os.MkdirAll(localDir, 0755)

	cfgContent := "LOCAL_DIR=" + localDir + "\nSSD_DIR=" + ssdDir + "\n"
	_ = os.WriteFile(confPath, []byte(cfgContent), 0644)

	t.Setenv("WORKSPACE_CONFIG", confPath)

	app, _ := cmd.NewApp()
	exitCode := app.Run([]string{"nonexistent-app"})
	if exitCode != cmd.ExitGeneralError {
		t.Errorf("expected exit code %d for missing target, got %d", cmd.ExitGeneralError, exitCode)
	}
}

func TestAppImport(t *testing.T) {
	tmpDir := t.TempDir()
	confPath := filepath.Join(tmpDir, ".workspace.conf")
	ssdDir := filepath.Join(tmpDir, "SSD")
	localDir := filepath.Join(tmpDir, "Local")
	existingAppDir := filepath.Join(tmpDir, "my-external-app")

	_ = os.MkdirAll(ssdDir, 0755)
	_ = os.MkdirAll(localDir, 0755)
	_ = os.MkdirAll(existingAppDir, 0755)
	_ = os.WriteFile(filepath.Join(existingAppDir, "README.md"), []byte("# My App"), 0644)

	cfgContent := "LOCAL_DIR=" + localDir + "\nSSD_DIR=" + ssdDir + "\n"
	_ = os.WriteFile(confPath, []byte(cfgContent), 0644)

	t.Setenv("WORKSPACE_CONFIG", confPath)

	app, _ := cmd.NewApp()
	exitCode := app.Run([]string{"add", existingAppDir})
	if exitCode != cmd.ExitSuccess {
		t.Fatalf("expected exit code %d, got %d", cmd.ExitSuccess, exitCode)
	}

	importedPath := filepath.Join(ssdDir, "my-external-app")
	if _, err := os.Stat(filepath.Join(importedPath, "README.md")); os.IsNotExist(err) {
		t.Errorf("expected imported README.md on SSD")
	}
}

func TestAppSync(t *testing.T) {
	tmpDir := t.TempDir()
	confPath := filepath.Join(tmpDir, ".workspace.conf")
	ssdDir := filepath.Join(tmpDir, "SSD")
	localDir := filepath.Join(tmpDir, "Local")

	_ = os.MkdirAll(filepath.Join(ssdDir, "proj-x"), 0755)
	_ = os.MkdirAll(localDir, 0755)

	cfgContent := "LOCAL_DIR=" + localDir + "\nSSD_DIR=" + ssdDir + "\n"
	_ = os.WriteFile(confPath, []byte(cfgContent), 0644)

	t.Setenv("WORKSPACE_CONFIG", confPath)

	app, _ := cmd.NewApp()
	_ = app.Run([]string{"proj-x"})

	// Make local changes
	_ = os.WriteFile(filepath.Join(localDir, "proj-x", "newfile.txt"), []byte("commit content"), 0644)

	// Run explicit sync
	exitCode := app.Run([]string{"sync"})
	if exitCode != cmd.ExitSuccess {
		t.Fatalf("expected exit code %d for sync, got %d", cmd.ExitSuccess, exitCode)
	}

	// Verify change exists on SSD
	syncedContent, err := os.ReadFile(filepath.Join(ssdDir, "proj-x", "newfile.txt"))
	if err != nil || string(syncedContent) != "commit content" {
		t.Errorf("expected synced content on SSD")
	}
}
