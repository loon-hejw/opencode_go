// Package server provides SSE (Server-Sent Events) handling
package server

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"time"

	"github.com/gin-gonic/gin"
)

const (
	// SSEHeartbeatInterval is the interval for SSE heartbeat
	SSEHeartbeatInterval = 30 * time.Second
)

// SSEWriter wraps gin context for SSE writing
type SSEWriter struct {
	c      *gin.Context
	writer io.Writer
	flusher http.Flusher
}

// NewSSEWriter creates a new SSE writer
func NewSSEWriter(c *gin.Context) *SSEWriter {
	flusher, _ := c.Writer.(http.Flusher)
	return &SSEWriter{
		c:       c,
		writer:  c.Writer,
		flusher: flusher,
	}
}

// WriteEvent writes an SSE event
func (w *SSEWriter) WriteEvent(event string, data interface{}) error {
	var dataStr string
	if data != nil {
		jsonData, err := json.Marshal(data)
		if err != nil {
			return err
		}
		dataStr = string(jsonData)
	}

	_, err := fmt.Fprintf(w.writer, "event: %s\ndata: %s\n\n", event, dataStr)
	if err != nil {
		return err
	}

	if w.flusher != nil {
		w.flusher.Flush()
	}
	return nil
}

// WriteData writes SSE data without event name
func (w *SSEWriter) WriteData(data interface{}) error {
	jsonData, err := json.Marshal(data)
	if err != nil {
		return err
	}

	_, err = fmt.Fprintf(w.writer, "data: %s\n\n", string(jsonData))
	if err != nil {
		return err
	}

	if w.flusher != nil {
		w.flusher.Flush()
	}
	return nil
}

// WriteHeartbeat writes a heartbeat comment
func (w *SSEWriter) WriteHeartbeat() error {
	_, err := fmt.Fprintf(w.writer, ": heartbeat\n\n")
	if err != nil {
		return err
	}

	if w.flusher != nil {
		w.flusher.Flush()
	}
	return nil
}

// globalEventStream handles the global SSE event stream
func (s *Server) globalEventStream(c *gin.Context) {
	// Set SSE headers
	c.Header("Content-Type", "text/event-stream")
	c.Header("Cache-Control", "no-cache")
	c.Header("Connection", "keep-alive")
	c.Header("Access-Control-Allow-Origin", "*")

	sse := NewSSEWriter(c)

	// Send connected event
	if err := sse.WriteEvent("server.connected", map[string]string{
		"version": Version,
	}); err != nil {
		return
	}

	// Subscribe to all events
	sub := s.eventBus.SubscribeAll()
	defer sub.Close()

	// Create channels for coordination
	done := c.Request.Context().Done()
	heartbeat := time.NewTicker(SSEHeartbeatInterval)
	defer heartbeat.Stop()

	for {
		select {
		case <-done:
			return
		case <-heartbeat.C:
			if err := sse.WriteHeartbeat(); err != nil {
				return
			}
		case event, ok := <-sub.Events():
			if !ok {
				return
			}
			if err := sse.WriteData(event); err != nil {
				return
			}
		}
	}
}

// eventStream handles the instance-level SSE event stream
func (s *Server) eventStream(c *gin.Context) {
	// Set SSE headers
	c.Header("Content-Type", "text/event-stream")
	c.Header("Cache-Control", "no-cache")
	c.Header("Connection", "keep-alive")
	c.Header("Access-Control-Allow-Origin", "*")

	sse := NewSSEWriter(c)

	// Send connected event
	if err := sse.WriteEvent("server.connected", map[string]string{
		"version": Version,
	}); err != nil {
		return
	}

	// Subscribe to all events
	sub := s.eventBus.SubscribeAll()
	defer sub.Close()

	// Create channels for coordination
	done := c.Request.Context().Done()
	heartbeat := time.NewTicker(SSEHeartbeatInterval)
	defer heartbeat.Stop()

	for {
		select {
		case <-done:
			return
		case <-heartbeat.C:
			if err := sse.WriteHeartbeat(); err != nil {
				return
			}
		case event, ok := <-sub.Events():
			if !ok {
				return
			}
			if err := sse.WriteData(event); err != nil {
				return
			}
		}
	}
}

// StreamingResponse handles streaming JSON responses
type StreamingResponse struct {
	c       *gin.Context
	writer  io.Writer
	flusher http.Flusher
	started bool
}

// NewStreamingResponse creates a new streaming response
func NewStreamingResponse(c *gin.Context) *StreamingResponse {
	flusher, _ := c.Writer.(http.Flusher)
	return &StreamingResponse{
		c:       c,
		writer:  c.Writer,
		flusher: flusher,
	}
}

// Start starts the streaming response
func (sr *StreamingResponse) Start() {
	if !sr.started {
		sr.c.Header("Content-Type", "application/json")
		sr.c.Header("Transfer-Encoding", "chunked")
		sr.started = true
	}
}

// WriteChunk writes a chunk of data
func (sr *StreamingResponse) WriteChunk(data interface{}) error {
	sr.Start()

	jsonData, err := json.Marshal(data)
	if err != nil {
		return err
	}

	_, err = sr.writer.Write(jsonData)
	if err != nil {
		return err
	}

	if sr.flusher != nil {
		sr.flusher.Flush()
	}
	return nil
}

// End ends the streaming response
func (sr *StreamingResponse) End() {
	if sr.flusher != nil {
		sr.flusher.Flush()
	}
}
