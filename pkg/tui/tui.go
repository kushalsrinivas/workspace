package tui

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"golang.org/x/term"

	"workspace/pkg/config"
	"workspace/pkg/lock"
	"workspace/pkg/logger"
	"workspace/pkg/spinner"
	"workspace/pkg/state"
	"workspace/pkg/sync"
	"workspace/pkg/verify"
)

type RepoStatus int

const (
	StatusArchived RepoStatus = iota
	StatusActive
)

type RepoItem struct {
	Name   string
	Status RepoStatus
	Path   string
}

type Manager struct {
	Config     *config.Config
	Logger     *logger.Logger
	SyncEngine *sync.SyncEngine
}

func NewManager(cfg *config.Config, log *logger.Logger, syncEng *sync.SyncEngine) *Manager {
	return &Manager{
		Config:     cfg,
		Logger:     log,
		SyncEngine: syncEng,
	}
}

// DiscoverRepos scans LOCAL_DIR and SSD_DIR to find all unique repositories and their status
func (m *Manager) DiscoverRepos() ([]RepoItem, error) {
	repoMap := make(map[string]RepoItem)

	// Scan SSD_DIR
	if err := m.Config.ValidateSSD(); err == nil {
		entries, err := os.ReadDir(m.Config.SSDDir)
		if err == nil {
			for _, entry := range entries {
				if entry.IsDir() && !strings.HasPrefix(entry.Name(), ".") {
					repoMap[entry.Name()] = RepoItem{
						Name:   entry.Name(),
						Status: StatusArchived,
						Path:   filepath.Join(m.Config.SSDDir, entry.Name()),
					}
				}
			}
		}
	}

	// Scan LOCAL_DIR
	if _, err := os.Stat(m.Config.LocalDir); err == nil {
		entries, err := os.ReadDir(m.Config.LocalDir)
		if err == nil {
			for _, entry := range entries {
				if entry.IsDir() && !strings.HasPrefix(entry.Name(), ".") {
					repoMap[entry.Name()] = RepoItem{
						Name:   entry.Name(),
						Status: StatusActive,
						Path:   filepath.Join(m.Config.LocalDir, entry.Name()),
					}
				}
			}
		}
	}

	var items []RepoItem
	for _, item := range repoMap {
		items = append(items, item)
	}

	return items, nil
}

// RunInteractiveMenu launches the arrow-key driven interactive terminal menu
func (m *Manager) RunInteractiveMenu() error {
	stdinFd := int(os.Stdin.Fd())
	if !term.IsTerminal(stdinFd) {
		return fmt.Errorf("interactive menu requires a terminal (TTY)")
	}

	for {
		repos, err := m.DiscoverRepos()
		if err != nil {
			return fmt.Errorf("failed discovering repositories: %w", err)
		}

		if len(repos) == 0 {
			fmt.Println("No repositories found on SSD or local workspace.")
			return nil
		}

		selectedIndex := 0

		// Terminal Raw Mode setup
		oldState, err := term.MakeRaw(stdinFd)
		if err != nil {
			return fmt.Errorf("failed putting terminal in raw mode: %w", err)
		}

		quit := false
		toggleTarget := ""

		for !quit && toggleTarget == "" {
			// Clear screen and move cursor to top left
			fmt.Print("\033[2J\033[H")

			fmt.Print("\r\n========================================================\r\n")
			fmt.Print("              WORKSPACE REPOSITORY MANAGER              \r\n")
			fmt.Print("========================================================\r\n")
			fmt.Print("Use \033[1mUp/Down\033[0m (or k/j) | \033[1mEnter\033[0m to toggle Archive/Active | \033[1mq\033[0m to Quit\r\n")
			fmt.Print("--------------------------------------------------------\r\n\r\n")

			for i, repo := range repos {
				cursor := "  "
				if i == selectedIndex {
					cursor = "> "
				}

				statusStr := "\033[33m[Archived]\033[0m"
				if repo.Status == StatusActive {
					statusStr = "\033[32m[Active]  \033[0m"
				}

				if i == selectedIndex {
					fmt.Printf("\r%s\033[1;7m%-10s %-20s (%s)\033[0m\r\n", cursor, stripANSI(statusStr), repo.Name, repo.Path)
				} else {
					fmt.Printf("\r%s%-10s %-20s (%s)\r\n", cursor, statusStr, repo.Name, repo.Path)
				}
			}

			fmt.Print("\r\n--------------------------------------------------------\r\n")

			// Read keypress
			var buf [3]byte
			n, err := os.Stdin.Read(buf[:])
			if err != nil {
				quit = true
				break
			}

			if n == 1 {
				b := buf[0]
				switch b {
				case 'q', 'Q', 3, 27: // 'q', Ctrl+C, ESC
					quit = true
				case 'k', 'K': // Up
					selectedIndex = (selectedIndex - 1 + len(repos)) % len(repos)
				case 'j', 'J': // Down
					selectedIndex = (selectedIndex + 1) % len(repos)
				case '\r', '\n': // Enter
					toggleTarget = repos[selectedIndex].Name
				}
			} else if n == 3 && buf[0] == 27 && buf[1] == '[' {
				switch buf[2] {
				case 'A': // Up Arrow
					selectedIndex = (selectedIndex - 1 + len(repos)) % len(repos)
				case 'B': // Down Arrow
					selectedIndex = (selectedIndex + 1) % len(repos)
				}
			}
		}

		// Restore normal terminal mode before performing action or quitting
		_ = term.Restore(stdinFd, oldState)
		fmt.Print("\033[2J\033[H") // clear screen

		if quit || toggleTarget == "" {
			fmt.Println("Exited workspace repository manager.")
			return nil
		}

		// Perform state toggle for toggleTarget
		fmt.Printf("Processing archive toggle for %q...\n\n", toggleTarget)
		if err := m.ToggleRepoState(toggleTarget); err != nil {
			fmt.Printf("Error toggling state for %s: %v\n", toggleTarget, err)
		}

		fmt.Print("\nPress Enter to return to repository menu...")
		var dummy [1]byte
		_, _ = os.Stdin.Read(dummy[:])
	}
}

