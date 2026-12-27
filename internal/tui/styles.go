package tui

import (
	"strings"

	"github.com/charmbracelet/lipgloss"
)

// Theme defines the cohesive color palette for the entire TUI.
type Theme struct {
	Name        string
	Primary     lipgloss.Color
	Accent      lipgloss.Color
	Text        lipgloss.Color
	Subtext     lipgloss.Color
	Muted       lipgloss.Color
	Border      lipgloss.Color
	BorderDim   lipgloss.Color
	Surface     lipgloss.Color
	SelectionBg lipgloss.Color
	Success     lipgloss.Color
	Warning     lipgloss.Color
	Danger      lipgloss.Color
	Info        lipgloss.Color
	BarTrack    lipgloss.Color
}

var themes = []Theme{
	{
		Name:        "nebula",
		Primary:     lipgloss.Color("#8B5CF6"),
		Accent:      lipgloss.Color("#38BDF8"),
		Text:        lipgloss.Color("#F8FAFC"),
		Subtext:     lipgloss.Color("#CBD5E1"),
		Muted:       lipgloss.Color("#64748B"),
		Border:      lipgloss.Color("#8B5CF6"),
		BorderDim:   lipgloss.Color("#334155"),
		Surface:     lipgloss.Color("#1E293B"),
		SelectionBg: lipgloss.Color("#2E1065"),
		Success:     lipgloss.Color("#10B981"),
		Warning:     lipgloss.Color("#F59E0B"),
		Danger:      lipgloss.Color("#F43F5E"),
		Info:        lipgloss.Color("#38BDF8"),
		BarTrack:    lipgloss.Color("#334155"),
	},
	{
		Name:        "nord",
		Primary:     lipgloss.Color("#88C0D0"),
		Accent:      lipgloss.Color("#81A1C1"),
		Text:        lipgloss.Color("#ECEFF4"),
		Subtext:     lipgloss.Color("#D8DEE9"),
		Muted:       lipgloss.Color("#616E88"),
		Border:      lipgloss.Color("#88C0D0"),
		BorderDim:   lipgloss.Color("#434C5E"),
		Surface:     lipgloss.Color("#3B4252"),
		SelectionBg: lipgloss.Color("#434C5E"),
		Success:     lipgloss.Color("#A3BE8C"),
		Warning:     lipgloss.Color("#EBCB8B"),
		Danger:      lipgloss.Color("#BF616A"),
		Info:        lipgloss.Color("#5E81AC"),
		BarTrack:    lipgloss.Color("#434C5E"),
	},
	{
		Name:        "dracula",
		Primary:     lipgloss.Color("#BD93F9"),
		Accent:      lipgloss.Color("#FF79C6"),
		Text:        lipgloss.Color("#F8F8F2"),
		Subtext:     lipgloss.Color("#E2E8F0"),
		Muted:       lipgloss.Color("#6272A4"),
		Border:      lipgloss.Color("#BD93F9"),
		BorderDim:   lipgloss.Color("#44475A"),
		Surface:     lipgloss.Color("#282A36"),
		SelectionBg: lipgloss.Color("#44475A"),
		Success:     lipgloss.Color("#50FA7B"),
		Warning:     lipgloss.Color("#F1FA8C"),
		Danger:      lipgloss.Color("#FF5555"),
		Info:        lipgloss.Color("#8BE9FD"),
		BarTrack:    lipgloss.Color("#44475A"),
	},
	{
		Name:        "catppuccin",
		Primary:     lipgloss.Color("#CBA6F7"),
		Accent:      lipgloss.Color("#89B4FA"),
		Text:        lipgloss.Color("#CDD6F4"),
		Subtext:     lipgloss.Color("#BAC2DE"),
		Muted:       lipgloss.Color("#6C7086"),
		Border:      lipgloss.Color("#CBA6F7"),
		BorderDim:   lipgloss.Color("#45475A"),
		Surface:     lipgloss.Color("#1E1E2E"),
		SelectionBg: lipgloss.Color("#313244"),
		Success:     lipgloss.Color("#A6E3A1"),
		Warning:     lipgloss.Color("#F9E2AF"),
		Danger:      lipgloss.Color("#F38BA8"),
		Info:        lipgloss.Color("#74C7EC"),
		BarTrack:    lipgloss.Color("#45475A"),
	},
	{
		Name:        "tokyo",
		Primary:     lipgloss.Color("#7AA2F7"),
		Accent:      lipgloss.Color("#BB9AF7"),
		Text:        lipgloss.Color("#C0CAF5"),
		Subtext:     lipgloss.Color("#A9B1D6"),
		Muted:       lipgloss.Color("#565F89"),
		Border:      lipgloss.Color("#7AA2F7"),
		BorderDim:   lipgloss.Color("#3B4261"),
		Surface:     lipgloss.Color("#1F2335"),
		SelectionBg: lipgloss.Color("#283457"),
		Success:     lipgloss.Color("#9ECE6A"),
		Warning:     lipgloss.Color("#E0AF68"),
		Danger:      lipgloss.Color("#F7768E"),
		Info:        lipgloss.Color("#7DCFFF"),
		BarTrack:    lipgloss.Color("#3B4261"),
	},
}

// ThemeByName returns the matching theme (case-insensitive) or Nebula as default.
func ThemeByName(name string) Theme {
	lower := strings.ToLower(strings.TrimSpace(name))
	for _, t := range themes {
		if t.Name == lower {
			return t
		}
	}
	return themes[0]
}

// NextThemeName cycles to the next available theme.
func NextThemeName(current string) string {
	lower := strings.ToLower(strings.TrimSpace(current))
	for i, t := range themes {
		if t.Name == lower {
			return themes[(i+1)%len(themes)].Name
		}
	}
	return themes[0].Name
}

// Style helpers derived cleanly from the active theme.
func (t Theme) bold(c lipgloss.Color) lipgloss.Style {
	return lipgloss.NewStyle().Bold(true).Foreground(c)
}

func (t Theme) fg(c lipgloss.Color) lipgloss.Style {
	return lipgloss.NewStyle().Foreground(c)
}

func (t Theme) pill(text string, fg, bg lipgloss.Color) string {
	return lipgloss.NewStyle().
		Bold(true).
		Foreground(fg).
		Background(bg).
		Padding(0, 1).
		Render(text)
}

func (t Theme) card(width int, border lipgloss.Color) lipgloss.Style {
	s := lipgloss.NewStyle().
		Border(lipgloss.RoundedBorder()).
		BorderForeground(border).
		Padding(1, 2)
	if width > 0 {
		s = s.Width(width)
	}
	return s
}

func (t Theme) modal(width int, border lipgloss.Color) lipgloss.Style {
	s := lipgloss.NewStyle().
		Border(lipgloss.DoubleBorder()).
		BorderForeground(border).
		Padding(1, 2)
	if width > 0 {
		s = s.Width(width)
	}
	return s
}
