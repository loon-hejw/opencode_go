// Package tui provides terminal user interface components
package tui

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/anthropics/opencode/internal/agent"
	"github.com/anthropics/opencode/internal/bus"
	"github.com/anthropics/opencode/internal/config"
	"github.com/anthropics/opencode/internal/message"
	"github.com/anthropics/opencode/internal/session"
	"github.com/anthropics/opencode/pkg/types"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
)

// Route represents the current TUI route
type Route int

const (
	RouteHome Route = iota
	RouteSession
)

// Model represents the main TUI model
type Model struct {
	// State
	route         Route
	width         int
	height        int
	ready         bool
	quitting      bool
	err           error

	// Current session
	sessionID     types.SessionID
	sessions      []*types.Session
	messages      []*types.MessageWithParts

	// UI Components
	prompt        *PromptModel
	messageList   *MessageListModel
	sidebar       *SidebarModel
	statusBar     *StatusBarModel
	dialog        *DialogModel
	help          *HelpModel

	// Services
	sessionSvc    *session.DefaultService
	messageSvc    *message.DefaultService
	eventBus      *bus.EventBus
	executor      *agent.Executor
	cfg           *config.Config

	// State
	showSidebar   bool
	showHelp      bool
	focusedPane   FocusPane
	agentName     string
	modelName     string
	isProcessing  bool

	// Subscriptions
	ctx           context.Context
	cancel        context.CancelFunc
}

// FocusPane represents which pane is focused
type FocusPane int

const (
	FocusPanePrompt FocusPane = iota
	FocusPaneMessages
	FocusPaneSidebar
	FocusPaneDialog
)

// AppOptions contains options for creating the TUI app
type AppOptions struct {
	SessionService *session.DefaultService
	MessageService *message.DefaultService
	EventBus       *bus.EventBus
	Executor       *agent.Executor
	Config         *config.Config
	SessionID      types.SessionID
}

// New creates a new TUI model
func New(opts AppOptions) *Model {
	ctx, cancel := context.WithCancel(context.Background())

	m := &Model{
		route:       RouteHome,
		sessionSvc:  opts.SessionService,
		messageSvc:  opts.MessageService,
		eventBus:    opts.EventBus,
		executor:    opts.Executor,
		cfg:         opts.Config,
		ctx:         ctx,
		cancel:      cancel,
		showSidebar: false,
		focusedPane: FocusPanePrompt,
		agentName:   "default",
		modelName:   "claude-3-5-sonnet-20241022",
	}

	// Initialize components
	m.prompt = NewPromptModel()
	m.messageList = NewMessageListModel()
	m.sidebar = NewSidebarModel()
	m.statusBar = NewStatusBarModel()
	m.dialog = NewDialogModel()
	m.help = NewHelpModel()

	// If session ID provided, switch to session route
	if opts.SessionID != "" {
		m.sessionID = opts.SessionID
		m.route = RouteSession
	}

	return m
}

// Init initializes the TUI
func (m *Model) Init() tea.Cmd {
	return tea.Batch(
		tea.EnterAltScreen,
		m.loadSessions,
		m.subscribeToEvents,
	)
}

