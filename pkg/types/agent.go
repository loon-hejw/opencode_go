// Package types defines agent and model types
package types

// AgentMode defines when an agent can be used
type AgentMode string

const (
	AgentModeSubagent AgentMode = "subagent"
	AgentModePrimary  AgentMode = "primary"
	AgentModeAll      AgentMode = "all"
)

// Agent represents an AI agent configuration
type Agent struct {
	ID          AgentID            `json:"id"`
	Name        string             `json:"name"`
	Description string             `json:"description,omitempty"`
	Mode        AgentMode          `json:"mode"`
	Native      bool               `json:"native"`
	Model       *ModelConfig       `json:"model,omitempty"`
	Prompt      string             `json:"prompt,omitempty"`
	Temperature *float64           `json:"temperature,omitempty"`
	TopP        *float64           `json:"topP,omitempty"`
	Permission  *PermissionRuleset `json:"permission,omitempty"`
}

// ModelConfig contains model-specific configuration for an agent
type ModelConfig struct {
	Provider string `json:"provider"`
	ModelID  string `json:"model"`
}

// PermissionRule defines a permission setting
type PermissionRule string

const (
	PermissionAllow PermissionRule = "allow"
	PermissionDeny  PermissionRule = "deny"
	PermissionAsk   PermissionRule = "ask"
)

// PermissionRuleset defines permissions for various operations
type PermissionRuleset struct {
	Default           PermissionRule            `json:"*,omitempty"`
	Read              map[string]PermissionRule `json:"read,omitempty"`
	Edit              map[string]PermissionRule `json:"edit,omitempty"`
	Bash              map[string]PermissionRule `json:"bash,omitempty"`
	ExternalDirectory map[string]PermissionRule `json:"external_directory,omitempty"`
	Question          PermissionRule            `json:"question,omitempty"`
	PlanEnter         PermissionRule            `json:"plan_enter,omitempty"`
	PlanExit          PermissionRule            `json:"plan_exit,omitempty"`
}
