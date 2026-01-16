// Package tui provides message list component
package tui

import (
	"fmt"
	"strings"
	"time"

	"github.com/anthropics/opencode/pkg/types"
	"github.com/charmbracelet/bubbles/viewport"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
)

// MessageListModel represents the message list component
type MessageListModel struct {
	viewport viewport.Model
	messages []*types.MessageWithParts
	width    int
	height   int
	focused  bool
	ready    bool
}

// NewMessageListModel creates a new message list model
func NewMessageListModel() *MessageListModel {
	return &MessageListModel{
		messages: make([]*types.MessageWithParts, 0),
	}
}

// Init initializes the message list
func (m *MessageListModel) Init() tea.Cmd {
	return nil
}

// Update handles messages
func (m *MessageListModel) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	var cmd tea.Cmd

	switch msg := msg.(type) {
	case tea.KeyMsg:
		switch msg.String() {
		case "j", "down":
			m.viewport.LineDown(1)
		case "k", "up":
			m.viewport.LineUp(1)
		case "ctrl+d", "pgdown":
			m.viewport.HalfViewDown()
		case "ctrl+u", "pgup":
			m.viewport.HalfViewUp()
		case "g", "home":
			m.viewport.GotoTop()
		case "G", "end":
			m.viewport.GotoBottom()
		}
	}

	m.viewport, cmd = m.viewport.Update(msg)
	return m, cmd
}

// View renders the message list
func (m *MessageListModel) View() string {
	if !m.ready {
		return "Loading messages..."
	}

	if len(m.messages) == 0 {
		emptyStyle := lipgloss.NewStyle().
			Width(m.width).
			Height(m.height).
			Align(lipgloss.Center, lipgloss.Center).
			Foreground(lipgloss.Color("240"))

		return emptyStyle.Render("No messages yet. Start a conversation!")
	}

	return m.viewport.View()
}

// SetMessages sets the messages
func (m *MessageListModel) SetMessages(messages []*types.MessageWithParts) {
	m.messages = messages
	m.updateContent()
	// Scroll to bottom to show latest messages
	if m.ready {
		m.viewport.GotoBottom()
	}
}

// AddMessage adds a message
func (m *MessageListModel) AddMessage(msg *types.MessageWithParts) {
	m.messages = append(m.messages, msg)
	m.updateContent()
	m.viewport.GotoBottom()
}

// SetSize sets the viewport size
func (m *MessageListModel) SetSize(width, height int) {
	m.width = width
	m.height = height

	if !m.ready {
		m.viewport = viewport.New(width, height)
		m.viewport.YPosition = 0
		m.ready = true
	} else {
		m.viewport.Width = width
		m.viewport.Height = height
	}

	m.updateContent()
}

// updateContent updates the viewport content
func (m *MessageListModel) updateContent() {
	if !m.ready {
		return
	}

	var content strings.Builder

	for i, msg := range m.messages {
		rendered := m.renderMessage(msg)
		content.WriteString(rendered)

		if i < len(m.messages)-1 {
			content.WriteString("\n")
		}
	}

	m.viewport.SetContent(content.String())
}

// renderMessage renders a single message
func (m *MessageListModel) renderMessage(msg *types.MessageWithParts) string {
	isUser := msg.Message.Role == types.RoleUser
	isAssistant := msg.Message.Role == types.RoleAssistant

	// Calculate widths
	maxWidth := m.width - 4
	if maxWidth < 20 {
		maxWidth = 20
	}

	// Header with role and timestamp
	var roleLabel string
	var roleColor string

	switch {
	case isUser:
		roleLabel = "You"
		roleColor = "39" // Blue
	case isAssistant:
		roleLabel = "Assistant"
		roleColor = "35" // Magenta
	default:
		roleLabel = "System"
		roleColor = "240" // Gray
	}

	headerStyle := lipgloss.NewStyle().
		Foreground(lipgloss.Color(roleColor)).
		Bold(true)

	timeStyle := lipgloss.NewStyle().
		Foreground(lipgloss.Color("240"))

	timestamp := msg.Message.Timestamp.Format(time.Kitchen)

	header := lipgloss.JoinHorizontal(lipgloss.Top,
		headerStyle.Render(roleLabel),
		timeStyle.Render(" • "+timestamp),
	)

	// Message content
	var contentParts []string

	for _, part := range msg.Parts {
		rendered := m.renderPart(part, maxWidth)
		if rendered != "" {
			contentParts = append(contentParts, rendered)
		}
	}

	// If no parts, check if message has inline parts
	if len(contentParts) == 0 && len(msg.Message.Parts) > 0 {
		for _, part := range msg.Message.Parts {
			rendered := m.renderPart(part, maxWidth)
			if rendered != "" {
				contentParts = append(contentParts, rendered)
			}
		}
	}

	content := strings.Join(contentParts, "\n")

	// If content is empty but status is error, show a placeholder
	if content == "" && msg.Message.Status == types.StatusError {
		content = "(No error details available)"
	}

	// Message container style
	containerStyle := lipgloss.NewStyle().
		Width(maxWidth).
		Padding(0, 1)

	if isUser {
		containerStyle = containerStyle.
			Border(lipgloss.RoundedBorder()).
			BorderForeground(lipgloss.Color("39"))
	} else if isAssistant {
		containerStyle = containerStyle.
			Border(lipgloss.RoundedBorder()).
			BorderForeground(lipgloss.Color("35"))
	}

	messageContent := lipgloss.JoinVertical(lipgloss.Left, header, content)

	// Status indicator for assistant messages
	if isAssistant && msg.Message.Status != types.StatusDone {
		statusStr := m.renderStatus(msg.Message.Status)
		messageContent = lipgloss.JoinVertical(lipgloss.Left, messageContent, statusStr)

		// Change border color for error status
		if msg.Message.Status == types.StatusError {
			containerStyle = containerStyle.BorderForeground(lipgloss.Color("196")) // Red
		}
	}

	return containerStyle.Render(messageContent)
}

