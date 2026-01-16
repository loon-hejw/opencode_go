// Package mcp provides MCP tool integration
package mcp

import (
	"context"
	"encoding/json"
	"fmt"

	"github.com/anthropics/opencode/internal/tool"
	"github.com/anthropics/opencode/pkg/types"
)

// MCPToolWrapper wraps an MCP tool as an agent tool
type MCPToolWrapper struct {
	serverName  string
	tool        Tool
	manager     *Manager
}

// NewMCPToolWrapper creates a wrapper for an MCP tool
func NewMCPToolWrapper(serverName string, tool Tool, manager *Manager) *MCPToolWrapper {
	return &MCPToolWrapper{
		serverName: serverName,
		tool:       tool,
		manager:    manager,
	}
}

// Name returns the tool name with server prefix
func (w *MCPToolWrapper) Name() string {
	return fmt.Sprintf("mcp_%s_%s", w.serverName, w.tool.Name)
}

// Description returns the tool description
func (w *MCPToolWrapper) Description() string {
	return w.tool.Description
}

// Parameters returns the tool input schema
func (w *MCPToolWrapper) Parameters() map[string]interface{} {
	return w.tool.InputSchema
}

// Execute executes the MCP tool
func (w *MCPToolWrapper) Execute(ctx context.Context, params map[string]interface{}) (string, error) {
	result, err := w.manager.CallTool(ctx, w.serverName, w.tool.Name, params)
	if err != nil {
		return "", err
	}

	if result.IsError {
		// Collect error content
		var errMsg string
		for _, part := range result.Content {
			if part.Type == "text" {
				errMsg += part.Text
			}
		}
		return "", fmt.Errorf("MCP tool error: %s", errMsg)
	}

	// Format result content
	return formatToolResult(result.Content), nil
}

// formatToolResult formats MCP tool result content
func formatToolResult(content []ContentPart) string {
	var result string

	for _, part := range content {
		switch part.Type {
		case "text":
			result += part.Text
		case "image":
			result += fmt.Sprintf("[Image: %s]\n", part.MimeType)
		case "resource":
			result += fmt.Sprintf("[Resource: %s]\n", part.URI)
		}
	}

	return result
}

// ServerName returns the server name
func (w *MCPToolWrapper) ServerName() string {
	return w.serverName
}

// OriginalName returns the original tool name without prefix
func (w *MCPToolWrapper) OriginalName() string {
	return w.tool.Name
}

// RegisterMCPTools registers all MCP tools with the tool registry
func RegisterMCPTools(registry *tool.DefaultRegistry, manager *Manager) {
	toolInfos := manager.GetTools()

	for _, toolInfo := range toolInfos {
		wrapper := NewMCPToolWrapper(toolInfo.ServerName, toolInfo.Tool, manager)

		// Create tool definition
		toolDef := &types.Tool{
			ID:          types.ToolID(fmt.Sprintf("mcp_%s_%s", toolInfo.ServerName, toolInfo.Name)),
			Name:        wrapper.Name(),
			Description: wrapper.Description(),
			Category:    types.ToolCategoryOther,
			InputSchema: toolInfo.InputSchema,
			Handler: func(ctx context.Context, input map[string]interface{}, toolCtx *types.ToolContext) (types.ToolResult, error) {
				output, err := wrapper.Execute(ctx, input)
				if err != nil {
					return types.ToolResult{
						Success: false,
						Error:   err.Error(),
					}, err
				}
				return types.ToolResult{
					Success: true,
					Output:  output,
				}, nil
			},
		}

		registry.Register(toolDef)
	}
}

