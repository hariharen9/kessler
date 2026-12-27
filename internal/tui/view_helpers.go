package tui

import (
	"strings"

	"github.com/charmbracelet/lipgloss"
	"github.com/charmbracelet/x/ansi"
	"github.com/hariharen9/kessler/engine"
)

type ecoStyle struct {
	tag   string
	color lipgloss.Color
}

var ecosystemBadges = map[string]ecoStyle{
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

// ecosystemChip renders a compact, universally readable 4-cell colored badge
// that works identically with or without Nerd Fonts installed.
func ecosystemChip(projectType string) string {
	b, ok := ecosystemBadges[projectType]
	if !ok {
		b = ecoStyle{tag: "··", color: lipgloss.Color("#94A3B8")}
	}
	return lipgloss.NewStyle().
		Bold(true).
		Foreground(lipgloss.Color("#0F172A")).
		Background(b.color).
		Render(" " + b.tag + " ")
}

func ecosystemShortColor(projectType string) lipgloss.Color {
	if b, ok := ecosystemBadges[projectType]; ok {
		return b.color
	}
	return lipgloss.Color("#94A3B8")
}

// renderBar creates a crisp proportional gauge bar.
func renderBar(ratio float64, width int, fill, track lipgloss.Color) string {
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
	if filled < 0 {
		filled = 0
	}
	return lipgloss.NewStyle().Foreground(fill).Render(strings.Repeat("█", filled)) +
		lipgloss.NewStyle().Foreground(track).Render(strings.Repeat("░", width-filled))
}

// renderSparkline renders a Unicode eighth-block sparkline series.
func renderSparkline(values []int64, width int, color, track lipgloss.Color) string {
	if len(values) == 0 || width <= 0 {
		return ""
	}
	blocks := []rune{'▁', '▂', '▃', '▄', '▅', '▆', '▇', '█'}

	// Downsample or take trailing window if needed.
	series := values
	if len(series) > width {
		series = series[len(series)-width:]
	}

	var maxVal int64
	for _, v := range series {
		if v > maxVal {
			maxVal = v
		}
	}

	var sb strings.Builder
	for _, v := range series {
		if v <= 0 || maxVal == 0 {
			sb.WriteString(lipgloss.NewStyle().Foreground(track).Render("▁"))
			continue
		}
		idx := int(float64(v) / float64(maxVal) * float64(len(blocks)-1))
		if idx < 0 {
			idx = 0
		}
		if idx >= len(blocks) {
			idx = len(blocks) - 1
		}
		sb.WriteString(lipgloss.NewStyle().Foreground(color).Render(string(blocks[idx])))
	}
	return sb.String()
}

// truncateRight truncates plain text to max runes with an ellipsis.
func truncateRight(s string, max int) string {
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

// truncateMiddle shortens file paths preserving the start and tail.
func truncateMiddle(s string, max int) string {
	if max <= 0 {
		return ""
	}
	r := []rune(s)
	if len(r) <= max {
		return s
	}
	if max <= 6 {
		return string(r[:max])
	}
	head := max/2 - 2
	tail := max - head - 3
	if tail < 1 {
		tail = 1
	}
	return string(r[:head]) + "..." + string(r[len(r)-tail:])
}

// padRightVisual pads a possibly ANSI-styled string to a visual column width.
func padRightVisual(s string, width int) string {
	w := lipgloss.Width(s)
	if w >= width {
		return s
	}
	return s + strings.Repeat(" ", width-w)
}

func tierBadge(t Theme, tier engine.Tier) string {
	switch tier {
	case engine.TierDeep:
		return t.bold(t.Warning).Render("deep")
	case engine.TierDanger:
		return t.bold(t.Danger).Render("danger")
	case engine.TierIgnored:
		return t.bold(t.Accent).Render("ignored")
	default:
		return t.fg(t.Success).Render("safe")
	}
}

func tierColor(t Theme, tier engine.Tier) lipgloss.Color {
	switch tier {
	case engine.TierDeep:
		return t.Warning
	case engine.TierDanger:
		return t.Danger
	case engine.TierIgnored:
		return t.Accent
	default:
		return t.Success
	}
}

func projectDisplayName(p engine.Project) string {
	return engine.SmartProjectName(p, nil)
}

func categoryLabel(c engine.Category) string {
	if c == "" {
		return "ALL"
	}
	return strings.ToUpper(string(c))
}
