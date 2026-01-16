// Package acp provides the ACP agent implementation
package acp

import (
	"bufio"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"sync"
	"time"

	"github.com/anthropics/opencode/internal/app"
)

// Agent implements the ACP agent
type Agent struct {
	mu sync.RWMutex

	// Configuration
	config *Config

	// Session management
	sessions *SessionManager

	// Connection for sending responses
	conn Connection

	// Cancel functions for ongoing operations
	cancels map[string]context.CancelFunc

	// App reference
	app *app.App
}

// Config contains agent configuration
type Config struct {
	Name    string
	Version string
	App     *app.App
}

// Connection interface for sending messages
type Connection interface {
	Send(msg interface{}) error
	Close() error
}

// NewAgent creates a new ACP agent
func NewAgent(cfg *Config) *Agent {
	return &Agent{
		config:   cfg,
		sessions: NewSessionManager(),
		cancels:  make(map[string]context.CancelFunc),
		app:      cfg.App,
	}
}

// SetConnection sets the connection for the agent
func (a *Agent) SetConnection(conn Connection) {
	a.mu.Lock()
	a.conn = conn
	a.mu.Unlock()
}

// HandleRequest handles an incoming JSON-RPC request
func (a *Agent) HandleRequest(req *JSONRPCRequest) (*JSONRPCResponse, error) {
	switch req.Method {
	case "initialize":
		return a.handleInitialize(req)
	case "authenticate":
		return a.handleAuthenticate(req)
	case "newSession":
		return a.handleNewSession(req)
	case "loadSession":
		return a.handleLoadSession(req)
	case "prompt":
		return a.handlePrompt(req)
	case "cancel":
		return a.handleCancel(req)
	case "setSessionModel":
		return a.handleSetSessionModel(req)
	case "setSessionMode":
		return a.handleSetSessionMode(req)
	case "shutdown":
		return a.handleShutdown(req)
	default:
		return errorResponse(req.ID, ErrorCodeMethodNotFound, fmt.Sprintf("unknown method: %s", req.Method)), nil
	}
}

// handleInitialize handles the initialize request
func (a *Agent) handleInitialize(req *JSONRPCRequest) (*JSONRPCResponse, error) {
	var params InitializeRequest
	if req.Params != nil {
		if err := json.Unmarshal(req.Params, &params); err != nil {
			return errorResponse(req.ID, ErrorCodeInvalidParams, "invalid params"), nil
		}
	}

	resp := InitializeResponse{
		ProtocolVersion: ProtocolVersion,
		AgentInfo: &AgentInfo{
			Name:    a.config.Name,
			Version: a.config.Version,
		},
		Capabilities: &Capabilities{
			Streaming:     true,
			Tools:         true,
			Modes:         true,
			Models:        true,
			MCP:           true,
			SupportedAuth: []string{"none", "terminal-auth"},
		},
	}

	return successResponse(req.ID, resp), nil
}

// handleAuthenticate handles authentication (stub for now)
func (a *Agent) handleAuthenticate(req *JSONRPCRequest) (*JSONRPCResponse, error) {
	// Authentication is a stub - just return success
	return successResponse(req.ID, map[string]bool{"success": true}), nil
}

// handleNewSession handles new session creation
func (a *Agent) handleNewSession(req *JSONRPCRequest) (*JSONRPCResponse, error) {
	var params NewSessionRequest
	if req.Params != nil {
		if err := json.Unmarshal(req.Params, &params); err != nil {
			return errorResponse(req.ID, ErrorCodeInvalidParams, "invalid params"), nil
		}
	}

	session, err := a.sessions.Create(params.CWD, params.MCPServers, params.Model)
	if err != nil {
		return errorResponse(req.ID, ErrorCodeInternal, err.Error()), nil
	}

	// TODO: Create corresponding OpenCode session

	resp := NewSessionResponse{
		SessionID: session.ID,
	}

	return successResponse(req.ID, resp), nil
}

