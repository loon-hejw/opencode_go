// Package openai implements the OpenAI provider
package openai

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/anthropics/opencode/pkg/types"
)

const (
	// DefaultBaseURL is the default OpenAI API endpoint
	DefaultBaseURL = "https://api.openai.com/v1"
	// ProviderID is the provider identifier
	ProviderID = "openai"
	// ProviderName is the display name
	ProviderName = "OpenAI"
)

// Config holds OpenAI provider configuration
type Config struct {
	APIKey       string
	BaseURL      string
	Organization string
	Timeout      time.Duration
	HTTPClient   *http.Client
}

// DefaultConfig returns a default configuration
func DefaultConfig() *Config {
	return &Config{
		BaseURL: DefaultBaseURL,
		Timeout: 5 * time.Minute,
	}
}

// Provider implements the OpenAI provider
type Provider struct {
	config *Config
	client *http.Client
	models map[string]*types.Model
	mu     sync.RWMutex
}

// New creates a new OpenAI provider
func New(cfg *Config) *Provider {
	if cfg == nil {
		cfg = DefaultConfig()
	}
	if cfg.BaseURL == "" {
		cfg.BaseURL = DefaultBaseURL
	}

	client := cfg.HTTPClient
	if client == nil {
		client = &http.Client{
			Timeout: cfg.Timeout,
		}
	}

	p := &Provider{
		config: cfg,
		client: client,
		models: make(map[string]*types.Model),
	}

	p.initModels()

	return p
}

// ID returns the provider identifier
func (p *Provider) ID() string {
	return ProviderID
}

// Name returns the provider display name
func (p *Provider) Name() string {
	return ProviderName
}

// Authenticate performs authentication (validates API key)
func (p *Provider) Authenticate(ctx context.Context) error {
	if p.config.APIKey == "" {
		return fmt.Errorf("openai: API key is required")
	}
	return nil
}

// IsAuthenticated checks if authenticated
func (p *Provider) IsAuthenticated() bool {
	return p.config.APIKey != ""
}

// ListModels returns available models
func (p *Provider) ListModels(ctx context.Context) ([]*types.Model, error) {
	p.mu.RLock()
	defer p.mu.RUnlock()

	models := make([]*types.Model, 0, len(p.models))
	for _, m := range p.models {
		models = append(models, m)
	}
	return models, nil
}

// GetModel returns a specific model by ID
func (p *Provider) GetModel(ctx context.Context, modelID string) (*types.Model, error) {
	p.mu.RLock()
	defer p.mu.RUnlock()

	model, ok := p.models[modelID]
	if !ok {
		return nil, fmt.Errorf("openai: model %s not found", modelID)
	}
	return model, nil
}

// Chat sends a chat request and returns a response
func (p *Provider) Chat(ctx context.Context, req *ChatRequest) (*ChatResponse, error) {
	apiReq := p.buildRequest(req)
	apiReq.Stream = false

	body, err := json.Marshal(apiReq)
	if err != nil {
		return nil, fmt.Errorf("openai: failed to marshal request: %w", err)
	}

	httpReq, err := http.NewRequestWithContext(ctx, "POST", p.config.BaseURL+"/chat/completions", bytes.NewReader(body))
	if err != nil {
		return nil, fmt.Errorf("openai: failed to create request: %w", err)
	}

	p.setHeaders(httpReq)

	resp, err := p.client.Do(httpReq)
	if err != nil {
		return nil, fmt.Errorf("openai: request failed: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return nil, p.handleError(resp)
	}

	var apiResp chatCompletionResponse
	if err := json.NewDecoder(resp.Body).Decode(&apiResp); err != nil {
		return nil, fmt.Errorf("openai: failed to decode response: %w", err)
	}

	return p.convertResponse(&apiResp), nil
}

// ChatStream sends a chat request and returns a streaming response
func (p *Provider) ChatStream(ctx context.Context, req *ChatRequest) (*Stream, error) {
	apiReq := p.buildRequest(req)
	apiReq.Stream = true
	apiReq.StreamOptions = &streamOptions{IncludeUsage: true}

	body, err := json.Marshal(apiReq)
	if err != nil {
		return nil, fmt.Errorf("openai: failed to marshal request: %w", err)
	}

	httpReq, err := http.NewRequestWithContext(ctx, "POST", p.config.BaseURL+"/chat/completions", bytes.NewReader(body))
	if err != nil {
		return nil, fmt.Errorf("openai: failed to create request: %w", err)
	}

	p.setHeaders(httpReq)

	resp, err := p.client.Do(httpReq)
	if err != nil {
		return nil, fmt.Errorf("openai: request failed: %w", err)
	}

	if resp.StatusCode != http.StatusOK {
		defer resp.Body.Close()
		return nil, p.handleError(resp)
	}

	return newStream(resp), nil
}

func (p *Provider) setHeaders(req *http.Request) {
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+p.config.APIKey)

	if p.config.Organization != "" {
		req.Header.Set("OpenAI-Organization", p.config.Organization)
	}
}

