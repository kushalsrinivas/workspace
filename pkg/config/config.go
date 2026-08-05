package config

import (
	"bufio"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

type Config struct {
	ConfigPath string
	Profile    string
	LocalDir   string
	SSDDir     string
	LogFile    string
	LockFile   string
}

// DefaultConfig returns a Config with default paths
func DefaultConfig() (*Config, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return nil, fmt.Errorf("failed to get user home directory: %w", err)
	}

	configPath := filepath.Join(home, ".workspace.conf")
	return &Config{
		ConfigPath: configPath,
		Profile:    "default",
		LocalDir:   filepath.Join(home, "Projects", "active"),
		SSDDir:     "/Volumes/SSD/Projects",
		LogFile:    filepath.Join(home, ".workspace.log"),
		LockFile:   filepath.Join(home, ".workspace.lock"),
	}, nil
}

// ExpandPath expands leading ~ to user home directory
func ExpandPath(path string) (string, error) {
	if path == "" {
		return "", nil
	}
	if path == "~" || strings.HasPrefix(path, "~/") {
		home, err := os.UserHomeDir()
		if err != nil {
			return "", err
		}
		if path == "~" {
			return home, nil
		}
		return filepath.Join(home, path[2:]), nil
	}
	return filepath.Clean(path), nil
}

// Load loads configuration with optional profile override from ~/.workspace.conf
func Load() (*Config, error) {
	profile := os.Getenv("WORKSPACE_PROFILE")
	return LoadWithProfile(profile)
}

// LoadWithProfile loads configuration for a specific profile (e.g. "work", "personal")
func LoadWithProfile(profileName string) (*Config, error) {
	cfg, err := DefaultConfig()
	if err != nil {
		return nil, err
	}

	if envConfig := os.Getenv("WORKSPACE_CONFIG"); envConfig != "" {
		cfg.ConfigPath = envConfig
	}

	expandedConfigPath, err := ExpandPath(cfg.ConfigPath)
	if err != nil {
		return nil, fmt.Errorf("invalid config path: %w", err)
	}
	cfg.ConfigPath = expandedConfigPath

	if profileName != "" {
		cfg.Profile = profileName
	}

	// If config file exists, parse INI style sections
	if _, err := os.Stat(cfg.ConfigPath); err == nil {
		file, err := os.Open(cfg.ConfigPath)
		if err == nil {
			defer file.Close()
			scanner := bufio.NewScanner(file)
			currentSection := "default"

			for scanner.Scan() {
				line := strings.TrimSpace(scanner.Text())
				if line == "" || strings.HasPrefix(line, "#") {
					continue
				}

				// Check section header e.g. [profile.work] or [work]
				if strings.HasPrefix(line, "[") && strings.HasSuffix(line, "]") {
					sec := strings.Trim(line, "[]")
					sec = strings.TrimPrefix(sec, "profile.")
					currentSection = strings.TrimSpace(sec)
					continue
				}

				// Key-value pair
				parts := strings.SplitN(line, "=", 2)
				if len(parts) == 2 {
					key := strings.TrimSpace(parts[0])
					val := strings.TrimSpace(parts[1])
					val, _ = ExpandPath(val)

					if currentSection == "default" || currentSection == cfg.Profile {
						switch key {
						case "LOCAL_DIR":
							cfg.LocalDir = val
						case "SSD_DIR":
							cfg.SSDDir = val
						case "LOG_FILE":
							cfg.LogFile = val
						case "LOCK_FILE":
							cfg.LockFile = val
						}
					}
				}
			}
		}
	} else if os.IsNotExist(err) {
		_ = SaveDefaultConfig(cfg)
	}

	// Environment variable overrides
	if envLocal := os.Getenv("WORKSPACE_LOCAL_DIR"); envLocal != "" {
		cfg.LocalDir, _ = ExpandPath(envLocal)
	}
	if envSSD := os.Getenv("WORKSPACE_SSD_DIR"); envSSD != "" {
		cfg.SSDDir, _ = ExpandPath(envSSD)
	}

	return cfg, nil
}

func SaveDefaultConfig(cfg *Config) error {
	dir := filepath.Dir(cfg.ConfigPath)
	if err := os.MkdirAll(dir, 0755); err != nil {
		return err
	}
	content := fmt.Sprintf("# Workspace Configuration\nLOCAL_DIR=%s\nSSD_DIR=%s\nLOG_FILE=%s\nLOCK_FILE=%s\n",
		cfg.LocalDir, cfg.SSDDir, cfg.LogFile, cfg.LockFile)
	return os.WriteFile(cfg.ConfigPath, []byte(content), 0644)
}

// ValidateSSD checks if the SSD directory exists and is accessible
func (c *Config) ValidateSSD() error {
	info, err := os.Stat(c.SSDDir)
	if err != nil {
		if os.IsNotExist(err) {
			return fmt.Errorf("SSD directory %q does not exist or drive is not mounted", c.SSDDir)
		}
		return fmt.Errorf("cannot access SSD directory %q: %w", c.SSDDir, err)
	}
	if !info.IsDir() {
		return fmt.Errorf("SSD path %q is not a directory", c.SSDDir)
	}
	return nil
}

// EnsureLocalDir ensures the local active directory exists
func (c *Config) EnsureLocalDir() error {
	return os.MkdirAll(c.LocalDir, 0755)
}