// Update handles messages
func (m *Model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	var cmds []tea.Cmd

	switch msg := msg.(type) {
	case tea.KeyMsg:
		cmd := m.handleKeyPress(msg)
		if cmd != nil {
			cmds = append(cmds, cmd)
		}

	case tea.WindowSizeMsg:
		m.width = msg.Width
		m.height = msg.Height
		m.ready = true
		m.updateComponentSizes()

	case sessionsLoadedMsg:
		m.sessions = msg.sessions
		if len(m.sessions) > 0 && m.sessionID == "" {
			// Don't auto-select session, stay on home
		}

	case messagesLoadedMsg:
		m.messages = msg.messages
		m.messageList.SetMessages(m.messages)

	case promptResultMsg:
		m.isProcessing = false
		if msg.err != nil {
			m.err = msg.err
			// Show error in status bar
			m.statusBar.SetMessage("Error: " + msg.err.Error())
			// Add error message to display
			m.addErrorToDisplay(msg.err.Error())
		} else {
			m.messages = msg.messages
			m.messageList.SetMessages(m.messages)
		}

	case sessionCreatedMsg:
		m.sessionID = msg.session.ID
		m.route = RouteSession
		cmds = append(cmds, m.loadMessages)

	case sessionCreatedForPromptMsg:
		// Session was created for a new prompt, now execute the prompt
		m.sessionID = msg.session.ID
		m.route = RouteSession
		cmds = append(cmds, m.executePromptAsync(msg.content))

	case agentEventMsg:
		cmd := m.handleAgentEvent(msg.event)
		if cmd != nil {
			cmds = append(cmds, cmd)
		}

	case errMsg:
		m.err = msg.err
		m.isProcessing = false
		m.statusBar.SetMessage("Error: " + msg.err.Error())
		m.addErrorToDisplay(msg.err.Error())

	case quitMsg:
		m.quitting = true
		return m, tea.Quit
	}

	// Update focused component
	switch m.focusedPane {
	case FocusPanePrompt:
		newPrompt, cmd := m.prompt.Update(msg)
		m.prompt = newPrompt.(*PromptModel)
		if cmd != nil {
			cmds = append(cmds, cmd)
		}

	case FocusPaneMessages:
		newList, cmd := m.messageList.Update(msg)
		m.messageList = newList.(*MessageListModel)
		if cmd != nil {
			cmds = append(cmds, cmd)
		}

	case FocusPaneSidebar:
		newSidebar, cmd := m.sidebar.Update(msg)
		m.sidebar = newSidebar.(*SidebarModel)
		if cmd != nil {
			cmds = append(cmds, cmd)
		}
	}

	return m, tea.Batch(cmds...)
}

// View renders the TUI
func (m *Model) View() string {
	if !m.ready {
		return "Loading..."
	}

	if m.quitting {
		return "Goodbye!\n"
	}

	// Update status bar stats
	m.statusBar.SetStats(StatusStats{
		CurrentAgent: m.agentName,
		CurrentModel: m.modelName,
		IsProcessing: m.isProcessing,
	})

	// Show help overlay if active
	if m.showHelp {
		return m.help.View()
	}

	// Show dialog if active
	if m.dialog.IsActive() {
		return m.renderWithDialog()
	}

	switch m.route {
	case RouteHome:
		return m.renderHome()
	case RouteSession:
		return m.renderSession()
	default:
		return m.renderHome()
	}
}

// renderHome renders the home screen
func (m *Model) renderHome() string {
	// Calculate layout
	contentHeight := m.height - 2 // Status bar

	// Logo
	logo := m.renderLogo()

	// Prompt
	promptView := m.prompt.View()

	// Tips (if space allows)
	var tips string
	if m.width > 80 {
		tips = m.renderTips()
	}

	// Main content
	var content string
	if tips != "" {
		// Side by side layout
		leftWidth := m.width * 2 / 3
		rightWidth := m.width - leftWidth - 1

		leftStyle := lipgloss.NewStyle().
			Width(leftWidth).
			Height(contentHeight)

		rightStyle := lipgloss.NewStyle().
			Width(rightWidth).
			Height(contentHeight).
			PaddingLeft(2)

		left := leftStyle.Render(lipgloss.JoinVertical(lipgloss.Center, logo, promptView))
		right := rightStyle.Render(tips)

		content = lipgloss.JoinHorizontal(lipgloss.Top, left, right)
	} else {
		// Centered layout
		centerStyle := lipgloss.NewStyle().
			Width(m.width).
			Height(contentHeight).
			Align(lipgloss.Center)

		content = centerStyle.Render(lipgloss.JoinVertical(lipgloss.Center, logo, promptView))
	}

	// Status bar
	statusBar := m.statusBar.View()

	return lipgloss.JoinVertical(lipgloss.Left, content, statusBar)
}

