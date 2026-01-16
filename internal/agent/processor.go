// Package agent provides session processing functionality
package agent

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"sync"

	"github.com/anthropics/opencode/internal/bus"
	"github.com/anthropics/opencode/internal/message"
	"github.com/anthropics/opencode/internal/tool"
	"github.com/anthropics/opencode/pkg/types"
)

// SessionProcessor handles streaming response processing
type SessionProcessor struct {
	sessionID      types.SessionID
	messageID      types.MessageID
	agentName      string
	messageService *message.DefaultService
	toolRegistry   *tool.DefaultRegistry
	eventBus       *bus.EventBus

	mu             sync.Mutex
	textContent    strings.Builder
	reasoningContent strings.Builder
	toolCalls      []ToolCall
	currentToolCall *ToolCall
	toolCallArgs   strings.Builder
	usage          *UsageInfo
	finishReason   string
	parts          []*types.Part
}

// ProcessorOptions contains options for creating a processor
type ProcessorOptions struct {
	SessionID      types.SessionID
	MessageID      types.MessageID
	AgentName      string
	MessageService *message.DefaultService
	ToolRegistry   *tool.DefaultRegistry
	EventBus       *bus.EventBus
}

// NewSessionProcessor creates a new session processor
func NewSessionProcessor(opts ProcessorOptions) *SessionProcessor {
	if opts.MessageService == nil {
		opts.MessageService = message.Global()
	}
	if opts.ToolRegistry == nil {
		opts.ToolRegistry = tool.Global()
	}
	if opts.EventBus == nil {
		opts.EventBus = bus.Global()
	}

	return &SessionProcessor{
		sessionID:      opts.SessionID,
		messageID:      opts.MessageID,
		agentName:      opts.AgentName,
		messageService: opts.MessageService,
		toolRegistry:   opts.ToolRegistry,
		eventBus:       opts.EventBus,
		usage:          &UsageInfo{},
	}
}

// Process processes a stream of events
func (p *SessionProcessor) Process(ctx context.Context, events <-chan StreamEvent) (*StepResult, error) {
	for event := range events {
		select {
		case <-ctx.Done():
			return nil, ctx.Err()
		default:
		}

		if err := p.handleEvent(ctx, event); err != nil {
			return nil, err
		}
	}

	return p.buildResult()
}

// handleEvent handles a single stream event
func (p *SessionProcessor) handleEvent(ctx context.Context, event StreamEvent) error {
	p.mu.Lock()
	defer p.mu.Unlock()

	switch event.Type {
	case EventTextDelta:
		p.textContent.WriteString(event.Delta)
		// Update message part in real-time
		p.updateTextPart(ctx)
		// Publish event
		p.eventBus.Publish("message.part.delta", PartDeltaEvent{
			SessionID: p.sessionID,
			MessageID: p.messageID,
			Type:      "text",
			Delta:     event.Delta,
		})

	case EventReasoningDelta:
		p.reasoningContent.WriteString(event.Delta)
		// Publish event
		p.eventBus.Publish("message.part.delta", PartDeltaEvent{
			SessionID: p.sessionID,
			MessageID: p.messageID,
			Type:      "reasoning",
			Delta:     event.Delta,
		})

	case EventToolCallStart:
		if event.ToolCall != nil {
			p.currentToolCall = &ToolCall{
				ID:   event.ToolCall.ID,
				Type: event.ToolCall.Type,
				Function: ToolCallFunction{
					Name: event.ToolCall.Function.Name,
				},
			}
			p.toolCallArgs.Reset()
		}

	case EventToolCallDelta:
		p.toolCallArgs.WriteString(event.Delta)

	case EventToolCallEnd:
		if p.currentToolCall != nil {
			p.currentToolCall.Function.Arguments = p.toolCallArgs.String()
			p.toolCalls = append(p.toolCalls, *p.currentToolCall)
			// Add tool call part
			p.addToolCallPart(ctx, p.currentToolCall)
			p.currentToolCall = nil
			p.toolCallArgs.Reset()
		}

	case EventUsage:
		if event.Usage != nil {
			p.usage.InputTokens += event.Usage.InputTokens
			p.usage.OutputTokens += event.Usage.OutputTokens
			p.usage.ReasoningTokens += event.Usage.ReasoningTokens
			p.usage.CacheReadTokens += event.Usage.CacheReadTokens
			p.usage.CacheWriteTokens += event.Usage.CacheWriteTokens
			p.usage.TotalTokens = p.usage.InputTokens + p.usage.OutputTokens
		}

	case EventError:
		return fmt.Errorf("stream error: %s", event.Error)

	case EventDone:
		if event.Metadata != nil {
			if fr, ok := event.Metadata["finish_reason"].(string); ok {
				p.finishReason = fr
			}
		}
		// Finalize message
		p.finalizeMessage(ctx)
	}

	return nil
}

