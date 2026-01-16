// Package search provides grep and glob tools for searching files
package search

import (
	"bufio"
	"context"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"

	"github.com/anthropics/opencode/pkg/types"
)

// GrepInput represents the input for the grep tool
type GrepInput struct {
	Pattern    string `json:"pattern"`
	Path       string `json:"path,omitempty"`
	Glob       string `json:"glob,omitempty"`
	Type       string `json:"type,omitempty"`
	OutputMode string `json:"output_mode,omitempty"`
	Context    int    `json:"context,omitempty"`
	Before     int    `json:"-A,omitempty"`
	After      int    `json:"-B,omitempty"`
	HeadLimit  int    `json:"head_limit,omitempty"`
	Offset     int    `json:"offset,omitempty"`
	IgnoreCase bool   `json:"-i,omitempty"`
	Multiline  bool   `json:"multiline,omitempty"`
}

// ParseGrepInput parses the input map to GrepInput
func ParseGrepInput(input map[string]interface{}) (*GrepInput, error) {
	gi := &GrepInput{
		OutputMode: "files_with_matches",
	}

	if pattern, ok := input["pattern"].(string); ok {
		gi.Pattern = pattern
	} else {
		return nil, fmt.Errorf("pattern is required")
	}

	if path, ok := input["path"].(string); ok {
		gi.Path = path
	}

	if glob, ok := input["glob"].(string); ok {
		gi.Glob = glob
	}

	if fileType, ok := input["type"].(string); ok {
		gi.Type = fileType
	}

	if outputMode, ok := input["output_mode"].(string); ok {
		gi.OutputMode = outputMode
	}

	if context, ok := input["-C"].(float64); ok {
		gi.Context = int(context)
	}

	if before, ok := input["-B"].(float64); ok {
		gi.Before = int(before)
	}

	if after, ok := input["-A"].(float64); ok {
		gi.After = int(after)
	}

	if headLimit, ok := input["head_limit"].(float64); ok {
		gi.HeadLimit = int(headLimit)
	}

	if offset, ok := input["offset"].(float64); ok {
		gi.Offset = int(offset)
	}

	if ignoreCase, ok := input["-i"].(bool); ok {
		gi.IgnoreCase = ignoreCase
	}

	if multiline, ok := input["multiline"].(bool); ok {
		gi.Multiline = multiline
	}

	return gi, nil
}

// GrepTool returns the grep tool definition
func GrepTool() *types.Tool {
	return &types.Tool{
		ID:          types.ToolIDGrep,
		Name:        "Grep",
		Description: "A powerful search tool built on ripgrep. Supports regex patterns and file filtering.",
		Category:    types.ToolCategorySearch,
		Permission:  types.ToolPermissionRead,
		InputSchema: map[string]interface{}{
			"type": "object",
			"properties": map[string]interface{}{
				"pattern": map[string]interface{}{
					"type":        "string",
					"description": "The regular expression pattern to search for in file contents",
				},
				"path": map[string]interface{}{
					"type":        "string",
					"description": "File or directory to search in. Defaults to current working directory.",
				},
				"glob": map[string]interface{}{
					"type":        "string",
					"description": "Glob pattern to filter files (e.g. \"*.js\", \"*.{ts,tsx}\")",
				},
				"type": map[string]interface{}{
					"type":        "string",
					"description": "File type to search (e.g. js, py, go)",
				},
				"output_mode": map[string]interface{}{
					"type":        "string",
					"enum":        []string{"content", "files_with_matches", "count"},
					"description": "Output mode: content shows matching lines, files_with_matches shows file paths, count shows match counts",
				},
				"-C": map[string]interface{}{
					"type":        "number",
					"description": "Number of lines to show before and after each match",
				},
				"-A": map[string]interface{}{
					"type":        "number",
					"description": "Number of lines to show after each match",
				},
				"-B": map[string]interface{}{
					"type":        "number",
					"description": "Number of lines to show before each match",
				},
				"-i": map[string]interface{}{
					"type":        "boolean",
					"description": "Case insensitive search",
				},
				"head_limit": map[string]interface{}{
					"type":        "number",
					"description": "Limit output to first N entries",
				},
				"multiline": map[string]interface{}{
					"type":        "boolean",
					"description": "Enable multiline mode where . matches newlines",
				},
			},
			"required": []string{"pattern"},
		},
		Handler: ExecuteGrep,
	}
}

