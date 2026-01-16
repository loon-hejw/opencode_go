package cli

import (
	"context"
	"fmt"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"text/tabwriter"

	"github.com/anthropics/opencode/internal/acp"
	"github.com/anthropics/opencode/internal/agent"
	"github.com/anthropics/opencode/internal/app"
	"github.com/anthropics/opencode/internal/server"
	"github.com/anthropics/opencode/internal/session"
	"github.com/anthropics/opencode/internal/tui"
	"github.com/anthropics/opencode/pkg/types"
	"github.com/spf13/cobra"
)

var (
	version   = "dev"
	commit    = "unknown"
	buildDate = "unknown"
)

// SetVersionInfo sets the version information from build flags
func SetVersionInfo(v, c, d string) {
	version = v
	commit = c
	buildDate = d
	app.Version = v
	app.Commit = c
}

var rootCmd = &cobra.Command{
	Use:   "opencode",
	Short: "OpenCode - AI-powered coding assistant",
	Long: `OpenCode is an open-source AI coding assistant that supports multiple AI providers.
It provides an interactive CLI and TUI for AI-assisted software development.`,
	SilenceUsage:  true,
	SilenceErrors: false,
}

func init() {
	// Add global flags
	rootCmd.PersistentFlags().StringP("config", "c", "", "config file path")
	rootCmd.PersistentFlags().BoolP("verbose", "v", false, "enable verbose output")
	rootCmd.PersistentFlags().StringP("directory", "d", "", "working directory")

	// Add subcommands
	rootCmd.AddCommand(runCmd)
	rootCmd.AddCommand(serveCmd)
	rootCmd.AddCommand(acpCmd)
	rootCmd.AddCommand(versionCmd)
	rootCmd.AddCommand(modelsCmd)
	rootCmd.AddCommand(sessionCmd)
	rootCmd.AddCommand(authCmd)
	rootCmd.AddCommand(toolsCmd)
}

// Execute runs the root command
func Execute() error {
	return rootCmd.Execute()
}

// getAppOptions extracts app options from command flags
func getAppOptions(cmd *cobra.Command) app.Options {
	configPath, _ := cmd.Flags().GetString("config")
	directory, _ := cmd.Flags().GetString("directory")
	verbose, _ := cmd.Flags().GetBool("verbose")

	return app.Options{
		ConfigPath: configPath,
		Directory:  directory,
		Verbose:    verbose,
	}
}

// runCmd starts the interactive TUI
var runCmd = &cobra.Command{
	Use:   "run [message...]",
	Short: "Start interactive AI assistant",
	Long:  "Start the interactive TUI for AI-assisted coding or send a message directly",
	RunE: func(cmd *cobra.Command, args []string) error {
		return app.Bootstrap(getAppOptions(cmd), func(a *app.App) error {
			// Get flags
			sessionID, _ := cmd.Flags().GetString("session")
			agentName, _ := cmd.Flags().GetString("agent")
			modelName, _ := cmd.Flags().GetString("model")
			noTUI, _ := cmd.Flags().GetBool("no-tui")

			// Create executor with provider manager
			executor := agent.NewExecutor(agent.ExecutorOptions{
				SessionService: a.SessionService,
				MessageService: a.MessageService,
				ToolRegistry:   a.ToolRegistry,
				ProviderMgr:    a.ProviderMgr,
				Config:         a.Config,
				EventBus:       a.EventBus,
			})

			// Direct message mode (non-interactive)
			if len(args) > 0 && noTUI {
				message := strings.Join(args, " ")
				return runNonInteractive(a, executor, sessionID, message, agentName, modelName)
			}

			// Interactive TUI mode
			return tui.Run(tui.AppOptions{
				SessionService: a.SessionService,
				MessageService: a.MessageService,
				EventBus:       a.EventBus,
				Executor:       executor,
				Config:         a.Config,
				SessionID:      types.SessionID(sessionID),
			})
		})
	},
}

func init() {
	runCmd.Flags().StringP("model", "m", "", "model to use (provider/model)")
	runCmd.Flags().StringP("session", "s", "", "session ID to continue")
	runCmd.Flags().StringP("agent", "a", "", "agent to use")
	runCmd.Flags().Bool("no-tools", false, "disable tool use")
	runCmd.Flags().Bool("no-tui", false, "run without TUI (non-interactive)")
}

