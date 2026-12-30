package tui

import (
	"fmt"
	"path/filepath"
	"sort"
	"strings"

	"github.com/charmbracelet/lipgloss"
	"github.com/hariharen9/kessler/engine"
)

// openDialog returns the dialog on top of the current tab, if there is one.
func (m UIModel) openDialog(w, h int) []string {
	switch m.state {
	case stateConfirmNuke:
		return m.confirmDelete(w)
	case stateConfirmActive:
		return m.confirmActive(w, h)
	case stateConfirmGlobal:
		return m.confirmCaches(w, h)
	case stateConfirmFallback:
		return m.confirmFallback(w)
	}
	if m.showHelpModal {
		return m.helpDialog(w, h)
	}
	if m.showPreviewModal && m.activeTab == tabProjects {
		return m.inspector(w, h)
	}
	return nil
}

func (t Theme) yesNo(yes string, tone lipgloss.Color, no string) string {
	return t.button("y", yes, tone) + "    " + t.button("n", no, t.Muted)
}

// clip shortens a list so that a dialog never outgrows the window.
func (t Theme) clip(lines []string, rows int) []string {
	rows = max(2, rows)
	if len(lines) <= rows {
		return lines
	}
	return append(lines[:rows-1:rows-1], fg(t.Muted, fmt.Sprintf("and %d more", len(lines)-rows+1)))
}

func (t Theme) text(c lipgloss.Color, s string, width int) []string {
	var out []string
	for _, l := range wrap(s, width) {
		out = append(out, fg(c, l))
	}
	return out
}

func (m UIModel) confirmDelete(w int) []string {
	t := m.theme
	width := min(62, w-4)
	items, size := m.selectedItems()
	projects := map[string]bool{}
	for _, it := range items {
		projects[it.ProjectRoot] = true
	}
	body := []string{fg(t.Subtext, plural(len(items), "item", "items")+" in "+plural(len(projects), "project", "projects")), ""}
	body = append(body, t.text(t.Text, "This skips the trash, so you cannot get them back.", width-6)...)
	return t.dialog("Delete "+engine.FormatBytes(size)+" for good?", t.Danger, body, t.yesNo("Delete", t.Danger, "Keep"), width)
}

func (m UIModel) confirmActive(w, h int) []string {
	t := m.theme
	width := min(66, w-4)
	paths := make([]string, 0, len(m.activeProjects))
	for path := range m.activeProjects {
		paths = append(paths, path)
	}
	sort.Strings(paths)
	var list []string
	for _, path := range paths {
		var names []string
		for _, p := range m.activeProjects[path] {
			names = append(names, fmt.Sprintf("%s (%d)", p.Name, p.PID))
		}
		list = append(list, bold(t.Text, filepath.Base(path))+"  "+fg(t.Muted, strings.Join(names, ", ")))
	}
	body := t.text(t.Subtext, "Cleaning now could break a dev server or a build that is still going.", width-6)
	body = append(append(body, ""), t.clip(list, h-12)...)
	return t.dialog(plural(len(paths), "project is", "projects are")+" still running", t.Warning, body, t.yesNo("Clean anyway", t.Warning, "Go back"), width)
}

func (m UIModel) confirmCaches(w, h int) []string {
	t := m.theme
	width := min(72, w-4)
	inner := width - 6
	var list []string
	var total int64
	caution := false
	for i, c := range m.globalCaches {
		if !m.globalSelected[i] {
			continue
		}
		total += c.Size
		name := bold(t.Text, c.Name)
		if c.Caution {
			caution = true
			name += fg(t.Warning, " !")
		}
		size := fg(t.Subtext, engine.FormatBytes(c.Size))
		list = append(list, spread(name+"  "+fg(t.Muted, fit1(c.CleanCommand, max(6, inner-lipgloss.Width(name)-lipgloss.Width(size)-6))), size, inner))
	}
	note, color := "These fill up again by themselves the next time you build or install.", t.Subtext
	if caution {
		note, color = "Items marked ! are models, images or devices. You will have to download or set them up again.", t.Warning
	}
	body := append(t.clip(list, h-13), "")
	body = append(body, t.text(color, note, inner)...)
	return t.dialog("Clean "+engine.FormatBytes(total)+" of shared caches?", t.Warning, body, t.yesNo("Clean", t.Warning, "Go back"), width)
}

func (m UIModel) confirmFallback(w int) []string {
	t := m.theme
	width := min(66, w-4)
	n := len(m.failedTrashItems)
	body := t.text(t.Subtext, "This happens when a folder is on another drive, is in use, or is protected.", width-6)
	body = append(append(body, ""), t.text(t.Text, "You can delete what is left for good instead. There is no undo.", width-6)...)
	return t.dialog("The trash refused "+plural(n, "item", "items"), t.Danger, body, t.yesNo("Delete for good", t.Danger, "Leave them"), width)
}

