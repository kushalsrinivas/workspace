package cmd

import (
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"workspace/pkg/config"
	"workspace/pkg/doctor"
	"workspace/pkg/git"
	"workspace/pkg/lock"
	"workspace/pkg/logger"
	"workspace/pkg/notify"
	"workspace/pkg/spinner"
	"workspace/pkg/state"
	"workspace/pkg/sync"
	"workspace/pkg/tui"
	"workspace/pkg/verify"
)

// Exit codes per Technical Architecture §8
const (
	ExitSuccess            = 0
	ExitGeneralError       = 1
	ExitLockContention     = 2
	ExitVerificationFailed = 3
	ExitConfigError        = 4
)

type App struct {
	Config *config.Config
	Logger *logger.Logger
}

func NewApp() (*App, error) {
	cfg, err := config.Load()
	if err != nil {
		return nil, fmt.Errorf("config error: %w", err)
	}
	log := logger.New(cfg.LogFile)
	return &App{Config: cfg, Logger: log}, nil
}

func (a *App) Run(args []string) int {
	if len(args) == 0 {
		a.PrintUsage()
		return ExitGeneralError
	}

	subcommand := args[0]
	switch subcommand {
	case "help", "-h", "--help":
		a.PrintUsage()
		return ExitSuccess
	case "init":
		return a.RunInit(args[1:])
	case "add", "import":
		return a.RunImport(args[1:])
	case "sync", "archive":
		return a.RunSync(args[1:])
	case "manage", "ui", "menu", "interactive":
		return a.RunManage()
	case "list":
		return a.RunList()
	case "status":
		return a.RunStatus(args[1:])
	case "doctor":
		return a.RunDoctor()
	case "log":
		return a.RunLog()
	case "setup-shell":
		a.PrintShellIntegration()
		return ExitSuccess
	case "completion":
		a.PrintCompletion()
		return ExitSuccess
	default:
		// If subcommand is not a known verb, treat it as project switch target
		return a.RunSwitch(subcommand, args[1:])
	}
}

func (a *App) PrintUsage() {
	usage := `workspace — Technical Architecture CLI

USAGE:
  workspace <name> [flags]   Switch to project <name> (archive current, activate <name>)
  workspace init [proj-name] Initialize workspace configuration or create a new project
  workspace add <dir-path>   Import an existing directory into workspace SSD storage
  workspace sync             Automatically sync ALL active repositories back to SSD
  workspace manage           Launch interactive TUI menu to archive/unarchive repositories
  workspace list             List projects available on SSD
  workspace status [--path]  Show active local project
  workspace doctor           Diagnose and auto-repair state inconsistencies
  workspace log              Show recent operation logs
  workspace setup-shell      Print zsh/bash wrapper function for auto-cd
  workspace completion       Output zsh auto-completion script
  workspace help             Show usage help

FLAGS FOR INIT:
  --ssd <path>               Set custom external SSD projects directory
  --local <path>             Set custom local active directory

FLAGS FOR SWITCH:
  --dry-run                  Simulate rsync transfer without altering files
  --paranoid                 Force full SHA-256 checksum verification
  --exclude-build            Exclude heavy build artifacts (node_modules, target, etc.)
  --force                    Bypass git dirty / unpushed commit warnings
  --profile <name>           Load named profile from ~/.workspace.conf (e.g. work, personal)

EXIT CODES:
  0  Success
  1  General Error / Target not found
  2  Lock Contention (another workspace process running)
  3  Verification Failure
  4  Configuration / Setup Error
`
	fmt.Print(usage)
}

