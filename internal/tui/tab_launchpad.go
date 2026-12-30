package tui

import (
	"runtime"

	"github.com/hariharen9/kessler/engine"
)

func (m UIModel) viewLaunchpadTab(w, sideW, h int) page {
	t := m.theme
	projects := m.getFilteredProjects()
	p := page{keys: []hint{{key: "o", label: "Editor"}, {key: "t", label: "Terminal"}, {key: "f", label: "Files"},
		{key: "enter", label: "Look inside"}, {key: "/", label: "Search"}, {key: "tab", label: "Next tab"}, {key: "T", label: "Theme"}}}

	search := t.hints([]hint{{key: "/", label: "Search"}}, w)
	if m.search.Focused() || m.search.Value() != "" {
		search = m.toolbar(w)
		if !m.search.Focused() {
			search = t.hints([]hint{{key: "/", label: `"` + m.search.Value() + `"`, color: t.Primary}, {key: "esc", label: "Clear"}}, w)
		}
	}
	headline := bold(t.Text, "Jump into ") + bold(t.Primary, plural(len(projects), "project", "projects"))
	if len(projects) == 0 {
		p.main = []string{bold(t.Text, "Nothing to open"), "", search, "", fg(t.Subtext, "Projects with something to clean show up here. Press esc to clear a search.")}
		return p
	}
	lines := []string{headline, "", search}

	cursor := max(0, min(m.cursor, len(projects)-1))
	names := engine.BuildDisplayNames(projects, m.scanPaths)
	nameW := min(34, max(14, w/3))
	kindW := 14
	pathW := w - nameW - kindW - 12
	lines = append(lines, fg(t.Muted, "  "+fit("Project", nameW)+" "+fit("Type", kindW)+fitLeft("Idle", 6)+"  "+fit("Folder", max(0, pathW))))
	rows := max(3, h-5)
	start, end := window(cursor, len(projects), rows)
	for i := start; i < end; i++ {
		pr := projects[i]
		row := " " + m.projectName(names[pr.Path], i == cursor, nameW) + " " + fit(fg(ecosystemColor(pr.Type), engine.ShortEcosystem(pr)), kindW) +
			fitLeft(m.idle(pr.LastModTime), 6) + "  " + fg(t.Muted, shorten(pr.Path, max(0, pathW-1)))
		lines = append(lines, t.listRow(row, i == cursor, t.scrollMark(i-start, start, end-start, len(projects)), w))
	}
	p.main = lines
	focused := projects[cursor]
	p.tray = m.placeLine(cursor, len(projects), focused.Path)

	if sideW > 0 {
		in := sideW - 4
		editor := "Open in " + m.editorName()
		files := map[string]string{"windows": "Show in File Explorer", "darwin": "Show in Finder"}[runtime.GOOS]
		if files == "" {
			files = "Show in file manager"
		}
		p.side = []string{"",
			bold(t.Text, fit1(names[focused.Path], in)),
			fg(ecosystemColor(focused.Type), engine.ShortEcosystem(focused)), "",
			fg(t.Subtext, "Last touched "+engine.FormatAge(focused.LastModTime)),
			fg(t.Subtext, engine.FormatBytes(focused.TotalSize)+" to clean"), "", "",
			t.button("o", editor, t.Primary), "",
			t.button("t", "Open a terminal here", t.Primary), "",
			t.button("f", files, t.Primary), "",
			t.button("enter", "Look inside", t.Primary),
		}
	}
	return p
}
