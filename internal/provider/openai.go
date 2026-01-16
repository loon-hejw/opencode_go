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

// Default OpenAI API endpoint
const DefaultOpenAIEndpoint = "https://api.openai.com"

// OpenAIProvider implements the OpenAI API
type OpenAIProvider struct {
	apiKey     string
	endpoint   string
	orgID      string
	httpClient *http.Client
	models     []*types.Model
}

// OpenAIOptions contains options for creating an OpenAI provider
type OpenAIOptions struct {
	APIKey   string
	Endpoint string
	OrgID    string
}

// NewOpenAIProvider creates a new OpenAI provider
func NewOpenAIProvider(opts OpenAIOptions) *OpenAIProvider {
	endpoint := opts.Endpoint
	if endpoint == "" {
		endpoint = DefaultOpenAIEndpoint
	}
	// Remove trailing slash
	endpoint = strings.TrimRight(endpoint, "/")

	return &OpenAIProvider{
		apiKey:   opts.APIKey,
		endpoint: endpoint,
		orgID:    opts.OrgID,
		httpClient: &http.Client{
			Timeout: 5 * time.Minute,
		},
		models: defaultOpenAIModels(),
	}
}

func defaultOpenAIModels() []*types.Model {
	return []*types.Model{
		{
			ID:         "gpt-4o",
			ProviderID: "openai",
			Name:       "GPT-4o",
			Family:     "gpt",
			Capabilities: types.Capabilities{
				ToolCall:    true,
				Temperature: true,
				Input:       types.Modalities{Text: true, Image: true},
				Output:      types.Modalities{Text: true},
			},
			Limit:  types.LimitInfo{Context: 128000, Output: 16384},
			Cost:   types.CostInfo{Input: 2.5, Output: 10.0},
			Status: types.ModelStatusActive,
		},
		{
			ID:         "gpt-4o-mini",
			ProviderID: "openai",
			Name:       "GPT-4o Mini",
			Family:     "gpt",
			Capabilities: types.Capabilities{
				ToolCall:    true,
				Temperature: true,
				Input:       types.Modalities{Text: true, Image: true},
				Output:      types.Modalities{Text: true},
			},
			Limit:  types.LimitInfo{Context: 128000, Output: 16384},
			Cost:   types.CostInfo{Input: 0.15, Output: 0.6},
			Status: types.ModelStatusActive,
		},
		{
			ID:         "o1",
			ProviderID: "openai",
			Name:       "o1",
			Family:     "o1",
			Capabilities: types.Capabilities{
				ToolCall:    true,
				Temperature: true,
				Reasoning:   true,
				Input:       types.Modalities{Text: true, Image: true},
				Output:      types.Modalities{Text: true},
			},
			Limit:  types.LimitInfo{Context: 200000, Output: 100000},
			Cost:   types.CostInfo{Input: 15.0, Output: 60.0},
			Status: types.ModelStatusActive,
		},
	}
}

// ID returns the provider identifier
func (p *OpenAIProvider) ID() string {
	return "openai"
}

// Name returns the provider display name
func (p *OpenAIProvider) Name() string {
	return "OpenAI"
}

// Authenticate performs authentication
func (p *OpenAIProvider) Authenticate(ctx context.Context) error {
	if p.apiKey == "" {
		return fmt.Errorf("API key not set")
	}
	return nil
}

// IsAuthenticated checks if authenticated
func (p *OpenAIProvider) IsAuthenticated() bool {
	return p.apiKey != ""
}

// ListModels returns available models
func (p *OpenAIProvider) ListModels(ctx context.Context) ([]*types.Model, error) {
	return p.models, nil
}

// GetModel returns a specific model by ID
func (p *OpenAIProvider) GetModel(ctx context.Context, modelID string) (*types.Model, error) {
	for _, m := range p.models {
		if m.ID == modelID {
			return m, nil
		}
	}
	return nil, fmt.Errorf("model not found: %s", modelID)
}

// OpenAI request/response types
type openaiRequest struct {
	Model       string              `json:"model"`
	Messages    []openaiMessage     `json:"messages"`
	MaxTokens   int                 `json:"max_tokens,omitempty"`
	Temperature *float64            `json:"temperature,omitempty"`
	TopP        *float64            `json:"top_p,omitempty"`
	Stop        []string            `json:"stop,omitempty"`
	Stream      bool                `json:"stream,omitempty"`
	Tools       []openaiTool        `json:"tools,omitempty"`
}

