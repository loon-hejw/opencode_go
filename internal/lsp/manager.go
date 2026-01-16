// Package lsp provides the LSP manager
package lsp

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"sync"
	"time"

	"github.com/anthropics/opencode/internal/bus"
)

// Manager manages LSP clients
type Manager struct {
	mu sync.RWMutex

	// Configuration
	projectRoot string
	disabled    bool

	// Clients by (serverID, root)
	clients map[string]*Client

	// Broken servers to avoid retry storms
	broken map[string]bool

	// All diagnostics aggregated
	diagnostics map[string][]Diagnostic

	// Event bus for publishing updates
	eventBus *bus.EventBus

	// Custom server configurations
	serverConfigs map[string]*ServerDefinition
}

// ManagerOptions contains options for creating a manager
type ManagerOptions struct {
	ProjectRoot   string
	EventBus      *bus.EventBus
	ServerConfigs map[string]*ServerDefinition
	Disabled      bool
}

// NewManager creates a new LSP manager
func NewManager(opts ManagerOptions) *Manager {
	eventBus := opts.EventBus
	if eventBus == nil {
		eventBus = bus.Global()
	}

	return &Manager{
		projectRoot:   opts.ProjectRoot,
		disabled:      opts.Disabled,
		clients:       make(map[string]*Client),
		broken:        make(map[string]bool),
		diagnostics:   make(map[string][]Diagnostic),
		eventBus:      eventBus,
		serverConfigs: opts.ServerConfigs,
	}
}

// Status represents the status of an LSP server
type Status struct {
	ServerID   string `json:"serverID"`
	ServerName string `json:"serverName"`
	Root       string `json:"root"`
	Connected  bool   `json:"connected"`
}

// GetStatus returns status of all connected servers
func (m *Manager) GetStatus() []Status {
	m.mu.RLock()
	defer m.mu.RUnlock()

	statuses := make([]Status, 0, len(m.clients))
	for _, client := range m.clients {
		statuses = append(statuses, Status{
			ServerID:   client.ServerID(),
			ServerName: client.ServerName(),
			Root:       client.Root(),
			Connected:  client.IsInitialized(),
		})
	}
	return statuses
}

// GetClientsForFile returns LSP clients that can handle a file
func (m *Manager) GetClientsForFile(filePath string) ([]*Client, error) {
	if m.disabled {
		return nil, nil
	}

	// Get server definitions for file
	serverDefs := GetServersForFile(filePath)
	if len(serverDefs) == 0 {
		return nil, nil
	}

	var clients []*Client
	for _, def := range serverDefs {
		// Check if server is broken
		if m.isBroken(def.ID) {
			continue
		}

		// Find root for this server
		root := FindRoot(filePath, def.RootMarkers, m.projectRoot)

		// Get or create client
		client, err := m.getOrCreateClient(def, root)
		if err != nil {
			m.markBroken(def.ID)
			continue
		}

		clients = append(clients, client)
	}

	return clients, nil
}

// clientKey generates a key for the client cache
func clientKey(serverID, root string) string {
	return serverID + ":" + root
}

// getOrCreateClient gets an existing client or creates a new one
func (m *Manager) getOrCreateClient(def *ServerDefinition, root string) (*Client, error) {
	key := clientKey(def.ID, root)

	m.mu.RLock()
	client, exists := m.clients[key]
	m.mu.RUnlock()

	if exists && client.IsInitialized() {
		return client, nil
	}

	// Check if command exists
	if len(def.Command) == 0 || !CommandExists(def.Command[0]) {
		return nil, fmt.Errorf("command not found: %s", def.Command[0])
	}

	// Create new client
	client, err := NewClient(ClientOptions{
		ServerID:   def.ID,
		ServerName: def.Name,
		Root:       root,
		OnDiagnostics: func(uri string, diags []Diagnostic) {
			m.handleDiagnostics(uri, diags)
		},
		OnError: func(err error) {
			m.handleError(def.ID, err)
		},
	})
	if err != nil {
		return nil, err
	}

	// Build environment
	env := make([]string, 0)
	for k, v := range def.Env {
		env = append(env, k+"="+v)
	}

	// Start client
	if err := client.Start(def.Command, env, def.InitOptions); err != nil {
		return nil, err
	}

	m.mu.Lock()
	m.clients[key] = client
	m.mu.Unlock()

	return client, nil
}

