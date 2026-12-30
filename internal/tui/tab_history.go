package tui

import (
	"fmt"
	"strings"
	"time"

	"github.com/charmbracelet/lipgloss"
	"github.com/hariharen9/kessler/engine"
)

const historyDays = 30

func historyRows(bodyH int) (rows, chartH int) {
	chartH = min(7, bodyH-15)
	if chartH < 3 {
		chartH = 0
		return max(3, bodyH-4), 0
	}
	return bodyH - chartH - 7, chartH
}

func (m UIModel) viewHistoryTab(w, h int) page {
	t := m.theme
	p := page{keys: []hint{{key: "↑↓", label: "Scroll"}, {key: "tab", label: "Next tab"}, {key: "T", label: "Theme"}}}
	entries := m.history.Entries
	if len(entries) == 0 {
		p.main = []string{bold(t.Text, "No history yet"), "", fg(t.Subtext, "Scans and cleanups are listed here once you have done some.")}
		return p
	}

	sum := m.history.Summary()
	stats := ""
	if sum.TotalSweeps > 0 {
		stats = fg(t.Muted, "Usually ") + fg(t.Subtext, engine.FormatBytes(sum.AverageFreed)) + fg(t.Muted, "   Best ") + fg(t.Subtext, engine.FormatBytes(sum.BestSweep))
	}
	lines := []string{spread(bold(t.Success, engine.FormatBytes(sum.TotalFreed))+fg(t.Subtext, " cleaned in ")+bold(t.Text, plural(sum.TotalSweeps, "sweep", "sweeps")), stats, w), ""}

	rows, chartH := historyRows(h)
	if chartH > 0 {
		lines = append(lines, m.historyChart(w, chartH)...)
		lines = append(lines, "")
	}

	pathW := max(8, w-2-18-10-10-12-12-2)
	lines = append(lines, fg(t.Muted, "  "+fit("When", 18)+fit("What", 10)+fit("Where", pathW)+fitLeft("Projects", 10)+fitLeft("Found", 12)+fitLeft("Cleaned", 12)))
	total := len(entries)
	offset := max(0, min(m.historyScroll, total-rows))
	shown := min(rows, total)
	for i := 0; i < shown; i++ {
		e := entries[total-1-offset-i] // newest first
		what, color := "Scan", t.Muted
		switch e.Action {
		case engine.ActionClean:
			what, color = "Cleaned", t.Success
		case engine.ActionGlobalClean:
			what, color = "Cache", t.Debris
		case engine.ActionDaemon:
			what, color = "Automatic", t.Primary
		}
		amount := func(n int64, c lipgloss.Color) string {
			if n <= 0 {
				return ""
			}
			return fg(c, engine.FormatBytes(n))
		}
		projects := ""
		if e.ProjectCount > 0 {
			projects = fg(t.Subtext, fmt.Sprint(e.ProjectCount))
		}
		row := "  " + fit(fg(t.Subtext, historyTime(e.Timestamp, time.Now())), 18) + fit(fg(color, what), 10) +
			fit(fg(t.Muted, shorten(e.ScanPath, pathW-2)), pathW) + fitLeft(projects, 10) +
			fitLeft(amount(e.TotalSize, t.Subtext), 12) + fitLeft(amount(e.FreedSpace, t.Success), 12)
		lines = append(lines, fit(row, w-1)+t.scrollMark(i, offset, shown, total))
	}
	p.main = lines
	p.tray = fg(t.Subtext, fmt.Sprintf("%d to %d of %d", offset+1, offset+shown, total))
	return p
}

func historyTime(at, now time.Time) string {
	day := func(t time.Time) string { return t.Format("2006-01-02") }
	switch day(at) {
	case day(now):
		return "Today " + at.Format("15:04")
	case day(now.AddDate(0, 0, -1)):
		return "Yesterday " + at.Format("15:04")
	}
	if at.Year() == now.Year() {
		return at.Format("2 Jan 15:04")
	}
	return at.Format("2 Jan 2006")
}

// historyChart draws what was cleaned on each of the last 30 days.
func (m UIModel) historyChart(w, h int) []string {
	t := m.theme
	days := m.history.DailyFreed(historyDays, time.Now())
	var most int64
	for _, d := range days {
		most = max(most, d.Freed)
	}
	if most == 0 {
		return append([]string{fg(t.Muted, "Nothing cleaned in the last 30 days")}, make([]string, h)...)
	}
	step := min(4, w/len(days))
	barW := max(1, step-1)
	chartW := step * len(days)
	blocks := []rune(" ▁▂▃▄▅▆▇█")

	out := make([]string, 0, h+1)
	for y := h - 1; y >= 0; y-- {
		line := ""
		for _, d := range days {
			level := int(float64(d.Freed)/float64(most)*float64(h*8) + 0.5)
			if d.Freed > 0 {
				level = max(1, level)
			}
			cell := string(blocks[max(0, min(8, level-y*8))])
			color := t.Success
			if y == 0 && d.Freed == 0 {
				cell, color = "▁", t.Line
			}
			line += fg(color, strings.Repeat(cell, barW)) + strings.Repeat(" ", step-barW)
		}
		out = append(out, line)
	}
	axis := chartW - (step - barW)
	line := spread("30 days ago", "Today", axis)
	if best := "Tallest bar: " + engine.FormatBytes(most); axis >= 50 {
		line = fit("30 days ago", (axis-len(best))/2) + best
		line = spread(line, "Today", axis)
	}
	return append(out, fg(t.Muted, line))
}
