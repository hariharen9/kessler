package tui

import (
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/charmbracelet/lipgloss"
	"github.com/hariharen9/kessler/engine"
)

func (m UIModel) viewCleaning() string {
	t := m.theme
	ratio := 0.0
	if m.totalToClean > 0 {
		ratio = float64(m.cleanedCount) / float64(m.totalToClean)
	}
	mode := "Safely moving debris to Trash Bin..."
	barCol := t.Success
	if m.permanent {
		mode = "Permanently deleting debris (no undo)..."
		barCol = t.Danger
	}
	w := minInt(64, maxInt(42, m.effectiveWidth()-6))
	content := fmt.Sprintf(
		"%s  %s\n\n  %s\n\n  %s  [%d/%d]   Freed: %s\n\n  %s",
		m.spinner.View(),
		t.bold(t.Text).Render("Sweeping orbit..."),
		t.fg(t.Subtext).Render(mode),
		renderBar(ratio, w-26, barCol, t.BarTrack),
		m.cleanedCount,
		m.totalToClean,
		t.bold(t.Success).Render(engine.FormatBytes(m.freedSpace)),
		t.fg(t.Muted).Render(truncateMiddle(m.currentCleaning, w-8)),
	)
	return lipgloss.Place(m.effectiveWidth(), m.effectiveHeight(), lipgloss.Center, lipgloss.Center, t.card(w, barCol).Render(content))
}

func (m UIModel) viewConfirmNuke() string {
	t := m.theme
	items, total := m.selectedItems()
	body := fmt.Sprintf(
		"%s\n\n"+
			"  You are about to PERMANENTLY DELETE:\n\n"+
			"  • %d artifact(s) across %d project(s)\n"+
			"  • Total size: %s\n\n"+
			"  %s\n\n"+
			"  %s",
		t.bold(t.Danger).Render("☢  CONFIRM PERMANENT DELETE"),
		len(items),
		len(m.selected),
		t.bold(t.Danger).Render(engine.FormatBytes(total)),
		t.fg(t.Warning).Render("This bypasses the OS Trash and CANNOT be undone."),
		t.fg(t.Muted).Render("Press y to confirm  •  n / esc to cancel"),
	)
	return lipgloss.Place(m.effectiveWidth(), m.effectiveHeight(), lipgloss.Center, lipgloss.Center, t.modal(minInt(58, m.effectiveWidth()-4), t.Danger).Render(body))
}

func (m UIModel) viewConfirmActive() string {
	t := m.theme
	var list strings.Builder
	for path, procs := range m.activeProjects {
		list.WriteString("  " + t.bold(t.Text).Render(filepath.Base(path)) + "\n")
		for _, p := range procs {
			list.WriteString(fmt.Sprintf("    └─ %s (PID %d)\n", p.Name, p.PID))
		}
	}
	body := fmt.Sprintf(
		"%s\n\n"+
			"  Running processes detected in selected project(s):\n\n%s\n"+
			"  Cleaning active projects may interrupt dev servers or builds.\n\n"+
			"  %s",
		t.bold(t.Warning).Render("⚠  ACTIVE PROJECTS DETECTED"),
		list.String(),
		t.fg(t.Muted).Render("Press y to proceed anyway  •  n / esc to cancel"),
	)
	return lipgloss.Place(m.effectiveWidth(), m.effectiveHeight(), lipgloss.Center, lipgloss.Center, t.modal(minInt(62, m.effectiveWidth()-4), t.Warning).Render(body))
}

func (m UIModel) viewConfirmGlobal() string {
	t := m.theme
	var list strings.Builder
	var total int64
	hasCaution := false
	for idx, sel := range m.globalSelected {
		if sel && idx < len(m.globalCaches) {
			c := m.globalCaches[idx]
			total += c.Size
			warn := ""
			if c.Caution {
				warn = " ⚠"
				hasCaution = true
			}
			list.WriteString(fmt.Sprintf("  • %s (%s)%s\n    → %s\n", c.Name, engine.FormatBytes(c.Size), warn, t.fg(t.Accent).Render(c.CleanCommand)))
		}
	}
	note := "Caches will be rebuilt automatically on next install/build."
	if hasCaution {
		note = "Selection includes ⚠ caution items (models/VMs/stores) requiring re-download."
	}
	body := fmt.Sprintf(
		"%s\n\n%s\n  Total: %s\n\n  %s\n\n  %s",
		t.bold(t.Warning).Render("⚠  CONFIRM GLOBAL CLEAN"),
		list.String(),
		t.bold(t.Warning).Render(engine.FormatBytes(total)),
		t.fg(t.Subtext).Render(note),
		t.fg(t.Muted).Render("Press y to confirm  •  n / esc to cancel"),
	)
	return lipgloss.Place(m.effectiveWidth(), m.effectiveHeight(), lipgloss.Center, lipgloss.Center, t.modal(minInt(68, m.effectiveWidth()-4), t.Warning).Render(body))
}

