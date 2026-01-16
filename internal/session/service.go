// Package session provides session management
package session

import (
	"context"
	"errors"
	"fmt"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/anthropics/opencode/internal/bus"
	"github.com/anthropics/opencode/internal/storage"
	"github.com/anthropics/opencode/pkg/types"
	"github.com/oklog/ulid/v2"
)

// Service defines the session management interface
type Service interface {
	// Create creates a new session
	Create(ctx context.Context, opts CreateOptions) (*types.Session, error)

	// Get retrieves a session by ID
	Get(ctx context.Context, id types.SessionID) (*types.Session, error)

	// GetBySlug retrieves a session by slug
	GetBySlug(ctx context.Context, slug string) (*types.Session, error)

	// List returns all sessions for a project
	List(ctx context.Context, projectID types.ProjectID) ([]*types.Session, error)

	// ListByDirectory returns all sessions for a directory
	ListByDirectory(ctx context.Context, directory string) ([]*types.Session, error)

	// Update updates a session
	Update(ctx context.Context, id types.SessionID, opts UpdateOptions) (*types.Session, error)

	// Touch updates the session's updated timestamp
	Touch(ctx context.Context, id types.SessionID) error

	// Delete deletes a session and its children
	Delete(ctx context.Context, id types.SessionID) error

	// Fork creates a copy of a session
	Fork(ctx context.Context, id types.SessionID, opts ForkOptions) (*types.Session, error)

	// Share creates a shareable link for a session
	Share(ctx context.Context, id types.SessionID) (*types.Share, error)

	// Unshare removes sharing for a session
	Unshare(ctx context.Context, id types.SessionID) error

	// Archive archives a session
	Archive(ctx context.Context, id types.SessionID) error

	// GetChildren returns child sessions
	GetChildren(ctx context.Context, id types.SessionID) ([]*types.Session, error)
}

// CreateOptions contains options for creating a session
type CreateOptions struct {
	ID        types.SessionID // Optional, will be generated if empty
	ProjectID types.ProjectID
	Directory string
	Title     string
	ParentID  *types.SessionID
}

// UpdateOptions contains options for updating a session
type UpdateOptions struct {
	Title   *string
	Summary *types.Summary
}

// ForkOptions contains options for forking a session
type ForkOptions struct {
	Title     string
	MessageID *types.MessageID // Fork at specific message
}

// Event types for session events
const (
	EventCreated = "session.created"
	EventUpdated = "session.updated"
	EventDeleted = "session.deleted"
)

// SessionEvent represents a session event
type SessionEvent struct {
	Type    string         `json:"type"`
	Session *types.Session `json:"session"`
}

// DefaultService is the default session service implementation
type DefaultService struct {
	storage *storage.FileStorage
	bus     *bus.EventBus
	mu      sync.RWMutex
}

// NewService creates a new session service
func NewService(store *storage.FileStorage, eventBus *bus.EventBus) *DefaultService {
	if store == nil {
		store = storage.Global()
	}
	if eventBus == nil {
		eventBus = bus.Global()
	}
	return &DefaultService{
		storage: store,
		bus:     eventBus,
	}
}

// storagePath returns the storage path for a session
func (s *DefaultService) storagePath(projectID types.ProjectID, sessionID types.SessionID) []string {
	return []string{"session", string(projectID), string(sessionID)}
}

// Create creates a new session
func (s *DefaultService) Create(ctx context.Context, opts CreateOptions) (*types.Session, error) {
	// Generate ID if not provided
	id := opts.ID
	if id == "" {
		id = types.SessionID(generateDescendingID())
	}

	// Generate slug
	slug := generateSlug(id)

	now := time.Now()
	session := &types.Session{
		ID:        id,
		Slug:      slug,
		ProjectID: opts.ProjectID,
		Directory: opts.Directory,
		ParentID:  opts.ParentID,
		Title:     opts.Title,
		Version:   "1.0.0",
		CreatedAt: now,
		UpdatedAt: now,
	}

	// Save to storage
	path := s.storagePath(opts.ProjectID, id)
	if err := s.storage.WriteJSON(ctx, path, session); err != nil {
		return nil, fmt.Errorf("session: create failed: %w", err)
	}

	// Publish event
	s.bus.Publish(EventCreated, SessionEvent{
		Type:    EventCreated,
		Session: session,
	})

	return session, nil
}

// Get retrieves a session by ID
func (s *DefaultService) Get(ctx context.Context, id types.SessionID) (*types.Session, error) {
	// First, try to find in the root session directory (legacy sessions without projectID)
	rootPath := []string{"session", string(id)}
	var session types.Session
	if err := s.storage.ReadJSON(ctx, rootPath, &session); err == nil {
		return &session, nil
	}

	// Then search across all projects
	projects, err := s.storage.List(ctx, []string{"session"})
	if err != nil {
		return nil, fmt.Errorf("session: list projects failed: %w", err)
	}

	for _, projectID := range projects {
		// Skip if it's a .json file (legacy session file, not a directory)
		if strings.HasSuffix(projectID, ".json") {
			continue
		}

		path := s.storagePath(types.ProjectID(projectID), id)
		if err := s.storage.ReadJSON(ctx, path, &session); err == nil {
			return &session, nil
		}
	}

	return nil, ErrNotFound
}

