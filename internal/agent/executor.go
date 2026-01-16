// Package agent provides agent execution logic
package agent

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"sync"

	"github.com/anthropics/opencode/internal/bus"
	"github.com/anthropics/opencode/internal/config"
	"github.com/anthropics/opencode/internal/message"
	"github.com/anthropics/opencode/internal/provider"
	"github.com/anthropics/opencode/internal/session"
	"github.com/anthropics/opencode/internal/tool"
	"github.com/anthropics/opencode/pkg/types"
)

// Executor handles agent execution
type Executor struct {
	registry       *Registry
	sessionService *session.DefaultService
	messageService *message.DefaultService
	toolRegistry   *tool.DefaultRegistry
	providerMgr    *provider.Manager
	config         *config.Config
	eventBus       *bus.EventBus

	mu               sync.RWMutex
	activeExecutions map[types.SessionID]*ExecutionState
}

// ExecutorOptions contains options for creating an executor
type ExecutorOptions struct {
	Registry       *Registry
	SessionService *session.DefaultService
	MessageService *message.DefaultService
	ToolRegistry   *tool.DefaultRegistry
	ProviderMgr    *provider.Manager
	Config         *config.Config
	EventBus       *bus.EventBus
}

// NewExecutor creates a new agent executor
func NewExecutor(opts ExecutorOptions) *Executor {
	if opts.Registry == nil {
		opts.Registry = Global()
	}
	if opts.SessionService == nil {
		opts.SessionService = session.Global()
	}
	if opts.MessageService == nil {
		opts.MessageService = message.Global()
	}
	if opts.ToolRegistry == nil {
		opts.ToolRegistry = tool.Global()
	}
	if opts.EventBus == nil {
		opts.EventBus = bus.Global()
	}
	if opts.Config == nil {
		opts.Config = config.Global()
	}

	return &Executor{
		registry:         opts.Registry,
		sessionService:   opts.SessionService,
		messageService:   opts.MessageService,
		toolRegistry:     opts.ToolRegistry,
		providerMgr:      opts.ProviderMgr,
		config:           opts.Config,
		eventBus:         opts.EventBus,
		activeExecutions: make(map[types.SessionID]*ExecutionState),
	}
}

// PromptInput contains input for agent prompting
type PromptInput struct {
	SessionID types.SessionID
	Content   string
	AgentName string
	Model     *ModelRef
	Abort     context.Context
}

// Prompt starts an agent prompt session
func (e *Executor) Prompt(ctx context.Context, input PromptInput) (*ExecutionResult, error) {
	// Get or create session
	sess, err := e.sessionService.Get(ctx, input.SessionID)
	if err != nil {
		return nil, fmt.Errorf("executor: get session failed: %w", err)
	}

	// Get agent
	agentName := input.AgentName
	if agentName == "" {
		agentName = e.registry.Default()
	}

	agent, ok := e.registry.Get(agentName)
	if !ok {
		return nil, fmt.Errorf("executor: agent %s not found", agentName)
	}

	// Create user message
	userMsg, err := e.messageService.Create(ctx, message.CreateOptions{
		SessionID: input.SessionID,
		Role:      types.RoleUser,
		Content:   input.Content,
	})
	if err != nil {
		return nil, fmt.Errorf("executor: create user message failed: %w", err)
	}

	// Initialize execution state
	state := &ExecutionState{
		SessionID: input.SessionID,
		AgentName: agentName,
		Step:      0,
		Status:    StatusRunning,
	}

	e.mu.Lock()
	e.activeExecutions[input.SessionID] = state
	e.mu.Unlock()

	defer func() {
		e.mu.Lock()
		delete(e.activeExecutions, input.SessionID)
		e.mu.Unlock()
	}()

	// Publish execution started event
	e.eventBus.Publish("agent.execution.started", ExecutionEvent{
		Type:      "started",
		SessionID: input.SessionID,
		AgentName: agentName,
	})

	// Run agent loop
	result, err := e.loop(ctx, sess, agent, userMsg, state)

	// Publish execution completed event
	eventType := "completed"
	if err != nil {
		eventType = "error"
	}
	e.eventBus.Publish("agent.execution."+eventType, ExecutionEvent{
		Type:      eventType,
		SessionID: input.SessionID,
		AgentName: agentName,
		Result:    result,
		Error:     errToString(err),
	})

	return result, err
}

