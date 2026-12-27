package cliui

import (
	"fmt"
	"os"
	"strings"
	"time"

	"github.com/charmbracelet/lipgloss"
	"github.com/charmbracelet/x/ansi"
	"github.com/hariharen9/kessler/engine"
	"github.com/mattn/go-isatty"
)

// Palette used across non-interactive CLI views (matches TUI Nebula default).
var (
	ColPrimary = lipgloss.Color("#8B5CF6")
	ColAccent  = lipgloss.Color("#38BDF8")
	ColText    = lipgloss.Color("#F8FAFC")
	ColSubtext = lipgloss.Color("#CBD5E1")
	ColMuted   = lipgloss.Color("#64748B")
	ColBorder  = lipgloss.Color("#334155")
	ColSuccess = lipgloss.Color("#10B981")
	ColWarning = lipgloss.Color("#F59E0B")
	ColDanger  = lipgloss.Color("#F43F5E")
	ColTrack   = lipgloss.Color("#334155")
)

type ecoMeta struct {
	tag   string
	color lipgloss.Color
}

var ecoBadges = map[string]ecoMeta{
	"Node.js / JS Ecosystem": {"JS", lipgloss.Color("#84CC16")},
	"Astro":                  {"AS", lipgloss.Color("#F97316")},
	"Docusaurus":             {"DC", lipgloss.Color("#22C55E")},
	"Nx":                     {"NX", lipgloss.Color("#38BDF8")},
	"Remix / React Router":   {"RR", lipgloss.Color("#60A5FA")},
	"Python":                 {"PY", lipgloss.Color("#3B82F6")},
	"Rust":                   {"RS", lipgloss.Color("#FB923C")},
	"Go":                     {"GO", lipgloss.Color("#06B6D4")},
	"Java / JVM":             {"JV", lipgloss.Color("#F59E0B")},
	"Android":                {"AN", lipgloss.Color("#4ADE80")},
	"PHP":                    {"PH", lipgloss.Color("#818CF8")},
	"Ruby":                   {"RB", lipgloss.Color("#F43F5E")},
	".NET / C#":              {"CS", lipgloss.Color("#A855F7")},
	"Elixir":                 {"EX", lipgloss.Color("#C084FC")},
	"Clojure":                {"CJ", lipgloss.Color("#34D399")},
	"Cloud / IaC":            {"TF", lipgloss.Color("#A78BFA")},
	"Swift / iOS":            {"SW", lipgloss.Color("#FB7185")},
	"Unreal Engine":          {"UE", lipgloss.Color("#94A3B8")},
	"Unity":                  {"UN", lipgloss.Color("#CBD5E1")},
	"Godot":                  {"GD", lipgloss.Color("#38BDF8")},
	"R":                      {"R ", lipgloss.Color("#60A5FA")},
	"Julia":                  {"JL", lipgloss.Color("#C084FC")},
	"LaTeX":                  {"TX", lipgloss.Color("#14B8A6")},
	"Scala":                  {"SC", lipgloss.Color("#EF4444")},
	"Haskell":                {"HS", lipgloss.Color("#A78BFA")},
	"Zig":                    {"ZG", lipgloss.Color("#FBBF24")},
	"Flutter / Dart":         {"FL", lipgloss.Color("#38BDF8")},
	"C / C++":                {"C+", lipgloss.Color("#60A5FA")},
	"OCaml":                  {"ML", lipgloss.Color("#FB923C")},
	"OS & Editor Caches":     {"OS", lipgloss.Color("#94A3B8")},
}

// ColorEnabled reports whether stdout is a TTY and NO_COLOR is unset.
func ColorEnabled() bool {
	if os.Getenv("NO_COLOR") != "" {
		return false
	}
	return isatty.IsTerminal(os.Stdout.Fd()) || isatty.IsCygwinTerminal(os.Stdout.Fd())
}

// Banner renders a sleek pill header for CLI commands.
func Banner(title, subtitle string) string {
	if !ColorEnabled() {
		if subtitle != "" {
			return fmt.Sprintf("\n  KESSLER %s — %s\n", title, subtitle)
		}
		return fmt.Sprintf("\n  KESSLER %s\n", title)
	}
	pill := lipgloss.NewStyle().
		Bold(true).
		Foreground(ColText).
		Background(ColPrimary).
		Padding(0, 1).
		Render("🛰  KESSLER")
	t := lipgloss.NewStyle().Bold(true).Foreground(ColText).Render(title)
	if subtitle != "" {
		sub := lipgloss.NewStyle().Foreground(ColMuted).Render(subtitle)
		return fmt.Sprintf("\n  %s  %s  %s\n", pill, t, sub)
	}
	return fmt.Sprintf("\n  %s  %s\n", pill, t)
}

