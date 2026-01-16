// Package permission provides permission management for tools and operations
package permission

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"time"
)

// Action defines what happens when a permission rule matches
type Action string

const (
	ActionAllow Action = "allow"
	ActionDeny  Action = "deny"
	ActionAsk   Action = "ask"
)

// PermissionType defines the type of permission being checked
type PermissionType string

const (
	PermissionRead              PermissionType = "read"
	PermissionEdit              PermissionType = "edit"
	PermissionWrite             PermissionType = "write"
	PermissionBash              PermissionType = "bash"
	PermissionGlob              PermissionType = "glob"
	PermissionGrep              PermissionType = "grep"
	PermissionList              PermissionType = "list"
	PermissionTask              PermissionType = "task"
	PermissionExternalDirectory PermissionType = "external_directory"
	PermissionWebFetch          PermissionType = "webfetch"
	PermissionWebSearch         PermissionType = "websearch"
	PermissionDoomLoop          PermissionType = "doom_loop"
	PermissionQuestion          PermissionType = "question"
)

// Rule represents a single permission rule
type Rule struct {
	Permission PermissionType `json:"permission"`
	Pattern    string         `json:"pattern"` // Glob pattern, "*" matches all
	Action     Action         `json:"action"`
}

// Ruleset is a collection of permission rules
type Ruleset []Rule

// Request represents a permission request
type Request struct {
	ID         string                 `json:"id"`
	SessionID  string                 `json:"sessionID"`
	Permission PermissionType         `json:"permission"`
	Patterns   []string               `json:"patterns"`
	Metadata   map[string]interface{} `json:"metadata,omitempty"`
	Always     []string               `json:"always,omitempty"` // Patterns for "always" approval
	Tool       *ToolInfo              `json:"tool,omitempty"`
}

// ToolInfo contains information about the tool requesting permission
type ToolInfo struct {
	MessageID string `json:"messageID"`
	CallID    string `json:"callID"`
}

// Response represents a response to a permission request
type Response struct {
	RequestID string       `json:"requestID"`
	Action    ReplyAction  `json:"action"`
	Feedback  string       `json:"feedback,omitempty"` // For "reject" with feedback
}

// ReplyAction defines how the user responded to a permission request
type ReplyAction string

const (
	ReplyOnce   ReplyAction = "once"   // Allow this execution only
	ReplyAlways ReplyAction = "always" // Add rule to approved
	ReplyReject ReplyAction = "reject" // Reject with optional feedback
)

// Errors
var (
	ErrPermissionDenied   = errors.New("permission denied by rule")
	ErrPermissionRejected = errors.New("permission rejected by user")
)

// DeniedError indicates permission was denied by a rule
type DeniedError struct {
	Permission PermissionType
	Pattern    string
	Reason     string
}

func (e *DeniedError) Error() string {
	return fmt.Sprintf("permission denied: %s for pattern %s: %s", e.Permission, e.Pattern, e.Reason)
}

// RejectedError indicates permission was rejected by user
type RejectedError struct {
	Permission PermissionType
	Feedback   string
}

func (e *RejectedError) Error() string {
	if e.Feedback != "" {
		return fmt.Sprintf("permission rejected: %s - %s", e.Permission, e.Feedback)
	}
	return fmt.Sprintf("permission rejected: %s", e.Permission)
}

// Event types for permission system
const (
	EventPermissionAsked    = "permission.asked"
	EventPermissionReplied  = "permission.replied"
	EventPermissionApproved = "permission.approved"
)

// PermissionEvent represents a permission-related event
type PermissionEvent struct {
	Type      string    `json:"type"`
	Request   *Request  `json:"request,omitempty"`
	Response  *Response `json:"response,omitempty"`
	Timestamp time.Time `json:"timestamp"`
}

// SessionState holds permission state for a session
type SessionState struct {
	mu           sync.RWMutex
	approved     Ruleset
	pending      map[string]*pendingRequest
	nextID       int
}

type pendingRequest struct {
	request  *Request
	response chan *Response
}

// newSessionState creates a new session state
func newSessionState() *SessionState {
	return &SessionState{
		approved: make(Ruleset, 0),
		pending:  make(map[string]*pendingRequest),
	}
}

// Checker is the main permission checking interface
type Checker interface {
	// Ask requests permission for an operation
	Ask(ctx context.Context, req Request) error

	// Reply responds to a permission request
	Reply(sessionID, requestID string, action ReplyAction, feedback string) error

	// GetPending returns pending permission requests for a session
	GetPending(sessionID string) []*Request

	// GetApproved returns approved rules for a session
	GetApproved(sessionID string) Ruleset

	// AddRule adds a rule to a session's approved rules
	AddRule(sessionID string, rule Rule)

	// SetRuleset sets the base ruleset for a session
	SetRuleset(sessionID string, ruleset Ruleset)
}
