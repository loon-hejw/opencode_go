// Package config provides configuration management
package config

import (
	"os"
	"path/filepath"
	"sync"

	"github.com/spf13/viper"
)

// Config holds the application configuration
type Config struct {
	// Server configuration
	Server ServerConfig `mapstructure:"server"`

	// Provider configuration
	Providers map[string]ProviderConfig `mapstructure:"providers"`

	// Default provider
	DefaultProvider string `mapstructure:"default_provider"`

	// Default model
	DefaultModel string `mapstructure:"default_model"`

	// Storage path
	StoragePath string `mapstructure:"storage_path"`

	// Log level
	LogLevel string `mapstructure:"log_level"`

	// Paths configuration
	Paths PathsConfig `mapstructure:"paths"`

	// MCP server configurations
	MCP MCPConfig `mapstructure:"mcp"`

	// LSP configuration
	LSP LSPConfig `mapstructure:"lsp"`
}

// ServerConfig holds server configuration
type ServerConfig struct {
	Host     string `mapstructure:"host"`
	Port     int    `mapstructure:"port"`
	Password string `mapstructure:"password,omitempty"`
}

// ProviderConfig holds provider configuration
type ProviderConfig struct {
	APIKey   string `mapstructure:"api_key"`
	Endpoint string `mapstructure:"endpoint"`
	OrgID    string `mapstructure:"org_id"`
}

// PathsConfig holds path configuration
type PathsConfig struct {
	Home      string `mapstructure:"home"`
	State     string `mapstructure:"state"`
	Config    string `mapstructure:"config"`
	Worktree  string `mapstructure:"worktree"`
	Directory string `mapstructure:"directory"`
}

// MCPConfig holds MCP configuration
type MCPConfig struct {
	Servers map[string]MCPServerConfig `mapstructure:"servers"`
}

// MCPServerConfig holds configuration for a single MCP server
type MCPServerConfig struct {
	Type        string            `mapstructure:"type"` // "local" or "remote"
	Command     []string          `mapstructure:"command,omitempty"`
	URL         string            `mapstructure:"url,omitempty"`
	Headers     map[string]string `mapstructure:"headers,omitempty"`
	Environment map[string]string `mapstructure:"environment,omitempty"`
	Enabled     *bool             `mapstructure:"enabled,omitempty"`
	Timeout     int               `mapstructure:"timeout,omitempty"`
}

// LSPConfig holds LSP configuration
type LSPConfig struct {
	Disabled      bool                         `mapstructure:"disabled"`
	ServerConfigs map[string]LSPServerConfig   `mapstructure:"servers"`
}

// LSPServerConfig holds configuration for a custom LSP server
type LSPServerConfig struct {
	Command     []string          `mapstructure:"command"`
	Extensions  []string          `mapstructure:"extensions"`
	RootMarkers []string          `mapstructure:"root_markers"`
	Env         map[string]string `mapstructure:"env"`
	Disabled    bool              `mapstructure:"disabled"`
}

// DefaultConfig returns the default configuration
func DefaultConfig() *Config {
	homeDir, _ := os.UserHomeDir()
	opencodeDir := filepath.Join(homeDir, ".opencode")
	cwd, _ := os.Getwd()

	return &Config{
		Server: ServerConfig{
			Host: "127.0.0.1",
			Port: 8080,
		},
		Providers:       make(map[string]ProviderConfig),
		DefaultProvider: "anthropic",
		DefaultModel:    "claude-3-5-sonnet-20241022",
		StoragePath:     opencodeDir,
		LogLevel:        "info",
		Paths: PathsConfig{
			Home:      opencodeDir,
			State:     filepath.Join(opencodeDir, "state"),
			Config:    filepath.Join(opencodeDir, "config.yaml"),
			Worktree:  filepath.Join(opencodeDir, "worktree"),
			Directory: cwd,
		},
		MCP: MCPConfig{
			Servers: make(map[string]MCPServerConfig),
		},
		LSP: LSPConfig{
			Disabled:      false,
			ServerConfigs: make(map[string]LSPServerConfig),
		},
	}
}

