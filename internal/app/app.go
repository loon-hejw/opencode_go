// Package app provides application initialization and lifecycle management
package app

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"sync"

	"github.com/anthropics/opencode/internal/agent"
	"github.com/anthropics/opencode/internal/bus"
	"github.com/anthropics/opencode/internal/config"
	"github.com/anthropics/opencode/internal/filewatcher"
	"github.com/anthropics/opencode/internal/lsp"
	"github.com/anthropics/opencode/internal/mcp"
	"github.com/anthropics/opencode/internal/message"
	"github.com/anthropics/opencode/internal/provider"
	"github.com/anthropics/opencode/internal/session"
	"github.com/anthropics/opencode/internal/skill"
	"github.com/anthropics/opencode/internal/storage"
	"github.com/anthropics/opencode/internal/tool"
	"github.com/anthropics/opencode/pkg/types"
)

// Version information
var (
	Version = "dev"
	Commit  = "unknown"
	Channel = "local"
)

// App represents the application instance
type App struct {
	Config         *config.Config
	Storage        *storage.FileStorage
	EventBus       *bus.EventBus
	SessionService *session.DefaultService
	MessageService *message.DefaultService
	ToolRegistry   *tool.DefaultRegistry
	ProviderMgr    *provider.Manager
	MCPManager     *mcp.Manager
	LSPManager     *lsp.Manager
	SkillRegistry  *skill.Registry
	FileWatcher    *filewatcher.Watcher

	instance   *Instance
	ctx        context.Context
	cancelFunc context.CancelFunc
	initOnce   sync.Once
}

// Instance represents the current working instance
type Instance struct {
	Directory string // Current working directory
	Worktree  string // Git worktree root
	Project   *Project
}

// Project represents project metadata
type Project struct {
	ID        string
	Name      string
	Directory string
	VCSType   string // git, none
	VCSRoot   string
	VCSBranch string
}

// Options for creating a new App
type Options struct {
	ConfigPath string
	Directory  string
	Verbose    bool
}

// global app instance
var (
	globalApp     *App
	globalAppOnce sync.Once
)

// Global returns the global app instance
func Global() *App {
	globalAppOnce.Do(func() {
		globalApp = &App{}
	})
	return globalApp
}

// New creates a new App instance
func New(opts Options) (*App, error) {
	// Load config
	cfg, err := config.Load(opts.ConfigPath)
	if err != nil {
		return nil, fmt.Errorf("failed to load config: %w", err)
	}

	// Determine working directory
	directory := opts.Directory
	if directory == "" {
		directory, _ = os.Getwd()
	}

	// Update paths
	cfg.Paths.Directory = directory

	// Create storage
	store := storage.New(cfg.StoragePath)

	// Create event bus
	eventBus := bus.New()

	// Create services
	sessionSvc := session.New(store)
	messageSvc := message.New(store, eventBus)
	toolRegistry := tool.NewRegistry()

	// Create provider manager
	providerMgr := provider.NewManager()

	// Create MCP manager
	mcpConfigs := make(map[string]mcp.ServerConfig)
	for name, cfg := range cfg.GetMCPServers() {
		serverType := mcp.ServerTypeLocal
		if cfg.Type == "remote" {
			serverType = mcp.ServerTypeRemote
		}
		mcpConfigs[name] = mcp.ServerConfig{
			Name:        name,
			Type:        serverType,
			Command:     cfg.Command,
			URL:         cfg.URL,
			Headers:     cfg.Headers,
			Environment: cfg.Environment,
			Enabled:     cfg.Enabled,
			Timeout:     cfg.Timeout,
		}
	}
	mcpManager := mcp.NewManager(mcp.ManagerOptions{
		Configs:  mcpConfigs,
		WorkDir:  directory,
		EventBus: eventBus,
	})

	// Create LSP manager
	lspManager := lsp.NewManager(lsp.ManagerOptions{
		ProjectRoot: directory,
		EventBus:    eventBus,
	})

	// Create skill registry
	skillRegistry := skill.NewRegistry(skill.RegistryOptions{
		ProjectRoot:         directory,
		IncludeClaudeSkills: true,
		IncludeGlobalSkills: true,
	})

	// Create file watcher
	fileWatcher, err := filewatcher.NewWatcher(filewatcher.Options{
		Root:     directory,
		GitDir:   findWorktree(directory),
		EventBus: eventBus,
	})
	if err != nil {
		// File watcher is optional, log but don't fail
		fileWatcher = nil
	}

	ctx, cancel := context.WithCancel(context.Background())

	app := &App{
		Config:         cfg,
		Storage:        store,
		EventBus:       eventBus,
		SessionService: sessionSvc,
		MessageService: messageSvc,
		ToolRegistry:   toolRegistry,
		ProviderMgr:    providerMgr,
		MCPManager:     mcpManager,
		LSPManager:     lspManager,
		SkillRegistry:  skillRegistry,
		FileWatcher:    fileWatcher,
		ctx:            ctx,
		cancelFunc:     cancel,
	}

	// Initialize instance
	app.instance = &Instance{
		Directory: directory,
		Worktree:  findWorktree(directory),
		Project:   initProject(directory),
	}

	return app, nil
}