// runNonInteractive runs a single message without TUI
func runNonInteractive(a *app.App, executor *agent.Executor, sessionID, message, agentName, modelName string) error {
	ctx := a.Context()

	// Create or get session
	var sess *types.Session
	var err error

	if sessionID != "" {
		sess, err = a.SessionService.Get(ctx, types.SessionID(sessionID))
		if err != nil {
			return fmt.Errorf("failed to get session: %w", err)
		}
	} else {
		// Create new session
		title := message
		if len(title) > 50 {
			title = title[:50] + "..."
		}
		// Use project ID from app instance
		projectID := types.ProjectID("default")
		if a.Instance().Project != nil && a.Instance().Project.ID != "" {
			projectID = types.ProjectID(a.Instance().Project.ID)
		}
		sess, err = a.SessionService.Create(ctx, session.CreateOptions{
			ProjectID: projectID,
			Directory: a.Instance().Directory,
			Title:     title,
		})
		if err != nil {
			return fmt.Errorf("failed to create session: %w", err)
		}
		fmt.Printf("Created session: %s\n", sess.ID)
	}

	// Execute prompt
	fmt.Println("Processing...")

	result, err := executor.Prompt(ctx, agent.PromptInput{
		SessionID: sess.ID,
		Content:   message,
		AgentName: agentName,
	})
	if err != nil {
		return fmt.Errorf("execution failed: %w", err)
	}

	// Get the last assistant message to display
	messages, _ := a.MessageService.ListWithParts(ctx, sess.ID, 0)
	for i := len(messages) - 1; i >= 0; i-- {
		msg := messages[i]
		if msg.Message.Role == types.RoleAssistant {
			fmt.Println("\n--- Response ---")
			for _, part := range msg.Parts {
				if part.Type == types.PartTypeText && part.Content != "" {
					fmt.Println(part.Content)
				}
			}
			break
		}
	}

	if result.Success {
		fmt.Println("\n--- Completed ---")
	} else {
		fmt.Printf("\n--- Completed with status: %s ---\n", result.FinishReason)
		if result.Error != "" {
			fmt.Printf("Error: %s\n", result.Error)
		}
	}

	if result.Usage != nil {
		fmt.Printf("Tokens used: %d (input: %d, output: %d)\n",
			result.Usage.TotalTokens,
			result.Usage.InputTokens,
			result.Usage.OutputTokens,
		)
		if result.Usage.Cost > 0 {
			fmt.Printf("Cost: $%.4f\n", result.Usage.Cost)
		}
	}

	return nil
}

// serveCmd starts the HTTP server
var serveCmd = &cobra.Command{
	Use:   "serve",
	Short: "Start the HTTP/WebSocket server",
	Long:  "Start the OpenCode server for API access and WebSocket connections",
	RunE: func(cmd *cobra.Command, args []string) error {
		return app.Bootstrap(getAppOptions(cmd), func(a *app.App) error {
			port, _ := cmd.Flags().GetInt("port")
			host, _ := cmd.Flags().GetString("host")

			// Update config with command line values
			if port != 0 {
				a.Config.Server.Port = port
			}
			if host != "" {
				a.Config.Server.Host = host
			}

			// Create server
			srv := server.New(server.Options{
				Config:         a.Config,
				SessionService: a.SessionService,
				MessageService: a.MessageService,
				ToolRegistry:   a.ToolRegistry,
				EventBus:       a.EventBus,
				Storage:        a.Storage,
			})

			// Handle shutdown
			ctx, stop := signal.NotifyContext(a.Context(), syscall.SIGINT, syscall.SIGTERM)
			defer stop()

			// Start server in goroutine
			errCh := make(chan error, 1)
			go func() {
				errCh <- srv.Start(ctx)
			}()

			// Wait for shutdown signal or error
			select {
			case <-ctx.Done():
				fmt.Println("\nShutting down server...")
				return srv.Stop(context.Background())
			case err := <-errCh:
				return err
			}
		})
	},
}

func init() {
	serveCmd.Flags().IntP("port", "P", 8080, "server port")
	serveCmd.Flags().String("host", "127.0.0.1", "server host")
}

