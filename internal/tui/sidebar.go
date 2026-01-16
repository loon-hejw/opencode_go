// Package tui provides sidebar component
package tui

import (
	"fmt"
	"strings"
	"time"

	"github.com/anthropics/opencode/pkg/types"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
)

// SidebarModel represents the sidebar component
type SidebarModel struct {
	sessions   []*types.Session
	selected   types.SessionID
	cursor     int
	width      int
	height     int
	focused    bool
	scrollTop  int
}

// NewSidebarModel creates a new sidebar model
func NewSidebarModel() *SidebarModel {
	return &SidebarModel{
		sessions: make([]*types.Session, 0),
	}
}

// Init initializes the sidebar
func (m *SidebarModel) Init() tea.Cmd {
	return nil
}

// Update handles messages
func (m *SidebarModel) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	if !m.focused {
		return m, nil
	}

	switch msg := msg.(type) {
	case tea.KeyMsg:
		switch msg.String() {
		case "j", "down":
			if m.cursor < len(m.sessions)-1 {
				m.cursor++
				m.ensureVisible()
			}
		case "k", "up":
			if m.cursor > 0 {
				m.cursor--
				m.ensureVisible()
			}
		case "g", "home":
			m.cursor = 0
			m.scrollTop = 0
		case "G", "end":
			if len(m.sessions) > 0 {
				m.cursor = len(m.sessions) - 1
				m.ensureVisible()
			}
		}
	}

	return m, nil
}

// View renders the sidebar
func (m *SidebarModel) View() string {
	// Title
	titleStyle := lipgloss.NewStyle().
		Width(m.width).
		Align(lipgloss.Center).
		Bold(true).
		Foreground(lipgloss.Color("255")).
		Background(lipgloss.Color("62")).
		Padding(0, 1)

	title := titleStyle.Render("Sessions")

	// Session list
	listHeight := m.height - 2 // Account for title
	if listHeight < 1 {
		listHeight = 1
	}

	var items []string
	visibleEnd := m.scrollTop + listHeight
	if visibleEnd > len(m.sessions) {
		visibleEnd = len(m.sessions)
	}

	for i := m.scrollTop; i < visibleEnd; i++ {
		sess := m.sessions[i]
		item := m.renderSessionItem(sess, i == m.cursor, sess.ID == m.selected)
		items = append(items, item)
	}

	// Empty state
	if len(items) == 0 {
		emptyStyle := lipgloss.NewStyle().
			Width(m.width).
			Height(listHeight).
			Align(lipgloss.Center, lipgloss.Center).
			Foreground(lipgloss.Color("240"))

		return lipgloss.JoinVertical(lipgloss.Left,
			title,
			emptyStyle.Render("No sessions"),
		)
	}

	list := strings.Join(items, "\n")

	// Container style
	containerStyle := lipgloss.NewStyle().
		Width(m.width).
		Height(listHeight)

	return lipgloss.JoinVertical(lipgloss.Left,
		title,
		containerStyle.Render(list),
	)
}

// renderSessionItem renders a single session item
func (m *SidebarModel) renderSessionItem(sess *types.Session, isCursor, isSelected bool) string {
	// Calculate available width
	availWidth := m.width - 4

	// Title (truncate if needed)
	title := sess.Title
	if title == "" {
		title = "Untitled"
	}
	if len(title) > availWidth-10 {
		title = title[:availWidth-13] + "..."
	}

	// Time
	timeStr := formatRelativeTime(sess.UpdatedAt)

	// Message count indicator
	countStr := ""
	if sess.MessageCount > 0 {
		countStr = fmt.Sprintf(" (%d)", sess.MessageCount)
	}

	// Build item
	var style lipgloss.Style

	if isCursor {
		style = lipgloss.NewStyle().
			Width(m.width).
			Background(lipgloss.Color("237")).
			Foreground(lipgloss.Color("255")).
			Padding(0, 1)
	} else if isSelected {
		style = lipgloss.NewStyle().
			Width(m.width).
			Foreground(lipgloss.Color("39")).
			Bold(true).
			Padding(0, 1)
	} else {
		style = lipgloss.NewStyle().
			Width(m.width).
			Foreground(lipgloss.Color("252")).
			Padding(0, 1)
	}

	// Indicator
	indicator := " "
	if isSelected {
		indicator = "▸"
	}

	titleStyle := lipgloss.NewStyle()
	if isCursor || isSelected {
		titleStyle = titleStyle.Bold(true)
	}

	timeStyle := lipgloss.NewStyle().
		Foreground(lipgloss.Color("240"))

	line1 := indicator + " " + titleStyle.Render(title) + countStr
	line2 := "   " + timeStyle.Render(timeStr)

	return style.Render(line1 + "\n" + line2)
}

// ensureVisible ensures the cursor is visible
func (m *SidebarModel) ensureVisible() {
	listHeight := m.height - 2
	if listHeight < 1 {
		listHeight = 1
	}

	// Each item takes 2 lines
	itemsVisible := listHeight / 2

	if m.cursor < m.scrollTop {
		m.scrollTop = m.cursor
	} else if m.cursor >= m.scrollTop+itemsVisible {
		m.scrollTop = m.cursor - itemsVisible + 1
	}
}

// SetSessions sets the sessions
func (m *SidebarModel) SetSessions(sessions []*types.Session) {
	m.sessions = sessions
}

// SetSelected sets the selected session
func (m *SidebarModel) SetSelected(id types.SessionID) {
	m.selected = id

	// Move cursor to selected
	for i, s := range m.sessions {
		if s.ID == id {
			m.cursor = i
			m.ensureVisible()
			break
		}
	}
}

// GetSelected returns the currently highlighted session ID
func (m *SidebarModel) GetSelected() types.SessionID {
	if m.cursor >= 0 && m.cursor < len(m.sessions) {
		return m.sessions[m.cursor].ID
	}
	return ""
}

// SetSize sets the sidebar size
func (m *SidebarModel) SetSize(width, height int) {
	m.width = width
	m.height = height
}

// Focus focuses the sidebar
func (m *SidebarModel) Focus() {
	m.focused = true
}

// Blur blurs the sidebar
func (m *SidebarModel) Blur() {
	m.focused = false
}

// IsFocused returns whether the sidebar is focused
func (m *SidebarModel) IsFocused() bool {
	return m.focused
}

// formatRelativeTime formats a time as relative to now
func formatRelativeTime(t time.Time) string {
	now := time.Now()
	diff := now.Sub(t)

	switch {
	case diff < time.Minute:
		return "just now"
	case diff < time.Hour:
		mins := int(diff.Minutes())
		if mins == 1 {
			return "1 min ago"
		}
		return fmt.Sprintf("%d mins ago", mins)
	case diff < 24*time.Hour:
		hours := int(diff.Hours())
		if hours == 1 {
			return "1 hour ago"
		}
		return fmt.Sprintf("%d hours ago", hours)
	case diff < 7*24*time.Hour:
		days := int(diff.Hours() / 24)
		if days == 1 {
			return "yesterday"
		}
		return fmt.Sprintf("%d days ago", days)
	default:
		return t.Format("Jan 2")
	}
}
