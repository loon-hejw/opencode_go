// Package tui provides theme management
package tui

import (
	"github.com/charmbracelet/lipgloss"
)

// Theme represents a TUI color theme
type Theme struct {
	Name        string
	Description string
	IsDark      bool

	// Base colors
	Background         lipgloss.Color
	Foreground         lipgloss.Color
	ForegroundDim      lipgloss.Color
	ForegroundMuted    lipgloss.Color

	// Accent colors
	Primary            lipgloss.Color
	Secondary          lipgloss.Color
	Accent             lipgloss.Color

	// Status colors
	Success            lipgloss.Color
	Warning            lipgloss.Color
	Error              lipgloss.Color
	Info               lipgloss.Color

	// UI colors
	Border             lipgloss.Color
	BorderFocused      lipgloss.Color
	Selection          lipgloss.Color
	SelectionFg        lipgloss.Color

	// Message colors
	UserMessage        lipgloss.Color
	AssistantMessage   lipgloss.Color
	SystemMessage      lipgloss.Color

	// Code colors
	CodeBackground     lipgloss.Color
	CodeForeground     lipgloss.Color
	CodeComment        lipgloss.Color
	CodeKeyword        lipgloss.Color
	CodeString         lipgloss.Color
	CodeNumber         lipgloss.Color
	CodeFunction       lipgloss.Color
}

// DefaultTheme returns the default dark theme
func DefaultTheme() *Theme {
	return &Theme{
		Name:        "default",
		Description: "Default dark theme",
		IsDark:      true,

		Background:      lipgloss.Color("0"),
		Foreground:      lipgloss.Color("255"),
		ForegroundDim:   lipgloss.Color("245"),
		ForegroundMuted: lipgloss.Color("240"),

		Primary:   lipgloss.Color("39"),  // Blue
		Secondary: lipgloss.Color("35"),  // Magenta
		Accent:    lipgloss.Color("214"), // Orange

		Success: lipgloss.Color("46"),  // Green
		Warning: lipgloss.Color("214"), // Orange
		Error:   lipgloss.Color("196"), // Red
		Info:    lipgloss.Color("39"),  // Blue

		Border:        lipgloss.Color("240"),
		BorderFocused: lipgloss.Color("62"),
		Selection:     lipgloss.Color("237"),
		SelectionFg:   lipgloss.Color("255"),

		UserMessage:      lipgloss.Color("39"),  // Blue
		AssistantMessage: lipgloss.Color("35"),  // Magenta
		SystemMessage:    lipgloss.Color("240"), // Gray

		CodeBackground: lipgloss.Color("236"),
		CodeForeground: lipgloss.Color("252"),
		CodeComment:    lipgloss.Color("244"),
		CodeKeyword:    lipgloss.Color("198"),
		CodeString:     lipgloss.Color("114"),
		CodeNumber:     lipgloss.Color("209"),
		CodeFunction:   lipgloss.Color("81"),
	}
}

// DraculaTheme returns the Dracula theme
func DraculaTheme() *Theme {
	return &Theme{
		Name:        "dracula",
		Description: "Dracula theme",
		IsDark:      true,

		Background:      lipgloss.Color("#282a36"),
		Foreground:      lipgloss.Color("#f8f8f2"),
		ForegroundDim:   lipgloss.Color("#6272a4"),
		ForegroundMuted: lipgloss.Color("#44475a"),

		Primary:   lipgloss.Color("#bd93f9"), // Purple
		Secondary: lipgloss.Color("#ff79c6"), // Pink
		Accent:    lipgloss.Color("#ffb86c"), // Orange

		Success: lipgloss.Color("#50fa7b"), // Green
		Warning: lipgloss.Color("#ffb86c"), // Orange
		Error:   lipgloss.Color("#ff5555"), // Red
		Info:    lipgloss.Color("#8be9fd"), // Cyan

		Border:        lipgloss.Color("#44475a"),
		BorderFocused: lipgloss.Color("#bd93f9"),
		Selection:     lipgloss.Color("#44475a"),
		SelectionFg:   lipgloss.Color("#f8f8f2"),

		UserMessage:      lipgloss.Color("#8be9fd"),
		AssistantMessage: lipgloss.Color("#bd93f9"),
		SystemMessage:    lipgloss.Color("#6272a4"),

		CodeBackground: lipgloss.Color("#282a36"),
		CodeForeground: lipgloss.Color("#f8f8f2"),
		CodeComment:    lipgloss.Color("#6272a4"),
		CodeKeyword:    lipgloss.Color("#ff79c6"),
		CodeString:     lipgloss.Color("#f1fa8c"),
		CodeNumber:     lipgloss.Color("#bd93f9"),
		CodeFunction:   lipgloss.Color("#50fa7b"),
	}
}

