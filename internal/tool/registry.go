// Package tool provides tool registration and execution
package tool

import (
	"context"
	"fmt"
	"sync"
	"time"

	"github.com/anthropics/opencode/pkg/types"
)

// Registry manages tool registration
type Registry interface {
	// Register registers a tool
	Register(tool *types.Tool) error

	// Get returns a tool by name
	Get(name string) (*types.Tool, bool)

	// GetByID returns a tool by ID
	GetByID(id types.ToolID) (*types.Tool, bool)

	// List returns all registered tools
	List() []*types.Tool

	// ListByCategory returns tools by category
	ListByCategory(category types.ToolCategory) []*types.Tool

	// Execute executes a tool by name
	Execute(ctx context.Context, name string, input map[string]interface{}, toolCtx *types.ToolContext) (types.ToolResult, error)

	// GetSchema returns tool schemas for AI providers
	GetSchema() []map[string]interface{}
}

// DefaultRegistry is the default tool registry implementation
type DefaultRegistry struct {
	mu    sync.RWMutex
	tools map[string]*types.Tool
	byID  map[types.ToolID]*types.Tool
}

// NewRegistry creates a new tool registry
func NewRegistry() *DefaultRegistry {
	return &DefaultRegistry{
		tools: make(map[string]*types.Tool),
		byID:  make(map[types.ToolID]*types.Tool),
	}
}

// Register registers a tool
func (r *DefaultRegistry) Register(tool *types.Tool) error {
	r.mu.Lock()
	defer r.mu.Unlock()

	if _, exists := r.tools[tool.Name]; exists {
		return fmt.Errorf("tool %s already registered", tool.Name)
	}

	r.tools[tool.Name] = tool
	if tool.ID != "" {
		r.byID[tool.ID] = tool
	}
	return nil
}

// Get returns a tool by name
func (r *DefaultRegistry) Get(name string) (*types.Tool, bool) {
	r.mu.RLock()
	defer r.mu.RUnlock()

	tool, ok := r.tools[name]
	return tool, ok
}

// GetByID returns a tool by ID
func (r *DefaultRegistry) GetByID(id types.ToolID) (*types.Tool, bool) {
	r.mu.RLock()
	defer r.mu.RUnlock()

	tool, ok := r.byID[id]
	return tool, ok
}

// List returns all registered tools
func (r *DefaultRegistry) List() []*types.Tool {
	r.mu.RLock()
	defer r.mu.RUnlock()

	tools := make([]*types.Tool, 0, len(r.tools))
	for _, tool := range r.tools {
		tools = append(tools, tool)
	}
	return tools
}

// ListByCategory returns tools by category
func (r *DefaultRegistry) ListByCategory(category types.ToolCategory) []*types.Tool {
	r.mu.RLock()
	defer r.mu.RUnlock()

	var tools []*types.Tool
	for _, tool := range r.tools {
		if tool.Category == category {
			tools = append(tools, tool)
		}
	}
	return tools
}

// Execute executes a tool by name
func (r *DefaultRegistry) Execute(ctx context.Context, name string, input map[string]interface{}, toolCtx *types.ToolContext) (types.ToolResult, error) {
	tool, ok := r.Get(name)
	if !ok {
		return types.ToolResult{
			Success: false,
			Error:   fmt.Sprintf("tool %s not found", name),
		}, fmt.Errorf("tool %s not found", name)
	}

	if tool.Handler == nil {
		return types.ToolResult{
			Success: false,
			Error:   fmt.Sprintf("tool %s has no handler", name),
		}, fmt.Errorf("tool %s has no handler", name)
	}

	start := time.Now()
	result, err := tool.Handler(ctx, input, toolCtx)
	result.Metadata.Duration = time.Since(start).Milliseconds()

	return result, err
}

// GetSchema returns tool schemas for AI providers
func (r *DefaultRegistry) GetSchema() []map[string]interface{} {
	r.mu.RLock()
	defer r.mu.RUnlock()

	schemas := make([]map[string]interface{}, 0, len(r.tools))
	for _, tool := range r.tools {
		schema := map[string]interface{}{
			"name":        tool.Name,
			"description": tool.Description,
		}
		if tool.InputSchema != nil {
			schema["input_schema"] = tool.InputSchema
		}
		schemas = append(schemas, schema)
	}
	return schemas
}

// Global registry instance
var globalRegistry *DefaultRegistry
var globalRegistryOnce sync.Once

// Global returns the global tool registry
func Global() *DefaultRegistry {
	globalRegistryOnce.Do(func() {
		globalRegistry = NewRegistry()
	})
	return globalRegistry
}

// SetGlobal sets the global tool registry
func SetGlobal(r *DefaultRegistry) {
	globalRegistry = r
}