// ExecutionEvent represents an agent execution event
type ExecutionEvent struct {
	Type      string           `json:"type"`
	SessionID types.SessionID  `json:"sessionID"`
	AgentName string           `json:"agentName"`
	Step      int              `json:"step,omitempty"`
	Result    *ExecutionResult `json:"result,omitempty"`
	Error     string           `json:"error,omitempty"`
	// Tool related fields
	ToolName   string `json:"toolName,omitempty"`
	ToolCallID string `json:"toolCallID,omitempty"`
	ToolArgs   string `json:"toolArgs,omitempty"`
	ToolOutput string `json:"toolOutput,omitempty"`
	// Content streaming
	ContentDelta string `json:"contentDelta,omitempty"`
}

// loop 运行 Agent 执行主循环
// 流程: 用户输入 → 构建消息 → 调用LLM → 解析响应 → 处理工具调用 → 循环
func (e *Executor) loop(ctx context.Context, sess *types.Session, agent *Info, userMsg *types.Message, state *ExecutionState) (*ExecutionResult, error) {
	maxSteps := agent.Steps
	if maxSteps == 0 {
		maxSteps = 50 // 默认最大步数
	}

	var lastAssistantMsg *types.Message
	totalUsage := &UsageInfo{}

	// ========== 主循环开始 ==========
	for state.Step < maxSteps {
		// 检查上下文是否被取消
		select {
		case <-ctx.Done():
			state.Status = StatusAborted
			return &ExecutionResult{
				Success:      false,
				FinishReason: "aborted",
				Error:        ctx.Err().Error(),
			}, ctx.Err()
		default:
		}

		state.Step++

		// 发布步骤开始事件
		e.eventBus.Publish("agent.step.started", ExecutionEvent{
			Type:      "step_started",
			SessionID: sess.ID,
			AgentName: agent.Name,
			Step:      state.Step,
		})

		// ========== 1. 获取对话消息历史 ==========
		messages, err := e.messageService.ListWithParts(ctx, sess.ID, 0)
		if err != nil {
			return nil, fmt.Errorf("executor: list messages failed: %w", err)
		}

		// ========== 2. 构建 LLM 消息格式 ==========
		modelMessages := e.buildModelMessages(messages)

		// ========== 3. 获取可用工具列表 ==========
		tools := e.getAvailableTools(agent)

		// 创建助手消息占位符
		assistantMsg, err := e.messageService.Create(ctx, message.CreateOptions{
			SessionID: sess.ID,
			Role:      types.RoleAssistant,
		})
		if err != nil {
			return nil, fmt.Errorf("executor: create assistant message failed: %w", err)
		}

		// ========== 4. 调用 LLM API ==========
		stepResult, err := e.executeStep(ctx, agent, modelMessages, tools, assistantMsg)
		if err != nil {
			state.Status = StatusError
			state.Error = err.Error()

			// 更新消息状态为错误
			e.messageService.Update(ctx, assistantMsg.ID, message.UpdateOptions{
				Status: ptr(types.StatusError),
				Error: &types.MessageError{
					Name: "execution_error",
					Data: err.Error(),
				},
			})

			return &ExecutionResult{
				Success:      false,
				FinishReason: "error",
				Error:        err.Error(),
				Usage:        totalUsage,
			}, err
		}

		// 累计 Token 使用量
		if stepResult.Usage != nil {
			totalUsage.InputTokens += stepResult.Usage.InputTokens
			totalUsage.OutputTokens += stepResult.Usage.OutputTokens
			totalUsage.ReasoningTokens += stepResult.Usage.ReasoningTokens
			totalUsage.TotalTokens += stepResult.Usage.TotalTokens
			totalUsage.Cost += stepResult.Usage.Cost
		}

		state.TotalTokens = totalUsage.TotalTokens
		state.TotalCost = totalUsage.Cost

		lastAssistantMsg = assistantMsg

		// ========== 5. 解析响应，检查完成原因 ==========
		switch stepResult.FinishReason {
		case "stop", "end_turn":
			// LLM 完成回复，返回结果
			state.Status = StatusCompleted
			return &ExecutionResult{
				Success:      true,
				FinishReason: stepResult.FinishReason,
				Usage:        totalUsage,
			}, nil

		case "tool_use", "tool_calls":
			// ========== 6. 执行工具调用 ==========
			if err := e.processToolCalls(ctx, sess.ID, assistantMsg, stepResult.ToolCalls, agent); err != nil {
				return &ExecutionResult{
					Success:      false,
					FinishReason: "error",
					Error:        err.Error(),
					Usage:        totalUsage,
				}, err
			}
			// 工具执行完成，继续循环（回到步骤1，重新构建消息）

		case "length":
			// 上下文长度超出限制
			state.Status = StatusCompleted
			return &ExecutionResult{
				Success:      false,
				FinishReason: "length",
				Error:        "context length exceeded",
				Usage:        totalUsage,
			}, nil

		default:
			// 未知的完成原因，继续循环
		}

		// 发布步骤完成事件
		e.eventBus.Publish("agent.step.completed", ExecutionEvent{
			Type:      "step_completed",
			SessionID: sess.ID,
			AgentName: agent.Name,
			Step:      state.Step,
		})
	}
	// ========== 主循环结束 ==========

	// 达到最大步数限制
	state.Status = StatusCompleted
	_ = lastAssistantMsg // 抑制未使用变量警告

	return &ExecutionResult{
		Success:      true,
		FinishReason: "max_steps",
		Usage:        totalUsage,
	}, nil
}