// NordTheme returns the Nord theme
func NordTheme() *Theme {
	return &Theme{
		Name:        "nord",
		Description: "Nord theme",
		IsDark:      true,

		Background:      lipgloss.Color("#2e3440"),
		Foreground:      lipgloss.Color("#eceff4"),
		ForegroundDim:   lipgloss.Color("#d8dee9"),
		ForegroundMuted: lipgloss.Color("#4c566a"),

		Primary:   lipgloss.Color("#88c0d0"), // Cyan
		Secondary: lipgloss.Color("#81a1c1"), // Blue
		Accent:    lipgloss.Color("#ebcb8b"), // Yellow

		Success: lipgloss.Color("#a3be8c"), // Green
		Warning: lipgloss.Color("#ebcb8b"), // Yellow
		Error:   lipgloss.Color("#bf616a"), // Red
		Info:    lipgloss.Color("#88c0d0"), // Cyan

		Border:        lipgloss.Color("#4c566a"),
		BorderFocused: lipgloss.Color("#88c0d0"),
		Selection:     lipgloss.Color("#434c5e"),
		SelectionFg:   lipgloss.Color("#eceff4"),

		UserMessage:      lipgloss.Color("#88c0d0"),
		AssistantMessage: lipgloss.Color("#b48ead"),
		SystemMessage:    lipgloss.Color("#4c566a"),

		CodeBackground: lipgloss.Color("#3b4252"),
		CodeForeground: lipgloss.Color("#eceff4"),
		CodeComment:    lipgloss.Color("#616e88"),
		CodeKeyword:    lipgloss.Color("#81a1c1"),
		CodeString:     lipgloss.Color("#a3be8c"),
		CodeNumber:     lipgloss.Color("#b48ead"),
		CodeFunction:   lipgloss.Color("#88c0d0"),
	}
}

// OneDarkTheme returns the One Dark theme
func OneDarkTheme() *Theme {
	return &Theme{
		Name:        "one-dark",
		Description: "One Dark theme",
		IsDark:      true,

		Background:      lipgloss.Color("#282c34"),
		Foreground:      lipgloss.Color("#abb2bf"),
		ForegroundDim:   lipgloss.Color("#5c6370"),
		ForegroundMuted: lipgloss.Color("#3e4451"),

		Primary:   lipgloss.Color("#61afef"), // Blue
		Secondary: lipgloss.Color("#c678dd"), // Purple
		Accent:    lipgloss.Color("#e5c07b"), // Yellow

		Success: lipgloss.Color("#98c379"), // Green
		Warning: lipgloss.Color("#e5c07b"), // Yellow
		Error:   lipgloss.Color("#e06c75"), // Red
		Info:    lipgloss.Color("#56b6c2"), // Cyan

		Border:        lipgloss.Color("#3e4451"),
		BorderFocused: lipgloss.Color("#61afef"),
		Selection:     lipgloss.Color("#3e4451"),
		SelectionFg:   lipgloss.Color("#abb2bf"),

		UserMessage:      lipgloss.Color("#61afef"),
		AssistantMessage: lipgloss.Color("#c678dd"),
		SystemMessage:    lipgloss.Color("#5c6370"),

		CodeBackground: lipgloss.Color("#21252b"),
		CodeForeground: lipgloss.Color("#abb2bf"),
		CodeComment:    lipgloss.Color("#5c6370"),
		CodeKeyword:    lipgloss.Color("#c678dd"),
		CodeString:     lipgloss.Color("#98c379"),
		CodeNumber:     lipgloss.Color("#d19a66"),
		CodeFunction:   lipgloss.Color("#61afef"),
	}
}

// GithubLightTheme returns the GitHub Light theme
func GithubLightTheme() *Theme {
	return &Theme{
		Name:        "github-light",
		Description: "GitHub Light theme",
		IsDark:      false,

		Background:      lipgloss.Color("#ffffff"),
		Foreground:      lipgloss.Color("#24292e"),
		ForegroundDim:   lipgloss.Color("#586069"),
		ForegroundMuted: lipgloss.Color("#959da5"),

		Primary:   lipgloss.Color("#0366d6"), // Blue
		Secondary: lipgloss.Color("#6f42c1"), // Purple
		Accent:    lipgloss.Color("#f9826c"), // Orange

		Success: lipgloss.Color("#22863a"), // Green
		Warning: lipgloss.Color("#b08800"), // Yellow
		Error:   lipgloss.Color("#d73a49"), // Red
		Info:    lipgloss.Color("#0366d6"), // Blue

		Border:        lipgloss.Color("#e1e4e8"),
		BorderFocused: lipgloss.Color("#0366d6"),
		Selection:     lipgloss.Color("#f1f8ff"),
		SelectionFg:   lipgloss.Color("#24292e"),

		UserMessage:      lipgloss.Color("#0366d6"),
		AssistantMessage: lipgloss.Color("#6f42c1"),
		SystemMessage:    lipgloss.Color("#959da5"),

		CodeBackground: lipgloss.Color("#f6f8fa"),
		CodeForeground: lipgloss.Color("#24292e"),
		CodeComment:    lipgloss.Color("#6a737d"),
		CodeKeyword:    lipgloss.Color("#d73a49"),
		CodeString:     lipgloss.Color("#032f62"),
		CodeNumber:     lipgloss.Color("#005cc5"),
		CodeFunction:   lipgloss.Color("#6f42c1"),
	}
}

