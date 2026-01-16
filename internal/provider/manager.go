// Package provider provides the provider manager
package provider

import (
	"context"
	"sync"
	"time"

	"github.com/anthropics/opencode/pkg/types"
)

// Manager manages provider configurations and authentication
type Manager struct {
	mu        sync.RWMutex
	providers map[string]Provider
	configs   map[string]ProviderConfig
}

// ProviderConfig holds provider configuration
type ProviderConfig struct {
	APIKey   string
	Endpoint string
	OrgID    string
}

// ProviderInfo contains provider information for listing
type ProviderInfo struct {
	ID       string
	Name     string
	Models   []*types.Model
	Endpoint string
}

// NewManager creates a new provider manager
func NewManager() *Manager {
	return &Manager{
		providers: make(map[string]Provider),
		configs:   make(map[string]ProviderConfig),
	}
}

// SetAPIKey sets the API key for a provider and creates/updates provider instance
func (m *Manager) SetAPIKey(providerID, apiKey string) {
	m.mu.Lock()
	defer m.mu.Unlock()

	cfg := m.configs[providerID]
	cfg.APIKey = apiKey
	m.configs[providerID] = cfg

	m.createProvider(providerID, cfg)
}

// SetEndpoint sets custom endpoint for a provider
func (m *Manager) SetEndpoint(providerID, endpoint string) {
	m.mu.Lock()
	defer m.mu.Unlock()

	cfg := m.configs[providerID]
	cfg.Endpoint = endpoint
	m.configs[providerID] = cfg

	m.createProvider(providerID, cfg)
}

// SetOrgID sets organization ID for a provider
func (m *Manager) SetOrgID(providerID, orgID string) {
	m.mu.Lock()
	defer m.mu.Unlock()

	cfg := m.configs[providerID]
	cfg.OrgID = orgID
	m.configs[providerID] = cfg

	m.createProvider(providerID, cfg)
}

// Configure sets full provider configuration
func (m *Manager) Configure(providerID string, cfg ProviderConfig) {
	m.mu.Lock()
	defer m.mu.Unlock()

	m.configs[providerID] = cfg
	m.createProvider(providerID, cfg)
}

// createProvider creates or updates a provider instance (must be called with lock held)
func (m *Manager) createProvider(providerID string, cfg ProviderConfig) {
	if cfg.APIKey == "" {
		return
	}

	switch providerID {
	case "anthropic":
		m.providers[providerID] = NewAnthropicProvider(AnthropicOptions{
			APIKey:   cfg.APIKey,
			Endpoint: cfg.Endpoint,
		})
	case "openai":
		m.providers[providerID] = NewOpenAIProvider(OpenAIOptions{
			APIKey:   cfg.APIKey,
			Endpoint: cfg.Endpoint,
			OrgID:    cfg.OrgID,
		})
	}
}

// GetProvider returns a provider instance by ID
func (m *Manager) GetProvider(providerID string) Provider {
	m.mu.RLock()
	defer m.mu.RUnlock()
	return m.providers[providerID]
}

// GetAPIKey returns the API key for a provider
func (m *Manager) GetAPIKey(providerID string) string {
	m.mu.RLock()
	defer m.mu.RUnlock()
	if cfg, ok := m.configs[providerID]; ok {
		return cfg.APIKey
	}
	return ""
}

// Chat sends a chat request to the specified provider
func (m *Manager) Chat(ctx context.Context, providerID string, req *ChatRequest) (*ChatResponse, error) {
	provider := m.GetProvider(providerID)
	if provider == nil {
		return nil, &ProviderError{Provider: providerID, Message: "provider not configured"}
	}
	return provider.Chat(ctx, req)
}

// ChatStream sends a streaming chat request to the specified provider
func (m *Manager) ChatStream(ctx context.Context, providerID string, req *ChatRequest) (ChatStream, error) {
	provider := m.GetProvider(providerID)
	if provider == nil {
		return nil, &ProviderError{Provider: providerID, Message: "provider not configured"}
	}
	return provider.ChatStream(ctx, req)
}

// ProviderError represents a provider-related error
type ProviderError struct {
	Provider string
	Message  string
}

