// Package server provides the HTTP/WebSocket server
package server

import (
	"context"
	"fmt"
	"net/http"
	"time"

	"github.com/gin-contrib/cors"
	"github.com/gin-gonic/gin"
	"github.com/gorilla/websocket"

	"github.com/anthropics/opencode/internal/bus"
	"github.com/anthropics/opencode/internal/config"
	"github.com/anthropics/opencode/internal/message"
	"github.com/anthropics/opencode/internal/server/api"
	"github.com/anthropics/opencode/internal/session"
	"github.com/anthropics/opencode/internal/storage"
	"github.com/anthropics/opencode/internal/tool"
	"github.com/anthropics/opencode/pkg/types"
)

const (
	// Version is the server version
	Version = "0.1.0"
)

// Server is the HTTP/WebSocket server
type Server struct {
	config         *config.Config
	router         *gin.Engine
	sessionService *session.DefaultService
	messageService *message.DefaultService
	toolRegistry   *tool.DefaultRegistry
	eventBus       *bus.EventBus
	storage        *storage.FileStorage
	upgrader       websocket.Upgrader
	httpServer     *http.Server
}

// Options contains server options
type Options struct {
	Config         *config.Config
	SessionService *session.DefaultService
	MessageService *message.DefaultService
	ToolRegistry   *tool.DefaultRegistry
	EventBus       *bus.EventBus
	Storage        *storage.FileStorage
}

// New creates a new server
func New(opts Options) *Server {
	if opts.Config == nil {
		opts.Config = config.Global()
	}
	if opts.SessionService == nil {
		opts.SessionService = session.Global()
	}
	if opts.MessageService == nil {
		opts.MessageService = message.Global()
	}
	if opts.ToolRegistry == nil {
		opts.ToolRegistry = tool.Global()
	}
	if opts.EventBus == nil {
		opts.EventBus = bus.Global()
	}
	if opts.Storage == nil {
		opts.Storage = storage.Global()
	}

	// Set Gin mode
	gin.SetMode(gin.ReleaseMode)

	router := gin.New()
	router.Use(gin.Recovery())
	router.Use(requestLogger())

	s := &Server{
		config:         opts.Config,
		router:         router,
		sessionService: opts.SessionService,
		messageService: opts.MessageService,
		toolRegistry:   opts.ToolRegistry,
		eventBus:       opts.EventBus,
		storage:        opts.Storage,
		upgrader: websocket.Upgrader{
			CheckOrigin: func(r *http.Request) bool {
				return true // TODO: Implement proper origin check
			},
		},
	}

	s.setupMiddleware()
	s.setupRoutes()
	return s
}

// setupMiddleware configures middleware
func (s *Server) setupMiddleware() {
	// CORS
	s.router.Use(cors.New(cors.Config{
		AllowOrigins:     []string{"*"},
		AllowMethods:     []string{"GET", "POST", "PUT", "PATCH", "DELETE", "OPTIONS"},
		AllowHeaders:     []string{"Origin", "Content-Type", "Accept", "Authorization", "X-OpenCode-Directory"},
		ExposeHeaders:    []string{"Content-Length"},
		AllowCredentials: true,
		MaxAge:           12 * time.Hour,
	}))
}

// setupRoutes configures the router
func (s *Server) setupRoutes() {
	// Health check
	s.router.GET("/health", s.healthCheck)
	s.router.GET("/global/health", s.healthCheck)

	// Global event stream (SSE)
	s.router.GET("/global/event", s.globalEventStream)
	s.router.GET("/event", s.eventStream)

	// Paths
	s.router.GET("/path", s.getPaths)

	// Session routes
	s.router.GET("/session", s.listSessions)
	s.router.POST("/session", s.createSession)
	s.router.GET("/session/status", s.getSessionStatus)
	s.router.GET("/session/:sessionID", s.getSession)
	s.router.DELETE("/session/:sessionID", s.deleteSession)
	s.router.GET("/session/:sessionID/children", s.getSessionChildren)
	s.router.POST("/session/:sessionID/fork", s.forkSession)
	s.router.POST("/session/:sessionID/share", s.shareSession)
	s.router.DELETE("/session/:sessionID/share", s.unshareSession)
	s.router.POST("/session/:sessionID/abort", s.abortSession)

	// Message routes
	s.router.GET("/session/:sessionID/message", s.listMessages)
	s.router.POST("/session/:sessionID/message", s.createMessage)
	s.router.GET("/session/:sessionID/message/:messageID", s.getMessage)
	s.router.DELETE("/session/:sessionID/message/:messageID", s.deleteMessage)
	s.router.PATCH("/session/:sessionID/message/:messageID/part/:partID", s.updatePart)
	s.router.DELETE("/session/:sessionID/message/:messageID/part/:partID", s.deletePart)

	// Provider routes
	s.router.GET("/provider", s.listProviders)
	s.router.PUT("/auth/:providerID", s.setProviderAuth)

	// Model routes
	s.router.GET("/model", s.listModels)

	// Tool routes
	s.router.GET("/experimental/tool", s.listTools)
	s.router.GET("/experimental/tool/ids", s.listToolIDs)

	// Agent routes
	s.router.GET("/agent", s.listAgents)

	// File routes
	s.router.GET("/file", s.listFiles)
	s.router.GET("/file/content", s.getFileContent)

	// Search routes
	s.router.GET("/find", s.searchContent)
	s.router.GET("/find/file", s.searchFiles)

	// Config routes
	s.router.GET("/config", s.getConfig)
	s.router.PATCH("/config", s.updateConfig)

	// WebSocket
	s.router.GET("/ws", s.handleWebSocket)
}