func (a *App) RunSync(args []string) int {
	startTime := time.Now()

	fs := flag.NewFlagSet("sync", flag.ContinueOnError)
	paranoid := fs.Bool("paranoid", false, "Force SHA256 checksum verification")
	if err := fs.Parse(args); err != nil {
		return ExitGeneralError
	}

	if err := a.Config.ValidateSSD(); err != nil {
		fmt.Fprintf(os.Stderr, "Setup Error: %v\n", err)
		return ExitConfigError
	}

	// Discover all active repository directories in LOCAL_DIR
	entries, err := os.ReadDir(a.Config.LocalDir)
	if err != nil && !os.IsNotExist(err) {
		fmt.Fprintf(os.Stderr, "Error reading local active directory: %v\n", err)
		return ExitGeneralError
	}

	var activeRepos []string
	for _, entry := range entries {
		if entry.IsDir() && !strings.HasPrefix(entry.Name(), ".") {
			activeRepos = append(activeRepos, entry.Name())
		}
	}

	if len(activeRepos) == 0 {
		fmt.Println("No active local repositories found in LOCAL_DIR to sync.")
		return ExitSuccess
	}

	syncEngine, err := sync.NewSyncEngine()
	if err != nil {
		fmt.Fprintf(os.Stderr, "Error: %v\n", err)
		return ExitGeneralError
	}

	fmt.Printf("Automatically processing %d active repository(ies)...\n\n", len(activeRepos))

	syncedCount := 0
	for idx, repoName := range activeRepos {
		localPath := filepath.Join(a.Config.LocalDir, repoName)
		ssdPath := filepath.Join(a.Config.SSDDir, repoName)

		sp := spinner.New(fmt.Sprintf("[%d/%d] Syncing active repository %q -> SSD", idx+1, len(activeRepos), repoName))
		sp.Start()

		syncOpts := sync.SyncOptions{
			Direction: sync.DirectionArchive,
			DryRun:    false,
		}

		if _, err := syncEngine.Sync(localPath, ssdPath, syncOpts); err != nil {
			sp.StopFail(fmt.Sprintf("Sync failed for %q: %v", repoName, err))
			continue
		}

		sp.UpdateMessage(fmt.Sprintf("[%d/%d] Verifying integrity for %q...", idx+1, len(activeRepos), repoName))
		if err := verify.CompareTrees(localPath, ssdPath, *paranoid); err != nil {
			sp.StopFail(fmt.Sprintf("Verification failed for %q: %v", repoName, err))
			continue
		}

		_ = a.Logger.Log(logger.LogEntry{
			Operation:  "sync",
			Project:    repoName,
			Status:     "success",
			DurationMS: time.Since(startTime).Milliseconds(),
			Message:    fmt.Sprintf("Synced active repo %s to SSD", repoName),
		})

		sp.Stop(fmt.Sprintf("Successfully synced %q to SSD", repoName))
		syncedCount++
	}

	fmt.Printf("\nCompleted: Successfully synced %d/%d active repository(ies) to SSD storage.\n", syncedCount, len(activeRepos))
	return ExitSuccess
}

func (a *App) RunManage() int {
	syncEngine, err := sync.NewSyncEngine()
	if err != nil {
		fmt.Fprintf(os.Stderr, "Error: %v\n", err)
		return ExitGeneralError
	}

	mgr := tui.NewManager(a.Config, a.Logger, syncEngine)
	if err := mgr.RunInteractiveMenu(); err != nil {
		fmt.Fprintf(os.Stderr, "Interactive menu error: %v\n", err)
		return ExitGeneralError
	}

	return ExitSuccess
}