// renderPart renders a message part
func (m *MessageListModel) renderPart(part types.Part, maxWidth int) string {
	switch part.Type {
	case types.PartTypeText:
		return m.wrapText(part.Content, maxWidth)

	case types.PartTypeReasoning:
		reasoningStyle := lipgloss.NewStyle().
			Foreground(lipgloss.Color("245")).
			Italic(true)
		wrapped := m.wrapText(part.Content, maxWidth-4)
		return reasoningStyle.Render("💭 " + wrapped)

	case types.PartTypeToolCall:
		return m.renderToolCall(part, maxWidth)

	case types.PartTypeToolResult:
		return m.renderToolResult(part, maxWidth)

	default:
		return m.wrapText(part.Content, maxWidth)
	}
}

// renderToolCall renders a tool call part
func (m *MessageListModel) renderToolCall(part types.Part, maxWidth int) string {
	toolName := "Unknown Tool"
	if name, ok := part.Meta["toolName"].(string); ok {
		toolName = name
	}

	// Check status
	status := "running"
	if s, ok := part.Meta["status"].(string); ok {
		status = s
	}

	var headerStyle lipgloss.Style
	var icon string

	switch status {
	case "running":
		headerStyle = lipgloss.NewStyle().
			Foreground(lipgloss.Color("214")). // Orange
			Bold(true)
		icon = "⏳"
	case "completed":
		headerStyle = lipgloss.NewStyle().
			Foreground(lipgloss.Color("46")). // Green
			Bold(true)
		icon = "✓"
	case "error":
		headerStyle = lipgloss.NewStyle().
			Foreground(lipgloss.Color("196")). // Red
			Bold(true)
		icon = "✗"
	default:
		headerStyle = lipgloss.NewStyle().
			Foreground(lipgloss.Color("214")).
			Bold(true)
		icon = "🔧"
	}

	header := headerStyle.Render(icon + " " + toolName)

	// Show arguments or output based on status
	content := ""
	if status == "running" {
		if args, ok := part.Meta["arguments"].(string); ok && args != "" {
			content = args
			if len(content) > 100 {
				content = content[:97] + "..."
			}
		} else {
			content = "Running..."
		}
	} else {
		content = part.Content
	}

	if len(content) > 200 {
		content = content[:197] + "..."
	}

	contentStyle := lipgloss.NewStyle().
		Foreground(lipgloss.Color("250")).
		Width(maxWidth - 4)

	return lipgloss.JoinVertical(lipgloss.Left,
		header,
		contentStyle.Render(content),
	)
}

// renderToolResult renders a tool result part
func (m *MessageListModel) renderToolResult(part types.Part, maxWidth int) string {
	// Check for error
	hasError := false
	if errStr, ok := part.Meta["error"].(string); ok && errStr != "" {
		hasError = true
	}

	var headerStyle lipgloss.Style
	var icon string

	if hasError {
		headerStyle = lipgloss.NewStyle().
			Foreground(lipgloss.Color("196")). // Red
			Bold(true)
		icon = "✗"
	} else {
		headerStyle = lipgloss.NewStyle().
			Foreground(lipgloss.Color("46")). // Green
			Bold(true)
		icon = "✓"
	}

	toolName := "Result"
	if name, ok := part.Meta["toolName"].(string); ok {
		toolName = name + " Result"
	}

	header := headerStyle.Render(icon + " " + toolName)

	// Truncate content if too long
	content := part.Content
	maxContentLen := 500
	if len(content) > maxContentLen {
		content = content[:maxContentLen-3] + "..."
	}

	contentStyle := lipgloss.NewStyle().
		Foreground(lipgloss.Color("250")).
		Width(maxWidth - 4)

	return lipgloss.JoinVertical(lipgloss.Left,
		header,
		contentStyle.Render(m.wrapText(content, maxWidth-4)),
	)
}

