// Package types defines tool types
package types

import (
	"context"
)

// ToolID is the unique identifier for a tool
type ToolID string

// Built-in tool IDs
const (
	ToolIDBash  ToolID = "bash"
	ToolIDRead  ToolID = "read"
	ToolIDEdit  ToolID = "edit"
	ToolIDWrite ToolID = "write"
	ToolIDGrep  ToolID = "grep"
	ToolIDGlob  ToolID = "glob"
	ToolIDLS    ToolID = "ls"
	ToolIDTask  ToolID = "task"
)

// Tool represents an executable tool
type Tool struct {
	ID          ToolID                 `json:"id"`
	Name        string                 `json:"name"`
	Description string                 `json:"description"`
	Category    ToolCategory           `json:"category"`
	InputSchema map[string]interface{} `json:"inputSchema"`
	Handler     ToolHandler            `json:"-"`
	Permission  ToolPermissionType     `json:"permission,omitempty"`
}

// ToolHandler is the function signature for tool execution
type ToolHandler func(ctx context.Context, input map[string]interface{}, toolCtx *ToolContext) (ToolResult, error)

// ToolContext provides context for tool execution
type ToolContext struct {
	SessionID   string
	MessageID   string
	CallID      string
	Agent       string
	WorkDir     string
	Permissions *PermissionChecker
	AbortSignal <-chan struct{}
}

// PermissionChecker checks permissions for tool operations
type PermissionChecker interface {
	// CheckRead checks if read is allowed for the path
	CheckRead(path string) (bool, error)
	// CheckEdit checks if edit is allowed for the path
	CheckEdit(path string) (bool, error)
	// CheckBash checks if bash command is allowed
	CheckBash(command string) (bool, error)
	// CheckExternalDirectory checks if access to external directory is allowed
	CheckExternalDirectory(path string) (bool, error)
	// AskPermission asks user for permission
	AskPermission(operation, description string) (bool, error)
}

// ToolCall represents a request to execute a tool
type ToolCall struct {
	ID    string                 `json:"id"`
	Name  string                 `json:"name"`
	Input map[string]interface{} `json:"input"`
}

// ToolResult represents the result of a tool execution
type ToolResult struct {
	Success   bool        `json:"success"`
	Output    interface{} `json:"output,omitempty"`
	Error     string      `json:"error,omitempty"`
	Truncated bool        `json:"truncated,omitempty"`
	Metadata  ToolMeta    `json:"metadata,omitempty"`
}

// ToolMeta contains metadata about tool execution
type ToolMeta struct {
	Duration    int64  `json:"duration,omitempty"`
	BytesRead   int64  `json:"bytesRead,omitempty"`
	LinesRead   int    `json:"linesRead,omitempty"`
	FilePath    string `json:"filePath,omitempty"`
	ExitCode    int    `json:"exitCode,omitempty"`
	MatchCount  int    `json:"matchCount,omitempty"`
	FileCount   int    `json:"fileCount,omitempty"`
	IsTruncated bool   `json:"isTruncated,omitempty"`
	TokensUsed  int    `json:"tokensUsed,omitempty"`
}

// ToolMetadata is an alias for ToolMeta
type ToolMetadata = ToolMeta

// ToolCategory defines categories of tools
type ToolCategory string

const (
	ToolCategoryFile      ToolCategory = "file"
	ToolCategorySearch    ToolCategory = "search"
	ToolCategoryExecution ToolCategory = "execution"
	ToolCategoryAnalysis  ToolCategory = "analysis"
	ToolCategoryAgent     ToolCategory = "agent"
	ToolCategoryOther     ToolCategory = "other"
)

// CategoryExecution is an alias for ToolCategoryExecution
const CategoryExecution = ToolCategoryExecution

// ToolPermissionType defines what permission type the tool requires
type ToolPermissionType string

const (
	ToolPermissionRead              ToolPermissionType = "read"
	ToolPermissionEdit              ToolPermissionType = "edit"
	ToolPermissionBash              ToolPermissionType = "bash"
	ToolPermissionExternalDirectory ToolPermissionType = "external_directory"
	ToolPermissionNone              ToolPermissionType = ""
)

// OutputLimits defines limits for tool output
type OutputLimits struct {
	MaxLines      int
	MaxBytes      int64
	MaxLineLength int
}

// DefaultOutputLimits returns the default output limits
func DefaultOutputLimits() OutputLimits {
	return OutputLimits{
		MaxLines:      2000,
		MaxBytes:      50 * 1024, // 50KB
		MaxLineLength: 2000,
	}
}
