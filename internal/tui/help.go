// Package tui provides help component
package tui

import (
	"strings"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
)

// HelpModel represents the help overlay component
type HelpModel struct {
	width    int
	height   int
	scroll   int
	sections []HelpSection
}

// HelpSection represents a section of help content
type HelpSection struct {
	Title    string
	Bindings []HelpBinding
}

// HelpBinding represents a key binding
type HelpBinding struct {
	Key         string
	Description string
}

// NewHelpModel creates a new help model
func NewHelpModel() *HelpModel {
	return &HelpModel{
		sections: defaultHelpSections(),
	}
}

// defaultHelpSections returns the default help sections
func defaultHelpSections() []HelpSection {
	return []HelpSection{
		{
			Title: "General",
			Bindings: []HelpBinding{
				{Key: "?", Description: "Toggle help"},
				{Key: "Ctrl+Q", Description: "Quit application"},
				{Key: "Ctrl+C", Description: "Cancel operation / Quit"},
				{Key: "Esc", Description: "Close dialog / Return to prompt"},
				{Key: "Tab", Description: "Cycle focus between panes"},
			},
		},
		{
			Title: "Session",
			Bindings: []HelpBinding{
				{Key: "Ctrl+N", Description: "New session"},
				{Key: "Ctrl+S", Description: "Toggle sidebar"},
				{Key: "Ctrl+L", Description: "Clear screen"},
			},
		},
		{
			Title: "Navigation",
			Bindings: []HelpBinding{
				{Key: "j / ↓", Description: "Move down"},
				{Key: "k / ↑", Description: "Move up"},
				{Key: "g / Home", Description: "Go to top"},
				{Key: "G / End", Description: "Go to bottom"},
				{Key: "Ctrl+D / PgDn", Description: "Half page down"},
				{Key: "Ctrl+U / PgUp", Description: "Half page up"},
			},
		},
		{
			Title: "Prompt",
			Bindings: []HelpBinding{
				{Key: "Enter", Description: "Submit message"},
				{Key: "↑ / ↓", Description: "Navigate history"},
				{Key: "Ctrl+U", Description: "Clear line"},
				{Key: "Ctrl+W", Description: "Delete word"},
			},
		},
		{
			Title: "Tools",
			Bindings: []HelpBinding{
				{Key: "/help", Description: "Show help"},
				{Key: "/clear", Description: "Clear session"},
				{Key: "/model", Description: "Switch model"},
				{Key: "/agent", Description: "Switch agent"},
				{Key: "/compact", Description: "Compact session"},
			},
		},
	}
}

// Init initializes the help model
func (m *HelpModel) Init() tea.Cmd {
	return nil
}

// Update handles messages
func (m *HelpModel) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.KeyMsg:
		switch msg.String() {
		case "j", "down":
			m.scroll++
		case "k", "up":
			if m.scroll > 0 {
				m.scroll--
			}
		case "g", "home":
			m.scroll = 0
		case "G", "end":
			// Scroll to end
			m.scroll = m.maxScroll()
		}
	}

	return m, nil
}

