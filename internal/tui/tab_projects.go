package tui

import (
	"fmt"
	"path/filepath"
	"strings"
	"time"

	"github.com/charmbracelet/lipgloss"
	"github.com/hariharen9/kessler/engine"
)

// Heights around the project list, shared with paging in handleProjectsKey.
func (m UIModel) projectRows(bodyH int) (rows int, roomy bool) {
	roomy = bodyH >= 20
	used := 5 // headline, gap, toolbar, column names, gap below the list
	if roomy {
		used += 3 // share bar, legend and another gap
	}
	if len(m.unverified) > 0 {
		used++
	}
	return max(3, bodyH-used), roomy
}

func (m UIModel) viewProjectsTab(w, sideW, h int) page {
	t := m.theme
	projects := m.getFilteredProjects()
	names := engine.BuildDisplayNames(projects, m.scanPaths)
	cursor := max(0, min(m.cursor, len(projects)-1))
	rows, roomy := m.projectRows(h)

	var total, biggest int64
	byType := map[string]share{}
	for _, p := range projects {
		total += p.TotalSize
		biggest = max(biggest, p.TotalSize)
		s := byType[p.Type]
		byType[p.Type] = share{engine.ShortEcosystem(engine.Project{Type: p.Type}), s.size + p.TotalSize, ecosystemColor(p.Type)}
	}

	// Headline
	items, size := m.selectedItems()
	note := ""
	switch {
	case sideW == 0 && len(items) > 0 && m.hasDiskInfo:
		note = fg(t.Success, engine.FormatBytes(int64(m.diskInfo.Free)+size)+" free after cleaning")
	case m.lastFreedSpace > 0:
		note = fg(t.Success, "✓ Cleaned "+engine.FormatBytes(m.lastFreedSpace))
	case sideW == 0 && m.hasDiskInfo:
		note = fg(t.Muted, m.diskInfo.Mount+" "+engine.FormatBytes(int64(m.diskInfo.Free))+" free")
	case m.lastScanDur > 0:
		note = fg(t.Muted, "Scanned in "+m.lastScanDur.Round(10*time.Millisecond).String())
	}
	headline := bold(t.Debris, engine.FormatBytes(total)) + fg(t.Subtext, " to clean in ") + bold(t.Text, plural(len(projects), "project", "projects"))
	if len(projects) == 0 {
		headline = bold(t.Text, m.emptyHeadline())
	}
	lines := []string{spread(headline, note, w)}
	if len(m.unverified) > 0 {
		warning := fmt.Sprintf("Git could not check %d repositories, so they were left alone", len(m.unverified))
		if len(m.unverified) == 1 {
			warning = fmt.Sprintf("Git could not check %s, so it was left alone", filepath.Base(m.unverified[0]))
		}
		lines = append(lines, fg(t.Warning, "! "+warning))
	}
	if roomy && len(projects) > 0 {
		shares := topShares(byType, 5, t.Muted)
		lines = append(lines, "", shareBar(shares, w), t.shareLegend(shares, w), "")
	} else {
		lines = append(lines, "")
	}
	lines = append(lines, m.toolbar(w))

	if len(projects) == 0 {
		lines = append(lines, "", fg(t.Subtext, m.emptyAdvice()))
	} else {
		lines = append(lines, m.projectList(projects, names, cursor, biggest, w, rows)...)
	}

	p := page{main: lines, keys: []hint{
		{key: "space", label: "Pick"}, {key: "enter", label: "Trash"}, {key: "p", label: "Look inside"}, {key: "a", label: "Pick all"},
		{key: "S", label: "Pick stale"}, {key: "e", label: "Pick same type"}, {key: "r", label: "Rescan"}, {key: "tab", label: "Next tab"}, {key: "T", label: "Theme"},
	}}
	if len(projects) == 0 {
		p.keys = []hint{{key: "r", label: "Rescan"}, {key: "tab", label: "Next tab"}, {key: "T", label: "Theme"}}
	}
	if sideW > 0 {
		p.side = m.projectSide(projects, names, cursor, sideW-4, h)
	}

	if len(items) > 0 {
		p.raise = true
		picked := map[string]bool{}
		for _, it := range items {
			picked[it.ProjectRoot] = true
		}
		left := fg(t.Success, "■ ") + bold(t.Text, engine.FormatBytes(size)) + fg(t.Subtext, " picked: "+
			plural(len(items), "item", "items")+" in "+plural(len(picked), "project", "projects"))
		right := t.button("enter", "Move to trash", t.Success) + "   " + t.button("X", "Delete for good", t.Danger)
		if lipgloss.Width(left)+lipgloss.Width(right)+2 > w+sideW {
			left = fg(t.Success, "■ ") + bold(t.Text, engine.FormatBytes(size))
		}
		p.tray = spread(left, right, m.effectiveWidth()-4)
	} else if len(projects) > 0 {
		p.tray = m.placeLine(cursor, len(projects), projects[cursor].Path)
	}
	return p
}

