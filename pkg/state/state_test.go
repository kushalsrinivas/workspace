package state_test

import (
	"testing"

	"workspace/pkg/state"
)

func TestStateMarkerOperations(t *testing.T) {
	tmpDir := t.TempDir()

	st, err := state.GetActiveProject(tmpDir)
	if err != nil {
		t.Fatalf("failed reading empty state: %v", err)
	}
	if st.ProjectName != "" {
		t.Errorf("expected empty project name, got %s", st.ProjectName)
	}

	if err := state.SetActiveProject(tmpDir, "test-app"); err != nil {
		t.Fatalf("failed setting active project: %v", err)
	}

	st, err = state.GetActiveProject(tmpDir)
	if err != nil {
		t.Fatalf("failed reading state: %v", err)
	}
	if st.ProjectName != "test-app" {
		t.Errorf("expected test-app, got %s", st.ProjectName)
	}

	if err := state.ClearActiveProject(tmpDir); err != nil {
		t.Fatalf("failed clearing active project: %v", err)
	}

	st, _ = state.GetActiveProject(tmpDir)
	if st.ProjectName != "" {
		t.Errorf("expected empty project name after clear, got %s", st.ProjectName)
	}
}
