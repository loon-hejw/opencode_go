// Package edit provides the file editing tool
package edit

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/anthropics/opencode/pkg/types"
)

// EditInput represents the input for the edit tool
type EditInput struct {
	FilePath   string `json:"file_path"`
	OldString  string `json:"old_string"`
	NewString  string `json:"new_string"`
	ReplaceAll bool   `json:"replace_all,omitempty"`
}

// ParseInput parses the input map to EditInput
func ParseInput(input map[string]interface{}) (*EditInput, error) {
	ei := &EditInput{}

	if path, ok := input["file_path"].(string); ok {
		ei.FilePath = path
	} else {
		return nil, fmt.Errorf("file_path is required")
	}

	if old, ok := input["old_string"].(string); ok {
		ei.OldString = old
	} else {
		return nil, fmt.Errorf("old_string is required")
	}

	if newStr, ok := input["new_string"].(string); ok {
		ei.NewString = newStr
	} else {
		return nil, fmt.Errorf("new_string is required")
	}

	if replaceAll, ok := input["replace_all"].(bool); ok {
		ei.ReplaceAll = replaceAll
	}

	return ei, nil
}

// Tool returns the edit tool definition
func Tool() *types.Tool {
	return &types.Tool{
		ID:          types.ToolIDEdit,
		Name:        "Edit",
		Description: "Performs exact string replacements in files. Use for editing existing code.",
		Category:    types.ToolCategoryFile,
		Permission:  types.ToolPermissionEdit,
		InputSchema: map[string]interface{}{
			"type": "object",
			"properties": map[string]interface{}{
				"file_path": map[string]interface{}{
					"type":        "string",
					"description": "The absolute path to the file to modify",
				},
				"old_string": map[string]interface{}{
					"type":        "string",
					"description": "The text to replace",
				},
				"new_string": map[string]interface{}{
					"type":        "string",
					"description": "The text to replace it with (must be different from old_string)",
				},
				"replace_all": map[string]interface{}{
					"type":        "boolean",
					"description": "Replace all occurrences of old_string (default false)",
					"default":     false,
				},
			},
			"required": []string{"file_path", "old_string", "new_string"},
		},
		Handler: Execute,
	}
}

// Execute edits a file
func Execute(ctx context.Context, input map[string]interface{}, toolCtx *types.ToolContext) (types.ToolResult, error) {
	ei, err := ParseInput(input)
	if err != nil {
		return types.ToolResult{
			Success: false,
			Error:   err.Error(),
		}, err
	}

	// Validate input
	if ei.OldString == ei.NewString {
		return types.ToolResult{
			Success: false,
			Error:   "old_string and new_string must be different",
		}, nil
	}

	// Resolve path
	filePath := ei.FilePath
	if !filepath.IsAbs(filePath) {
		if toolCtx.WorkDir != "" {
			filePath = filepath.Join(toolCtx.WorkDir, filePath)
		} else {
			wd, _ := os.Getwd()
			filePath = filepath.Join(wd, filePath)
		}
	}

	// Read file
	content, err := os.ReadFile(filePath)
	if err != nil {
		if os.IsNotExist(err) {
			return types.ToolResult{
				Success: false,
				Error:   fmt.Sprintf("file not found: %s", filePath),
			}, nil
		}
		return types.ToolResult{
			Success: false,
			Error:   fmt.Sprintf("cannot read file: %v", err),
		}, nil
	}

	originalContent := string(content)

	// Find and replace
	var newContent string
	var matchCount int

	if ei.ReplaceAll {
		matchCount = strings.Count(originalContent, ei.OldString)
		if matchCount == 0 {
			return types.ToolResult{
				Success: false,
				Error:   "old_string not found in file",
			}, nil
		}
		newContent = strings.ReplaceAll(originalContent, ei.OldString, ei.NewString)
	} else {
		// Try multi-layer matching
		match, err := findMatch(originalContent, ei.OldString)
		if err != nil {
			return types.ToolResult{
				Success: false,
				Error:   err.Error(),
			}, nil
		}

		matchCount = 1
		newContent = originalContent[:match.Start] + ei.NewString + originalContent[match.End:]
	}

	// Write file
	info, _ := os.Stat(filePath)
	mode := info.Mode()

	if err := os.WriteFile(filePath, []byte(newContent), mode); err != nil {
		return types.ToolResult{
			Success: false,
			Error:   fmt.Sprintf("cannot write file: %v", err),
		}, nil
	}

	return types.ToolResult{
		Success: true,
		Output:  fmt.Sprintf("Successfully edited %s (%d replacement(s) made)", filePath, matchCount),
		Metadata: types.ToolMeta{
			FilePath:   filePath,
			MatchCount: matchCount,
		},
	}, nil
}

// Match represents a match in the file
type Match struct {
	Start int
	End   int
	Text  string
}

// findMatch finds a match for the old string using multi-layer matching
func findMatch(content, search string) (*Match, error) {
	// Layer 1: Exact match
	if match := exactMatch(content, search); match != nil {
		return match, nil
	}

	// Layer 2: Normalized whitespace match
	if match := normalizedMatch(content, search); match != nil {
		return match, nil
	}

	// Layer 3: Leading/trailing whitespace trimmed
	if match := trimmedMatch(content, search); match != nil {
		return match, nil
	}

	// Layer 4: Line-by-line matching
	if match := lineByLineMatch(content, search); match != nil {
		return match, nil
	}

	// Layer 5: Block match (consecutive lines)
	if match := blockMatch(content, search); match != nil {
		return match, nil
	}

	return nil, fmt.Errorf("old_string not found in file. Make sure the string matches exactly, including whitespace and indentation")
}