// GetBySlug retrieves a session by slug
func (s *DefaultService) GetBySlug(ctx context.Context, slug string) (*types.Session, error) {
	// Search all sessions for matching slug
	projects, err := s.storage.List(ctx, []string{"session"})
	if err != nil {
		return nil, fmt.Errorf("session: list projects failed: %w", err)
	}

	for _, projectID := range projects {
		sessions, err := s.storage.List(ctx, []string{"session", projectID})
		if err != nil {
			continue
		}

		for _, sessionID := range sessions {
			path := s.storagePath(types.ProjectID(projectID), types.SessionID(sessionID))
			var session types.Session
			if err := s.storage.ReadJSON(ctx, path, &session); err == nil {
				if session.Slug == slug {
					return &session, nil
				}
			}
		}
	}

	return nil, ErrNotFound
}

// List returns all sessions for a project
func (s *DefaultService) List(ctx context.Context, projectID types.ProjectID) ([]*types.Session, error) {
	sessionIDs, err := s.storage.List(ctx, []string{"session", string(projectID)})
	if err != nil {
		return nil, fmt.Errorf("session: list failed: %w", err)
	}

	var sessions []*types.Session
	for _, id := range sessionIDs {
		path := s.storagePath(projectID, types.SessionID(id))
		var session types.Session
		if err := s.storage.ReadJSON(ctx, path, &session); err == nil {
			sessions = append(sessions, &session)
		}
	}

	// Sort by updated time (most recent first)
	sort.Slice(sessions, func(i, j int) bool {
		return sessions[i].UpdatedAt.After(sessions[j].UpdatedAt)
	})

	return sessions, nil
}

// ListByDirectory returns all sessions for a directory
func (s *DefaultService) ListByDirectory(ctx context.Context, directory string) ([]*types.Session, error) {
	projects, err := s.storage.List(ctx, []string{"session"})
	if err != nil {
		return nil, fmt.Errorf("session: list projects failed: %w", err)
	}

	var sessions []*types.Session
	for _, projectID := range projects {
		sessionIDs, err := s.storage.List(ctx, []string{"session", projectID})
		if err != nil {
			continue
		}

		for _, sessionID := range sessionIDs {
			path := s.storagePath(types.ProjectID(projectID), types.SessionID(sessionID))
			var session types.Session
			if err := s.storage.ReadJSON(ctx, path, &session); err == nil {
				if session.Directory == directory {
					sessions = append(sessions, &session)
				}
			}
		}
	}

	// Sort by updated time (most recent first)
	sort.Slice(sessions, func(i, j int) bool {
		return sessions[i].UpdatedAt.After(sessions[j].UpdatedAt)
	})

	return sessions, nil
}

// Update updates a session
func (s *DefaultService) Update(ctx context.Context, id types.SessionID, opts UpdateOptions) (*types.Session, error) {
	session, err := s.Get(ctx, id)
	if err != nil {
		return nil, err
	}

	// Apply updates
	if opts.Title != nil {
		session.Title = *opts.Title
	}
	if opts.Summary != nil {
		session.Summary = opts.Summary
	}
	session.UpdatedAt = time.Now()

	// Save
	path := s.storagePath(session.ProjectID, id)
	if err := s.storage.WriteJSON(ctx, path, session); err != nil {
		return nil, fmt.Errorf("session: update failed: %w", err)
	}

	// Publish event
	s.bus.Publish(EventUpdated, SessionEvent{
		Type:    EventUpdated,
		Session: session,
	})

	return session, nil
}

// Touch updates the session's updated timestamp
func (s *DefaultService) Touch(ctx context.Context, id types.SessionID) error {
	session, err := s.Get(ctx, id)
	if err != nil {
		return err
	}

	session.UpdatedAt = time.Now()

	path := s.storagePath(session.ProjectID, id)
	if err := s.storage.WriteJSON(ctx, path, session); err != nil {
		return fmt.Errorf("session: touch failed: %w", err)
	}

	return nil
}

// Delete deletes a session and its children
func (s *DefaultService) Delete(ctx context.Context, id types.SessionID) error {
	session, err := s.Get(ctx, id)
	if err != nil {
		return err
	}

	// Delete children first
	children, err := s.GetChildren(ctx, id)
	if err == nil {
		for _, child := range children {
			if err := s.Delete(ctx, child.ID); err != nil {
				// Log but continue
			}
		}
	}

	// Delete messages
	if err := s.storage.Remove(ctx, []string{"message", string(id)}); err != nil {
		// Log but continue
	}

	// Delete session
	path := s.storagePath(session.ProjectID, id)
	if err := s.storage.Remove(ctx, path); err != nil {
		return fmt.Errorf("session: delete failed: %w", err)
	}

	// Publish event
	s.bus.Publish(EventDeleted, SessionEvent{
		Type:    EventDeleted,
		Session: session,
	})

	return nil
}

