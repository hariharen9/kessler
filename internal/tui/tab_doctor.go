package tui

import (
	"fmt"
	"strings"

	"github.com/charmbracelet/lipgloss"
	"github.com/hariharen9/kessler/engine"
)

type doctorRow struct {
	manager  string
	name     string
	version  engine.ToolchainVersion
	active   string
	reclaim  int64
}

func (m UIModel) viewDoctorTab() string {
	t := m.theme
	w := maxInt(50, m.effectiveWidth()-4)

	var sb strings.Builder
	sb.WriteString(" " + t.bold(t.Text).Render("ENVIRONMENTAL DOCTOR") + "\n")
	sb.WriteString(" " + t.fg(t.Muted).Italic(true).Render("Cross-references installed toolchains against version pins in your scanned projects.") + "\n\n")

	if m.doctorScanning {
		sb.WriteString(fmt.Sprintf("  %s  %s\n", m.spinner.View(), t.fg(t.Subtext).Render("Auditing nvm, fnm, rustup, pyenv, rbenv, SDKMAN, asdf, mise...")))
		return sb.String()
	}

	var rows []doctorRow
	var maxSize, grandTotal int64
	for _, tc := range m.toolchains {
		grandTotal += tc.Reclaimable
		for _, v := range tc.UnusedVersions {
			if v.Size > maxSize {
				maxSize = v.Size
			}
			rows = append(rows, doctorRow{
				manager: tc.Manager,
				name:    tc.Name,
				version: v,
				active:  tc.ActiveVersion,
				reclaim: tc.Reclaimable,
			})
		}
	}

	if len(rows) == 0 {
		sb.WriteString("  " + t.fg(t.Success).Render("All detected toolchains look active (or no version managers found).") + "\n")
		return sb.String()
	}

	sb.WriteString(fmt.Sprintf("  Found %d unused version(s) across %d manager(s) • Reclaimable: %s\n\n",
		len(rows), len(m.toolchains), t.bold(t.Warning).Render(engine.FormatBytes(grandTotal))))

	visible := maxInt(6, m.effectiveHeight()-15)
	cursor := m.doctorCursor
	if cursor >= len(rows) {
		cursor = len(rows) - 1
	}
	start := cursor - visible/2
	if start < 0 {
		start = 0
	}
	end := minInt(len(rows), start+visible)

	for i := start; i < end; i++ {
		r := rows[i]
		isCursor := i == cursor
		ptr := " "
		if isCursor {
			ptr = t.bold(t.Primary).Render("›")
		}
		ratio := 0.0
		if maxSize > 0 {
			ratio = float64(r.version.Size) / float64(maxSize)
		}
		bar := renderBar(ratio, 10, t.Warning, t.BarTrack)
		mgr := padRightVisual(t.fg(t.Accent).Render(r.manager), 8)
		ver := padRightVisual(truncateRight(r.version.Name, 26), 26)
		line := fmt.Sprintf(" %s %s %s %s %9s  %s",
			ptr, mgr, ver, bar, engine.FormatBytes(r.version.Size), t.fg(t.Muted).Render(r.version.UninstallCmd))
		if isCursor {
			line = lipgloss.NewStyle().Background(t.Surface).Render(padRightVisual(line, w))
		}
		sb.WriteString(line + "\n")
	}

	if cursor >= 0 && cursor < len(rows) {
		r := rows[cursor]
		var det strings.Builder
		det.WriteString(t.bold(t.Text).Render(r.name+" ("+r.manager+")") + " — " + t.fg(t.Subtext).Render(r.version.Name) + "\n")
		det.WriteString(t.fg(t.Muted).Render("Path    : ") + t.fg(t.Subtext).Render(r.version.Path) + "\n")
		if r.active != "" {
			det.WriteString(t.fg(t.Muted).Render("Active  : ") + t.fg(t.Success).Render(truncateRight(r.active, 60)) + "\n")
		}
		det.WriteString(t.fg(t.Muted).Render("Remove  : ") + t.fg(t.Accent).Render(r.version.UninstallCmd))
		sb.WriteString("\n" + t.card(minInt(w, 94), t.BorderDim).Render(det.String()))
	}

	return sb.String()
}
