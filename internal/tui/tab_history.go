package tui

import (
	"fmt"
	"strings"
	"time"

	"github.com/charmbracelet/lipgloss"
	"github.com/hariharen9/kessler/engine"
)

func (m UIModel) viewHistoryTab() string {
	t := m.theme
	w := maxInt(50, m.effectiveWidth()-4)
	sum := m.history.Summary()

	var sb strings.Builder
	sb.WriteString(" " + t.bold(t.Text).Render("SWEEP HISTORY & TELEMETRY") + "\n\n")

	// KPI strip
	cardW := maxInt(16, minInt(24, (w-8)/4))
	kpis := lipgloss.JoinHorizontal(lipgloss.Top,
		t.card(cardW, t.Success).Render(t.fg(t.Muted).Render("TOTAL FREED")+"\n"+t.bold(t.Success).Render(engine.FormatBytes(sum.TotalFreed))),
		" ",
		t.card(cardW, t.Primary).Render(t.fg(t.Muted).Render("SWEEPS")+"\n"+t.bold(t.Text).Render(fmt.Sprintf("%d", sum.TotalSweeps))),
		" ",
		t.card(cardW, t.Accent).Render(t.fg(t.Muted).Render("AVG SWEEP")+"\n"+t.bold(t.Text).Render(engine.FormatBytes(sum.AverageFreed))),
		" ",
		t.card(cardW, t.Warning).Render(t.fg(t.Muted).Render("BEST SWEEP")+"\n"+t.bold(t.Warning).Render(engine.FormatBytes(sum.BestSweep))),
	)
	sb.WriteString(" " + strings.ReplaceAll(kpis, "\n", "\n ") + "\n\n")

	// 30-day sparkline
	daily := m.history.DailyFreed(30, time.Now())
	vals := make([]int64, len(daily))
	var maxDay int64
	for i, d := range daily {
		vals[i] = d.Freed
		if d.Freed > maxDay {
			maxDay = d.Freed
		}
	}
	spark := renderSparkline(vals, 30, t.Success, t.BarTrack)
	sb.WriteString(fmt.Sprintf("  %s  %s  %s\n\n",
		t.fg(t.Muted).Render("Last 30 days:"),
		spark,
		t.fg(t.Muted).Render("peak "+engine.FormatBytes(maxDay))))

	entries := m.history.Entries
	if len(entries) == 0 {
		sb.WriteString("  " + t.fg(t.Muted).Render("No sweeps recorded yet. Run your first sweep!") + "\n")
		return sb.String()
	}

	// Table header
	sb.WriteString("  " + t.bold(t.Primary).Render(fmt.Sprintf("%-16s  %-7s  %-30s  %6s  %10s  %10s",
		"DATE", "ACTION", "PATH", "PROJS", "DEBRIS", "FREED")) + "\n")
	sb.WriteString("  " + t.fg(t.BorderDim).Render(strings.Repeat("─", minInt(w-4, 90))) + "\n")

	visible := maxInt(5, m.effectiveHeight()-21)
	total := len(entries)
	offset := m.historyScroll
	if offset > maxInt(0, total-visible) {
		offset = maxInt(0, total-visible)
	}

	for row := 0; row < visible && offset+row < total; row++ {
		e := entries[total-1-(offset+row)] // newest first
		act := strings.ToUpper(string(e.Action))
		if len(act) > 6 {
			act = act[:6]
		}
		actColor := t.Muted
		switch e.Action {
		case engine.ActionClean:
			actColor = t.Success
		case engine.ActionGlobalClean:
			actColor = t.Warning
		case engine.ActionDaemon:
			actColor = t.Accent
		}

		freedStr := t.fg(t.Muted).Render(fmt.Sprintf("%10s", "—"))
		if e.FreedSpace > 0 {
			freedStr = t.fg(t.Success).Render(fmt.Sprintf("%10s", engine.FormatBytes(e.FreedSpace)))
		}
		debrisStr := t.fg(t.Muted).Render(fmt.Sprintf("%10s", "—"))
		if e.TotalSize > 0 {
			debrisStr = t.fg(t.Subtext).Render(fmt.Sprintf("%10s", engine.FormatBytes(e.TotalSize)))
		}

		sb.WriteString(fmt.Sprintf("  %-16s  %s  %-30s  %6d  %s  %s\n",
			e.Timestamp.Format("2006-01-02 15:04"),
			padRightVisual(lipgloss.NewStyle().Foreground(actColor).Render(act), 7),
			truncateMiddle(e.ScanPath, 30),
			e.ProjectCount,
			debrisStr,
			freedStr))
	}

	return sb.String()
}