// acpCmd starts the ACP server for editor integration
var acpCmd = &cobra.Command{
	Use:   "acp",
	Short: "Start ACP (Agent Client Protocol) server",
	Long: `Start an ACP server for integration with code editors.

ACP enables communication between OpenCode and compatible editors like:
- Zed
- JetBrains IDEs
- Neovim (with avante.nvim)
- Other ACP-compatible clients

The server communicates via JSON-RPC over stdio.`,
	RunE: func(cmd *cobra.Command, args []string) error {
		return app.Bootstrap(getAppOptions(cmd), func(a *app.App) error {
			// Create ACP agent
			agent := acp.NewAgent(&acp.Config{
				Name:    "opencode",
				Version: version,
				App:     a,
			})

			// Create stdio connection
			conn := acp.NewStdioConnection(os.Stdin, os.Stdout)

			// Handle shutdown
			ctx, stop := signal.NotifyContext(a.Context(), syscall.SIGINT, syscall.SIGTERM)
			defer stop()

			// Run server in goroutine
			errCh := make(chan error, 1)
			go func() {
				errCh <- acp.RunServer(agent, conn)
			}()

			// Wait for shutdown or error
			select {
			case <-ctx.Done():
				return nil
			case err := <-errCh:
				return err
			}
		})
	},
}

// versionCmd shows version information
var versionCmd = &cobra.Command{
	Use:   "version",
	Short: "Show version information",
	Run: func(cmd *cobra.Command, args []string) {
		fmt.Printf("OpenCode %s\n", version)
		fmt.Printf("Commit: %s\n", commit)
		fmt.Printf("Built: %s\n", buildDate)
	},
}

// modelsCmd lists available AI models
var modelsCmd = &cobra.Command{
	Use:   "models",
	Short: "List available AI models",
	RunE: func(cmd *cobra.Command, args []string) error {
		return app.Bootstrap(getAppOptions(cmd), func(a *app.App) error {
			providerFilter, _ := cmd.Flags().GetString("provider")

			fmt.Println("Available models:")
			fmt.Println()

			w := tabwriter.NewWriter(os.Stdout, 0, 0, 2, ' ', 0)
			fmt.Fprintln(w, "PROVIDER\tMODEL\tCONTEXT\tCAPABILITIES")

			for _, p := range a.ProviderMgr.List() {
				if providerFilter != "" && p.ID != providerFilter {
					continue
				}

				for _, m := range p.Models {
					caps := ""
					if m.Capabilities.ToolCall {
						caps += "tools "
					}
					if m.Capabilities.Input.Image {
						caps += "vision "
					}
					if m.Capabilities.Reasoning {
						caps += "reasoning "
					}
					fmt.Fprintf(w, "%s\t%s\t%d\t%s\n", p.ID, m.ID, m.Limit.Context, caps)
				}
			}
			w.Flush()
			return nil
		})
	},
}

func init() {
	modelsCmd.Flags().StringP("provider", "p", "", "filter by provider")
}

// sessionCmd manages sessions
var sessionCmd = &cobra.Command{
	Use:   "session",
	Short: "Manage sessions",
	Long:  "Create, list, and manage chat sessions",
}

var sessionListCmd = &cobra.Command{
	Use:   "list",
	Short: "List all sessions",
	RunE: func(cmd *cobra.Command, args []string) error {
		return app.Bootstrap(getAppOptions(cmd), func(a *app.App) error {
			directory, _ := cmd.Flags().GetString("directory")
			if directory == "" {
				directory = a.Instance().Directory
			}

			sessions, err := a.SessionService.ListByDirectory(cmd.Context(), directory)
			if err != nil {
				return err
			}

			if len(sessions) == 0 {
				fmt.Println("No sessions found.")
				return nil
			}

			w := tabwriter.NewWriter(os.Stdout, 0, 0, 2, ' ', 0)
			fmt.Fprintln(w, "ID\tTITLE\tCREATED\tMESSAGES")

			for _, s := range sessions {
				title := s.Title
				if title == "" {
					title = "(untitled)"
				}
				fmt.Fprintf(w, "%s\t%s\t%s\t%d\n",
					s.ID,
					truncate(title, 40),
					s.CreatedAt.Format("2006-01-02 15:04"),
					s.MessageCount,
				)
			}
			w.Flush()
			return nil
		})
	},
}