type openaiMessage struct {
	Role       string            `json:"role"`
	Content    interface{}       `json:"content"` // string or []openaiContentPart
	ToolCalls  []openaiToolCall  `json:"tool_calls,omitempty"`
	ToolCallID string            `json:"tool_call_id,omitempty"`
}

type openaiContentPart struct {
	Type     string            `json:"type"`
	Text     string            `json:"text,omitempty"`
	ImageURL *openaiImageURL   `json:"image_url,omitempty"`
}

type openaiImageURL struct {
	URL    string `json:"url"`
	Detail string `json:"detail,omitempty"`
}

type openaiTool struct {
	Type     string           `json:"type"`
	Function openaiFunction   `json:"function"`
}

type openaiFunction struct {
	Name        string                 `json:"name"`
	Description string                 `json:"description"`
	Parameters  map[string]interface{} `json:"parameters"`
}

type openaiToolCall struct {
	ID       string `json:"id"`
	Type     string `json:"type"`
	Function struct {
		Name      string `json:"name"`
		Arguments string `json:"arguments"`
	} `json:"function"`
}

type openaiResponse struct {
	ID      string `json:"id"`
	Object  string `json:"object"`
	Model   string `json:"model"`
	Choices []struct {
		Index        int           `json:"index"`
		Message      openaiMessage `json:"message"`
		FinishReason string        `json:"finish_reason"`
	} `json:"choices"`
	Usage *struct {
		PromptTokens     int `json:"prompt_tokens"`
		CompletionTokens int `json:"completion_tokens"`
		TotalTokens      int `json:"total_tokens"`
	} `json:"usage,omitempty"`
}

// Chat sends a chat request and returns a response
func (p *OpenAIProvider) Chat(ctx context.Context, req *ChatRequest) (*ChatResponse, error) {
	openaiReq := p.convertRequest(req)
	openaiReq.Stream = false

	body, _ := json.Marshal(openaiReq)
	httpReq, err := http.NewRequestWithContext(ctx, "POST", p.endpoint+"/v1/chat/completions", bytes.NewReader(body))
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
		return nil, fmt.Errorf("openai API error: %s - %s", resp.Status, string(respBody))
	}

	var openaiResp openaiResponse
	if err := json.NewDecoder(resp.Body).Decode(&openaiResp); err != nil {
		return nil, err
	}

	return p.convertResponse(&openaiResp), nil
}

// ChatStream sends a chat request and returns a streaming response
func (p *OpenAIProvider) ChatStream(ctx context.Context, req *ChatRequest) (ChatStream, error) {
	openaiReq := p.convertRequest(req)
	openaiReq.Stream = true

	body, _ := json.Marshal(openaiReq)
	httpReq, err := http.NewRequestWithContext(ctx, "POST", p.endpoint+"/v1/chat/completions", bytes.NewReader(body))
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
		return nil, fmt.Errorf("openai API error: %s - %s", resp.Status, string(respBody))
	}

	return &openaiStream{
		reader: bufio.NewReader(resp.Body),
		body:   resp.Body,
	}, nil
}

func (p *OpenAIProvider) setHeaders(req *http.Request) {
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+p.apiKey)
	if p.orgID != "" {
		req.Header.Set("OpenAI-Organization", p.orgID)
	}
}

func (p *OpenAIProvider) convertRequest(req *ChatRequest) *openaiRequest {
	var messages []openaiMessage

	for _, msg := range req.Messages {
		role := string(msg.Role)

		// Handle different content types
		var content interface{}
		if len(msg.Content) == 1 && msg.Content[0].Type == "text" {
			content = msg.Content[0].Text
		} else {
			var parts []openaiContentPart
			for _, part := range msg.Content {
				switch part.Type {
				case "text":
					parts = append(parts, openaiContentPart{
						Type: "text",
						Text: part.Text,
					})
				case "image":
					parts = append(parts, openaiContentPart{
						Type: "image_url",
						ImageURL: &openaiImageURL{
							URL: part.ImageURL,
						},
					})
				}
			}
			content = parts
		}

		openaiMsg := openaiMessage{
			Role:    role,
			Content: content,
		}

		// Handle tool results
		if msg.Role == RoleTool && len(msg.Content) > 0 {
			openaiMsg.Role = "tool"
			openaiMsg.ToolCallID = msg.Content[0].ToolCallID
			openaiMsg.Content = msg.Content[0].ToolResult
		}

		messages = append(messages, openaiMsg)
	}

	// Convert tools
	var tools []openaiTool
	for _, t := range req.Tools {
		tools = append(tools, openaiTool{
			Type: "function",
			Function: openaiFunction{
				Name:        t.Name,
				Description: t.Description,
				Parameters:  t.InputSchema,
			},
		})
	}

	maxTokens := 4096
	if req.MaxTokens != nil {
		maxTokens = *req.MaxTokens
	}

	return &openaiRequest{
		Model:       req.Model,
		Messages:    messages,
		MaxTokens:   maxTokens,
		Temperature: req.Temperature,
		TopP:        req.TopP,
		Stop:        req.Stop,
		Tools:       tools,
	}
}

