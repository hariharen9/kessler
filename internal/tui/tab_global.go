package tui

import (
	"fmt"
	"strings"

	"github.com/charmbracelet/lipgloss"
	"github.com/hariharen9/kessler/engine"
)

func (m UIModel) viewGlobalTab() string {
	t := m.theme
	w := maxInt(50, m.effectiveWidth()-4)

	var sb strings.Builder
	sb.WriteString(" " + t.bold(t.Text).Render("GLOBAL CACHES, CONTAINERS & MODELS") + "\n")
	sb.WriteString(" " + t.fg(t.Muted).Italic(true).Render("Shared system resources — cleaning affects all projects on this machine.") + "\n\n")

	if m.globalCleaning {
		sb.WriteString(fmt.Sprintf("  %s  %s\n", m.spinner.View(), t.bold(t.Warning).Render("Cleaning selected global caches...")))
		return sb.String()
	}

	if m.globalScanning {
		ratio := 0.0
		if m.globalTotal > 0 {
			ratio = float64(m.globalProcessed) / float64(m.globalTotal)
		}
		sb.WriteString(fmt.Sprintf("  %s  Scanning caches... %s [%d/%d]\n\n",
			m.spinner.View(),
			renderBar(ratio, 30, t.Primary, t.BarTrack),
			m.globalProcessed, m.globalTotal))
		sb.WriteString(fmt.Sprintf("  Checking : %s\n", t.fg(t.Accent).Render(m.globalCurrentCache)))
		sb.WriteString(fmt.Sprintf("  Found    : %s\n", t.bold(t.Danger).Render(engine.FormatBytes(m.globalTotalSize))))
		return sb.String()
	}

	if len(m.globalCaches) == 0 {
		sb.WriteString("  " + t.fg(t.Success).Render("No global caches detected. System is spotless!") + "\n")
		return sb.String()
	}

	var maxSize, totalSize, selSize int64
	selCount := 0
	for i, c := range m.globalCaches {
		totalSize += c.Size
		if c.Size > maxSize {
			maxSize = c.Size
		}
		if m.globalSelected[i] {
			selSize += c.Size
			selCount++
		}
	}

	sb.WriteString(fmt.Sprintf("  Found %d caches • Total: %s • Selected: %s (%d)\n\n",
		len(m.globalCaches),
		t.bold(t.Danger).Render(engine.FormatBytes(totalSize)),
		t.bold(t.Success).Render(engine.FormatBytes(selSize)),
		selCount))

	visible := maxInt(6, m.effectiveHeight()-15)
	start := m.globalCursor - visible/2
	if start < 0 {
		start = 0
	}
	end := minInt(len(m.globalCaches), start+visible)

	for i := start; i < end; i++ {
		c := m.globalCaches[i]
		isCursor := i == m.globalCursor
		ptr := " "
		if isCursor {
			ptr = t.bold(t.Primary).Render("›")
		}
		chk := " "
		if m.globalSelected[i] {
			chk = "x"
		}
		ratio := 0.0
		if maxSize > 0 {
			ratio = float64(c.Size) / float64(maxSize)
		}
		bar := renderBar(ratio, 10, t.Primary, t.BarTrack)

		catCol := t.Muted
		if c.Caution {
			catCol = t.Warning
		}
		catLabel := padRightVisual(lipgloss.NewStyle().Foreground(catCol).Render(string(c.Category)), 15)
		caution := ""
		if c.Caution {
			caution = t.bold(t.Warning).Render(" ⚠")
		}

		name := padRightVisual(truncateRight(c.Name, 17), 17)
		if m.globalSelected[i] {
			name = t.bold(t.Success).Render(name)
		} else if isCursor {
			name = t.bold(t.Text).Render(name)
		}

		line := fmt.Sprintf(" %s [%s] %s %s %s %s %9s%s", ptr, chk, c.Icon, name, catLabel, bar, engine.FormatBytes(c.Size), caution)
		if isCursor {
			line = lipgloss.NewStyle().Background(t.Surface).Render(padRightVisual(line, w))
		}
		sb.WriteString(line + "\n")
	}

	// Details card for focused cache
	if m.globalCursor < len(m.globalCaches) {
		c := m.globalCaches[m.globalCursor]
		var det strings.Builder
		det.WriteString(t.bold(t.Text).Render(c.Name) + "  " + t.fg(t.Muted).Render(c.Description) + "\n")
		det.WriteString(t.fg(t.Muted).Render("Command : ") + t.fg(t.Accent).Render(c.CleanCommand))
		if c.Caution && c.CautionNote != "" {
			det.WriteString("\n" + t.bold(t.Warning).Render("⚠ Caution: ") + t.fg(t.Warning).Render(c.CautionNote))
		}
		sb.WriteString("\n" + t.card(minInt(w, 92), t.BorderDim).Render(det.String()))
	}

	return sb.String()
}