// Start starts the server
func (s *Server) Start(ctx context.Context) error {
	addr := fmt.Sprintf("%s:%d", s.config.Server.Host, s.config.Server.Port)

	s.httpServer = &http.Server{
		Addr:    addr,
		Handler: s.router,
	}

	fmt.Printf("Server starting on %s\n", addr)
	return s.httpServer.ListenAndServe()
}

// Stop stops the server
func (s *Server) Stop(ctx context.Context) error {
	if s.httpServer != nil {
		return s.httpServer.Shutdown(ctx)
	}
	return nil
}

// requestLogger returns a logging middleware
func requestLogger() gin.HandlerFunc {
	return func(c *gin.Context) {
		start := time.Now()
		path := c.Request.URL.Path

		c.Next()

		// Skip logging for certain paths
		if path == "/health" || path == "/global/health" {
			return
		}

		latency := time.Since(start)
		status := c.Writer.Status()

		fmt.Printf("%s %s %d %v\n", c.Request.Method, path, status, latency)
	}
}

// Health check handler
func (s *Server) healthCheck(c *gin.Context) {
	c.JSON(http.StatusOK, api.HealthResponse{
		Status:  "ok",
		Version: Version,
	})
}

// Get paths handler
func (s *Server) getPaths(c *gin.Context) {
	c.JSON(http.StatusOK, api.PathsResponse{
		Home:      s.config.Paths.Home,
		State:     s.config.Paths.State,
		Config:    s.config.Paths.Config,
		Directory: s.config.Paths.Directory,
	})
}

// Session handlers

func (s *Server) listSessions(c *gin.Context) {
	directory := c.Query("directory")

	var sessions []*types.Session
	var err error

	if directory != "" {
		sessions, err = s.sessionService.ListByDirectory(c.Request.Context(), directory)
	} else {
		// List all sessions (need a project ID, using empty for now)
		sessions, err = s.sessionService.List(c.Request.Context(), "")
	}

	if err != nil {
		c.JSON(http.StatusInternalServerError, api.ErrorResponse{Error: err.Error()})
		return
	}

	c.JSON(http.StatusOK, api.ListSessionsResponse{
		Sessions: sessions,
		Total:    len(sessions),
	})
}

func (s *Server) createSession(c *gin.Context) {
	var req api.CreateSessionRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, api.ErrorResponse{Error: err.Error()})
		return
	}

	sess, err := s.sessionService.Create(c.Request.Context(), session.CreateOptions{
		Directory: req.Directory,
		Title:     req.Title,
		ParentID:  req.ParentID,
	})
	if err != nil {
		c.JSON(http.StatusInternalServerError, api.ErrorResponse{Error: err.Error()})
		return
	}

	c.JSON(http.StatusCreated, api.CreateSessionResponse{Session: sess})
}

func (s *Server) getSession(c *gin.Context) {
	sessionID := types.SessionID(c.Param("sessionID"))

	sess, err := s.sessionService.Get(c.Request.Context(), sessionID)
	if err != nil {
		if err == session.ErrNotFound {
			c.JSON(http.StatusNotFound, api.ErrorResponse{Error: "session not found"})
			return
		}
		c.JSON(http.StatusInternalServerError, api.ErrorResponse{Error: err.Error()})
		return
	}

	c.JSON(http.StatusOK, api.GetSessionResponse{Session: sess})
}

func (s *Server) deleteSession(c *gin.Context) {
	sessionID := types.SessionID(c.Param("sessionID"))

	if err := s.sessionService.Delete(c.Request.Context(), sessionID); err != nil {
		if err == session.ErrNotFound {
			c.JSON(http.StatusNotFound, api.ErrorResponse{Error: "session not found"})
			return
		}
		c.JSON(http.StatusInternalServerError, api.ErrorResponse{Error: err.Error()})
		return
	}

	c.Status(http.StatusNoContent)
}

