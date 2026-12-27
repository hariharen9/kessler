package tui

import (
	"fmt"
	"strings"

	"github.com/charmbracelet/lipgloss"
	"github.com/hariharen9/kessler/engine"
	"github.com/hariharen9/kessler/internal/platform"
)

func (m UIModel) viewLaunchpadTab() string {
	t := m.theme
	w := maxInt(50, m.effectiveWidth()-4)
	filtered := m.getFilteredProjects()

	editorName, ok := platform.DetectEditor(m.editor)
	if !ok {
		editorName = "none detected"
	}

	var sb strings.Builder
	sb.WriteString(" " + t.bold(t.Text).Render("PROJECT LAUNCHPAD") + "  " +
		t.fg(t.Muted).Render("(editor: "+editorName+")") + "\n")
	sb.WriteString(" " + m.search.View() + "\n\n")

	if len(filtered) == 0 {
		sb.WriteString("  " + t.fg(t.Muted).Render("No projects match your filter.") + "\n")
		return sb.String()
	}

	cursor := m.cursor
	if cursor >= len(filtered) {
		cursor = len(filtered) - 1
	}

	visible := maxInt(6, m.effectiveHeight()-14)
	start := cursor - visible/2
	if start < 0 {
		start = 0
	}
	end := minInt(len(filtered), start+visible)

	nameCol := minInt(32, maxInt(16, w/3))
	pathCol := maxInt(16, w-nameCol-34)

	names := engine.BuildDisplayNames(filtered, m.scanPaths)
	for i := start; i < end; i++ {
		p := filtered[i]
		isCursor := i == cursor
		ptr := " "
		if isCursor {
			ptr = t.bold(t.Primary).Render("›")
		}
		name := padRightVisual(truncateRight(names[p.Path], nameCol), nameCol)
		if isCursor {
			name = t.bold(t.Primary).Render(name)
		} else {
			name = t.fg(t.Text).Render(name)
		}
		line := fmt.Sprintf(" %s %s %s %5s %9s  %s",
			ptr,
			ecosystemChip(p.Type),
			name,
			t.fg(t.Muted).Render(engine.FormatAgeCompact(p.LastModTime)),
			t.fg(t.Subtext).Render(engine.FormatBytes(p.TotalSize)),
			t.fg(t.Muted).Render(truncateMiddle(p.Path, pathCol)),
		)
		if isCursor {
			line = lipgloss.NewStyle().Background(t.Surface).Render(padRightVisual(line, w))
		}
		sb.WriteString(line + "\n")
	}

	return sb.String()
}
