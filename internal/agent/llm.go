// Package agent provides LLM streaming functionality
package agent

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"

	"github.com/anthropics/opencode/pkg/types"
)

// LLMClient handles LLM API interactions
type LLMClient struct {
	httpClient *http.Client
	apiKey     string
	baseURL    string
	providerID string
}

// LLMClientOptions contains options for creating an LLM client
type LLMClientOptions struct {
	APIKey     string
	BaseURL    string
	ProviderID string
}

// NewLLMClient creates a new LLM client
func NewLLMClient(opts LLMClientOptions) *LLMClient {
	return &LLMClient{
		httpClient: &http.Client{},
		apiKey:     opts.APIKey,
		baseURL:    opts.BaseURL,
		providerID: opts.ProviderID,
	}
}

// StreamRequest contains parameters for a streaming request
type StreamRequest struct {
	Model       string                 `json:"model"`
	Messages    []ModelMessage         `json:"messages"`
	System      string                 `json:"system,omitempty"`
	MaxTokens   int                    `json:"max_tokens,omitempty"`
	Temperature *float64               `json:"temperature,omitempty"`
	TopP        *float64               `json:"top_p,omitempty"`
	Stream      bool                   `json:"stream"`
	Tools       []ToolDefinition       `json:"tools,omitempty"`
	ToolChoice  interface{}            `json:"tool_choice,omitempty"`
	Options     map[string]interface{} `json:"-"`
}

// ToolDefinition defines a tool for the model
type ToolDefinition struct {
	Type     string       `json:"type"` // function
	Function FunctionDef  `json:"function"`
}

// FunctionDef defines a function tool
type FunctionDef struct {
	Name        string                 `json:"name"`
	Description string                 `json:"description,omitempty"`
	Parameters  map[string]interface{} `json:"parameters,omitempty"`
}

// StreamResponse represents a streaming response chunk
type StreamResponse struct {
	ID      string          `json:"id,omitempty"`
	Object  string          `json:"object,omitempty"`
	Created int64           `json:"created,omitempty"`
	Model   string          `json:"model,omitempty"`
	Choices []StreamChoice  `json:"choices,omitempty"`
	Usage   *StreamUsage    `json:"usage,omitempty"`

	// Anthropic-specific
	Type         string           `json:"type,omitempty"`
	Index        int              `json:"index,omitempty"`
	ContentBlock *ContentBlock    `json:"content_block,omitempty"`
	Delta        *StreamDelta     `json:"delta,omitempty"`
	Message      *AnthropicMessage `json:"message,omitempty"`
}

// StreamChoice represents a choice in streaming response
type StreamChoice struct {
	Index        int          `json:"index"`
	Delta        StreamDelta  `json:"delta"`
	FinishReason string       `json:"finish_reason,omitempty"`
}

// StreamDelta represents delta content in streaming
type StreamDelta struct {
	Role         string     `json:"role,omitempty"`
	Content      string     `json:"content,omitempty"`
	ToolCalls    []ToolCall `json:"tool_calls,omitempty"`
	Type         string     `json:"type,omitempty"`
	Text         string     `json:"text,omitempty"`
	StopReason   string     `json:"stop_reason,omitempty"`
	StopSequence string     `json:"stop_sequence,omitempty"`

	// For tool call deltas
	PartialJSON string `json:"partial_json,omitempty"`
}

// ContentBlock represents a content block in Anthropic responses
type ContentBlock struct {
	Type  string `json:"type"`
	Text  string `json:"text,omitempty"`
	ID    string `json:"id,omitempty"`
	Name  string `json:"name,omitempty"`
	Input interface{} `json:"input,omitempty"`
}

// AnthropicMessage represents an Anthropic message response
type AnthropicMessage struct {
	ID           string   `json:"id"`
	Type         string   `json:"type"`
	Role         string   `json:"role"`
	Model        string   `json:"model"`
	StopReason   string   `json:"stop_reason,omitempty"`
	StopSequence string   `json:"stop_sequence,omitempty"`
	Usage        *StreamUsage `json:"usage,omitempty"`
}

// StreamUsage contains token usage information
type StreamUsage struct {
	PromptTokens     int `json:"prompt_tokens,omitempty"`
	CompletionTokens int `json:"completion_tokens,omitempty"`
	TotalTokens      int `json:"total_tokens,omitempty"`

	// Anthropic-specific
	InputTokens  int `json:"input_tokens,omitempty"`
	OutputTokens int `json:"output_tokens,omitempty"`
	CacheReadInputTokens int `json:"cache_read_input_tokens,omitempty"`
	CacheCreationInputTokens int `json:"cache_creation_input_tokens,omitempty"`
}