// renderSession renders the session screen
func (m *Model) renderSession() string {
	// Calculate layout
	headerHeight := 1
	footerHeight := 1
	statusBarHeight := 1
	promptHeight := 3

	contentHeight := m.height - headerHeight - footerHeight - statusBarHeight - promptHeight

	// Header
	header := m.renderHeader()

	// Main content area
	var mainContent string
	if m.showSidebar {
		sidebarWidth := 30
		messagesWidth := m.width - sidebarWidth - 1

		// Sidebar
		m.sidebar.SetSize(sidebarWidth, contentHeight)
		m.sidebar.SetSessions(m.sessions)
		m.sidebar.SetSelected(m.sessionID)
		sidebarView := m.sidebar.View()

		// Messages
		m.messageList.SetSize(messagesWidth, contentHeight)
		messagesView := m.messageList.View()

		// Divider
		divider := lipgloss.NewStyle().
			Width(1).
			Height(contentHeight).
			Background(lipgloss.Color("240")).
			Render(strings.Repeat("│\n", contentHeight))

		mainContent = lipgloss.JoinHorizontal(lipgloss.Top, sidebarView, divider, messagesView)
	} else {
		m.messageList.SetSize(m.width, contentHeight)
		mainContent = m.messageList.View()
	}

	// Prompt
	m.prompt.SetWidth(m.width)
	promptView := m.prompt.View()

	// Footer
	footer := m.renderFooter()

	// Status bar
	statusBar := m.statusBar.View()

	return lipgloss.JoinVertical(lipgloss.Left,
		header,
		mainContent,
		promptView,
		footer,
		statusBar,
	)
}

// renderWithDialog renders the main content with dialog overlay
func (m *Model) renderWithDialog() string {
	var base string
	switch m.route {
	case RouteHome:
		base = m.renderHome()
	case RouteSession:
		base = m.renderSession()
	}

	// Overlay dialog
	dialogView := m.dialog.View()

	// Center dialog over base
	return m.overlayDialog(base, dialogView)
}

// overlayDialog overlays a dialog on the base view
func (m *Model) overlayDialog(base, dialog string) string {
	baseLines := strings.Split(base, "\n")
	dialogLines := strings.Split(dialog, "\n")

	// Calculate dialog position (centered)
	dialogWidth := lipgloss.Width(dialog)
	dialogHeight := len(dialogLines)

	startX := (m.width - dialogWidth) / 2
	startY := (m.height - dialogHeight) / 2

	if startX < 0 {
		startX = 0
	}
	if startY < 0 {
		startY = 0
	}

	// Overlay dialog on base
	for i, line := range dialogLines {
		y := startY + i
		if y < len(baseLines) {
			// Insert dialog line into base
			baseLine := baseLines[y]
			baseRunes := []rune(baseLine)

			// Pad base line if needed
			for len(baseRunes) < startX+lipgloss.Width(line) {
				baseRunes = append(baseRunes, ' ')
			}

			// Replace portion with dialog
			dialogRunes := []rune(line)
			for j, r := range dialogRunes {
				if startX+j < len(baseRunes) {
					baseRunes[startX+j] = r
				}
			}

			baseLines[y] = string(baseRunes)
		}
	}

	return strings.Join(baseLines, "\n")
}

// renderLogo renders the OpenCode logo
func (m *Model) renderLogo() string {
	logo := `
   ____                   ____          _
  / __ \                 / ___|___   __| | ___
 | |  | |_ __   ___ _ __ | |   / _ \ / _' |/ _ \
 | |  | | '_ \ / _ \ '_ \| |  | (_) | (_| |  __/
 | |__| | |_) |  __/ | | | |___\___/ \__,_|\___|
  \____/| .__/ \___|_| |_|\____|
        | |
        |_|
`
	logoStyle := lipgloss.NewStyle().
		Foreground(lipgloss.Color("39")).
		Bold(true)

	return logoStyle.Render(logo)
}

