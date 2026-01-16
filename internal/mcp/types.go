// Package mcp provides Model Context Protocol client implementation
package mcp

import (
	"encoding/json"
	"time"
)

// Status represents the connection status of an MCP server
type Status string

const (
	StatusConnected             Status = "connected"
	StatusDisconnected          Status = "disconnected"
	StatusDisabled              Status = "disabled"
	StatusFailed                Status = "failed"
	StatusNeedsAuth             Status = "needs_auth"
	StatusNeedsClientRegistration Status = "needs_client_registration"
)

// ServerType defines the type of MCP server
type ServerType string

const (
	ServerTypeLocal  ServerType = "local"
	ServerTypeRemote ServerType = "remote"
)

// ServerConfig represents configuration for an MCP server
type ServerConfig struct {
	Name        string            `json:"name"`
	Type        ServerType        `json:"type"`
	Command     []string          `json:"command,omitempty"`     // For local servers
	URL         string            `json:"url,omitempty"`         // For remote servers
	Headers     map[string]string `json:"headers,omitempty"`     // Custom HTTP headers
	Environment map[string]string `json:"environment,omitempty"` // Environment variables
	OAuth       *OAuthConfig      `json:"oauth,omitempty"`       // OAuth configuration
	Enabled     *bool             `json:"enabled,omitempty"`
	Timeout     int               `json:"timeout,omitempty"` // Timeout in milliseconds
}

// OAuthConfig represents OAuth configuration for MCP servers
type OAuthConfig struct {
	ClientID     string `json:"clientId,omitempty"`
	ClientSecret string `json:"clientSecret,omitempty"`
	Scope        string `json:"scope,omitempty"`
}

// ServerStatus represents the current status of an MCP server
type ServerStatus struct {
	Name       string     `json:"name"`
	Type       ServerType `json:"type"`
	Status     Status     `json:"status"`
	Error      string     `json:"error,omitempty"`
	URL        string     `json:"url,omitempty"`
	Command    []string   `json:"command,omitempty"`
	AuthStatus string     `json:"authStatus,omitempty"` // authenticated, expired, not_authenticated
}

// Tool represents an MCP tool definition
type Tool struct {
	Name        string                 `json:"name"`
	Description string                 `json:"description,omitempty"`
	InputSchema map[string]interface{} `json:"inputSchema,omitempty"`
}

// Resource represents an MCP resource
type Resource struct {
	Name        string `json:"name"`
	URI         string `json:"uri"`
	Description string `json:"description,omitempty"`
	MimeType    string `json:"mimeType,omitempty"`
	Client      string `json:"client"` // Server name
}

// Prompt represents an MCP prompt template
type Prompt struct {
	Name        string           `json:"name"`
	Description string           `json:"description,omitempty"`
	Arguments   []PromptArgument `json:"arguments,omitempty"`
	Client      string           `json:"client"` // Server name
}

// PromptArgument represents an argument for a prompt
type PromptArgument struct {
	Name        string `json:"name"`
	Description string `json:"description,omitempty"`
	Required    bool   `json:"required,omitempty"`
}

// JSON-RPC types

// Request represents a JSON-RPC request
type Request struct {
	JSONRPC string      `json:"jsonrpc"`
	ID      interface{} `json:"id,omitempty"` // Can be string or number
	Method  string      `json:"method"`
	Params  interface{} `json:"params,omitempty"`
}

// Response represents a JSON-RPC response
type Response struct {
	JSONRPC string          `json:"jsonrpc"`
	ID      interface{}     `json:"id,omitempty"`
	Result  json.RawMessage `json:"result,omitempty"`
	Error   *ResponseError  `json:"error,omitempty"`
}

// ResponseError represents a JSON-RPC error
type ResponseError struct {
	Code    int             `json:"code"`
	Message string          `json:"message"`
	Data    json.RawMessage `json:"data,omitempty"`
}

// Notification represents a JSON-RPC notification
type Notification struct {
	JSONRPC string      `json:"jsonrpc"`
	Method  string      `json:"method"`
	Params  interface{} `json:"params,omitempty"`
}

// MCP Protocol Messages

// InitializeParams represents initialization parameters
type InitializeParams struct {
	ProtocolVersion string           `json:"protocolVersion"`
	Capabilities    ClientCapabilities `json:"capabilities"`
	ClientInfo      ClientInfo       `json:"clientInfo"`
}

// ClientCapabilities represents client capabilities
type ClientCapabilities struct {
	Roots   *RootsCapability   `json:"roots,omitempty"`
	Sampling *SamplingCapability `json:"sampling,omitempty"`
}

// RootsCapability represents roots capability
type RootsCapability struct {
	ListChanged bool `json:"listChanged,omitempty"`
}

// SamplingCapability represents sampling capability
type SamplingCapability struct{}

// ClientInfo represents client information
type ClientInfo struct {
	Name    string `json:"name"`
	Version string `json:"version"`
}

// InitializeResult represents initialization result
type InitializeResult struct {
	ProtocolVersion string             `json:"protocolVersion"`
	Capabilities    ServerCapabilities `json:"capabilities"`
	ServerInfo      ServerInfo         `json:"serverInfo,omitempty"`
}