// updateTextPart updates or creates the text part
func (p *SessionProcessor) updateTextPart(ctx context.Context) {
	content := p.textContent.String()
	if content == "" {
		return
	}

	// Find existing text part or create new one
	var textPartID types.PartID
	for _, part := range p.parts {
		if part.Type == types.PartTypeText {
			textPartID = part.ID
			break
		}
	}

	if textPartID == "" {
		// Create new text part
		part := &types.Part{
			Type:    types.PartTypeText,
			Content: content,
		}
		if err := p.messageService.AddPart(ctx, p.messageID, part); err == nil {
			p.parts = append(p.parts, part)
		}
	} else {
		// Update existing part
		p.messageService.UpdatePart(ctx, textPartID, message.PartUpdate{
			Content: content,
		})
	}
}

// addToolCallPart adds a tool call part to the message
func (p *SessionProcessor) addToolCallPart(ctx context.Context, tc *ToolCall) {
	argsJSON := tc.Function.Arguments

	part := &types.Part{
		Type:    types.PartTypeToolCall,
		Content: fmt.Sprintf("Tool: %s\nArguments: %s", tc.Function.Name, argsJSON),
		Meta: map[string]interface{}{
			"toolCallID": tc.ID,
			"toolName":   tc.Function.Name,
			"arguments":  argsJSON,
		},
	}

	if err := p.messageService.AddPart(ctx, p.messageID, part); err == nil {
		p.parts = append(p.parts, part)
	}

	// Publish tool call event
	p.eventBus.Publish("message.tool_call", ToolCallEvent{
		SessionID:  p.sessionID,
		MessageID:  p.messageID,
		ToolCallID: tc.ID,
		ToolName:   tc.Function.Name,
		Arguments:  argsJSON,
	})
}

// finalizeMessage finalizes the message after streaming completes
func (p *SessionProcessor) finalizeMessage(ctx context.Context) {
	// Add reasoning part if present
	if p.reasoningContent.Len() > 0 {
		part := &types.Part{
			Type:    types.PartTypeReasoning,
			Content: p.reasoningContent.String(),
		}
		p.messageService.AddPart(ctx, p.messageID, part)
	}

	// Update message status
	status := types.StatusDone
	p.messageService.Update(ctx, p.messageID, message.UpdateOptions{
		Status: &status,
	})
}

// buildResult builds the step result
func (p *SessionProcessor) buildResult() (*StepResult, error) {
	finishReason := p.finishReason
	if finishReason == "" {
		if len(p.toolCalls) > 0 {
			finishReason = "tool_use"
		} else {
			finishReason = "stop"
		}
	}

	return &StepResult{
		FinishReason: finishReason,
		Content:      p.textContent.String(),
		ToolCalls:    p.toolCalls,
		Usage:        p.usage,
	}, nil
}

// PartDeltaEvent represents a part delta event
type PartDeltaEvent struct {
	SessionID types.SessionID `json:"sessionID"`
	MessageID types.MessageID `json:"messageID"`
	Type      string          `json:"type"` // text, reasoning
	Delta     string          `json:"delta"`
}

// ToolCallEvent represents a tool call event
type ToolCallEvent struct {
	SessionID  types.SessionID `json:"sessionID"`
	MessageID  types.MessageID `json:"messageID"`
	ToolCallID string          `json:"toolCallID"`
	ToolName   string          `json:"toolName"`
	Arguments  string          `json:"arguments"`
}

// ToolResultEvent represents a tool result event
type ToolResultEvent struct {
	SessionID  types.SessionID `json:"sessionID"`
	MessageID  types.MessageID `json:"messageID"`
	ToolCallID string          `json:"toolCallID"`
	ToolName   string          `json:"toolName"`
	Output     string          `json:"output"`
	Error      string          `json:"error,omitempty"`
	Duration   int64           `json:"duration"`
}

