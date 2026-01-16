// Package permission provides the permission checker implementation
package permission

import (
	"context"
	"fmt"
	"strconv"
	"sync"
	"time"

	"github.com/anthropics/opencode/internal/bus"
)

// DefaultChecker is the default implementation of Checker
type DefaultChecker struct {
	mu        sync.RWMutex
	sessions  map[string]*SessionState
	eventBus  *bus.EventBus
	baseRules Ruleset
}

// CheckerOptions contains options for creating a checker
type CheckerOptions struct {
	EventBus  *bus.EventBus
	BaseRules Ruleset
}

// NewChecker creates a new permission checker
func NewChecker(opts CheckerOptions) *DefaultChecker {
	baseRules := opts.BaseRules
	if baseRules == nil {
		baseRules = DefaultRuleset()
	}

	eventBus := opts.EventBus
	if eventBus == nil {
		eventBus = bus.Global()
	}

	return &DefaultChecker{
		sessions:  make(map[string]*SessionState),
		eventBus:  eventBus,
		baseRules: baseRules,
	}
}

// getOrCreateSession gets or creates a session state
func (c *DefaultChecker) getOrCreateSession(sessionID string) *SessionState {
	c.mu.Lock()
	defer c.mu.Unlock()

	if state, ok := c.sessions[sessionID]; ok {
		return state
	}

	state := newSessionState()
	state.approved = append(state.approved, c.baseRules...)
	c.sessions[sessionID] = state
	return state
}

// Ask requests permission for an operation
func (c *DefaultChecker) Ask(ctx context.Context, req Request) error {
	state := c.getOrCreateSession(req.SessionID)

	// Generate ID if not provided
	if req.ID == "" {
		state.mu.Lock()
		state.nextID++
		req.ID = strconv.Itoa(state.nextID)
		state.mu.Unlock()
	}

	// Evaluate against approved rules
	state.mu.RLock()
	action := EvaluateRuleset(state.approved, req.Permission, req.Patterns)
	state.mu.RUnlock()

	// If covered by approved rules
	if action != nil {
		switch *action {
		case ActionAllow:
			return nil
		case ActionDeny:
			return &DeniedError{
				Permission: req.Permission,
				Pattern:    req.Patterns[0],
				Reason:     "denied by rule",
			}
		case ActionAsk:
			// Fall through to ask flow
		}
	}

	// No matching rule, need to ask
	return c.askUser(ctx, state, &req)
}

// askUser prompts user for permission
func (c *DefaultChecker) askUser(ctx context.Context, state *SessionState, req *Request) error {
	// Create response channel
	responseCh := make(chan *Response, 1)

	// Register pending request
	state.mu.Lock()
	state.pending[req.ID] = &pendingRequest{
		request:  req,
		response: responseCh,
	}
	state.mu.Unlock()

	// Cleanup on exit
	defer func() {
		state.mu.Lock()
		delete(state.pending, req.ID)
		state.mu.Unlock()
	}()

	// Publish permission asked event
	c.eventBus.Publish(EventPermissionAsked, PermissionEvent{
		Type:      EventPermissionAsked,
		Request:   req,
		Timestamp: time.Now(),
	})

	// Wait for response or context cancellation
	select {
	case <-ctx.Done():
		return ctx.Err()

	case resp := <-responseCh:
		return c.handleResponse(state, req, resp)
	}
}