func (p *Provider) handleError(resp *http.Response) error {
	body, _ := io.ReadAll(resp.Body)

	var errResp struct {
		Error struct {
			Message string `json:"message"`
			Type    string `json:"type"`
			Code    string `json:"code"`
		} `json:"error"`
	}

	if err := json.Unmarshal(body, &errResp); err == nil && errResp.Error.Message != "" {
		return fmt.Errorf("openai: %s: %s", errResp.Error.Type, errResp.Error.Message)
	}

	return fmt.Errorf("openai: request failed with status %d: %s", resp.StatusCode, string(body))
}

func (p *Provider) buildRequest(req *ChatRequest) *chatCompletionRequest {
	apiReq := &chatCompletionRequest{
		Model: req.Model,
	}

	if req.MaxTokens != nil {
		apiReq.MaxCompletionTokens = req.MaxTokens
	}

	if req.Temperature != nil {
		apiReq.Temperature = req.Temperature
	}

	if req.TopP != nil {
		apiReq.TopP = req.TopP
	}

	if len(req.Stop) > 0 {
		apiReq.Stop = req.Stop
	}

	// Convert messages
	for _, msg := range req.Messages {
		apiMsg := chatMessage{
			Role: string(msg.Role),
		}

		if len(msg.Content) == 1 && msg.Content[0].Type == "text" {
			apiMsg.Content = msg.Content[0].Text
		} else {
			var parts []contentPart
			for _, part := range msg.Content {
				switch part.Type {
				case "text":
					parts = append(parts, contentPart{
						Type: "text",
						Text: part.Text,
					})
				case "image":
					parts = append(parts, contentPart{
						Type: "image_url",
						ImageURL: &imageURL{
							URL: part.ImageURL,
						},
					})
				}
			}
			apiMsg.ContentParts = parts
		}

		for _, part := range msg.Content {
			if part.Type == "tool_call" {
				inputJSON, _ := json.Marshal(part.ToolInput)
				apiMsg.ToolCalls = append(apiMsg.ToolCalls, toolCall{
					ID:   part.ToolCallID,
					Type: "function",
					Function: functionCall{
						Name:      part.ToolName,
						Arguments: string(inputJSON),
					},
				})
			}
		}

		if msg.Role == RoleTool {
			for _, part := range msg.Content {
				if part.Type == "tool_result" {
					apiMsg.ToolCallID = part.ToolCallID
					apiMsg.Content = part.ToolResult
					break
				}
			}
		}

		apiReq.Messages = append(apiReq.Messages, apiMsg)
	}

	for _, t := range req.Tools {
		apiReq.Tools = append(apiReq.Tools, tool{
			Type: "function",
			Function: functionDef{
				Name:        t.Name,
				Description: t.Description,
				Parameters:  t.InputSchema,
			},
		})
	}

	return apiReq
}