// ToolExecutor handles tool execution within a processor
type ToolExecutor struct {
	registry     *tool.DefaultRegistry
	messageService *message.DefaultService
	eventBus     *bus.EventBus
	agent        *Info
	sessionID    types.SessionID
}

// NewToolExecutor creates a new tool executor
func NewToolExecutor(registry *tool.DefaultRegistry, messageService *message.DefaultService, eventBus *bus.EventBus, agent *Info, sessionID types.SessionID) *ToolExecutor {
	return &ToolExecutor{
		registry:       registry,
		messageService: messageService,
		eventBus:       eventBus,
		agent:          agent,
		sessionID:      sessionID,
	}
}

// Execute executes a tool call and returns the result
func (e *ToolExecutor) Execute(ctx context.Context, tc ToolCall, messageID types.MessageID) (*types.ToolResult, error) {
	// Parse arguments
	var args map[string]interface{}
	if err := json.Unmarshal([]byte(tc.Function.Arguments), &args); err != nil {
		return &types.ToolResult{
			Success: false,
			Error:   fmt.Sprintf("Failed to parse arguments: %v", err),
		}, nil
	}

	// Create tool context
	toolCtx := &types.ToolContext{
		SessionID: string(e.sessionID),
		MessageID: string(messageID),
		CallID:    tc.ID,
		Agent:     e.agent.Name,
	}

	// Execute tool
	result, err := e.registry.Execute(ctx, tc.Function.Name, args, toolCtx)

	// Publish result event
	output := ""
	if result.Output != nil {
		if s, ok := result.Output.(string); ok {
			output = s
		} else {
			data, _ := json.Marshal(result.Output)
			output = string(data)
		}
	}

	e.eventBus.Publish("message.tool_result", ToolResultEvent{
		SessionID:  e.sessionID,
		MessageID:  messageID,
		ToolCallID: tc.ID,
		ToolName:   tc.Function.Name,
		Output:     output,
		Error:      result.Error,
		Duration:   result.Metadata.Duration,
	})

	return &result, err
}

// AddToolResultPart adds a tool result part to the message
func (e *ToolExecutor) AddToolResultPart(ctx context.Context, messageID types.MessageID, tc ToolCall, result *types.ToolResult) error {
	content := ""
	if result.Output != nil {
		if s, ok := result.Output.(string); ok {
			content = s
		} else {
			data, _ := json.Marshal(result.Output)
			content = string(data)
		}
	}

	if !result.Success && result.Error != "" {
		content = fmt.Sprintf("Error: %s", result.Error)
	}

	part := &types.Part{
		Type:    types.PartTypeToolResult,
		Content: content,
		Meta: map[string]interface{}{
			"toolCallID": tc.ID,
			"toolName":   tc.Function.Name,
			"success":    result.Success,
			"error":      result.Error,
			"duration":   result.Metadata.Duration,
		},
	}

	return e.messageService.AddPart(ctx, messageID, part)
}

// DoomLoopDetector detects infinite tool call loops
type DoomLoopDetector struct {
	mu           sync.Mutex
	recentCalls  []string
	maxRecent    int
	threshold    int
}

// NewDoomLoopDetector creates a new doom loop detector
func NewDoomLoopDetector() *DoomLoopDetector {
	return &DoomLoopDetector{
		recentCalls: make([]string, 0),
		maxRecent:   10,
		threshold:   3,
	}
}

// Check checks if a tool call creates a doom loop
func (d *DoomLoopDetector) Check(toolName string, args string) bool {
	d.mu.Lock()
	defer d.mu.Unlock()

	signature := fmt.Sprintf("%s:%s", toolName, args)

	// Add to recent calls
	d.recentCalls = append(d.recentCalls, signature)
	if len(d.recentCalls) > d.maxRecent {
		d.recentCalls = d.recentCalls[1:]
	}

	// Count occurrences
	count := 0
	for _, call := range d.recentCalls {
		if call == signature {
			count++
		}
	}

	return count >= d.threshold
}

// Reset resets the detector
func (d *DoomLoopDetector) Reset() {
	d.mu.Lock()
	defer d.mu.Unlock()
	d.recentCalls = make([]string, 0)
}
