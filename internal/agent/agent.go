// Package agent provides AI agent management and execution
package agent

import (
	"context"
	"sync"

	"github.com/anthropics/opencode/pkg/types"
)

// Mode defines the agent operating mode
type Mode string

const (
	// ModePrimary is for top-level agents that directly handle user requests
	ModePrimary Mode = "primary"
	// ModeSubagent is for specialized agents spawned for specific subtasks
	ModeSubagent Mode = "subagent"
	// ModeAll is for custom agents that can be used in any context
	ModeAll Mode = "all"
)

// Info contains agent configuration
type Info struct {
	Name        string                 `json:"name"`
	Description string                 `json:"description,omitempty"`
	Mode        Mode                   `json:"mode"`
	Native      bool                   `json:"native,omitempty"`
	Hidden      bool                   `json:"hidden,omitempty"`
	TopP        *float64               `json:"topP,omitempty"`
	Temperature *float64               `json:"temperature,omitempty"`
	Color       string                 `json:"color,omitempty"`
	Permission  *PermissionRuleset     `json:"permission,omitempty"`
	Model       *ModelRef              `json:"model,omitempty"`
	Prompt      string                 `json:"prompt,omitempty"`
	Options     map[string]interface{} `json:"options,omitempty"`
	Steps       int                    `json:"steps,omitempty"`
	Tools       []string               `json:"tools,omitempty"`
}

// ModelRef references a specific model
type ModelRef struct {
	ProviderID string `json:"providerID"`
	ModelID    string `json:"modelID"`
}

// PermissionRuleset defines agent permissions
type PermissionRuleset struct {
	Rules   []PermissionRule `json:"rules,omitempty"`
	Default PermissionAction `json:"default,omitempty"`
}

// PermissionRule defines a single permission rule
type PermissionRule struct {
	Tool       string           `json:"tool,omitempty"`
	Path       string           `json:"path,omitempty"`
	Action     PermissionAction `json:"action"`
	Conditions []string         `json:"conditions,omitempty"`
}

// PermissionAction defines what action to take
type PermissionAction string

const (
	ActionAllow PermissionAction = "allow"
	ActionDeny  PermissionAction = "deny"
	ActionAsk   PermissionAction = "ask"
)

// ExecutionState tracks agent execution state
type ExecutionState struct {
	SessionID   types.SessionID `json:"sessionID"`
	AgentName   string          `json:"agentName"`
	Step        int             `json:"step"`
	TotalTokens int             `json:"totalTokens"`
	TotalCost   float64         `json:"totalCost"`
	Status      ExecutionStatus `json:"status"`
	Error       string          `json:"error,omitempty"`
}

// ExecutionStatus defines agent execution status
type ExecutionStatus string

const (
	StatusPending   ExecutionStatus = "pending"
	StatusRunning   ExecutionStatus = "running"
	StatusCompleted ExecutionStatus = "completed"
	StatusError     ExecutionStatus = "error"
	StatusAborted   ExecutionStatus = "aborted"
)

// ExecutionResult contains the result of agent execution
type ExecutionResult struct {
	Success      bool                       `json:"success"`
	FinishReason string                     `json:"finishReason"` // stop, tool-calls, length, etc.
	Messages     []*types.MessageWithParts  `json:"messages,omitempty"`
	Usage        *UsageInfo                 `json:"usage,omitempty"`
	Error        string                     `json:"error,omitempty"`
}

// UsageInfo tracks token and cost usage
type UsageInfo struct {
	InputTokens     int     `json:"inputTokens"`
	OutputTokens    int     `json:"outputTokens"`
	ReasoningTokens int     `json:"reasoningTokens,omitempty"`
	CacheReadTokens int     `json:"cacheReadTokens,omitempty"`
	CacheWriteTokens int    `json:"cacheWriteTokens,omitempty"`
	TotalTokens     int     `json:"totalTokens"`
	Cost            float64 `json:"cost"`
}

// StreamInput contains input for agent streaming
type StreamInput struct {
	SessionID types.SessionID
	UserMsg   *types.Message
	Agent     *Info
	Model     *types.Model
	System    []string
	Messages  []ModelMessage
	Tools     map[string]*types.Tool
	Abort     context.Context
}