// Load loads configuration from file and environment
func Load(configPath string) (*Config, error) {
	cfg := DefaultConfig()

	v := viper.New()
	v.SetConfigType("yaml")

	// Set config file path
	if configPath != "" {
		v.SetConfigFile(configPath)
	} else {
		// Default config locations
		homeDir, _ := os.UserHomeDir()
		v.AddConfigPath(filepath.Join(homeDir, ".opencode"))
		v.AddConfigPath(".")
		v.SetConfigName("config")
	}

	// Read environment variables
	v.SetEnvPrefix("OPENCODE")
	v.AutomaticEnv()

	// Provider API keys from environment
	v.BindEnv("providers.anthropic.api_key", "ANTHROPIC_API_KEY")
	v.BindEnv("providers.openai.api_key", "OPENAI_API_KEY")
	v.BindEnv("providers.google.api_key", "GOOGLE_API_KEY")

	// Provider endpoints from environment (for custom/proxy endpoints)
	v.BindEnv("providers.anthropic.endpoint", "ANTHROPIC_BASE_URL")
	v.BindEnv("providers.openai.endpoint", "OPENAI_BASE_URL")
	v.BindEnv("providers.google.endpoint", "GOOGLE_BASE_URL")

	// Provider organization IDs
	v.BindEnv("providers.openai.org_id", "OPENAI_ORG_ID")

	// Server settings from environment
	v.BindEnv("server.host", "OPENCODE_SERVER_HOST")
	v.BindEnv("server.port", "OPENCODE_SERVER_PORT")
	v.BindEnv("server.password", "OPENCODE_SERVER_PASSWORD")

	// Try to read config file
	if err := v.ReadInConfig(); err != nil {
		// Config file not found is OK, we'll use defaults + env vars
		if _, ok := err.(viper.ConfigFileNotFoundError); !ok {
			return nil, err
		}
	}

	if err := v.Unmarshal(cfg); err != nil {
		return nil, err
	}

	return cfg, nil
}

// Save saves configuration to file
func (c *Config) Save(path string) error {
	v := viper.New()
	v.SetConfigType("yaml")

	v.Set("server", c.Server)
	v.Set("providers", c.Providers)
	v.Set("default_provider", c.DefaultProvider)
	v.Set("default_model", c.DefaultModel)
	v.Set("storage_path", c.StoragePath)
	v.Set("log_level", c.LogLevel)
	v.Set("paths", c.Paths)

	return v.WriteConfigAs(path)
}

// GetProviderAPIKey returns the API key for a provider
func (c *Config) GetProviderAPIKey(providerID string) string {
	if provider, ok := c.Providers[providerID]; ok {
		return provider.APIKey
	}
	return ""
}

// SetProviderAPIKey sets the API key for a provider
func (c *Config) SetProviderAPIKey(providerID, apiKey string) {
	if c.Providers == nil {
		c.Providers = make(map[string]ProviderConfig)
	}
	provider := c.Providers[providerID]
	provider.APIKey = apiKey
	c.Providers[providerID] = provider
}

// GetProviderEndpoint returns the endpoint for a provider
func (c *Config) GetProviderEndpoint(providerID string) string {
	if provider, ok := c.Providers[providerID]; ok {
		return provider.Endpoint
	}
	return ""
}

// GetProviderOrgID returns the organization ID for a provider
func (c *Config) GetProviderOrgID(providerID string) string {
	if provider, ok := c.Providers[providerID]; ok {
		return provider.OrgID
	}
	return ""
}

// GetProviderConfig returns full provider config
func (c *Config) GetProviderConfig(providerID string) ProviderConfig {
	if provider, ok := c.Providers[providerID]; ok {
		return provider
	}
	return ProviderConfig{}
}

// GetMCPServers returns MCP server configurations in the format expected by mcp.Manager
// Returns map[string]mcp.ServerConfig but using interface{} to avoid import cycle
func (c *Config) GetMCPServers() map[string]MCPServerConfig {
	if c.MCP.Servers == nil {
		return make(map[string]MCPServerConfig)
	}
	return c.MCP.Servers
}

// IsLSPDisabled returns whether LSP is disabled
func (c *Config) IsLSPDisabled() bool {
	return c.LSP.Disabled
}

// GetLSPServerConfigs returns custom LSP server configurations
func (c *Config) GetLSPServerConfigs() map[string]LSPServerConfig {
	if c.LSP.ServerConfigs == nil {
		return make(map[string]LSPServerConfig)
	}
	return c.LSP.ServerConfigs
}

// Global configuration instance
var globalConfig *Config
var globalConfigOnce sync.Once

// Global returns the global configuration
func Global() *Config {
	globalConfigOnce.Do(func() {
		var err error
		globalConfig, err = Load("")
		if err != nil {
			globalConfig = DefaultConfig()
		}
	})
	return globalConfig
}

// SetGlobal sets the global configuration
func SetGlobal(cfg *Config) {
	globalConfig = cfg
}
