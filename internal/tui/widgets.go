package tui

import (
	"fmt"
	"sort"
	"strings"

	"github.com/charmbracelet/lipgloss"
	"github.com/hariharen9/kessler/engine"
)

// hint is a key and what it does right now.
type hint struct {
	key   string
	label string
	color lipgloss.Color // of the label; empty means quiet
}

func (t Theme) hint(h hint) string {
	color := h.color
	if color == "" {
		color = t.Muted
	}
	return bold(t.Text, h.key) + " " + fg(color, h.label)
}

// hints lays out as many as fit, first moving them closer together, then leaving out the last ones.
func (t Theme) hints(hs []hint, width int) string {
	all := 3 * (len(hs) - 1)
	for _, h := range hs {
		all += lipgloss.Width(t.hint(h))
	}
	gap := "   "
	if all > width {
		gap = "  "
	}
	line := ""
	for _, h := range hs {
		next := t.hint(h)
		if line != "" {
			next = line + gap + next
		}
		if lipgloss.Width(next) > width {
			break
		}
		line = next
	}
	return line
}

// button is a key with a filled background, for the main action on offer.
func (t Theme) button(key, label string, color lipgloss.Color) string {
	return lipgloss.NewStyle().Bold(true).Foreground(t.Base).Background(color).Render(" "+key+" ") + " " + bold(t.Text, label)
}

// gauge is a thin line filled to ratio.
func gauge(ratio float64, width int, fill, track lipgloss.Color) string {
	if width <= 0 {
		return ""
	}
	filled := int(min(1, max(0, ratio))*float64(width) + 0.5)
	return fg(fill, strings.Repeat("━", filled)) + fg(track, strings.Repeat("─", width-filled))
}

// sizeBar compares a size with the biggest in its list. Anything above zero stays visible.
func sizeBar(size, biggest int64, width int, color lipgloss.Color) string {
	if size <= 0 || biggest <= 0 || width <= 0 {
		return strings.Repeat(" ", max(0, width))
	}
	halves := max(1, int(float64(size)/float64(biggest)*float64(width*2)+0.5))
	bar := strings.Repeat("━", halves/2)
	if halves%2 == 1 {
		bar += "╸"
	}
	return fit(fg(color, bar), width)
}

type share struct {
	label string
	size  int64
	color lipgloss.Color
}

// topShares sorts by size and folds everything after the first n into "Other".
func topShares(byLabel map[string]share, n int, other lipgloss.Color) []share {
	var all []share
	for _, s := range byLabel {
		if s.size > 0 {
			all = append(all, s)
		}
	}
	sort.Slice(all, func(i, j int) bool {
		if all[i].size != all[j].size {
			return all[i].size > all[j].size
		}
		return all[i].label < all[j].label
	})
	if len(all) <= n+1 {
		return all
	}
	rest := share{label: "Other", color: other}
	for _, s := range all[n:] {
		rest.size += s.size
	}
	return append(all[:n:n], rest)
}

// shareBar splits one line between the shares. Each gets at least one cell.
func shareBar(shares []share, width int) string {
	var total int64
	for _, s := range shares {
		total += s.size
	}
	if total == 0 || width < len(shares) {
		return ""
	}
	free := width - len(shares)
	var sb strings.Builder
	var before int64
	for _, s := range shares {
		start := int(float64(before) / float64(total) * float64(free))
		before += s.size
		end := int(float64(before)/float64(total)*float64(free) + 1e-9)
		sb.WriteString(fg(s.color, strings.Repeat("━", 1+end-start)))
	}
	return sb.String()
}

func (t Theme) shareLegend(shares []share, width int) string {
	line := ""
	for _, s := range shares {
		next := fg(s.color, "■") + " " + fg(t.Subtext, s.label) + " " + fg(t.Muted, engine.FormatBytes(s.size))
		if line != "" {
			next = line + "   " + next
		}
		if lipgloss.Width(next) > width {
			break
		}
		line = next
	}
	return line
}

// window returns which rows of a list to show so that the cursor stays in view.
func window(cursor, total, rows int) (start, end int) {
	start = max(0, min(cursor-rows/2, total-rows))
	return start, min(total, start+rows)
}

// scrollMark is the scrollbar cell for a visible row, or a space when everything fits.
func (t Theme) scrollMark(row, start, rows, total int) string {
	if total <= rows {
		return " "
	}
	size := max(1, rows*rows/total)
	top := 0
	if total > rows {
		top = start * (rows - size) / (total - rows)
	}
	if row >= top && row < top+size {
		return fg(t.Muted, "┃")
	}
	return fg(t.Line, "│")
}

// listRow finishes a row: marker, background when focused, and scrollbar.
func (t Theme) listRow(content string, focused bool, scroll string, width int) string {
	if !focused {
		return fit(" "+content, width-2) + " " + scroll
	}
	return paint(fg(t.Primary, "▌")+content, t.Raised, width-2) + " " + scroll
}

type mark int

const (
	unpicked mark = iota
	partly
	checked
)

func (t Theme) mark(m mark) string {
	switch m {
	case checked:
		return fg(t.Success, "■")
	case partly:
		return fg(t.Success, "▣")
	default:
		return fg(t.Muted, "□")
	}
}

// dialog is a bordered box. actions sit on its last line.
func (t Theme) dialog(title string, tone lipgloss.Color, body []string, actions string, width int) []string {
	inner := width - 6
	lines := append([]string{"", bold(tone, title), ""}, body...)
	lines = append(lines, "", actions, "")
	edge := blend(t.Panel, tone, 0.6)
	out := []string{paint(fg(edge, "╭"+strings.Repeat("─", width-2)+"╮"), t.Panel, width)}
	for _, line := range lines {
		out = append(out, paint(fg(edge, "│")+"  "+fit(line, inner)+"  "+fg(edge, "│"), t.Panel, width))
	}
	return append(out, paint(fg(edge, "╰"+strings.Repeat("─", width-2)+"╯"), t.Panel, width))
}

// credit names the creator, on the scanning screen and in the help.
func (t Theme) credit() string {
	return fg(t.Muted, "Made by ") + fg(t.Primary, "Hariharen")
}

func plural(n int, one, many string) string {
	if n == 1 {
		return "1 " + one
	}
	return fmt.Sprintf("%d %s", n, many)
}
