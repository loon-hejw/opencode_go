// Package read provides the file reading tool
package read

import (
	"bufio"
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/anthropics/opencode/pkg/types"
)

const (
	// DefaultMaxLines is the default maximum lines to read
	DefaultMaxLines = 2000
	// DefaultMaxLineLength is the default maximum line length
	DefaultMaxLineLength = 2000
)

// ReadInput represents the input for the read tool
type ReadInput struct {
	FilePath string `json:"file_path"`
	Offset   *int   `json:"offset,omitempty"` // Line number to start from (1-based)
	Limit    *int   `json:"limit,omitempty"`  // Number of lines to read
}

// ParseInput parses the input map to ReadInput
func ParseInput(input map[string]interface{}) (*ReadInput, error) {
	ri := &ReadInput{}

	if path, ok := input["file_path"].(string); ok {
		ri.FilePath = path
	} else {
		return nil, fmt.Errorf("file_path is required")
	}

	if offset, ok := input["offset"].(float64); ok {
		o := int(offset)
		ri.Offset = &o
	}

	if limit, ok := input["limit"].(float64); ok {
		l := int(limit)
		ri.Limit = &l
	}

	return ri, nil
}

// Tool returns the read tool definition
func Tool() *types.Tool {
	return &types.Tool{
		ID:          types.ToolIDRead,
		Name:        "Read",
		Description: "Reads a file from the local filesystem. Returns file contents with line numbers.",
		Category:    types.ToolCategoryFile,
		Permission:  types.ToolPermissionRead,
		InputSchema: map[string]interface{}{
			"type": "object",
			"properties": map[string]interface{}{
				"file_path": map[string]interface{}{
					"type":        "string",
					"description": "The absolute path to the file to read",
				},
				"offset": map[string]interface{}{
					"type":        "number",
					"description": "The line number to start reading from (1-based). Only provide if the file is too large to read at once",
				},
				"limit": map[string]interface{}{
					"type":        "number",
					"description": "The number of lines to read. Only provide if the file is too large to read at once",
				},
			},
			"required": []string{"file_path"},
		},
		Handler: Execute,
	}
}

// Execute reads a file
func Execute(ctx context.Context, input map[string]interface{}, toolCtx *types.ToolContext) (types.ToolResult, error) {
	ri, err := ParseInput(input)
	if err != nil {
		return types.ToolResult{
			Success: false,
			Error:   err.Error(),
		}, err
	}

	// Resolve path
	filePath := ri.FilePath
	if !filepath.IsAbs(filePath) {
		if toolCtx.WorkDir != "" {
			filePath = filepath.Join(toolCtx.WorkDir, filePath)
		} else {
			wd, _ := os.Getwd()
			filePath = filepath.Join(wd, filePath)
		}
	}

	// Check if file exists
	info, err := os.Stat(filePath)
	if err != nil {
		if os.IsNotExist(err) {
			return types.ToolResult{
				Success: false,
				Error:   fmt.Sprintf("file not found: %s", filePath),
			}, nil
		}
		return types.ToolResult{
			Success: false,
			Error:   fmt.Sprintf("cannot access file: %v", err),
		}, nil
	}

	// Check if it's a directory
	if info.IsDir() {
		return types.ToolResult{
			Success: false,
			Error:   fmt.Sprintf("%s is a directory, not a file. Use ls command to list directory contents", filePath),
		}, nil
	}

	// Open file
	file, err := os.Open(filePath)
	if err != nil {
		return types.ToolResult{
			Success: false,
			Error:   fmt.Sprintf("cannot open file: %v", err),
		}, nil
	}
	defer file.Close()

	// Set limits
	offset := 1
	if ri.Offset != nil && *ri.Offset > 0 {
		offset = *ri.Offset
	}

	limit := DefaultMaxLines
	if ri.Limit != nil && *ri.Limit > 0 {
		limit = *ri.Limit
	}

	// Read file with line numbers
	scanner := bufio.NewScanner(file)
	// Increase buffer size for long lines
	buf := make([]byte, 0, 64*1024)
	scanner.Buffer(buf, 1024*1024)

	var lines []string
	lineNum := 0
	linesRead := 0
	truncated := false
	totalBytes := int64(0)

	for scanner.Scan() {
		lineNum++

		// Skip lines before offset
		if lineNum < offset {
			continue
		}

		// Check if we've read enough lines
		if linesRead >= limit {
			truncated = true
			break
		}

		line := scanner.Text()
		totalBytes += int64(len(line))

		// Truncate long lines
		if len(line) > DefaultMaxLineLength {
			line = line[:DefaultMaxLineLength] + "..."
		}

		// Format with line number (cat -n style)
		formattedLine := formatLineNumber(lineNum, line)
		lines = append(lines, formattedLine)
		linesRead++
	}

	if err := scanner.Err(); err != nil {
		return types.ToolResult{
			Success: false,
			Error:   fmt.Sprintf("error reading file: %v", err),
		}, nil
	}

	output := strings.Join(lines, "\n")

	return types.ToolResult{
		Success:   true,
		Output:    output,
		Truncated: truncated,
		Metadata: types.ToolMeta{
			FilePath:    filePath,
			LinesRead:   linesRead,
			BytesRead:   totalBytes,
			IsTruncated: truncated,
		},
	}, nil
}

// formatLineNumber formats a line with its line number (similar to cat -n)
func formatLineNumber(num int, line string) string {
	// Calculate width needed for line numbers (minimum 5)
	width := 5
	if num >= 10000 {
		width = 6
	}
	if num >= 100000 {
		width = 7
	}

	return fmt.Sprintf("%*d\t%s", width, num, line)
}

// IsTextFile checks if a file is likely a text file
func IsTextFile(path string) bool {
	// Check by extension first
	textExtensions := map[string]bool{
		".txt": true, ".md": true, ".json": true, ".yaml": true, ".yml": true,
		".xml": true, ".html": true, ".htm": true, ".css": true, ".js": true,
		".ts": true, ".jsx": true, ".tsx": true, ".go": true, ".py": true,
		".java": true, ".c": true, ".cpp": true, ".h": true, ".hpp": true,
		".rs": true, ".rb": true, ".php": true, ".sh": true, ".bash": true,
		".zsh": true, ".fish": true, ".sql": true, ".graphql": true,
		".vue": true, ".svelte": true, ".astro": true,
	}

	ext := strings.ToLower(filepath.Ext(path))
	if textExtensions[ext] {
		return true
	}

	// Check file contents for binary data
	file, err := os.Open(path)
	if err != nil {
		return false
	}
	defer file.Close()

	// Read first 512 bytes
	buf := make([]byte, 512)
	n, err := file.Read(buf)
	if err != nil {
		return false
	}

	// Check for null bytes (common in binary files)
	for i := 0; i < n; i++ {
		if buf[i] == 0 {
			return false
		}
	}

	return true
}
