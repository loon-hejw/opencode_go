// Package agent provides the Task tool for spawning subagents
package agent

import (
	"context"
	"encoding/json"
	"fmt"

	"github.com/anthropics/opencode/internal/session"
	"github.com/anthropics/opencode/pkg/types"
)

// TaskToolInput defines the input for the Task tool
type TaskToolInput struct {
	Description     string `json:"description"`
	Prompt          string `json:"prompt"`
	SubagentType    string `json:"subagent_type"`
	Resume          string `json:"resume,omitempty"`       // Agent ID to resume
	RunInBackground bool   `json:"run_in_background,omitempty"`
	Model           string `json:"model,omitempty"`        // Optional model override
	MaxTurns        int    `json:"max_turns,omitempty"`    // Max iterations
}

// TaskToolResult contains the result of a Task tool execution
type TaskToolResult struct {
	Success   bool   `json:"success"`
	AgentID   string `json:"agentID"`
	SessionID string `json:"sessionID"`
	Output    string `json:"output,omitempty"`
	Error     string `json:"error,omitempty"`
}

// TaskTool creates the Task tool definition
func TaskTool() *types.Tool {
	return &types.Tool{
		ID:       "task",
		Name:     "Task",
		Category: types.CategoryExecution,
		Description: `Launch a new agent to handle complex, multi-step tasks autonomously.

The Task tool launches specialized agents (subprocesses) that autonomously handle complex tasks.

Available agent types:
- general-purpose: General-purpose agent for researching complex questions, searching for code, and executing multi-step tasks
- Explore: Fast agent specialized for exploring codebases. Use this when you need to quickly find files, search code, or answer questions about the codebase

Usage notes:
- Always include a short description (3-5 words) summarizing what the agent will do
- Launch multiple agents concurrently whenever possible
- Provide clear, detailed prompts so the agent can work autonomously`,
		InputSchema: map[string]interface{}{
			"type": "object",
			"properties": map[string]interface{}{
				"description": map[string]interface{}{
					"type":        "string",
					"description": "A short (3-5 word) description of the task",
				},
				"prompt": map[string]interface{}{
					"type":        "string",
					"description": "The task for the agent to perform",
				},
				"subagent_type": map[string]interface{}{
					"type":        "string",
					"description": "The type of specialized agent to use for this task",
					"enum":        []string{"general-purpose", "Explore"},
				},
				"resume": map[string]interface{}{
					"type":        "string",
					"description": "Optional agent ID to resume from",
				},
				"run_in_background": map[string]interface{}{
					"type":        "boolean",
					"description": "Set to true to run this agent in the background",
				},
				"model": map[string]interface{}{
					"type":        "string",
					"description": "Optional model to use for this agent",
					"enum":        []string{"sonnet", "opus", "haiku"},
				},
				"max_turns": map[string]interface{}{
					"type":        "integer",
					"description": "Maximum number of agentic turns before stopping",
				},
			},
			"required": []string{"description", "prompt", "subagent_type"},
		},
		Handler: TaskToolHandler,
	}
}

