// Package mcp provides MCP client management
package mcp

import (
	"context"
	"fmt"
	"sync"
	"time"

	"github.com/anthropics/opencode/internal/bus"
)

// Manager manages multiple MCP clients
type Manager struct {
	mu sync.RWMutex

	// Configuration
	configs map[string]ServerConfig
	workDir string

	// Active clients
	clients map[string]*Client

	// Aggregated data
	allTools     []ToolInfo
	allResources []Resource
	allPrompts   []Prompt

	// Event bus
	eventBus *bus.EventBus

	// Context for shutdown
	ctx    context.Context
	cancel context.CancelFunc
}

// ToolInfo represents a tool with its source server
type ToolInfo struct {
	Tool
	ServerName string `json:"serverName"`
}

// ManagerOptions contains options for creating a manager
type ManagerOptions struct {
	Configs  map[string]ServerConfig
	WorkDir  string
	EventBus *bus.EventBus
}

// NewManager creates a new MCP manager
func NewManager(opts ManagerOptions) *Manager {
	eventBus := opts.EventBus
	if eventBus == nil {
		eventBus = bus.Global()
	}

	ctx, cancel := context.WithCancel(context.Background())

	return &Manager{
		configs:      opts.Configs,
		workDir:      opts.WorkDir,
		clients:      make(map[string]*Client),
		allTools:     make([]ToolInfo, 0),
		allResources: make([]Resource, 0),
		allPrompts:   make([]Prompt, 0),
		eventBus:     eventBus,
		ctx:          ctx,
		cancel:       cancel,
	}
}

// Start connects to all configured MCP servers
func (m *Manager) Start() error {
	m.mu.Lock()
	defer m.mu.Unlock()

	for name, config := range m.configs {
		// Check if server is disabled
		if config.Enabled != nil && !*config.Enabled {
			m.publishEvent(EventMCPDisconnected, name, "")
			continue
		}

		if err := m.connectServer(name, config); err != nil {
			m.publishEvent(EventMCPError, name, err.Error())
			continue
		}
	}

	return nil
}

// connectServer connects to a single MCP server
func (m *Manager) connectServer(name string, config ServerConfig) error {
	client := NewClient(ClientOptions{
		Name:   name,
		Config: config,
		OnToolsChanged: func() {
			m.refreshAllTools()
		},
		OnError: func(err error) {
			m.publishEvent(EventMCPError, name, err.Error())
		},
	})

	if err := client.Connect(m.workDir); err != nil {
		return err
	}

	m.clients[name] = client
	m.publishEvent(EventMCPConnected, name, "")

	// Update aggregated data
	m.refreshAllToolsLocked()

	return nil
}

// Stop disconnects all MCP servers
func (m *Manager) Stop() {
	m.cancel()

	m.mu.Lock()
	defer m.mu.Unlock()

	for name, client := range m.clients {
		client.Close()
		m.publishEvent(EventMCPDisconnected, name, "")
	}

	m.clients = make(map[string]*Client)
	m.allTools = make([]ToolInfo, 0)
	m.allResources = make([]Resource, 0)
	m.allPrompts = make([]Prompt, 0)
}

// GetStatus returns the status of all configured servers
func (m *Manager) GetStatus() []ServerStatus {
	m.mu.RLock()
	defer m.mu.RUnlock()

	statuses := make([]ServerStatus, 0, len(m.configs))

	for name, config := range m.configs {
		status := ServerStatus{
			Name:    name,
			Type:    config.Type,
			URL:     config.URL,
			Command: config.Command,
		}

		// Check if disabled
		if config.Enabled != nil && !*config.Enabled {
			status.Status = StatusDisabled
			statuses = append(statuses, status)
			continue
		}

		// Check if connected
		client, exists := m.clients[name]
		if !exists {
			status.Status = StatusDisconnected
			statuses = append(statuses, status)
			continue
		}

		if client.IsInitialized() {
			status.Status = StatusConnected
		} else {
			status.Status = StatusFailed
		}

		statuses = append(statuses, status)
	}

	return statuses
}

// GetTools returns all aggregated tools
func (m *Manager) GetTools() []ToolInfo {
	m.mu.RLock()
	defer m.mu.RUnlock()

	result := make([]ToolInfo, len(m.allTools))
	copy(result, m.allTools)
	return result
}

// GetResources returns all aggregated resources
func (m *Manager) GetResources() []Resource {
	m.mu.RLock()
	defer m.mu.RUnlock()

	result := make([]Resource, len(m.allResources))
	copy(result, m.allResources)
	return result
}

// GetPrompts returns all aggregated prompts
func (m *Manager) GetPrompts() []Prompt {
	m.mu.RLock()
	defer m.mu.RUnlock()

	result := make([]Prompt, len(m.allPrompts))
	copy(result, m.allPrompts)
	return result
}

