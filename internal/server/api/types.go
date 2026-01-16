// Package api defines API request and response types
package api

import (
	"time"

	"github.com/anthropics/opencode/pkg/types"
)

// Error response
type ErrorResponse struct {
	Error   string `json:"error"`
	Message string `json:"message,omitempty"`
	Code    string `json:"code,omitempty"`
}

// Health check
type HealthResponse struct {
	Status  string `json:"status"`
	Version string `json:"version"`
}

// Session API

type CreateSessionRequest struct {
	Directory string          `json:"directory" binding:"required"`
	Title     string          `json:"title,omitempty"`
	ParentID  *types.SessionID `json:"parentID,omitempty"`
}

type CreateSessionResponse struct {
	Session *types.Session `json:"session"`
}

type GetSessionResponse struct {
	Session *types.Session `json:"session"`
}

type UpdateSessionRequest struct {
	Title   *string        `json:"title,omitempty"`
	Summary *types.Summary `json:"summary,omitempty"`
}

type ListSessionsRequest struct {
	Directory string `form:"directory"`
	Limit     int    `form:"limit"`
	Search    string `form:"search,omitempty"`
}

type ListSessionsResponse struct {
	Sessions []*types.Session `json:"sessions"`
	Total    int              `json:"total"`
}

type ForkSessionRequest struct {
	Title     string           `json:"title,omitempty"`
	MessageID *types.MessageID `json:"messageID,omitempty"`
}

type ShareSessionResponse struct {
	URL string `json:"url"`
}

type SessionStatusResponse struct {
	Sessions map[string]SessionStatus `json:"sessions"`
}

type SessionStatus struct {
	Status    string    `json:"status"` // idle, busy, completed
	UpdatedAt time.Time `json:"updatedAt"`
}

// Message API

type CreateMessageRequest struct {
	Content string           `json:"content" binding:"required"`
	Role    types.MessageRole `json:"role,omitempty"`
}

type CreateMessageResponse struct {
	Message *types.Message `json:"message"`
}

type GetMessageResponse struct {
	Message *types.MessageWithParts `json:"message"`
}

type ListMessagesRequest struct {
	Limit int `form:"limit"`
}

type ListMessagesResponse struct {
	Messages []*types.MessageWithParts `json:"messages"`
}

type UpdatePartRequest struct {
	Content string                 `json:"content,omitempty"`
	Meta    map[string]interface{} `json:"meta,omitempty"`
}

// Provider API

type ProviderInfo struct {
	ID            string `json:"id"`
	Name          string `json:"name"`
	IsDefault     bool   `json:"isDefault"`
	IsConnected   bool   `json:"isConnected"`
	RequiresAuth  bool   `json:"requiresAuth"`
}

type ListProvidersResponse struct {
	Providers []ProviderInfo `json:"providers"`
}

type ModelInfo struct {
	ID           string               `json:"id"`
	Name         string               `json:"name"`
	ProviderID   string               `json:"providerID"`
	Family       string               `json:"family"`
	Capabilities types.Capabilities   `json:"capabilities"`
	Cost         types.CostInfo       `json:"cost"`
	Limit        types.LimitInfo      `json:"limit"`
}

type ListModelsResponse struct {
	Models []ModelInfo `json:"models"`
}

type SetAuthRequest struct {
	APIKey string `json:"apiKey" binding:"required"`
}

// Tool API

type ToolInfo struct {
	ID          string                 `json:"id"`
	Name        string                 `json:"name"`
	Description string                 `json:"description"`
	Category    string                 `json:"category"`
	InputSchema map[string]interface{} `json:"inputSchema,omitempty"`
}

type ListToolsResponse struct {
	Tools []ToolInfo `json:"tools"`
}

type ExecuteToolRequest struct {
	Name  string                 `json:"name" binding:"required"`
	Input map[string]interface{} `json:"input"`
}

type ExecuteToolResponse struct {
	Success bool        `json:"success"`
	Output  interface{} `json:"output,omitempty"`
	Error   string      `json:"error,omitempty"`
}

// Agent API

type AgentInfo struct {
	ID          string `json:"id"`
	Name        string `json:"name"`
	Description string `json:"description,omitempty"`
	Mode        string `json:"mode"`
}

type ListAgentsResponse struct {
	Agents []AgentInfo `json:"agents"`
}

// Event types for SSE

type SSEEvent struct {
	Event string      `json:"event"`
	Data  interface{} `json:"data"`
}

// Project API

type ProjectInfo struct {
	ID        string     `json:"id"`
	Name      string     `json:"name"`
	Directory string     `json:"directory"`
	VCS       *VCSInfo   `json:"vcs,omitempty"`
}

type VCSInfo struct {
	Type   string `json:"type"`
	Branch string `json:"branch"`
	Root   string `json:"root"`
}

type ListProjectsResponse struct {
	Projects []ProjectInfo `json:"projects"`
}

// Config API

type ConfigResponse struct {
	Config map[string]interface{} `json:"config"`
}

type UpdateConfigRequest struct {
	Updates map[string]interface{} `json:"updates"`
}

// File API

type FileInfo struct {
	Name    string `json:"name"`
	Path    string `json:"path"`
	IsDir   bool   `json:"isDir"`
	Size    int64  `json:"size,omitempty"`
	ModTime int64  `json:"modTime,omitempty"`
}

type ListFilesResponse struct {
	Files []FileInfo `json:"files"`
	Path  string     `json:"path"`
}

type FileContentResponse struct {
	Content string `json:"content"`
	Path    string `json:"path"`
}

// Search API

type SearchRequest struct {
	Pattern string `form:"pattern" binding:"required"`
	Path    string `form:"path,omitempty"`
	Glob    string `form:"glob,omitempty"`
	Limit   int    `form:"limit,omitempty"`
}

type SearchResult struct {
	File       string `json:"file"`
	Line       int    `json:"line,omitempty"`
	Content    string `json:"content,omitempty"`
	MatchCount int    `json:"matchCount,omitempty"`
}

type SearchResponse struct {
	Results []SearchResult `json:"results"`
	Total   int            `json:"total"`
}

// Command API

type CommandInfo struct {
	Name        string `json:"name"`
	Description string `json:"description"`
}

type ListCommandsResponse struct {
	Commands []CommandInfo `json:"commands"`
}

type ExecuteCommandRequest struct {
	Command string   `json:"command" binding:"required"`
	Args    []string `json:"args,omitempty"`
}

// Permission API

type PermissionRequest struct {
	ID          string `json:"id"`
	Operation   string `json:"operation"`
	Description string `json:"description"`
	Path        string `json:"path,omitempty"`
}

type ListPermissionsResponse struct {
	Permissions []PermissionRequest `json:"permissions"`
}

type ReplyPermissionRequest struct {
	Allow bool `json:"allow"`
}

// Paths API

type PathsResponse struct {
	Home      string `json:"home"`
	State     string `json:"state"`
	Config    string `json:"config"`
	Worktree  string `json:"worktree"`
	Directory string `json:"directory"`
}
