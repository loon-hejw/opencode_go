// Package provider provides AI provider implementations
package provider

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"

	"github.com/anthropics/opencode/pkg/types"
)

// Default Anthropic API endpoint
const DefaultAnthropicEndpoint = "https://api.anthropic.com"

// AnthropicProvider implements the Anthropic API
type AnthropicProvider struct {
	apiKey       string
	endpoint     string
	httpClient   *http.Client
	models       []*types.Model
}

// AnthropicOptions contains options for creating an Anthropic provider
type AnthropicOptions struct {
	APIKey   string
	Endpoint string
}

// NewAnthropicProvider creates a new Anthropic provider
func NewAnthropicProvider(opts AnthropicOptions) *AnthropicProvider {
	endpoint := opts.Endpoint
	if endpoint == "" {
		endpoint = DefaultAnthropicEndpoint
	}
	// Remove trailing slash
	endpoint = strings.TrimRight(endpoint, "/")

	return &AnthropicProvider{
		apiKey:   opts.APIKey,
		endpoint: endpoint,
		httpClient: &http.Client{
			Timeout: 5 * time.Minute,
		},
		models: defaultAnthropicModels(),
	}
}

func defaultAnthropicModels() []*types.Model {
	return []*types.Model{
		{
			ID:         "claude-3-5-sonnet-20241022",
			ProviderID: "anthropic",
			Name:       "Claude 3.5 Sonnet",
			Family:     "claude",
			Capabilities: types.Capabilities{
				ToolCall:    true,
				Temperature: true,
				Reasoning:   true,
				Input:       types.Modalities{Text: true, Image: true},
				Output:      types.Modalities{Text: true},
			},
			Limit: types.LimitInfo{Context: 200000, Output: 8192},
			Cost:  types.CostInfo{Input: 3.0, Output: 15.0},
			Status: types.ModelStatusActive,
		},
		{
			ID:         "claude-3-opus-20240229",
			ProviderID: "anthropic",
			Name:       "Claude 3 Opus",
			Family:     "claude",
			Capabilities: types.Capabilities{
				ToolCall:    true,
				Temperature: true,
				Reasoning:   true,
				Input:       types.Modalities{Text: true, Image: true},
				Output:      types.Modalities{Text: true},
			},
			Limit: types.LimitInfo{Context: 200000, Output: 16384},
			Cost:  types.CostInfo{Input: 15.0, Output: 75.0},
			Status: types.ModelStatusActive,
		},
		{
			ID:         "claude-3-5-haiku-20241022",
			ProviderID: "anthropic",
			Name:       "Claude 3.5 Haiku",
			Family:     "claude",
			Capabilities: types.Capabilities{
				ToolCall:    true,
				Temperature: true,
				Input:       types.Modalities{Text: true, Image: true},
				Output:      types.Modalities{Text: true},
			},
			Limit: types.LimitInfo{Context: 200000, Output: 8192},
			Cost:  types.CostInfo{Input: 0.8, Output: 4.0},
			Status: types.ModelStatusActive,
		},
	}
}

// ID returns the provider identifier
func (p *AnthropicProvider) ID() string {
	return "anthropic"
}

// Name returns the provider display name
func (p *AnthropicProvider) Name() string {
	return "Anthropic"
}

// Authenticate performs authentication
func (p *AnthropicProvider) Authenticate(ctx context.Context) error {
	if p.apiKey == "" {
		return fmt.Errorf("API key not set")
	}
	return nil
}

// IsAuthenticated checks if authenticated
func (p *AnthropicProvider) IsAuthenticated() bool {
	return p.apiKey != ""
}

// ListModels returns available models
func (p *AnthropicProvider) ListModels(ctx context.Context) ([]*types.Model, error) {
	return p.models, nil
}

// GetModel returns a specific model by ID
func (p *AnthropicProvider) GetModel(ctx context.Context, modelID string) (*types.Model, error) {
	for _, m := range p.models {
		if m.ID == modelID {
			return m, nil
		}
	}
	return nil, fmt.Errorf("model not found: %s", modelID)
}

// anthropicRequest represents an Anthropic API request
type anthropicRequest struct {
	Model       string               `json:"model"`
	Messages    []anthropicMessage   `json:"messages"`
	System      string               `json:"system,omitempty"`
	MaxTokens   int                  `json:"max_tokens"`
	Temperature *float64             `json:"temperature,omitempty"`
	TopP        *float64             `json:"top_p,omitempty"`
	Stop        []string             `json:"stop_sequences,omitempty"`
	Stream      bool                 `json:"stream,omitempty"`
	Tools       []anthropicTool      `json:"tools,omitempty"`
}

type anthropicMessage struct {
	Role    string                 `json:"role"`
	Content []anthropicContentPart `json:"content"`
}

type anthropicContentPart struct {
	Type        string                 `json:"type"`
	Text        string                 `json:"text,omitempty"`
	ID          string                 `json:"id,omitempty"`
	Name        string                 `json:"name,omitempty"`
	Input       map[string]interface{} `json:"input,omitempty"`
	ToolUseID   string                 `json:"tool_use_id,omitempty"`
	Content     string                 `json:"content,omitempty"`
	Source      *anthropicImageSource  `json:"source,omitempty"`
}