// renderTips renders helpful tips
func (m *Model) renderTips() string {
	tips := []string{
		"Welcome to OpenCode!",
		"",
		"Quick Start:",
		"• Type your message and press Enter to send",
		"• Use Ctrl+C to cancel current operation",
		"• Press ? for help",
		"",
		"Shortcuts:",
		"• Ctrl+L - Clear screen",
		"• Ctrl+N - New session",
		"• Ctrl+S - Toggle sidebar",
		"• Tab    - Cycle focus",
	}

	tipsStyle := lipgloss.NewStyle().
		Border(lipgloss.RoundedBorder()).
		BorderForeground(lipgloss.Color("240")).
		Padding(1, 2)

	return tipsStyle.Render(strings.Join(tips, "\n"))
}

// renderHeader renders the session header
func (m *Model) renderHeader() string {
	title := "OpenCode"
	if m.sessionID != "" {
		// Get session title
		for _, s := range m.sessions {
			if s.ID == m.sessionID {
				if s.Title != "" {
					title = s.Title
				}
				break
			}
		}
	}

	// Status indicator
	status := "●"
	statusColor := "green"
	if m.isProcessing {
		status = "◐"
		statusColor = "yellow"
	}

	headerStyle := lipgloss.NewStyle().
		Width(m.width).
		Background(lipgloss.Color("236")).
		Foreground(lipgloss.Color("255")).
		Padding(0, 1)

	statusStyle := lipgloss.NewStyle().
		Foreground(lipgloss.Color(statusColor))

	modelInfo := fmt.Sprintf("%s / %s", m.agentName, m.modelName)

	left := statusStyle.Render(status) + " " + title
	right := modelInfo

	// Calculate spacing
	spacing := m.width - lipgloss.Width(left) - lipgloss.Width(right) - 4
	if spacing < 0 {
		spacing = 0
	}

	return headerStyle.Render(left + strings.Repeat(" ", spacing) + right)
}

// renderFooter renders the session footer
func (m *Model) renderFooter() string {
	footerStyle := lipgloss.NewStyle().
		Width(m.width).
		Background(lipgloss.Color("236")).
		Foreground(lipgloss.Color("245")).
		Padding(0, 1)

	// Message count
	msgCount := len(m.messages)
	info := fmt.Sprintf("%d messages", msgCount)

	// Keybind hints
	hints := "Ctrl+N: New | Ctrl+S: Sidebar | ?: Help | Ctrl+C: Cancel"

	spacing := m.width - lipgloss.Width(info) - lipgloss.Width(hints) - 4
	if spacing < 0 {
		spacing = 0
	}

	return footerStyle.Render(info + strings.Repeat(" ", spacing) + hints)
}

// handleKeyPress handles key press events
func (m *Model) handleKeyPress(msg tea.KeyMsg) tea.Cmd {
	// Global keybindings
	switch msg.String() {
	case "ctrl+c":
		if m.isProcessing {
			// Cancel current operation
			return m.cancelOperation
		}
		return tea.Quit

	case "ctrl+q":
		return tea.Quit

	case "?":
		if m.focusedPane != FocusPanePrompt || m.prompt.IsEmpty() {
			m.showHelp = !m.showHelp
			return nil
		}

	case "ctrl+n":
		return m.createNewSession

	case "ctrl+s":
		m.showSidebar = !m.showSidebar
		return nil

	case "ctrl+l":
		return tea.ClearScreen

	case "tab":
		m.cycleFocus()
		return nil

	case "esc":
		if m.showHelp {
			m.showHelp = false
			return nil
		}
		if m.dialog.IsActive() {
			m.dialog.Close()
			return nil
		}
		if m.focusedPane != FocusPanePrompt {
			m.focusedPane = FocusPanePrompt
			return nil
		}

	case "enter":
		if m.focusedPane == FocusPanePrompt && !m.prompt.IsEmpty() {
			return m.submitPrompt()
		}
		if m.focusedPane == FocusPaneSidebar {
			// Select session from sidebar
			if selected := m.sidebar.GetSelected(); selected != "" {
				return m.selectSession(selected)
			}
		}

	// Allow scrolling messages even when prompt is focused
	case "pgup", "ctrl+u":
		if m.route == RouteSession {
			m.messageList.viewport.HalfViewUp()
		}
		return nil

	case "pgdown", "ctrl+d":
		if m.route == RouteSession {
			m.messageList.viewport.HalfViewDown()
		}
		return nil
	}

	return nil
}

