package sync

import (
	"bytes"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

type Direction int

const (
	DirectionArchive  Direction = iota // Local -> SSD
	DirectionActivate                  // SSD -> Local
)

var DefaultBuildExcludes = []string{
	"node_modules/",
	".next/",
	"target/",
	".venv/",
	"vendor/",
	"dist/",
	"build/",
	".cache/",
	".gradle/",
	".godot/",
	".bloop/",
	"Pods/",
	"DerivedData/",
}

type SyncEngine struct {
	RsyncPath string
}

func NewSyncEngine() (*SyncEngine, error) {
	path, err := exec.LookPath("rsync")
	if err != nil {
		return nil, fmt.Errorf("rsync binary not found in PATH: %w", err)
	}
	return &SyncEngine{RsyncPath: path}, nil
}

type SyncOptions struct {
	Direction    Direction
	DryRun       bool
	ExcludeBuild bool
	Excludes     []string
}

type SyncResult struct {
	Output string
	Stats  string
}

// Sync performs the rsync operation between srcDir and dstDir
func (s *SyncEngine) Sync(srcDir, dstDir string, opts SyncOptions) (*SyncResult, error) {
	// Ensure absolute paths
	srcAbs, err := filepath.Abs(srcDir)
	if err != nil {
		return nil, fmt.Errorf("invalid source path %s: %w", srcDir, err)
	}
	dstAbs, err := filepath.Abs(dstDir)
	if err != nil {
		return nil, fmt.Errorf("invalid destination path %s: %w", dstDir, err)
	}

	// Ensure trailing slash for rsync content copying
	srcArg := strings.TrimRight(srcAbs, "/") + "/"
	dstArg := strings.TrimRight(dstAbs, "/") + "/"

	args := []string{"-a", "--itemize-changes", "--stats"}

	if opts.Direction == DirectionArchive {
		// Archive phase: sync local changes to SSD cold storage, removing deleted local files from SSD
		args = append(args, "--delete")
	}

	if opts.DryRun {
		args = append(args, "-n")
	}

	// Check if .workspaceignore exists in source directory
	ignoreFile := filepath.Join(srcAbs, ".workspaceignore")
	if _, err := os.Stat(ignoreFile); err == nil {
		args = append(args, fmt.Sprintf("--exclude-from=%s", ignoreFile))
	}

	// Add default build excludes if requested
	if opts.ExcludeBuild {
		for _, ex := range DefaultBuildExcludes {
			args = append(args, fmt.Sprintf("--exclude=%s", ex))
		}
	}

	// Add custom excludes if provided
	for _, ex := range opts.Excludes {
		args = append(args, fmt.Sprintf("--exclude=%s", ex))
	}

	args = append(args, srcArg, dstArg)

	cmd := exec.Command(s.RsyncPath, args...)
	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr

	err = cmd.Run()
	outputStr := stdout.String()
	stderrStr := stderr.String()

	if err != nil {
		return nil, fmt.Errorf("rsync failed (%w): %s", err, stderrStr)
	}

	return &SyncResult{
		Output: outputStr,
		Stats:  extractStats(outputStr),
	}, nil
}

func extractStats(output string) string {
	lines := strings.Split(output, "\n")
	var statsLines []string
	capture := false
	for _, line := range lines {
		if strings.HasPrefix(line, "Number of files:") || strings.HasPrefix(line, "Total bytes sent:") {
			capture = true
		}
		if capture {
			statsLines = append(statsLines, line)
		}
	}
	if len(statsLines) == 0 {
		return output
	}
	return strings.Join(statsLines, "\n")
}
