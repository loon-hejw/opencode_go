// Package types defines message types
package types

import "time"

// UserMessage represents a user message
type UserMessage struct {
	ID        MessageID   `json:"id"`
	SessionID SessionID   `json:"sessionID"`
	Role      MessageRole `json:"role"` // Always "user"
	CreatedAt time.Time   `json:"createdAt"`
	Agent     AgentID     `json:"agent"`
	Model     *ModelRef   `json:"model,omitempty"`
	Tools     []string    `json:"tools,omitempty"`
	System    string      `json:"system,omitempty"`
	Summary   *MsgSummary `json:"summary,omitempty"`
}

// AssistantMessage represents an assistant message
type AssistantMessage struct {
	ID          MessageID   `json:"id"`
	SessionID   SessionID   `json:"sessionID"`
	Role        MessageRole `json:"role"` // Always "assistant"
	ParentID    MessageID   `json:"parentID"`
	CreatedAt   time.Time   `json:"createdAt"`
	CompletedAt *time.Time  `json:"completedAt,omitempty"`
	ModelID     string      `json:"modelID"`
	ProviderID  string      `json:"providerID"`
	Agent       AgentID     `json:"agent"`
	Path        PathInfo    `json:"path"`
	Cost        float64     `json:"cost"`
	Tokens      TokenInfo   `json:"tokens"`
	Error       *MsgError   `json:"error,omitempty"`
	IsSummary   bool        `json:"summary,omitempty"`
	Finish      string      `json:"finish,omitempty"`
}

// ModelRef references a model
type ModelRef struct {
	ProviderID string `json:"providerID"`
	ModelID    string `json:"modelID"`
}

// MsgSummary contains message summary info
type MsgSummary struct {
	Title string     `json:"title,omitempty"`
	Body  string     `json:"body,omitempty"`
	Diffs []FileDiff `json:"diffs,omitempty"`
}

// PathInfo contains path information
type PathInfo struct {
	Cwd  string `json:"cwd"`
	Root string `json:"root"`
}

// TokenInfo contains token usage information
type TokenInfo struct {
	Input     int        `json:"input"`
	Output    int        `json:"output"`
	Reasoning int        `json:"reasoning,omitempty"`
	Cache     CacheTokens `json:"cache,omitempty"`
}

// CacheTokens contains cache token information
type CacheTokens struct {
	Read  int `json:"read"`
	Write int `json:"write"`
}

// MsgError represents a message error
type MsgError struct {
	Type    string      `json:"type"` // auth, api, output_length, aborted, unknown
	Message string      `json:"message"`
	Data    interface{} `json:"data,omitempty"`
}

// TextPart represents text content
type TextPart struct {
	ID        PartID    `json:"id"`
	MessageID MessageID `json:"messageID"`
	SessionID SessionID `json:"sessionID"`
	Type      PartType  `json:"type"` // "text"
	Text      string    `json:"text"`
	CreatedAt time.Time `json:"createdAt,omitempty"`
}

// ReasoningPart represents extended thinking content
type ReasoningPart struct {
	ID        PartID    `json:"id"`
	MessageID MessageID `json:"messageID"`
	SessionID SessionID `json:"sessionID"`
	Type      PartType  `json:"type"` // "reasoning"
	Thinking  string    `json:"thinking"`
}

// ToolPart represents a tool invocation
type ToolPart struct {
	ID        PartID    `json:"id"`
	MessageID MessageID `json:"messageID"`
	SessionID SessionID `json:"sessionID"`
	Type      PartType  `json:"type"` // "tool-call"
	State     ToolState `json:"state"`
}

// ToolState represents the state of a tool call
type ToolState struct {
	Status      ToolStatus             `json:"status"`
	ToolCallID  string                 `json:"toolCallID"`
	ToolName    string                 `json:"toolName"`
	Input       map[string]interface{} `json:"input"`
	RawInput    string                 `json:"rawInput,omitempty"`
	Output      string                 `json:"output,omitempty"`
	Title       string                 `json:"title,omitempty"`
	Error       string                 `json:"error,omitempty"`
	StartedAt   *time.Time             `json:"startedAt,omitempty"`
	CompletedAt *time.Time             `json:"completedAt,omitempty"`
	CompactedAt *time.Time             `json:"compactedAt,omitempty"`
	Attachments []Attachment           `json:"attachments,omitempty"`
}

// ToolStatus defines tool execution status
type ToolStatus string

const (
	ToolStatusPending   ToolStatus = "pending"
	ToolStatusRunning   ToolStatus = "running"
	ToolStatusCompleted ToolStatus = "completed"
	ToolStatusError     ToolStatus = "error"
)

// Attachment represents a tool output attachment
type Attachment struct {
	Type    string `json:"type"` // file, image, url
	Path    string `json:"path,omitempty"`
	URL     string `json:"url,omitempty"`
	Content string `json:"content,omitempty"`
}

// SnapshotPart represents a filesystem snapshot
type SnapshotPart struct {
	ID         PartID    `json:"id"`
	MessageID  MessageID `json:"messageID"`
	SessionID  SessionID `json:"sessionID"`
	Type       PartType  `json:"type"` // "snapshot"
	SnapshotID string    `json:"snapshotID"`
}

// PatchPart represents a git diff
type PatchPart struct {
	ID        PartID    `json:"id"`
	MessageID MessageID `json:"messageID"`
	SessionID SessionID `json:"sessionID"`
	Type      PartType  `json:"type"` // "patch"
	Diff      string    `json:"diff"`
}

// StepStartPart marks the start of a processing step
type StepStartPart struct {
	ID        PartID    `json:"id"`
	MessageID MessageID `json:"messageID"`
	SessionID SessionID `json:"sessionID"`
	Type      PartType  `json:"type"` // "step-start"
	StartedAt time.Time `json:"startedAt"`
}

// StepFinishPart marks the end of a processing step
type StepFinishPart struct {
	ID         PartID    `json:"id"`
	MessageID  MessageID `json:"messageID"`
	SessionID  SessionID `json:"sessionID"`
	Type       PartType  `json:"type"` // "step-finish"
	FinishedAt time.Time `json:"finishedAt"`
	Cost       float64   `json:"cost"`
	Tokens     TokenInfo `json:"tokens"`
}

// CompactionPart indicates session compaction
type CompactionPart struct {
	ID        PartID    `json:"id"`
	MessageID MessageID `json:"messageID"`
	SessionID SessionID `json:"sessionID"`
	Type      PartType  `json:"type"` // "compaction"
	Summary   string    `json:"summary"`
}

// MessageWithParts combines a message with its parts
type MessageWithParts struct {
	Message *Message `json:"message"`
	Parts   []Part   `json:"parts"`
}

// Additional part types
const (
	PartTypeSnapshot   PartType = "snapshot"
	PartTypePatch      PartType = "patch"
	PartTypeStepStart  PartType = "step-start"
	PartTypeStepFinish PartType = "step-finish"
	PartTypeCompaction PartType = "compaction"
)