// StepResult contains the result of a single step
type StepResult struct {
	FinishReason string
	Content      string
	ToolCalls    []ToolCall
	Usage        *UsageInfo
}

// executeStep 执行单个 Agent 步骤，调用 LLM API
// 流程: 构建请求 → 调用 Provider → 解析响应 → 保存消息
func (e *Executor) executeStep(ctx context.Context, agent *Info, messages []ModelMessage, tools map[string]*types.Tool, assistantMsg *types.Message) (*StepResult, error) {
	// 检查 Provider 管理器是否已配置
	if e.providerMgr == nil {
		return nil, fmt.Errorf("provider manager not configured")
	}

	// ========== 1. 获取模型配置 ==========
	modelID := e.config.DefaultModel
	if modelID == "" {
		modelID = "claude-3-5-sonnet-20241022"
	}

	providerID := e.config.DefaultProvider
	if providerID == "" {
		providerID = "anthropic"
	}

	// 从 Agent 配置获取系统提示词
	systemPrompt := agent.Prompt
	if systemPrompt == "" {
		systemPrompt = "You are a helpful AI assistant."
	}

	// ========== 2. 构建 Provider 消息格式 ==========
	var chatMessages []provider.ChatMessage

	// 添加系统消息（System Prompt）
	chatMessages = append(chatMessages, provider.NewTextMessage(provider.RoleSystem, systemPrompt))

	// 添加对话历史消息
	for _, msg := range messages {
		role := provider.MessageRole(msg.Role)
		if msg.Role == "assistant" {
			role = provider.RoleAssistant
		} else if msg.Role == "user" {
			role = provider.RoleUser
		}

		// 处理消息内容（可能是 string 或 interface{}）
		content := ""
		if s, ok := msg.Content.(string); ok {
			content = s
		} else if msg.Content != nil {
			contentBytes, _ := json.Marshal(msg.Content)
			content = string(contentBytes)
		}

		chatMessages = append(chatMessages, provider.ChatMessage{
			Role: role,
			Content: []provider.ContentPart{
				{Type: "text", Text: content},
			},
		})
	}

	// ========== 3. 转换工具定义为 Provider 格式 ==========
	var toolDefs []provider.ToolDefinition
	for _, t := range tools {
		toolDefs = append(toolDefs, provider.ToolDefinition{
			Name:        t.Name,
			Description: t.Description,
			InputSchema: t.InputSchema,
		})
	}

	// ========== 4. 创建 API 请求 ==========
	req := &provider.ChatRequest{
		Model:    modelID,
		Messages: chatMessages,
		Tools:    toolDefs,
	}

	// ========== 5. 调用 LLM Provider ==========
	resp, err := e.providerMgr.Chat(ctx, providerID, req)
	if err != nil {
		return nil, fmt.Errorf("LLM call failed: %w", err)
	}

	// ========== 6. 处理响应内容 ==========
	// 将文本内容添加到助手消息
	if resp.Content != "" {
		e.messageService.AddPart(ctx, assistantMsg.ID, &types.Part{
			Type:    types.PartTypeText,
			Content: resp.Content,
		})
	}

	// ========== 7. 处理工具调用 ==========
	var toolCalls []ToolCall
	for _, tc := range resp.ToolCalls {
		argsJSON, _ := json.Marshal(tc.Input)
		toolCalls = append(toolCalls, ToolCall{
			ID:   tc.ID,
			Type: "function",
			Function: ToolCallFunction{
				Name:      tc.Name,
				Arguments: string(argsJSON),
			},
		})

		// 将工具调用信息添加到消息（用于保存和显示）
		e.messageService.AddPart(ctx, assistantMsg.ID, &types.Part{
			Type:    types.PartTypeToolCall,
			Content: tc.Name,
			Meta: map[string]interface{}{
				"toolCallID": tc.ID,
				"toolName":   tc.Name,
				"arguments":  string(argsJSON),
			},
		})
	}

	// 更新消息状态为完成
	e.messageService.Update(ctx, assistantMsg.ID, message.UpdateOptions{
		Status: ptr(types.StatusDone),
	})

	// ========== 8. 映射完成原因 ==========
	finishReason := resp.FinishReason
	if len(toolCalls) > 0 && finishReason == "stop" {
		finishReason = "tool_use" // 有工具调用时，标记为 tool_use
	}

	// 转换 Token 使用量统计
	var usage *UsageInfo
	if resp.Usage != nil {
		usage = &UsageInfo{
			InputTokens:  resp.Usage.InputTokens,
			OutputTokens: resp.Usage.OutputTokens,
			TotalTokens:  resp.Usage.TotalTokens,
		}
	}

	return &StepResult{
		FinishReason: finishReason,
		Content:      resp.Content,
		ToolCalls:    toolCalls,
		Usage:        usage,
	}, nil
}