// EcoChip renders a crisp 4-cell colored ecosystem badge.
func EcoChip(projectType string) string {
	b, ok := ecoBadges[projectType]
	if !ok {
		b = ecoMeta{tag: "··", color: lipgloss.Color("#94A3B8")}
	}
	if !ColorEnabled() {
		return "[" + strings.TrimSpace(b.tag) + "]"
	}
	return lipgloss.NewStyle().
		Bold(true).
		Foreground(lipgloss.Color("#0F172A")).
		Background(b.color).
		Render(" " + b.tag + " ")
}

// EcoColor returns the semantic accent color for an ecosystem.
func EcoColor(projectType string) lipgloss.Color {
	if b, ok := ecoBadges[projectType]; ok {
		return b.color
	}
	return lipgloss.Color("#94A3B8")
}

// SizeColor highlights massive artifacts in coral/amber for instant visual hierarchy.
func SizeColor(bytes int64) lipgloss.Color {
	const gb = int64(1024 * 1024 * 1024)
	switch {
	case bytes >= 5*gb:
		return ColDanger
	case bytes >= 1*gb:
		return ColWarning
	case bytes >= 250*1024*1024:
		return ColAccent
	default:
		return ColSubtext
	}
}

// Bar renders a crisp proportional block bar.
func Bar(ratio float64, width int, fill lipgloss.Color) string {
	if width <= 0 {
		return ""
	}
	if ratio < 0 {
		ratio = 0
	}
	if ratio > 1 {
		ratio = 1
	}
	filled := int(ratio*float64(width) + 0.5)
	if filled > width {
		filled = width
	}
	if !ColorEnabled() {
		return strings.Repeat("#", filled) + strings.Repeat("-", width-filled)
	}
	return lipgloss.NewStyle().Foreground(fill).Render(strings.Repeat("█", filled)) +
		lipgloss.NewStyle().Foreground(ColTrack).Render(strings.Repeat("░", width-filled))
}

// AgeText formats and color-codes staleness relative to staleDays.
func AgeText(t time.Time, staleDays int) string {
	label := engine.FormatAge(t)
	if !ColorEnabled() || t.IsZero() {
		return label
	}
	days := int(time.Since(t).Hours() / 24)
	switch {
	case days >= 120:
		return lipgloss.NewStyle().Foreground(ColDanger).Bold(true).Render(label)
	case days >= staleDays:
		return lipgloss.NewStyle().Foreground(ColWarning).Render(label)
	case days == 0:
		return lipgloss.NewStyle().Foreground(ColSuccess).Render(label)
	default:
		return lipgloss.NewStyle().Foreground(ColMuted).Render(label)
	}
}

// Card renders a rounded border box (or clean divider section when color is disabled).
func Card(content string, width int, border lipgloss.Color) string {
	if !ColorEnabled() {
		return content + "\n"
	}
	s := lipgloss.NewStyle().
		Border(lipgloss.RoundedBorder()).
		BorderForeground(border).
		Padding(0, 2).
		MarginLeft(2)
	if width > 0 {
		s = s.Width(width)
	}
	return s.Render(content)
}

// Truncate clips text cleanly to max visual cells with ellipsis.
func Truncate(s string, max int) string {
	if max <= 0 {
		return ""
	}
	if lipgloss.Width(s) <= max {
		return s
	}
	if max <= 3 {
		return ansi.Truncate(s, max, "")
	}
	return ansi.Truncate(s, max, "...")
}

// PadRight pads an ANSI-styled string to a visual width.
func PadRight(s string, width int) string {
	w := lipgloss.Width(s)
	if w >= width {
		return s
	}
	return s + strings.Repeat(" ", width-w)
}

// PadLeft pads an ANSI-styled string on the left to a visual width.
func PadLeft(s string, width int) string {
	w := lipgloss.Width(s)
	if w >= width {
		return s
	}
	return strings.Repeat(" ", width-w) + s
}

// Bold returns bold text when color is enabled.
func Bold(s string, c lipgloss.Color) string {
	if !ColorEnabled() {
		return s
	}
	return lipgloss.NewStyle().Bold(true).Foreground(c).Render(s)
}

// Fg returns colored text when color is enabled.
func Fg(s string, c lipgloss.Color) string {
	if !ColorEnabled() {
		return s
	}
	return lipgloss.NewStyle().Foreground(c).Render(s)
}
