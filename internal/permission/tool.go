// Package permission provides tool integration for permission checking
package permission

import (
	"context"
	"path/filepath"
	"strings"
)

// ToolPermissionChecker wraps permission checking for tools
type ToolPermissionChecker struct {
	checker   *DefaultChecker
	sessionID string
	worktree  string // Git worktree root for external directory detection
}

// NewToolPermissionChecker creates a new tool permission checker
func NewToolPermissionChecker(checker *DefaultChecker, sessionID, worktree string) *ToolPermissionChecker {
	return &ToolPermissionChecker{
		checker:   checker,
		sessionID: sessionID,
		worktree:  worktree,
	}
}

// CheckRead checks permission for reading a file
func (t *ToolPermissionChecker) CheckRead(ctx context.Context, path string) error {
	// Check if external directory
	if err := t.CheckExternalDirectory(ctx, path); err != nil {
		return err
	}

	// Check read permission
	return t.checker.Ask(ctx, Request{
		SessionID:  t.sessionID,
		Permission: PermissionRead,
		Patterns:   []string{path, filepath.Base(path)},
		Metadata: map[string]interface{}{
			"path": path,
		},
		Always: []string{"*"}, // Allow "always" to approve all reads
	})
}

// CheckEdit checks permission for editing a file
func (t *ToolPermissionChecker) CheckEdit(ctx context.Context, path string, diff string) error {
	// Check if external directory
	if err := t.CheckExternalDirectory(ctx, path); err != nil {
		return err
	}

	// Check edit permission
	return t.checker.Ask(ctx, Request{
		SessionID:  t.sessionID,
		Permission: PermissionEdit,
		Patterns:   []string{path, filepath.Base(path)},
		Metadata: map[string]interface{}{
			"path": path,
			"diff": diff,
		},
		Always: []string{path},
	})
}

// CheckWrite checks permission for writing a new file
func (t *ToolPermissionChecker) CheckWrite(ctx context.Context, path string) error {
	// Check if external directory
	if err := t.CheckExternalDirectory(ctx, path); err != nil {
		return err
	}

	// Check write permission
	return t.checker.Ask(ctx, Request{
		SessionID:  t.sessionID,
		Permission: PermissionWrite,
		Patterns:   []string{path, filepath.Base(path)},
		Metadata: map[string]interface{}{
			"path": path,
		},
		Always: []string{path},
	})
}

// CheckBash checks permission for executing a bash command
func (t *ToolPermissionChecker) CheckBash(ctx context.Context, command string) error {
	// Check if dangerous
	if IsDangerousCommand(command) {
		return &DeniedError{
			Permission: PermissionBash,
			Pattern:    command,
			Reason:     "dangerous command",
		}
	}

	// Parse command for patterns
	patterns := ParseBashCommand(command)

	return t.checker.Ask(ctx, Request{
		SessionID:  t.sessionID,
		Permission: PermissionBash,
		Patterns:   patterns,
		Metadata: map[string]interface{}{
			"command": command,
		},
		Always: patterns[:1], // Use prefix for "always" approval
	})
}

// CheckGlob checks permission for glob operations
func (t *ToolPermissionChecker) CheckGlob(ctx context.Context, pattern string) error {
	return t.checker.Ask(ctx, Request{
		SessionID:  t.sessionID,
		Permission: PermissionGlob,
		Patterns:   []string{pattern},
		Metadata: map[string]interface{}{
			"pattern": pattern,
		},
		Always: []string{"*"},
	})
}

// CheckGrep checks permission for grep operations
func (t *ToolPermissionChecker) CheckGrep(ctx context.Context, pattern, path string) error {
	return t.checker.Ask(ctx, Request{
		SessionID:  t.sessionID,
		Permission: PermissionGrep,
		Patterns:   []string{pattern, path},
		Metadata: map[string]interface{}{
			"pattern": pattern,
			"path":    path,
		},
		Always: []string{"*"},
	})
}

// CheckExternalDirectory checks if path is outside the worktree
func (t *ToolPermissionChecker) CheckExternalDirectory(ctx context.Context, path string) error {
	if t.worktree == "" {
		return nil // No worktree, skip check
	}

	// Clean and resolve path
	absPath, err := filepath.Abs(path)
	if err != nil {
		absPath = path
	}

	// Check if path is within worktree
	relPath, err := filepath.Rel(t.worktree, absPath)
	if err != nil || strings.HasPrefix(relPath, "..") {
		// Path is outside worktree
		return t.checker.Ask(ctx, Request{
			SessionID:  t.sessionID,
			Permission: PermissionExternalDirectory,
			Patterns:   []string{absPath, filepath.Dir(absPath)},
			Metadata: map[string]interface{}{
				"path":     absPath,
				"worktree": t.worktree,
			},
			Always: []string{filepath.Dir(absPath) + "/*"},
		})
	}

	return nil
}

// CheckWebFetch checks permission for web fetch operations
func (t *ToolPermissionChecker) CheckWebFetch(ctx context.Context, url string) error {
	return t.checker.Ask(ctx, Request{
		SessionID:  t.sessionID,
		Permission: PermissionWebFetch,
		Patterns:   []string{url},
		Metadata: map[string]interface{}{
			"url": url,
		},
		Always: []string{"*"},
	})
}

// CheckWebSearch checks permission for web search operations
func (t *ToolPermissionChecker) CheckWebSearch(ctx context.Context, query string) error {
	return t.checker.Ask(ctx, Request{
		SessionID:  t.sessionID,
		Permission: PermissionWebSearch,
		Patterns:   []string{query},
		Metadata: map[string]interface{}{
			"query": query,
		},
		Always: []string{"*"},
	})
}

// CheckDoomLoop checks for doom loop (repeated identical tool calls)
type DoomLoopChecker struct {
	history    []toolCall
	maxHistory int
	threshold  int
}

type toolCall struct {
	toolName string
	input    string
}

// NewDoomLoopChecker creates a new doom loop checker
func NewDoomLoopChecker() *DoomLoopChecker {
	return &DoomLoopChecker{
		history:    make([]toolCall, 0),
		maxHistory: 5,
		threshold:  3,
	}
}

// Record records a tool call
func (d *DoomLoopChecker) Record(toolName, input string) {
	d.history = append(d.history, toolCall{
		toolName: toolName,
		input:    input,
	})

	// Trim to max history
	if len(d.history) > d.maxHistory {
		d.history = d.history[1:]
	}
}

// Check checks if we're in a doom loop
func (d *DoomLoopChecker) Check(toolName, input string) bool {
	if len(d.history) < d.threshold-1 {
		return false
	}

	// Count identical calls in recent history
	count := 0
	for i := len(d.history) - 1; i >= 0 && count < d.threshold; i-- {
		if d.history[i].toolName == toolName && d.history[i].input == input {
			count++
		} else {
			break // Must be consecutive
		}
	}

	return count >= d.threshold-1 // -1 because current call isn't recorded yet
}

// Reset resets the doom loop checker
func (d *DoomLoopChecker) Reset() {
	d.history = d.history[:0]
}