// handleDiagnostics handles diagnostics from a client
func (m *Manager) handleDiagnostics(uri string, diags []Diagnostic) {
	filePath, err := URIToFilePath(uri)
	if err != nil {
		filePath = uri
	}

	m.mu.Lock()
	m.diagnostics[filePath] = diags
	m.mu.Unlock()

	// Publish event
	m.eventBus.Publish("lsp.diagnostics", DiagnosticsEvent{
		FilePath:    filePath,
		Diagnostics: diags,
		Timestamp:   time.Now(),
	})
}

// handleError handles errors from a client
func (m *Manager) handleError(serverID string, err error) {
	m.eventBus.Publish("lsp.error", ErrorEvent{
		ServerID:  serverID,
		Error:     err.Error(),
		Timestamp: time.Now(),
	})
}

// DiagnosticsEvent represents a diagnostics update event
type DiagnosticsEvent struct {
	FilePath    string       `json:"filePath"`
	Diagnostics []Diagnostic `json:"diagnostics"`
	Timestamp   time.Time    `json:"timestamp"`
}

// ErrorEvent represents an LSP error event
type ErrorEvent struct {
	ServerID  string    `json:"serverID"`
	Error     string    `json:"error"`
	Timestamp time.Time `json:"timestamp"`
}

// isBroken checks if a server is marked as broken
func (m *Manager) isBroken(serverID string) bool {
	m.mu.RLock()
	defer m.mu.RUnlock()
	return m.broken[serverID]
}

// markBroken marks a server as broken
func (m *Manager) markBroken(serverID string) {
	m.mu.Lock()
	m.broken[serverID] = true
	m.mu.Unlock()
}

// GetDiagnostics returns all aggregated diagnostics
func (m *Manager) GetDiagnostics() map[string][]Diagnostic {
	m.mu.RLock()
	defer m.mu.RUnlock()

	result := make(map[string][]Diagnostic)
	for k, v := range m.diagnostics {
		result[k] = v
	}
	return result
}

// GetDiagnosticsForFile returns diagnostics for a specific file
func (m *Manager) GetDiagnosticsForFile(filePath string) []Diagnostic {
	m.mu.RLock()
	defer m.mu.RUnlock()

	absPath, _ := filepath.Abs(filePath)
	if diags, ok := m.diagnostics[absPath]; ok {
		return diags
	}
	return m.diagnostics[filePath]
}

// TouchFile notifies LSP servers about a file
func (m *Manager) TouchFile(ctx context.Context, filePath string, waitDiagnostics bool) error {
	clients, err := m.GetClientsForFile(filePath)
	if err != nil || len(clients) == 0 {
		return err
	}

	// Read file content
	content, err := readFileContent(filePath)
	if err != nil {
		return err
	}

	languageID := GetLanguageID(filePath)

	for _, client := range clients {
		// Open or change file
		if err := client.OpenFile(ctx, filePath, languageID, content); err != nil {
			continue
		}
	}

	// Wait for diagnostics if requested
	if waitDiagnostics {
		time.Sleep(150 * time.Millisecond) // Debounce time
	}

	return nil
}

// NotifyFileChange notifies LSP servers about a file change
func (m *Manager) NotifyFileChange(ctx context.Context, filePath string, content string) error {
	clients, err := m.GetClientsForFile(filePath)
	if err != nil || len(clients) == 0 {
		return err
	}

	for _, client := range clients {
		if err := client.ChangeFile(ctx, filePath, content); err != nil {
			continue
		}
	}

	return nil
}

// NotifyFileSave notifies LSP servers about a file save
func (m *Manager) NotifyFileSave(ctx context.Context, filePath string) error {
	clients, err := m.GetClientsForFile(filePath)
	if err != nil || len(clients) == 0 {
		return err
	}

	for _, client := range clients {
		if err := client.SaveFile(ctx, filePath); err != nil {
			continue
		}
	}

	return nil
}

// Shutdown shuts down all LSP clients
func (m *Manager) Shutdown() {
	m.mu.Lock()
	defer m.mu.Unlock()

	for _, client := range m.clients {
		client.Shutdown()
	}

	m.clients = make(map[string]*Client)
}

// HasClients checks if there are any clients for a file
func (m *Manager) HasClients(filePath string) bool {
	if m.disabled {
		return false
	}

	serverDefs := GetServersForFile(filePath)
	if len(serverDefs) == 0 {
		return false
	}

	for _, def := range serverDefs {
		if !m.isBroken(def.ID) && len(def.Command) > 0 && CommandExists(def.Command[0]) {
			return true
		}
	}
	return false
}

