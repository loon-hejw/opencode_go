// Package acp provides Agent Client Protocol implementation
// ACP enables communication between code editors and AI coding agents
package acp

import (
	"context"
	"encoding/json"
	"time"
)

// ProtocolVersion is the supported ACP protocol version
const ProtocolVersion = "v1"

// Agent capabilities
const (
	CapabilityVersion    = "v1"
	CapabilityStreaming  = "streaming"
	CapabilityTools      = "tools"
	CapabilityModes      = "modes"
	CapabilityModels     = "models"
	CapabilityMCP        = "mcp"
)

// ToolKind represents types of tool operations
type ToolKind string

const (
	ToolKindExecute ToolKind = "execute"
	ToolKindFetch   ToolKind = "fetch"
	ToolKindEdit    ToolKind = "edit"
	ToolKindSearch  ToolKind = "search"
	ToolKindRead    ToolKind = "read"
	ToolKindPlan    ToolKind = "plan"
	ToolKindOther   ToolKind = "other"
)

// MapToolToKind maps OpenCode tool names to ACP tool kinds
func MapToolToKind(toolName string) ToolKind {
	switch toolName {
	case "bash":
		return ToolKindExecute
	case "webfetch":
		return ToolKindFetch
	case "edit", "patch", "write":
		return ToolKindEdit
	case "grep", "glob":
		return ToolKindSearch
	case "read":
		return ToolKindRead
	case "todowrite":
		return ToolKindPlan
	default:
		return ToolKindOther
	}
}

// SessionState represents the state of an ACP session
type SessionState struct {
	ID         string       `json:"id"`
	CWD        string       `json:"cwd"`
	MCPServers []MCPServer  `json:"mcpServers,omitempty"`
	CreatedAt  time.Time    `json:"createdAt"`
	Model      *ModelConfig `json:"model,omitempty"`
	ModeID     string       `json:"modeId,omitempty"`
}

// ModelConfig represents the model configuration
type ModelConfig struct {
	ProviderID string `json:"providerId"`
	ModelID    string `json:"modelId"`
}

// MCPServer represents an MCP server configuration from the editor
type MCPServer struct {
	Name        string            `json:"name"`
	Command     []string          `json:"command,omitempty"`
	URL         string            `json:"url,omitempty"`
	Environment map[string]string `json:"env,omitempty"`
}

// Request types for ACP protocol

// InitializeRequest is the initialization request
type InitializeRequest struct {
	ProtocolVersion string      `json:"protocolVersion"`
	ClientInfo      *ClientInfo `json:"clientInfo,omitempty"`
}

// ClientInfo contains information about the client
type ClientInfo struct {
	Name    string `json:"name"`
	Version string `json:"version,omitempty"`
}

// InitializeResponse is the initialization response
type InitializeResponse struct {
	ProtocolVersion string       `json:"protocolVersion"`
	AgentInfo       *AgentInfo   `json:"agentInfo"`
	Capabilities    *Capabilities `json:"capabilities"`
}

// AgentInfo contains information about the agent
type AgentInfo struct {
	Name    string `json:"name"`
	Version string `json:"version"`
}

// Capabilities describes agent capabilities
type Capabilities struct {
	Streaming     bool     `json:"streaming"`
	Tools         bool     `json:"tools"`
	Modes         bool     `json:"modes"`
	Models        bool     `json:"models"`
	MCP           bool     `json:"mcp"`
	SupportedAuth []string `json:"supportedAuth,omitempty"`
}

// NewSessionRequest creates a new session
type NewSessionRequest struct {
	CWD        string      `json:"cwd"`
	MCPServers []MCPServer `json:"mcpServers,omitempty"`
	Model      *ModelConfig `json:"model,omitempty"`
}

// NewSessionResponse is the response to new session creation
type NewSessionResponse struct {
	SessionID string `json:"sessionId"`
}

// LoadSessionRequest loads an existing session
type LoadSessionRequest struct {
	SessionID  string      `json:"sessionId"`
	CWD        string      `json:"cwd,omitempty"`
	MCPServers []MCPServer `json:"mcpServers,omitempty"`
}

// LoadSessionResponse is the response to session loading
type LoadSessionResponse struct {
	SessionID string        `json:"sessionId"`
	Messages  []HistoryItem `json:"messages,omitempty"`
}

// HistoryItem represents a message in session history
type HistoryItem struct {
	Role      string    `json:"role"` // "user" or "assistant"
	Content   string    `json:"content"`
	Timestamp time.Time `json:"timestamp,omitempty"`
}

