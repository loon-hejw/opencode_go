// Package message provides message management
package message

import (
	"context"
	"errors"
	"fmt"
	"sort"
	"sync"
	"time"

	"github.com/anthropics/opencode/internal/bus"
	"github.com/anthropics/opencode/internal/storage"
	"github.com/anthropics/opencode/pkg/types"
	"github.com/oklog/ulid/v2"
)

// Service defines the message management interface
type Service interface {
	// Create creates a new message
	Create(ctx context.Context, opts CreateOptions) (*types.Message, error)

	// Get retrieves a message by ID
	Get(ctx context.Context, id types.MessageID) (*types.Message, error)

	// GetWithParts retrieves a message with its parts
	GetWithParts(ctx context.Context, id types.MessageID) (*types.MessageWithParts, error)

	// List returns all messages for a session
	List(ctx context.Context, sessionID types.SessionID) ([]*types.Message, error)

	// ListWithParts returns all messages with parts for a session
	ListWithParts(ctx context.Context, sessionID types.SessionID, limit int) ([]*types.MessageWithParts, error)

	// Update updates a message
	Update(ctx context.Context, id types.MessageID, opts UpdateOptions) (*types.Message, error)

	// Delete deletes a message
	Delete(ctx context.Context, id types.MessageID) error

	// AddPart adds a part to a message
	AddPart(ctx context.Context, messageID types.MessageID, part *types.Part) error

	// UpdatePart updates a message part
	UpdatePart(ctx context.Context, partID types.PartID, update PartUpdate) error

	// GetPart retrieves a part by ID
	GetPart(ctx context.Context, partID types.PartID) (*types.Part, error)

	// DeletePart deletes a message part
	DeletePart(ctx context.Context, partID types.PartID) error

	// Stream returns a channel of messages for streaming
	Stream(ctx context.Context, sessionID types.SessionID) (<-chan *types.Message, error)
}

// CreateOptions contains options for creating a message
type CreateOptions struct {
	ID        types.MessageID // Optional
	SessionID types.SessionID
	Role      types.MessageRole
	ParentID  *types.MessageID
	Content   string
}

// UpdateOptions contains options for updating a message
type UpdateOptions struct {
	Status *types.MessageStatus
	Error  *types.MessageError
}

// PartUpdate contains update data for a part
type PartUpdate struct {
	Content string                 // For text parts, append to content
	Meta    map[string]interface{} // Update metadata
	Delta   bool                   // If true, content is appended; if false, content replaces
}

// Event types for message events
const (
	EventMessageCreated = "message.created"
	EventMessageUpdated = "message.updated"
	EventMessageDeleted = "message.deleted"
	EventPartUpdated    = "message.part.updated"
	EventPartDeleted    = "message.part.deleted"
)

// MessageEvent represents a message event
type MessageEvent struct {
	Type      string         `json:"type"`
	Message   *types.Message `json:"message,omitempty"`
	Part      *types.Part    `json:"part,omitempty"`
	SessionID types.SessionID `json:"sessionID"`
	Delta     string         `json:"delta,omitempty"`
}

// DefaultService is the default message service implementation
type DefaultService struct {
	storage *storage.FileStorage
	bus     *bus.EventBus
	mu      sync.RWMutex
}

// NewService creates a new message service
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

// messagePath returns the storage path for a message
func (s *DefaultService) messagePath(sessionID types.SessionID, messageID types.MessageID) []string {
	return []string{"message", string(sessionID), string(messageID)}
}

// partPath returns the storage path for a part
func (s *DefaultService) partPath(messageID types.MessageID, partID types.PartID) []string {
	return []string{"part", string(messageID), string(partID)}
}

// Create creates a new message
func (s *DefaultService) Create(ctx context.Context, opts CreateOptions) (*types.Message, error) {
	// Generate ID if not provided
	id := opts.ID
	if id == "" {
		id = types.MessageID(ulid.Make().String())
	}

	now := time.Now()
	message := &types.Message{
		ID:        id,
		SessionID: opts.SessionID,
		Role:      opts.Role,
		Timestamp: now,
		ParentID:  opts.ParentID,
		Status:    types.StatusPending,
		Parts:     []types.Part{},
	}

	// Add initial text part if content provided
	if opts.Content != "" {
		part := types.Part{
			ID:        types.PartID(ulid.Make().String()),
			MessageID: id,
			SessionID: opts.SessionID,
			Type:      types.PartTypeText,
			Content:   opts.Content,
		}
		message.Parts = append(message.Parts, part)

		// Save part
		if err := s.storage.WriteJSON(ctx, s.partPath(id, part.ID), &part); err != nil {
			return nil, fmt.Errorf("message: create part failed: %w", err)
		}
	}

	// Save message
	path := s.messagePath(opts.SessionID, id)
	if err := s.storage.WriteJSON(ctx, path, message); err != nil {
		return nil, fmt.Errorf("message: create failed: %w", err)
	}

	// Publish event
	s.bus.Publish(EventMessageCreated, MessageEvent{
		Type:      EventMessageCreated,
		Message:   message,
		SessionID: opts.SessionID,
	})

	return message, nil
}

