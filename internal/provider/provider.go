// Package provider defines AI provider interfaces and implementations
package provider

import (
	"context"
	"io"

	"github.com/anthropics/opencode/pkg/types"
)

// Provider defines the interface for AI providers
type Provider interface {
	// ID returns the provider identifier
	ID() string

	// Name returns the provider display name
	Name() string

	// Authenticate performs authentication
	Authenticate(ctx context.Context) error

	// IsAuthenticated checks if authenticated
	IsAuthenticated() bool

	// ListModels returns available models
	ListModels(ctx context.Context) ([]*types.Model, error)

	// GetModel returns a specific model by ID
	GetModel(ctx context.Context, modelID string) (*types.Model, error)

	// Chat sends a chat request and returns a response
	Chat(ctx context.Context, req *ChatRequest) (*ChatResponse, error)

	// ChatStream sends a chat request and returns a streaming response
	ChatStream(ctx context.Context, req *ChatRequest) (ChatStream, error)
}

// MessageRole defines the role of a message sender
type MessageRole string

const (
	RoleSystem    MessageRole = "system"
	RoleUser      MessageRole = "user"
	RoleAssistant MessageRole = "assistant"
	RoleTool      MessageRole = "tool"
)

// ContentPart represents a part of message content
type ContentPart struct {
	Type       string                 `json:"type"` // text, image, tool_call, tool_result
	Text       string                 `json:"text,omitempty"`
	ImageURL   string                 `json:"image_url,omitempty"`
	ToolCallID string                 `json:"tool_call_id,omitempty"`
	ToolName   string                 `json:"tool_name,omitempty"`
	ToolInput  map[string]interface{} `json:"tool_input,omitempty"`
	ToolResult string                 `json:"tool_result,omitempty"`
}

// ChatMessage represents a message in the chat
type ChatMessage struct {
	Role    MessageRole   `json:"role"`
	Content []ContentPart `json:"content"`
}

// NewTextMessage creates a simple text message
func NewTextMessage(role MessageRole, text string) ChatMessage {
	return ChatMessage{
		Role: role,
		Content: []ContentPart{
			{Type: "text", Text: text},
		},
	}
}

// ToolDefinition defines a tool for the model to use
type ToolDefinition struct {
	Name        string                 `json:"name"`
	Description string                 `json:"description"`
	InputSchema map[string]interface{} `json:"input_schema"`
}

// ChatRequest represents a chat completion request
type ChatRequest struct {
	Model       string           `json:"model"`
	Messages    []ChatMessage    `json:"messages"`
	Tools       []ToolDefinition `json:"tools,omitempty"`
	Temperature *float64         `json:"temperature,omitempty"`
	TopP        *float64         `json:"top_p,omitempty"`
	MaxTokens   *int             `json:"max_tokens,omitempty"`
	Stop        []string         `json:"stop,omitempty"`
	Stream      bool             `json:"stream,omitempty"`

	// Provider-specific options
	Options map[string]interface{} `json:"options,omitempty"`
}

// ToolCall represents a tool call from the model
type ToolCall struct {
	ID    string                 `json:"id"`
	Name  string                 `json:"name"`
	Input map[string]interface{} `json:"input"`
}

// ChatResponse represents a chat completion response
type ChatResponse struct {
	ID           string      `json:"id"`
	Model        string      `json:"model"`
	Content      string      `json:"content"`
	ToolCalls    []ToolCall  `json:"tool_calls,omitempty"`
	FinishReason string      `json:"finish_reason"`
	Usage        *TokenUsage `json:"usage,omitempty"`
}

// TokenUsage contains token usage information
type TokenUsage struct {
	InputTokens      int `json:"input_tokens"`
	OutputTokens     int `json:"output_tokens"`
	TotalTokens      int `json:"total_tokens"`
	CacheReadTokens  int `json:"cache_read_tokens,omitempty"`
	CacheWriteTokens int `json:"cache_write_tokens,omitempty"`
}

// ChatStream represents a streaming chat response
type ChatStream interface {
	io.Closer

	// Recv receives the next chunk, returns io.EOF when done
	Recv() (*ChatStreamChunk, error)
}

// ChatStreamChunk represents a chunk in streaming response
type ChatStreamChunk struct {
	ID           string    `json:"id"`
	Delta        string    `json:"delta,omitempty"`
	ToolCall     *ToolCall `json:"tool_call,omitempty"`
	FinishReason string    `json:"finish_reason,omitempty"`
	Usage        *TokenUsage `json:"usage,omitempty"`
}

// StreamEvent represents an event type in SSE stream
type StreamEvent string

const (
	StreamEventMessageStart      StreamEvent = "message_start"
	StreamEventContentBlockStart StreamEvent = "content_block_start"
	StreamEventContentBlockDelta StreamEvent = "content_block_delta"
	StreamEventContentBlockStop  StreamEvent = "content_block_stop"
	StreamEventMessageDelta      StreamEvent = "message_delta"
	StreamEventMessageStop       StreamEvent = "message_stop"
	StreamEventError             StreamEvent = "error"
)