// executeStepStreaming executes a single step with streaming (for TUI)
func (e *Executor) executeStepStreaming(ctx context.Context, agent *Info, messages []ModelMessage, tools map[string]*types.Tool, assistantMsg *types.Message, onChunk func(string)) (*StepResult, error) {
	if e.providerMgr == nil {
		return nil, fmt.Errorf("provider manager not configured")
	}

	modelID := e.config.DefaultModel
	if modelID == "" {
		modelID = "claude-3-5-sonnet-20241022"
	}

	providerID := e.config.DefaultProvider
	if providerID == "" {
		providerID = "anthropic"
	}

	systemPrompt := agent.Prompt
	if systemPrompt == "" {
		systemPrompt = "You are a helpful AI assistant."
	}

	var chatMessages []provider.ChatMessage
	chatMessages = append(chatMessages, provider.NewTextMessage(provider.RoleSystem, systemPrompt))

	for _, msg := range messages {
		role := provider.MessageRole(msg.Role)
		if msg.Role == "assistant" {
			role = provider.RoleAssistant
		} else if msg.Role == "user" {
			role = provider.RoleUser
		}

		content := ""
		if s, ok := msg.Content.(string); ok {
			content = s
		} else if msg.Content != nil {
			contentBytes, _ := json.Marshal(msg.Content)
			content = string(contentBytes)
		}

		chatMessages = append(chatMessages, provider.ChatMessage{
			Role: role,
			Content: []provider.ContentPart{
				{Type: "text", Text: content},
			},
		})
	}

	var toolDefs []provider.ToolDefinition
	for _, t := range tools {
		toolDefs = append(toolDefs, provider.ToolDefinition{
			Name:        t.Name,
			Description: t.Description,
			InputSchema: t.InputSchema,
		})
	}

	req := &provider.ChatRequest{
		Model:    modelID,
		Messages: chatMessages,
		Tools:    toolDefs,
		Stream:   true,
	}

	stream, err := e.providerMgr.ChatStream(ctx, providerID, req)
	if err != nil {
		return nil, fmt.Errorf("LLM stream failed: %w", err)
	}
	defer stream.Close()

	var content string
	var toolCalls []ToolCall
	var finishReason string
	var usage *UsageInfo

	for {
		chunk, err := stream.Recv()
		if err == io.EOF {
			break
		}
		if err != nil {
			return nil, err
		}

		if chunk.Delta != "" {
			content += chunk.Delta
			if onChunk != nil {
				onChunk(chunk.Delta)
			}
		}

		if chunk.ToolCall != nil {
			argsJSON, _ := json.Marshal(chunk.ToolCall.Input)
			toolCalls = append(toolCalls, ToolCall{
				ID:   chunk.ToolCall.ID,
				Type: "function",
				Function: ToolCallFunction{
					Name:      chunk.ToolCall.Name,
					Arguments: string(argsJSON),
				},
			})
		}

		if chunk.FinishReason != "" {
			finishReason = chunk.FinishReason
		}

		if chunk.Usage != nil {
			usage = &UsageInfo{
				InputTokens:  chunk.Usage.InputTokens,
				OutputTokens: chunk.Usage.OutputTokens,
				TotalTokens:  chunk.Usage.TotalTokens,
			}
		}
	}

	// Update message
	if content != "" {
		e.messageService.AddPart(ctx, assistantMsg.ID, &types.Part{
			Type:    types.PartTypeText,
			Content: content,
		})
	}

	for _, tc := range toolCalls {
		e.messageService.AddPart(ctx, assistantMsg.ID, &types.Part{
			Type:    types.PartTypeToolCall,
			Content: tc.Function.Name,
			Meta: map[string]interface{}{
				"toolCallID": tc.ID,
				"toolName":   tc.Function.Name,
				"arguments":  tc.Function.Arguments,
			},
		})
	}

	e.messageService.Update(ctx, assistantMsg.ID, message.UpdateOptions{
		Status: ptr(types.StatusDone),
	})

	if len(toolCalls) > 0 && finishReason == "stop" {
		finishReason = "tool_use"
	}

	return &StepResult{
		FinishReason: finishReason,
		Content:      content,
		ToolCalls:    toolCalls,
		Usage:        usage,
	}, nil
}

