// Package skill provides the skill tool for agent access
package skill

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/anthropics/opencode/pkg/types"
)

// SkillTool creates the skill tool for agent use
func SkillTool(registry *Registry) *types.Tool {
	return &types.Tool{
		ID:          "skill",
		Name:        "Skill",
		Description: buildSkillDescription(registry),
		Category:    types.ToolCategoryOther,
		InputSchema: map[string]interface{}{
			"type": "object",
			"properties": map[string]interface{}{
				"name": map[string]interface{}{
					"type":        "string",
					"description": "The name of the skill to load",
				},
			},
			"required": []string{"name"},
		},
		Handler: func(ctx context.Context, input map[string]interface{}, toolCtx *types.ToolContext) (types.ToolResult, error) {
			name, ok := input["name"].(string)
			if !ok || name == "" {
				return types.ToolResult{
					Success: false,
					Error:   "skill name is required",
				}, fmt.Errorf("skill name is required")
			}

			// Load skill content
			skill, err := registry.Load(name)
			if err != nil {
				return types.ToolResult{
					Success: false,
					Error:   err.Error(),
				}, err
			}

			// Format output
			output := formatSkillOutput(skill)

			return types.ToolResult{
				Success: true,
				Output:  output,
				Metadata: types.ToolMeta{
					FilePath: skill.Location,
				},
			}, nil
		},
	}
}

// buildSkillDescription builds the skill tool description listing available skills
func buildSkillDescription(registry *Registry) string {
	var sb strings.Builder
	sb.WriteString("Execute a skill within the main conversation\n\n")
	sb.WriteString("Skills provide specialized capabilities and domain knowledge.\n\n")
	sb.WriteString("Available skills:\n")

	skills, _ := registry.All()
	if len(skills) == 0 {
		sb.WriteString("  (no skills configured)\n")
	} else {
		for _, skill := range skills {
			sb.WriteString(fmt.Sprintf("- %s: %s\n", skill.Name, skill.Description))
		}
	}

	sb.WriteString("\nTo invoke a skill, use the 'name' parameter with the skill identifier.\n")
	return sb.String()
}

// formatSkillOutput formats skill content for agent consumption
func formatSkillOutput(skill *Info) string {
	var sb strings.Builder

	sb.WriteString(fmt.Sprintf("# Skill: %s\n\n", skill.Name))
	sb.WriteString(fmt.Sprintf("Base directory: %s\n\n", skill.GetBaseDir()))

	// Extract body content (without frontmatter)
	_, body, _ := extractFrontmatter(skill.Content)
	if body != "" {
		sb.WriteString(body)
	} else {
		sb.WriteString(skill.Content)
	}

	return sb.String()
}

// SkillError represents a skill-related error
type SkillError struct {
	Skill   string
	Message string
	Err     error
}

func (e *SkillError) Error() string {
	if e.Err != nil {
		return fmt.Sprintf("skill %s: %s: %v", e.Skill, e.Message, e.Err)
	}
	return fmt.Sprintf("skill %s: %s", e.Skill, e.Message)
}

func (e *SkillError) Unwrap() error {
	return e.Err
}

// LoadSkillFile loads a skill file relative to a skill's base directory
func LoadSkillFile(skill *Info, relativePath string) (string, error) {
	baseDir := skill.GetBaseDir()
	fullPath := filepath.Join(baseDir, relativePath)

	// Security: ensure path doesn't escape base directory
	cleanPath, err := filepath.Abs(fullPath)
	if err != nil {
		return "", &SkillError{
			Skill:   skill.Name,
			Message: "invalid path",
			Err:     err,
		}
	}

	cleanBase, err := filepath.Abs(baseDir)
	if err != nil {
		return "", &SkillError{
			Skill:   skill.Name,
			Message: "invalid base directory",
			Err:     err,
		}
	}

	if !strings.HasPrefix(cleanPath, cleanBase) {
		return "", &SkillError{
			Skill:   skill.Name,
			Message: "path escapes skill directory",
		}
	}

	content, err := os.ReadFile(cleanPath)
	if err != nil {
		return "", &SkillError{
			Skill:   skill.Name,
			Message: "failed to read file",
			Err:     err,
		}
	}

	return string(content), nil
}

// ListSkillFiles lists files in a skill's directory
func ListSkillFiles(skill *Info, pattern string) ([]string, error) {
	baseDir := skill.GetBaseDir()

	if pattern == "" {
		pattern = "*"
	}

	matches, err := filepath.Glob(filepath.Join(baseDir, pattern))
	if err != nil {
		return nil, &SkillError{
			Skill:   skill.Name,
			Message: "failed to list files",
			Err:     err,
		}
	}

	// Convert to relative paths
	result := make([]string, 0, len(matches))
	for _, match := range matches {
		rel, err := filepath.Rel(baseDir, match)
		if err != nil {
			continue
		}
		result = append(result, rel)
	}

	return result, nil
}