// cycleFocus cycles through focus panes
func (m *Model) cycleFocus() {
	switch m.focusedPane {
	case FocusPanePrompt:
		m.focusedPane = FocusPaneMessages
	case FocusPaneMessages:
		if m.showSidebar {
			m.focusedPane = FocusPaneSidebar
		} else {
			m.focusedPane = FocusPanePrompt
		}
	case FocusPaneSidebar:
		m.focusedPane = FocusPanePrompt
	}
}

// updateComponentSizes updates component sizes based on window size
func (m *Model) updateComponentSizes() {
	m.prompt.SetWidth(m.width)
	m.statusBar.SetWidth(m.width)
	m.help.SetSize(m.width, m.height)
}

// handleAgentEvent handles agent execution events
func (m *Model) handleAgentEvent(event agent.ExecutionEvent) tea.Cmd {
	// Only process events for the current session
	if event.SessionID != "" && event.SessionID != m.sessionID {
		return nil
	}

	switch event.Type {
	case "started":
		m.isProcessing = true
		m.statusBar.SetMessage("Processing...")

	case "completed":
		m.isProcessing = false
		m.statusBar.SetMessage("Completed")
		// Reload messages from storage to get final state
		return m.loadMessages

	case "error":
		m.isProcessing = false
		m.statusBar.SetMessage("Error: " + event.Error)
		return m.loadMessages

	case "step_started":
		m.statusBar.SetMessage(fmt.Sprintf("Step %d...", event.Step))

	case "step_completed":
		m.statusBar.SetMessage(fmt.Sprintf("Step %d completed", event.Step))
		// Reload to show new messages
		return m.loadMessages

	case "tool_started":
		m.statusBar.SetMessage(fmt.Sprintf("Running %s...", event.ToolName))
		// Add a pending tool call to display
		m.addToolCallToDisplay(event.ToolName, event.ToolArgs, "running")

	case "tool_completed":
		if event.Error != "" {
			m.statusBar.SetMessage(fmt.Sprintf("%s failed", event.ToolName))
		} else {
			m.statusBar.SetMessage(fmt.Sprintf("%s done", event.ToolName))
		}
		// Update tool result in display
		m.updateToolResultInDisplay(event.ToolName, event.ToolOutput, event.Error)
	}

	return nil
}

// addToolCallToDisplay adds a tool call indicator to the message display
func (m *Model) addToolCallToDisplay(toolName, args, status string) {
	// Find the pending assistant message and add tool call info
	for i := len(m.messages) - 1; i >= 0; i-- {
		msg := m.messages[i]
		if msg.Message.Role == types.RoleAssistant && msg.Message.Status == types.StatusPending {
			// Add tool call part
			toolPart := types.Part{
				Type:    types.PartTypeToolCall,
				Content: fmt.Sprintf("Running %s...", toolName),
				Meta: map[string]interface{}{
					"toolName":  toolName,
					"arguments": args,
					"status":    status,
				},
			}
			msg.Parts = append(msg.Parts, toolPart)
			m.messageList.SetMessages(m.messages)
			return
		}
	}
}

