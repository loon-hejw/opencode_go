// Package project provides project management and VCS integration
package project

import (
	"crypto/sha256"
	"encoding/hex"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/anthropics/opencode/internal/bus"
)

// Event types for project changes
const (
	EventProjectUpdated = "project.updated"
	EventBranchUpdated  = "vcs.branch.updated"
)

// VCSType represents the type of version control system
type VCSType string

const (
	VCSGit  VCSType = "git"
	VCSNone VCSType = ""
)

// ProjectInfo represents project metadata
type ProjectInfo struct {
	ID         string     `json:"id"`
	Name       string     `json:"name,omitempty"`
	Directory  string     `json:"directory"`
	Worktree   string     `json:"worktree"`
	VCS        VCSType    `json:"vcs,omitempty"`
	Branch     string     `json:"branch,omitempty"`
	Icon       *Icon      `json:"icon,omitempty"`
	Time       TimeInfo   `json:"time"`
	Sandboxes  []string   `json:"sandboxes,omitempty"`
}

// Icon represents project icon configuration
type Icon struct {
	URL   string `json:"url,omitempty"`
	Color string `json:"color,omitempty"`
}

// TimeInfo represents project timestamps
type TimeInfo struct {
	Created     int64 `json:"created"`
	Updated     int64 `json:"updated"`
	Initialized int64 `json:"initialized,omitempty"`
}

// Manager manages project discovery and state
type Manager struct {
	mu sync.RWMutex

	// Current project
	current *ProjectInfo

	// Event bus
	eventBus *bus.EventBus

	// Git information
	gitRoot       string
	currentBranch string

	// File watcher subscription
	watcherSub *bus.Subscription

	// Context for shutdown
	ctx    chan struct{}
	closed bool
}

// ManagerOptions contains options for creating a manager
type ManagerOptions struct {
	Directory string
	EventBus  *bus.EventBus
}

// NewManager creates a new project manager
func NewManager(opts ManagerOptions) (*Manager, error) {
	eventBus := opts.EventBus
	if eventBus == nil {
		eventBus = bus.Global()
	}

	m := &Manager{
		eventBus: eventBus,
		ctx:      make(chan struct{}),
	}

	// Discover project from directory
	project, err := m.discoverProject(opts.Directory)
	if err != nil {
		return nil, err
	}

	m.current = project
	return m, nil
}

// Current returns the current project
func (m *Manager) Current() *ProjectInfo {
	m.mu.RLock()
	defer m.mu.RUnlock()
	return m.current
}

// discoverProject discovers project information from a directory
func (m *Manager) discoverProject(directory string) (*ProjectInfo, error) {
	if directory == "" {
		var err error
		directory, err = os.Getwd()
		if err != nil {
			return nil, err
		}
	}

	absDir, err := filepath.Abs(directory)
	if err != nil {
		return nil, err
	}

	project := &ProjectInfo{
		Directory: absDir,
		Time: TimeInfo{
			Created: time.Now().Unix(),
			Updated: time.Now().Unix(),
		},
	}

	// Find git root
	gitRoot := findGitRoot(absDir)
	if gitRoot != "" {
		project.VCS = VCSGit
		project.Worktree = gitRoot
		project.ID = generateProjectID(gitRoot)
		project.Name = filepath.Base(gitRoot)

		// Get current branch
		branch, err := getCurrentBranch(gitRoot)
		if err == nil {
			project.Branch = branch
			m.currentBranch = branch
		}

		m.gitRoot = gitRoot
	} else {
		project.Worktree = absDir
		project.ID = generateProjectID(absDir)
		project.Name = filepath.Base(absDir)
	}

	return project, nil
}

// StartBranchWatcher starts watching for branch changes
func (m *Manager) StartBranchWatcher() {
	if m.gitRoot == "" {
		return
	}

	// Subscribe to file watcher events
	m.watcherSub = m.eventBus.Subscribe("file.watcher.updated")

	go func() {
		for {
			select {
			case <-m.ctx:
				return
			case event, ok := <-m.watcherSub.Events():
				if !ok {
					return
				}

				// Check if HEAD file changed
				if fileEvent, ok := event.(map[string]interface{}); ok {
					if file, ok := fileEvent["file"].(string); ok {
						if strings.HasSuffix(file, "HEAD") {
							m.checkBranchChange()
						}
					}
				}
			}
		}
	}()
}