// handleLoadSession handles session loading
func (a *Agent) handleLoadSession(req *JSONRPCRequest) (*JSONRPCResponse, error) {
	var params LoadSessionRequest
	if req.Params != nil {
		if err := json.Unmarshal(req.Params, &params); err != nil {
			return errorResponse(req.ID, ErrorCodeInvalidParams, "invalid params"), nil
		}
	}

	session, err := a.sessions.Load(params.SessionID, params.CWD, params.MCPServers, nil)
	if err != nil {
		return errorResponse(req.ID, ErrorCodeSessionNotFound, err.Error()), nil
	}

	// TODO: Load session history from OpenCode

	resp := LoadSessionResponse{
		SessionID: session.ID,
		Messages:  []HistoryItem{}, // TODO: Populate from OpenCode
	}

	return successResponse(req.ID, resp), nil
}

// handlePrompt handles a prompt request
func (a *Agent) handlePrompt(req *JSONRPCRequest) (*JSONRPCResponse, error) {
	var params PromptRequest
	if req.Params != nil {
		if err := json.Unmarshal(req.Params, &params); err != nil {
			return errorResponse(req.ID, ErrorCodeInvalidParams, "invalid params"), nil
		}
	}

	session, err := a.sessions.Get(params.SessionID)
	if err != nil {
		return errorResponse(req.ID, ErrorCodeSessionNotFound, err.Error()), nil
	}

	// Create cancel context
	ctx, cancel := context.WithCancel(context.Background())
	a.mu.Lock()
	a.cancels[session.ID] = cancel
	a.mu.Unlock()

	defer func() {
		a.mu.Lock()
		delete(a.cancels, session.ID)
		a.mu.Unlock()
	}()

	// Process prompt in background and stream responses
	go a.processPrompt(ctx, session, params)

	// Return immediate acknowledgment
	return successResponse(req.ID, map[string]string{"status": "processing"}), nil
}

// processPrompt processes a prompt and sends streaming updates
func (a *Agent) processPrompt(ctx context.Context, session *SessionState, params PromptRequest) {
	// TODO: Integrate with OpenCode agent executor
	// For now, send a placeholder response

	// Send text update
	a.sendSessionUpdate(session.ID, SessionUpdate{
		SessionID: session.ID,
		Type:      "text",
		Delta: &TextDelta{
			Content: "Processing your request...",
		},
	})

	// Simulate some delay
	select {
	case <-ctx.Done():
		return
	case <-time.After(100 * time.Millisecond):
	}

	// Send done notification
	a.sendSessionUpdate(session.ID, SessionUpdate{
		SessionID: session.ID,
		Type:      "done",
	})
}

// sendSessionUpdate sends a session update notification
func (a *Agent) sendSessionUpdate(sessionID string, update SessionUpdate) {
	a.mu.RLock()
	conn := a.conn
	a.mu.RUnlock()

	if conn == nil {
		return
	}

	params, _ := json.Marshal(update)
	notif := JSONRPCNotification{
		JSONRPC: "2.0",
		Method:  "session/update",
		Params:  params,
	}

	conn.Send(notif)
}

// handleCancel handles cancellation of an operation
func (a *Agent) handleCancel(req *JSONRPCRequest) (*JSONRPCResponse, error) {
	var params CancelRequest
	if req.Params != nil {
		if err := json.Unmarshal(req.Params, &params); err != nil {
			return errorResponse(req.ID, ErrorCodeInvalidParams, "invalid params"), nil
		}
	}

	a.mu.Lock()
	cancel, exists := a.cancels[params.SessionID]
	if exists {
		cancel()
		delete(a.cancels, params.SessionID)
	}
	a.mu.Unlock()

	return successResponse(req.ID, map[string]bool{"cancelled": exists}), nil
}