func (m UIModel) viewConfirmFallback() string {
	t := m.theme
	body := fmt.Sprintf(
		"%s\n\n"+
			"  OS Trash rejected %d item(s) (often due to cross-volume moves or permissions).\n\n"+
			"  %s\n\n"+
			"  %s",
		t.bold(t.Danger).Render("⚠  OS TRASH FAILED"),
		len(m.failedTrashItems),
		t.fg(t.Warning).Render("Permanently delete those remaining item(s)? (No undo!)"),
		t.fg(t.Muted).Render("Press y to permanently delete  •  n / esc to skip"),
	)
	return lipgloss.Place(m.effectiveWidth(), m.effectiveHeight(), lipgloss.Center, lipgloss.Center, t.modal(minInt(64, m.effectiveWidth()-4), t.Danger).Render(body))
}

func (m UIModel) viewPreviewModal() string {
	t := m.theme
	filtered := m.getFilteredProjects()
	if len(filtered) == 0 || m.cursor >= len(filtered) {
		return ""
	}
	proj := filtered[m.cursor]

	modalW := minInt(114, maxInt(74, int(float64(m.effectiveWidth())*0.92)))
	modalH := minInt(32, maxInt(16, int(float64(m.effectiveHeight())*0.80)))
	paneW := (modalW - 9) / 2

	names := engine.BuildDisplayNames(filtered, m.scanPaths)
	var left strings.Builder
	left.WriteString(t.bold(t.Text).Render("ARTIFACTS — "+truncateRight(names[proj.Path], paneW-14)) + "\n\n")
	for i, a := range proj.Artifacts {
		ptr := " "
		if i == m.previewCursor {
			ptr = t.bold(t.Primary).Render("›")
		}
		chk := " "
		if m.isArtifactSelected(proj.Path, a) {
			chk = "x"
		}
		label := a.RelPath
		if label == "" {
			label = filepath.Base(a.Path)
		}
		name := padRightVisual(lipgloss.NewStyle().Foreground(tierColor(t, a.Tier)).Render(truncateRight(label, paneW-24)), paneW-24)
		line := fmt.Sprintf("%s [%s] %s %9s %s", ptr, chk, name, engine.FormatBytes(a.Size), tierBadge(t, a.Tier))
		if i == m.previewCursor {
			line = lipgloss.NewStyle().Background(t.Surface).Render(padRightVisual(line, paneW))
		}
		left.WriteString(line + "\n")
	}

	var right strings.Builder
	if m.previewCursor < len(proj.Artifacts) {
		art := proj.Artifacts[m.previewCursor]
		right.WriteString(t.bold(t.Text).Render("QUICK-LOOK: "+truncateRight(filepath.Base(art.Path), paneW-14)) + "\n\n")
		right.WriteString(renderFileTree(art.Path, modalH-8, t))
	}

	leftPane := lipgloss.NewStyle().Width(paneW).Padding(0, 1).Render(left.String())
	rightPane := lipgloss.NewStyle().Width(paneW).Padding(0, 1).
		Border(lipgloss.NormalBorder(), false, false, false, true).
		BorderForeground(t.BorderDim).
		Render(right.String())

	footer := t.fg(t.Muted).Italic(true).Render("↑/↓ navigate  •  space toggle individual artifact  •  p / esc close")
	box := t.modal(modalW, t.Border).Render(lipgloss.JoinHorizontal(lipgloss.Top, leftPane, rightPane) + "\n\n" + footer)
	return lipgloss.Place(m.effectiveWidth(), m.effectiveHeight(), lipgloss.Center, lipgloss.Center, box)
}