// View renders the help overlay
func (m *HelpModel) View() string {
	// Calculate dimensions
	contentWidth := 70
	if m.width < contentWidth+4 {
		contentWidth = m.width - 4
	}

	// Frame style
	frameStyle := lipgloss.NewStyle().
		Border(lipgloss.DoubleBorder()).
		BorderForeground(lipgloss.Color("62")).
		Width(contentWidth).
		MaxHeight(m.height - 4).
		Padding(1, 2)

	// Title
	titleStyle := lipgloss.NewStyle().
		Bold(true).
		Foreground(lipgloss.Color("39")).
		Width(contentWidth - 4).
		Align(lipgloss.Center)

	title := titleStyle.Render("⌨ Keyboard Shortcuts")

	// Build content
	var content strings.Builder
	content.WriteString(title)
	content.WriteString("\n\n")

	for i, section := range m.sections {
		// Section title
		sectionStyle := lipgloss.NewStyle().
			Bold(true).
			Foreground(lipgloss.Color("214")).
			Underline(true)

		content.WriteString(sectionStyle.Render(section.Title))
		content.WriteString("\n")

		// Bindings
		for _, binding := range section.Bindings {
			keyStyle := lipgloss.NewStyle().
				Foreground(lipgloss.Color("46")).
				Width(15)

			descStyle := lipgloss.NewStyle().
				Foreground(lipgloss.Color("252"))

			line := lipgloss.JoinHorizontal(lipgloss.Left,
				keyStyle.Render(binding.Key),
				descStyle.Render(binding.Description),
			)

			content.WriteString("  " + line + "\n")
		}

		if i < len(m.sections)-1 {
			content.WriteString("\n")
		}
	}

	// Hint at bottom
	hintStyle := lipgloss.NewStyle().
		Foreground(lipgloss.Color("240")).
		Italic(true).
		Width(contentWidth - 4).
		Align(lipgloss.Center)

	hint := hintStyle.Render("Press ? or Esc to close")
	content.WriteString("\n")
	content.WriteString(hint)

	// Apply scrolling
	lines := strings.Split(content.String(), "\n")
	maxHeight := m.height - 8

	if m.scroll > len(lines)-maxHeight {
		m.scroll = len(lines) - maxHeight
	}
	if m.scroll < 0 {
		m.scroll = 0
	}

	endIdx := m.scroll + maxHeight
	if endIdx > len(lines) {
		endIdx = len(lines)
	}

	visibleLines := lines[m.scroll:endIdx]
	visibleContent := strings.Join(visibleLines, "\n")

	// Center the frame
	frame := frameStyle.Render(visibleContent)

	// Create centered overlay
	overlayStyle := lipgloss.NewStyle().
		Width(m.width).
		Height(m.height).
		Align(lipgloss.Center, lipgloss.Center)

	return overlayStyle.Render(frame)
}

// SetSize sets the help overlay size
func (m *HelpModel) SetSize(width, height int) {
	m.width = width
	m.height = height
}

// maxScroll returns the maximum scroll value
func (m *HelpModel) maxScroll() int {
	// Estimate content height
	lines := 5 // Title and spacing
	for _, section := range m.sections {
		lines += 2 + len(section.Bindings) // Title + bindings + spacing
	}

	maxHeight := m.height - 8
	if lines > maxHeight {
		return lines - maxHeight
	}
	return 0
}

// SetSections sets custom help sections
func (m *HelpModel) SetSections(sections []HelpSection) {
	m.sections = sections
}

// AddSection adds a help section
func (m *HelpModel) AddSection(section HelpSection) {
	m.sections = append(m.sections, section)
}

// CommandPalette represents the command palette component
type CommandPalette struct {
	active    bool
	commands  []Command
	filtered  []Command
	query     string
	cursor    int
	width     int
	height    int
}

// Command represents a command in the palette
type Command struct {
	Name        string
	Description string
	Category    string
	Shortcut    string
	Action      func() tea.Msg
}

// NewCommandPalette creates a new command palette
func NewCommandPalette() *CommandPalette {
	return &CommandPalette{
		commands: make([]Command, 0),
		filtered: make([]Command, 0),
	}
}

// Init initializes the command palette
func (m *CommandPalette) Init() tea.Cmd {
	return nil
}

// Update handles messages
func (m *CommandPalette) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	if !m.active {
		return m, nil
	}

	switch msg := msg.(type) {
	case tea.KeyMsg:
		switch msg.String() {
		case "esc":
			m.Close()
			return m, nil

		case "enter":
			if len(m.filtered) > 0 && m.cursor < len(m.filtered) {
				cmd := m.filtered[m.cursor]
				m.Close()
				if cmd.Action != nil {
					return m, cmd.Action
				}
			}

		case "j", "down", "ctrl+n":
			if m.cursor < len(m.filtered)-1 {
				m.cursor++
			}

		case "k", "up", "ctrl+p":
			if m.cursor > 0 {
				m.cursor--
			}

		case "backspace":
			if len(m.query) > 0 {
				m.query = m.query[:len(m.query)-1]
				m.filter()
			}

		default:
			if len(msg.String()) == 1 {
				m.query += msg.String()
				m.filter()
			}
		}
	}

	return m, nil
}