func (e *ProviderError) Error() string {
	return e.Provider + ": " + e.Message
}

// Get returns a provider info by ID
func (m *Manager) Get(providerID string) *ProviderInfo {
	providers := m.List()
	for _, p := range providers {
		if p.ID == providerID {
			return p
		}
	}
	return nil
}

// List returns all available providers with their models
func (m *Manager) List() []*ProviderInfo {
	return []*ProviderInfo{
		{
			ID:   "anthropic",
			Name: "Anthropic",
			Models: []*types.Model{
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
					Limit: types.LimitInfo{
						Context: 200000,
						Output:  8192,
					},
					Cost: types.CostInfo{
						Input:  3.0,
						Output: 15.0,
					},
					Status:      types.ModelStatusActive,
					ReleaseDate: time.Date(2024, 10, 22, 0, 0, 0, 0, time.UTC),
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
					Limit: types.LimitInfo{
						Context: 200000,
						Output:  4096,
					},
					Cost: types.CostInfo{
						Input:  15.0,
						Output: 75.0,
					},
					Status:      types.ModelStatusActive,
					ReleaseDate: time.Date(2024, 2, 29, 0, 0, 0, 0, time.UTC),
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
					Limit: types.LimitInfo{
						Context: 200000,
						Output:  8192,
					},
					Cost: types.CostInfo{
						Input:  0.8,
						Output: 4.0,
					},
					Status:      types.ModelStatusActive,
					ReleaseDate: time.Date(2024, 10, 22, 0, 0, 0, 0, time.UTC),
				},
			},
		},
		{
			ID:   "openai",
			Name: "OpenAI",
			Models: []*types.Model{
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
					Limit: types.LimitInfo{
						Context: 128000,
						Output:  16384,
					},
					Cost: types.CostInfo{
						Input:  2.5,
						Output: 10.0,
					},
					Status:      types.ModelStatusActive,
					ReleaseDate: time.Date(2024, 5, 13, 0, 0, 0, 0, time.UTC),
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
					Limit: types.LimitInfo{
						Context: 128000,
						Output:  16384,
					},
					Cost: types.CostInfo{
						Input:  0.15,
						Output: 0.6,
					},
					Status:      types.ModelStatusActive,
					ReleaseDate: time.Date(2024, 7, 18, 0, 0, 0, 0, time.UTC),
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
					Limit: types.LimitInfo{
						Context: 200000,
						Output:  100000,
					},
					Cost: types.CostInfo{
						Input:  15.0,
						Output: 60.0,
					},
					Status:      types.ModelStatusActive,
					ReleaseDate: time.Date(2024, 12, 5, 0, 0, 0, 0, time.UTC),
				},
			},
		},
		{
			ID:   "google",
			Name: "Google",
			Models: []*types.Model{
				{
					ID:         "gemini-2.0-flash",
					ProviderID: "google",
					Name:       "Gemini 2.0 Flash",
					Family:     "gemini",
					Capabilities: types.Capabilities{
						ToolCall:    true,
						Temperature: true,
						Input:       types.Modalities{Text: true, Image: true},
						Output:      types.Modalities{Text: true},
					},
					Limit: types.LimitInfo{
						Context: 1000000,
						Output:  8192,
					},
					Cost: types.CostInfo{
						Input:  0.075,
						Output: 0.30,
					},
					Status:      types.ModelStatusActive,
					ReleaseDate: time.Date(2024, 12, 11, 0, 0, 0, 0, time.UTC),
				},
				{
					ID:         "gemini-2.5-pro",
					ProviderID: "google",
					Name:       "Gemini 2.5 Pro",
					Family:     "gemini",
					Capabilities: types.Capabilities{
						ToolCall:    true,
						Temperature: true,
						Reasoning:   true,
						Input:       types.Modalities{Text: true, Image: true},
						Output:      types.Modalities{Text: true},
					},
					Limit: types.LimitInfo{
						Context: 1000000,
						Output:  65536,
					},
					Cost: types.CostInfo{
						Input:  1.25,
						Output: 10.0,
					},
					Status:      types.ModelStatusActive,
					ReleaseDate: time.Date(2025, 1, 1, 0, 0, 0, 0, time.UTC),
				},
			},
		},
	}
}