// handleSetSessionModel handles model switching
func (a *Agent) handleSetSessionModel(req *JSONRPCRequest) (*JSONRPCResponse, error) {
	var params SetSessionModelRequest
	if req.Params != nil {
		if err := json.Unmarshal(req.Params, &params); err != nil {
			return errorResponse(req.ID, ErrorCodeInvalidParams, "invalid params"), nil
		}
	}

	if err := a.sessions.SetModel(params.SessionID, params.Model); err != nil {
		return errorResponse(req.ID, ErrorCodeSessionNotFound, err.Error()), nil
	}

	return successResponse(req.ID, map[string]bool{"success": true}), nil
}

// handleSetSessionMode handles mode switching
func (a *Agent) handleSetSessionMode(req *JSONRPCRequest) (*JSONRPCResponse, error) {
	var params SetSessionModeRequest
	if req.Params != nil {
		if err := json.Unmarshal(req.Params, &params); err != nil {
			return errorResponse(req.ID, ErrorCodeInvalidParams, "invalid params"), nil
		}
	}

	if err := a.sessions.SetMode(params.SessionID, params.ModeID); err != nil {
		return errorResponse(req.ID, ErrorCodeSessionNotFound, err.Error()), nil
	}

	return successResponse(req.ID, map[string]bool{"success": true}), nil
}

// handleShutdown handles shutdown request
func (a *Agent) handleShutdown(req *JSONRPCRequest) (*JSONRPCResponse, error) {
	// Cancel all ongoing operations
	a.mu.Lock()
	for _, cancel := range a.cancels {
		cancel()
	}
	a.cancels = make(map[string]context.CancelFunc)
	a.mu.Unlock()

	return successResponse(req.ID, map[string]bool{"success": true}), nil
}

// Helper functions

func successResponse(id interface{}, result interface{}) *JSONRPCResponse {
	data, _ := json.Marshal(result)
	return &JSONRPCResponse{
		JSONRPC: "2.0",
		ID:      id,
		Result:  data,
	}
}

func errorResponse(id interface{}, code int, message string) *JSONRPCResponse {
	return &JSONRPCResponse{
		JSONRPC: "2.0",
		ID:      id,
		Error: &JSONRPCError{
			Code:    code,
			Message: message,
		},
	}
}

// StdioConnection implements Connection over stdio
type StdioConnection struct {
	reader  *bufio.Reader
	writer  io.Writer
	encoder *json.Encoder
	mu      sync.Mutex
}

// NewStdioConnection creates a new stdio connection
func NewStdioConnection(reader io.Reader, writer io.Writer) *StdioConnection {
	return &StdioConnection{
		reader:  bufio.NewReader(reader),
		writer:  writer,
		encoder: json.NewEncoder(writer),
	}
}

// Send sends a message over stdio
func (c *StdioConnection) Send(msg interface{}) error {
	c.mu.Lock()
	defer c.mu.Unlock()

	return c.encoder.Encode(msg)
}

// Close closes the connection
func (c *StdioConnection) Close() error {
	return nil
}

// ReadRequest reads a JSON-RPC request from the connection
func (c *StdioConnection) ReadRequest() (*JSONRPCRequest, error) {
	line, err := c.reader.ReadBytes('\n')
	if err != nil {
		return nil, err
	}

	var req JSONRPCRequest
	if err := json.Unmarshal(line, &req); err != nil {
		return nil, err
	}

	return &req, nil
}

// RunServer runs the ACP server loop
func RunServer(agent *Agent, conn *StdioConnection) error {
	agent.SetConnection(conn)

	for {
		req, err := conn.ReadRequest()
		if err != nil {
			if err == io.EOF {
				return nil
			}
			continue
		}

		resp, err := agent.HandleRequest(req)
		if err != nil {
			resp = errorResponse(req.ID, ErrorCodeInternal, err.Error())
		}

		if resp != nil && req.ID != nil {
			if err := conn.Send(resp); err != nil {
				return err
			}
		}
	}
}