// ExecuteGrep runs the grep search
func ExecuteGrep(ctx context.Context, input map[string]interface{}, toolCtx *types.ToolContext) (types.ToolResult, error) {
	gi, err := ParseGrepInput(input)
	if err != nil {
		return types.ToolResult{
			Success: false,
			Error:   err.Error(),
		}, err
	}

	// Compile pattern
	patternStr := gi.Pattern
	if gi.IgnoreCase {
		patternStr = "(?i)" + patternStr
	}
	if gi.Multiline {
		patternStr = "(?s)" + patternStr
	}

	pattern, err := regexp.Compile(patternStr)
	if err != nil {
		return types.ToolResult{
			Success: false,
			Error:   fmt.Sprintf("invalid regex pattern: %v", err),
		}, nil
	}

	// Determine search path
	searchPath := gi.Path
	if searchPath == "" {
		if toolCtx.WorkDir != "" {
			searchPath = toolCtx.WorkDir
		} else {
			searchPath, _ = os.Getwd()
		}
	} else if !filepath.IsAbs(searchPath) {
		if toolCtx.WorkDir != "" {
			searchPath = filepath.Join(toolCtx.WorkDir, searchPath)
		}
	}

	// Search files
	var results []GrepResult
	matchCount := 0
	fileCount := 0

	err = filepath.Walk(searchPath, func(path string, info os.FileInfo, err error) error {
		if err != nil {
			return nil // Skip errors
		}

		// Skip directories
		if info.IsDir() {
			// Skip hidden directories
			if strings.HasPrefix(info.Name(), ".") && info.Name() != "." {
				return filepath.SkipDir
			}
			return nil
		}

		// Skip hidden files
		if strings.HasPrefix(info.Name(), ".") {
			return nil
		}

		// Apply glob filter
		if gi.Glob != "" {
			matched, _ := filepath.Match(gi.Glob, info.Name())
			if !matched {
				// Try with ** pattern
				matched, _ = filepath.Match(gi.Glob, path)
				if !matched {
					return nil
				}
			}
		}

		// Apply type filter
		if gi.Type != "" {
			ext := strings.TrimPrefix(filepath.Ext(info.Name()), ".")
			if ext != gi.Type {
				return nil
			}
		}

		// Search file
		fileResults, count := searchFile(path, pattern, gi)
		if count > 0 {
			results = append(results, fileResults...)
			matchCount += count
			fileCount++
		}

		// Check head limit for files_with_matches mode
		if gi.HeadLimit > 0 && gi.OutputMode == "files_with_matches" && fileCount >= gi.HeadLimit {
			return filepath.SkipAll
		}

		return nil
	})

	if err != nil && err != filepath.SkipAll {
		return types.ToolResult{
			Success: false,
			Error:   fmt.Sprintf("search failed: %v", err),
		}, nil
	}

	// Apply offset and limit
	if gi.Offset > 0 && gi.Offset < len(results) {
		results = results[gi.Offset:]
	} else if gi.Offset > 0 {
		results = nil
	}

	if gi.HeadLimit > 0 && gi.HeadLimit < len(results) {
		results = results[:gi.HeadLimit]
	}

	// Format output
	output := formatGrepOutput(results, gi.OutputMode)

	return types.ToolResult{
		Success: true,
		Output:  output,
		Metadata: types.ToolMeta{
			MatchCount: matchCount,
			FileCount:  fileCount,
		},
	}, nil
}

// GrepResult represents a search result
type GrepResult struct {
	File       string
	LineNumber int
	Line       string
	Context    []string
	Count      int
}

// searchFile searches a single file for the pattern
func searchFile(path string, pattern *regexp.Regexp, gi *GrepInput) ([]GrepResult, int) {
	file, err := os.Open(path)
	if err != nil {
		return nil, 0
	}
	defer file.Close()

	var results []GrepResult
	var lines []string
	matchCount := 0

	scanner := bufio.NewScanner(file)
	for scanner.Scan() {
		lines = append(lines, scanner.Text())
	}

	for i, line := range lines {
		if pattern.MatchString(line) {
			matchCount++

			result := GrepResult{
				File:       path,
				LineNumber: i + 1,
				Line:       line,
			}

			// Add context
			contextBefore := gi.Before
			contextAfter := gi.After
			if gi.Context > 0 {
				contextBefore = gi.Context
				contextAfter = gi.Context
			}

			if contextBefore > 0 || contextAfter > 0 {
				start := i - contextBefore
				if start < 0 {
					start = 0
				}
				end := i + contextAfter + 1
				if end > len(lines) {
					end = len(lines)
				}
				result.Context = lines[start:end]
			}

			results = append(results, result)
		}
	}

	// For count mode, aggregate
	if gi.OutputMode == "count" && matchCount > 0 {
		return []GrepResult{{File: path, Count: matchCount}}, matchCount
	}

	// For files_with_matches mode, just return one result per file
	if gi.OutputMode == "files_with_matches" && matchCount > 0 {
		return []GrepResult{{File: path}}, matchCount
	}

	return results, matchCount
}

// formatGrepOutput formats the search results
func formatGrepOutput(results []GrepResult, mode string) string {
	var sb strings.Builder

	switch mode {
	case "files_with_matches":
		for _, r := range results {
			sb.WriteString(r.File)
			sb.WriteString("\n")
		}
	case "count":
		for _, r := range results {
			sb.WriteString(fmt.Sprintf("%s:%d\n", r.File, r.Count))
		}
	case "content":
		for _, r := range results {
			if len(r.Context) > 0 {
				for _, line := range r.Context {
					sb.WriteString(fmt.Sprintf("%s: %s\n", r.File, line))
				}
				sb.WriteString("--\n")
			} else {
				sb.WriteString(fmt.Sprintf("%s:%d: %s\n", r.File, r.LineNumber, r.Line))
			}
		}
	}

	return strings.TrimSuffix(sb.String(), "\n")
}

