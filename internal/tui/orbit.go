package tui

import (
	"fmt"
	"hash/fnv"
	"math"
	"sort"
	"time"

	"github.com/charmbracelet/lipgloss"
	"github.com/hariharen9/kessler/engine"
)

// canvas draws with braille dots, two across and four down per cell, plus whole-cell symbols on top.
type canvas struct {
	w, h   int // in cells
	dots   []rune
	colors []lipgloss.Color
	order  []int8
	glyphs []rune
}

func newCanvas(w, h int) *canvas {
	n := w * h
	return &canvas{w: w, h: h, dots: make([]rune, n), colors: make([]lipgloss.Color, n), order: make([]int8, n), glyphs: make([]rune, n)}
}

var dotBits = [4][2]rune{{0x01, 0x08}, {0x02, 0x10}, {0x04, 0x20}, {0x40, 0x80}}

// dot lights one braille dot. A cell has a single color, which goes to the highest layer in it.
func (c *canvas) dot(x, y int, color lipgloss.Color, layer int8) {
	if x < 0 || y < 0 || x >= c.w*2 || y >= c.h*4 {
		return
	}
	i := y/4*c.w + x/2
	c.dots[i] |= dotBits[y%4][x%2]
	if layer >= c.order[i] {
		c.order[i], c.colors[i] = layer, color
	}
}

// glyph fills the cell at a dot position with a symbol.
func (c *canvas) glyph(x, y float64, r rune, color lipgloss.Color) {
	cx, cy := int(x/2), int(y/4)
	if cx < 0 || cy < 0 || cx >= c.w || cy >= c.h {
		return
	}
	i := cy*c.w + cx
	c.glyphs[i], c.colors[i], c.order[i] = r, color, 100
}

func (c *canvas) lines() []string {
	out := make([]string, c.h)
	for y := range out {
		var line string
		var run []rune
		var color lipgloss.Color
		flush := func() {
			if len(run) > 0 {
				line += fg(color, string(run))
				run = run[:0]
			}
		}
		for x := 0; x < c.w; x++ {
			i := y*c.w + x
			r := ' '
			switch {
			case c.glyphs[i] != 0:
				r = c.glyphs[i]
			case c.dots[i] != 0:
				r = 0x2800 + c.dots[i]
			}
			if r != ' ' && c.colors[i] != color {
				flush()
				color = c.colors[i]
			}
			run = append(run, r)
		}
		flush()
		out[y] = line
	}
	return out
}

// orbit is the disk seen as a planet, with projects circling it like debris. A project's distance
// shows how long it has been untouched.
type orbit struct {
	*canvas
	t      Theme
	cx, cy float64
	rx, ry float64
	planet float64
}

const innerOrbit = 0.46 // fraction of the full radius that keeps clear of the planet

func newOrbit(t Theme, w, h int) *orbit {
	o := &orbit{canvas: newCanvas(w, h), t: t, cx: float64(w), cy: float64(h) * 2}
	o.ry = o.cy - 2
	o.rx = min(o.cx-2, o.ry*2.3)
	o.planet = o.ry * 0.36
	return o
}

func (o *orbit) at(angle, distance float64) (x, y float64) {
	return o.cx + math.Cos(angle)*o.rx*distance, o.cy + math.Sin(angle)*o.ry*distance
}

func (o *orbit) ring(distance float64, color lipgloss.Color) {
	steps := int(o.rx * distance * 3)
	for i := 0; i < steps; i += 2 {
		x, y := o.at(float64(i)/float64(steps)*2*math.Pi, distance)
		o.dot(int(x), int(y), color, 1)
	}
}

// disk draws the planet, filled from the bottom to the share of the drive in use.
func (o *orbit) disk(used float64, fill lipgloss.Color) {
	r := o.planet
	for y := -r; y <= r; y++ {
		for x := -r; x <= r; x++ {
			d := math.Hypot(x, y)
			switch {
			case d > r:
			case y >= r-2*r*used:
				o.dot(int(o.cx+x), int(o.cy+y), fill, 3)
			case d > r-1.2:
				o.dot(int(o.cx+x), int(o.cy+y), blend(o.t.Base, fill, 0.55), 2)
			}
		}
	}
}

// spot gives each name its own fixed place around the planet.
func spot(name string) (angle, jitter float64) {
	h := fnv.New64a()
	_, _ = h.Write([]byte(name))
	v := h.Sum64()
	v ^= v >> 29
	v *= 0xbf58476d1ce4e5b9
	v ^= v >> 32
	return float64(v%10007) / 10007 * 2 * math.Pi, float64(v>>20%1009) / 1009
}

// ageDistance places today next to the planet and two years or more at the edge.
func ageDistance(age time.Duration) float64 {
	days := max(0, age.Hours()/24)
	return innerOrbit + (1-innerOrbit)*min(1, math.Log1p(days)/math.Log1p(730))
}

func (m UIModel) diskLook() (used float64, color lipgloss.Color) {
	t := m.theme
	if !m.hasDiskInfo || m.diskInfo.Total == 0 {
		return 0, t.Muted
	}
	used = m.diskInfo.UsedPercent / 100
	if used > 0.9 {
		return used, t.Danger
	}
	return used, t.Primary
}

