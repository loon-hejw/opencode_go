// Package bus provides event bus functionality
package bus

import (
	"sync"
)

// EventBus is the main event bus type
type EventBus struct {
	mu          sync.RWMutex
	handlers    map[string][]chan interface{}
	allHandlers []chan interface{}
	nextID      int
}

// NewEventBus creates a new event bus
func NewEventBus() *EventBus {
	return &EventBus{
		handlers: make(map[string][]chan interface{}),
	}
}

// Publish publishes an event to all subscribers
func (b *EventBus) Publish(eventType string, data interface{}) {
	b.mu.RLock()
	defer b.mu.RUnlock()

	// Send to specific event type handlers
	if handlers, ok := b.handlers[eventType]; ok {
		for _, ch := range handlers {
			select {
			case ch <- data:
			default:
				// Channel full, skip
			}
		}
	}

	// Send to all-event handlers
	for _, ch := range b.allHandlers {
		select {
		case ch <- data:
		default:
			// Channel full, skip
		}
	}
}

// Subscribe subscribes to one or more event types
func (b *EventBus) Subscribe(eventTypes ...string) *Subscription {
	b.mu.Lock()
	defer b.mu.Unlock()

	ch := make(chan interface{}, 100)
	sub := &Subscription{
		bus:        b,
		ch:         ch,
		eventTypes: eventTypes,
	}

	for _, eventType := range eventTypes {
		b.handlers[eventType] = append(b.handlers[eventType], ch)
	}

	return sub
}

// SubscribeAll subscribes to all events
func (b *EventBus) SubscribeAll() *Subscription {
	b.mu.Lock()
	defer b.mu.Unlock()

	ch := make(chan interface{}, 100)
	sub := &Subscription{
		bus:   b,
		ch:    ch,
		isAll: true,
	}

	b.allHandlers = append(b.allHandlers, ch)

	return sub
}

// Subscription represents an event subscription
type Subscription struct {
	bus        *EventBus
	ch         chan interface{}
	eventTypes []string
	isAll      bool
	closed     bool
	mu         sync.Mutex
}

// Events returns the event channel
func (s *Subscription) Events() <-chan interface{} {
	return s.ch
}

// Close closes the subscription
func (s *Subscription) Close() {
	s.mu.Lock()
	defer s.mu.Unlock()

	if s.closed {
		return
	}
	s.closed = true

	s.bus.mu.Lock()
	defer s.bus.mu.Unlock()

	if s.isAll {
		// Remove from all handlers
		for i, ch := range s.bus.allHandlers {
			if ch == s.ch {
				s.bus.allHandlers = append(s.bus.allHandlers[:i], s.bus.allHandlers[i+1:]...)
				break
			}
		}
	} else {
		// Remove from specific handlers
		for _, eventType := range s.eventTypes {
			handlers := s.bus.handlers[eventType]
			for i, ch := range handlers {
				if ch == s.ch {
					s.bus.handlers[eventType] = append(handlers[:i], handlers[i+1:]...)
					break
				}
			}
		}
	}

	close(s.ch)
}

// Legacy support types

// Event represents an event (legacy)
type Event struct {
	Type string
	Data interface{}
}

// Handler is a function that handles events (legacy)
type Handler func(event Event)

// Bus is an event bus interface (legacy)
type Bus interface {
	Publish(event Event)
	Subscribe(eventType string, handler Handler) func()
	SubscribeAll(handler Handler) func()
}

// Global bus instance
var globalBus *EventBus
var globalBusOnce sync.Once

// Global returns the global event bus
func Global() *EventBus {
	globalBusOnce.Do(func() {
		globalBus = NewEventBus()
	})
	return globalBus
}

// SetGlobal sets the global event bus
func SetGlobal(b *EventBus) {
	globalBus = b
}

// New creates a new EventBus (alias for NewEventBus)
func New() *EventBus {
	return NewEventBus()
}

// Close closes all subscriptions
func (b *EventBus) Close() {
	b.mu.Lock()
	defer b.mu.Unlock()

	// Close all handlers
	for _, handlers := range b.handlers {
		for _, ch := range handlers {
			close(ch)
		}
	}
	b.handlers = make(map[string][]chan interface{})

	for _, ch := range b.allHandlers {
		close(ch)
	}
	b.allHandlers = nil
}