// updateToolResultInDisplay updates a tool result in the display
func (m *Model) updateToolResultInDisplay(toolName, output, errorStr string) {
	// Find the tool call and update it
	for i := len(m.messages) - 1; i >= 0; i-- {
		msg := m.messages[i]
		if msg.Message.Role == types.RoleAssistant {
			for j := range msg.Parts {
				if msg.Parts[j].Type == types.PartTypeToolCall {
					if name, ok := msg.Parts[j].Meta["toolName"].(string); ok && name == toolName {
						if errorStr != "" {
							msg.Parts[j].Content = fmt.Sprintf("%s failed: %s", toolName, errorStr)
							msg.Parts[j].Meta["status"] = "error"
							msg.Parts[j].Meta["error"] = errorStr
						} else {
							// Truncate output for display
							displayOutput := output
							if len(displayOutput) > 200 {
								displayOutput = displayOutput[:197] + "..."
							}
							msg.Parts[j].Content = fmt.Sprintf("%s: %s", toolName, displayOutput)
							msg.Parts[j].Meta["status"] = "completed"
							msg.Parts[j].Meta["output"] = output
						}
						m.messageList.SetMessages(m.messages)
						return
					}
				}
			}
		}
	}
}

// addErrorToDisplay adds an error message to the display
func (m *Model) addErrorToDisplay(errStr string) {
	// Update the pending assistant message to show error, or create one
	for i := len(m.messages) - 1; i >= 0; i-- {
		msg := m.messages[i]
		if msg.Message.Role == types.RoleAssistant && msg.Message.Status == types.StatusPending {
			// Update existing pending message to show error
			msg.Message.Status = types.StatusError
			msg.Parts = []types.Part{
				{
					Type:    types.PartTypeText,
					Content: "Error: " + errStr,
				},
			}
			m.messageList.SetMessages(m.messages)
			return
		}
	}

	// No pending message found, create error message
	errorMsg := &types.MessageWithParts{
		Message: &types.Message{
			ID:        types.MessageID("error-" + time.Now().Format("20060102150405")),
			SessionID: m.sessionID,
			Role:      types.RoleAssistant,
			Status:    types.StatusError,
			Timestamp: time.Now(),
		},
		Parts: []types.Part{
			{
				Type:    types.PartTypeText,
				Content: "Error: " + errStr,
			},
		},
	}
	m.messages = append(m.messages, errorMsg)
	m.messageList.SetMessages(m.messages)
}

// Messages for tea.Cmd

type sessionsLoadedMsg struct {
	sessions []*types.Session
}

type messagesLoadedMsg struct {
	messages []*types.MessageWithParts
}

type sessionCreatedMsg struct {
	session *types.Session
}

type agentEventMsg struct {
	event agent.ExecutionEvent
}

type errMsg struct {
	err error
}

type quitMsg struct{}

// Commands

func (m *Model) loadSessions() tea.Msg {
	// Use ListByDirectory instead of List since we don't have projectID
	sessions, err := m.sessionSvc.ListByDirectory(m.ctx, m.cfg.Paths.Directory)
	if err != nil {
		return errMsg{err: err}
	}
	return sessionsLoadedMsg{sessions: sessions}
}

func (m *Model) loadMessages() tea.Msg {
	if m.sessionID == "" {
		return nil
	}
	messages, err := m.messageSvc.ListWithParts(m.ctx, m.sessionID, 0)
	if err != nil {
		return errMsg{err: err}
	}
	return messagesLoadedMsg{messages: messages}
}

func (m *Model) createNewSession() tea.Msg {
	// Use a default project ID
	projectID := types.ProjectID("default")
	sess, err := m.sessionSvc.Create(m.ctx, session.CreateOptions{
		ProjectID: projectID,
		Directory: m.cfg.Paths.Directory,
		Title:     "New Session",
	})
	if err != nil {
		return errMsg{err: err}
	}
	return sessionCreatedMsg{session: sess}
}

func (m *Model) selectSession(id types.SessionID) tea.Cmd {
	return func() tea.Msg {
		m.sessionID = id
		m.route = RouteSession
		return m.loadMessages()
	}
}

// promptResultMsg is the message sent when prompt execution completes
type promptResultMsg struct {
	messages  []*types.MessageWithParts
	sessionID types.SessionID
	err       error
}

