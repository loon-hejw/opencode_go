// Package tool provides tool registration and execution
package tool

import (
	"github.com/anthropics/opencode/internal/tool/bash"
	"github.com/anthropics/opencode/internal/tool/edit"
	"github.com/anthropics/opencode/internal/tool/read"
	"github.com/anthropics/opencode/internal/tool/search"
	"github.com/anthropics/opencode/internal/tool/write"
	"github.com/anthropics/opencode/pkg/types"
)

// TaskToolProvider is a function that returns the Task tool
// This is set by the agent package to avoid import cycles
var TaskToolProvider func() *types.Tool

// RegisterBuiltinTools registers all built-in tools to the registry
func RegisterBuiltinTools(registry *DefaultRegistry) error {
	tools := []*types.Tool{
		bash.Tool(),
		read.Tool(),
		edit.Tool(),
		write.Tool(),
		search.GrepTool(),
		search.GlobTool(),
	}

	// Add Task tool if provider is set
	if TaskToolProvider != nil {
		tools = append(tools, TaskToolProvider())
	}

	for _, tool := range tools {
		if err := registry.Register(tool); err != nil {
			return err
		}
	}

	return nil
}

// NewRegistryWithBuiltins creates a new registry with all built-in tools registered
func NewRegistryWithBuiltins() (*DefaultRegistry, error) {
	registry := NewRegistry()
	if err := RegisterBuiltinTools(registry); err != nil {
		return nil, err
	}
	return registry, nil
}

// BuiltinTools returns all built-in tool definitions
func BuiltinTools() []*types.Tool {
	return []*types.Tool{
		bash.Tool(),
		read.Tool(),
		edit.Tool(),
		write.Tool(),
		search.GrepTool(),
		search.GlobTool(),
	}
}
