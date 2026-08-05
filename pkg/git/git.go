package git

import (
	"bytes"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

type GitStatus struct {
	IsRepo          bool
	Branch          string
	DirtyFiles      int
	UnpushedCommits int
}

// IsGitRepo checks if dirPath is inside or contains a git repository
func IsGitRepo(dirPath string) bool {
	gitDir := filepath.Join(dirPath, ".git")
	_, err := os.Stat(gitDir)
	return err == nil
}

// GetRepoStatus inspects git status and unpushed commits for dirPath
func GetRepoStatus(dirPath string) (*GitStatus, error) {
	if !IsGitRepo(dirPath) {
		return &GitStatus{IsRepo: false}, nil
	}

	status := &GitStatus{IsRepo: true}

	// Get current branch
	cmdBranch := exec.Command("git", "-C", dirPath, "rev-parse", "--abbrev-ref", "HEAD")
	var outBranch bytes.Buffer
	cmdBranch.Stdout = &outBranch
	if err := cmdBranch.Run(); err == nil {
		status.Branch = strings.TrimSpace(outBranch.String())
	}

	// Get dirty files
	cmdDirty := exec.Command("git", "-C", dirPath, "status", "--porcelain")
	var outDirty bytes.Buffer
	cmdDirty.Stdout = &outDirty
	if err := cmdDirty.Run(); err == nil {
		lines := strings.Split(strings.TrimSpace(outDirty.String()), "\n")
		count := 0
		for _, l := range lines {
			if strings.TrimSpace(l) != "" {
				count++
			}
		}
		status.DirtyFiles = count
	}

	// Get unpushed commits
	cmdUnpushed := exec.Command("git", "-C", dirPath, "log", "@{u}..HEAD", "--oneline")
	var outUnpushed bytes.Buffer
	cmdUnpushed.Stdout = &outUnpushed
	if err := cmdUnpushed.Run(); err == nil {
		lines := strings.Split(strings.TrimSpace(outUnpushed.String()), "\n")
		count := 0
		for _, l := range lines {
			if strings.TrimSpace(l) != "" {
				count++
			}
		}
		status.UnpushedCommits = count
	}

	return status, nil
}

// FormatWarning formats a warning message if the git repo has uncommitted changes or unpushed commits
func (s *GitStatus) FormatWarning() string {
	if !s.IsRepo {
		return ""
	}

	var warnings []string
	if s.DirtyFiles > 0 {
		warnings = append(warnings, fmt.Sprintf("%d uncommitted change(s)", s.DirtyFiles))
	}
	if s.UnpushedCommits > 0 {
		warnings = append(warnings, fmt.Sprintf("%d unpushed commit(s)", s.UnpushedCommits))
	}

	if len(warnings) == 0 {
		return ""
	}

	branchInfo := ""
	if s.Branch != "" {
		branchInfo = fmt.Sprintf(" on branch '%s'", s.Branch)
	}

	return fmt.Sprintf("Git Warning%s: %s", branchInfo, strings.Join(warnings, ", "))
}