// placeLine shows the position in a list and the full path of the focused item.
func (m UIModel) placeLine(cursor, total int, path string) string {
	t := m.theme
	place := fmt.Sprintf("%d of %d", cursor+1, total)
	return fg(t.Subtext, place) + "  " + fg(t.Muted, shorten(path, m.effectiveWidth()-8-len(place)))
}

func (m UIModel) filtersActive() bool {
	return strings.TrimSpace(m.search.Value()) != "" || m.categoryFilter != ""
}

func (m UIModel) emptyHeadline() string {
	switch {
	case m.scanErr != nil:
		return "The scan did not finish"
	case m.filtersActive():
		return "Nothing matches"
	case len(m.unverified) > 0:
		return "Nothing to clean in the projects Kessler could check"
	default:
		return "Nothing to clean. Orbit is clear."
	}
}

func (m UIModel) emptyAdvice() string {
	switch {
	case m.scanErr != nil:
		return m.scanErr.Error() + ". Press r to try again."
	case m.search.Value() != "":
		return "Press esc to clear the search."
	case m.categoryFilter != "":
		return "Press c until it says " + categoryLabel("") + "."
	case !m.includeDeep:
		return "Press t to include builds, or i to include folders that git ignores."
	case !m.showIgnored:
		return "Press i to include folders that git ignores."
	default:
		return "Press r to scan again."
	}
}

// toolbar shows each setting next to the key that changes it. While searching it is the search box.
func (m UIModel) toolbar(w int) string {
	t := m.theme
	if m.search.Focused() {
		keys := t.hints([]hint{{key: "enter", label: "Keep"}, {key: "esc", label: "Clear"}}, w)
		return spread(bold(t.Primary, "/ ")+m.search.View(), keys, w)
	}
	search := hint{key: "/", label: "Search"}
	if v := m.search.Value(); v != "" {
		search = hint{key: "/", label: `"` + v + `"`, color: t.Primary}
	}
	tier := hint{key: "t", label: "Safe only", color: t.Subtext}
	if m.includeDeep {
		tier = hint{key: "t", label: "Builds too", color: t.Warning}
	}
	kind := hint{key: "c", label: categoryLabel(m.categoryFilter), color: t.Subtext}
	if m.categoryFilter != "" {
		kind.color = t.Primary
	}
	ignored := hint{key: "i", label: "Ignored off", color: t.Subtext}
	if m.showIgnored {
		ignored = hint{key: "i", label: "Ignored on", color: t.Primary}
	}
	return t.hints([]hint{search, tier, {key: "s", label: m.sortMode.Label(), color: t.Subtext}, kind, ignored}, w)
}

type projectColumns struct{ name, kind, bar int }

func columnsFor(w int) projectColumns {
	c := projectColumns{kind: 14}
	free := w - 2 - 4 - 6 - 10 - 2 // edges, mark, idle and size
	if w < 66 {
		c.kind = 0
	} else {
		free -= c.kind + 1
	}
	c.bar = min(26, max(6, free/3))
	c.name = free - c.bar - 1
	return c
}

func (m UIModel) projectList(projects []engine.Project, names map[string]string, cursor int, biggest int64, w, rows int) []string {
	t := m.theme
	col := columnsFor(w)
	kindHead := ""
	if col.kind > 0 {
		kindHead = fit("Type", col.kind) + " "
	}
	out := []string{fg(t.Muted, "    "+fit("Project", col.name)+" "+kindHead+strings.Repeat(" ", col.bar)+" "+fitLeft("Idle", 6)+fitLeft("Size", 10))}

	start, end := window(cursor, len(projects), rows)
	for i := start; i < end; i++ {
		p := projects[i]
		focused := i == cursor
		size := engine.FormatBytes(p.TotalSize)
		sizeStyled := fg(t.Text, size)
		if focused {
			sizeStyled = bold(t.Text, size)
		}
		kind := ""
		if col.kind > 0 {
			kind = fit(fg(ecosystemColor(p.Type), engine.ShortEcosystem(p)), col.kind) + " "
		}
		row := " " + t.mark(m.projectMark(p)) + " " +
			m.projectName(names[p.Path], focused, col.name) + " " + kind +
			sizeBar(p.TotalSize, biggest, col.bar, t.Debris) + " " +
			fitLeft(m.idle(p.LastModTime), 6) + fitLeft(sizeStyled, 10)
		out = append(out, t.listRow(row, focused, t.scrollMark(i-start, start, end-start, len(projects)), w))
	}
	return out
}

func (m UIModel) projectMark(p engine.Project) mark {
	n := 0
	for _, a := range p.Artifacts {
		if m.isArtifactSelected(p.Path, a) {
			n++
		}
	}
	switch n {
	case 0:
		return unpicked
	case len(p.Artifacts):
		return checked
	default:
		return partly
	}
}