// processToolCalls 处理 LLM 返回的工具调用
// 流程: 解析参数 → 权限检查 → 执行工具 → 保存结果到消息历史
func (e *Executor) processToolCalls(ctx context.Context, sessionID types.SessionID, assistantMsg *types.Message, toolCalls []ToolCall, agent *Info) error {
	for _, tc := range toolCalls {
		// 发布工具调用开始事件（用于 TUI 显示）
		e.eventBus.Publish("agent.tool.started", ExecutionEvent{
			Type:       "tool_started",
			SessionID:  sessionID,
			AgentName:  agent.Name,
			ToolName:   tc.Function.Name,
			ToolCallID: tc.ID,
			ToolArgs:   tc.Function.Arguments,
		})

		// ========== 1. 解析工具参数 ==========
		var args map[string]interface{}
		if err := json.Unmarshal([]byte(tc.Function.Arguments), &args); err != nil {
			// 参数解析失败，添加错误结果
			errMsg := fmt.Sprintf("Failed to parse arguments: %v", err)
			e.addToolResult(ctx, sessionID, assistantMsg.ID, tc.ID, tc.Function.Name, "", errMsg)
			e.eventBus.Publish("agent.tool.completed", ExecutionEvent{
				Type:       "tool_completed",
				SessionID:  sessionID,
				AgentName:  agent.Name,
				ToolName:   tc.Function.Name,
				ToolCallID: tc.ID,
				Error:      errMsg,
			})
			continue
		}

		// ========== 2. 权限检查 ==========
		if !e.checkToolPermission(agent, tc.Function.Name, args) {
			e.addToolResult(ctx, sessionID, assistantMsg.ID, tc.ID, tc.Function.Name, "", "Permission denied")
			e.eventBus.Publish("agent.tool.completed", ExecutionEvent{
				Type:       "tool_completed",
				SessionID:  sessionID,
				AgentName:  agent.Name,
				ToolName:   tc.Function.Name,
				ToolCallID: tc.ID,
				Error:      "Permission denied",
			})
			continue
		}

		// ========== 3. 创建工具执行上下文 ==========
		toolCtx := &types.ToolContext{
			SessionID: string(sessionID),
			MessageID: string(assistantMsg.ID),
			CallID:    tc.ID,
			Agent:     agent.Name,
		}

		// ========== 4. 执行工具 ==========
		result, err := e.toolRegistry.Execute(ctx, tc.Function.Name, args, toolCtx)
		if err != nil {
			errMsg := fmt.Sprintf("Tool execution failed: %v", err)
			e.addToolResult(ctx, sessionID, assistantMsg.ID, tc.ID, tc.Function.Name, "", errMsg)
			e.eventBus.Publish("agent.tool.completed", ExecutionEvent{
				Type:       "tool_completed",
				SessionID:  sessionID,
				AgentName:  agent.Name,
				ToolName:   tc.Function.Name,
				ToolCallID: tc.ID,
				Error:      errMsg,
			})
			continue
		}

		// ========== 5. 处理工具输出结果 ==========
		output := ""
		if result.Output != nil {
			if s, ok := result.Output.(string); ok {
				output = s
			} else {
				data, _ := json.Marshal(result.Output)
				output = string(data)
			}
		}

		errorStr := ""
		if !result.Success {
			errorStr = result.Error
		}

		// ========== 6. 保存工具结果到消息历史 ==========
		e.addToolResult(ctx, sessionID, assistantMsg.ID, tc.ID, tc.Function.Name, output, errorStr)

		// 发布工具调用完成事件（用于 TUI 显示）
		e.eventBus.Publish("agent.tool.completed", ExecutionEvent{
			Type:       "tool_completed",
			SessionID:  sessionID,
			AgentName:  agent.Name,
			ToolName:   tc.Function.Name,
			ToolCallID: tc.ID,
			ToolOutput: truncateOutput(output, 500),
			Error:      errorStr,
		})
	}

	return nil
}