// checkBranchChange checks if the branch has changed
func (m *Manager) checkBranchChange() {
	if m.gitRoot == "" {
		return
	}

	newBranch, err := getCurrentBranch(m.gitRoot)
	if err != nil {
		return
	}

	m.mu.Lock()
	oldBranch := m.currentBranch
	if newBranch != oldBranch {
		m.currentBranch = newBranch
		if m.current != nil {
			m.current.Branch = newBranch
		}
	}
	m.mu.Unlock()

	if newBranch != oldBranch {
		m.eventBus.Publish(EventBranchUpdated, map[string]string{
			"branch": newBranch,
		})
	}
}

// Stop stops the project manager
func (m *Manager) Stop() {
	m.mu.Lock()
	if m.closed {
		m.mu.Unlock()
		return
	}
	m.closed = true
	close(m.ctx)
	m.mu.Unlock()

	if m.watcherSub != nil {
		m.watcherSub.Close()
	}
}

// UpdateProject updates project metadata
func (m *Manager) UpdateProject(name string, icon *Icon) error {
	m.mu.Lock()
	defer m.mu.Unlock()

	if m.current == nil {
		return nil
	}

	if name != "" {
		m.current.Name = name
	}
	if icon != nil {
		m.current.Icon = icon
	}
	m.current.Time.Updated = time.Now().Unix()

	m.eventBus.Publish(EventProjectUpdated, m.current)
	return nil
}

// Helper functions

// findGitRoot finds the git root directory
func findGitRoot(dir string) string {
	current := dir
	for {
		gitDir := filepath.Join(current, ".git")
		if info, err := os.Stat(gitDir); err == nil {
			// Could be a file (worktree) or directory
			if info.IsDir() || info.Mode().IsRegular() {
				return current
			}
		}

		parent := filepath.Dir(current)
		if parent == current {
			return ""
		}
		current = parent
	}
}

// generateProjectID generates a unique project ID from the directory
func generateProjectID(dir string) string {
	// Try to get git root commit
	cmd := exec.Command("git", "rev-list", "--max-parents=0", "--all")
	cmd.Dir = dir
	output, err := cmd.Output()
	if err == nil && len(output) > 0 {
		// Use first root commit
		lines := strings.Split(strings.TrimSpace(string(output)), "\n")
		if len(lines) > 0 && len(lines[0]) >= 7 {
			return lines[0][:7]
		}
	}

	// Fall back to hash of directory path
	hash := sha256.Sum256([]byte(dir))
	return hex.EncodeToString(hash[:])[:7]
}

// getCurrentBranch gets the current git branch
func getCurrentBranch(gitRoot string) (string, error) {
	cmd := exec.Command("git", "rev-parse", "--abbrev-ref", "HEAD")
	cmd.Dir = gitRoot
	output, err := cmd.Output()
	if err != nil {
		return "", err
	}
	return strings.TrimSpace(string(output)), nil
}

// IsGitRepository checks if a directory is a git repository
func IsGitRepository(dir string) bool {
	return findGitRoot(dir) != ""
}

// GetGitRoot returns the git root for a directory
func GetGitRoot(dir string) string {
	return findGitRoot(dir)
}

// GetCurrentBranch returns the current branch for a directory
func GetCurrentBranch(dir string) (string, error) {
	gitRoot := findGitRoot(dir)
	if gitRoot == "" {
		return "", nil
	}
	return getCurrentBranch(gitRoot)
}

// Global manager instance
var (
	globalManager     *Manager
	globalManagerOnce sync.Once
)

// Global returns the global project manager
func Global() *Manager {
	globalManagerOnce.Do(func() {
		cwd, _ := os.Getwd()
		globalManager, _ = NewManager(ManagerOptions{
			Directory: cwd,
		})
	})
	return globalManager
}

// SetGlobal sets the global project manager
func SetGlobal(m *Manager) {
	globalManager = m
}