func (p *OpenAIProvider) convertResponse(resp *openaiResponse) *ChatResponse {
	if len(resp.Choices) == 0 {
		return &ChatResponse{
			ID:           resp.ID,
			Model:        resp.Model,
			FinishReason: "error",
		}
	}

	choice := resp.Choices[0]
	var content string
	if s, ok := choice.Message.Content.(string); ok {
		content = s
	}

	// Convert tool calls
	var toolCalls []ToolCall
	for _, tc := range choice.Message.ToolCalls {
		var input map[string]interface{}
		json.Unmarshal([]byte(tc.Function.Arguments), &input)
		toolCalls = append(toolCalls, ToolCall{
			ID:    tc.ID,
			Name:  tc.Function.Name,
			Input: input,
		})
	}

	var usage *TokenUsage
	if resp.Usage != nil {
		usage = &TokenUsage{
			InputTokens:  resp.Usage.PromptTokens,
			OutputTokens: resp.Usage.CompletionTokens,
			TotalTokens:  resp.Usage.TotalTokens,
		}
	}

	return &ChatResponse{
		ID:           resp.ID,
		Model:        resp.Model,
		Content:      content,
		ToolCalls:    toolCalls,
		FinishReason: choice.FinishReason,
		Usage:        usage,
	}
}

// openaiStream implements ChatStream for OpenAI
type openaiStream struct {
	reader *bufio.Reader
	body   io.ReadCloser
}

func (s *openaiStream) Close() error {
	return s.body.Close()
}

func (s *openaiStream) Recv() (*ChatStreamChunk, error) {
	for {
		line, err := s.reader.ReadString('\n')
		if err != nil {
			if err == io.EOF {
				return nil, io.EOF
			}
			return nil, err
		}

		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}

		if !strings.HasPrefix(line, "data: ") {
			continue
		}

		data := strings.TrimPrefix(line, "data: ")
		if data == "[DONE]" {
			return nil, io.EOF
		}

		var event struct {
			ID      string `json:"id"`
			Choices []struct {
				Index int `json:"index"`
				Delta struct {
					Content   string           `json:"content,omitempty"`
					ToolCalls []openaiToolCall `json:"tool_calls,omitempty"`
				} `json:"delta"`
				FinishReason string `json:"finish_reason,omitempty"`
			} `json:"choices"`
			Usage *struct {
				PromptTokens     int `json:"prompt_tokens"`
				CompletionTokens int `json:"completion_tokens"`
				TotalTokens      int `json:"total_tokens"`
			} `json:"usage,omitempty"`
		}

		if err := json.Unmarshal([]byte(data), &event); err != nil {
			continue
		}

		if len(event.Choices) == 0 {
			continue
		}

		choice := event.Choices[0]
		chunk := &ChatStreamChunk{
			ID:           event.ID,
			Delta:        choice.Delta.Content,
			FinishReason: choice.FinishReason,
		}

		// Handle tool calls
		if len(choice.Delta.ToolCalls) > 0 {
			tc := choice.Delta.ToolCalls[0]
			var input map[string]interface{}
			json.Unmarshal([]byte(tc.Function.Arguments), &input)
			chunk.ToolCall = &ToolCall{
				ID:    tc.ID,
				Name:  tc.Function.Name,
				Input: input,
			}
		}

		if event.Usage != nil {
			chunk.Usage = &TokenUsage{
				InputTokens:  event.Usage.PromptTokens,
				OutputTokens: event.Usage.CompletionTokens,
				TotalTokens:  event.Usage.TotalTokens,
			}
		}

		return chunk, nil
	}
}