// Fork creates a copy of a session
func (s *DefaultService) Fork(ctx context.Context, id types.SessionID, opts ForkOptions) (*types.Session, error) {
	parent, err := s.Get(ctx, id)
	if err != nil {
		return nil, err
	}

	// Create new session
	title := opts.Title
	if title == "" {
		title = parent.Title + " (Fork)"
	}

	newSession, err := s.Create(ctx, CreateOptions{
		ProjectID: parent.ProjectID,
		Directory: parent.Directory,
		Title:     title,
		ParentID:  &id,
	})
	if err != nil {
		return nil, err
	}

	// TODO: Copy messages up to opts.MessageID

	return newSession, nil
}

// Share creates a shareable link for a session
func (s *DefaultService) Share(ctx context.Context, id types.SessionID) (*types.Share, error) {
	session, err := s.Get(ctx, id)
	if err != nil {
		return nil, err
	}

	// Generate share URL (simplified)
	share := &types.Share{
		URL: fmt.Sprintf("https://share.opencode.dev/s/%s", session.Slug),
	}

	// Update session
	session.Share = share
	session.UpdatedAt = time.Now()

	path := s.storagePath(session.ProjectID, id)
	if err := s.storage.WriteJSON(ctx, path, session); err != nil {
		return nil, fmt.Errorf("session: share failed: %w", err)
	}

	// Publish event
	s.bus.Publish(EventUpdated, SessionEvent{
		Type:    EventUpdated,
		Session: session,
	})

	return share, nil
}

// Unshare removes sharing for a session
func (s *DefaultService) Unshare(ctx context.Context, id types.SessionID) error {
	session, err := s.Get(ctx, id)
	if err != nil {
		return err
	}

	session.Share = nil
	session.UpdatedAt = time.Now()

	path := s.storagePath(session.ProjectID, id)
	if err := s.storage.WriteJSON(ctx, path, session); err != nil {
		return fmt.Errorf("session: unshare failed: %w", err)
	}

	// Publish event
	s.bus.Publish(EventUpdated, SessionEvent{
		Type:    EventUpdated,
		Session: session,
	})

	return nil
}

// Archive archives a session
func (s *DefaultService) Archive(ctx context.Context, id types.SessionID) error {
	session, err := s.Get(ctx, id)
	if err != nil {
		return err
	}

	now := time.Now()
	session.ArchivedAt = &now
	session.UpdatedAt = now

	path := s.storagePath(session.ProjectID, id)
	if err := s.storage.WriteJSON(ctx, path, session); err != nil {
		return fmt.Errorf("session: archive failed: %w", err)
	}

	// Publish event
	s.bus.Publish(EventUpdated, SessionEvent{
		Type:    EventUpdated,
		Session: session,
	})

	return nil
}

// GetChildren returns child sessions
func (s *DefaultService) GetChildren(ctx context.Context, id types.SessionID) ([]*types.Session, error) {
	session, err := s.Get(ctx, id)
	if err != nil {
		return nil, err
	}

	allSessions, err := s.List(ctx, session.ProjectID)
	if err != nil {
		return nil, err
	}

	var children []*types.Session
	for _, sess := range allSessions {
		if sess.ParentID != nil && *sess.ParentID == id {
			children = append(children, sess)
		}
	}

	return children, nil
}

// generateDescendingID generates a descending ULID for chronological ordering
func generateDescendingID() string {
	id := ulid.Make()
	// Invert the timestamp part to make newer IDs sort first
	bytes := id[:]
	for i := 0; i < 6; i++ {
		bytes[i] = 255 - bytes[i]
	}
	return ulid.ULID(bytes).String()
}

// generateSlug generates a human-readable slug from an ID
func generateSlug(id types.SessionID) string {
	// Use last 8 characters of ID as slug base
	idStr := string(id)
	if len(idStr) > 8 {
		idStr = idStr[len(idStr)-8:]
	}
	return strings.ToLower(idStr)
}

// ErrNotFound is returned when a session is not found
var ErrNotFound = errors.New("session: not found")

// Global service instance
var globalService *DefaultService
var globalServiceOnce sync.Once

// Global returns the global session service
func Global() *DefaultService {
	globalServiceOnce.Do(func() {
		globalService = NewService(nil, nil)
	})
	return globalService
}

// SetGlobal sets the global session service
func SetGlobal(s *DefaultService) {
	globalService = s
}

// New creates a new session service (alias for NewService)
func New(store *storage.FileStorage) *DefaultService {
	return NewService(store, nil)
}