func (m UIModel) viewHelpModal() string {
	t := m.theme
	rows := [][2]string{
		{"1-5 / Tab / S-Tab", "Switch tabs"},
		{"↑/↓ or j/k", "Move cursor (PgUp/PgDn to jump)"},
		{"Space", "Select project (or artifact inside Inspector)"},
		{"a", "Select / deselect all visible projects"},
		{"e", "Select all projects in focused ecosystem"},
		{"S", fmt.Sprintf("Select stale projects (>%d days untouched)", m.staleDays)},
		{"t", "Projects: Safe ↔ Deep  |  Launchpad: Open terminal"},
		{"c", "Cycle category filter (All/Cache/Deps/Build/Temp)"},
		{"i", "Toggle .gitignore'd directories"},
		{"s", "Cycle sort (Size / Name / Age / Ecosystem)"},
		{"/", "Search projects by name, path, or ecosystem"},
		{"p", "Open Quick-Look Artifact Inspector"},
		{"Enter", "Move selected items to OS Trash"},
		{"X", "Permanently delete selected (confirmation required)"},
		{"o / f", "Launchpad: Open in editor / reveal in file manager"},
		{"r", "Rescan current tab"},
		{"T", "Cycle color theme (nebula/nord/dracula/catppuccin/tokyo)"},
		{"? / q", "Toggle help / quit"},
	}

	var sb strings.Builder
	sb.WriteString(t.bold(t.Text).Render("KEYBOARD SHORTCUTS") + "\n\n")
	for _, r := range rows {
		sb.WriteString(fmt.Sprintf("  %s  %s\n",
			padRightVisual(t.bold(t.Accent).Render(r[0]), 22),
			t.fg(t.Subtext).Render(r[1])))
	}
	sb.WriteString("\n" + t.fg(t.Muted).Render("  Press ?, esc, or enter to close"))
	return lipgloss.Place(m.effectiveWidth(), m.effectiveHeight(), lipgloss.Center, lipgloss.Center, t.modal(minInt(76, m.effectiveWidth()-4), t.Border).Render(sb.String()))
}

func renderFileTree(root string, maxLines int, t Theme) string {
	info, err := os.Lstat(root)
	if err != nil {
		return t.fg(t.Muted).Render("(unreadable)")
	}
	if !info.IsDir() {
		return fmt.Sprintf("%s  (%s)", t.fg(t.Text).Render(filepath.Base(root)), engine.FormatBytes(info.Size()))
	}

	var sb strings.Builder
	const maxDepth = 3
	const maxPerDir = 14
	lines := 0

	var walk func(path string, depth int, prefix string)
	walk = func(path string, depth int, prefix string) {
		if depth > maxDepth || lines >= maxLines-1 {
			return
		}
		entries, err := os.ReadDir(path)
		if err != nil {
			return
		}
		sort.Slice(entries, func(i, j int) bool {
			if entries[i].IsDir() != entries[j].IsDir() {
				return entries[i].IsDir()
			}
			return entries[i].Name() < entries[j].Name()
		})

		for i, e := range entries {
			if lines >= maxLines-1 {
				sb.WriteString(prefix + t.fg(t.Muted).Render("└── ... (truncated)\n"))
				lines++
				return
			}
			if i >= maxPerDir {
				sb.WriteString(prefix + t.fg(t.Muted).Render(fmt.Sprintf("└── ... (%d more)\n", len(entries)-maxPerDir)))
				lines++
				return
			}
			last := i == len(entries)-1 || i == maxPerDir-1
			conn := "├── "
			nextPrefix := prefix + "│   "
			if last {
				conn = "└── "
				nextPrefix = prefix + "    "
			}
			name := e.Name()
			if e.IsDir() {
				sb.WriteString(prefix + t.fg(t.Muted).Render(conn) + t.bold(t.Primary).Render(name+"/") + "\n")
				lines++
				if depth < maxDepth {
					walk(filepath.Join(path, name), depth+1, nextPrefix)
				}
			} else {
				sz := ""
				if fi, err := e.Info(); err == nil {
					sz = t.fg(t.Muted).Render(" " + engine.FormatBytes(fi.Size()))
				}
				sb.WriteString(prefix + t.fg(t.Muted).Render(conn) + t.fg(t.Subtext).Render(name) + sz + "\n")
				lines++
			}
		}
	}
	walk(root, 1, "")
	return sb.String()
}