func (a *App) RunImport(args []string) int {
	if len(args) == 0 {
		fmt.Fprintf(os.Stderr, "Usage: workspace add <path-to-existing-project>\n")
		return ExitGeneralError
	}

	sourcePath, err := config.ExpandPath(args[0])
	if err != nil {
		fmt.Fprintf(os.Stderr, "Invalid path: %v\n", err)
		return ExitGeneralError
	}

	info, err := os.Stat(sourcePath)
	if err != nil || !info.IsDir() {
		fmt.Fprintf(os.Stderr, "Error: directory %q does not exist\n", sourcePath)
		return ExitGeneralError
	}

	projectName := filepath.Base(sourcePath)
	if err := a.Config.ValidateSSD(); err != nil {
		fmt.Fprintf(os.Stderr, "Setup Error: %v\n", err)
		return ExitConfigError
	}

	targetSSDPath := filepath.Join(a.Config.SSDDir, projectName)
	if _, err := os.Stat(targetSSDPath); err == nil {
		fmt.Fprintf(os.Stderr, "Error: project %q already exists in SSD storage (%s)\n", projectName, targetSSDPath)
		return ExitGeneralError
	}

	fmt.Printf("Importing existing project %q into SSD storage...\n", projectName)
	fmt.Printf("Source: %s\nTarget: %s\n", sourcePath, targetSSDPath)

	syncEngine, err := sync.NewSyncEngine()
	if err != nil {
		fmt.Fprintf(os.Stderr, "Error: %v\n", err)
		return ExitGeneralError
	}

	syncOpts := sync.SyncOptions{
		Direction: sync.DirectionArchive,
		DryRun:    false,
	}

	if _, err := syncEngine.Sync(sourcePath, targetSSDPath, syncOpts); err != nil {
		fmt.Fprintf(os.Stderr, "Import failed: %v\n", err)
		_ = os.RemoveAll(targetSSDPath)
		return ExitGeneralError
	}

	if err := verify.CompareTrees(sourcePath, targetSSDPath, false); err != nil {
		fmt.Fprintf(os.Stderr, "Import verification failed: %v\n", err)
		_ = os.RemoveAll(targetSSDPath)
		return ExitVerificationFailed
	}

	fmt.Printf("\nSuccessfully imported %q into workspace SSD cold storage!\n", projectName)
	fmt.Printf("You can now switch to it anytime by running:\n  workspace %s\n", projectName)
	return ExitSuccess
}

func (a *App) RunInit(args []string) int {
	fs := flag.NewFlagSet("init", flag.ContinueOnError)
	ssdPath := fs.String("ssd", "", "Custom external SSD storage path")
	localPath := fs.String("local", "", "Custom local active directory path")
	if err := fs.Parse(args); err != nil {
		return ExitGeneralError
	}

	if *ssdPath != "" {
		expanded, err := config.ExpandPath(*ssdPath)
		if err != nil {
			fmt.Fprintf(os.Stderr, "Invalid SSD path: %v\n", err)
			return ExitConfigError
		}
		a.Config.SSDDir = expanded
	}

	if *localPath != "" {
		expanded, err := config.ExpandPath(*localPath)
		if err != nil {
			fmt.Fprintf(os.Stderr, "Invalid local path: %v\n", err)
			return ExitConfigError
		}
		a.Config.LocalDir = expanded
	}

	// Save configuration
	if err := config.SaveDefaultConfig(a.Config); err != nil {
		fmt.Fprintf(os.Stderr, "Failed saving config to %s: %v\n", a.Config.ConfigPath, err)
		return ExitConfigError
	}

	fmt.Printf("Workspace configuration saved to: %s\n", a.Config.ConfigPath)
	fmt.Printf("  LOCAL_DIR = %s\n", a.Config.LocalDir)
	fmt.Printf("  SSD_DIR   = %s\n", a.Config.SSDDir)

	// Ensure local directory exists
	if err := a.Config.EnsureLocalDir(); err != nil {
		fmt.Fprintf(os.Stderr, "Error creating local dir %s: %v\n", a.Config.LocalDir, err)
		return ExitConfigError
	}

	// Ensure SSD directory exists
	if err := os.MkdirAll(a.Config.SSDDir, 0755); err != nil {
		fmt.Fprintf(os.Stderr, "Warning: could not create SSD directory %s: %v\n", a.Config.SSDDir, err)
	}

	// Check if a new project name was passed to create
	positional := fs.Args()
	if len(positional) > 0 {
		projectName := positional[0]
		projectSSDPath := filepath.Join(a.Config.SSDDir, projectName)
		if err := os.MkdirAll(projectSSDPath, 0755); err != nil {
			fmt.Fprintf(os.Stderr, "Failed creating project directory %s: %v\n", projectSSDPath, err)
			return ExitGeneralError
		}
		fmt.Printf("\nInitialized new project %q on SSD at:\n  %s\n", projectName, projectSSDPath)
		fmt.Printf("Run 'workspace %s' to activate it locally.\n", projectName)
	} else {
		fmt.Println("\nWorkspace initialized successfully! Run 'workspace doctor' to check drive status.")
	}

	return ExitSuccess
}