type anthropicImageSource struct {
	Type      string `json:"type"`
	MediaType string `json:"media_type"`
	Data      string `json:"data"`
}

type anthropicTool struct {
	Name        string                 `json:"name"`
	Description string                 `json:"description"`
	InputSchema map[string]interface{} `json:"input_schema"`
}

// anthropicResponse represents an Anthropic API response
type anthropicResponse struct {
	ID           string                 `json:"id"`
	Type         string                 `json:"type"`
	Role         string                 `json:"role"`
	Content      []anthropicContentPart `json:"content"`
	Model        string                 `json:"model"`
	StopReason   string                 `json:"stop_reason"`
	StopSequence string                 `json:"stop_sequence,omitempty"`
	Usage        *anthropicUsage        `json:"usage"`
}

type anthropicUsage struct {
	InputTokens       int `json:"input_tokens"`
	OutputTokens      int `json:"output_tokens"`
	CacheReadTokens   int `json:"cache_read_input_tokens,omitempty"`
	CacheCreateTokens int `json:"cache_creation_input_tokens,omitempty"`
}

// Chat sends a chat request and returns a response
func (p *AnthropicProvider) Chat(ctx context.Context, req *ChatRequest) (*ChatResponse, error) {
	// Convert to Anthropic format
	anthropicReq := p.convertRequest(req)
	anthropicReq.Stream = false

	// Make request
	body, _ := json.Marshal(anthropicReq)
	httpReq, err := http.NewRequestWithContext(ctx, "POST", p.endpoint+"/v1/messages", bytes.NewReader(body))
	if err != nil {
		return nil, err
	}

	p.setHeaders(httpReq)

	resp, err := p.httpClient.Do(httpReq)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		respBody, _ := io.ReadAll(resp.Body)
		return nil, fmt.Errorf("anthropic API error: %s - %s", resp.Status, string(respBody))
	}

	var anthropicResp anthropicResponse
	if err := json.NewDecoder(resp.Body).Decode(&anthropicResp); err != nil {
		return nil, err
	}

	return p.convertResponse(&anthropicResp), nil
}

// ChatStream sends a chat request and returns a streaming response
func (p *AnthropicProvider) ChatStream(ctx context.Context, req *ChatRequest) (ChatStream, error) {
	// Convert to Anthropic format
	anthropicReq := p.convertRequest(req)
	anthropicReq.Stream = true

	// Make request
	body, _ := json.Marshal(anthropicReq)
	httpReq, err := http.NewRequestWithContext(ctx, "POST", p.endpoint+"/v1/messages", bytes.NewReader(body))
	if err != nil {
		return nil, err
	}

	p.setHeaders(httpReq)

	resp, err := p.httpClient.Do(httpReq)
	if err != nil {
		return nil, err
	}

	if resp.StatusCode != http.StatusOK {
		defer resp.Body.Close()
		respBody, _ := io.ReadAll(resp.Body)
		return nil, fmt.Errorf("anthropic API error: %s - %s", resp.Status, string(respBody))
	}

	return &anthropicStream{
		reader: bufio.NewReader(resp.Body),
		body:   resp.Body,
	}, nil
}

func (p *AnthropicProvider) setHeaders(req *http.Request) {
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("x-api-key", p.apiKey)
	req.Header.Set("anthropic-version", "2023-06-01")
}

func (p *AnthropicProvider) convertRequest(req *ChatRequest) *anthropicRequest {
	// Extract system message
	var system string
	var messages []anthropicMessage

	for _, msg := range req.Messages {
		if msg.Role == RoleSystem {
			// Collect system content
			for _, part := range msg.Content {
				if part.Type == "text" {
					system += part.Text
				}
			}
			continue
		}

		role := string(msg.Role)
		if role == string(RoleTool) {
			role = "user" // Tool results go as user messages
		}

		var content []anthropicContentPart
		for _, part := range msg.Content {
			switch part.Type {
			case "text":
				content = append(content, anthropicContentPart{
					Type: "text",
					Text: part.Text,
				})
			case "image":
				// Convert to Anthropic image format if needed
				content = append(content, anthropicContentPart{
					Type: "image",
					Source: &anthropicImageSource{
						Type:      "base64",
						MediaType: "image/jpeg",
						Data:      part.ImageURL,
					},
				})
			case "tool_result":
				content = append(content, anthropicContentPart{
					Type:      "tool_result",
					ToolUseID: part.ToolCallID,
					Content:   part.ToolResult,
				})
			}
		}

		messages = append(messages, anthropicMessage{
			Role:    role,
			Content: content,
		})
	}

	// Convert tools
	var tools []anthropicTool
	for _, t := range req.Tools {
		tools = append(tools, anthropicTool{
			Name:        t.Name,
			Description: t.Description,
			InputSchema: t.InputSchema,
		})
	}

	maxTokens := 8192
	if req.MaxTokens != nil {
		maxTokens = *req.MaxTokens
	}

	return &anthropicRequest{
		Model:       req.Model,
		System:      system,
		Messages:    messages,
		MaxTokens:   maxTokens,
		Temperature: req.Temperature,
		TopP:        req.TopP,
		Stop:        req.Stop,
		Tools:       tools,
	}
}

