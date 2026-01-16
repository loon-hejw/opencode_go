// Package session provides session compaction functionality
package session

import (
	"context"
	"fmt"
	"time"

	"github.com/anthropics/opencode/internal/message"
	"github.com/anthropics/opencode/pkg/types"
)

// CompactionConfig holds configuration for session compaction
type CompactionConfig struct {
	// MaxContextTokens is the maximum tokens before triggering compaction
	MaxContextTokens int
	// ProtectedTurns is the number of recent turns to protect from pruning
	ProtectedTurns int
	// TargetToolCallTokens is the target tokens of tool calls to protect
	TargetToolCallTokens int
}

// DefaultCompactionConfig returns default compaction configuration
func DefaultCompactionConfig() CompactionConfig {
	return CompactionConfig{
		MaxContextTokens:     128000,
		ProtectedTurns:       2,
		TargetToolCallTokens: 40000,
	}
}

// Compactor handles session compaction
type Compactor struct {
	config     CompactionConfig
	sessionSvc *DefaultService
	messageSvc *message.DefaultService
}

// NewCompactor creates a new compactor
func NewCompactor(config CompactionConfig, sessionSvc *DefaultService, messageSvc *message.DefaultService) *Compactor {
	if sessionSvc == nil {
		sessionSvc = Global()
	}
	if messageSvc == nil {
		messageSvc = message.Global()
	}
	return &Compactor{
		config:     config,
		sessionSvc: sessionSvc,
		messageSvc: messageSvc,
	}
}

// IsOverflow checks if the session context exceeds the limit
func (c *Compactor) IsOverflow(ctx context.Context, sessionID types.SessionID, modelContextLimit int) (bool, error) {
	messages, err := c.messageSvc.ListWithParts(ctx, sessionID, 0)
	if err != nil {
		return false, fmt.Errorf("compaction: list messages failed: %w", err)
	}

	totalTokens := c.estimateTokens(messages)

	limit := modelContextLimit
	if limit == 0 {
		limit = c.config.MaxContextTokens
	}

	return totalTokens > limit, nil
}

// Prune removes old tool call outputs to reduce context size
func (c *Compactor) Prune(ctx context.Context, sessionID types.SessionID) (int, error) {
	messages, err := c.messageSvc.ListWithParts(ctx, sessionID, 0)
	if err != nil {
		return 0, fmt.Errorf("compaction: list messages failed: %w", err)
	}

	if len(messages) == 0 {
		return 0, nil
	}

	// Calculate protected boundary
	protectedCount := c.config.ProtectedTurns * 2 // Each turn has user + assistant
	if protectedCount > len(messages) {
		protectedCount = len(messages)
	}
	prunableMessages := messages[:len(messages)-protectedCount]

	// Find tool parts to prune
	prunedCount := 0
	targetTokens := c.config.TargetToolCallTokens
	currentTokens := 0

	for _, msgWithParts := range prunableMessages {
		for _, part := range msgWithParts.Parts {
			if part.Type != types.PartTypeToolCall && part.Type != types.PartTypeToolResult {
				continue
			}

			// Skip if already compacted
			if meta, ok := part.Meta["compactedAt"]; ok && meta != nil {
				continue
			}

			// Skip skill tool calls
			if toolName, ok := part.Meta["toolName"].(string); ok {
				if toolName == "skill" {
					continue
				}
			}

			// Estimate tokens for this part
			partTokens := len(part.Content) / 4 // Rough estimate

			// Check if we should protect this part
			if currentTokens < targetTokens {
				currentTokens += partTokens
				continue
			}

			// Prune this part
			now := time.Now()
			err := c.messageSvc.UpdatePart(ctx, part.ID, message.PartUpdate{
				Content: "[Output compacted]",
				Meta: map[string]interface{}{
					"compactedAt":      now.Unix(),
					"originalLength":   len(part.Content),
				},
			})
			if err != nil {
				// Log but continue
				continue
			}
			prunedCount++
		}
	}

	return prunedCount, nil
}