// projectName keeps the last part readable when the name includes parent folders.
func (m UIModel) projectName(name string, focused bool, width int) string {
	t := m.theme
	parent, leaf := "", name
	if i := strings.LastIndex(name, "/"); i > 0 {
		parent, leaf = name[:i+1], name[i+1:]
	}
	if room := width - lipgloss.Width(leaf); lipgloss.Width(parent) > room {
		parent = shorten(parent, max(0, room))
	}
	styled := fg(t.Subtext, leaf)
	if focused {
		styled = bold(t.Text, leaf)
	}
	if parent != "" {
		styled = fg(t.Muted, parent) + styled
	}
	return fit(styled, width)
}

// idle is how long a project has been untouched, warmer the longer it is.
func (m UIModel) idle(last time.Time) string {
	t := m.theme
	text := strings.TrimSpace(engine.FormatAgeCompact(last))
	color := t.Muted
	if days := time.Since(last).Hours() / 24; !last.IsZero() && days >= 365 {
		color = t.Debris
	} else if !last.IsZero() && days >= float64(m.staleDays) {
		color = t.Warning
	}
	return fg(color, text)
}

func (m UIModel) projectSide(projects []engine.Project, names map[string]string, cursor, w, h int) []string {
	t := m.theme
	disk := m.diskLines(w)
	var out []string

	const details = 9 // name, age and a useful number of folders
	if mapH := min(15, h-len(disk)-details-3); mapH >= 8 {
		focused := ""
		if len(projects) > 0 {
			focused = projects[cursor].Path
		}
		out = append(out, "")
		out = append(out, m.orbitMap(projects, focused, w, mapH)...)
		out = append(out, "")
	} else {
		out = append(out, "")
	}

	if len(projects) > 0 {
		p := projects[cursor]
		kind := fg(ecosystemColor(p.Type), engine.ShortEcosystem(p))
		out = append(out, spread(bold(t.Text, fit1(names[p.Path], w-lipgloss.Width(kind)-2)), kind, w),
			fg(t.Muted, "Last touched "+engine.FormatAge(p.LastModTime)))
		if len(p.Types) > 2 { // the short name above leaves some out
			out = append(out, t.text(t.Muted, strings.Join(p.Types, ", "), w)...)
		}
		out = append(out, "")
		room := max(1, h-len(out)-len(disk)-2)
		for i, a := range p.Artifacts {
			if i == room-1 && len(p.Artifacts) > room {
				out = append(out, fg(t.Muted, fmt.Sprintf("  %d more, press p to look inside", len(p.Artifacts)-i)))
				break
			}
			out = append(out, m.artifactLine(p, a, w))
		}
	}
	for len(out) < h-len(disk)-1 {
		out = append(out, "")
	}
	return append(out, disk...)
}

func artifactName(a engine.Artifact) string {
	if a.RelPath != "" {
		return a.RelPath
	}
	return filepath.Base(a.Path)
}

func (m UIModel) artifactLine(p engine.Project, a engine.Artifact, w int) string {
	t := m.theme
	state := unpicked
	if m.isArtifactSelected(p.Path, a) {
		state = checked
	}
	right := fg(t.Text, engine.FormatBytes(a.Size))
	if a.Tier != engine.TierSafe {
		right = fg(tierColor(t, a.Tier), tierLabel(a.Tier)) + "  " + right
	}
	return spread(t.mark(state)+" "+fg(tierColor(t, a.Tier), fit1(artifactName(a), w-lipgloss.Width(right)-4)), right, w)
}

func tierLabel(tier engine.Tier) string {
	switch tier {
	case engine.TierDeep:
		return "build"
	case engine.TierIgnored:
		return "ignored"
	default:
		return string(tier)
	}
}

// diskLines shows the drive, and what the current selection would give back.
func (m UIModel) diskLines(w int) []string {
	t := m.theme
	if !m.hasDiskInfo || m.diskInfo.Total == 0 {
		return nil
	}
	used, color := m.diskLook()
	free, total := int64(m.diskInfo.Free), int64(m.diskInfo.Total)
	_, size := m.selectedItems()

	usedCells := int(used*float64(w) + 0.5)
	backCells := 0
	if size > 0 {
		backCells = min(usedCells, max(1, int(float64(size)/float64(total)*float64(w)+0.5)))
	}
	bar := fg(color, strings.Repeat("━", usedCells-backCells)) + fg(t.Success, strings.Repeat("━", backCells)) + fg(t.Line, strings.Repeat("─", w-usedCells))

	line := spread(fg(t.Subtext, m.diskInfo.Mount+" "+engine.FormatBytes(free)+" free"), fg(t.Muted, fmt.Sprintf("%.0f%% full", used*100)), w)
	after := fg(t.Muted, "of "+engine.FormatBytes(total))
	if size > 0 {
		after = fg(t.Success, engine.FormatBytes(free+size)+" free once this is cleaned")
	}
	return []string{line, bar, after}
}