func (a *App) RunList() int {
	if err := a.Config.ValidateSSD(); err != nil {
		fmt.Fprintf(os.Stderr, "Error: %v\n", err)
		return ExitConfigError
	}

	entries, err := os.ReadDir(a.Config.SSDDir)
	if err != nil {
		fmt.Fprintf(os.Stderr, "Error listing SSD projects in %s: %v\n", a.Config.SSDDir, err)
		return ExitGeneralError
	}

	st, _ := state.GetActiveProject(a.Config.LocalDir)
	activeName := st.ProjectName

	fmt.Printf("Available projects on SSD (%s):\n", a.Config.SSDDir)
	found := false
	for _, entry := range entries {
		if entry.IsDir() && !filepath.HasPrefix(entry.Name(), ".") {
			found = true
			if entry.Name() == activeName {
				fmt.Printf("  * %s (active locally)\n", entry.Name())
			} else {
				fmt.Printf("    %s\n", entry.Name())
			}
		}
	}

	if !found {
		fmt.Println("  (No projects found)")
	}

	return ExitSuccess
}

func (a *App) RunStatus(args []string) int {
	fs := flag.NewFlagSet("status", flag.ContinueOnError)
	pathOnly := fs.Bool("path", false, "Output only the absolute local path")
	if err := fs.Parse(args); err != nil {
		return ExitGeneralError
	}

	st, err := state.GetActiveProject(a.Config.LocalDir)
	if err != nil {
		fmt.Fprintf(os.Stderr, "Error reading active project state: %v\n", err)
		return ExitGeneralError
	}

	if st.ProjectName == "" {
		if *pathOnly {
			return ExitSuccess
		}
		fmt.Println("No project is currently active locally.")
		fmt.Printf("Local directory: %s\n", a.Config.LocalDir)
		return ExitSuccess
	}

	activePath := filepath.Join(a.Config.LocalDir, st.ProjectName)
	if *pathOnly {
		fmt.Println(activePath)
		return ExitSuccess
	}

	fmt.Printf("Active Project: %s\n", st.ProjectName)
	fmt.Printf("Local Path:     %s\n", activePath)
	if !st.ActivatedAt.IsZero() {
		fmt.Printf("Active Since:   %s\n", st.ActivatedAt.Format("2006-01-02 15:04:05"))
	}

	return ExitSuccess
}

func (a *App) RunDoctor() int {
	fmt.Println("Running workspace doctor checks...")
	report, err := doctor.DiagnoseAndRepair(a.Config, true)
	if err != nil {
		fmt.Fprintf(os.Stderr, "Doctor failed: %v\n", err)
		return ExitGeneralError
	}

	for _, issue := range report.Issues {
		prefix := fmt.Sprintf("[%s]", issue.Severity)
		fmt.Printf("%-12s %s\n", prefix, issue.Message)
	}

	if report.ManualAttention {
		fmt.Println("\n[ATTENTION] Manual intervention required for one or more issues above.")
		return ExitGeneralError
	}

	fmt.Println("\nDoctor checks completed successfully.")
	return ExitSuccess
}