// ServerCapabilities represents server capabilities
type ServerCapabilities struct {
	Tools     *ToolsCapability     `json:"tools,omitempty"`
	Resources *ResourcesCapability `json:"resources,omitempty"`
	Prompts   *PromptsCapability   `json:"prompts,omitempty"`
	Logging   *LoggingCapability   `json:"logging,omitempty"`
}

// ToolsCapability represents tools capability
type ToolsCapability struct {
	ListChanged bool `json:"listChanged,omitempty"`
}

// ResourcesCapability represents resources capability
type ResourcesCapability struct {
	Subscribe   bool `json:"subscribe,omitempty"`
	ListChanged bool `json:"listChanged,omitempty"`
}

// PromptsCapability represents prompts capability
type PromptsCapability struct {
	ListChanged bool `json:"listChanged,omitempty"`
}

// LoggingCapability represents logging capability
type LoggingCapability struct{}

// ServerInfo represents server information
type ServerInfo struct {
	Name    string `json:"name"`
	Version string `json:"version,omitempty"`
}

// ListToolsResult represents the result of tools/list
type ListToolsResult struct {
	Tools []Tool `json:"tools"`
}

// ListResourcesResult represents the result of resources/list
type ListResourcesResult struct {
	Resources []Resource `json:"resources"`
}

// ListPromptsResult represents the result of prompts/list
type ListPromptsResult struct {
	Prompts []Prompt `json:"prompts"`
}

// CallToolParams represents parameters for tools/call
type CallToolParams struct {
	Name      string                 `json:"name"`
	Arguments map[string]interface{} `json:"arguments,omitempty"`
}

// CallToolResult represents the result of tools/call
type CallToolResult struct {
	Content []ContentPart `json:"content"`
	IsError bool          `json:"isError,omitempty"`
}

// ContentPart represents a content part in tool results
type ContentPart struct {
	Type     string `json:"type"` // "text", "image", "resource"
	Text     string `json:"text,omitempty"`
	Data     string `json:"data,omitempty"`     // Base64 for images
	MimeType string `json:"mimeType,omitempty"`
	URI      string `json:"uri,omitempty"`      // For resources
}

// ReadResourceParams represents parameters for resources/read
type ReadResourceParams struct {
	URI string `json:"uri"`
}

// ReadResourceResult represents the result of resources/read
type ReadResourceResult struct {
	Contents []ResourceContent `json:"contents"`
}

// ResourceContent represents resource content
type ResourceContent struct {
	URI      string `json:"uri"`
	MimeType string `json:"mimeType,omitempty"`
	Text     string `json:"text,omitempty"`
	Blob     string `json:"blob,omitempty"` // Base64
}

// GetPromptParams represents parameters for prompts/get
type GetPromptParams struct {
	Name      string            `json:"name"`
	Arguments map[string]string `json:"arguments,omitempty"`
}

// GetPromptResult represents the result of prompts/get
type GetPromptResult struct {
	Description string        `json:"description,omitempty"`
	Messages    []PromptMessage `json:"messages"`
}

// PromptMessage represents a message in a prompt
type PromptMessage struct {
	Role    string        `json:"role"` // "user" or "assistant"
	Content ContentPart   `json:"content"`
}

// OAuth types

// OAuthTokens represents stored OAuth tokens
type OAuthTokens struct {
	AccessToken  string `json:"accessToken"`
	RefreshToken string `json:"refreshToken,omitempty"`
	ExpiresAt    int64  `json:"expiresAt,omitempty"`
	Scope        string `json:"scope,omitempty"`
}

// OAuthClientInfo represents stored OAuth client information
type OAuthClientInfo struct {
	ClientID              string `json:"clientId"`
	ClientSecret          string `json:"clientSecret,omitempty"`
	ClientIDIssuedAt      int64  `json:"clientIdIssuedAt,omitempty"`
	ClientSecretExpiresAt int64  `json:"clientSecretExpiresAt,omitempty"`
}

// OAuthEntry represents stored OAuth data for a server
type OAuthEntry struct {
	Tokens       *OAuthTokens    `json:"tokens,omitempty"`
	ClientInfo   *OAuthClientInfo `json:"clientInfo,omitempty"`
	CodeVerifier string          `json:"codeVerifier,omitempty"`
	OAuthState   string          `json:"oauthState,omitempty"`
	ServerURL    string          `json:"serverUrl,omitempty"`
}

// IsTokenValid checks if the OAuth token is still valid
func (e *OAuthEntry) IsTokenValid() bool {
	if e.Tokens == nil || e.Tokens.AccessToken == "" {
		return false
	}
	if e.Tokens.ExpiresAt > 0 {
		return time.Now().Unix() < e.Tokens.ExpiresAt
	}
	return true
}

// Events

// ToolsChangedNotification represents a tools/list_changed notification
type ToolsChangedNotification struct{}

// ResourcesChangedNotification represents a resources/list_changed notification
type ResourcesChangedNotification struct{}

// Event types
const (
	EventMCPConnected    = "mcp.connected"
	EventMCPDisconnected = "mcp.disconnected"
	EventMCPError        = "mcp.error"
	EventMCPToolsChanged = "mcp.tools.changed"
)

// MCPEvent represents an MCP-related event
type MCPEvent struct {
	Type       string    `json:"type"`
	ServerName string    `json:"serverName"`
	Error      string    `json:"error,omitempty"`
	Timestamp  time.Time `json:"timestamp"`
}