// GoToDefinition finds the definition of a symbol
func (m *Manager) GoToDefinition(ctx context.Context, filePath string, line, character int) ([]Location, error) {
	clients, err := m.GetClientsForFile(filePath)
	if err != nil || len(clients) == 0 {
		return nil, err
	}

	uri := FilePathToURI(filePath)
	params := TextDocumentPositionParams{
		TextDocument: TextDocumentIdentifier{URI: uri},
		Position:     Position{Line: line, Character: character},
	}

	for _, client := range clients {
		var result []Location
		if err := client.Call(ctx, "textDocument/definition", params, &result); err == nil {
			return result, nil
		}
	}

	return nil, fmt.Errorf("no definition found")
}

// FindReferences finds references to a symbol
func (m *Manager) FindReferences(ctx context.Context, filePath string, line, character int) ([]Location, error) {
	clients, err := m.GetClientsForFile(filePath)
	if err != nil || len(clients) == 0 {
		return nil, err
	}

	uri := FilePathToURI(filePath)
	params := struct {
		TextDocument TextDocumentIdentifier `json:"textDocument"`
		Position     Position               `json:"position"`
		Context      struct {
			IncludeDeclaration bool `json:"includeDeclaration"`
		} `json:"context"`
	}{
		TextDocument: TextDocumentIdentifier{URI: uri},
		Position:     Position{Line: line, Character: character},
	}
	params.Context.IncludeDeclaration = true

	for _, client := range clients {
		var result []Location
		if err := client.Call(ctx, "textDocument/references", params, &result); err == nil {
			return result, nil
		}
	}

	return nil, fmt.Errorf("no references found")
}

// GetHover gets hover information
func (m *Manager) GetHover(ctx context.Context, filePath string, line, character int) (*Hover, error) {
	clients, err := m.GetClientsForFile(filePath)
	if err != nil || len(clients) == 0 {
		return nil, err
	}

	uri := FilePathToURI(filePath)
	params := TextDocumentPositionParams{
		TextDocument: TextDocumentIdentifier{URI: uri},
		Position:     Position{Line: line, Character: character},
	}

	for _, client := range clients {
		var result Hover
		if err := client.Call(ctx, "textDocument/hover", params, &result); err == nil {
			return &result, nil
		}
	}

	return nil, fmt.Errorf("no hover information found")
}

// GetDocumentSymbols gets document symbols
func (m *Manager) GetDocumentSymbols(ctx context.Context, filePath string) ([]DocumentSymbol, error) {
	clients, err := m.GetClientsForFile(filePath)
	if err != nil || len(clients) == 0 {
		return nil, err
	}

	uri := FilePathToURI(filePath)
	params := struct {
		TextDocument TextDocumentIdentifier `json:"textDocument"`
	}{
		TextDocument: TextDocumentIdentifier{URI: uri},
	}

	for _, client := range clients {
		var result []DocumentSymbol
		if err := client.Call(ctx, "textDocument/documentSymbol", params, &result); err == nil {
			return result, nil
		}
	}

	return nil, fmt.Errorf("no symbols found")
}

// WorkspaceSymbol searches for workspace symbols
func (m *Manager) WorkspaceSymbol(ctx context.Context, query string) ([]SymbolInformation, error) {
	m.mu.RLock()
	clients := make([]*Client, 0, len(m.clients))
	for _, c := range m.clients {
		clients = append(clients, c)
	}
	m.mu.RUnlock()

	if len(clients) == 0 {
		return nil, nil
	}

	params := struct {
		Query string `json:"query"`
	}{
		Query: query,
	}

	var allSymbols []SymbolInformation
	for _, client := range clients {
		var result []SymbolInformation
		if err := client.Call(ctx, "workspace/symbol", params, &result); err == nil {
			allSymbols = append(allSymbols, result...)
		}
	}

	return allSymbols, nil
}

// readFileContent reads the content of a file
func readFileContent(filePath string) (string, error) {
	data, err := filepath.Abs(filePath)
	if err != nil {
		data = filePath
	}

	content, err := readFile(data)
	if err != nil {
		return "", err
	}

	return string(content), nil
}

// readFile reads a file
func readFile(path string) ([]byte, error) {
	return os.ReadFile(path)
}

// Global manager instance
var (
	globalManager     *Manager
	globalManagerOnce sync.Once
)

// Global returns the global LSP manager
func Global() *Manager {
	globalManagerOnce.Do(func() {
		globalManager = NewManager(ManagerOptions{})
	})
	return globalManager
}

// SetGlobal sets the global LSP manager
func SetGlobal(mgr *Manager) {
	globalManager = mgr
}
