// Package provider provides the provider registry
package provider

import (
	"context"
	"fmt"
	"os"
	"sync"

	"github.com/anthropics/opencode/pkg/types"
)

// Registry manages provider registration and selection
type Registry interface {
	// Register registers a provider
	Register(p Provider) error

	// Get returns a provider by ID
	Get(id string) (Provider, bool)

	// List returns all registered providers
	List() []Provider

	// ListAuthenticated returns providers with valid authentication
	ListAuthenticated() []Provider

	// Default returns the default provider
	Default() Provider

	// SetDefault sets the default provider
	SetDefault(id string) error

	// GetModel returns a model from any provider
	GetModel(ctx context.Context, providerID, modelID string) (*types.Model, error)

	// ListModels returns all models from all providers
	ListModels(ctx context.Context) ([]*types.Model, error)
}

// DefaultRegistry is the default registry implementation
type DefaultRegistry struct {
	mu        sync.RWMutex
	providers map[string]Provider
	defaultID string
}

// NewRegistry creates a new provider registry
func NewRegistry() *DefaultRegistry {
	return &DefaultRegistry{
		providers: make(map[string]Provider),
	}
}

// Register registers a provider
func (r *DefaultRegistry) Register(p Provider) error {
	r.mu.Lock()
	defer r.mu.Unlock()

	if _, exists := r.providers[p.ID()]; exists {
		return fmt.Errorf("provider %s already registered", p.ID())
	}

	r.providers[p.ID()] = p

	// Set first registered provider as default
	if r.defaultID == "" {
		r.defaultID = p.ID()
	}

	return nil
}

// Get returns a provider by ID
func (r *DefaultRegistry) Get(id string) (Provider, bool) {
	r.mu.RLock()
	defer r.mu.RUnlock()

	p, ok := r.providers[id]
	return p, ok
}

// List returns all registered providers
func (r *DefaultRegistry) List() []Provider {
	r.mu.RLock()
	defer r.mu.RUnlock()

	providers := make([]Provider, 0, len(r.providers))
	for _, p := range r.providers {
		providers = append(providers, p)
	}
	return providers
}

// ListAuthenticated returns providers with valid authentication
func (r *DefaultRegistry) ListAuthenticated() []Provider {
	r.mu.RLock()
	defer r.mu.RUnlock()

	var authenticated []Provider
	for _, p := range r.providers {
		if p.IsAuthenticated() {
			authenticated = append(authenticated, p)
		}
	}
	return authenticated
}

// Default returns the default provider
func (r *DefaultRegistry) Default() Provider {
	r.mu.RLock()
	defer r.mu.RUnlock()

	if r.defaultID == "" {
		return nil
	}
	return r.providers[r.defaultID]
}

// SetDefault sets the default provider
func (r *DefaultRegistry) SetDefault(id string) error {
	r.mu.Lock()
	defer r.mu.Unlock()

	if _, ok := r.providers[id]; !ok {
		return fmt.Errorf("provider %s not found", id)
	}
	r.defaultID = id
	return nil
}

// GetModel returns a model from any provider
func (r *DefaultRegistry) GetModel(ctx context.Context, providerID, modelID string) (*types.Model, error) {
	p, ok := r.Get(providerID)
	if !ok {
		return nil, fmt.Errorf("provider %s not found", providerID)
	}
	return p.GetModel(ctx, modelID)
}

// ListModels returns all models from all providers
func (r *DefaultRegistry) ListModels(ctx context.Context) ([]*types.Model, error) {
	r.mu.RLock()
	defer r.mu.RUnlock()

	var allModels []*types.Model
	for _, p := range r.providers {
		models, err := p.ListModels(ctx)
		if err != nil {
			continue // Skip providers with errors
		}
		allModels = append(allModels, models...)
	}
	return allModels, nil
}

// Global registry instance
var globalRegistry = NewRegistry()

// Global returns the global registry instance
func Global() Registry {
	return globalRegistry
}

// RegisterProvider registers a provider to the global registry
func RegisterProvider(p Provider) error {
	return globalRegistry.Register(p)
}

// GetProvider returns a provider from the global registry
func GetProvider(id string) (Provider, bool) {
	return globalRegistry.Get(id)
}

// InitProviderConfig holds configuration for initializing providers (legacy)
type InitProviderConfig struct {
	Anthropic *AnthropicConfig `json:"anthropic,omitempty"`
	OpenAI    *OpenAIConfig    `json:"openai,omitempty"`
}

// AnthropicConfig holds Anthropic-specific configuration
type AnthropicConfig struct {
	APIKey  string `json:"api_key,omitempty"`
	BaseURL string `json:"base_url,omitempty"`
}

// OpenAIConfig holds OpenAI-specific configuration
type OpenAIConfig struct {
	APIKey       string `json:"api_key,omitempty"`
	BaseURL      string `json:"base_url,omitempty"`
	Organization string `json:"organization,omitempty"`
}

// InitFromEnv initializes providers from environment variables
func InitFromEnv() error {
	// Check for Anthropic
	if apiKey := os.Getenv("ANTHROPIC_API_KEY"); apiKey != "" {
		// Import will be done by the caller
		// This function just checks availability
	}

	// Check for OpenAI
	if apiKey := os.Getenv("OPENAI_API_KEY"); apiKey != "" {
		// Import will be done by the caller
	}

	return nil
}
