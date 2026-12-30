package tui

import (
	"fmt"
	"strings"

	"github.com/charmbracelet/lipgloss"
	"github.com/hariharen9/kessler/engine"
	"github.com/muesli/termenv"
)

const (
	minWidth, minHeight = 48, 14
	sideWidth           = 42
	sideFrom            = 110 // the narrowest window that gets a side panel
)

// page is what a tab fills in. The frame around it is the same on every tab.
type page struct {
	main  []string
	side  []string
	tray  string // the line above the keys: where you are, or what you have picked
	raise bool   // tray holds an action, so make it stand out
	keys  []hint
}

// View always returns exactly height lines of width cells.
func (m UIModel) View() string {
	if m.state == stateQuitting {
		return ""
	}
	t := m.theme
	w, h := m.effectiveWidth(), m.effectiveHeight()
	if w < minWidth || h < minHeight {
		msg := fg(t.Subtext, fmt.Sprintf("Kessler needs at least %d×%d", minWidth, minHeight))
		return strings.Join(m.centered([]string{msg}, w, h), "\n")
	}

	var screen []string
	switch m.state {
	case stateScanning:
		screen = m.viewScanning(w, h)
	case stateCleaning:
		screen = m.viewCleaning(w, h)
	default:
		screen = m.frameTab(w, h)
		if box := m.openDialog(w, h); box != nil {
			boxW := lipgloss.Width(box[0])
			screen = overlay(dim(t, screen), box, (w-boxW)/2, max(0, (h-len(box))/2))
		}
	}
	if m.toast != "" {
		box := m.toastBox(w)
		screen = overlay(screen, box, w-lipgloss.Width(box[0])-2, h-len(box)-3)
	}
	return strings.Join(screen, "\n")
}

func (m UIModel) frameTab(w, h int) []string {
	t := m.theme
	bodyH := h - 4
	sideW := 0
	if w >= sideFrom {
		sideW = sideWidth + min(10, (w-sideFrom)/4)
	}
	mainW := w - 4
	if sideW > 0 {
		mainW = w - sideW - 5
	}

	var p page
	switch m.activeTab {
	case tabGlobal:
		p = m.viewGlobalTab(mainW, sideW, bodyH)
	case tabDoctor:
		p = m.viewDoctorTab(mainW, sideW, bodyH)
	case tabHistory:
		p = m.viewHistoryTab(w-4, bodyH)
	case tabLaunchpad:
		p = m.viewLaunchpadTab(mainW, sideW, bodyH)
	default:
		p = m.viewProjectsTab(mainW, sideW, bodyH)
	}
	if p.side == nil {
		sideW, mainW = 0, w-4
	}

	out := []string{m.navBar(w), paint("", t.Base, w)}
	side := block(p.side, t.Panel, sideW, bodyH, 2)
	for i := 0; i < bodyH; i++ {
		line := ""
		if i < len(p.main) {
			line = p.main[i]
		}
		line = "  " + fit(line, mainW)
		if sideW > 0 {
			line += "   " + side[i]
		}
		out = append(out, paint(line, t.Base, w))
	}

	trayBg := t.Base
	if p.raise {
		trayBg = t.Raised
	}
	return append(out, paint("  "+fit(p.tray, w-4), trayBg, w), m.keyBar(p.keys, w))
}

func (m UIModel) navBar(w int) string {
	t := m.theme
	counts := [tabCount]int{tabProjects: len(m.getFilteredProjects()), tabGlobal: len(m.globalCaches), tabDoctor: len(m.doctorRows())}
	names := [tabCount]string{"Projects", "Caches", "Doctor", "History", "Launchpad"}

	build := func(short bool) string {
		line := " " + bold(t.Primary, "◉") + " " + bold(t.Text, "Kessler") + "  "
		if short {
			line = " " + bold(t.Primary, "◉") + "  "
		}
		for i, name := range names {
			number := fmt.Sprintf("%d", i+1)
			if tabIndex(i) != m.activeTab {
				tab := " " + fg(t.Muted, number)
				if !short {
					tab += " " + fg(t.Subtext, name)
					if counts[i] > 0 {
						tab += " " + fg(t.Muted, fmt.Sprint(counts[i]))
					}
				}
				line += tab + "  "
				continue
			}
			tab := " " + fg(t.Primary, number) + " " + bold(t.Text, name)
			if counts[i] > 0 {
				tab += " " + fg(t.Muted, fmt.Sprint(counts[i]))
			}
			tab += " "
			if lipgloss.ColorProfile() == termenv.Ascii { // no background to mark it with
				tab = "[" + tab[1:len(tab)-1] + "]"
			}
			line += paint(tab, t.Base, lipgloss.Width(tab)) + " "
		}
		return line
	}

	line := build(false)
	if lipgloss.Width(line) > w {
		line = build(true)
	}
	where := fg(t.Muted, shorten(strings.Join(m.scanPaths, ", "), max(12, w-lipgloss.Width(line)-4))+" ")
	return paint(spread(line, where, w), t.Panel, w)
}

