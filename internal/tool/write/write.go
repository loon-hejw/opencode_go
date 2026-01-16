// Package write provides the file writing tool
package write

import (
	"context"
	"fmt"
	"os"
	"path/filepath"

	"github.com/anthropics/opencode/pkg/types"
)

// WriteInput represents the input for the write tool
type WriteInput struct {
	FilePath string `json:"file_path"`
	Content  string `json:"content"`
}

// ParseInput parses the input map to WriteInput
func ParseInput(input map[string]interface{}) (*WriteInput, error) {
	wi := &WriteInput{}

	if path, ok := input["file_path"].(string); ok {
		wi.FilePath = path
	} else {
		return nil, fmt.Errorf("file_path is required")
	}

	if content, ok := input["content"].(string); ok {
		wi.Content = content
	} else {
		return nil, fmt.Errorf("content is required")
	}

	return wi, nil
}

// Tool returns the write tool definition
func Tool() *types.Tool {
	return &types.Tool{
		ID:          types.ToolIDWrite,
		Name:        "Write",
		Description: "Writes a file to the local filesystem. Will overwrite existing files.",
		Category:    types.ToolCategoryFile,
		Permission:  types.ToolPermissionEdit,
		InputSchema: map[string]interface{}{
			"type": "object",
			"properties": map[string]interface{}{
				"file_path": map[string]interface{}{
					"type":        "string",
					"description": "The absolute path to the file to write (must be absolute, not relative)",
				},
				"content": map[string]interface{}{
					"type":        "string",
					"description": "The content to write to the file",
				},
			},
			"required": []string{"file_path", "content"},
		},
		Handler: Execute,
	}
}

// Execute writes a file
func Execute(ctx context.Context, input map[string]interface{}, toolCtx *types.ToolContext) (types.ToolResult, error) {
	wi, err := ParseInput(input)
	if err != nil {
		return types.ToolResult{
			Success: false,
			Error:   err.Error(),
		}, err
	}

	// Resolve path
	filePath := wi.FilePath
	if !filepath.IsAbs(filePath) {
		if toolCtx.WorkDir != "" {
			filePath = filepath.Join(toolCtx.WorkDir, filePath)
		} else {
			wd, _ := os.Getwd()
			filePath = filepath.Join(wd, filePath)
		}
	}

	// Check for dangerous paths
	if isDangerousPath(filePath) {
		return types.ToolResult{
			Success: false,
			Error:   "cannot write to system paths",
		}, nil
	}

	// Ensure parent directory exists
	dir := filepath.Dir(filePath)
	if err := os.MkdirAll(dir, 0755); err != nil {
		return types.ToolResult{
			Success: false,
			Error:   fmt.Sprintf("cannot create directory: %v", err),
		}, nil
	}

	// Check if file exists and get its mode
	mode := os.FileMode(0644)
	if info, err := os.Stat(filePath); err == nil {
		mode = info.Mode()
	}

	// Write file
	if err := os.WriteFile(filePath, []byte(wi.Content), mode); err != nil {
		return types.ToolResult{
			Success: false,
			Error:   fmt.Sprintf("cannot write file: %v", err),
		}, nil
	}

	return types.ToolResult{
		Success: true,
		Output:  fmt.Sprintf("Successfully wrote %d bytes to %s", len(wi.Content), filePath),
		Metadata: types.ToolMeta{
			FilePath:  filePath,
			BytesRead: int64(len(wi.Content)),
		},
	}, nil
}

// isDangerousPath checks if a path is a system path that shouldn't be written to
func isDangerousPath(path string) bool {
	dangerous := []string{
		"/etc/",
		"/bin/",
		"/sbin/",
		"/usr/bin/",
		"/usr/sbin/",
		"/boot/",
		"/dev/",
		"/proc/",
		"/sys/",
		"/var/log/",
	}

	for _, d := range dangerous {
		if len(path) >= len(d) && path[:len(d)] == d {
			return true
		}
	}

	// Check for common sensitive files
	sensitiveFiles := []string{
		"/etc/passwd",
		"/etc/shadow",
		"/etc/sudoers",
	}

	for _, f := range sensitiveFiles {
		if path == f {
			return true
		}
	}

	return false
}
