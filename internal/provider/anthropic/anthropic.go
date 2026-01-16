// Package anthropic implements the Anthropic provider
package anthropic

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
	// DefaultBaseURL is the default Anthropic API endpoint
	DefaultBaseURL = "https://api.anthropic.com"
	// DefaultAPIVersion is the default API version
	DefaultAPIVersion = "2023-06-01"
	// ProviderID is the provider identifier
	ProviderID = "anthropic"
	// ProviderName is the display name
	ProviderName = "Anthropic"
)

// Config holds Anthropic provider configuration
type Config struct {
	APIKey      string
	BaseURL     string
	APIVersion  string
	BetaHeaders []string
	Timeout     time.Duration
	HTTPClient  *http.Client
}

// DefaultConfig returns a default configuration
func DefaultConfig() *Config {
	return &Config{
		BaseURL:    DefaultBaseURL,
		APIVersion: DefaultAPIVersion,
		BetaHeaders: []string{
			"interleaved-thinking-2025-05-14",
			"output-128k-2025-02-19",
		},
		Timeout: 5 * time.Minute,
	}
}

// Provider implements the Anthropic provider
type Provider struct {
	config *Config
	client *http.Client
	models map[string]*types.Model
	mu     sync.RWMutex
}

// New creates a new Anthropic provider
func New(cfg *Config) *Provider {
	if cfg == nil {
		cfg = DefaultConfig()
	}
	if cfg.BaseURL == "" {
		cfg.BaseURL = DefaultBaseURL
	}
	if cfg.APIVersion == "" {
		cfg.APIVersion = DefaultAPIVersion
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

	// Initialize built-in models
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
		return fmt.Errorf("anthropic: API key is required")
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
		return nil, fmt.Errorf("anthropic: model %s not found", modelID)
	}
	return model, nil
}