func (s *Server) getSessionChildren(c *gin.Context) {
	sessionID := types.SessionID(c.Param("sessionID"))

	children, err := s.sessionService.GetChildren(c.Request.Context(), sessionID)
	if err != nil {
		c.JSON(http.StatusInternalServerError, api.ErrorResponse{Error: err.Error()})
		return
	}

	c.JSON(http.StatusOK, api.ListSessionsResponse{
		Sessions: children,
		Total:    len(children),
	})
}

func (s *Server) forkSession(c *gin.Context) {
	sessionID := types.SessionID(c.Param("sessionID"))

	var req api.ForkSessionRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, api.ErrorResponse{Error: err.Error()})
		return
	}

	forked, err := s.sessionService.Fork(c.Request.Context(), sessionID, session.ForkOptions{
		Title:     req.Title,
		MessageID: req.MessageID,
	})
	if err != nil {
		c.JSON(http.StatusInternalServerError, api.ErrorResponse{Error: err.Error()})
		return
	}

	c.JSON(http.StatusCreated, api.CreateSessionResponse{Session: forked})
}

func (s *Server) shareSession(c *gin.Context) {
	sessionID := types.SessionID(c.Param("sessionID"))

	share, err := s.sessionService.Share(c.Request.Context(), sessionID)
	if err != nil {
		c.JSON(http.StatusInternalServerError, api.ErrorResponse{Error: err.Error()})
		return
	}

	c.JSON(http.StatusOK, api.ShareSessionResponse{URL: share.URL})
}

func (s *Server) unshareSession(c *gin.Context) {
	sessionID := types.SessionID(c.Param("sessionID"))

	if err := s.sessionService.Unshare(c.Request.Context(), sessionID); err != nil {
		c.JSON(http.StatusInternalServerError, api.ErrorResponse{Error: err.Error()})
		return
	}

	c.Status(http.StatusNoContent)
}

func (s *Server) abortSession(c *gin.Context) {
	// TODO: Implement session abort
	c.Status(http.StatusNoContent)
}

func (s *Server) getSessionStatus(c *gin.Context) {
	// TODO: Implement session status tracking
	c.JSON(http.StatusOK, api.SessionStatusResponse{
		Sessions: make(map[string]api.SessionStatus),
	})
}

// Message handlers

func (s *Server) listMessages(c *gin.Context) {
	sessionID := types.SessionID(c.Param("sessionID"))

	messages, err := s.messageService.ListWithParts(c.Request.Context(), sessionID, 0)
	if err != nil {
		c.JSON(http.StatusInternalServerError, api.ErrorResponse{Error: err.Error()})
		return
	}

	c.JSON(http.StatusOK, api.ListMessagesResponse{Messages: messages})
}

func (s *Server) createMessage(c *gin.Context) {
	sessionID := types.SessionID(c.Param("sessionID"))

	var req api.CreateMessageRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, api.ErrorResponse{Error: err.Error()})
		return
	}

	role := req.Role
	if role == "" {
		role = types.RoleUser
	}

	msg, err := s.messageService.Create(c.Request.Context(), message.CreateOptions{
		SessionID: sessionID,
		Role:      role,
		Content:   req.Content,
	})
	if err != nil {
		c.JSON(http.StatusInternalServerError, api.ErrorResponse{Error: err.Error()})
		return
	}

	// TODO: Process message with AI and stream response

	c.JSON(http.StatusCreated, api.CreateMessageResponse{Message: msg})
}

func (s *Server) getMessage(c *gin.Context) {
	messageID := types.MessageID(c.Param("messageID"))

	msg, err := s.messageService.GetWithParts(c.Request.Context(), messageID)
	if err != nil {
		if err == message.ErrNotFound {
			c.JSON(http.StatusNotFound, api.ErrorResponse{Error: "message not found"})
			return
		}
		c.JSON(http.StatusInternalServerError, api.ErrorResponse{Error: err.Error()})
		return
	}

	c.JSON(http.StatusOK, api.GetMessageResponse{Message: msg})
}

func (s *Server) deleteMessage(c *gin.Context) {
	messageID := types.MessageID(c.Param("messageID"))

	if err := s.messageService.Delete(c.Request.Context(), messageID); err != nil {
		if err == message.ErrNotFound {
			c.JSON(http.StatusNotFound, api.ErrorResponse{Error: "message not found"})
			return
		}
		c.JSON(http.StatusInternalServerError, api.ErrorResponse{Error: err.Error()})
		return
	}

	c.Status(http.StatusNoContent)
}