// --- Look inside ---

func (m UIModel) inspector(w, h int) []string {
	t := m.theme
	projects := m.getFilteredProjects()
	if m.cursor >= len(projects) {
		return nil
	}
	p := projects[m.cursor]
	names := engine.BuildDisplayNames(projects, m.scanPaths)
	width := min(118, w-4)
	rows := max(4, min(22, h-10))
	leftW := (width - 10) * 5 / 11
	rightW := width - 9 - leftW
	if width < 72 { // no room for the contents
		leftW, rightW = width-6, 0
	}

	cursor := min(m.previewCursor, len(p.Artifacts)-1)
	start, end := window(cursor, len(p.Artifacts), rows)
	var left []string
	for i := start; i < end; i++ {
		line := m.artifactLine(p, p.Artifacts[i], leftW-3)
		if i == cursor {
			left = append(left, paint(fg(t.Primary, "▌")+line, t.Raised, leftW))
		} else {
			left = append(left, " "+line)
		}
	}

	var right []string
	if rightW > 0 {
		right = m.tree.render(t, p.Artifacts[cursor].Path, rows, rightW)
	}
	var body []string
	for i := 0; i < rows; i++ {
		at := func(lines []string) string {
			if i < len(lines) {
				return lines[i]
			}
			return ""
		}
		line := fit(at(left), leftW)
		if rightW > 0 {
			line += " " + fg(t.Line, "│") + " " + fit(at(right), rightW)
		}
		body = append(body, line)
	}
	title := names[p.Path] + "  " + engine.FormatBytes(p.TotalSize)
	keys := t.hints([]hint{{key: "↑↓", label: "Move"}, {key: "space", label: "Pick this one"}, {key: "esc", label: "Close"}}, width-6)
	return t.dialog(title, t.Primary, body, keys, width)
}

// --- Help ---

type helpGroup struct {
	title string
	keys  []hint
}

func (m UIModel) helpGroups() []helpGroup {
	return []helpGroup{
		{"Get around", []hint{
			{key: "1 to 5", label: "Go to a tab"}, {key: "tab", label: "Next tab, shift+tab goes back"}, {key: "↑↓ or jk", label: "Move"},
			{key: "pgup pgdn", label: "Move a page"}, {key: "g  G", label: "First, last"}, {key: "/", label: "Search by name, path or type"}, {key: "esc", label: "Clear the search"},
		}},
		{"Pick", []hint{
			{key: "space", label: "Pick or unpick"}, {key: "a", label: "All, or none"}, {key: "e", label: "Everything of this type"},
			{key: "S", label: fmt.Sprintf("Untouched for over %d days", m.staleDays)}, {key: "p", label: "Look inside, pick single items"},
		}},
		{"Clean", []hint{
			{key: "enter", label: "Move what you picked to the trash"}, {key: "X", label: "Delete it for good, after asking"}, {key: "r", label: "Scan again"},
		}},
		{"Show", []hint{
			{key: "t", label: "Safe only, or builds too"}, {key: "c", label: "One kind of folder"}, {key: "i", label: "Folders that git ignores"},
			{key: "s", label: "Sort order"}, {key: "T", label: "Theme: " + m.theme.Name},
		}},
		{"Launchpad", []hint{
			{key: "o", label: "Open in your editor"}, {key: "t", label: "Open a terminal"}, {key: "f", label: "Show the folder"},
		}},
	}
}

func (m UIModel) helpDialog(w, h int) []string {
	t := m.theme
	groups := m.helpGroups()
	column := func(gs []helpGroup) []string {
		var out []string
		for i, g := range gs {
			if i > 0 {
				out = append(out, "")
			}
			out = append(out, fg(t.Primary, g.title))
			for _, k := range g.keys {
				out = append(out, fit(bold(t.Text, k.key), 11)+fg(t.Subtext, k.label))
			}
		}
		return out
	}

	width := min(100, w-4)
	var lines []string
	if width >= 92 {
		half := (width - 6) / 2
		left, right := column(groups[:2]), column(groups[2:])
		for i := 0; i < max(len(left), len(right)); i++ {
			l, r := "", ""
			if i < len(left) {
				l = left[i]
			}
			if i < len(right) {
				r = right[i]
			}
			lines = append(lines, fit(l, half)+r)
		}
	} else {
		width = min(60, width)
		lines = column(groups)
	}

	rows := max(3, h-8)
	keys := []hint{{key: "esc", label: "Close"}}
	if len(lines) > rows {
		start := min(m.helpScroll, len(lines)-rows)
		lines = lines[start : start+rows]
		keys = append(keys, hint{key: "↑↓", label: "Scroll"})
	}
	credit := t.credit() + "  " + fg(t.Muted, "hariharen.space")
	return t.dialog("Keys", t.Primary, lines, spread(t.hints(keys, width-6), credit, width-6), width)
}
