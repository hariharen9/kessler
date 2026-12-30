package tui

import (
	"strings"

	"github.com/charmbracelet/lipgloss"
	"github.com/charmbracelet/x/ansi"
)

const reset = "\x1b[0m"

// fit cuts or pads a styled line to exactly width cells.
func fit(s string, width int) string {
	if width <= 0 {
		return ""
	}
	w := lipgloss.Width(s)
	if w > width {
		s = ansi.Truncate(s, width, "…")
		w = lipgloss.Width(s)
	}
	return s + strings.Repeat(" ", max(0, width-w))
}

// fitLeft is fit, but aligned to the right edge.
func fitLeft(s string, width int) string {
	if w := lipgloss.Width(s); w < width {
		return strings.Repeat(" ", width-w) + s
	}
	return fit(s, width)
}

// spread puts left and right at the two ends of a line. When they do not both fit, right goes.
func spread(left, right string, width int) string {
	gap := width - lipgloss.Width(left) - lipgloss.Width(right)
	if right == "" || gap < 2 {
		return fit(left, width)
	}
	return left + strings.Repeat(" ", gap) + right
}

// paint gives a line a background from edge to edge. Styled text ends with a reset, which would also
// end the background, so the background is started again after each one.
func paint(s string, bg lipgloss.Color, width int) string {
	s = fit(s, width)
	start, _, _ := strings.Cut(lipgloss.NewStyle().Background(bg).Render("x"), "x")
	if start == "" { // no color support
		return s
	}
	return start + strings.ReplaceAll(s, reset, reset+start) + reset
}

// block paints lines as one rectangle of exactly width by height, with side padding.
func block(lines []string, bg lipgloss.Color, width, height, pad int) []string {
	out := make([]string, height)
	side := strings.Repeat(" ", pad)
	for i := range out {
		line := ""
		if i < len(lines) {
			line = side + fit(lines[i], width-2*pad)
		}
		out[i] = paint(line, bg, width)
	}
	return out
}

// overlay draws box on top of page with its corner at x, y.
func overlay(page, box []string, x, y int) []string {
	out := append([]string(nil), page...)
	for i, line := range box {
		if y+i < 0 || y+i >= len(out) {
			continue
		}
		under := out[y+i]
		out[y+i] = ansi.Truncate(under, x, "") + reset + line + reset +
			ansi.TruncateLeft(under, x+lipgloss.Width(line), "")
	}
	return out
}

// dim turns a page into a quiet backdrop for a dialog.
func dim(t Theme, page []string) []string {
	ink := blend(t.Base, t.Muted, 0.45)
	out := make([]string, len(page))
	for i, line := range page {
		out[i] = paint(fg(ink, ansi.Strip(line)), t.Base, lipgloss.Width(line))
	}
	return out
}

// wrap breaks plain text into lines of at most width cells.
func wrap(s string, width int) []string {
	if s == "" || width <= 0 {
		return nil
	}
	return strings.Split(ansi.Wrap(s, width, `\/`), "\n")
}

// wrapCommand breaks only at spaces, so that no part of a command looks like two.
func wrapCommand(s string, width int) []string {
	var out []string
	for _, word := range strings.Fields(s) {
		if last := len(out) - 1; last >= 0 && lipgloss.Width(out[last])+1+lipgloss.Width(word) <= width {
			out[last] += " " + word
			continue
		}
		out = append(out, strings.Split(ansi.Hardwrap(word, max(1, width), false), "\n")...)
	}
	return out
}

// shorten cuts the middle out of a path, keeping its start and its end.
func shorten(s string, width int) string {
	r := []rune(s)
	if len(r) <= width {
		return s
	}
	if width <= 6 {
		return ansi.Truncate(s, max(0, width), "")
	}
	head := (width - 1) / 3
	return string(r[:head]) + "…" + string(r[len(r)-(width-1-head):])
}
