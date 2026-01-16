// Package app provides global path management
package app

import (
	"os"
	"path/filepath"
	"runtime"
)

// Paths holds all global paths
type Paths struct {
	Data   string // Data directory (~/.local/share/opencode)
	Config string // Config directory (~/.config/opencode)
	Cache  string // Cache directory (~/.cache/opencode)
	State  string // State directory (~/.local/state/opencode)
	Log    string // Log directory
	Bin    string // Binary directory
}

// GlobalPaths returns the global paths based on XDG spec
func GlobalPaths() *Paths {
	var dataDir, configDir, cacheDir, stateDir string

	switch runtime.GOOS {
	case "darwin":
		homeDir, _ := os.UserHomeDir()
		// macOS follows XDG-like structure
		dataDir = getEnvOrDefault("XDG_DATA_HOME", filepath.Join(homeDir, ".local", "share", "opencode"))
		configDir = getEnvOrDefault("XDG_CONFIG_HOME", filepath.Join(homeDir, ".config", "opencode"))
		cacheDir = getEnvOrDefault("XDG_CACHE_HOME", filepath.Join(homeDir, ".cache", "opencode"))
		stateDir = getEnvOrDefault("XDG_STATE_HOME", filepath.Join(homeDir, ".local", "state", "opencode"))

	case "linux":
		homeDir, _ := os.UserHomeDir()
		dataDir = getEnvOrDefault("XDG_DATA_HOME", filepath.Join(homeDir, ".local", "share", "opencode"))
		configDir = getEnvOrDefault("XDG_CONFIG_HOME", filepath.Join(homeDir, ".config", "opencode"))
		cacheDir = getEnvOrDefault("XDG_CACHE_HOME", filepath.Join(homeDir, ".cache", "opencode"))
		stateDir = getEnvOrDefault("XDG_STATE_HOME", filepath.Join(homeDir, ".local", "state", "opencode"))

	case "windows":
		appData := os.Getenv("APPDATA")
		localAppData := os.Getenv("LOCALAPPDATA")
		if appData == "" {
			homeDir, _ := os.UserHomeDir()
			appData = filepath.Join(homeDir, "AppData", "Roaming")
		}
		if localAppData == "" {
			homeDir, _ := os.UserHomeDir()
			localAppData = filepath.Join(homeDir, "AppData", "Local")
		}
		dataDir = filepath.Join(appData, "opencode", "data")
		configDir = filepath.Join(appData, "opencode", "config")
		cacheDir = filepath.Join(localAppData, "opencode", "cache")
		stateDir = filepath.Join(localAppData, "opencode", "state")

	default:
		// Fallback to home directory
		homeDir, _ := os.UserHomeDir()
		baseDir := filepath.Join(homeDir, ".opencode")
		dataDir = filepath.Join(baseDir, "data")
		configDir = filepath.Join(baseDir, "config")
		cacheDir = filepath.Join(baseDir, "cache")
		stateDir = filepath.Join(baseDir, "state")
	}

	return &Paths{
		Data:   dataDir,
		Config: configDir,
		Cache:  cacheDir,
		State:  stateDir,
		Log:    filepath.Join(dataDir, "log"),
		Bin:    filepath.Join(dataDir, "bin"),
	}
}

// getEnvOrDefault returns env value or default
func getEnvOrDefault(key, defaultVal string) string {
	if val := os.Getenv(key); val != "" {
		// Append "opencode" to XDG paths
		return filepath.Join(val, "opencode")
	}
	return defaultVal
}

// EnsureGlobalDirs creates all global directories
func EnsureGlobalDirs() error {
	paths := GlobalPaths()

	dirs := []string{
		paths.Data,
		paths.Config,
		paths.Cache,
		paths.State,
		paths.Log,
		paths.Bin,
	}

	for _, dir := range dirs {
		if err := os.MkdirAll(dir, 0755); err != nil {
			return err
		}
	}

	return nil
}