func (s *Server) updatePart(c *gin.Context) {
	partID := types.PartID(c.Param("partID"))

	var req api.UpdatePartRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, api.ErrorResponse{Error: err.Error()})
		return
	}

	if err := s.messageService.UpdatePart(c.Request.Context(), partID, message.PartUpdate{
		Content: req.Content,
		Meta:    req.Meta,
	}); err != nil {
		c.JSON(http.StatusInternalServerError, api.ErrorResponse{Error: err.Error()})
		return
	}

	c.Status(http.StatusNoContent)
}

func (s *Server) deletePart(c *gin.Context) {
	partID := types.PartID(c.Param("partID"))

	if err := s.messageService.DeletePart(c.Request.Context(), partID); err != nil {
		c.JSON(http.StatusInternalServerError, api.ErrorResponse{Error: err.Error()})
		return
	}

	c.Status(http.StatusNoContent)
}

// Provider handlers

func (s *Server) listProviders(c *gin.Context) {
	// TODO: Implement provider listing
	c.JSON(http.StatusOK, api.ListProvidersResponse{
		Providers: []api.ProviderInfo{
			{ID: "anthropic", Name: "Anthropic", RequiresAuth: true},
			{ID: "openai", Name: "OpenAI", RequiresAuth: true},
		},
	})
}

func (s *Server) setProviderAuth(c *gin.Context) {
	// providerID := c.Param("providerID")

	var req api.SetAuthRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, api.ErrorResponse{Error: err.Error()})
		return
	}

	// TODO: Store API key securely

	c.Status(http.StatusNoContent)
}

// Model handlers

func (s *Server) listModels(c *gin.Context) {
	// TODO: Implement model listing from providers
	c.JSON(http.StatusOK, api.ListModelsResponse{
		Models: []api.ModelInfo{},
	})
}

// Tool handlers

func (s *Server) listTools(c *gin.Context) {
	tools := s.toolRegistry.List()

	result := make([]api.ToolInfo, len(tools))
	for i, t := range tools {
		result[i] = api.ToolInfo{
			ID:          string(t.ID),
			Name:        t.Name,
			Description: t.Description,
			Category:    string(t.Category),
			InputSchema: t.InputSchema,
		}
	}

	c.JSON(http.StatusOK, api.ListToolsResponse{Tools: result})
}

func (s *Server) listToolIDs(c *gin.Context) {
	tools := s.toolRegistry.List()

	ids := make([]string, len(tools))
	for i, t := range tools {
		ids[i] = string(t.ID)
	}

	c.JSON(http.StatusOK, gin.H{"ids": ids})
}

// Agent handlers

func (s *Server) listAgents(c *gin.Context) {
	// TODO: Implement agent listing
	c.JSON(http.StatusOK, api.ListAgentsResponse{
		Agents: []api.AgentInfo{
			{ID: "default", Name: "Default Agent", Mode: "primary"},
		},
	})
}

// File handlers

func (s *Server) listFiles(c *gin.Context) {
	// TODO: Implement file listing
	c.JSON(http.StatusOK, api.ListFilesResponse{
		Files: []api.FileInfo{},
		Path:  c.Query("path"),
	})
}

func (s *Server) getFileContent(c *gin.Context) {
	// TODO: Implement file content reading
	c.JSON(http.StatusOK, api.FileContentResponse{
		Content: "",
		Path:    c.Query("path"),
	})
}

// Search handlers

func (s *Server) searchContent(c *gin.Context) {
	// TODO: Implement content search
	c.JSON(http.StatusOK, api.SearchResponse{
		Results: []api.SearchResult{},
		Total:   0,
	})
}

func (s *Server) searchFiles(c *gin.Context) {
	// TODO: Implement file search
	c.JSON(http.StatusOK, api.SearchResponse{
		Results: []api.SearchResult{},
		Total:   0,
	})
}

// Config handlers

func (s *Server) getConfig(c *gin.Context) {
	// TODO: Implement config retrieval
	c.JSON(http.StatusOK, api.ConfigResponse{
		Config: make(map[string]interface{}),
	})
}

func (s *Server) updateConfig(c *gin.Context) {
	// TODO: Implement config update
	c.Status(http.StatusNoContent)
}

// WebSocket handler

func (s *Server) handleWebSocket(c *gin.Context) {
	conn, err := s.upgrader.Upgrade(c.Writer, c.Request, nil)
	if err != nil {
		return
	}
	defer conn.Close()

	// Subscribe to all events
	sub := s.eventBus.SubscribeAll()
	defer sub.Close()

	// Send connected event
	conn.WriteJSON(api.SSEEvent{Event: "connected", Data: nil})

	// Forward events to WebSocket
	go func() {
		for event := range sub.Events() {
			if err := conn.WriteJSON(event); err != nil {
				return
			}
		}
	}()

	// Read messages from WebSocket (keep connection alive)
	for {
		_, _, err := conn.ReadMessage()
		if err != nil {
			break
		}
	}
}