// Chat sends a chat request and returns a response
func (p *Provider) Chat(ctx context.Context, req *ChatRequest) (*ChatResponse, error) {
	apiReq := p.buildRequest(req)
	apiReq.Stream = false

	body, err := json.Marshal(apiReq)
	if err != nil {
		return nil, fmt.Errorf("anthropic: failed to marshal request: %w", err)
	}

	httpReq, err := http.NewRequestWithContext(ctx, "POST", p.config.BaseURL+"/v1/messages", bytes.NewReader(body))
	if err != nil {
		return nil, fmt.Errorf("anthropic: failed to create request: %w", err)
	}

	p.setHeaders(httpReq)

	resp, err := p.client.Do(httpReq)
	if err != nil {
		return nil, fmt.Errorf("anthropic: request failed: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return nil, p.handleError(resp)
	}

	var apiResp messagesResponse
	if err := json.NewDecoder(resp.Body).Decode(&apiResp); err != nil {
		return nil, fmt.Errorf("anthropic: failed to decode response: %w", err)
	}

	return p.convertResponse(&apiResp), nil
}

// ChatStream sends a chat request and returns a streaming response
func (p *Provider) ChatStream(ctx context.Context, req *ChatRequest) (*Stream, error) {
	apiReq := p.buildRequest(req)
	apiReq.Stream = true

	body, err := json.Marshal(apiReq)
	if err != nil {
		return nil, fmt.Errorf("anthropic: failed to marshal request: %w", err)
	}

	httpReq, err := http.NewRequestWithContext(ctx, "POST", p.config.BaseURL+"/v1/messages", bytes.NewReader(body))
	if err != nil {
		return nil, fmt.Errorf("anthropic: failed to create request: %w", err)
	}

	p.setHeaders(httpReq)

	resp, err := p.client.Do(httpReq)
	if err != nil {
		return nil, fmt.Errorf("anthropic: request failed: %w", err)
	}

	if resp.StatusCode != http.StatusOK {
		defer resp.Body.Close()
		return nil, p.handleError(resp)
	}

	return newStream(resp), nil
}

// setHeaders sets the required headers for the request
func (p *Provider) setHeaders(req *http.Request) {
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("x-api-key", p.config.APIKey)
	req.Header.Set("anthropic-version", p.config.APIVersion)

	if len(p.config.BetaHeaders) > 0 {
		req.Header.Set("anthropic-beta", strings.Join(p.config.BetaHeaders, ","))
	}
}

// handleError handles API error responses
func (p *Provider) handleError(resp *http.Response) error {
	body, _ := io.ReadAll(resp.Body)

	var errResp struct {
		Type  string `json:"type"`
		Error struct {
			Type    string `json:"type"`
			Message string `json:"message"`
		} `json:"error"`
	}

	if err := json.Unmarshal(body, &errResp); err == nil && errResp.Error.Message != "" {
		return fmt.Errorf("anthropic: %s: %s", errResp.Error.Type, errResp.Error.Message)
	}

	return fmt.Errorf("anthropic: request failed with status %d: %s", resp.StatusCode, string(body))
}

// buildRequest converts ChatRequest to Anthropic API request
func (p *Provider) buildRequest(req *ChatRequest) *messagesRequest {
	apiReq := &messagesRequest{
		Model:     req.Model,
		MaxTokens: 8192,
	}

	if req.MaxTokens != nil {
		apiReq.MaxTokens = *req.MaxTokens
	}

	if req.Temperature != nil {
		apiReq.Temperature = req.Temperature
	}

	if req.TopP != nil {
		apiReq.TopP = req.TopP
	}

	if len(req.Stop) > 0 {
		apiReq.StopSequences = req.Stop
	}

	// Convert messages
	for _, msg := range req.Messages {
		if msg.Role == RoleSystem {
			for _, part := range msg.Content {
				if part.Type == "text" {
					apiReq.System = append(apiReq.System, systemContent{
						Type: "text",
						Text: part.Text,
					})
				}
			}
			continue
		}

		apiMsg := message{
			Role: string(msg.Role),
		}

		for _, part := range msg.Content {
			switch part.Type {
			case "text":
				apiMsg.Content = append(apiMsg.Content, contentBlock{
					Type: "text",
					Text: part.Text,
				})
			case "image":
				apiMsg.Content = append(apiMsg.Content, contentBlock{
					Type: "image",
					Source: &imageSource{
						Type:      "url",
						URL:       part.ImageURL,
						MediaType: "image/jpeg",
					},
				})
			case "tool_call":
				apiMsg.Content = append(apiMsg.Content, contentBlock{
					Type:  "tool_use",
					ID:    part.ToolCallID,
					Name:  part.ToolName,
					Input: part.ToolInput,
				})
			case "tool_result":
				apiMsg.Content = append(apiMsg.Content, contentBlock{
					Type:      "tool_result",
					ToolUseID: part.ToolCallID,
					Content:   part.ToolResult,
				})
			}
		}

		apiReq.Messages = append(apiReq.Messages, apiMsg)
	}

	// Convert tools
	for _, t := range req.Tools {
		apiReq.Tools = append(apiReq.Tools, tool{
			Name:        t.Name,
			Description: t.Description,
			InputSchema: t.InputSchema,
		})
	}

	return apiReq
}

// convertResponse converts Anthropic API response to ChatResponse
func (p *Provider) convertResponse(resp *messagesResponse) *ChatResponse {
	result := &ChatResponse{
		ID:           resp.ID,
		Model:        resp.Model,
		FinishReason: resp.StopReason,
	}

	var textParts []string
	for _, block := range resp.Content {
		switch block.Type {
		case "text":
			textParts = append(textParts, block.Text)
		case "tool_use":
			result.ToolCalls = append(result.ToolCalls, ToolCall{
				ID:    block.ID,
				Name:  block.Name,
				Input: block.Input,
			})
		}
	}
	result.Content = strings.Join(textParts, "")

	if resp.Usage != nil {
		result.Usage = &TokenUsage{
			InputTokens:     resp.Usage.InputTokens,
			OutputTokens:    resp.Usage.OutputTokens,
			TotalTokens:     resp.Usage.InputTokens + resp.Usage.OutputTokens,
			CacheReadTokens: resp.Usage.CacheReadInputTokens,
		}
	}

	return result
}

// initModels initializes the built-in model definitions
func (p *Provider) initModels() {
	p.mu.Lock()
	defer p.mu.Unlock()

	// Claude Sonnet 4
	p.models["claude-sonnet-4-5-20250929"] = &types.Model{
		ID:         "claude-sonnet-4-5-20250929",
		ProviderID: ProviderID,
		API: types.APIInfo{
			ID:  "claude-sonnet-4-5-20250929",
			URL: DefaultBaseURL,
			SDK: "anthropic",
		},
		Name:   "Claude Sonnet 4.5",
		Family: "claude-4.5",
		Capabilities: types.Capabilities{
			Temperature: true,
			Reasoning:   true,
			Attachment:  true,
			ToolCall:    true,
			Input: types.Modalities{
				Text:  true,
				Image: true,
				PDF:   true,
			},
			Output: types.Modalities{
				Text: true,
			},
		},
		Cost: types.CostInfo{
			Input:  3.0,
			Output: 15.0,
			Cache: &types.CacheCost{
				Read:  0.30,
				Write: 3.75,
			},
		},
		Limit: types.LimitInfo{
			Context: 200000,
			Output:  64000,
		},
		Status:      types.ModelStatusActive,
		ReleaseDate: time.Date(2025, 5, 14, 0, 0, 0, 0, time.UTC),
	}

	// Claude 3 Opus
	p.models["claude-3-opus-20240229"] = &types.Model{
		ID:         "claude-3-opus-20240229",
		ProviderID: ProviderID,
		API: types.APIInfo{
			ID:  "claude-3-opus-20240229",
			URL: DefaultBaseURL,
			SDK: "anthropic",
		},
		Name:   "Claude 3 Opus",
		Family: "claude-3",
		Capabilities: types.Capabilities{
			Temperature: true,
			Reasoning:   true,
			Attachment:  true,
			ToolCall:    true,
			Input: types.Modalities{
				Text:  true,
				Image: true,
				PDF:   true,
			},
			Output: types.Modalities{
				Text: true,
			},
		},
		Cost: types.CostInfo{
			Input:  15.0,
			Output: 75.0,
			Cache: &types.CacheCost{
				Read:  1.50,
				Write: 18.75,
			},
		},
		Limit: types.LimitInfo{
			Context: 200000,
			Output:  32000,
		},
		Status:      types.ModelStatusActive,
		ReleaseDate: time.Date(2025, 5, 14, 0, 0, 0, 0, time.UTC),
	}

	// Claude 3.5 Sonnet
	p.models["claude-3-5-sonnet-20241022"] = &types.Model{
		ID:         "claude-sonnet-4-5-20250929",
		ProviderID: ProviderID,
		API: types.APIInfo{
			ID:  "cclaude-sonnet-4-5-20250929",
			URL: DefaultBaseURL,
			SDK: "anthropic",
		},
		Name:   "Claude Sonnet 4.5",
		Family: "claude-4.5",
		Capabilities: types.Capabilities{
			Temperature: true,
			Reasoning:   false,
			Attachment:  true,
			ToolCall:    true,
			Input: types.Modalities{
				Text:  true,
				Image: true,
				PDF:   true,
			},
			Output: types.Modalities{
				Text: true,
			},
		},
		Cost: types.CostInfo{
			Input:  3.0,
			Output: 15.0,
			Cache: &types.CacheCost{
				Read:  0.30,
				Write: 3.75,
			},
		},
		Limit: types.LimitInfo{
			Context: 200000,
			Output:  8192,
		},
		Status:      types.ModelStatusActive,
		ReleaseDate: time.Date(2024, 10, 22, 0, 0, 0, 0, time.UTC),
	}

	// Claude 3.5 Haiku
	p.models["claude-3-5-haiku-20241022"] = &types.Model{
		ID:         "claude-3-5-haiku-20241022",
		ProviderID: ProviderID,
		API: types.APIInfo{
			ID:  "claude-3-5-haiku-20241022",
			URL: DefaultBaseURL,
			SDK: "anthropic",
		},
		Name:   "Claude 3.5 Haiku",
		Family: "claude-3.5",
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
			Input:  0.80,
			Output: 4.0,
			Cache: &types.CacheCost{
				Read:  0.08,
				Write: 1.0,
			},
		},
		Limit: types.LimitInfo{
			Context: 200000,
			Output:  8192,
		},
		Status:      types.ModelStatusActive,
		ReleaseDate: time.Date(2024, 10, 22, 0, 0, 0, 0, time.UTC),
	}
}