// renderStatus renders the message status
func (m *MessageListModel) renderStatus(status types.MessageStatus) string {
	var statusStr string
	var color string

	switch status {
	case types.StatusPending:
		statusStr = "⏳ Pending"
		color = "240"
	case types.StatusDone:
		statusStr = "✓ Completed"
		color = "46"
	case types.StatusError:
		statusStr = "✗ Error"
		color = "196"
	default:
		return ""
	}

	style := lipgloss.NewStyle().
		Foreground(lipgloss.Color(color)).
		Italic(true)

	return style.Render(statusStr)
}

// wrapText wraps text to the given width
func (m *MessageListModel) wrapText(text string, width int) string {
	if width <= 0 {
		return text
	}

	var result strings.Builder
	lines := strings.Split(text, "\n")

	for i, line := range lines {
		if i > 0 {
			result.WriteString("\n")
		}

		// Wrap long lines
		for len(line) > width {
			// Find last space within width
			breakPoint := strings.LastIndex(line[:width], " ")
			if breakPoint <= 0 {
				breakPoint = width
			}

			result.WriteString(line[:breakPoint])
			result.WriteString("\n")
			line = strings.TrimLeft(line[breakPoint:], " ")
		}
		result.WriteString(line)
	}

	return result.String()
}

// Focus focuses the message list
func (m *MessageListModel) Focus() {
	m.focused = true
}

// Blur blurs the message list
func (m *MessageListModel) Blur() {
	m.focused = false
}

// IsFocused returns whether the list is focused
func (m *MessageListModel) IsFocused() bool {
	return m.focused
}

// ScrollToBottom scrolls to the bottom
func (m *MessageListModel) ScrollToBottom() {
	m.viewport.GotoBottom()
}

// ScrollToTop scrolls to the top
func (m *MessageListModel) ScrollToTop() {
	m.viewport.GotoTop()
}

// GetScrollPercent returns the scroll percentage
func (m *MessageListModel) GetScrollPercent() float64 {
	return m.viewport.ScrollPercent()
}

// MessageCount returns the number of messages
func (m *MessageListModel) MessageCount() int {
	return len(m.messages)
}

// StreamingMessage represents a streaming message being built
type StreamingMessage struct {
	ID        types.MessageID
	Role      types.MessageRole
	Parts     []types.Part
	Status    types.MessageStatus
	CreatedAt time.Time
}

// NewStreamingMessage creates a new streaming message
func NewStreamingMessage(id types.MessageID, role types.MessageRole) *StreamingMessage {
	return &StreamingMessage{
		ID:        id,
		Role:      role,
		Parts:     make([]types.Part, 0),
		Status:    types.StatusPending,
		CreatedAt: time.Now(),
	}
}

// AppendText appends text to the current text part
func (sm *StreamingMessage) AppendText(text string) {
	// Find or create text part
	for i := len(sm.Parts) - 1; i >= 0; i-- {
		if sm.Parts[i].Type == types.PartTypeText {
			sm.Parts[i].Content += text
			return
		}
	}

	// Create new text part
	sm.Parts = append(sm.Parts, types.Part{
		Type:    types.PartTypeText,
		Content: text,
	})
}

// AddToolCall adds a tool call part
func (sm *StreamingMessage) AddToolCall(id, name, args string) {
	sm.Parts = append(sm.Parts, types.Part{
		Type:    types.PartTypeToolCall,
		Content: fmt.Sprintf("%s(%s)", name, args),
		Meta: map[string]interface{}{
			"toolCallID": id,
			"toolName":   name,
			"arguments":  args,
		},
	})
}

// ToMessageWithParts converts to MessageWithParts
func (sm *StreamingMessage) ToMessageWithParts() *types.MessageWithParts {
	return &types.MessageWithParts{
		Message: &types.Message{
			ID:        sm.ID,
			Role:      sm.Role,
			Status:    sm.Status,
			Timestamp: sm.CreatedAt,
		},
		Parts: sm.Parts,
	}
}
