// Package types defines core data types for OpenCode
package types

import (
	"time"
)

// ID types using ULID format
type (
	SessionID string
	MessageID string
	ProjectID string
	AgentID   string
	PartID    string
)

// Session represents a chat session
type Session struct {
	ID           SessionID  `json:"id"`
	Slug         string     `json:"slug"`
	ProjectID    ProjectID  `json:"projectID"`
	Directory    string     `json:"directory"`
	ParentID     *SessionID `json:"parentID,omitempty"`
	Title        string     `json:"title"`
	Version      string     `json:"version"`
	CreatedAt    time.Time  `json:"createdAt"`
	UpdatedAt    time.Time  `json:"updatedAt"`
	CompactedAt  *time.Time `json:"compactedAt,omitempty"`
	ArchivedAt   *time.Time `json:"archivedAt,omitempty"`
	Summary      *Summary   `json:"summary,omitempty"`
	Share        *Share     `json:"share,omitempty"`
	MessageCount int        `json:"messageCount,omitempty"`
}

// Summary contains session summary statistics
type Summary struct {
	Additions int        `json:"additions"`
	Deletions int        `json:"deletions"`
	Files     int        `json:"files"`
	Diffs     []FileDiff `json:"diffs,omitempty"`
}

// Share contains session sharing information
type Share struct {
	URL string `json:"url"`
}

// FileDiff represents a file change
type FileDiff struct {
	Path      string `json:"path"`
	Additions int    `json:"additions"`
	Deletions int    `json:"deletions"`
	Status    string `json:"status"` // added, modified, deleted
}

// MessageRole defines who sent the message
type MessageRole string

const (
	RoleUser      MessageRole = "user"
	RoleAssistant MessageRole = "assistant"
	RoleSystem    MessageRole = "system"
)

// MessageStatus defines message processing status
type MessageStatus string

const (
	StatusPending MessageStatus = "pending"
	StatusDone    MessageStatus = "done"
	StatusError   MessageStatus = "error"
)

// Message represents a chat message
type Message struct {
	ID        MessageID     `json:"id"`
	SessionID SessionID     `json:"sessionID"`
	Role      MessageRole   `json:"role"`
	Timestamp time.Time     `json:"timestamp"`
	ParentID  *MessageID    `json:"parentID,omitempty"`
	Status    MessageStatus `json:"status,omitempty"`
	Error     *MessageError `json:"error,omitempty"`
	Parts     []Part        `json:"parts,omitempty"`
}

// MessageError contains error information
type MessageError struct {
	Name string      `json:"name"`
	Data interface{} `json:"data,omitempty"`
}

// PartType defines the type of message part
type PartType string

const (
	PartTypeText      PartType = "text"
	PartTypeReasoning PartType = "reasoning"
	PartTypeToolCall  PartType = "tool-call"
	PartTypeToolResult PartType = "tool-result"
	PartTypeCode      PartType = "code"
)

// Part represents a part of a message
type Part struct {
	ID        PartID                 `json:"id"`
	MessageID MessageID              `json:"messageID"`
	SessionID SessionID              `json:"sessionID"`
	Type      PartType               `json:"type"`
	Content   string                 `json:"content"`
	Meta      map[string]interface{} `json:"meta,omitempty"`
}

// Project represents a code project
type Project struct {
	ID        ProjectID `json:"id"`
	Directory string    `json:"directory"`
	Name      string    `json:"name"`
	VCS       *VCS      `json:"vcs,omitempty"`
}

// VCS contains version control information
type VCS struct {
	Type   string    `json:"type"` // git
	Root   string    `json:"root"`
	Branch string    `json:"branch"`
	Status VCSStatus `json:"status"`
}

// VCSStatus contains VCS statistics
type VCSStatus struct {
	Additions int `json:"additions"`
	Deletions int `json:"deletions"`
	Files     int `json:"files"`
}