// CatppuccinMochaTheme returns the Catppuccin Mocha theme
func CatppuccinMochaTheme() *Theme {
	return &Theme{
		Name:        "catppuccin-mocha",
		Description: "Catppuccin Mocha theme",
		IsDark:      true,

		Background:      lipgloss.Color("#1e1e2e"),
		Foreground:      lipgloss.Color("#cdd6f4"),
		ForegroundDim:   lipgloss.Color("#a6adc8"),
		ForegroundMuted: lipgloss.Color("#6c7086"),

		Primary:   lipgloss.Color("#89b4fa"), // Blue
		Secondary: lipgloss.Color("#cba6f7"), // Mauve
		Accent:    lipgloss.Color("#fab387"), // Peach

		Success: lipgloss.Color("#a6e3a1"), // Green
		Warning: lipgloss.Color("#f9e2af"), // Yellow
		Error:   lipgloss.Color("#f38ba8"), // Red
		Info:    lipgloss.Color("#89dceb"), // Sky

		Border:        lipgloss.Color("#45475a"),
		BorderFocused: lipgloss.Color("#89b4fa"),
		Selection:     lipgloss.Color("#313244"),
		SelectionFg:   lipgloss.Color("#cdd6f4"),

		UserMessage:      lipgloss.Color("#89dceb"),
		AssistantMessage: lipgloss.Color("#cba6f7"),
		SystemMessage:    lipgloss.Color("#6c7086"),

		CodeBackground: lipgloss.Color("#181825"),
		CodeForeground: lipgloss.Color("#cdd6f4"),
		CodeComment:    lipgloss.Color("#6c7086"),
		CodeKeyword:    lipgloss.Color("#cba6f7"),
		CodeString:     lipgloss.Color("#a6e3a1"),
		CodeNumber:     lipgloss.Color("#fab387"),
		CodeFunction:   lipgloss.Color("#89b4fa"),
	}
}

// ThemeManager manages TUI themes
type ThemeManager struct {
	current *Theme
	themes  map[string]*Theme
}

// NewThemeManager creates a new theme manager
func NewThemeManager() *ThemeManager {
	tm := &ThemeManager{
		themes: make(map[string]*Theme),
	}

	// Register built-in themes
	tm.Register(DefaultTheme())
	tm.Register(DraculaTheme())
	tm.Register(NordTheme())
	tm.Register(OneDarkTheme())
	tm.Register(GithubLightTheme())
	tm.Register(CatppuccinMochaTheme())

	// Set default
	tm.current = DefaultTheme()

	return tm
}

// Register registers a theme
func (tm *ThemeManager) Register(theme *Theme) {
	tm.themes[theme.Name] = theme
}

// Get returns a theme by name
func (tm *ThemeManager) Get(name string) (*Theme, bool) {
	theme, ok := tm.themes[name]
	return theme, ok
}

// Current returns the current theme
func (tm *ThemeManager) Current() *Theme {
	return tm.current
}

// SetCurrent sets the current theme by name
func (tm *ThemeManager) SetCurrent(name string) bool {
	if theme, ok := tm.themes[name]; ok {
		tm.current = theme
		return true
	}
	return false
}

// List returns all available themes
func (tm *ThemeManager) List() []*Theme {
	themes := make([]*Theme, 0, len(tm.themes))
	for _, theme := range tm.themes {
		themes = append(themes, theme)
	}
	return themes
}

// ListNames returns all theme names
func (tm *ThemeManager) ListNames() []string {
	names := make([]string, 0, len(tm.themes))
	for name := range tm.themes {
		names = append(names, name)
	}
	return names
}

// DarkThemes returns all dark themes
func (tm *ThemeManager) DarkThemes() []*Theme {
	themes := make([]*Theme, 0)
	for _, theme := range tm.themes {
		if theme.IsDark {
			themes = append(themes, theme)
		}
	}
	return themes
}

// LightThemes returns all light themes
func (tm *ThemeManager) LightThemes() []*Theme {
	themes := make([]*Theme, 0)
	for _, theme := range tm.themes {
		if !theme.IsDark {
			themes = append(themes, theme)
		}
	}
	return themes
}