// Stream implements streaming response
type Stream struct {
	resp    *http.Response
	reader  *bufio.Reader
	current *ChatStreamChunk
	done    bool
	mu      sync.Mutex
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

		if strings.HasPrefix(line, "event:") {
			continue
		}

		if strings.HasPrefix(line, "data:") {
			data := strings.TrimPrefix(line, "data:")
			data = strings.TrimSpace(data)

			if data == "[DONE]" {
				s.done = true
				return nil, io.EOF
			}

			var event streamEvent
			if err := json.Unmarshal([]byte(data), &event); err != nil {
				continue
			}

			chunk := s.processEvent(&event)
			if chunk != nil {
				return chunk, nil
			}
		}
	}
}

func (s *Stream) processEvent(event *streamEvent) *ChatStreamChunk {
	switch event.Type {
	case "message_start":
		if event.Message != nil {
			return &ChatStreamChunk{
				ID: event.Message.ID,
			}
		}

	case "content_block_delta":
		if event.Delta != nil {
			chunk := &ChatStreamChunk{}
			if event.Delta.Type == "text_delta" {
				chunk.Delta = event.Delta.Text
			} else if event.Delta.Type == "input_json_delta" {
				chunk.Delta = event.Delta.PartialJSON
			}
			return chunk
		}

	case "message_delta":
		if event.Delta != nil {
			chunk := &ChatStreamChunk{
				FinishReason: event.Delta.StopReason,
			}
			if event.Usage != nil {
				chunk.Usage = &TokenUsage{
					OutputTokens: event.Usage.OutputTokens,
				}
			}
			return chunk
		}

	case "message_stop":
		s.done = true
		return nil
	}

	return nil
}
