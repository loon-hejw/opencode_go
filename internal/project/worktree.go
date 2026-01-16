// Package project provides git worktree management
package project

import (
	"fmt"
	"math/rand"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"
)

// Worktree represents a git worktree
type Worktree struct {
	Name      string `json:"name"`
	Branch    string `json:"branch"`
	Directory string `json:"directory"`
}

// WorktreeManager manages git worktrees
type WorktreeManager struct {
	projectID   string
	gitRoot     string
	storageRoot string
}

// NewWorktreeManager creates a new worktree manager
func NewWorktreeManager(projectID, gitRoot, storageRoot string) *WorktreeManager {
	return &WorktreeManager{
		projectID:   projectID,
		gitRoot:     gitRoot,
		storageRoot: storageRoot,
	}
}

// Create creates a new git worktree
func (m *WorktreeManager) Create(name string) (*Worktree, error) {
	if m.gitRoot == "" {
		return nil, fmt.Errorf("not a git repository")
	}

	// Generate name if not provided
	if name == "" {
		var err error
		name, err = m.generateUniqueName()
		if err != nil {
			return nil, err
		}
	}

	// Create worktree directory
	worktreeDir := filepath.Join(m.storageRoot, "worktree", m.projectID, name)
	if err := os.MkdirAll(filepath.Dir(worktreeDir), 0755); err != nil {
		return nil, fmt.Errorf("failed to create worktree directory: %w", err)
	}

	// Branch name
	branch := fmt.Sprintf("opencode/%s", name)

	// Check if branch already exists
	if branchExists(m.gitRoot, branch) {
		return nil, fmt.Errorf("branch %s already exists", branch)
	}

	// Create worktree
	cmd := exec.Command("git", "worktree", "add", "-b", branch, worktreeDir)
	cmd.Dir = m.gitRoot
	output, err := cmd.CombinedOutput()
	if err != nil {
		return nil, fmt.Errorf("failed to create worktree: %s", string(output))
	}

	return &Worktree{
		Name:      name,
		Branch:    branch,
		Directory: worktreeDir,
	}, nil
}

// List lists all worktrees
func (m *WorktreeManager) List() ([]*Worktree, error) {
	if m.gitRoot == "" {
		return nil, fmt.Errorf("not a git repository")
	}

	cmd := exec.Command("git", "worktree", "list", "--porcelain")
	cmd.Dir = m.gitRoot
	output, err := cmd.Output()
	if err != nil {
		return nil, err
	}

	var worktrees []*Worktree
	lines := strings.Split(string(output), "\n")

	var current *Worktree
	for _, line := range lines {
		if strings.HasPrefix(line, "worktree ") {
			if current != nil {
				worktrees = append(worktrees, current)
			}
			current = &Worktree{
				Directory: strings.TrimPrefix(line, "worktree "),
			}
		} else if strings.HasPrefix(line, "branch ") && current != nil {
			current.Branch = strings.TrimPrefix(line, "branch refs/heads/")
			// Extract name from branch
			if strings.HasPrefix(current.Branch, "opencode/") {
				current.Name = strings.TrimPrefix(current.Branch, "opencode/")
			} else {
				current.Name = filepath.Base(current.Directory)
			}
		}
	}
	if current != nil {
		worktrees = append(worktrees, current)
	}

	return worktrees, nil
}

// Remove removes a worktree
func (m *WorktreeManager) Remove(name string) error {
	if m.gitRoot == "" {
		return fmt.Errorf("not a git repository")
	}

	worktreeDir := filepath.Join(m.storageRoot, "worktree", m.projectID, name)

	// Remove worktree from git
	cmd := exec.Command("git", "worktree", "remove", worktreeDir, "--force")
	cmd.Dir = m.gitRoot
	if output, err := cmd.CombinedOutput(); err != nil {
		return fmt.Errorf("failed to remove worktree: %s", string(output))
	}

	// Remove the branch
	branch := fmt.Sprintf("opencode/%s", name)
	cmd = exec.Command("git", "branch", "-D", branch)
	cmd.Dir = m.gitRoot
	cmd.CombinedOutput() // Ignore errors

	return nil
}

// generateUniqueName generates a unique worktree name
func (m *WorktreeManager) generateUniqueName() (string, error) {
	r := rand.New(rand.NewSource(time.Now().UnixNano()))

	for i := 0; i < 100; i++ {
		adj := adjectives[r.Intn(len(adjectives))]
		noun := nouns[r.Intn(len(nouns))]
		name := fmt.Sprintf("%s-%s", adj, noun)

		// Check if branch already exists
		branch := fmt.Sprintf("opencode/%s", name)
		if !branchExists(m.gitRoot, branch) {
			return name, nil
		}
	}

	return "", fmt.Errorf("failed to generate unique name after 100 attempts")
}

// branchExists checks if a git branch exists
func branchExists(gitRoot, branch string) bool {
	ref := fmt.Sprintf("refs/heads/%s", branch)
	cmd := exec.Command("git", "show-ref", "--verify", "--quiet", ref)
	cmd.Dir = gitRoot
	return cmd.Run() == nil
}

// Adjectives for worktree names
var adjectives = []string{
	"happy", "clever", "brave", "calm", "eager",
	"fancy", "gentle", "jolly", "kind", "lively",
	"merry", "nice", "proud", "quick", "sharp",
	"smart", "swift", "witty", "bold", "bright",
	"cool", "daring", "fair", "grand", "keen",
}

// Nouns for worktree names
var nouns = []string{
	"apple", "bird", "cloud", "dragon", "eagle",
	"falcon", "garden", "harbor", "island", "jungle",
	"kitten", "lion", "meadow", "north", "ocean",
	"panda", "quest", "river", "star", "tiger",
	"valley", "wave", "zenith", "breeze", "canyon",
}