// handleResponse processes a permission response
func (c *DefaultChecker) handleResponse(state *SessionState, req *Request, resp *Response) error {
	switch resp.Action {
	case ReplyOnce:
		// Allow this execution only
		return nil

	case ReplyAlways:
		// Add rules to approved
		state.mu.Lock()

		patterns := req.Always
		if len(patterns) == 0 {
			patterns = req.Patterns
		}

		for _, pattern := range patterns {
			state.approved = append(state.approved, Rule{
				Permission: req.Permission,
				Pattern:    pattern,
				Action:     ActionAllow,
			})
		}

		// Auto-approve other pending requests with matching patterns
		for id, pending := range state.pending {
			if id == req.ID {
				continue
			}

			if pending.request.Permission == req.Permission {
				// Check if all patterns would now be approved
				allApproved := true
				for _, p := range pending.request.Patterns {
					action := EvaluateRulesetSingle(state.approved, req.Permission, p)
					if action == nil || *action != ActionAllow {
						allApproved = false
						break
					}
				}

				if allApproved {
					// Send approval to waiting request
					select {
					case pending.response <- &Response{
						RequestID: pending.request.ID,
						Action:    ReplyOnce,
					}:
					default:
					}
				}
			}
		}

		state.mu.Unlock()

		// Publish approval event
		c.eventBus.Publish(EventPermissionApproved, PermissionEvent{
			Type:      EventPermissionApproved,
			Request:   req,
			Response:  resp,
			Timestamp: time.Now(),
		})

		return nil

	case ReplyReject:
		// Reject all pending requests for this session
		state.mu.Lock()
		for id, pending := range state.pending {
			if id != req.ID {
				select {
				case pending.response <- &Response{
					RequestID: pending.request.ID,
					Action:    ReplyReject,
					Feedback:  resp.Feedback,
				}:
				default:
				}
			}
		}
		state.mu.Unlock()

		return &RejectedError{
			Permission: req.Permission,
			Feedback:   resp.Feedback,
		}

	default:
		return fmt.Errorf("unknown reply action: %s", resp.Action)
	}
}

// Reply responds to a permission request
func (c *DefaultChecker) Reply(sessionID, requestID string, action ReplyAction, feedback string) error {
	state := c.getOrCreateSession(sessionID)

	state.mu.RLock()
	pending, ok := state.pending[requestID]
	state.mu.RUnlock()

	if !ok {
		return fmt.Errorf("permission request %s not found", requestID)
	}

	resp := &Response{
		RequestID: requestID,
		Action:    action,
		Feedback:  feedback,
	}

	// Send response
	select {
	case pending.response <- resp:
		return nil
	default:
		return fmt.Errorf("failed to send response to request %s", requestID)
	}
}

// GetPending returns pending permission requests for a session
func (c *DefaultChecker) GetPending(sessionID string) []*Request {
	state := c.getOrCreateSession(sessionID)

	state.mu.RLock()
	defer state.mu.RUnlock()

	requests := make([]*Request, 0, len(state.pending))
	for _, pending := range state.pending {
		requests = append(requests, pending.request)
	}
	return requests
}

// GetApproved returns approved rules for a session
func (c *DefaultChecker) GetApproved(sessionID string) Ruleset {
	state := c.getOrCreateSession(sessionID)

	state.mu.RLock()
	defer state.mu.RUnlock()

	result := make(Ruleset, len(state.approved))
	copy(result, state.approved)
	return result
}

// AddRule adds a rule to a session's approved rules
func (c *DefaultChecker) AddRule(sessionID string, rule Rule) {
	state := c.getOrCreateSession(sessionID)

	state.mu.Lock()
	defer state.mu.Unlock()

	state.approved = append(state.approved, rule)
}

// SetRuleset sets the base ruleset for a session
func (c *DefaultChecker) SetRuleset(sessionID string, ruleset Ruleset) {
	state := c.getOrCreateSession(sessionID)

	state.mu.Lock()
	defer state.mu.Unlock()

	state.approved = make(Ruleset, len(c.baseRules)+len(ruleset))
	copy(state.approved, c.baseRules)
	copy(state.approved[len(c.baseRules):], ruleset)
}

// CleanupSession removes session state
func (c *DefaultChecker) CleanupSession(sessionID string) {
	c.mu.Lock()
	defer c.mu.Unlock()

	if state, ok := c.sessions[sessionID]; ok {
		// Close all pending requests
		state.mu.Lock()
		for _, pending := range state.pending {
			close(pending.response)
		}
		state.mu.Unlock()

		delete(c.sessions, sessionID)
	}
}

// Global checker instance
var (
	globalChecker     *DefaultChecker
	globalCheckerOnce sync.Once
)

// Global returns the global permission checker
func Global() *DefaultChecker {
	globalCheckerOnce.Do(func() {
		globalChecker = NewChecker(CheckerOptions{})
	})
	return globalChecker
}

// SetGlobal sets the global permission checker
func SetGlobal(checker *DefaultChecker) {
	globalChecker = checker
}
