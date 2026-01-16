// Package tui provides dialog and help components
package tui

import (
	"strings"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
)

// DialogType represents the type of dialog
type DialogType int

const (
	DialogTypeNone DialogType = iota
	DialogTypeAlert
	DialogTypeConfirm
	DialogTypeSelect
	DialogTypePrompt
)

// DialogModel represents a dialog component
type DialogModel struct {
	active      bool
	dialogType  DialogType
	title       string
	message     string
	options     []string
	cursor      int
	inputValue  string
	onConfirm   func(string) tea.Msg
	onCancel    func() tea.Msg
	width       int
	height      int
}

// NewDialogModel creates a new dialog model
func NewDialogModel() *DialogModel {
	return &DialogModel{
		options: make([]string, 0),
	}
}

// Init initializes the dialog
func (m *DialogModel) Init() tea.Cmd {
	return nil
}

// Update handles messages
func (m *DialogModel) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	if !m.active {
		return m, nil
	}

	switch msg := msg.(type) {
	case tea.KeyMsg:
		switch msg.String() {
		case "esc":
			m.Close()
			if m.onCancel != nil {
				return m, func() tea.Msg { return m.onCancel() }
			}

		case "enter":
			switch m.dialogType {
			case DialogTypeAlert:
				m.Close()
			case DialogTypeConfirm:
				m.Close()
				if m.onConfirm != nil {
					return m, func() tea.Msg { return m.onConfirm("yes") }
				}
			case DialogTypeSelect:
				if len(m.options) > 0 {
					selected := m.options[m.cursor]
					m.Close()
					if m.onConfirm != nil {
						return m, func() tea.Msg { return m.onConfirm(selected) }
					}
				}
			case DialogTypePrompt:
				value := m.inputValue
				m.Close()
				if m.onConfirm != nil {
					return m, func() tea.Msg { return m.onConfirm(value) }
				}
			}

		case "j", "down":
			if m.dialogType == DialogTypeSelect && m.cursor < len(m.options)-1 {
				m.cursor++
			}

		case "k", "up":
			if m.dialogType == DialogTypeSelect && m.cursor > 0 {
				m.cursor--
			}

		case "n":
			if m.dialogType == DialogTypeConfirm {
				m.Close()
				if m.onCancel != nil {
					return m, func() tea.Msg { return m.onCancel() }
				}
			}

		case "y":
			if m.dialogType == DialogTypeConfirm {
				m.Close()
				if m.onConfirm != nil {
					return m, func() tea.Msg { return m.onConfirm("yes") }
				}
			}

		default:
			// Handle text input for prompt dialog
			if m.dialogType == DialogTypePrompt {
				switch msg.String() {
				case "backspace":
					if len(m.inputValue) > 0 {
						m.inputValue = m.inputValue[:len(m.inputValue)-1]
					}
				default:
					if len(msg.String()) == 1 {
						m.inputValue += msg.String()
					}
				}
			}
		}
	}

	return m, nil
}

// View renders the dialog
func (m *DialogModel) View() string {
	if !m.active {
		return ""
	}

	dialogWidth := 60
	if m.width > 0 && m.width < dialogWidth {
		dialogWidth = m.width - 4
	}

	// Dialog frame style
	frameStyle := lipgloss.NewStyle().
		Border(lipgloss.RoundedBorder()).
		BorderForeground(lipgloss.Color("62")).
		Width(dialogWidth).
		Padding(1, 2)

	// Title style
	titleStyle := lipgloss.NewStyle().
		Bold(true).
		Foreground(lipgloss.Color("255")).
		Width(dialogWidth - 6).
		Align(lipgloss.Center)

	// Message style
	messageStyle := lipgloss.NewStyle().
		Foreground(lipgloss.Color("252")).
		Width(dialogWidth - 6)

	var content string

	switch m.dialogType {
	case DialogTypeAlert:
		content = m.renderAlert(titleStyle, messageStyle)

	case DialogTypeConfirm:
		content = m.renderConfirm(titleStyle, messageStyle)

	case DialogTypeSelect:
		content = m.renderSelect(titleStyle, messageStyle)

	case DialogTypePrompt:
		content = m.renderPrompt(titleStyle, messageStyle)
	}

	return frameStyle.Render(content)
}

// renderAlert renders an alert dialog
func (m *DialogModel) renderAlert(titleStyle, messageStyle lipgloss.Style) string {
	title := titleStyle.Render(m.title)
	message := messageStyle.Render(m.message)

	buttonStyle := lipgloss.NewStyle().
		Foreground(lipgloss.Color("255")).
		Background(lipgloss.Color("62")).
		Padding(0, 3)

	button := buttonStyle.Render("OK")

	return lipgloss.JoinVertical(lipgloss.Center,
		title,
		"",
		message,
		"",
		button,
	)
}

