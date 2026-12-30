package tui

import (
	"fmt"

	"github.com/hariharen9/kessler/engine"
)

func listRows(bodyH int) (rows int, roomy bool) {
	roomy = bodyH >= 20
	if roomy {
		return bodyH - 7, true
	}
	return max(3, bodyH-4), false
}

func (m UIModel) viewGlobalTab(w, sideW, h int) page {
	t := m.theme
	p := page{keys: []hint{{key: "space", label: "Pick"}, {key: "enter", label: "Clean"}, {key: "r", label: "Rescan"}, {key: "tab", label: "Next tab"}, {key: "T", label: "Theme"}}}

	if m.globalCleaning {
		p.main = []string{m.spinner.View() + " " + bold(t.Text, "Cleaning the caches you picked"), "",
			fg(t.Muted, "This can take a few minutes. Each tool cleans up its own cache.")}
		return p
	}
	if m.globalScanning {
		ratio := 0.0
		if m.globalTotal > 0 {
			ratio = float64(m.globalProcessed) / float64(m.globalTotal)
		}
		p.main = []string{
			m.spinner.View() + " " + bold(t.Text, "Measuring shared caches"), "",
			gauge(ratio, min(50, w), t.Primary, t.Line),
			spread(fg(t.Subtext, fmt.Sprintf("%d of %d", m.globalProcessed, m.globalTotal)), bold(t.Debris, engine.FormatBytes(m.globalTotalSize))+fg(t.Subtext, " found"), min(50, w)),
			"", fg(t.Muted, m.globalCurrentCache),
		}
		return p
	}
	if len(m.globalCaches) == 0 {
		p.main = []string{bold(t.Text, "No shared caches found"), "", fg(t.Subtext, "Package managers, containers and models keep theirs here once you use them.")}
		return p
	}

	var total, biggest, picked int64
	count := 0
	byKind := map[string]share{}
	for i, c := range m.globalCaches {
		total += c.Size
		biggest = max(biggest, c.Size)
		if m.globalSelected[i] {
			picked += c.Size
			count++
		}
		label, color := cacheKind(c.Category)
		byKind[label] = share{label, byKind[label].size + c.Size, color}
	}
	cursor := max(0, min(m.globalCursor, len(m.globalCaches)-1))
	focused := m.globalCaches[cursor]

	rows, roomy := listRows(h)
	lines := []string{spread(bold(t.Debris, engine.FormatBytes(total))+fg(t.Subtext, " in ")+bold(t.Text, plural(len(m.globalCaches), "shared cache", "shared caches")),
		fg(t.Muted, "Used by every project on this computer"), w)}
	if roomy {
		shares := topShares(byKind, 5, t.Muted)
		lines = append(lines, "", shareBar(shares, w), t.shareLegend(shares, w), "")
	} else {
		lines = append(lines, "")
	}
	detail := m.cacheDetail(focused, w)
	if sideW > 0 {
		p.side = append([]string{""}, m.cacheDetail(focused, sideW-4)...)
	} else if room := rows - len(detail) - 1; room >= 4 {
		rows = room
	} else {
		detail = nil
	}

	nameW := min(24, max(12, w/4))
	barW := max(4, w-nameW-32)
	lines = append(lines, fg(t.Muted, "    "+fit("Cache", nameW)+" "+fit("Kind", 12)+" "+fit("", barW)+fitLeft("Size", 11)))
	start, end := window(cursor, len(m.globalCaches), rows)
	for i := start; i < end; i++ {
		c := m.globalCaches[i]
		state := unpicked
		if m.globalSelected[i] {
			state = checked
		}
		name := fg(t.Subtext, c.Name)
		if i == cursor {
			name = bold(t.Text, c.Name)
		}
		if c.Caution {
			name += fg(t.Warning, " !")
		}
		label, color := cacheKind(c.Category)
		row := " " + t.mark(state) + " " + fit(name, nameW) + " " + fit(fg(color, label), 12) + " " +
			sizeBar(c.Size, biggest, barW, t.Debris) + fitLeft(fg(t.Text, engine.FormatBytes(c.Size)), 11)
		lines = append(lines, t.listRow(row, i == cursor, t.scrollMark(i-start, start, end-start, len(m.globalCaches)), w))
	}
	if sideW == 0 && detail != nil {
		lines = append(append(lines, ""), detail...)
	}
	p.main = lines

	if count > 0 {
		p.raise = true
		p.tray = spread(fg(t.Success, "■ ")+bold(t.Text, engine.FormatBytes(picked))+fg(t.Subtext, " picked: "+plural(count, "cache", "caches")),
			t.button("enter", "Clean", t.Success), m.effectiveWidth()-4)
	} else {
		p.tray = m.placeLine(cursor, len(m.globalCaches), focused.Path)
	}
	return p
}

func (m UIModel) cacheDetail(c engine.GlobalCache, w int) []string {
	t := m.theme
	label, color := cacheKind(c.Category)
	out := []string{spread(bold(t.Text, c.Name), fg(color, label), w)}
	for _, l := range wrap(c.Description, w) {
		out = append(out, fg(t.Subtext, l))
	}
	if c.Caution && c.CautionNote != "" {
		out = append(out, "")
		for i, l := range wrap(c.CautionNote, w-2) {
			lead := "  "
			if i == 0 {
				lead = "! "
			}
			out = append(out, fg(t.Warning, lead+l))
		}
	}
	out = append(out, "", fg(t.Muted, "Cleaned with"))
	for _, l := range wrapCommand(c.CleanCommand, w) {
		out = append(out, fg(t.Primary, l))
	}
	return out
}