// GlobInput represents the input for the glob tool
type GlobInput struct {
	Pattern string `json:"pattern"`
	Path    string `json:"path,omitempty"`
}

// ParseGlobInput parses the input map to GlobInput
func ParseGlobInput(input map[string]interface{}) (*GlobInput, error) {
	gi := &GlobInput{}

	if pattern, ok := input["pattern"].(string); ok {
		gi.Pattern = pattern
	} else {
		return nil, fmt.Errorf("pattern is required")
	}

	if path, ok := input["path"].(string); ok {
		gi.Path = path
	}

	return gi, nil
}

// GlobTool returns the glob tool definition
func GlobTool() *types.Tool {
	return &types.Tool{
		ID:          types.ToolIDGlob,
		Name:        "Glob",
		Description: "Fast file pattern matching tool. Supports glob patterns like \"**/*.js\" or \"src/**/*.ts\".",
		Category:    types.ToolCategorySearch,
		Permission:  types.ToolPermissionRead,
		InputSchema: map[string]interface{}{
			"type": "object",
			"properties": map[string]interface{}{
				"pattern": map[string]interface{}{
					"type":        "string",
					"description": "The glob pattern to match files against",
				},
				"path": map[string]interface{}{
					"type":        "string",
					"description": "The directory to search in. Defaults to current working directory.",
				},
			},
			"required": []string{"pattern"},
		},
		Handler: ExecuteGlob,
	}
}

// ExecuteGlob runs the glob search
func ExecuteGlob(ctx context.Context, input map[string]interface{}, toolCtx *types.ToolContext) (types.ToolResult, error) {
	gi, err := ParseGlobInput(input)
	if err != nil {
		return types.ToolResult{
			Success: false,
			Error:   err.Error(),
		}, err
	}

	// Determine search path
	searchPath := gi.Path
	if searchPath == "" {
		if toolCtx.WorkDir != "" {
			searchPath = toolCtx.WorkDir
		} else {
			searchPath, _ = os.Getwd()
		}
	} else if !filepath.IsAbs(searchPath) {
		if toolCtx.WorkDir != "" {
			searchPath = filepath.Join(toolCtx.WorkDir, searchPath)
		}
	}

	// Handle ** patterns
	pattern := gi.Pattern
	hasDoublestar := strings.Contains(pattern, "**")

	var matches []FileInfo
	err = filepath.Walk(searchPath, func(path string, info os.FileInfo, err error) error {
		if err != nil {
			return nil
		}

		// Skip hidden files and directories
		if strings.HasPrefix(info.Name(), ".") && info.Name() != "." {
			if info.IsDir() {
				return filepath.SkipDir
			}
			return nil
		}

		if info.IsDir() {
			return nil
		}

		relPath, _ := filepath.Rel(searchPath, path)

		var matched bool
		if hasDoublestar {
			matched = matchDoublestar(pattern, relPath)
		} else {
			matched, _ = filepath.Match(pattern, info.Name())
		}

		if matched {
			matches = append(matches, FileInfo{
				Path:    path,
				ModTime: info.ModTime().Unix(),
			})
		}

		return nil
	})

	if err != nil {
		return types.ToolResult{
			Success: false,
			Error:   fmt.Sprintf("glob failed: %v", err),
		}, nil
	}

	// Sort by modification time (newest first)
	sort.Slice(matches, func(i, j int) bool {
		return matches[i].ModTime > matches[j].ModTime
	})

	// Format output
	var paths []string
	for _, m := range matches {
		paths = append(paths, m.Path)
	}

	return types.ToolResult{
		Success: true,
		Output:  strings.Join(paths, "\n"),
		Metadata: types.ToolMeta{
			FileCount: len(matches),
		},
	}, nil
}

// FileInfo holds file information for sorting
type FileInfo struct {
	Path    string
	ModTime int64
}

// matchDoublestar matches a path against a pattern with ** support
func matchDoublestar(pattern, path string) bool {
	// Convert ** to a regex-like match
	patternParts := strings.Split(pattern, "**")

	if len(patternParts) == 1 {
		// No **, use regular match
		matched, _ := filepath.Match(pattern, filepath.Base(path))
		return matched
	}

	// Handle ** pattern
	if len(patternParts) == 2 {
		prefix := patternParts[0]
		suffix := patternParts[1]

		// Remove leading/trailing slashes
		prefix = strings.TrimSuffix(prefix, "/")
		suffix = strings.TrimPrefix(suffix, "/")

		// Check prefix
		if prefix != "" && !strings.HasPrefix(path, prefix) {
			return false
		}

		// Check suffix
		if suffix != "" {
			matched, _ := filepath.Match(suffix, filepath.Base(path))
			if !matched {
				// Try matching the full suffix path
				if strings.HasSuffix(path, suffix) {
					return true
				}
				return false
			}
		}

		return true
	}

	// Complex pattern, try simple extension match
	ext := filepath.Ext(path)
	if strings.Contains(pattern, "*"+ext) {
		return true
	}

	return false
}
