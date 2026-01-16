// Package tui provides prompt input component
package tui

import (
	"strings"

	"github.com/charmbracelet/bubbles/textinput"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
)

// PromptModel represents the prompt input component
type PromptModel struct {
	textInput   textinput.Model
	width       int
	focused     bool
	placeholder string
	history     []string
	historyIdx  int
}

// NewPromptModel creates a new prompt model
func NewPromptModel() *PromptModel {
	ti := textinput.New()
	ti.Placeholder = "Ask anything... (? for help)"
	ti.CharLimit = 10000
	ti.Width = 80
	ti.Prompt = ""
	ti.Focus()

	// Set cursor style to avoid box characters
	ti.Cursor.Style = lipgloss.NewStyle()
	ti.PlaceholderStyle = lipgloss.NewStyle().Foreground(lipgloss.Color("240"))
	ti.TextStyle = lipgloss.NewStyle()

	return &PromptModel{
		textInput:   ti,
		placeholder: "Ask anything... (? for help)",
		history:     make([]string, 0),
		historyIdx:  -1,
		focused:     true,
	}
}

// Init initializes the prompt
func (m *PromptModel) Init() tea.Cmd {
	return textinput.Blink
}

// Update handles messages
func (m *PromptModel) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	var cmds []tea.Cmd

	switch msg := msg.(type) {
	case tea.KeyMsg:
		switch msg.String() {
		case "up":
			// History navigation
			if m.historyIdx < len(m.history)-1 {
				m.historyIdx++
				m.textInput.SetValue(m.history[len(m.history)-1-m.historyIdx])
			}
			return m, nil

		case "down":
			// History navigation
			if m.historyIdx > 0 {
				m.historyIdx--
				m.textInput.SetValue(m.history[len(m.history)-1-m.historyIdx])
			} else if m.historyIdx == 0 {
				m.historyIdx = -1
				m.textInput.SetValue("")
			}
			return m, nil

		case "ctrl+u":
			// Clear line
			m.textInput.SetValue("")
			return m, nil

		case "ctrl+w":
			// Delete word
			value := m.textInput.Value()
			if len(value) > 0 {
				// Find last space
				lastSpace := strings.LastIndex(strings.TrimRight(value, " "), " ")
				if lastSpace >= 0 {
					m.textInput.SetValue(value[:lastSpace+1])
				} else {
					m.textInput.SetValue("")
				}
			}
			return m, nil
		}
	}

	// Update textinput
	var cmd tea.Cmd
	m.textInput, cmd = m.textInput.Update(msg)
	if cmd != nil {
		cmds = append(cmds, cmd)
	}

	return m, tea.Batch(cmds...)
}

// View renders the prompt
func (m *PromptModel) View() string {
	borderColor := "62"
	if m.focused {
		borderColor = "39"
	}

	promptStyle := lipgloss.NewStyle().
		Border(lipgloss.RoundedBorder()).
		BorderForeground(lipgloss.Color(borderColor)).
		Padding(0, 1).
		Width(m.width - 2)

	// Prefix indicator
	prefix := "❯ "
	prefixStyle := lipgloss.NewStyle().
		Foreground(lipgloss.Color("39")).
		Bold(true)

	content := prefixStyle.Render(prefix) + m.textInput.View()

	return promptStyle.Render(content)
}

// SetWidth sets the prompt width
func (m *PromptModel) SetWidth(width int) {
	m.width = width
	// Account for border (2), padding (2), prefix "❯ " (2)
	m.textInput.Width = width - 10
}

// Focus focuses the prompt
func (m *PromptModel) Focus() {
	m.focused = true
	m.textInput.Focus()
}

// Blur blurs the prompt
func (m *PromptModel) Blur() {
	m.focused = false
	m.textInput.Blur()
}

// IsFocused returns whether the prompt is focused
func (m *PromptModel) IsFocused() bool {
	return m.focused
}

// Value returns the current value
func (m *PromptModel) Value() string {
	return strings.TrimSpace(m.textInput.Value())
}

// SetValue sets the prompt value
func (m *PromptModel) SetValue(value string) {
	m.textInput.SetValue(value)
}

// Clear clears the prompt and adds to history
func (m *PromptModel) Clear() {
	value := m.Value()
	if value != "" {
		m.history = append(m.history, value)
	}
	m.textInput.SetValue("")
	m.historyIdx = -1
}

// IsEmpty returns whether the prompt is empty
func (m *PromptModel) IsEmpty() bool {
	return strings.TrimSpace(m.textInput.Value()) == ""
}

// SetPlaceholder sets the placeholder text
func (m *PromptModel) SetPlaceholder(placeholder string) {
	m.placeholder = placeholder
	m.textInput.Placeholder = placeholder
}

// InsertText inserts text at cursor position
func (m *PromptModel) InsertText(text string) {
	current := m.textInput.Value()
	m.textInput.SetValue(current + text)
}

// History returns the prompt history
func (m *PromptModel) History() []string {
	return m.history
}

// SetHistory sets the prompt history
func (m *PromptModel) SetHistory(history []string) {
	m.history = history
}