// ToggleRepoState archives an active repo or unarchives an archived repo
func (m *Manager) ToggleRepoState(repoName string) error {
	lck, err := lock.Acquire(m.Config.LockFile)
	if err != nil {
		return fmt.Errorf("lock error: %w", err)
	}
	defer lck.Release()

	localPath := filepath.Join(m.Config.LocalDir, repoName)
	ssdPath := filepath.Join(m.Config.SSDDir, repoName)

	_, errLocal := os.Stat(localPath)
	isActive := errLocal == nil

	startTime := time.Now()

	if isActive {
		// Archive it: Local -> SSD, then delete local copy
		sp := spinner.New(fmt.Sprintf("Archiving repository %q -> SSD (%s)", repoName, ssdPath))
		sp.Start()

		if err := m.Config.ValidateSSD(); err != nil {
			sp.StopFail(fmt.Sprintf("SSD validation failed: %v", err))
			return err
		}

		syncOpts := sync.SyncOptions{
			Direction: sync.DirectionArchive,
			DryRun:    false,
		}

		if _, err := m.SyncEngine.Sync(localPath, ssdPath, syncOpts); err != nil {
			sp.StopFail(fmt.Sprintf("Archive sync failed for %q: %v", repoName, err))
			return fmt.Errorf("archive sync failed: %w", err)
		}

		sp.UpdateMessage(fmt.Sprintf("Verifying archived files for %q...", repoName))
		if err := verify.CompareTrees(localPath, ssdPath, false); err != nil {
			sp.StopFail(fmt.Sprintf("Verification failed for %q: %v", repoName, err))
			return fmt.Errorf("verification failed: %w", err)
		}

		sp.UpdateMessage(fmt.Sprintf("Cleaning up local directory for %q...", repoName))
		if err := os.RemoveAll(localPath); err != nil {
			sp.StopFail(fmt.Sprintf("Failed cleaning local dir: %v", err))
			return fmt.Errorf("failed cleaning local dir: %w", err)
		}

		sp.Stop(fmt.Sprintf("Successfully archived %q to SSD storage.", repoName))

		// Check if active project marker was this project, clear if so
		st, _ := state.GetActiveProject(m.Config.LocalDir)
		if st.ProjectName == repoName {
			_ = state.ClearActiveProject(m.Config.LocalDir)
		}

		_ = m.Logger.Log(logger.LogEntry{
			Operation:  "archive_toggle",
			Project:    repoName,
			Status:     "success",
			DurationMS: time.Since(startTime).Milliseconds(),
			Message:    fmt.Sprintf("Archived %s", repoName),
		})

	} else {
		// Unarchive it: SSD -> Local
		sp := spinner.New(fmt.Sprintf("Unarchiving repository %q -> local active workspace (%s)", repoName, localPath))
		sp.Start()

		if err := m.Config.EnsureLocalDir(); err != nil {
			sp.StopFail(fmt.Sprintf("Failed creating local directory: %v", err))
			return err
		}

		targetStats, err := verify.GetTreeStats(ssdPath)
		if err == nil {
			if err := verify.CheckDiskSpace(m.Config.LocalDir, targetStats.TotalBytes); err != nil {
				sp.StopFail(fmt.Sprintf("Disk space check failed: %v", err))
				return err
			}
		}

		syncOpts := sync.SyncOptions{
			Direction: sync.DirectionActivate,
			DryRun:    false,
		}

		if _, err := m.SyncEngine.Sync(ssdPath, localPath, syncOpts); err != nil {
			sp.StopFail(fmt.Sprintf("Unarchive sync failed for %q: %v", repoName, err))
			_ = os.RemoveAll(localPath)
			return fmt.Errorf("unarchive sync failed: %w", err)
		}

		sp.UpdateMessage(fmt.Sprintf("Verifying unarchived files for %q...", repoName))
		if err := verify.CompareTrees(ssdPath, localPath, false); err != nil {
			sp.StopFail(fmt.Sprintf("Verification failed for %q: %v", repoName, err))
			_ = os.RemoveAll(localPath)
			return fmt.Errorf("verification failed: %w", err)
		}

		sp.Stop(fmt.Sprintf("Successfully unarchived %q to local active workspace.", repoName))

		_ = state.SetActiveProject(m.Config.LocalDir, repoName)

		_ = m.Logger.Log(logger.LogEntry{
			Operation:  "unarchive_toggle",
			Project:    repoName,
			Status:     "success",
			DurationMS: time.Since(startTime).Milliseconds(),
			Message:    fmt.Sprintf("Unarchived %s", repoName),
		})
	}

	return nil
}

func stripANSI(str string) string {
	var sb strings.Builder
	inEsc := false
	for _, r := range str {
		if r == '\033' {
			inEsc = true
			continue
		}
		if inEsc {
			if (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') {
				inEsc = false
			}
			continue
		}
		sb.WriteRune(r)
	}
	return sb.String()
}
