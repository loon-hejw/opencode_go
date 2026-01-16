// Package bash provides the bash command execution tool
package bash

import (
	"bytes"
	"context"
	"fmt"
	"os"
	"os/exec"
	"strings"
	"time"

	"github.com/anthropics/opencode/pkg/types"
)

const (
	// DefaultTimeout is the default command timeout
	DefaultTimeout = 2 * time.Minute
	// MaxTimeout is the maximum allowed timeout
	MaxTimeout = 10 * time.Minute
	// MaxOutputSize is the maximum output size in bytes
	MaxOutputSize = 30000
)

// BashInput represents the input for the bash tool
type BashInput struct {
	Command     string  `json:"command"`
	Description string  `json:"description,omitempty"`
	Timeout     *int    `json:"timeout,omitempty"` // milliseconds
	WorkDir     string  `json:"workdir,omitempty"`
}

// ParseInput parses the input map to BashInput
func ParseInput(input map[string]interface{}) (*BashInput, error) {
	bi := &BashInput{}

	if cmd, ok := input["command"].(string); ok {
		bi.Command = cmd
	} else {
		return nil, fmt.Errorf("command is required")
	}

	if desc, ok := input["description"].(string); ok {
		bi.Description = desc
	}

	if timeout, ok := input["timeout"].(float64); ok {
		t := int(timeout)
		bi.Timeout = &t
	}

	if workdir, ok := input["workdir"].(string); ok {
		bi.WorkDir = workdir
	}

	return bi, nil
}

// Tool returns the bash tool definition
func Tool() *types.Tool {
	return &types.Tool{
		ID:          types.ToolIDBash,
		Name:        "Bash",
		Description: "Executes a bash command in a persistent shell session with optional timeout. Use for terminal operations like git, npm, docker, etc.",
		Category:    types.ToolCategoryExecution,
		Permission:  types.ToolPermissionBash,
		InputSchema: map[string]interface{}{
			"type": "object",
			"properties": map[string]interface{}{
				"command": map[string]interface{}{
					"type":        "string",
					"description": "The command to execute",
				},
				"description": map[string]interface{}{
					"type":        "string",
					"description": "Clear, concise description of what this command does",
				},
				"timeout": map[string]interface{}{
					"type":        "number",
					"description": "Optional timeout in milliseconds (max 600000)",
				},
			},
			"required": []string{"command"},
		},
		Handler: Execute,
	}
}

// Execute runs a bash command
func Execute(ctx context.Context, input map[string]interface{}, toolCtx *types.ToolContext) (types.ToolResult, error) {
	bi, err := ParseInput(input)
	if err != nil {
		return types.ToolResult{
			Success: false,
			Error:   err.Error(),
		}, err
	}

	// Validate command
	if strings.TrimSpace(bi.Command) == "" {
		return types.ToolResult{
			Success: false,
			Error:   "command cannot be empty",
		}, fmt.Errorf("command cannot be empty")
	}

	// Check for dangerous commands
	if isDangerous(bi.Command) {
		return types.ToolResult{
			Success: false,
			Error:   "command contains potentially dangerous operations",
		}, fmt.Errorf("dangerous command blocked")
	}

	// Set timeout
	timeout := DefaultTimeout
	if bi.Timeout != nil {
		t := time.Duration(*bi.Timeout) * time.Millisecond
		if t > MaxTimeout {
			t = MaxTimeout
		}
		if t > 0 {
			timeout = t
		}
	}

	// Create context with timeout
	cmdCtx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()

	// Determine working directory
	workDir := toolCtx.WorkDir
	if bi.WorkDir != "" {
		workDir = bi.WorkDir
	}
	if workDir == "" {
		workDir, _ = os.Getwd()
	}

	// Create command
	cmd := exec.CommandContext(cmdCtx, "bash", "-c", bi.Command)
	cmd.Dir = workDir

	// Set up output capture
	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr

	// Copy environment
	cmd.Env = os.Environ()

	// Run command
	err = cmd.Run()

	// Combine output
	output := stdout.String()
	if stderr.Len() > 0 {
		if output != "" {
			output += "\n"
		}
		output += stderr.String()
	}

	// Truncate output if needed
	truncated := false
	if len(output) > MaxOutputSize {
		output = output[:MaxOutputSize] + "\n... (output truncated)"
		truncated = true
	}

	// Get exit code
	exitCode := 0
	if cmd.ProcessState != nil {
		exitCode = cmd.ProcessState.ExitCode()
	}

	// Handle timeout
	if cmdCtx.Err() == context.DeadlineExceeded {
		return types.ToolResult{
			Success:   false,
			Output:    output,
			Error:     "command timed out",
			Truncated: truncated,
			Metadata: types.ToolMeta{
				ExitCode: -1,
			},
		}, nil
	}

	// Handle error
	if err != nil {
		return types.ToolResult{
			Success:   false,
			Output:    output,
			Error:     fmt.Sprintf("command failed: %v", err),
			Truncated: truncated,
			Metadata: types.ToolMeta{
				ExitCode: exitCode,
			},
		}, nil
	}

	return types.ToolResult{
		Success:   true,
		Output:    output,
		Truncated: truncated,
		Metadata: types.ToolMeta{
			ExitCode: exitCode,
		},
	}, nil
}

// isDangerous checks if a command might be dangerous
func isDangerous(cmd string) bool {
	dangerous := []string{
		"rm -rf /",
		"rm -rf /*",
		"mkfs",
		"dd if=/dev/zero",
		":(){ :|:& };:",
		"> /dev/sda",
		"chmod -R 777 /",
	}

	cmdLower := strings.ToLower(cmd)
	for _, d := range dangerous {
		if strings.Contains(cmdLower, d) {
			return true
		}
	}

	return false
}

// ExtractCommandName extracts the main command name from a command string
func ExtractCommandName(cmd string) string {
	// Remove leading spaces and handle pipes
	cmd = strings.TrimSpace(cmd)

	// Handle environment variable assignments at the start
	for strings.Contains(cmd, "=") {
		parts := strings.SplitN(cmd, " ", 2)
		if len(parts) < 2 {
			break
		}
		if strings.Contains(parts[0], "=") {
			cmd = strings.TrimSpace(parts[1])
		} else {
			break
		}
	}

	// Get first word (the command)
	parts := strings.Fields(cmd)
	if len(parts) == 0 {
		return ""
	}

	return parts[0]
}