// convertToToolParams converts MCP input schema to tool parameters
func convertToToolParams(schema map[string]interface{}) []ToolParameter {
	params := make([]ToolParameter, 0)

	if schema == nil {
		return params
	}

	// Get properties
	properties, ok := schema["properties"].(map[string]interface{})
	if !ok {
		return params
	}

	// Get required fields
	requiredFields := make(map[string]bool)
	if required, ok := schema["required"].([]interface{}); ok {
		for _, r := range required {
			if name, ok := r.(string); ok {
				requiredFields[name] = true
			}
		}
	}

	// Convert each property
	for name, propRaw := range properties {
		prop, ok := propRaw.(map[string]interface{})
		if !ok {
			continue
		}

		param := ToolParameter{
			Name:     name,
			Required: requiredFields[name],
		}

		if desc, ok := prop["description"].(string); ok {
			param.Description = desc
		}

		if typ, ok := prop["type"].(string); ok {
			param.Type = typ
		}

		params = append(params, param)
	}

	return params
}

// ToolParameter represents a tool parameter (internal use)
type ToolParameter struct {
	Name        string
	Description string
	Type        string
	Required    bool
}

// MCPResourceReader provides access to MCP resources
type MCPResourceReader struct {
	manager *Manager
}

// NewMCPResourceReader creates a new resource reader
func NewMCPResourceReader(manager *Manager) *MCPResourceReader {
	return &MCPResourceReader{manager: manager}
}

// ListResources returns all available resources
func (r *MCPResourceReader) ListResources() []Resource {
	return r.manager.GetResources()
}

// ReadResource reads a resource by URI
func (r *MCPResourceReader) ReadResource(ctx context.Context, serverName, uri string) ([]ResourceContent, error) {
	result, err := r.manager.ReadResource(ctx, serverName, uri)
	if err != nil {
		return nil, err
	}
	return result.Contents, nil
}

// ReadResourceAsText reads a resource and returns text content
func (r *MCPResourceReader) ReadResourceAsText(ctx context.Context, serverName, uri string) (string, error) {
	contents, err := r.ReadResource(ctx, serverName, uri)
	if err != nil {
		return "", err
	}

	var text string
	for _, content := range contents {
		if content.Text != "" {
			text += content.Text
		}
	}
	return text, nil
}

// MCPPromptProvider provides access to MCP prompts
type MCPPromptProvider struct {
	manager *Manager
}

// NewMCPPromptProvider creates a new prompt provider
func NewMCPPromptProvider(manager *Manager) *MCPPromptProvider {
	return &MCPPromptProvider{manager: manager}
}

// ListPrompts returns all available prompts
func (p *MCPPromptProvider) ListPrompts() []Prompt {
	return p.manager.GetPrompts()
}

// GetPrompt gets a prompt with arguments
func (p *MCPPromptProvider) GetPrompt(ctx context.Context, serverName, name string, args map[string]string) (*GetPromptResult, error) {
	return p.manager.GetPrompt(ctx, serverName, name, args)
}

// GetPromptAsMessages gets a prompt and returns formatted messages
func (p *MCPPromptProvider) GetPromptAsMessages(ctx context.Context, serverName, name string, args map[string]string) ([]map[string]string, error) {
	result, err := p.GetPrompt(ctx, serverName, name, args)
	if err != nil {
		return nil, err
	}

	messages := make([]map[string]string, 0, len(result.Messages))
	for _, msg := range result.Messages {
		m := map[string]string{
			"role": msg.Role,
		}
		if msg.Content.Type == "text" {
			m["content"] = msg.Content.Text
		}
		messages = append(messages, m)
	}

	return messages, nil
}

// MCPConfig represents MCP configuration from config file
type MCPConfig struct {
	Servers map[string]ServerConfig `json:"servers"`
}

// ParseMCPConfig parses MCP configuration from JSON
func ParseMCPConfig(data []byte) (*MCPConfig, error) {
	var config MCPConfig
	if err := json.Unmarshal(data, &config); err != nil {
		return nil, fmt.Errorf("failed to parse MCP config: %w", err)
	}
	return &config, nil
}

// LoadMCPServersFromConfig loads server configurations into manager
func LoadMCPServersFromConfig(manager *Manager, config *MCPConfig) {
	for name, serverConfig := range config.Servers {
		serverConfig.Name = name
		manager.UpdateConfig(name, serverConfig)
	}
}