// Process creates a compaction summary message
func (c *Compactor) Process(ctx context.Context, sessionID types.SessionID) (string, error) {
	// Update session compacted time
	session, err := c.sessionSvc.Get(ctx, sessionID)
	if err != nil {
		return "", err
	}

	now := time.Now()
	session.CompactedAt = &now

	path := c.sessionSvc.storagePath(session.ProjectID, sessionID)
	if err := c.sessionSvc.storage.WriteJSON(ctx, path, session); err != nil {
		return "", fmt.Errorf("compaction: update session failed: %w", err)
	}

	// Create compaction message
	messages, err := c.messageSvc.ListWithParts(ctx, sessionID, 0)
	if err != nil {
		return "", err
	}

	summary := c.generateSummary(messages)

	// Create compaction part in last assistant message
	if len(messages) > 0 {
		lastMsg := messages[len(messages)-1]
		if lastMsg.Message.Role == types.RoleAssistant {
			compactionPart := &types.Part{
				Type:    types.PartTypeCompaction,
				Content: summary,
				Meta: map[string]interface{}{
					"compactedAt": now.Unix(),
				},
			}
			if err := c.messageSvc.AddPart(ctx, lastMsg.Message.ID, compactionPart); err != nil {
				return "", fmt.Errorf("compaction: add part failed: %w", err)
			}
		}
	}

	return "continue", nil
}

// estimateTokens estimates the total tokens in messages
func (c *Compactor) estimateTokens(messages []*types.MessageWithParts) int {
	total := 0
	for _, msg := range messages {
		for _, part := range msg.Parts {
			// Rough estimate: 1 token = 4 characters
			total += len(part.Content) / 4
		}
	}
	return total
}

// generateSummary generates a summary of the conversation
func (c *Compactor) generateSummary(messages []*types.MessageWithParts) string {
	// Simple summary generation
	userMsgCount := 0
	assistantMsgCount := 0
	toolCallCount := 0

	for _, msg := range messages {
		switch msg.Message.Role {
		case types.RoleUser:
			userMsgCount++
		case types.RoleAssistant:
			assistantMsgCount++
		}

		for _, part := range msg.Parts {
			if part.Type == types.PartTypeToolCall {
				toolCallCount++
			}
		}
	}

	return fmt.Sprintf(
		"Conversation compacted. Summary: %d user messages, %d assistant messages, %d tool calls.",
		userMsgCount, assistantMsgCount, toolCallCount,
	)
}

// Revert represents revert state
type Revert struct {
	MessageID  types.MessageID `json:"messageID"`
	PartID     *types.PartID   `json:"partID,omitempty"`
	Snapshot   string          `json:"snapshot,omitempty"`
	Diff       string          `json:"diff,omitempty"`
}

// RevertManager handles session revert operations
type RevertManager struct {
	sessionSvc *DefaultService
	messageSvc *message.DefaultService
}

// NewRevertManager creates a new revert manager
func NewRevertManager(sessionSvc *DefaultService, messageSvc *message.DefaultService) *RevertManager {
	if sessionSvc == nil {
		sessionSvc = Global()
	}
	if messageSvc == nil {
		messageSvc = message.Global()
	}
	return &RevertManager{
		sessionSvc: sessionSvc,
		messageSvc: messageSvc,
	}
}

// RevertTo reverts to before a specific message
func (r *RevertManager) RevertTo(ctx context.Context, sessionID types.SessionID, messageID types.MessageID, partID *types.PartID) error {
	// Get all messages
	messages, err := r.messageSvc.List(ctx, sessionID)
	if err != nil {
		return err
	}

	// Find the target message index
	targetIdx := -1
	for i, msg := range messages {
		if msg.ID == messageID {
			targetIdx = i
			break
		}
	}

	if targetIdx == -1 {
		return fmt.Errorf("revert: message not found")
	}

	// Delete messages after the target
	for i := targetIdx; i < len(messages); i++ {
		if err := r.messageSvc.Delete(ctx, messages[i].ID); err != nil {
			// Log but continue
		}
	}

	return nil
}

// Cleanup permanently removes messages after revert point
func (r *RevertManager) Cleanup(ctx context.Context, sessionID types.SessionID) error {
	// For now, cleanup is handled by RevertTo
	return nil
}