func (p *Provider) convertResponse(resp *chatCompletionResponse) *ChatResponse {
	result := &ChatResponse{
		ID:    resp.ID,
		Model: resp.Model,
	}

	if len(resp.Choices) > 0 {
		choice := resp.Choices[0]
		result.Content = choice.Message.Content
		result.FinishReason = choice.FinishReason

		for _, tc := range choice.Message.ToolCalls {
			var input map[string]interface{}
			json.Unmarshal([]byte(tc.Function.Arguments), &input)

			result.ToolCalls = append(result.ToolCalls, ToolCall{
				ID:    tc.ID,
				Name:  tc.Function.Name,
				Input: input,
			})
		}
	}

	if resp.Usage != nil {
		result.Usage = &TokenUsage{
			InputTokens:  resp.Usage.PromptTokens,
			OutputTokens: resp.Usage.CompletionTokens,
			TotalTokens:  resp.Usage.TotalTokens,
		}
	}

	return result
}

func (p *Provider) initModels() {
	p.mu.Lock()
	defer p.mu.Unlock()

	// GPT-4o
	p.models["gpt-4o"] = &types.Model{
		ID:         "gpt-4o",
		ProviderID: ProviderID,
		API: types.APIInfo{
			ID:  "gpt-4o",
			URL: DefaultBaseURL,
			SDK: "openai",
		},
		Name:   "GPT-4o",
		Family: "gpt-4o",
		Capabilities: types.Capabilities{
			Temperature: true,
			Reasoning:   false,
			Attachment:  true,
			ToolCall:    true,
			Input: types.Modalities{
				Text:  true,
				Image: true,
				Audio: true,
			},
			Output: types.Modalities{
				Text:  true,
				Audio: true,
			},
		},
		Cost: types.CostInfo{
			Input:  2.50,
			Output: 10.0,
		},
		Limit: types.LimitInfo{
			Context: 128000,
			Output:  16384,
		},
		Status:      types.ModelStatusActive,
		ReleaseDate: time.Date(2024, 5, 13, 0, 0, 0, 0, time.UTC),
	}

	// GPT-4o mini
	p.models["gpt-4o-mini"] = &types.Model{
		ID:         "gpt-4o-mini",
		ProviderID: ProviderID,
		API: types.APIInfo{
			ID:  "gpt-4o-mini",
			URL: DefaultBaseURL,
			SDK: "openai",
		},
		Name:   "GPT-4o mini",
		Family: "gpt-4o",
		Capabilities: types.Capabilities{
			Temperature: true,
			Reasoning:   false,
			Attachment:  true,
			ToolCall:    true,
			Input: types.Modalities{
				Text:  true,
				Image: true,
			},
			Output: types.Modalities{
				Text: true,
			},
		},
		Cost: types.CostInfo{
			Input:  0.15,
			Output: 0.60,
		},
		Limit: types.LimitInfo{
			Context: 128000,
			Output:  16384,
		},
		Status:      types.ModelStatusActive,
		ReleaseDate: time.Date(2024, 7, 18, 0, 0, 0, 0, time.UTC),
	}

	// o1
	p.models["o1"] = &types.Model{
		ID:         "o1",
		ProviderID: ProviderID,
		API: types.APIInfo{
			ID:  "o1",
			URL: DefaultBaseURL,
			SDK: "openai",
		},
		Name:   "o1",
		Family: "o1",
		Capabilities: types.Capabilities{
			Temperature: false,
			Reasoning:   true,
			Attachment:  true,
			ToolCall:    true,
			Input: types.Modalities{
				Text:  true,
				Image: true,
			},
			Output: types.Modalities{
				Text: true,
			},
		},
		Cost: types.CostInfo{
			Input:  15.0,
			Output: 60.0,
		},
		Limit: types.LimitInfo{
			Context: 200000,
			Output:  100000,
		},
		Status:      types.ModelStatusActive,
		ReleaseDate: time.Date(2024, 12, 17, 0, 0, 0, 0, time.UTC),
	}

	// o1-mini
	p.models["o1-mini"] = &types.Model{
		ID:         "o1-mini",
		ProviderID: ProviderID,
		API: types.APIInfo{
			ID:  "o1-mini",
			URL: DefaultBaseURL,
			SDK: "openai",
		},
		Name:   "o1 mini",
		Family: "o1",
		Capabilities: types.Capabilities{
			Temperature: false,
			Reasoning:   true,
			Attachment:  false,
			ToolCall:    true,
			Input: types.Modalities{
				Text: true,
			},
			Output: types.Modalities{
				Text: true,
			},
		},
		Cost: types.CostInfo{
			Input:  3.0,
			Output: 12.0,
		},
		Limit: types.LimitInfo{
			Context: 128000,
			Output:  65536,
		},
		Status:      types.ModelStatusActive,
		ReleaseDate: time.Date(2024, 9, 12, 0, 0, 0, 0, time.UTC),
	}

	// GPT-4 Turbo
	p.models["gpt-4-turbo"] = &types.Model{
		ID:         "gpt-4-turbo",
		ProviderID: ProviderID,
		API: types.APIInfo{
			ID:  "gpt-4-turbo",
			URL: DefaultBaseURL,
			SDK: "openai",
		},
		Name:   "GPT-4 Turbo",
		Family: "gpt-4",
		Capabilities: types.Capabilities{
			Temperature: true,
			Reasoning:   false,
			Attachment:  true,
			ToolCall:    true,
			Input: types.Modalities{
				Text:  true,
				Image: true,
			},
			Output: types.Modalities{
				Text: true,
			},
		},
		Cost: types.CostInfo{
			Input:  10.0,
			Output: 30.0,
		},
		Limit: types.LimitInfo{
			Context: 128000,
			Output:  4096,
		},
		Status:      types.ModelStatusActive,
		ReleaseDate: time.Date(2024, 4, 9, 0, 0, 0, 0, time.UTC),
	}
}