// renderConfirm renders a confirm dialog
func (m *DialogModel) renderConfirm(titleStyle, messageStyle lipgloss.Style) string {
	title := titleStyle.Render(m.title)
	message := messageStyle.Render(m.message)

	yesStyle := lipgloss.NewStyle().
		Foreground(lipgloss.Color("255")).
		Background(lipgloss.Color("46")).
		Padding(0, 3)

	noStyle := lipgloss.NewStyle().
		Foreground(lipgloss.Color("255")).
		Background(lipgloss.Color("196")).
		Padding(0, 3)

	buttons := lipgloss.JoinHorizontal(lipgloss.Center,
		yesStyle.Render("Yes (y)"),
		"  ",
		noStyle.Render("No (n)"),
	)

	return lipgloss.JoinVertical(lipgloss.Center,
		title,
		"",
		message,
		"",
		buttons,
	)
}

// renderSelect renders a select dialog
func (m *DialogModel) renderSelect(titleStyle, messageStyle lipgloss.Style) string {
	title := titleStyle.Render(m.title)
	message := messageStyle.Render(m.message)

	var options strings.Builder
	for i, opt := range m.options {
		prefix := "  "
		style := lipgloss.NewStyle().Foreground(lipgloss.Color("252"))

		if i == m.cursor {
			prefix = "▸ "
			style = lipgloss.NewStyle().
				Foreground(lipgloss.Color("39")).
				Bold(true)
		}

		options.WriteString(style.Render(prefix + opt))
		if i < len(m.options)-1 {
			options.WriteString("\n")
		}
	}

	hintStyle := lipgloss.NewStyle().
		Foreground(lipgloss.Color("240")).
		Italic(true)

	hint := hintStyle.Render("↑/↓ to navigate, Enter to select, Esc to cancel")

	return lipgloss.JoinVertical(lipgloss.Left,
		title,
		"",
		message,
		"",
		options.String(),
		"",
		hint,
	)
}

// renderPrompt renders a prompt dialog
func (m *DialogModel) renderPrompt(titleStyle, messageStyle lipgloss.Style) string {
	title := titleStyle.Render(m.title)
	message := messageStyle.Render(m.message)

	inputStyle := lipgloss.NewStyle().
		Border(lipgloss.NormalBorder()).
		BorderForeground(lipgloss.Color("240")).
		Padding(0, 1).
		Width(40)

	input := inputStyle.Render(m.inputValue + "█")

	hintStyle := lipgloss.NewStyle().
		Foreground(lipgloss.Color("240")).
		Italic(true)

	hint := hintStyle.Render("Enter to confirm, Esc to cancel")

	return lipgloss.JoinVertical(lipgloss.Center,
		title,
		"",
		message,
		"",
		input,
		"",
		hint,
	)
}

// Show shows an alert dialog
func (m *DialogModel) ShowAlert(title, message string) {
	m.active = true
	m.dialogType = DialogTypeAlert
	m.title = title
	m.message = message
	m.options = nil
	m.cursor = 0
	m.inputValue = ""
}

// ShowConfirm shows a confirm dialog
func (m *DialogModel) ShowConfirm(title, message string, onConfirm func(string) tea.Msg, onCancel func() tea.Msg) {
	m.active = true
	m.dialogType = DialogTypeConfirm
	m.title = title
	m.message = message
	m.onConfirm = onConfirm
	m.onCancel = onCancel
	m.options = nil
	m.cursor = 0
	m.inputValue = ""
}

// ShowSelect shows a select dialog
func (m *DialogModel) ShowSelect(title, message string, options []string, onConfirm func(string) tea.Msg, onCancel func() tea.Msg) {
	m.active = true
	m.dialogType = DialogTypeSelect
	m.title = title
	m.message = message
	m.options = options
	m.onConfirm = onConfirm
	m.onCancel = onCancel
	m.cursor = 0
	m.inputValue = ""
}

// ShowPrompt shows a prompt dialog
func (m *DialogModel) ShowPrompt(title, message string, onConfirm func(string) tea.Msg, onCancel func() tea.Msg) {
	m.active = true
	m.dialogType = DialogTypePrompt
	m.title = title
	m.message = message
	m.onConfirm = onConfirm
	m.onCancel = onCancel
	m.options = nil
	m.cursor = 0
	m.inputValue = ""
}

// Close closes the dialog
func (m *DialogModel) Close() {
	m.active = false
	m.dialogType = DialogTypeNone
	m.onConfirm = nil
	m.onCancel = nil
}

// IsActive returns whether the dialog is active
func (m *DialogModel) IsActive() bool {
	return m.active
}

// SetSize sets the dialog container size
func (m *DialogModel) SetSize(width, height int) {
	m.width = width
	m.height = height
}