// exactMatch performs an exact string match
func exactMatch(content, search string) *Match {
	idx := strings.Index(content, search)
	if idx == -1 {
		return nil
	}

	// Check for uniqueness
	if strings.Count(content, search) > 1 {
		return nil // Not unique, will try other methods
	}

	return &Match{
		Start: idx,
		End:   idx + len(search),
		Text:  search,
	}
}

// normalizedMatch normalizes whitespace for matching
func normalizedMatch(content, search string) *Match {
	// Normalize both strings
	normalizeWS := func(s string) string {
		lines := strings.Split(s, "\n")
		for i, line := range lines {
			// Normalize internal whitespace (multiple spaces to single)
			parts := strings.Fields(line)
			lines[i] = strings.Join(parts, " ")
		}
		return strings.Join(lines, "\n")
	}

	normContent := normalizeWS(content)
	normSearch := normalizeWS(search)

	idx := strings.Index(normContent, normSearch)
	if idx == -1 {
		return nil
	}

	// Find corresponding position in original content
	origIdx := findOriginalPosition(content, normContent, idx)
	if origIdx == -1 {
		return nil
	}

	// Find the end in original content
	endIdx := findOriginalPosition(content, normContent, idx+len(normSearch))
	if endIdx == -1 {
		endIdx = origIdx + len(search)
	}

	return &Match{
		Start: origIdx,
		End:   endIdx,
		Text:  content[origIdx:endIdx],
	}
}

// trimmedMatch tries matching with trimmed lines
func trimmedMatch(content, search string) *Match {
	searchLines := strings.Split(search, "\n")
	contentLines := strings.Split(content, "\n")

	// Trim search lines
	var trimmedSearch []string
	for _, line := range searchLines {
		trimmedSearch = append(trimmedSearch, strings.TrimSpace(line))
	}

	// Find matching sequence in content
	for i := 0; i <= len(contentLines)-len(searchLines); i++ {
		match := true
		for j, searchLine := range trimmedSearch {
			if strings.TrimSpace(contentLines[i+j]) != searchLine {
				match = false
				break
			}
		}

		if match {
			// Calculate positions
			start := 0
			for k := 0; k < i; k++ {
				start += len(contentLines[k]) + 1
			}

			end := start
			for k := 0; k < len(searchLines); k++ {
				end += len(contentLines[i+k]) + 1
			}
			end-- // Remove trailing newline

			return &Match{
				Start: start,
				End:   end,
				Text:  content[start:end],
			}
		}
	}

	return nil
}

// lineByLineMatch matches line by line
func lineByLineMatch(content, search string) *Match {
	searchLines := strings.Split(search, "\n")
	if len(searchLines) < 2 {
		return nil
	}

	contentLines := strings.Split(content, "\n")

	// Find first line
	firstLine := strings.TrimSpace(searchLines[0])
	lastLine := strings.TrimSpace(searchLines[len(searchLines)-1])

	for i, line := range contentLines {
		if strings.TrimSpace(line) != firstLine {
			continue
		}

		// Check if we have enough lines
		if i+len(searchLines) > len(contentLines) {
			continue
		}

		// Check last line
		if strings.TrimSpace(contentLines[i+len(searchLines)-1]) != lastLine {
			continue
		}

		// Check middle lines
		match := true
		for j := 1; j < len(searchLines)-1; j++ {
			if strings.TrimSpace(contentLines[i+j]) != strings.TrimSpace(searchLines[j]) {
				match = false
				break
			}
		}

		if match {
			start := 0
			for k := 0; k < i; k++ {
				start += len(contentLines[k]) + 1
			}

			end := start
			for k := 0; k < len(searchLines); k++ {
				end += len(contentLines[i+k]) + 1
			}
			end--

			return &Match{
				Start: start,
				End:   end,
				Text:  content[start:end],
			}
		}
	}

	return nil
}

// blockMatch tries to match a block of code
func blockMatch(content, search string) *Match {
	// Remove empty lines and normalize
	removeEmpty := func(s string) []string {
		lines := strings.Split(s, "\n")
		var result []string
		for _, line := range lines {
			if strings.TrimSpace(line) != "" {
				result = append(result, strings.TrimSpace(line))
			}
		}
		return result
	}

	searchLines := removeEmpty(search)
	contentLines := strings.Split(content, "\n")

	if len(searchLines) == 0 {
		return nil
	}

	for i := 0; i < len(contentLines); i++ {
		if strings.TrimSpace(contentLines[i]) != searchLines[0] {
			continue
		}

		// Try to match remaining lines
		matchStart := i
		searchIdx := 0
		contentIdx := i

		for searchIdx < len(searchLines) && contentIdx < len(contentLines) {
			contentTrimmed := strings.TrimSpace(contentLines[contentIdx])

			if contentTrimmed == "" {
				contentIdx++
				continue
			}

			if contentTrimmed != searchLines[searchIdx] {
				break
			}

			searchIdx++
			contentIdx++
		}

		if searchIdx == len(searchLines) {
			// Found complete match
			start := 0
			for k := 0; k < matchStart; k++ {
				start += len(contentLines[k]) + 1
			}

			end := start
			for k := matchStart; k < contentIdx; k++ {
				end += len(contentLines[k]) + 1
			}
			end--

			return &Match{
				Start: start,
				End:   end,
				Text:  content[start:end],
			}
		}
	}

	return nil
}

// findOriginalPosition finds the position in original string that corresponds to normalized position
func findOriginalPosition(original, normalized string, normPos int) int {
	origIdx := 0
	normIdx := 0

	for normIdx < normPos && origIdx < len(original) {
		if original[origIdx] == normalized[normIdx] {
			normIdx++
		}
		origIdx++
	}

	if normIdx == normPos {
		return origIdx
	}
	return -1
}
