package tui

import (
	"strings"

	"github.com/hariharen9/kessler/engine"
)

type doctorRow struct {
	tool    engine.Toolchain
	version engine.ToolchainVersion
}

func (m UIModel) doctorRows() []doctorRow {
	var rows []doctorRow
	for _, tc := range m.toolchains {
		for _, v := range tc.UnusedVersions {
			rows = append(rows, doctorRow{tc, v})
		}
	}
	return rows
}

func (m UIModel) viewDoctorTab(w, sideW, h int) page {
	t := m.theme
	p := page{keys: []hint{{key: "↑↓", label: "Move"}, {key: "r", label: "Rescan"}, {key: "tab", label: "Next tab"}, {key: "T", label: "Theme"}}}
	if m.doctorScanning {
		p.main = []string{m.spinner.View() + " " + bold(t.Text, "Checking installed language versions"), "",
			fg(t.Muted, "Looking at nvm, fnm, rustup, pyenv, rbenv, SDKMAN, asdf and mise")}
		return p
	}
	all := m.doctorRows()
	if len(all) == 0 {
		p.main = []string{bold(t.Text, "No unused language versions"), "",
			fg(t.Subtext, "Every version found is in use, or no version manager is installed.")}
		return p
	}

	var total, biggest int64
	byTool := map[string]share{}
	colors := []string{"Node.js / JS Ecosystem", "Rust", "Python", "Ruby", "Java / JVM", "Go"}
	for _, r := range all {
		total += r.version.Size
		biggest = max(biggest, r.version.Size)
		color := ecosystemColor(r.tool.Name)
		for _, known := range colors {
			if strings.HasPrefix(known, strings.Fields(r.tool.Name + " ?")[0]) {
				color = ecosystemColor(known)
			}
		}
		byTool[r.tool.Name] = share{r.tool.Name, byTool[r.tool.Name].size + r.version.Size, color}
	}
	cursor := max(0, min(m.doctorCursor, len(all)-1))
	focused := all[cursor]

	rows, roomy := listRows(h)
	lines := []string{spread(bold(t.Debris, engine.FormatBytes(total))+fg(t.Subtext, " in ")+bold(t.Text, plural(len(all), "unused version", "unused versions")),
		fg(t.Muted, "No scanned project asks for these"), w)}
	if roomy {
		shares := topShares(byTool, 5, t.Muted)
		lines = append(lines, "", shareBar(shares, w), t.shareLegend(shares, w), "")
	} else {
		lines = append(lines, "")
	}
	detail := m.versionDetail(focused, w)
	if sideW > 0 {
		p.side = append([]string{""}, m.versionDetail(focused, sideW-4)...)
	} else if room := rows - len(detail) - 1; room >= 4 {
		rows = room
	} else {
		detail = nil
	}

	nameW := min(36, max(14, w/3))
	barW := max(4, w-nameW-28)
	lines = append(lines, fg(t.Muted, "  "+fit("Version", nameW)+" "+fit("Tool", 10)+" "+fit("", barW)+fitLeft("Size", 11)))
	start, end := window(cursor, len(all), rows)
	for i := start; i < end; i++ {
		r := all[i]
		name := fg(t.Subtext, r.version.Name)
		if i == cursor {
			name = bold(t.Text, r.version.Name)
		}
		row := " " + fit(name, nameW) + " " + fit(fg(byTool[r.tool.Name].color, r.tool.Name), 10) + " " +
			sizeBar(r.version.Size, biggest, barW, t.Debris) + fitLeft(fg(t.Text, engine.FormatBytes(r.version.Size)), 11)
		lines = append(lines, t.listRow(row, i == cursor, t.scrollMark(i-start, start, end-start, len(all)), w))
	}
	if sideW == 0 && detail != nil {
		lines = append(append(lines, ""), detail...)
	}
	p.main = lines
	p.tray = m.placeLine(cursor, len(all), focused.version.Path)
	return p
}

func (m UIModel) versionDetail(r doctorRow, w int) []string {
	t := m.theme
	out := []string{spread(bold(t.Text, fit1(r.version.Name, w-12)), fg(t.Muted, r.tool.Manager), w)}
	add := func(label, value string) {
		if value == "" {
			return
		}
		out = append(out, "", fg(t.Muted, label))
		for _, l := range wrap(value, w) {
			out = append(out, fg(t.Subtext, l))
		}
	}
	add("Default version", r.tool.ActiveVersion)
	add("Used by your projects", strings.Join(r.tool.InUse, ", "))
	out = append(out, "", fg(t.Muted, "To remove it, run"))
	for _, l := range wrapCommand(r.version.UninstallCmd, w) {
		out = append(out, fg(t.Primary, l))
	}
	return out
}