// Initialize initializes all subsystems
func (a *App) Initialize(ctx context.Context) error {
	var initErr error
	a.initOnce.Do(func() {
		// Initialize storage
		if err := a.Storage.EnsureDir(ctx, ""); err != nil {
			initErr = fmt.Errorf("failed to initialize storage: %w", err)
			return
		}

		// Set Task tool provider to avoid import cycle
		tool.TaskToolProvider = func() *types.Tool {
			return agent.TaskTool()
		}

		// Register default tools
		a.registerDefaultTools()

		// Register skill tool
		skillTool := skill.SkillTool(a.SkillRegistry)
		a.ToolRegistry.Register(skillTool)

		// Initialize providers from config
		a.initializeProviders()

		// Start MCP connections (non-blocking)
		go func() {
			if err := a.MCPManager.Start(); err != nil {
				// Log error but don't fail initialization
				a.EventBus.Publish(mcp.EventMCPError, mcp.MCPEvent{
					Type:  mcp.EventMCPError,
					Error: err.Error(),
				})
			}
			// Register MCP tools after connection
			mcp.RegisterMCPTools(a.ToolRegistry, a.MCPManager)
		}()

		// Set global instances
		config.SetGlobal(a.Config)
		storage.SetGlobal(a.Storage)
		bus.SetGlobal(a.EventBus)
		session.SetGlobal(a.SessionService)
		message.SetGlobal(a.MessageService)
		tool.SetGlobal(a.ToolRegistry)
		mcp.SetGlobal(a.MCPManager)
		lsp.SetGlobal(a.LSPManager)
		skill.SetGlobal(a.SkillRegistry)

		// Start file watcher (non-blocking)
		if a.FileWatcher != nil {
			go func() {
				if err := a.FileWatcher.Start(); err != nil {
					// Log error but continue
					a.EventBus.Publish("filewatcher.error", map[string]string{
						"error": err.Error(),
					})
				}
			}()
			filewatcher.SetGlobal(a.FileWatcher)
		}
	})
	return initErr
}

// Instance returns the current instance
func (a *App) Instance() *Instance {
	return a.instance
}

// Context returns the app context
func (a *App) Context() context.Context {
	return a.ctx
}

// Shutdown gracefully shuts down the application
func (a *App) Shutdown() {
	if a.cancelFunc != nil {
		a.cancelFunc()
	}

	// Stop file watcher
	if a.FileWatcher != nil {
		a.FileWatcher.Stop()
	}

	// Stop MCP connections
	if a.MCPManager != nil {
		a.MCPManager.Stop()
	}

	// Stop LSP clients
	if a.LSPManager != nil {
		a.LSPManager.Shutdown()
	}

	// Close event bus subscriptions
	a.EventBus.Close()
}

// registerDefaultTools registers all default tools
func (a *App) registerDefaultTools() {
	// Register all built-in tools
	tool.RegisterBuiltinTools(a.ToolRegistry)
}

// initializeProviders initializes providers from config
func (a *App) initializeProviders() {
	// Register Anthropic if API key present
	if apiKey := a.Config.GetProviderAPIKey("anthropic"); apiKey != "" {
		a.ProviderMgr.Configure("anthropic", provider.ProviderConfig{
			APIKey:   apiKey,
			Endpoint: a.Config.GetProviderEndpoint("anthropic"),
		})
	}

	// Register OpenAI if API key present
	if apiKey := a.Config.GetProviderAPIKey("openai"); apiKey != "" {
		a.ProviderMgr.Configure("openai", provider.ProviderConfig{
			APIKey:   apiKey,
			Endpoint: a.Config.GetProviderEndpoint("openai"),
			OrgID:    a.Config.GetProviderOrgID("openai"),
		})
	}

	// Register Google if API key present
	if apiKey := a.Config.GetProviderAPIKey("google"); apiKey != "" {
		a.ProviderMgr.Configure("google", provider.ProviderConfig{
			APIKey:   apiKey,
			Endpoint: a.Config.GetProviderEndpoint("google"),
		})
	}
}

// findWorktree finds the git worktree root
func findWorktree(dir string) string {
	current := dir
	for {
		gitDir := filepath.Join(current, ".git")
		if _, err := os.Stat(gitDir); err == nil {
			return current
		}

		parent := filepath.Dir(current)
		if parent == current {
			// Reached root, no git repo
			return "/"
		}
		current = parent
	}
}

// initProject initializes project metadata
func initProject(dir string) *Project {
	name := filepath.Base(dir)
	vcsType := "none"
	vcsRoot := ""
	vcsBranch := ""

	worktree := findWorktree(dir)
	if worktree != "/" {
		vcsType = "git"
		vcsRoot = worktree
		// TODO: Get current branch
		vcsBranch = "main"
	}

	return &Project{
		ID:        generateProjectID(dir),
		Name:      name,
		Directory: dir,
		VCSType:   vcsType,
		VCSRoot:   vcsRoot,
		VCSBranch: vcsBranch,
	}
}

// generateProjectID generates a unique project ID from directory
func generateProjectID(dir string) string {
	// Simple hash of directory path
	hash := uint32(0)
	for _, c := range dir {
		hash = hash*31 + uint32(c)
	}
	return fmt.Sprintf("proj_%08x", hash)
}

// Bootstrap initializes the app with options and runs the provided function
func Bootstrap(opts Options, fn func(*App) error) error {
	app, err := New(opts)
	if err != nil {
		return err
	}

	if err := app.Initialize(context.Background()); err != nil {
		return err
	}

	defer app.Shutdown()

	return fn(app)
}