// CallTool calls a tool on the appropriate server
func (m *Manager) CallTool(ctx context.Context, serverName, toolName string, args map[string]interface{}) (*CallToolResult, error) {
	m.mu.RLock()
	client, exists := m.clients[serverName]
	m.mu.RUnlock()

	if !exists {
		return nil, fmt.Errorf("MCP server not connected: %s", serverName)
	}

	return client.CallTool(ctx, toolName, args)
}

// ReadResource reads a resource from the appropriate server
func (m *Manager) ReadResource(ctx context.Context, serverName, uri string) (*ReadResourceResult, error) {
	m.mu.RLock()
	client, exists := m.clients[serverName]
	m.mu.RUnlock()

	if !exists {
		return nil, fmt.Errorf("MCP server not connected: %s", serverName)
	}

	return client.ReadResource(ctx, uri)
}

// GetPrompt gets a prompt from the appropriate server
func (m *Manager) GetPrompt(ctx context.Context, serverName, promptName string, args map[string]string) (*GetPromptResult, error) {
	m.mu.RLock()
	client, exists := m.clients[serverName]
	m.mu.RUnlock()

	if !exists {
		return nil, fmt.Errorf("MCP server not connected: %s", serverName)
	}

	return client.GetPrompt(ctx, promptName, args)
}

// FindToolServer finds which server provides a tool
func (m *Manager) FindToolServer(toolName string) (string, bool) {
	m.mu.RLock()
	defer m.mu.RUnlock()

	for _, tool := range m.allTools {
		if tool.Name == toolName {
			return tool.ServerName, true
		}
	}
	return "", false
}

// refreshAllTools refreshes the aggregated tools list (acquires lock)
func (m *Manager) refreshAllTools() {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.refreshAllToolsLocked()
}

// refreshAllToolsLocked refreshes aggregated data (assumes lock held)
func (m *Manager) refreshAllToolsLocked() {
	m.allTools = make([]ToolInfo, 0)
	m.allResources = make([]Resource, 0)
	m.allPrompts = make([]Prompt, 0)

	for name, client := range m.clients {
		// Collect tools
		for _, tool := range client.Tools() {
			m.allTools = append(m.allTools, ToolInfo{
				Tool:       tool,
				ServerName: name,
			})
		}

		// Collect resources
		for _, resource := range client.Resources() {
			resource.Client = name
			m.allResources = append(m.allResources, resource)
		}

		// Collect prompts
		for _, prompt := range client.Prompts() {
			prompt.Client = name
			m.allPrompts = append(m.allPrompts, prompt)
		}
	}

	// Publish tools changed event
	m.eventBus.Publish(EventMCPToolsChanged, MCPEvent{
		Type:      EventMCPToolsChanged,
		Timestamp: time.Now(),
	})
}

// publishEvent publishes an MCP event
func (m *Manager) publishEvent(eventType, serverName, errorMsg string) {
	m.eventBus.Publish(eventType, MCPEvent{
		Type:       eventType,
		ServerName: serverName,
		Error:      errorMsg,
		Timestamp:  time.Now(),
	})
}

// Reconnect attempts to reconnect a specific server
func (m *Manager) Reconnect(serverName string) error {
	m.mu.Lock()
	defer m.mu.Unlock()

	// Close existing connection if any
	if client, exists := m.clients[serverName]; exists {
		client.Close()
		delete(m.clients, serverName)
	}

	// Get config
	config, exists := m.configs[serverName]
	if !exists {
		return fmt.Errorf("unknown MCP server: %s", serverName)
	}

	return m.connectServer(serverName, config)
}

// UpdateConfig updates the configuration for a server
func (m *Manager) UpdateConfig(name string, config ServerConfig) {
	m.mu.Lock()
	m.configs[name] = config
	m.mu.Unlock()
}

// RemoveServer removes a server configuration and disconnects
func (m *Manager) RemoveServer(name string) {
	m.mu.Lock()
	defer m.mu.Unlock()

	if client, exists := m.clients[name]; exists {
		client.Close()
		delete(m.clients, name)
	}

	delete(m.configs, name)
	m.refreshAllToolsLocked()
}

// HasConnectedServers returns whether any servers are connected
func (m *Manager) HasConnectedServers() bool {
	m.mu.RLock()
	defer m.mu.RUnlock()
	return len(m.clients) > 0
}

// GetClient returns a specific client by name
func (m *Manager) GetClient(name string) (*Client, bool) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	client, exists := m.clients[name]
	return client, exists
}

// Global manager instance
var (
	globalManager     *Manager
	globalManagerOnce sync.Once
)

// Global returns the global MCP manager
func Global() *Manager {
	globalManagerOnce.Do(func() {
		globalManager = NewManager(ManagerOptions{})
	})
	return globalManager
}

// SetGlobal sets the global MCP manager
func SetGlobal(mgr *Manager) {
	globalManager = mgr
}