func (m UIModel) keyBar(keys []hint, w int) string {
	t := m.theme
	always := t.hints([]hint{{key: "?", label: "Help"}, {key: "q", label: "Quit"}}, w)
	return paint("  "+spread(t.hints(keys, w-lipgloss.Width(always)-8), always, w-4), t.Panel, w)
}

func (m UIModel) toastBox(w int) []string {
	t := m.theme
	tone, sign := t.Success, "✓"
	if m.toastErr {
		tone, sign = t.Danger, "!"
	}
	lines := wrap(m.toast, min(64, w-14))
	if len(lines) > 4 {
		lines = append(lines[:3], "…")
	}
	inner := 0
	for _, l := range lines {
		inner = max(inner, lipgloss.Width(l))
	}
	var out []string
	for i, l := range lines {
		lead := "    "
		if i == 0 {
			lead = "  " + bold(tone, sign) + " "
		}
		out = append(out, paint(lead+fg(t.Text, l), blend(t.Raised, tone, 0.12), inner+6))
	}
	return out
}

// centered puts lines in the middle of an otherwise empty screen.
func (m UIModel) centered(lines []string, w, h int) []string {
	out := make([]string, h)
	top := max(0, (h-len(lines))/2)
	for i := range out {
		line := ""
		if i >= top && i-top < len(lines) {
			line = lines[i-top]
			line = strings.Repeat(" ", max(0, (w-lipgloss.Width(line))/2)) + line
		}
		out[i] = paint(line, m.theme.Base, w)
	}
	return out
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

// --- Full-screen moments ---

func mapSize(w, h, textLines int) (int, int) {
	mapH := min(20, h-textLines)
	if mapH < 7 {
		return 0, 0
	}
	return min(w-4, mapH*5), mapH
}

func (m UIModel) viewScanning(w, h int) []string {
	t := m.theme
	var lines []string
	if mw, mh := mapSize(w, h, 12); mh > 0 {
		lines = append(m.sweep(mw, mh), "")
	}
	textW := min(76, w-6)
	folders := plural(m.scanDirsChecked, "folder", "folders")
	if s := m.scanElapsed.Seconds(); s > 0.5 {
		folders += fmt.Sprintf(" at %.0f a second", float64(m.scanDirsChecked)/s)
	}
	lines = append(lines,
		bold(t.Text, "Scanning ")+bold(t.Primary, shorten(strings.Join(m.scanPaths, ", "), textW-9)),
		"",
		bold(t.Debris, engine.FormatBytes(m.scanTotalSize))+fg(t.Subtext, " found in ")+bold(t.Text, plural(m.scanProjectsFound, "project", "projects")),
		fg(t.Muted, folders),
		"",
		fg(t.Muted, shorten(m.scanCurrentDir, textW)),
	)
	if m.scanLatestProject != "" {
		lines = append(lines, fg(t.Muted, "Just found ")+fg(t.Debris, fit1(m.scanLatestProject, textW-12)))
	} else {
		lines = append(lines, "")
	}
	if last := m.history.LastEntry(); last != nil {
		lines = append(lines, fg(t.Muted, fmt.Sprintf("Last time: %s in %s, %s",
			engine.FormatBytes(max(last.TotalSize, last.FreedSpace)), plural(last.ProjectCount, "project", "projects"), engine.FormatAge(last.Timestamp))))
	} else {
		lines = append(lines, "")
	}
	lines = append(lines, "", fg(blend(t.Base, t.Muted, 0.8), fit1(spaceQuotes[m.scanQuoteIndex], textW)))
	screen := m.centered(lines, w, h)
	screen[h-1] = paint(spread("  "+t.credit(), t.hint(hint{key: "q", label: "Quit"})+"  ", w), t.Base, w)
	return screen
}

func (m UIModel) viewCleaning(w, h int) []string {
	t := m.theme
	tone, title := t.Success, "Moving to the trash"
	if m.permanent {
		tone, title = t.Danger, "Deleting for good"
	}
	var lines []string
	if mw, mh := mapSize(w, h, 9); mh > 0 {
		lines = append(m.clearing(mw, mh, tone), "")
	}
	ratio := 0.0
	if m.totalToClean > 0 {
		ratio = float64(m.cleanedCount) / float64(m.totalToClean)
	}
	barW := min(56, w-8)
	lines = append(lines,
		bold(t.Text, title),
		"",
		gauge(ratio, barW, tone, t.Line),
		spread(fg(t.Subtext, fmt.Sprintf("%d of %d", m.cleanedCount, m.totalToClean)),
			bold(tone, engine.FormatBytes(m.freedSpace))+fg(t.Subtext, " so far"), barW),
		"",
		fg(t.Muted, shorten(m.currentCleaning, min(76, w-6))),
	)
	return m.centered(lines, w, h)
}

// fit1 cuts plain text to width without padding it, so it can be centered.
func fit1(s string, width int) string { return strings.TrimRight(fit(s, width), " ") }