func (a *App) RunLog() int {
	entries, err := a.Logger.ReadLogs(20)
	if err != nil {
		fmt.Fprintf(os.Stderr, "Error reading logs: %v\n", err)
		return ExitGeneralError
	}

	if len(entries) == 0 {
		fmt.Println("No log entries found.")
		return ExitSuccess
	}

	fmt.Printf("Recent workspace operations (%s):\n\n", a.Config.LogFile)
	for _, entry := range entries {
		fmt.Printf("[%s] %-8s status=%-8s target=%-12s duration=%dms %s\n",
			entry.Timestamp.Format("2006-01-02 15:04:05"),
			entry.Operation,
			entry.Status,
			entry.Project,
			entry.DurationMS,
			entry.Message,
		)
	}

	return ExitSuccess
}

func (a *App) PrintShellIntegration() {
	snippet := `# Add this snippet to your ~/.zshrc or ~/.bashrc
workspace() {
  command workspace "$@"
  local exit_code=$?
  if [ $exit_code -eq 0 ]; then
    case "$1" in
      add|import|init|list|status|doctor|log|setup-shell|help|-h|--help|"")
        ;;
      *)
        local active_path=$(command workspace status --path 2>/dev/null)
        if [ -n "$active_path" ] && [ -d "$active_path" ]; then
          cd "$active_path"
        fi
        ;;
    esac
  fi
  return $exit_code
}
`
	fmt.Print(snippet)
}

func (a *App) PrintCompletion() {
	snippet := `#compdef workspace

_workspace() {
  local -a subcommands
  local -a projects

  subcommands=(
    'init:Initialize workspace config or new project'
    'add:Import existing directory to SSD'
    'sync:Sync active repositories to SSD'
    'manage:Launch interactive TUI menu'
    'list:List available projects on SSD'
    'status:Show active local project'
    'doctor:Diagnose and repair inconsistencies'
    'log:Show operation logs'
    'setup-shell:Print shell wrapper function'
    'completion:Generate zsh auto-completion script'
    'help:Show usage help'
  )

  if (( CURRENT == 2 )); then
    _describe -t commands 'workspace commands' subcommands
    projects=($(command workspace list 2>/dev/null | awk '{print $1}' | grep -v '^Available' | grep -v '^\*'))
    if [[ ${#projects[@]} -gt 0 ]]; then
      compadd -a projects
    fi
  fi
}

_workspace "$@"
`
	fmt.Print(snippet)
}