// Stream performs a streaming request to the LLM
func (c *LLMClient) Stream(ctx context.Context, req *StreamRequest) (<-chan StreamEvent, error) {
	req.Stream = true

	// Build request body
	body, err := json.Marshal(req)
	if err != nil {
		return nil, fmt.Errorf("llm: marshal request failed: %w", err)
	}

	// Create HTTP request
	httpReq, err := http.NewRequestWithContext(ctx, "POST", c.baseURL, bytes.NewReader(body))
	if err != nil {
		return nil, fmt.Errorf("llm: create request failed: %w", err)
	}

	// Set headers based on provider
	c.setHeaders(httpReq)

	// Execute request
	resp, err := c.httpClient.Do(httpReq)
	if err != nil {
		return nil, fmt.Errorf("llm: request failed: %w", err)
	}

	if resp.StatusCode != http.StatusOK {
		body, _ := io.ReadAll(resp.Body)
		resp.Body.Close()
		return nil, fmt.Errorf("llm: request failed with status %d: %s", resp.StatusCode, string(body))
	}

	// Create event channel
	events := make(chan StreamEvent, 100)

	// Start streaming goroutine
	go c.processStream(ctx, resp.Body, events)

	return events, nil
}

// setHeaders sets the appropriate headers for the provider
func (c *LLMClient) setHeaders(req *http.Request) {
	req.Header.Set("Content-Type", "application/json")

	switch c.providerID {
	case "anthropic":
		req.Header.Set("x-api-key", c.apiKey)
		req.Header.Set("anthropic-version", "2023-06-01")
		req.Header.Set("anthropic-beta", "prompt-caching-2024-07-31,pdfs-2024-09-25,interleaved-thinking-2025-05-14")
	case "openai":
		req.Header.Set("Authorization", "Bearer "+c.apiKey)
	default:
		req.Header.Set("Authorization", "Bearer "+c.apiKey)
	}
}

// processStream processes the streaming response
func (c *LLMClient) processStream(ctx context.Context, body io.ReadCloser, events chan<- StreamEvent) {
	defer body.Close()
	defer close(events)

	reader := bufio.NewReader(body)

	// Track current tool call for deltas
	currentToolCall := &ToolCall{}
	toolCallArgs := strings.Builder{}

	for {
		select {
		case <-ctx.Done():
			events <- StreamEvent{Type: EventError, Error: ctx.Err().Error()}
			return
		default:
		}

		line, err := reader.ReadString('\n')
		if err != nil {
			if err != io.EOF {
				events <- StreamEvent{Type: EventError, Error: err.Error()}
			}
			events <- StreamEvent{Type: EventDone}
			return
		}

		line = strings.TrimSpace(line)

		// Skip empty lines
		if line == "" {
			continue
		}

		// Parse SSE data
		if !strings.HasPrefix(line, "data: ") {
			continue
		}

		data := strings.TrimPrefix(line, "data: ")

		// Check for stream end
		if data == "[DONE]" {
			events <- StreamEvent{Type: EventDone}
			return
		}

		// Parse JSON
		var resp StreamResponse
		if err := json.Unmarshal([]byte(data), &resp); err != nil {
			continue // Skip malformed data
		}

		// Process based on provider
		switch c.providerID {
		case "anthropic":
			c.processAnthropicEvent(&resp, events, currentToolCall, &toolCallArgs)
		default:
			c.processOpenAIEvent(&resp, events, currentToolCall, &toolCallArgs)
		}
	}
}