// Get retrieves a message by ID
func (s *DefaultService) Get(ctx context.Context, id types.MessageID) (*types.Message, error) {
	// We need to find the session ID first by searching
	sessions, err := s.storage.List(ctx, []string{"message"})
	if err != nil {
		return nil, fmt.Errorf("message: list sessions failed: %w", err)
	}

	for _, sessionID := range sessions {
		path := s.messagePath(types.SessionID(sessionID), id)
		var message types.Message
		if err := s.storage.ReadJSON(ctx, path, &message); err == nil {
			return &message, nil
		}
	}

	return nil, ErrNotFound
}

// GetWithParts retrieves a message with its parts
func (s *DefaultService) GetWithParts(ctx context.Context, id types.MessageID) (*types.MessageWithParts, error) {
	message, err := s.Get(ctx, id)
	if err != nil {
		return nil, err
	}

	// Load parts
	partIDs, err := s.storage.List(ctx, []string{"part", string(id)})
	if err != nil {
		// No parts directory is OK
		return &types.MessageWithParts{
			Message: message,
			Parts:   []types.Part{},
		}, nil
	}

	var parts []types.Part
	for _, partID := range partIDs {
		var part types.Part
		if err := s.storage.ReadJSON(ctx, s.partPath(id, types.PartID(partID)), &part); err == nil {
			parts = append(parts, part)
		}
	}

	return &types.MessageWithParts{
		Message: message,
		Parts:   parts,
	}, nil
}

// List returns all messages for a session
func (s *DefaultService) List(ctx context.Context, sessionID types.SessionID) ([]*types.Message, error) {
	messageIDs, err := s.storage.List(ctx, []string{"message", string(sessionID)})
	if err != nil {
		return nil, fmt.Errorf("message: list failed: %w", err)
	}

	var messages []*types.Message
	for _, id := range messageIDs {
		path := s.messagePath(sessionID, types.MessageID(id))
		var message types.Message
		if err := s.storage.ReadJSON(ctx, path, &message); err == nil {
			messages = append(messages, &message)
		}
	}

	// Sort by timestamp
	sort.Slice(messages, func(i, j int) bool {
		return messages[i].Timestamp.Before(messages[j].Timestamp)
	})

	return messages, nil
}

// ListWithParts returns all messages with parts for a session
func (s *DefaultService) ListWithParts(ctx context.Context, sessionID types.SessionID, limit int) ([]*types.MessageWithParts, error) {
	messages, err := s.List(ctx, sessionID)
	if err != nil {
		return nil, err
	}

	// Apply limit
	if limit > 0 && len(messages) > limit {
		messages = messages[len(messages)-limit:]
	}

	var result []*types.MessageWithParts
	for _, msg := range messages {
		// Load parts
		partIDs, _ := s.storage.List(ctx, []string{"part", string(msg.ID)})
		var parts []types.Part
		for _, partID := range partIDs {
			var part types.Part
			if err := s.storage.ReadJSON(ctx, s.partPath(msg.ID, types.PartID(partID)), &part); err == nil {
				parts = append(parts, part)
			}
		}

		result = append(result, &types.MessageWithParts{
			Message: msg,
			Parts:   parts,
		})
	}

	return result, nil
}

// Update updates a message
func (s *DefaultService) Update(ctx context.Context, id types.MessageID, opts UpdateOptions) (*types.Message, error) {
	message, err := s.Get(ctx, id)
	if err != nil {
		return nil, err
	}

	// Apply updates
	if opts.Status != nil {
		message.Status = *opts.Status
	}
	if opts.Error != nil {
		message.Error = opts.Error
	}

	// Save
	path := s.messagePath(message.SessionID, id)
	if err := s.storage.WriteJSON(ctx, path, message); err != nil {
		return nil, fmt.Errorf("message: update failed: %w", err)
	}

	// Publish event
	s.bus.Publish(EventMessageUpdated, MessageEvent{
		Type:      EventMessageUpdated,
		Message:   message,
		SessionID: message.SessionID,
	})

	return message, nil
}

// Delete deletes a message
func (s *DefaultService) Delete(ctx context.Context, id types.MessageID) error {
	message, err := s.Get(ctx, id)
	if err != nil {
		return err
	}

	// Delete parts
	if err := s.storage.Remove(ctx, []string{"part", string(id)}); err != nil {
		// Log but continue
	}

	// Delete message
	path := s.messagePath(message.SessionID, id)
	if err := s.storage.Remove(ctx, path); err != nil {
		return fmt.Errorf("message: delete failed: %w", err)
	}

	// Publish event
	s.bus.Publish(EventMessageDeleted, MessageEvent{
		Type:      EventMessageDeleted,
		Message:   message,
		SessionID: message.SessionID,
	})

	return nil
}

