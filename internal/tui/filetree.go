package tui

import (
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/hariharen9/kessler/engine"
)

type treeLine struct {
	lead string // branch lines
	name string
	note string
	dir  bool
}

// fileTree remembers the last folder it read, so that redrawing does not read the disk again.
type fileTree struct {
	path  string
	rows  int
	lines []treeLine
}

func (f *fileTree) render(t Theme, path string, rows, width int) []string {
	if f.path != path || f.rows != rows {
		f.path, f.rows, f.lines = path, rows, readTree(path, rows)
	}
	out := make([]string, 0, len(f.lines))
	for _, l := range f.lines {
		name := fg(t.Subtext, l.name)
		if l.dir {
			name = fg(t.Primary, l.name)
		}
		note := ""
		if l.note != "" {
			note = fg(t.Muted, l.note)
		}
		out = append(out, spread(fg(t.Line, l.lead)+name, note, width))
	}
	return out
}

func readTree(root string, rows int) []treeLine {
	info, err := os.Lstat(root)
	if err != nil {
		return []treeLine{{name: "This folder cannot be read"}}
	}
	if !info.IsDir() {
		return []treeLine{{name: filepath.Base(root), note: engine.FormatBytes(info.Size())}}
	}

	const maxDepth = 3
	var out []treeLine
	var walk func(path string, depth int, prefix string)
	walk = func(path string, depth int, prefix string) {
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
		limit := 14
		if depth > 1 {
			limit = 4 // leave room for more of the top level
		}
		for i, e := range entries {
			if len(out) >= rows {
				return
			}
			if i == limit || (len(out) == rows-1 && i < len(entries)-1) {
				out = append(out, treeLine{lead: prefix + "└ ", note: "", name: fmt.Sprintf("%d more", len(entries)-i)})
				return
			}
			lead, next := "├ ", "│ "
			if i == len(entries)-1 {
				lead, next = "└ ", "  "
			}
			line := treeLine{lead: prefix + lead, name: e.Name(), dir: e.IsDir()}
			if fi, err := e.Info(); err == nil && !e.IsDir() {
				line.note = engine.FormatBytes(fi.Size())
			}
			out = append(out, line)
			if e.IsDir() && depth < maxDepth {
				walk(filepath.Join(path, e.Name()), depth+1, prefix+next)
			}
		}
	}
	walk(root, 1, "")
	if len(out) == 0 {
		return []treeLine{{name: "Empty"}}
	}
	return out
}

func oneLine(s string) string { return strings.Join(strings.Fields(s), " ") }