// Stream implements streaming response
type Stream struct {
	resp   *http.Response
	reader *bufio.Reader
	done   bool
	mu     sync.Mutex
}

func newStream(resp *http.Response) *Stream {
	return &Stream{
		resp:   resp,
		reader: bufio.NewReader(resp.Body),
	}
}

func (s *Stream) Close() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.done = true
	return s.resp.Body.Close()
}

func (s *Stream) Recv() (*ChatStreamChunk, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	if s.done {
		return nil, io.EOF
	}

	for {
		line, err := s.reader.ReadString('\n')
		if err != nil {
			if err == io.EOF {
				s.done = true
			}
			return nil, err
		}

		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}

		if !strings.HasPrefix(line, "data:") {
			continue
		}

		data := strings.TrimPrefix(line, "data:")
		data = strings.TrimSpace(data)

		if data == "[DONE]" {
			s.done = true
			return nil, io.EOF
		}

		var chunk chatCompletionChunk
		if err := json.Unmarshal([]byte(data), &chunk); err != nil {
			continue
		}

		result := s.processChunk(&chunk)
		if result != nil {
			return result, nil
		}
	}
}

func (s *Stream) processChunk(chunk *chatCompletionChunk) *ChatStreamChunk {
	result := &ChatStreamChunk{
		ID: chunk.ID,
	}

	if len(chunk.Choices) > 0 {
		choice := chunk.Choices[0]

		if choice.Delta.Content != "" {
			result.Delta = choice.Delta.Content
		}

		if len(choice.Delta.ToolCalls) > 0 {
			tc := choice.Delta.ToolCalls[0]
			var input map[string]interface{}
			if tc.Function.Arguments != "" {
				json.Unmarshal([]byte(tc.Function.Arguments), &input)
			}
			result.ToolCall = &ToolCall{
				ID:    tc.ID,
				Name:  tc.Function.Name,
				Input: input,
			}
		}

		if choice.FinishReason != "" {
			result.FinishReason = choice.FinishReason
		}
	}

	if chunk.Usage != nil {
		result.Usage = &TokenUsage{
			InputTokens:  chunk.Usage.PromptTokens,
			OutputTokens: chunk.Usage.CompletionTokens,
			TotalTokens:  chunk.Usage.TotalTokens,
		}
	}

	if result.Delta == "" && result.ToolCall == nil && result.FinishReason == "" && result.Usage == nil {
		return nil
	}

	return result
}