// sessionCreatedForPromptMsg is sent when a new session is created for a prompt
type sessionCreatedForPromptMsg struct {
	session *types.Session
	content string
}

func (m *Model) submitPrompt() tea.Cmd {
	content := m.prompt.Value()
	if content == "" {
		return nil
	}

	m.prompt.Clear()
	m.isProcessing = true

	// Create session if needed
	if m.sessionID == "" {
		// Create session asynchronously
		projectID := types.ProjectID("default")
		ctx := m.ctx
		sessionSvc := m.sessionSvc
		cfg := m.cfg

		return func() tea.Msg {
			sess, err := sessionSvc.Create(ctx, session.CreateOptions{
				ProjectID: projectID,
				Directory: cfg.Paths.Directory,
				Title:     truncateString(content, 50),
			})
			if err != nil {
				return errMsg{err: err}
			}
			return sessionCreatedForPromptMsg{session: sess, content: content}
		}
	}

	// Add user message to display immediately
	userMsg := &types.MessageWithParts{
		Message: &types.Message{
			ID:        types.MessageID("pending-user"),
			SessionID: m.sessionID,
			Role:      types.RoleUser,
			Status:    types.StatusDone,
			Timestamp: time.Now(),
		},
		Parts: []types.Part{
			{
				Type:    types.PartTypeText,
				Content: content,
			},
		},
	}
	m.messages = append(m.messages, userMsg)

	// Add pending assistant message
	assistantMsg := &types.MessageWithParts{
		Message: &types.Message{
			ID:        types.MessageID("pending-assistant"),
			SessionID: m.sessionID,
			Role:      types.RoleAssistant,
			Status:    types.StatusPending,
			Timestamp: time.Now(),
		},
		Parts: []types.Part{
			{
				Type:    types.PartTypeText,
				Content: "Thinking...",
			},
		},
	}
	m.messages = append(m.messages, assistantMsg)
	m.messageList.SetMessages(m.messages)

	// Execute prompt asynchronously
	return m.executePromptAsync(content)
}

// executePromptAsync returns a tea.Cmd that executes the prompt asynchronously
func (m *Model) executePromptAsync(content string) tea.Cmd {
	sessionID := m.sessionID
	agentName := m.agentName
	ctx := m.ctx
	executor := m.executor
	messageSvc := m.messageSvc

	return func() tea.Msg {
		_, err := executor.Prompt(ctx, agent.PromptInput{
			SessionID: sessionID,
			Content:   content,
			AgentName: agentName,
		})

		if err != nil {
			return promptResultMsg{sessionID: sessionID, err: err}
		}

		// Reload messages
		messages, _ := messageSvc.ListWithParts(ctx, sessionID, 0)
		return promptResultMsg{sessionID: sessionID, messages: messages}
	}
}

func (m *Model) cancelOperation() tea.Msg {
	if m.sessionID != "" {
		_ = m.executor.Abort(m.sessionID)
	}
	m.isProcessing = false
	return nil
}

func (m *Model) subscribeToEvents() tea.Msg {
	// This function returns nil because we can't properly send events to tea.Program from here
	// The event subscription is set up in Run() instead
	return nil
}

// Helper functions

func truncateString(s string, maxLen int) string {
	if len(s) <= maxLen {
		return s
	}
	return s[:maxLen-3] + "..."
}

// Run starts the TUI application
func Run(opts AppOptions) error {
	m := New(opts)
	p := tea.NewProgram(m, tea.WithAltScreen())

	// Subscribe to agent events and forward them to the tea program
	if opts.EventBus != nil {
		sub := opts.EventBus.Subscribe(
			"agent.execution.started",
			"agent.execution.completed",
			"agent.execution.error",
			"agent.step.started",
			"agent.step.completed",
			"agent.tool.started",
			"agent.tool.completed",
		)

		go func() {
			for event := range sub.Events() {
				if e, ok := event.(agent.ExecutionEvent); ok {
					p.Send(agentEventMsg{event: e})
				}
			}
		}()
	}

	_, err := p.Run()
	return err
}
