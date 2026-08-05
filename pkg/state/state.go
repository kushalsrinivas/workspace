package state

import (
	"bufio"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"
)

const MarkerFileName = ".active-project"

type State struct {
	ProjectName string
	ActivatedAt time.Time
}

// MarkerPath returns the path to .active-project marker inside localDir
func MarkerPath(localDir string) string {
	return filepath.Join(localDir, MarkerFileName)
}

// GetActiveProject reads the current active project name and activation timestamp
func GetActiveProject(localDir string) (*State, error) {
	marker := MarkerPath(localDir)
	info, err := os.Stat(marker)
	if err != nil {
		if os.IsNotExist(err) {
			return &State{ProjectName: ""}, nil
		}
		return nil, fmt.Errorf("failed to read marker file: %w", err)
	}

	file, err := os.Open(marker)
	if err != nil {
		return nil, fmt.Errorf("failed to open marker file: %w", err)
	}
	defer file.Close()

	scanner := bufio.NewScanner(file)
	var lines []string
	for scanner.Scan() {
		lines = append(lines, strings.TrimSpace(scanner.Text()))
	}

	if len(lines) == 0 {
		return &State{ProjectName: "", ActivatedAt: info.ModTime()}, nil
	}

	projectName := lines[0]
	activatedAt := info.ModTime()

	if len(lines) >= 2 {
		if parsedTime, err := time.Parse(time.RFC3339, lines[1]); err == nil {
			activatedAt = parsedTime
		}
	}

	return &State{
		ProjectName: projectName,
		ActivatedAt: activatedAt,
	}, nil
}

// SetActiveProject atomically writes the active project name to .active-project
func SetActiveProject(localDir, name string) error {
	if err := os.MkdirAll(localDir, 0755); err != nil {
		return fmt.Errorf("failed to ensure local directory: %w", err)
	}

	marker := MarkerPath(localDir)
	tmpMarker := marker + ".tmp"

	content := fmt.Sprintf("%s\n%s\n", strings.TrimSpace(name), time.Now().Format(time.RFC3339))
	if err := os.WriteFile(tmpMarker, []byte(content), 0644); err != nil {
		return fmt.Errorf("failed to write temp marker file: %w", err)
	}

	// os.Rename within same directory is atomic
	if err := os.Rename(tmpMarker, marker); err != nil {
		_ = os.Remove(tmpMarker)
		return fmt.Errorf("failed atomic rename of marker file: %w", err)
	}

	return nil
}

// SetTransitionalState sets the marker to a transitional state before activation
func SetTransitionalState(localDir string) error {
	return SetActiveProject(localDir, "TRANSITIONAL")
}

// ClearActiveProject removes the .active-project marker
func ClearActiveProject(localDir string) error {
	marker := MarkerPath(localDir)
	if err := os.Remove(marker); err != nil && !os.IsNotExist(err) {
		return fmt.Errorf("failed to remove marker file: %w", err)
	}
	return nil
}
