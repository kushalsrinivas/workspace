package doctor_test

import (
	"os"
	"path/filepath"
	"testing"

	"workspace/pkg/config"
	"workspace/pkg/doctor"
	"workspace/pkg/state"
)

func TestDoctorStaleMarkerSelfHealing(t *testing.T) {
	tmpDir := t.TempDir()
	ssdDir := filepath.Join(tmpDir, "SSD")
	localDir := filepath.Join(tmpDir, "Local")

	_ = os.MkdirAll(ssdDir, 0755)
	_ = os.MkdirAll(localDir, 0755)

	cfg := &config.Config{
		SSDDir:   ssdDir,
		LocalDir: localDir,
	}

	// Set active project marker to missing project
	_ = state.SetActiveProject(localDir, "ghost-app")

	report, err := doctor.DiagnoseAndRepair(cfg, true)
	if err != nil {
		t.Fatalf("doctor failed: %v", err)
	}

	repaired := false
	for _, issue := range report.Issues {
		if issue.Severity == "REPAIRED" {
			repaired = true
		}
	}

	if !repaired {
		t.Errorf("expected doctor to repair stale marker")
	}

	st, _ := state.GetActiveProject(localDir)
	if st.ProjectName != "" {
		t.Errorf("expected marker to be cleared, got %s", st.ProjectName)
	}
}

func TestDoctorAdoptOrphanedProject(t *testing.T) {
	tmpDir := t.TempDir()
	ssdDir := filepath.Join(tmpDir, "SSD")
	localDir := filepath.Join(tmpDir, "Local")

	_ = os.MkdirAll(ssdDir, 0755)
	_ = os.MkdirAll(filepath.Join(localDir, "orphaned-app"), 0755)

	cfg := &config.Config{
		SSDDir:   ssdDir,
		LocalDir: localDir,
	}

	report, err := doctor.DiagnoseAndRepair(cfg, true)
	if err != nil {
		t.Fatalf("doctor failed: %v", err)
	}

	repaired := false
	for _, issue := range report.Issues {
		if issue.Severity == "REPAIRED" {
			repaired = true
		}
	}

	if !repaired {
		t.Errorf("expected doctor to adopt orphaned project folder")
	}

	st, _ := state.GetActiveProject(localDir)
	if st.ProjectName != "orphaned-app" {
		t.Errorf("expected active project to be adopted as orphaned-app, got %s", st.ProjectName)
	}
}