var sessionCreateCmd = &cobra.Command{
	Use:   "create",
	Short: "Create a new session",
	RunE: func(cmd *cobra.Command, args []string) error {
		return app.Bootstrap(getAppOptions(cmd), func(a *app.App) error {
			title, _ := cmd.Flags().GetString("title")

			sess, err := a.SessionService.Create(cmd.Context(), session.CreateOptions{
				Directory: a.Instance().Directory,
				Title:     title,
			})
			if err != nil {
				return err
			}

			fmt.Printf("Created session: %s\n", sess.ID)
			return nil
		})
	},
}

var sessionDeleteCmd = &cobra.Command{
	Use:   "delete [session-id]",
	Short: "Delete a session",
	Args:  cobra.ExactArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		return app.Bootstrap(getAppOptions(cmd), func(a *app.App) error {
			sessionID := types.SessionID(args[0])

			if err := a.SessionService.Delete(cmd.Context(), sessionID); err != nil {
				return err
			}

			fmt.Printf("Deleted session: %s\n", sessionID)
			return nil
		})
	},
}

func init() {
	sessionCmd.AddCommand(sessionListCmd)
	sessionCmd.AddCommand(sessionCreateCmd)
	sessionCmd.AddCommand(sessionDeleteCmd)

	sessionListCmd.Flags().String("directory", "", "filter by directory")
	sessionCreateCmd.Flags().StringP("title", "t", "", "session title")
}

// authCmd handles authentication
var authCmd = &cobra.Command{
	Use:   "auth",
	Short: "Manage authentication",
	Long:  "Authenticate with AI providers",
}

var authLoginCmd = &cobra.Command{
	Use:   "login [provider]",
	Short: "Login to a provider",
	Args:  cobra.ExactArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		return app.Bootstrap(getAppOptions(cmd), func(a *app.App) error {
			providerID := args[0]

			// Check if provider is valid
			p := a.ProviderMgr.Get(providerID)
			if p == nil {
				return fmt.Errorf("unknown provider: %s", providerID)
			}

			// Get API key from user
			fmt.Printf("Enter API key for %s: ", p.Name)
			var apiKey string
			fmt.Scanln(&apiKey)

			if apiKey == "" {
				return fmt.Errorf("API key cannot be empty")
			}

			// Save to config
			a.Config.SetProviderAPIKey(providerID, apiKey)
			if err := a.Config.Save(a.Config.Paths.Config); err != nil {
				return fmt.Errorf("failed to save config: %w", err)
			}

			fmt.Printf("Successfully authenticated with %s\n", p.Name)
			return nil
		})
	},
}

var authStatusCmd = &cobra.Command{
	Use:   "status",
	Short: "Show authentication status",
	RunE: func(cmd *cobra.Command, args []string) error {
		return app.Bootstrap(getAppOptions(cmd), func(a *app.App) error {
			fmt.Println("Authentication status:")
			fmt.Println()

			w := tabwriter.NewWriter(os.Stdout, 0, 0, 2, ' ', 0)
			fmt.Fprintln(w, "PROVIDER\tSTATUS")

			for _, p := range a.ProviderMgr.List() {
				status := "not configured"
				if a.Config.GetProviderAPIKey(p.ID) != "" {
					status = "configured"
				}
				fmt.Fprintf(w, "%s\t%s\n", p.Name, status)
			}
			w.Flush()
			return nil
		})
	},
}

func init() {
	authCmd.AddCommand(authLoginCmd)
	authCmd.AddCommand(authStatusCmd)
}

// toolsCmd lists available tools
var toolsCmd = &cobra.Command{
	Use:   "tools",
	Short: "List available tools",
	RunE: func(cmd *cobra.Command, args []string) error {
		return app.Bootstrap(getAppOptions(cmd), func(a *app.App) error {
			tools := a.ToolRegistry.List()

			if len(tools) == 0 {
				fmt.Println("No tools registered.")
				return nil
			}

			w := tabwriter.NewWriter(os.Stdout, 0, 0, 2, ' ', 0)
			fmt.Fprintln(w, "ID\tNAME\tCATEGORY\tDESCRIPTION")

			for _, t := range tools {
				fmt.Fprintf(w, "%s\t%s\t%s\t%s\n",
					t.ID,
					t.Name,
					t.Category,
					truncate(t.Description, 50),
				)
			}
			w.Flush()
			return nil
		})
	},
}

// truncate truncates string to max length
func truncate(s string, max int) string {
	if len(s) <= max {
		return s
	}
	return s[:max-3] + "..."
}