// View renders the command palette
func (m *CommandPalette) View() string {
	if !m.active {
		return ""
	}

	paletteWidth := 60
	if m.width > 0 && m.width-4 < paletteWidth {
		paletteWidth = m.width - 4
	}

	// Frame style
	frameStyle := lipgloss.NewStyle().
		Border(lipgloss.RoundedBorder()).
		BorderForeground(lipgloss.Color("62")).
		Width(paletteWidth).
		Padding(1, 1)

	// Search input
	inputStyle := lipgloss.NewStyle().
		Border(lipgloss.NormalBorder()).
		BorderForeground(lipgloss.Color("240")).
		Width(paletteWidth - 4).
		Padding(0, 1)

	prompt := "❯ "
	cursor := "█"
	input := inputStyle.Render(prompt + m.query + cursor)

	// Results
	maxResults := 8
	if len(m.filtered) < maxResults {
		maxResults = len(m.filtered)
	}

	var results strings.Builder
	for i := 0; i < maxResults; i++ {
		cmd := m.filtered[i]

		var style lipgloss.Style
		if i == m.cursor {
			style = lipgloss.NewStyle().
				Background(lipgloss.Color("237")).
				Foreground(lipgloss.Color("255")).
				Width(paletteWidth - 4).
				Padding(0, 1)
		} else {
			style = lipgloss.NewStyle().
				Foreground(lipgloss.Color("252")).
				Width(paletteWidth - 4).
				Padding(0, 1)
		}

		nameStyle := lipgloss.NewStyle().Bold(true)
		descStyle := lipgloss.NewStyle().
			Foreground(lipgloss.Color("240"))

		line := lipgloss.JoinHorizontal(lipgloss.Left,
			nameStyle.Render(cmd.Name),
			" ",
			descStyle.Render(cmd.Description),
		)

		results.WriteString(style.Render(line))
		if i < maxResults-1 {
			results.WriteString("\n")
		}
	}

	// Empty state
	if len(m.filtered) == 0 {
		emptyStyle := lipgloss.NewStyle().
			Foreground(lipgloss.Color("240")).
			Italic(true).
			Width(paletteWidth - 4).
			Align(lipgloss.Center)

		results.WriteString(emptyStyle.Render("No matching commands"))
	}

	content := lipgloss.JoinVertical(lipgloss.Left,
		input,
		"",
		results.String(),
	)

	return frameStyle.Render(content)
}

// Open opens the command palette
func (m *CommandPalette) Open() {
	m.active = true
	m.query = ""
	m.cursor = 0
	m.filter()
}

// Close closes the command palette
func (m *CommandPalette) Close() {
	m.active = false
	m.query = ""
	m.cursor = 0
}

// IsActive returns whether the palette is active
func (m *CommandPalette) IsActive() bool {
	return m.active
}

// SetCommands sets the available commands
func (m *CommandPalette) SetCommands(commands []Command) {
	m.commands = commands
	m.filter()
}

// AddCommand adds a command
func (m *CommandPalette) AddCommand(cmd Command) {
	m.commands = append(m.commands, cmd)
	m.filter()
}

// SetSize sets the palette size
func (m *CommandPalette) SetSize(width, height int) {
	m.width = width
	m.height = height
}

// filter filters commands based on query
func (m *CommandPalette) filter() {
	if m.query == "" {
		m.filtered = m.commands
		return
	}

	query := strings.ToLower(m.query)
	m.filtered = make([]Command, 0)

	for _, cmd := range m.commands {
		name := strings.ToLower(cmd.Name)
		desc := strings.ToLower(cmd.Description)

		if strings.Contains(name, query) || strings.Contains(desc, query) {
			m.filtered = append(m.filtered, cmd)
		}
	}

	// Reset cursor if out of bounds
	if m.cursor >= len(m.filtered) {
		m.cursor = len(m.filtered) - 1
	}
	if m.cursor < 0 {
		m.cursor = 0
	}
}
