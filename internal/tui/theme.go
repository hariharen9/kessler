package tui

import (
	"fmt"
	"strings"

	"github.com/charmbracelet/lipgloss"
	"github.com/hariharen9/kessler/engine"
)

// Theme is the palette for the whole dashboard. Surfaces are painted, so every theme looks the same
// whatever the terminal's own background is.
type Theme struct {
	Name string

	Base   lipgloss.Color // the page
	Panel  lipgloss.Color // bars, side panel and dialogs
	Raised lipgloss.Color // the focused row and the action bar
	Line   lipgloss.Color // gauge tracks and borders

	Text    lipgloss.Color
	Subtext lipgloss.Color
	Muted   lipgloss.Color

	Primary lipgloss.Color // focus, keys and the disk
	Debris  lipgloss.Color // anything that can be cleaned
	Success lipgloss.Color // picked or cleaned
	Warning lipgloss.Color
	Danger  lipgloss.Color // only for what cannot be undone, and for errors
}

var themes = []Theme{
	{
		Name: "nebula",
		Base: "#0F1526", Panel: "#172036", Raised: "#263354", Line: "#2F3C5E",
		Text: "#E8ECF6", Subtext: "#B4BED6", Muted: "#7D89AA",
		Primary: "#7DB8FF", Debris: "#FF9D5C", Success: "#63D4A4", Warning: "#F0C04F", Danger: "#FF6577",
	},
	{
		Name: "nord",
		Base: "#2E3440", Panel: "#363D4B", Raised: "#465064", Line: "#505B70",
		Text: "#ECEFF4", Subtext: "#D8DEE9", Muted: "#949EB3",
		Primary: "#88C0D0", Debris: "#E09A7F", Success: "#A3BE8C", Warning: "#EBCB8B", Danger: "#E07F89",
	},
	{
		Name: "dracula",
		Base: "#282A36", Panel: "#303342", Raised: "#454860", Line: "#50546E",
		Text: "#F8F8F2", Subtext: "#D5D7E0", Muted: "#939BC4",
		Primary: "#BD93F9", Debris: "#FFB86C", Success: "#50FA7B", Warning: "#F1FA8C", Danger: "#FF6E6E",
	},
	{
		Name: "catppuccin",
		Base: "#1E1E2E", Panel: "#27283A", Raised: "#3B3C54", Line: "#484A62",
		Text: "#CDD6F4", Subtext: "#BAC2DE", Muted: "#8D92AE",
		Primary: "#CBA6F7", Debris: "#FAB387", Success: "#A6E3A1", Warning: "#F9E2AF", Danger: "#F38BA8",
	},
	{
		Name: "tokyo",
		Base: "#1A1B26", Panel: "#222433", Raised: "#303756", Line: "#3E4569",
		Text: "#C8D1F8", Subtext: "#A9B1D6", Muted: "#7C84AD",
		Primary: "#7AA2F7", Debris: "#FF9E64", Success: "#9ECE6A", Warning: "#E0AF68", Danger: "#F7768E",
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

func fg(c lipgloss.Color, s string) string {
	return lipgloss.NewStyle().Foreground(c).Render(s)
}

func bold(c lipgloss.Color, s string) string {
	return lipgloss.NewStyle().Bold(true).Foreground(c).Render(s)
}

// blend mixes two hex colors. amount 0 gives a, 1 gives b.
func blend(a, b lipgloss.Color, amount float64) lipgloss.Color {
	amount = min(1, max(0, amount))
	var ar, ag, ab, br, bg, bb int
	if n, _ := fmt.Sscanf(string(a), "#%02x%02x%02x", &ar, &ag, &ab); n != 3 {
		return a
	}
	if n, _ := fmt.Sscanf(string(b), "#%02x%02x%02x", &br, &bg, &bb); n != 3 {
		return a
	}
	mix := func(x, y int) int { return x + int(float64(y-x)*amount) }
	return lipgloss.Color(fmt.Sprintf("#%02X%02X%02X", mix(ar, br), mix(ag, bg), mix(ab, bb)))
}

var ecosystemColors = map[string]lipgloss.Color{
	"Node.js / JS Ecosystem": "#8FCB4B",
	"Astro":                  "#F98A3C",
	"Docusaurus":             "#4CC97A",
	"Nx":                     "#4FBDF0",
	"Remix / React Router":   "#7FB0FA",
	"Python":                 "#5E9BF5",
	"Rust":                   "#F2925A",
	"Go":                     "#35BFD6",
	"Java / JVM":             "#E9A23B",
	"Android":                "#62D98C",
	"PHP":                    "#939BF5",
	"Ruby":                   "#F2657C",
	".NET / C#":              "#B47CF5",
	"Elixir":                 "#C595F7",
	"Clojure":                "#4FD1A0",
	"Cloud / IaC":            "#A999F7",
	"Swift / iOS":            "#F98694",
	"Unreal Engine":          "#A3B1C6",
	"Unity":                  "#C3CEDF",
	"Godot":                  "#5AAFE8",
	"R":                      "#75A9F9",
	"Julia":                  "#C98BE8",
	"LaTeX":                  "#3FC1B0",
	"Scala":                  "#F0686B",
	"Haskell":                "#A78BEA",
	"Zig":                    "#F5BE3D",
	"Flutter / Dart":         "#55C4F5",
	"C / C++":                "#6FA3EE",
	"OCaml":                  "#F0A052",
	"OS & Editor Caches":     "#A3B1C6",
}

func ecosystemColor(projectType string) lipgloss.Color {
	if c, ok := ecosystemColors[projectType]; ok {
		return c
	}
	return "#A3B1C6"
}

// cacheKinds names the shared-cache categories in plain words.
var cacheKinds = map[engine.CacheCategory]struct {
	label string
	color lipgloss.Color
}{
	engine.CachePackageManager: {"Packages", "#7FB0FA"},
	engine.CacheBuild:          {"Build cache", "#F2925A"},
	engine.CacheIDE:            {"Editor", "#C595F7"},
	engine.CacheContainer:      {"Containers", "#35BFD6"},
	engine.CacheAIModel:        {"AI models", "#F5BE3D"},
	engine.CacheSimulator:      {"Simulators", "#62D98C"},
}

func cacheKind(c engine.CacheCategory) (label string, color lipgloss.Color) {
	if k, ok := cacheKinds[c]; ok {
		return k.label, k.color
	}
	return string(c), "#A3B1C6"
}

func categoryLabel(c engine.Category) string {
	switch c {
	case engine.CategoryCache:
		return "Caches"
	case engine.CategoryDeps:
		return "Dependencies"
	case engine.CategoryBuild:
		return "Builds"
	case engine.CategoryTemp:
		return "Temp files"
	default:
		return "All kinds"
	}
}

func tierColor(t Theme, tier engine.Tier) lipgloss.Color {
	switch tier {
	case engine.TierDeep:
		return t.Warning
	case engine.TierDanger:
		return t.Danger
	case engine.TierIgnored:
		return t.Primary
	default:
		return t.Subtext
	}
}
