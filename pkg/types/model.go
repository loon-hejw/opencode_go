// Package types defines model and provider types
package types

import "time"

// ModelStatus defines the status of a model
type ModelStatus string

const (
	ModelStatusActive     ModelStatus = "active"
	ModelStatusBeta       ModelStatus = "beta"
	ModelStatusAlpha      ModelStatus = "alpha"
	ModelStatusDeprecated ModelStatus = "deprecated"
)

// ProviderSource defines where provider config comes from
type ProviderSource string

const (
	ProviderSourceEnv    ProviderSource = "env"
	ProviderSourceConfig ProviderSource = "config"
	ProviderSourceCustom ProviderSource = "custom"
	ProviderSourceAPI    ProviderSource = "api"
)

// Modalities defines supported input/output modalities
type Modalities struct {
	Text  bool `json:"text"`
	Audio bool `json:"audio"`
	Image bool `json:"image"`
	Video bool `json:"video"`
	PDF   bool `json:"pdf"`
}

// InterleaveConfig defines reasoning content interleaving
type InterleaveConfig struct {
	Field string `json:"field"` // "reasoning_content" or "reasoning_details"
}

// Capabilities defines model capabilities
type Capabilities struct {
	Temperature bool              `json:"temperature"`
	Reasoning   bool              `json:"reasoning"`
	Attachment  bool              `json:"attachment"`
	ToolCall    bool              `json:"toolcall"`
	Input       Modalities        `json:"input"`
	Output      Modalities        `json:"output"`
	Interleaved *InterleaveConfig `json:"interleaved,omitempty"`
}

// CostInfo defines model pricing (per 1M tokens in USD)
type CostInfo struct {
	Input  float64    `json:"input"`
	Output float64    `json:"output"`
	Cache  *CacheCost `json:"cache,omitempty"`
}

// CacheCost defines cache pricing
type CacheCost struct {
	Read  float64 `json:"read"`
	Write float64 `json:"write"`
}

// LimitInfo defines model limits
type LimitInfo struct {
	Context int `json:"context"` // Context window size
	Output  int `json:"output"`  // Max output tokens
}

// APIInfo defines API endpoint information
type APIInfo struct {
	ID  string `json:"id"`  // Model ID in the API
	URL string `json:"url"` // API endpoint URL
	SDK string `json:"sdk"` // SDK identifier (e.g., "anthropic", "openai")
}

// Model represents a complete AI model definition
type Model struct {
	ID           string                            `json:"id"`
	ProviderID   string                            `json:"providerID"`
	API          APIInfo                           `json:"api"`
	Name         string                            `json:"name"`
	Family       string                            `json:"family,omitempty"`
	Capabilities Capabilities                      `json:"capabilities"`
	Cost         CostInfo                          `json:"cost"`
	Limit        LimitInfo                         `json:"limit"`
	Status       ModelStatus                       `json:"status"`
	Options      map[string]interface{}            `json:"options,omitempty"`
	Headers      map[string]string                 `json:"headers,omitempty"`
	ReleaseDate  time.Time                         `json:"releaseDate"`
	Variants     map[string]map[string]interface{} `json:"variants,omitempty"`
}

// ProviderInfo represents provider metadata
type ProviderInfo struct {
	ID      string                 `json:"id"`
	Name    string                 `json:"name"`
	Source  ProviderSource         `json:"source"`
	EnvVars []string               `json:"env"`
	APIKey  string                 `json:"apiKey,omitempty"`
	Options map[string]interface{} `json:"options,omitempty"`
	Models  map[string]*Model      `json:"models"`
}

// DefaultModalities returns default text-only modalities
func DefaultModalities() Modalities {
	return Modalities{
		Text:  true,
		Audio: false,
		Image: false,
		Video: false,
		PDF:   false,
	}
}

// DefaultCapabilities returns default model capabilities
func DefaultCapabilities() Capabilities {
	return Capabilities{
		Temperature: true,
		Reasoning:   false,
		Attachment:  false,
		ToolCall:    true,
		Input:       DefaultModalities(),
		Output:      DefaultModalities(),
	}
}