// TaskToolHandler handles the Task tool execution
func TaskToolHandler(ctx context.Context, input map[string]interface{}, toolCtx *types.ToolContext) (types.ToolResult, error) {
	// Parse input
	inputJSON, err := json.Marshal(input)
	if err != nil {
		return types.ToolResult{
			Success: false,
			Error:   fmt.Sprintf("Failed to marshal input: %v", err),
		}, nil
	}

	var taskInput TaskToolInput
	if err := json.Unmarshal(inputJSON, &taskInput); err != nil {
		return types.ToolResult{
			Success: false,
			Error:   fmt.Sprintf("Failed to parse input: %v", err),
		}, nil
	}

	// Validate subagent type
	registry := Global()
	agent, ok := registry.Get(taskInput.SubagentType)
	if !ok {
		return types.ToolResult{
			Success: false,
			Error:   fmt.Sprintf("Unknown subagent type: %s", taskInput.SubagentType),
		}, nil
	}

	// Check if agent is a subagent
	if agent.Mode != ModeSubagent && agent.Mode != ModeAll {
		return types.ToolResult{
			Success: false,
			Error:   fmt.Sprintf("Agent %s is not available as a subagent", taskInput.SubagentType),
		}, nil
	}

	// Create child session
	sessionSvc := session.Global()
	parentSessionID := types.SessionID(toolCtx.SessionID)

	childSession, err := sessionSvc.Create(ctx, session.CreateOptions{
		Directory: "", // Inherit from parent
		Title:     taskInput.Description,
		ParentID:  &parentSessionID,
	})
	if err != nil {
		return types.ToolResult{
			Success: false,
			Error:   fmt.Sprintf("Failed to create child session: %v", err),
		}, nil
	}

	// Execute subagent
	executor := GlobalExecutor()

	maxTurns := taskInput.MaxTurns
	if maxTurns == 0 {
		maxTurns = 20 // Default for subagents
	}

	// Set steps limit on agent
	agentCopy := *agent
	agentCopy.Steps = maxTurns

	result, err := executor.Prompt(ctx, PromptInput{
		SessionID: childSession.ID,
		Content:   taskInput.Prompt,
		AgentName: taskInput.SubagentType,
	})

	if err != nil {
		return types.ToolResult{
			Success: false,
			Error:   fmt.Sprintf("Subagent execution failed: %v", err),
			Output: &TaskToolResult{
				Success:   false,
				AgentID:   taskInput.SubagentType,
				SessionID: string(childSession.ID),
				Error:     err.Error(),
			},
		}, nil
	}

	// Build output
	output := fmt.Sprintf("Task completed by %s agent. Session: %s", taskInput.SubagentType, childSession.ID)
	if result.FinishReason == "max_steps" {
		output += "\nNote: Agent reached maximum steps limit."
	}

	return types.ToolResult{
		Success: result.Success,
		Output: &TaskToolResult{
			Success:   result.Success,
			AgentID:   taskInput.SubagentType,
			SessionID: string(childSession.ID),
			Output:    output,
		},
		Metadata: types.ToolMetadata{
			TokensUsed: result.Usage.TotalTokens,
		},
	}, nil
}

// SubtaskPart represents a subtask part in a message
type SubtaskPart struct {
	Type        string `json:"type"` // "subtask"
	Prompt      string `json:"prompt"`
	Description string `json:"description"`
	Agent       string `json:"agent"`
	Command     string `json:"command,omitempty"`
	SessionID   string `json:"sessionID,omitempty"`
	Status      string `json:"status,omitempty"` // pending, running, completed, error
}

// CreateSubtaskPart creates a subtask part
func CreateSubtaskPart(req SubtaskRequest, sessionID string) *types.Part {
	return &types.Part{
		Type:    "subtask",
		Content: req.Description,
		Meta: map[string]interface{}{
			"prompt":      req.Prompt,
			"description": req.Description,
			"agent":       req.SubagentType,
			"command":     req.Command,
			"sessionID":   sessionID,
			"status":      "pending",
		},
	}
}

// GetSubagentTypes returns available subagent types for the Task tool
func GetSubagentTypes() []AgentTypeInfo {
	registry := Global()
	var types []AgentTypeInfo

	for _, agent := range registry.List() {
		if agent.Mode == ModeSubagent || agent.Mode == ModeAll {
			types = append(types, AgentTypeInfo{
				Name:        agent.Name,
				Description: agent.Description,
				Tools:       agent.Tools,
			})
		}
	}

	return types
}

// AgentTypeInfo contains information about an agent type
type AgentTypeInfo struct {
	Name        string   `json:"name"`
	Description string   `json:"description"`
	Tools       []string `json:"tools,omitempty"`
}
