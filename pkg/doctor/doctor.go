package doctor

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"workspace/pkg/config"
	"workspace/pkg/state"
	"workspace/pkg/verify"
)

type Issue struct {
	Severity string // "INFO", "WARNING", "ERROR", "REPAIRED"
	Message  string
}

type DoctorReport struct {
	Issues          []Issue
	ManualAttention bool
}

// DiagnoseAndRepair performs self-healing checks per Section 6.4 of technical architecture
func DiagnoseAndRepair(cfg *config.Config, autoFix bool) (*DoctorReport, error) {
	report := &DoctorReport{}

	// 1. Check SSD directory
	if err := cfg.ValidateSSD(); err != nil {
		report.Issues = append(report.Issues, Issue{
			Severity: "ERROR",
			Message:  fmt.Sprintf("SSD directory check failed: %v", err),
		})
	} else {
		report.Issues = append(report.Issues, Issue{
			Severity: "INFO",
			Message:  fmt.Sprintf("SSD directory is mounted and accessible: %s", cfg.SSDDir),
		})
	}

	// 2. Check Local directory
	if _, err := os.Stat(cfg.LocalDir); os.IsNotExist(err) {
		report.Issues = append(report.Issues, Issue{
			Severity: "WARNING",
			Message:  fmt.Sprintf("Local directory does not exist: %s", cfg.LocalDir),
		})
		if autoFix {
			if err := cfg.EnsureLocalDir(); err == nil {
				report.Issues = append(report.Issues, Issue{
					Severity: "REPAIRED",
					Message:  fmt.Sprintf("Created local directory: %s", cfg.LocalDir),
				})
			}
		}
		return report, nil
	}

	// 3. Inspect LOCAL_DIR contents and active project marker
	entries, err := os.ReadDir(cfg.LocalDir)
	if err != nil {
		return nil, fmt.Errorf("failed to list local directory %s: %w", cfg.LocalDir, err)
	}

	var localProjectDirs []string
	for _, entry := range entries {
		if entry.IsDir() && !strings.HasPrefix(entry.Name(), ".") {
			localProjectDirs = append(localProjectDirs, entry.Name())
		}
	}

	st, err := state.GetActiveProject(cfg.LocalDir)
	if err != nil {
		report.Issues = append(report.Issues, Issue{
			Severity: "ERROR",
			Message:  fmt.Sprintf("Failed reading state marker: %v", err),
		})
		return report, nil
	}

	markerProject := st.ProjectName

	// Case 1: Marker specifies a project, but local folder doesn't exist
	if markerProject != "" && markerProject != "TRANSITIONAL" {
		targetLocalPath := filepath.Join(cfg.LocalDir, markerProject)
		if _, err := os.Stat(targetLocalPath); os.IsNotExist(err) {
			report.Issues = append(report.Issues, Issue{
				Severity: "WARNING",
				Message:  fmt.Sprintf("Marker indicates active project %q, but directory %s does not exist", markerProject, targetLocalPath),
			})
			if autoFix {
				if err := state.ClearActiveProject(cfg.LocalDir); err == nil {
					report.Issues = append(report.Issues, Issue{
						Severity: "REPAIRED",
						Message:  "Cleared stale marker file",
					})
					markerProject = ""
				}
			}
		}
	}

	// Case 2: Folder exists in LOCAL_DIR, but no marker (or stale/cleared marker)
	if (markerProject == "" || markerProject == "TRANSITIONAL") && len(localProjectDirs) == 1 {
		orphanedProject := localProjectDirs[0]
		report.Issues = append(report.Issues, Issue{
			Severity: "WARNING",
			Message:  fmt.Sprintf("Found local project folder %q without active marker", orphanedProject),
		})
		if autoFix {
			if err := state.SetActiveProject(cfg.LocalDir, orphanedProject); err == nil {
				report.Issues = append(report.Issues, Issue{
					Severity: "REPAIRED",
					Message:  fmt.Sprintf("Adopted project %q as active local project", orphanedProject),
				})
				markerProject = orphanedProject
			}
		}
	} else if (markerProject == "" || markerProject == "TRANSITIONAL") && len(localProjectDirs) > 1 {
		report.Issues = append(report.Issues, Issue{
			Severity: "ERROR",
			Message:  fmt.Sprintf("Multiple project folders found in local directory without marker: %v", localProjectDirs),
		})
		report.ManualAttention = true
	}

	// Case 3: Marker is TRANSITIONAL (interrupted switch)
	if markerProject == "TRANSITIONAL" {
		report.Issues = append(report.Issues, Issue{
			Severity: "WARNING",
			Message:  "Marker is in TRANSITIONAL state (previous operation was interrupted)",
		})
		if len(localProjectDirs) == 1 && autoFix {
			adopted := localProjectDirs[0]
			if err := state.SetActiveProject(cfg.LocalDir, adopted); err == nil {
				report.Issues = append(report.Issues, Issue{
					Severity: "REPAIRED",
					Message:  fmt.Sprintf("Resolved transitional state by setting active project to %q", adopted),
				})
			}
		}
	}

	// Case 4: Both SSD copy and Local copy exist for current project — verify if identical
	if markerProject != "" && markerProject != "TRANSITIONAL" {
		ssdProjectPath := filepath.Join(cfg.SSDDir, markerProject)
		localProjectPath := filepath.Join(cfg.LocalDir, markerProject)

		if _, errSSD := os.Stat(ssdProjectPath); errSSD == nil {
			if _, errLocal := os.Stat(localProjectPath); errLocal == nil {
				// Compare contents
				if errComp := verify.CompareTrees(localProjectPath, ssdProjectPath, false); errComp != nil {
					report.Issues = append(report.Issues, Issue{
						Severity: "ERROR",
						Message:  fmt.Sprintf("Content mismatch detected between local and SSD copies of project %q: %v", markerProject, errComp),
					})
					report.Issues = append(report.Issues, Issue{
						Severity: "INFO",
						Message:  fmt.Sprintf("Local path: %s | SSD path: %s", localProjectPath, ssdProjectPath),
					})
					report.ManualAttention = true
				} else {
					report.Issues = append(report.Issues, Issue{
						Severity: "INFO",
						Message:  fmt.Sprintf("Project %q exists on both local and SSD, and data is fully in sync", markerProject),
					})
				}
			}
		}
	}

	return report, nil
}
