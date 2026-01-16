// Package skill provides skill discovery and management
package skill

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"sync"

	"gopkg.in/yaml.v3"
)

// Info represents skill metadata
type Info struct {
	Name        string `json:"name" yaml:"name"`
	Description string `json:"description" yaml:"description"`
	Location    string `json:"location" yaml:"-"`
	Content     string `json:"-" yaml:"-"`
}

// Registry manages skill discovery and caching
type Registry struct {
	mu sync.RWMutex

	// Root directories for skill search
	projectRoot string
	homeDir     string

	// Cached skills
	skills map[string]*Info

	// Whether to include Claude Code skills
	includeClaudeSkills bool
	includeGlobalSkills bool

	// Initialize once
	initialized bool
}

// RegistryOptions for creating a skill registry
type RegistryOptions struct {
	ProjectRoot         string
	HomeDir             string
	IncludeClaudeSkills bool
	IncludeGlobalSkills bool
}

// NewRegistry creates a new skill registry
func NewRegistry(opts RegistryOptions) *Registry {
	homeDir := opts.HomeDir
	if homeDir == "" {
		homeDir, _ = os.UserHomeDir()
	}

	return &Registry{
		projectRoot:         opts.ProjectRoot,
		homeDir:             homeDir,
		skills:              make(map[string]*Info),
		includeClaudeSkills: opts.IncludeClaudeSkills,
		includeGlobalSkills: opts.IncludeGlobalSkills,
	}
}

// All returns all discovered skills
func (r *Registry) All() ([]*Info, error) {
	if err := r.ensureInitialized(); err != nil {
		return nil, err
	}

	r.mu.RLock()
	defer r.mu.RUnlock()

	skills := make([]*Info, 0, len(r.skills))
	for _, skill := range r.skills {
		skills = append(skills, skill)
	}
	return skills, nil
}

// Get returns a skill by name
func (r *Registry) Get(name string) (*Info, error) {
	if err := r.ensureInitialized(); err != nil {
		return nil, err
	}

	r.mu.RLock()
	skill, exists := r.skills[name]
	r.mu.RUnlock()

	if !exists {
		return nil, fmt.Errorf("skill not found: %s", name)
	}
	return skill, nil
}

// Load loads a skill's content from disk
func (r *Registry) Load(name string) (*Info, error) {
	skill, err := r.Get(name)
	if err != nil {
		return nil, err
	}

	// Read the skill file
	content, err := os.ReadFile(skill.Location)
	if err != nil {
		return nil, fmt.Errorf("failed to read skill file: %w", err)
	}

	// Parse the content
	skillCopy := *skill
	skillCopy.Content = string(content)

	return &skillCopy, nil
}

// Refresh re-scans for skills
func (r *Registry) Refresh() error {
	r.mu.Lock()
	r.initialized = false
	r.skills = make(map[string]*Info)
	r.mu.Unlock()

	return r.ensureInitialized()
}

// ensureInitialized initializes the registry if needed
func (r *Registry) ensureInitialized() error {
	r.mu.RLock()
	initialized := r.initialized
	r.mu.RUnlock()

	if initialized {
		return nil
	}

	r.mu.Lock()
	defer r.mu.Unlock()

	// Double-check after acquiring lock
	if r.initialized {
		return nil
	}

	// Discover skills
	if err := r.discoverSkills(); err != nil {
		return err
	}

	r.initialized = true
	return nil
}

// discoverSkills scans directories for skill files
func (r *Registry) discoverSkills() error {
	// Skill search paths
	searchDirs := []string{}

	// Project-level .opencode/skill/
	if r.projectRoot != "" {
		searchDirs = append(searchDirs, filepath.Join(r.projectRoot, ".opencode", "skill"))
		searchDirs = append(searchDirs, filepath.Join(r.projectRoot, ".opencode", "skills"))

		// Claude Code compatible .claude/skills/
		if r.includeClaudeSkills {
			searchDirs = append(searchDirs, filepath.Join(r.projectRoot, ".claude", "skills"))
		}

		// Walk up parent directories
		current := r.projectRoot
		for {
			parent := filepath.Dir(current)
			if parent == current {
				break
			}
			searchDirs = append(searchDirs, filepath.Join(parent, ".opencode", "skill"))
			searchDirs = append(searchDirs, filepath.Join(parent, ".opencode", "skills"))
			if r.includeClaudeSkills {
				searchDirs = append(searchDirs, filepath.Join(parent, ".claude", "skills"))
			}
			current = parent
		}
	}

	// Global skills from ~/.claude/skills/
	if r.includeGlobalSkills && r.homeDir != "" {
		searchDirs = append(searchDirs, filepath.Join(r.homeDir, ".claude", "skills"))
		searchDirs = append(searchDirs, filepath.Join(r.homeDir, ".opencode", "skills"))
	}

	// Scan each directory
	for _, dir := range searchDirs {
		if _, err := os.Stat(dir); os.IsNotExist(err) {
			continue
		}

		entries, err := os.ReadDir(dir)
		if err != nil {
			continue
		}

		for _, entry := range entries {
			if !entry.IsDir() {
				continue
			}

			skillPath := filepath.Join(dir, entry.Name(), "SKILL.md")
			if _, err := os.Stat(skillPath); os.IsNotExist(err) {
				continue
			}

			skill, err := parseSkillFile(skillPath)
			if err != nil {
				// Skip invalid skills
				continue
			}

			// Check for duplicates (first one wins)
			if _, exists := r.skills[skill.Name]; !exists {
				r.skills[skill.Name] = skill
			}
		}
	}

	return nil
}

// parseSkillFile parses a SKILL.md file
func parseSkillFile(path string) (*Info, error) {
	content, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}

	return parseSkillContent(string(content), path)
}

// parseSkillContent parses skill content with YAML frontmatter
func parseSkillContent(content, location string) (*Info, error) {
	// Extract YAML frontmatter
	frontmatter, _, err := extractFrontmatter(content)
	if err != nil {
		return nil, err
	}

	if frontmatter == "" {
		return nil, fmt.Errorf("no frontmatter found")
	}

	var info Info
	if err := yaml.Unmarshal([]byte(frontmatter), &info); err != nil {
		return nil, fmt.Errorf("failed to parse frontmatter: %w", err)
	}

	if info.Name == "" {
		return nil, fmt.Errorf("skill name is required")
	}

	info.Location = location
	return &info, nil
}

// extractFrontmatter extracts YAML frontmatter from markdown content
func extractFrontmatter(content string) (frontmatter, body string, err error) {
	// Match ---\n...\n--- pattern
	pattern := regexp.MustCompile(`(?s)^---\r?\n(.+?)\r?\n---\r?\n(.*)$`)
	matches := pattern.FindStringSubmatch(content)

	if len(matches) < 3 {
		return "", content, nil
	}

	return strings.TrimSpace(matches[1]), strings.TrimSpace(matches[2]), nil
}

// GetBaseDir returns the base directory of a skill
func (info *Info) GetBaseDir() string {
	return filepath.Dir(info.Location)
}

// Global registry instance
var (
	globalRegistry     *Registry
	globalRegistryOnce sync.Once
)

// Global returns the global skill registry
func Global() *Registry {
	globalRegistryOnce.Do(func() {
		globalRegistry = NewRegistry(RegistryOptions{
			IncludeClaudeSkills: true,
			IncludeGlobalSkills: true,
		})
	})
	return globalRegistry
}

// SetGlobal sets the global skill registry
func SetGlobal(r *Registry) {
	globalRegistry = r
}