// PromptRequest sends a prompt to the agent
type PromptRequest struct {
	SessionID string          `json:"sessionId"`
	Text      string          `json:"text"`
	Images    []ImageResource `json:"images,omitempty"`
	Files     []FileResource  `json:"files,omitempty"`
}

// ImageResource represents an image attachment
type ImageResource struct {
	URI      string `json:"uri"`
	MimeType string `json:"mimeType,omitempty"`
	Data     string `json:"data,omitempty"` // Base64 encoded
}

// FileResource represents a file attachment
type FileResource struct {
	URI     string `json:"uri"`
	Content string `json:"content,omitempty"`
}

// PromptResponse is the response to a prompt (for non-streaming mode)
type PromptResponse struct {
	SessionID string `json:"sessionId"`
	Response  string `json:"response"`
}

// CancelRequest cancels an ongoing operation
type CancelRequest struct {
	SessionID string `json:"sessionId"`
}

// SetSessionModelRequest changes the model for a session
type SetSessionModelRequest struct {
	SessionID string       `json:"sessionId"`
	Model     *ModelConfig `json:"model"`
}

// SetSessionModeRequest changes the mode for a session
type SetSessionModeRequest struct {
	SessionID string `json:"sessionId"`
	ModeID    string `json:"modeId"`
}

// Notification types for streaming updates

// SessionUpdate is a notification for session updates
type SessionUpdate struct {
	SessionID string         `json:"sessionId"`
	Type      string         `json:"type"` // "text", "tool", "reasoning", "done"
	Delta     *TextDelta     `json:"delta,omitempty"`
	Tool      *ToolUpdate    `json:"tool,omitempty"`
	Reasoning *ReasoningDelta `json:"reasoning,omitempty"`
}

// TextDelta represents a text chunk
type TextDelta struct {
	Content string `json:"content"`
}

// ToolUpdate represents a tool execution update
type ToolUpdate struct {
	ID        string          `json:"id"`
	Name      string          `json:"name"`
	Kind      ToolKind        `json:"kind"`
	Status    string          `json:"status"` // "pending", "running", "completed", "error"
	Input     json.RawMessage `json:"input,omitempty"`
	Output    string          `json:"output,omitempty"`
	Error     string          `json:"error,omitempty"`
	StartTime *time.Time      `json:"startTime,omitempty"`
	EndTime   *time.Time      `json:"endTime,omitempty"`
}

// ReasoningDelta represents a reasoning/thought chunk
type ReasoningDelta struct {
	Content string `json:"content"`
}

// PermissionRequest asks the user for permission
type PermissionRequest struct {
	SessionID   string   `json:"sessionId"`
	RequestID   string   `json:"requestId"`
	Operation   string   `json:"operation"`
	Description string   `json:"description"`
	Options     []string `json:"options"` // e.g., ["Allow once", "Always allow", "Reject"]
}

// PermissionResponse is the user's permission response
type PermissionResponse struct {
	RequestID string `json:"requestId"`
	Selected  string `json:"selected"` // The selected option
}

// JSON-RPC types

// JSONRPCRequest is a JSON-RPC request
type JSONRPCRequest struct {
	JSONRPC string          `json:"jsonrpc"`
	ID      interface{}     `json:"id,omitempty"`
	Method  string          `json:"method"`
	Params  json.RawMessage `json:"params,omitempty"`
}

// JSONRPCResponse is a JSON-RPC response
type JSONRPCResponse struct {
	JSONRPC string           `json:"jsonrpc"`
	ID      interface{}      `json:"id,omitempty"`
	Result  json.RawMessage  `json:"result,omitempty"`
	Error   *JSONRPCError    `json:"error,omitempty"`
}

// JSONRPCError is a JSON-RPC error
type JSONRPCError struct {
	Code    int             `json:"code"`
	Message string          `json:"message"`
	Data    json.RawMessage `json:"data,omitempty"`
}

// JSONRPCNotification is a JSON-RPC notification (no ID)
type JSONRPCNotification struct {
	JSONRPC string          `json:"jsonrpc"`
	Method  string          `json:"method"`
	Params  json.RawMessage `json:"params,omitempty"`
}

// Error codes
const (
	ErrorCodeParse          = -32700
	ErrorCodeInvalidRequest = -32600
	ErrorCodeMethodNotFound = -32601
	ErrorCodeInvalidParams  = -32602
	ErrorCodeInternal       = -32603
	ErrorCodeServerError    = -32000
	ErrorCodeSessionNotFound = -32001
	ErrorCodeOperationCanceled = -32002
)

// AgentContext provides context for agent operations
type AgentContext struct {
	Context   context.Context
	SessionID string
	Model     *ModelConfig
	ModeID    string
	CWD       string
}
