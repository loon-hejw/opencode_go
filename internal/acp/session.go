// Package acp provides session management for ACP
package acp

import (
	"fmt"
	"sync"
	"time"

	"github.com/google/uuid"
)

// SessionManager manages ACP sessions
type SessionManager struct {
	mu       sync.RWMutex
	sessions map[string]*SessionState
}

// NewSessionManager creates a new session manager
func NewSessionManager() *SessionManager {
	return &SessionManager{
		sessions: make(map[string]*SessionState),
	}
}

// Create creates a new session
func (m *SessionManager) Create(cwd string, mcpServers []MCPServer, model *ModelConfig) (*SessionState, error) {
	m.mu.Lock()
	defer m.mu.Unlock()

	session := &SessionState{
		ID:         uuid.New().String(),
		CWD:        cwd,
		MCPServers: mcpServers,
		CreatedAt:  time.Now(),
		Model:      model,
	}

	m.sessions[session.ID] = session
	return session, nil
}

// Load loads an existing session by ID
func (m *SessionManager) Load(sessionID, cwd string, mcpServers []MCPServer, model *ModelConfig) (*SessionState, error) {
	m.mu.Lock()
	defer m.mu.Unlock()

	session, exists := m.sessions[sessionID]
	if !exists {
		// Create new session with the provided ID
		session = &SessionState{
			ID:         sessionID,
			CWD:        cwd,
			MCPServers: mcpServers,
			CreatedAt:  time.Now(),
			Model:      model,
		}
		m.sessions[sessionID] = session
		return session, nil
	}

	// Update existing session
	if cwd != "" {
		session.CWD = cwd
	}
	if len(mcpServers) > 0 {
		session.MCPServers = mcpServers
	}
	if model != nil {
		session.Model = model
	}

	return session, nil
}

// Get returns a session by ID
func (m *SessionManager) Get(sessionID string) (*SessionState, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()

	session, exists := m.sessions[sessionID]
	if !exists {
		return nil, fmt.Errorf("session not found: %s", sessionID)
	}
	return session, nil
}

// SetModel sets the model for a session
func (m *SessionManager) SetModel(sessionID string, model *ModelConfig) error {
	m.mu.Lock()
	defer m.mu.Unlock()

	session, exists := m.sessions[sessionID]
	if !exists {
		return fmt.Errorf("session not found: %s", sessionID)
	}

	session.Model = model
	return nil
}

// SetMode sets the mode for a session
func (m *SessionManager) SetMode(sessionID, modeID string) error {
	m.mu.Lock()
	defer m.mu.Unlock()

	session, exists := m.sessions[sessionID]
	if !exists {
		return fmt.Errorf("session not found: %s", sessionID)
	}

	session.ModeID = modeID
	return nil
}

// Delete removes a session
func (m *SessionManager) Delete(sessionID string) {
	m.mu.Lock()
	defer m.mu.Unlock()

	delete(m.sessions, sessionID)
}

// List returns all session IDs
func (m *SessionManager) List() []string {
	m.mu.RLock()
	defer m.mu.RUnlock()

	ids := make([]string, 0, len(m.sessions))
	for id := range m.sessions {
		ids = append(ids, id)
	}
	return ids
}