// processAnthropicEvent processes Anthropic-specific streaming events
func (c *LLMClient) processAnthropicEvent(resp *StreamResponse, events chan<- StreamEvent, currentToolCall *ToolCall, toolCallArgs *strings.Builder) {
	switch resp.Type {
	case "message_start":
		if resp.Message != nil && resp.Message.Usage != nil {
			events <- StreamEvent{
				Type: EventUsage,
				Usage: &UsageInfo{
					InputTokens: resp.Message.Usage.InputTokens,
					CacheReadTokens: resp.Message.Usage.CacheReadInputTokens,
					CacheWriteTokens: resp.Message.Usage.CacheCreationInputTokens,
				},
			}
		}

	case "content_block_start":
		if resp.ContentBlock != nil {
			switch resp.ContentBlock.Type {
			case "text":
				// Text block starting
			case "tool_use":
				currentToolCall.ID = resp.ContentBlock.ID
				currentToolCall.Type = "function"
				currentToolCall.Function.Name = resp.ContentBlock.Name
				toolCallArgs.Reset()
				events <- StreamEvent{
					Type:     EventToolCallStart,
					ToolCall: currentToolCall,
				}
			case "thinking":
				// Reasoning block starting
			}
		}

	case "content_block_delta":
		if resp.Delta != nil {
			switch resp.Delta.Type {
			case "text_delta":
				events <- StreamEvent{
					Type:  EventTextDelta,
					Delta: resp.Delta.Text,
				}
			case "input_json_delta":
				toolCallArgs.WriteString(resp.Delta.PartialJSON)
				events <- StreamEvent{
					Type:  EventToolCallDelta,
					Delta: resp.Delta.PartialJSON,
				}
			case "thinking_delta":
				events <- StreamEvent{
					Type:  EventReasoningDelta,
					Delta: resp.Delta.Text,
				}
			}
		}

	case "content_block_stop":
		if currentToolCall.ID != "" {
			currentToolCall.Function.Arguments = toolCallArgs.String()
			events <- StreamEvent{
				Type:     EventToolCallEnd,
				ToolCall: currentToolCall,
			}
			// Reset for next tool call
			*currentToolCall = ToolCall{}
			toolCallArgs.Reset()
		}

	case "message_delta":
		if resp.Delta != nil {
			if resp.Delta.StopReason != "" {
				events <- StreamEvent{
					Type: EventDone,
					Metadata: map[string]interface{}{
						"finish_reason": resp.Delta.StopReason,
					},
				}
			}
		}
		if resp.Usage != nil {
			events <- StreamEvent{
				Type: EventUsage,
				Usage: &UsageInfo{
					OutputTokens: resp.Usage.OutputTokens,
				},
			}
		}

	case "message_stop":
		events <- StreamEvent{Type: EventDone}

	case "error":
		events <- StreamEvent{
			Type:  EventError,
			Error: fmt.Sprintf("Anthropic error"),
		}
	}
}

// processOpenAIEvent processes OpenAI-specific streaming events
func (c *LLMClient) processOpenAIEvent(resp *StreamResponse, events chan<- StreamEvent, currentToolCall *ToolCall, toolCallArgs *strings.Builder) {
	for _, choice := range resp.Choices {
		// Check finish reason
		if choice.FinishReason != "" {
			events <- StreamEvent{
				Type: EventDone,
				Metadata: map[string]interface{}{
					"finish_reason": choice.FinishReason,
				},
			}
			continue
		}

		delta := choice.Delta

		// Handle content
		if delta.Content != "" {
			events <- StreamEvent{
				Type:  EventTextDelta,
				Delta: delta.Content,
			}
		}

		// Handle tool calls
		for _, tc := range delta.ToolCalls {
			if tc.ID != "" {
				// New tool call starting
				*currentToolCall = ToolCall{
					ID:   tc.ID,
					Type: tc.Type,
				}
				toolCallArgs.Reset()
				events <- StreamEvent{
					Type:     EventToolCallStart,
					ToolCall: currentToolCall,
				}
			}

			if tc.Function.Name != "" {
				currentToolCall.Function.Name = tc.Function.Name
			}

			if tc.Function.Arguments != "" {
				toolCallArgs.WriteString(tc.Function.Arguments)
				events <- StreamEvent{
					Type:  EventToolCallDelta,
					Delta: tc.Function.Arguments,
				}
			}
		}
	}

	// Handle usage
	if resp.Usage != nil {
		events <- StreamEvent{
			Type: EventUsage,
			Usage: &UsageInfo{
				InputTokens:  resp.Usage.PromptTokens,
				OutputTokens: resp.Usage.CompletionTokens,
				TotalTokens:  resp.Usage.TotalTokens,
			},
		}
	}
}

// BuildToolDefinitions converts tool registry to API format
func BuildToolDefinitions(tools map[string]*types.Tool, providerID string) []ToolDefinition {
	var defs []ToolDefinition

	for _, tool := range tools {
		def := ToolDefinition{
			Type: "function",
			Function: FunctionDef{
				Name:        tool.Name,
				Description: tool.Description,
				Parameters:  tool.InputSchema,
			},
		}
		defs = append(defs, def)
	}

	return defs
}

// BuildSystemPrompt builds the system prompt for an agent
func BuildSystemPrompt(agent *Info, sessionContext map[string]interface{}) string {
	var parts []string

	// Base system prompt
	basePrompt := `You are an AI coding assistant. You help users with software engineering tasks including:
- Writing and reviewing code
- Debugging and fixing issues
- Explaining code and concepts
- Refactoring and optimization
- Testing and documentation

You have access to tools that allow you to read files, write files, execute commands, and search code.
Always use tools to verify information before making changes.`

	parts = append(parts, basePrompt)

	// Agent-specific prompt
	if agent.Prompt != "" {
		parts = append(parts, agent.Prompt)
	}

	// Session context
	if dir, ok := sessionContext["directory"].(string); ok {
		parts = append(parts, fmt.Sprintf("\nCurrent working directory: %s", dir))
	}

	return strings.Join(parts, "\n\n")
}
