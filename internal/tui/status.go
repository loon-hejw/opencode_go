// Package tui provides status bar component
package tui

import (
	"fmt"
	"strings"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
)

// StatusBarModel represents the status bar component
type StatusBarModel struct {
	width       int
	message     string
	messageTime time.Time
	stats       StatusStats
}

// StatusStats contains stats to display
type StatusStats struct {
	TokensUsed    int
	Cost          float64
	SessionCount  int
	CurrentAgent  string
	CurrentModel  string
	IsProcessing  bool
}

// NewStatusBarModel creates a new status bar model
func NewStatusBarModel() *StatusBarModel {
	return &StatusBarModel{}
}

// Init initializes the status bar
func (m *StatusBarModel) Init() tea.Cmd {
	return nil
}

// Update handles messages
func (m *StatusBarModel) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	return m, nil
}

// View renders the status bar
func (m *StatusBarModel) View() string {
	style := lipgloss.NewStyle().
		Width(m.width).
		Background(lipgloss.Color("235")).
		Foreground(lipgloss.Color("252")).
		Padding(0, 1)

	// Left side: agent/model info
	leftParts := []string{}

	if m.stats.CurrentAgent != "" {
		agentStyle := lipgloss.NewStyle().
			Foreground(lipgloss.Color("39"))
		leftParts = append(leftParts, agentStyle.Render(m.stats.CurrentAgent))
	}

	if m.stats.CurrentModel != "" {
		modelStyle := lipgloss.NewStyle().
			Foreground(lipgloss.Color("35"))
		leftParts = append(leftParts, modelStyle.Render(m.stats.CurrentModel))
	}

	left := strings.Join(leftParts, " │ ")

	// Center: message or status
	center := ""
	if m.message != "" && time.Since(m.messageTime) < 5*time.Second {
		center = m.message
	} else if m.stats.IsProcessing {
		center = "Processing..."
	}

	// Right side: stats
	rightParts := []string{}

	if m.stats.TokensUsed > 0 {
		tokensStr := formatNumber(m.stats.TokensUsed) + " tokens"
		rightParts = append(rightParts, tokensStr)
	}

	if m.stats.Cost > 0 {
		costStr := fmt.Sprintf("$%.4f", m.stats.Cost)
		rightParts = append(rightParts, costStr)
	}

	rightParts = append(rightParts, time.Now().Format("15:04"))

	right := strings.Join(rightParts, " │ ")

	// Calculate spacing
	leftWidth := lipgloss.Width(left)
	centerWidth := lipgloss.Width(center)
	rightWidth := lipgloss.Width(right)
	availableWidth := m.width - 4 // Padding

	// Distribute space
	spacer1 := ""
	spacer2 := ""

	if center != "" {
		totalContent := leftWidth + centerWidth + rightWidth
		totalSpace := availableWidth - totalContent
		if totalSpace > 0 {
			spacer1 = strings.Repeat(" ", totalSpace/2)
			spacer2 = strings.Repeat(" ", totalSpace-totalSpace/2)
		}
	} else {
		totalSpace := availableWidth - leftWidth - rightWidth
		if totalSpace > 0 {
			spacer2 = strings.Repeat(" ", totalSpace)
		}
	}

	content := left + spacer1 + center + spacer2 + right

	return style.Render(content)
}

// SetWidth sets the status bar width
func (m *StatusBarModel) SetWidth(width int) {
	m.width = width
}

// SetMessage sets a temporary message
func (m *StatusBarModel) SetMessage(message string) {
	m.message = message
	m.messageTime = time.Now()
}

// SetStats sets the status stats
func (m *StatusBarModel) SetStats(stats StatusStats) {
	m.stats = stats
}

// formatNumber formats a number with comma separators
func formatNumber(n int) string {
	str := fmt.Sprintf("%d", n)
	if len(str) <= 3 {
		return str
	}

	var result strings.Builder
	for i, c := range str {
		if i > 0 && (len(str)-i)%3 == 0 {
			result.WriteRune(',')
		}
		result.WriteRune(c)
	}
	return result.String()
}

// Toast represents a toast notification
type Toast struct {
	Message  string
	Type     ToastType
	Duration time.Duration
	Created  time.Time
}

// ToastType represents the type of toast
type ToastType int

const (
	ToastTypeInfo ToastType = iota
	ToastTypeSuccess
	ToastTypeWarning
	ToastTypeError
)

// ToastModel manages toast notifications
type ToastModel struct {
	toasts []Toast
	width  int
}

// NewToastModel creates a new toast model
func NewToastModel() *ToastModel {
	return &ToastModel{
		toasts: make([]Toast, 0),
	}
}

// Add adds a toast notification
func (m *ToastModel) Add(message string, toastType ToastType) {
	m.toasts = append(m.toasts, Toast{
		Message:  message,
		Type:     toastType,
		Duration: 3 * time.Second,
		Created:  time.Now(),
	})
}

// Update removes expired toasts
func (m *ToastModel) Update() {
	now := time.Now()
	active := make([]Toast, 0)

	for _, t := range m.toasts {
		if now.Sub(t.Created) < t.Duration {
			active = append(active, t)
		}
	}

	m.toasts = active
}

// View renders the toasts
func (m *ToastModel) View() string {
	if len(m.toasts) == 0 {
		return ""
	}

	var views []string

	for _, t := range m.toasts {
		views = append(views, m.renderToast(t))
	}

	return strings.Join(views, "\n")
}

// renderToast renders a single toast
func (m *ToastModel) renderToast(t Toast) string {
	var bgColor, fgColor, icon string

	switch t.Type {
	case ToastTypeInfo:
		bgColor = "39"
		fgColor = "255"
		icon = "ℹ"
	case ToastTypeSuccess:
		bgColor = "46"
		fgColor = "0"
		icon = "✓"
	case ToastTypeWarning:
		bgColor = "214"
		fgColor = "0"
		icon = "⚠"
	case ToastTypeError:
		bgColor = "196"
		fgColor = "255"
		icon = "✗"
	}

	style := lipgloss.NewStyle().
		Background(lipgloss.Color(bgColor)).
		Foreground(lipgloss.Color(fgColor)).
		Padding(0, 2).
		Width(m.width / 2).
		Align(lipgloss.Center)

	return style.Render(icon + " " + t.Message)
}

// SetWidth sets the toast container width
func (m *ToastModel) SetWidth(width int) {
	m.width = width
}

// HasToasts returns whether there are active toasts
func (m *ToastModel) HasToasts() bool {
	return len(m.toasts) > 0
}