func (p *AnthropicProvider) convertResponse(resp *anthropicResponse) *ChatResponse {
	var content string
	var toolCalls []ToolCall

	for _, part := range resp.Content {
		switch part.Type {
		case "text":
			content += part.Text
		case "tool_use":
			toolCalls = append(toolCalls, ToolCall{
				ID:    part.ID,
				Name:  part.Name,
				Input: part.Input,
			})
		}
	}

	finishReason := resp.StopReason
	if finishReason == "end_turn" {
		finishReason = "stop"
	}

	var usage *TokenUsage
	if resp.Usage != nil {
		usage = &TokenUsage{
			InputTokens:     resp.Usage.InputTokens,
			OutputTokens:    resp.Usage.OutputTokens,
			TotalTokens:     resp.Usage.InputTokens + resp.Usage.OutputTokens,
			CacheReadTokens: resp.Usage.CacheReadTokens,
		}
	}

	return &ChatResponse{
		ID:           resp.ID,
		Model:        resp.Model,
		Content:      content,
		ToolCalls:    toolCalls,
		FinishReason: finishReason,
		Usage:        usage,
	}
}

// anthropicStream implements ChatStream for Anthropic
type anthropicStream struct {
	reader *bufio.Reader
	body   io.ReadCloser

	// Accumulated state
	currentToolCall *ToolCall
	usage           *TokenUsage
}

func (s *anthropicStream) Close() error {
	return s.body.Close()
}

func (s *anthropicStream) Recv() (*ChatStreamChunk, error) {
	for {
		line, err := s.reader.ReadString('\n')
		if err != nil {
			if err == io.EOF {
				return nil, io.EOF
			}
			return nil, err
		}

		line = strings.TrimSpace(line)
		if line == "" || line == "event: ping" {
			continue
		}

		// Parse SSE event
		if strings.HasPrefix(line, "event: ") {
			// Read event type, then data
			eventType := strings.TrimPrefix(line, "event: ")

			dataLine, err := s.reader.ReadString('\n')
			if err != nil {
				return nil, err
			}
			dataLine = strings.TrimSpace(dataLine)
			if !strings.HasPrefix(dataLine, "data: ") {
				continue
			}
			data := strings.TrimPrefix(dataLine, "data: ")

			chunk, err := s.parseEvent(eventType, data)
			if err != nil {
				continue
			}
			if chunk != nil {
				return chunk, nil
			}
		}
	}
}

func (s *anthropicStream) parseEvent(eventType, data string) (*ChatStreamChunk, error) {
	switch eventType {
	case "content_block_start":
		var event struct {
			Index        int `json:"index"`
			ContentBlock struct {
				Type  string `json:"type"`
				ID    string `json:"id,omitempty"`
				Name  string `json:"name,omitempty"`
			} `json:"content_block"`
		}
		if err := json.Unmarshal([]byte(data), &event); err != nil {
			return nil, err
		}
		if event.ContentBlock.Type == "tool_use" {
			s.currentToolCall = &ToolCall{
				ID:    event.ContentBlock.ID,
				Name:  event.ContentBlock.Name,
				Input: make(map[string]interface{}),
			}
		}
		return nil, nil

	case "content_block_delta":
		var event struct {
			Index int `json:"index"`
			Delta struct {
				Type        string `json:"type"`
				Text        string `json:"text,omitempty"`
				PartialJSON string `json:"partial_json,omitempty"`
			} `json:"delta"`
		}
		if err := json.Unmarshal([]byte(data), &event); err != nil {
			return nil, err
		}

		if event.Delta.Type == "text_delta" {
			return &ChatStreamChunk{
				Delta: event.Delta.Text,
			}, nil
		}
		// For tool_use, we accumulate partial JSON
		return nil, nil

	case "content_block_stop":
		if s.currentToolCall != nil {
			tc := s.currentToolCall
			s.currentToolCall = nil
			return &ChatStreamChunk{
				ToolCall: tc,
			}, nil
		}
		return nil, nil

	case "message_delta":
		var event struct {
			Delta struct {
				StopReason string `json:"stop_reason"`
			} `json:"delta"`
			Usage *anthropicUsage `json:"usage,omitempty"`
		}
		if err := json.Unmarshal([]byte(data), &event); err != nil {
			return nil, err
		}

		chunk := &ChatStreamChunk{
			FinishReason: event.Delta.StopReason,
		}
		if event.Usage != nil {
			chunk.Usage = &TokenUsage{
				InputTokens:  event.Usage.InputTokens,
				OutputTokens: event.Usage.OutputTokens,
				TotalTokens:  event.Usage.InputTokens + event.Usage.OutputTokens,
			}
		}
		return chunk, nil

	case "message_stop":
		return nil, io.EOF
	}

	return nil, nil
}