// ModelMessage represents a message for the model
type ModelMessage struct {
	Role       string                 `json:"role"` // user, assistant, system
	Content    interface{}            `json:"content"`
	ToolCalls  []ToolCall             `json:"tool_calls,omitempty"`
	ToolCallID string                 `json:"tool_call_id,omitempty"`
	Name       string                 `json:"name,omitempty"`
}

// ToolCall represents a tool call from the model
type ToolCall struct {
	ID       string                 `json:"id"`
	Type     string                 `json:"type"` // function
	Function ToolCallFunction       `json:"function"`
}

// ToolCallFunction represents the function part of a tool call
type ToolCallFunction struct {
	Name      string `json:"name"`
	Arguments string `json:"arguments"`
}

// StreamEvent represents a streaming event
type StreamEvent struct {
	Type      StreamEventType        `json:"type"`
	Delta     string                 `json:"delta,omitempty"`
	ToolCall  *ToolCall              `json:"toolCall,omitempty"`
	Usage     *UsageInfo             `json:"usage,omitempty"`
	Error     string                 `json:"error,omitempty"`
	Metadata  map[string]interface{} `json:"metadata,omitempty"`
}

// StreamEventType defines stream event types
type StreamEventType string

const (
	EventTextDelta       StreamEventType = "text_delta"
	EventReasoningDelta  StreamEventType = "reasoning_delta"
	EventToolCallStart   StreamEventType = "tool_call_start"
	EventToolCallDelta   StreamEventType = "tool_call_delta"
	EventToolCallEnd     StreamEventType = "tool_call_end"
	EventToolResult      StreamEventType = "tool_result"
	EventUsage           StreamEventType = "usage"
	EventError           StreamEventType = "error"
	EventDone            StreamEventType = "done"
)

// SubtaskRequest contains data for spawning a subtask
type SubtaskRequest struct {
	Description   string `json:"description"`
	Prompt        string `json:"prompt"`
	SubagentType  string `json:"subagent_type"`
	SessionID     string `json:"session_id,omitempty"` // Resume session
	Command       string `json:"command,omitempty"`
	RunInBackground bool `json:"run_in_background,omitempty"`
}

// SubtaskResult contains the result of a subtask
type SubtaskResult struct {
	Success   bool   `json:"success"`
	SessionID string `json:"sessionID"`
	AgentID   string `json:"agentID"`
	Output    string `json:"output,omitempty"`
	Error     string `json:"error,omitempty"`
}

// Registry manages agent registration and retrieval
type Registry struct {
	mu     sync.RWMutex
	agents map[string]*Info
	defaultAgent string
}

// global registry instance
var (
	globalRegistry     *Registry
	globalRegistryOnce sync.Once
)

// Global returns the global agent registry
func Global() *Registry {
	globalRegistryOnce.Do(func() {
		globalRegistry = NewRegistry()
		globalRegistry.RegisterBuiltinAgents()
	})
	return globalRegistry
}

// NewRegistry creates a new agent registry
func NewRegistry() *Registry {
	return &Registry{
		agents: make(map[string]*Info),
		defaultAgent: "default",
	}
}

// Register registers an agent
func (r *Registry) Register(agent *Info) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.agents[agent.Name] = agent
	return nil
}

// Get returns an agent by name
func (r *Registry) Get(name string) (*Info, bool) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	agent, ok := r.agents[name]
	return agent, ok
}

// List returns all registered agents
func (r *Registry) List() []*Info {
	r.mu.RLock()
	defer r.mu.RUnlock()

	agents := make([]*Info, 0, len(r.agents))
	for _, agent := range r.agents {
		agents = append(agents, agent)
	}
	return agents
}

// ListByMode returns agents filtered by mode
func (r *Registry) ListByMode(mode Mode) []*Info {
	r.mu.RLock()
	defer r.mu.RUnlock()

	var agents []*Info
	for _, agent := range r.agents {
		if agent.Mode == mode || agent.Mode == ModeAll {
			agents = append(agents, agent)
		}
	}
	return agents
}

// Default returns the default agent name
func (r *Registry) Default() string {
	r.mu.RLock()
	defer r.mu.RUnlock()
	return r.defaultAgent
}

// SetDefault sets the default agent
func (r *Registry) SetDefault(name string) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.defaultAgent = name
}