// truncateOutput 截断输出用于事件显示
func truncateOutput(s string, maxLen int) string {
	if len(s) <= maxLen {
		return s
	}
	return s[:maxLen-3] + "..."
}

// addToolResult 将工具执行结果添加到对话消息历史中
// 这个结果会在下一次 LLM 调用时作为上下文传递给模型
func (e *Executor) addToolResult(ctx context.Context, sessionID types.SessionID, messageID types.MessageID, callID, toolName, output, errorStr string) {
	// 构建工具结果内容
	resultContent := output
	if errorStr != "" {
		resultContent = fmt.Sprintf("Error: %s", errorStr)
	}

	// 创建工具结果消息（角色为 user，因为工具结果是"用户侧"返回给 LLM 的）
	msg, err := e.messageService.Create(ctx, message.CreateOptions{
		SessionID: sessionID,
		Role:      types.RoleUser,
		Content:   resultContent,
	})
	if err != nil {
		return
	}

	// 添加工具结果的元数据（包含 toolCallID 用于匹配工具调用）
	e.messageService.AddPart(ctx, msg.ID, &types.Part{
		Type:    types.PartTypeToolResult,
		Content: resultContent,
		Meta: map[string]interface{}{
			"toolCallID": callID,
			"toolName":   toolName,
			"error":      errorStr,
		},
	})
}