// AddPart adds a part to a message
func (s *DefaultService) AddPart(ctx context.Context, messageID types.MessageID, part *types.Part) error {
	message, err := s.Get(ctx, messageID)
	if err != nil {
		return err
	}

	// Generate ID if not set
	if part.ID == "" {
		part.ID = types.PartID(ulid.Make().String())
	}
	part.MessageID = messageID
	part.SessionID = message.SessionID

	// Save part
	if err := s.storage.WriteJSON(ctx, s.partPath(messageID, part.ID), part); err != nil {
		return fmt.Errorf("message: add part failed: %w", err)
	}

	// Publish event
	s.bus.Publish(EventPartUpdated, MessageEvent{
		Type:      EventPartUpdated,
		Part:      part,
		SessionID: message.SessionID,
	})

	return nil
}

// UpdatePart updates a message part
func (s *DefaultService) UpdatePart(ctx context.Context, partID types.PartID, update PartUpdate) error {
	part, err := s.GetPart(ctx, partID)
	if err != nil {
		return err
	}

	// Apply updates
	if update.Delta {
		part.Content += update.Content
	} else if update.Content != "" {
		part.Content = update.Content
	}

	if update.Meta != nil {
		if part.Meta == nil {
			part.Meta = make(map[string]interface{})
		}
		for k, v := range update.Meta {
			part.Meta[k] = v
		}
	}

	// Save
	if err := s.storage.WriteJSON(ctx, s.partPath(part.MessageID, partID), part); err != nil {
		return fmt.Errorf("message: update part failed: %w", err)
	}

	// Publish event
	delta := ""
	if update.Delta {
		delta = update.Content
	}
	s.bus.Publish(EventPartUpdated, MessageEvent{
		Type:      EventPartUpdated,
		Part:      part,
		SessionID: part.SessionID,
		Delta:     delta,
	})

	return nil
}

// GetPart retrieves a part by ID
func (s *DefaultService) GetPart(ctx context.Context, partID types.PartID) (*types.Part, error) {
	// Search through message directories
	messages, err := s.storage.List(ctx, []string{"part"})
	if err != nil {
		return nil, fmt.Errorf("message: list messages failed: %w", err)
	}

	for _, messageID := range messages {
		var part types.Part
		if err := s.storage.ReadJSON(ctx, s.partPath(types.MessageID(messageID), partID), &part); err == nil {
			return &part, nil
		}
	}

	return nil, ErrNotFound
}

// DeletePart deletes a message part
func (s *DefaultService) DeletePart(ctx context.Context, partID types.PartID) error {
	part, err := s.GetPart(ctx, partID)
	if err != nil {
		return err
	}

	if err := s.storage.Remove(ctx, s.partPath(part.MessageID, partID)); err != nil {
		return fmt.Errorf("message: delete part failed: %w", err)
	}

	// Publish event
	s.bus.Publish(EventPartDeleted, MessageEvent{
		Type:      EventPartDeleted,
		Part:      part,
		SessionID: part.SessionID,
	})

	return nil
}

// Stream returns a channel of messages for streaming
func (s *DefaultService) Stream(ctx context.Context, sessionID types.SessionID) (<-chan *types.Message, error) {
	ch := make(chan *types.Message, 100)

	// Subscribe to message events
	sub := s.bus.Subscribe(EventMessageCreated, EventMessageUpdated)

	go func() {
		defer close(ch)
		defer sub.Close()

		for {
			select {
			case <-ctx.Done():
				return
			case event, ok := <-sub.Events():
				if !ok {
					return
				}
				if msgEvent, ok := event.(MessageEvent); ok {
					if msgEvent.SessionID == sessionID && msgEvent.Message != nil {
						select {
						case ch <- msgEvent.Message:
						case <-ctx.Done():
							return
						}
					}
				}
			}
		}
	}()

	return ch, nil
}

// ErrNotFound is returned when a message or part is not found
var ErrNotFound = errors.New("message: not found")

// Global service instance
var globalService *DefaultService
var globalServiceOnce sync.Once

// Global returns the global message service
func Global() *DefaultService {
	globalServiceOnce.Do(func() {
		globalService = NewService(nil, nil)
	})
	return globalService
}

// SetGlobal sets the global message service
func SetGlobal(s *DefaultService) {
	globalService = s
}

// New creates a new message service (alias for NewService)
func New(store *storage.FileStorage, eventBus *bus.EventBus) *DefaultService {
	return NewService(store, eventBus)
}