// RegisterBuiltinAgents registers all built-in agents
func (r *Registry) RegisterBuiltinAgents() {
	// Default agent - general purpose
	r.Register(&Info{
		Name:        "default",
		Description: "Default AI assistant for general coding tasks",
		Mode:        ModePrimary,
		Native:      true,
		Permission:  defaultPermissions(),
	})

	// Build agent - executes build operations
	r.Register(&Info{
		Name:        "build",
		Description: "Executes build operations with plan and question permissions",
		Mode:        ModePrimary,
		Native:      true,
		Permission:  buildPermissions(),
	})

	// Plan agent - manages planning
	r.Register(&Info{
		Name:        "plan",
		Description: "Manages planning with restricted edit permissions",
		Mode:        ModePrimary,
		Native:      true,
		Permission:  planPermissions(),
	})

	// General subagent - multi-step task executor
	r.Register(&Info{
		Name:        "general-purpose",
		Description: "General-purpose agent for multi-step tasks",
		Mode:        ModeSubagent,
		Native:      true,
		Permission:  generalPermissions(),
	})

	// Explore agent - fast codebase exploration
	r.Register(&Info{
		Name:        "Explore",
		Description: "Fast agent for exploring codebases with read-only access",
		Mode:        ModeSubagent,
		Native:      true,
		Permission:  explorePermissions(),
		Tools:       []string{"Grep", "Glob", "Read", "Bash"},
	})

	// Compaction agent - summarizes session history
	r.Register(&Info{
		Name:        "compaction",
		Description: "Summarizes session history when context overflows",
		Mode:        ModePrimary,
		Native:      true,
		Hidden:      true,
	})

	// Title agent - auto-generates session titles
	r.Register(&Info{
		Name:        "title",
		Description: "Auto-generates session titles",
		Mode:        ModePrimary,
		Native:      true,
		Hidden:      true,
	})

	// Summary agent - summarizes session activities
	r.Register(&Info{
		Name:        "summary",
		Description: "Summarizes session activities",
		Mode:        ModePrimary,
		Native:      true,
		Hidden:      true,
	})
}

// Permission helpers

func defaultPermissions() *PermissionRuleset {
	return &PermissionRuleset{
		Default: ActionAsk,
		Rules: []PermissionRule{
			{Tool: "Read", Action: ActionAllow},
			{Tool: "Glob", Action: ActionAllow},
			{Tool: "Grep", Action: ActionAllow},
		},
	}
}

func buildPermissions() *PermissionRuleset {
	return &PermissionRuleset{
		Default: ActionAsk,
		Rules: []PermissionRule{
			{Tool: "Read", Action: ActionAllow},
			{Tool: "Glob", Action: ActionAllow},
			{Tool: "Grep", Action: ActionAllow},
			{Tool: "Bash", Action: ActionAsk},
			{Tool: "Edit", Action: ActionAsk},
			{Tool: "Write", Action: ActionAsk},
		},
	}
}

func planPermissions() *PermissionRuleset {
	return &PermissionRuleset{
		Default: ActionDeny,
		Rules: []PermissionRule{
			{Tool: "Read", Action: ActionAllow},
			{Tool: "Glob", Action: ActionAllow},
			{Tool: "Grep", Action: ActionAllow},
			{Tool: "Edit", Path: ".opencode/plans/*.md", Action: ActionAllow},
			{Tool: "Write", Path: ".opencode/plans/*.md", Action: ActionAllow},
		},
	}
}

func generalPermissions() *PermissionRuleset {
	return &PermissionRuleset{
		Default: ActionAsk,
		Rules: []PermissionRule{
			{Tool: "Read", Action: ActionAllow},
			{Tool: "Glob", Action: ActionAllow},
			{Tool: "Grep", Action: ActionAllow},
			{Tool: "TodoRead", Action: ActionDeny},
			{Tool: "TodoWrite", Action: ActionDeny},
		},
	}
}

func explorePermissions() *PermissionRuleset {
	return &PermissionRuleset{
		Default: ActionDeny,
		Rules: []PermissionRule{
			{Tool: "Read", Action: ActionAllow},
			{Tool: "Glob", Action: ActionAllow},
			{Tool: "Grep", Action: ActionAllow},
			{Tool: "Bash", Action: ActionAllow, Conditions: []string{"read-only"}},
		},
	}
}