// checkToolPermission 检查工具是否被允许执行
func (e *Executor) checkToolPermission(agent *Info, toolName string, args map[string]interface{}) bool {
	if agent.Permission == nil {
		return true // 没有权限限制，允许执行
	}

	// 检查具体的权限规则
	for _, rule := range agent.Permission.Rules {
		if rule.Tool == toolName || rule.Tool == "*" {
			switch rule.Action {
			case ActionAllow:
				return true
			case ActionDeny:
				return false
			case ActionAsk:
				// TODO: 实现权限询问功能
				return true
			}
		}
	}

	// 应用默认权限
	switch agent.Permission.Default {
	case ActionAllow:
		return true
	case ActionDeny:
		return false
	default:
		return true
	}
}

// buildModelMessages 将存储的消息转换为 LLM API 所需的格式
// 这是每次调用 LLM 前的关键步骤，确保包含完整的对话历史（包括工具调用结果）
func (e *Executor) buildModelMessages(messages []*types.MessageWithParts) []ModelMessage {
	var modelMessages []ModelMessage

	for _, msg := range messages {
		// 转换角色名称
		role := string(msg.Message.Role)
		if role == string(types.RoleAssistant) {
			role = "assistant"
		} else if role == string(types.RoleUser) {
			role = "user"
		}

		// 从消息 Parts 构建内容
		content := ""
		var toolCalls []ToolCall

		for _, part := range msg.Parts {
			switch part.Type {
			case types.PartTypeText:
				content += part.Content
			case types.PartTypeToolCall:
				// 从元数据中提取工具调用信息
				if tc := extractToolCall(part); tc != nil {
					toolCalls = append(toolCalls, *tc)
				}
			}
		}

		modelMsg := ModelMessage{
			Role:    role,
			Content: content,
		}

		if len(toolCalls) > 0 {
			modelMsg.ToolCalls = toolCalls
		}

		modelMessages = append(modelMessages, modelMsg)
	}

	return modelMessages
}

// extractToolCall 从消息 Part 中提取工具调用信息
func extractToolCall(part types.Part) *ToolCall {
	if part.Meta == nil {
		return nil
	}

	id, _ := part.Meta["toolCallID"].(string)
	name, _ := part.Meta["toolName"].(string)
	args, _ := part.Meta["arguments"].(string)

	if id == "" || name == "" {
		return nil
	}

	return &ToolCall{
		ID:   id,
		Type: "function",
		Function: ToolCallFunction{
			Name:      name,
			Arguments: args,
		},
	}
}

// getAvailableTools returns tools available to an agent
func (e *Executor) getAvailableTools(agent *Info) map[string]*types.Tool {
	allTools := e.toolRegistry.List()
	available := make(map[string]*types.Tool)

	// If agent has specific tools list, use only those
	if len(agent.Tools) > 0 {
		toolSet := make(map[string]bool)
		for _, t := range agent.Tools {
			toolSet[t] = true
		}

		for _, tool := range allTools {
			if toolSet[tool.Name] {
				available[tool.Name] = tool
			}
		}
		return available
	}

	// Otherwise, include all tools that pass permission check
	for _, tool := range allTools {
		if e.checkToolPermission(agent, tool.Name, nil) {
			available[tool.Name] = tool
		}
	}

	return available
}

// GetExecutionState returns the current execution state for a session
func (e *Executor) GetExecutionState(sessionID types.SessionID) (*ExecutionState, bool) {
	e.mu.RLock()
	defer e.mu.RUnlock()
	state, ok := e.activeExecutions[sessionID]
	return state, ok
}

// Abort aborts an active execution
func (e *Executor) Abort(sessionID types.SessionID) error {
	e.mu.Lock()
	defer e.mu.Unlock()

	state, ok := e.activeExecutions[sessionID]
	if !ok {
		return fmt.Errorf("no active execution for session %s", sessionID)
	}

	state.Status = StatusAborted
	return nil
}

// Helper functions

func ptr[T any](v T) *T {
	return &v
}

func errToString(err error) string {
	if err == nil {
		return ""
	}
	return err.Error()
}

// Global executor instance
var (
	globalExecutor     *Executor
	globalExecutorOnce sync.Once
)

// GlobalExecutor returns the global executor instance
func GlobalExecutor() *Executor {
	globalExecutorOnce.Do(func() {
		globalExecutor = NewExecutor(ExecutorOptions{})
	})
	return globalExecutor
}