// orbitMap shows the visible projects. The rings mark when a
// project counts as stale, and a year.
func (m UIModel) orbitMap(projects []engine.Project, focused string, w, h int) []string {
	t := m.theme
	o := newOrbit(t, w, h)
	track := blend(t.Panel, t.Muted, 0.55)
	rings := []struct {
		days int
		text string
	}{{m.staleDays, fmt.Sprintf("%dd", m.staleDays)}, {365, "1y"}}
	if m.staleDays >= 200 { // too close to the year to tell apart
		rings = rings[1:]
	}
	for _, r := range rings {
		o.ring(ageDistance(time.Duration(r.days)*24*time.Hour), track)
	}
	used, color := m.diskLook()
	o.disk(used, color)

	drawn := append([]engine.Project(nil), projects...)
	sort.Slice(drawn, func(i, j int) bool { // the biggest, then the focused one, end up on top
		if (drawn[i].Path == focused) != (drawn[j].Path == focused) {
			return drawn[j].Path == focused
		}
		return drawn[i].TotalSize < drawn[j].TotalSize
	})
	var biggest int64
	for _, p := range drawn {
		biggest = max(biggest, p.TotalSize)
	}
	for _, p := range drawn {
		angle, _ := spot(p.Path)
		age := 2 * 365 * 24 * time.Hour
		if !p.LastModTime.IsZero() {
			age = time.Since(p.LastModTime)
		}
		x, y := o.at(angle, ageDistance(age))
		size := math.Sqrt(float64(p.TotalSize) / float64(max(1, biggest)))
		r := '·'
		switch {
		case p.Path == focused:
			r = '◆'
		case size > 0.6:
			r = '●'
		case size > 0.2:
			r = '•'
		}
		color := t.Debris
		if m.selected[p.Path] {
			color = t.Success
		}
		if p.Path == focused && !m.selected[p.Path] {
			color = t.Text
		}
		o.glyph(x, y, r, color)
	}
	for _, ring := range rings {
		x, y := o.at(math.Pi/2, ageDistance(time.Duration(ring.days)*24*time.Hour))
		for i, r := range " " + ring.text + " " {
			o.glyph(x-float64(len(ring.text)+1)+float64(i*2), y, r, t.Muted)
		}
	}
	return o.lines()
}

const maxDebris = 90

// debrisAt places the nth unnamed piece, for screens that only know how many there are.
func (o *orbit) debrisAt(n int) (angle, x, y float64) {
	angle, jitter := spot(string(rune('a'+n%26)) + string(rune('0'+n/26)))
	angle = math.Mod(angle+float64(n)*2.39996, 2*math.Pi)
	x, y = o.at(angle, innerOrbit+0.08+(0.9-innerOrbit)*jitter)
	return angle, x, y
}

// grain is a fixed random value between 0 and 1 for each dot.
func grain(x, y int) float64 {
	v := uint32(x)*374761393 + uint32(y)*668265263
	v = (v ^ v>>13) * 1274126177
	return float64((v^v>>16)&0xffff) / 65536
}

// sweep is the scanning screen: a radar arm that lights up what has been found.
func (m UIModel) sweep(w, h int) []string {
	t := m.theme
	o := newOrbit(t, w, h)
	arm := math.Mod(float64(m.frame)*0.13, 2*math.Pi)
	behind := func(angle float64) float64 { // how far the arm has moved past this angle, 0 to 1
		return math.Mod(arm-angle+4*math.Pi, 2*math.Pi) / (2 * math.Pi)
	}

	const tail = 0.24
	for y := 0; y < h*4; y++ {
		for x := 0; x < w*2; x++ {
			nx, ny := (float64(x)-o.cx)/o.rx, (float64(y)-o.cy)/o.ry
			d := math.Hypot(nx, ny)
			if d > 1 || math.Hypot(float64(x)-o.cx, float64(y)-o.cy) < o.planet+1 {
				continue
			}
			b := behind(math.Atan2(ny, nx))
			if b > tail {
				continue
			}
			glow := 1 - b/tail
			if grain(x, y) < glow*glow*0.8 {
				o.dot(x, y, blend(t.Base, t.Primary, 0.15+0.6*glow), 1)
			}
		}
	}
	for _, distance := range []float64{0.62, 0.8, 1} {
		o.ring(distance, blend(t.Base, t.Muted, 0.5))
	}
	used, color := m.diskLook()
	o.disk(used, color)
	for i := 0; i < min(maxDebris, m.scanProjectsFound); i++ {
		angle, x, y := o.debrisAt(i)
		b := behind(angle)
		r := '•'
		if b < 0.06 {
			r = '●'
		}
		o.glyph(x, y, r, blend(t.Debris, blend(t.Base, t.Debris, 0.35), b))
	}
	return o.lines()
}

// clearing is the cleaning screen: the debris that is left, disappearing piece by piece.
func (m UIModel) clearing(w, h int, tone lipgloss.Color) []string {
	t := m.theme
	o := newOrbit(t, w, h)
	for _, distance := range []float64{0.62, 0.8, 1} {
		o.ring(distance, blend(t.Base, t.Muted, 0.5))
	}
	used, color := m.diskLook()
	o.disk(used, color)

	pieces := min(maxDebris, max(24, m.totalToClean))
	gone := pieces
	if m.totalToClean > 0 {
		gone = m.cleanedCount * pieces / m.totalToClean
	}
	for i := pieces - 1; i >= gone; i-- {
		_, x, y := o.debrisAt(i)
		if i > gone {
			o.glyph(x, y, '•', t.Debris)
			continue
		}
		r := '◆'
		if m.frame/3%2 == 1 {
			r = '◇'
		}
		o.glyph(x, y, r, tone)
	}
	return o.lines()
}