func (a *App) RunSwitch(targetName string, flagArgs []string) int {
	startTime := time.Now()

	fs := flag.NewFlagSet("switch", flag.ContinueOnError)
	dryRun := fs.Bool("dry-run", false, "Simulate sync without modifying files")
	paranoid := fs.Bool("paranoid", false, "Force SHA256 checksum verification")
	excludeBuild := fs.Bool("exclude-build", false, "Exclude heavy build artifacts (node_modules, target, etc.)")
	force := fs.Bool("force", false, "Bypass git dirty warnings")
	profile := fs.String("profile", "", "Workspace profile (e.g. work, personal)")
	if err := fs.Parse(flagArgs); err != nil {
		return ExitGeneralError
	}

	if *profile != "" {
		if cfg, err := config.LoadWithProfile(*profile); err == nil {
			a.Config = cfg
		}
	}

	// Step 1: Acquire lock
	lck, err := lock.Acquire(a.Config.LockFile)
	if err != nil {
		fmt.Fprintf(os.Stderr, "Error: %v\n", err)
		_ = a.Logger.Log(logger.LogEntry{
			Operation:  "switch",
			Project:    targetName,
			Status:     "failure",
			DurationMS: time.Since(startTime).Milliseconds(),
			Message:    err.Error(),
		})
		return ExitLockContention
	}
	defer lck.Release()

	// Step 2: Validate SSD is mounted
	if err := a.Config.ValidateSSD(); err != nil {
		fmt.Fprintf(os.Stderr, "Setup Error: %v\n", err)
		return ExitConfigError
	}

	// Ensure local directory exists
	if err := a.Config.EnsureLocalDir(); err != nil {
		fmt.Fprintf(os.Stderr, "Setup Error: %v\n", err)
		return ExitConfigError
	}

	// Step 3: Validate target project exists on SSD
	targetSSDPath := filepath.Join(a.Config.SSDDir, targetName)
	if info, err := os.Stat(targetSSDPath); err != nil || !info.IsDir() {
		fmt.Fprintf(os.Stderr, "Error: target project %q not found on SSD (%s)\nSuggest running: workspace list\n", targetName, a.Config.SSDDir)
		return ExitGeneralError
	}

	// Step 4: Read current marker
	st, err := state.GetActiveProject(a.Config.LocalDir)
	if err != nil {
		fmt.Fprintf(os.Stderr, "Error reading state: %v\n", err)
		return ExitGeneralError
	}

	currentActive := st.ProjectName

	if currentActive == targetName {
		activeLocalPath := filepath.Join(a.Config.LocalDir, targetName)
		fmt.Printf("Project %q is already active locally at %s\n", targetName, activeLocalPath)
		return ExitSuccess
	}

	// Git Safety Check on current active project
	if currentActive != "" && currentActive != "TRANSITIONAL" {
		currentLocalPath := filepath.Join(a.Config.LocalDir, currentActive)
		if gitSt, err := git.GetRepoStatus(currentLocalPath); err == nil && gitSt.IsRepo {
			if warn := gitSt.FormatWarning(); warn != "" {
				if !*force {
					fmt.Fprintf(os.Stderr, "[GIT WARNING] %s\nPass '--force' to proceed with archiving uncommitted/unpushed work.\n", warn)
					return ExitGeneralError
				}
				fmt.Printf("[GIT WARNING OVERRIDDEN] %s\n", warn)
			}
		}
	}

	syncEngine, err := sync.NewSyncEngine()
	if err != nil {
		fmt.Fprintf(os.Stderr, "Error: %v\n", err)
		return ExitGeneralError
	}

	// Step 5: ARCHIVE phase (if current active project exists locally)
	if currentActive != "" && currentActive != "TRANSITIONAL" {
		currentLocalPath := filepath.Join(a.Config.LocalDir, currentActive)
		currentSSDPath := filepath.Join(a.Config.SSDDir, currentActive)

		if _, err := os.Stat(currentLocalPath); err == nil {
			sp := spinner.New(fmt.Sprintf("[1/2] Archiving %q -> %s", currentActive, currentSSDPath))
			sp.Start()

			syncOpts := sync.SyncOptions{
				Direction:    sync.DirectionArchive,
				DryRun:       *dryRun,
				ExcludeBuild: *excludeBuild,
			}

			syncRes, err := syncEngine.Sync(currentLocalPath, currentSSDPath, syncOpts)
			if err != nil {
				sp.StopFail(fmt.Sprintf("Archive failed for %q: %v", currentActive, err))
				_ = a.Logger.Log(logger.LogEntry{
					Operation:  "archive",
					Project:    currentActive,
					Status:     "failure",
					DurationMS: time.Since(startTime).Milliseconds(),
					Message:    err.Error(),
				})
				return ExitGeneralError
			}

			if !*dryRun {
				// Verify archive
				sp.UpdateMessage(fmt.Sprintf("Verifying archived files for %q...", currentActive))
				if err := verify.CompareTrees(currentLocalPath, currentSSDPath, *paranoid); err != nil {
					sp.StopFail(fmt.Sprintf("Archive verification failed for %q: %v", currentActive, err))
					_ = a.Logger.Log(logger.LogEntry{
						Operation:  "archive_verify",
						Project:    currentActive,
						Status:     "failure",
						DurationMS: time.Since(startTime).Milliseconds(),
						Message:    err.Error(),
					})
					return ExitVerificationFailed
				}

				// Only delete local copy on verification success
				sp.UpdateMessage(fmt.Sprintf("Cleaning up local copy for %q...", currentActive))
				if err := os.RemoveAll(currentLocalPath); err != nil {
					fmt.Fprintf(os.Stderr, "Warning: failed to remove local active dir %s: %v\n", currentLocalPath, err)
				}
				sp.Stop(fmt.Sprintf("Archived %q to SSD", currentActive))
			} else {
				sp.Stop(fmt.Sprintf("[DRY-RUN] Archive sync simulated for %q", currentActive))
				fmt.Println(syncRes.Stats)
			}
		}
	}

	// Step 6: Update marker to transitional state
	if !*dryRun {
		_ = state.SetTransitionalState(a.Config.LocalDir)
	}

	// Step 7: ACTIVATE phase (target project -> local)
	targetLocalPath := filepath.Join(a.Config.LocalDir, targetName)

	// Pre-flight check: compute target size and verify free local disk space
	targetStats, err := verify.GetTreeStats(targetSSDPath)
	if err == nil {
		if err := verify.CheckDiskSpace(a.Config.LocalDir, targetStats.TotalBytes); err != nil {
			fmt.Fprintf(os.Stderr, "ACTIVATION ABORTED: Disk space check failed: %v\n", err)
			return ExitGeneralError
		}
	}

	spAct := spinner.New(fmt.Sprintf("[2/2] Activating %q -> %s", targetName, targetLocalPath))
	spAct.Start()

	syncOpts := sync.SyncOptions{
		Direction:    sync.DirectionActivate,
		DryRun:       *dryRun,
		ExcludeBuild: *excludeBuild,
	}

	syncRes, err := syncEngine.Sync(targetSSDPath, targetLocalPath, syncOpts)
	if err != nil {
		spAct.StopFail(fmt.Sprintf("Activation failed for %q: %v", targetName, err))
		if !*dryRun {
			_ = os.RemoveAll(targetLocalPath)
		}
		_ = a.Logger.Log(logger.LogEntry{
			Operation:  "activate",
			Project:    targetName,
			Status:     "failure",
			DurationMS: time.Since(startTime).Milliseconds(),
			Message:    err.Error(),
		})
		return ExitGeneralError
	}

	if !*dryRun {
		// Verify activation
		spAct.UpdateMessage(fmt.Sprintf("Verifying activated files for %q...", targetName))
		if err := verify.CompareTrees(targetSSDPath, targetLocalPath, *paranoid); err != nil {
			spAct.StopFail(fmt.Sprintf("Activation verification failed for %q: %v", targetName, err))
			_ = os.RemoveAll(targetLocalPath)
			_ = a.Logger.Log(logger.LogEntry{
				Operation:  "activate_verify",
				Project:    targetName,
				Status:     "failure",
				DurationMS: time.Since(startTime).Milliseconds(),
				Message:    err.Error(),
			})
			return ExitVerificationFailed
		}

		spAct.Stop(fmt.Sprintf("Activated %q locally", targetName))

		// Step 8: Write active marker
		if err := state.SetActiveProject(a.Config.LocalDir, targetName); err != nil {
			fmt.Fprintf(os.Stderr, "Warning: failed to update active marker: %v\n", err)
		}
	} else {
		spAct.Stop(fmt.Sprintf("[DRY-RUN] Activation sync simulated for %q", targetName))
		fmt.Println(syncRes.Stats)
	}

	duration := time.Since(startTime).Milliseconds()

	// Log success
	_ = a.Logger.Log(logger.LogEntry{
		Operation:  "switch",
		Project:    targetName,
		Archived:   currentActive,
		Status:     "success",
		DurationMS: duration,
		Message:    fmt.Sprintf("Successfully activated %s", targetName),
	})

	// macOS Desktop Notification
	notify.Notify("Workspace", fmt.Sprintf("Activated project '%s'", targetName))

	// Step 10: Print new local path
	fmt.Printf("\nSuccessfully activated project %q\nLocal path: %s\n", targetName, targetLocalPath)
	return ExitSuccess
}
