package tui

import (
	"fmt"
	"strings"

	"github.com/charmbracelet/lipgloss"
)

var tabLabels = []string{
	"1 Projects",
	"2 Caches",
	"3 Doctor",
	"4 History",
	"5 Launchpad",
}

func (m UIModel) renderHeader() string {
	t := m.theme
	w := m.effectiveWidth()
	brand := t.pill("🛰  KESSLER", t.Text, t.Primary)

	var modePills []string
	if m.includeDeep {
		modePills = append(modePills, t.pill("DEEP", lipgloss.Color("#0F172A"), t.Warning))
	} else {
		modePills = append(modePills, t.pill("SAFE", lipgloss.Color("#0F172A"), t.Success))
	}
	if m.showIgnored {
		modePills = append(modePills, t.pill("+IGN", lipgloss.Color("#0F172A"), t.Accent))
	}
	if m.categoryFilter != "" {
		modePills = append(modePills, t.pill(categoryLabel(m.categoryFilter), t.Text, t.Info))
	}

	themeChip := t.fg(t.Muted).Render("theme:" + t.Name)
	topLeft := lipgloss.JoinHorizontal(lipgloss.Center, append([]string{brand, "  "}, joinPills(modePills)...)...)
	gap := w - lipgloss.Width(topLeft) - lipgloss.Width(themeChip) - 2
	if gap < 1 {
		gap = 1
	}
	topRow := " " + topLeft + strings.Repeat(" ", gap) + themeChip

	// Build uniform-height tab items with a seamless bottom underline bar.
	spacer := lipgloss.NewStyle().
		Border(lipgloss.NormalBorder(), false, false, true, false).
		BorderForeground(t.BorderDim).
		Render(" ")

	var tabItems []string
	for i, label := range tabLabels {
		text := label
		switch tabIndex(i) {
		case tabProjects:
			if n := len(m.getFilteredProjects()); n > 0 {
				text = fmt.Sprintf("%s (%d)", label, n)
			}
		case tabGlobal:
			if len(m.globalCaches) > 0 {
				text = fmt.Sprintf("%s (%d)", label, len(m.globalCaches))
			}
		case tabDoctor:
			count := 0
			for _, tc := range m.toolchains {
				count += len(tc.UnusedVersions)
			}
			if count > 0 {
				text = fmt.Sprintf("%s (%d)", label, count)
			}
		}

		style := lipgloss.NewStyle().
			Border(lipgloss.NormalBorder(), false, false, true, false).
			Padding(0, 1)
		if tabIndex(i) == m.activeTab {
			style = style.Bold(true).Foreground(t.Text).Background(t.Surface).BorderForeground(t.Primary)
		} else {
			style = style.Foreground(t.Muted).BorderForeground(t.BorderDim)
		}

		if i > 0 {
			tabItems = append(tabItems, spacer)
		}
		tabItems = append(tabItems, style.Render(text))
	}

	tabStrip := lipgloss.JoinHorizontal(lipgloss.Bottom, tabItems...)
	usedW := lipgloss.Width(tabStrip)
	fillW := w - usedW - 2
	if fillW > 0 {
		filler := lipgloss.NewStyle().
			Border(lipgloss.NormalBorder(), false, false, true, false).
			BorderForeground(t.BorderDim).
			Render(strings.Repeat(" ", fillW))
		tabStrip = lipgloss.JoinHorizontal(lipgloss.Bottom, tabStrip, filler)
	}
	tabRow := lipgloss.NewStyle().PaddingLeft(1).Render(tabStrip)

	return topRow + "\n" + tabRow + "\n\n"
}

func joinPills(pills []string) []string {
	out := make([]string, 0, len(pills)*2)
	for i, p := range pills {
		if i > 0 {
			out = append(out, " ")
		}
		out = append(out, p)
	}
	return out
}

func (m UIModel) renderFooter(hints string) string {
	t := m.theme
	var sb strings.Builder
	if m.toast != "" {
		col := t.Success
		prefix := "✓ "
		if m.toastErr {
			col = t.Danger
			prefix = "✗ "
		}
		sb.WriteString(" " + lipgloss.NewStyle().Bold(true).Foreground(col).Render(prefix+m.toast) + "\n")
	}
	sb.WriteString(" " + t.fg(t.Muted).Render(truncateRight(hints, maxInt(20, m.effectiveWidth()-2))))
	return sb.String()
}

func (m UIModel) effectiveWidth() int {
	if m.width <= 0 {
		return 110
	}
	return m.width
}

func (m UIModel) effectiveHeight() int {
	if m.height <= 0 {
		return 34
	}
	return m.height
}

func maxInt(a, b int) int {
	if a > b {
		return a
	}
	return b
}

func minInt(a, b int) int {
	if a < b {
		return a
	}
	return b
}
