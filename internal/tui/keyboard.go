package tui

import (
	"math"

	"charm.land/lipgloss/v2"
	"github.com/hanzpo/kcrn/internal/definition"
)

type rect struct{ x0, y0, x1, y1 int }

func (r rect) has(x, y int) bool { return x >= r.x0 && x <= r.x1 && y >= r.y0 && y <= r.y1 }

type capLook struct {
	top, bottom string
	bg, fg      lipgloss.Style
	custom      bool
}

type kbView struct {
	keys     []definition.Key
	rects    []rect
	unitW    int
	unitH    int
	w, h     int
	selected int
	marked   map[int]bool
}

func layoutKeyboard(keys []definition.Key, maxW int) *kbView {
	v := &kbView{keys: keys, marked: map[int]bool{}}
	var maxX, maxY float64
	type box struct{ x, y, w, h float64 }
	boxes := make([]box, len(keys))
	minX, minY := math.Inf(1), math.Inf(1)
	for i, k := range keys {
		x, y := k.X, k.Y
		if k.R != 0 {
			cx, cy := k.X+k.W/2, k.Y+k.H/2
			a := k.R * math.Pi / 180
			dx, dy := cx-k.RX, cy-k.RY
			cx, cy = k.RX+dx*math.Cos(a)-dy*math.Sin(a), k.RY+dx*math.Sin(a)+dy*math.Cos(a)
			x, y = cx-k.W/2, cy-k.H/2
		}
		boxes[i] = box{x, y, k.W, k.H}
		minX, minY = math.Min(minX, x), math.Min(minY, y)
	}
	for i := range boxes {
		boxes[i].x -= minX
		boxes[i].y -= minY
		maxX = math.Max(maxX, boxes[i].x+boxes[i].w)
		maxY = math.Max(maxY, boxes[i].y+boxes[i].h)
	}
	v.unitW = 8
	for v.unitW > 4 && int(math.Round(maxX*float64(v.unitW))) > maxW {
		v.unitW--
	}
	v.unitH = 3
	v.rects = make([]rect, len(keys))
	for i, b := range boxes {
		x0 := int(math.Round(b.x * float64(v.unitW)))
		x1 := int(math.Round((b.x+b.w)*float64(v.unitW))) - 2
		y0 := int(math.Round(b.y * float64(v.unitH)))
		y1 := int(math.Round((b.y+b.h)*float64(v.unitH))) - 2
		if x1 < x0 {
			x1 = x0
		}
		if y1 < y0 {
			y1 = y0
		}
		v.rects[i] = rect{x0, y0, x1, y1}
		v.w, v.h = max(v.w, x1+1), max(v.h, y1+1)
	}
	return v
}

func (v *kbView) render(t theme, look func(i int, k definition.Key) capLook) string {
	c := newCanvas(v.w, v.h)
	selSt := c.style(t.sel())
	markSt := c.style(lipgloss.NewStyle().Background(t.accent).Foreground(t.accentFg))
	for i, k := range v.keys {
		r := v.rects[i]
		l := look(i, k)
		bg := c.style(l.bg)
		fgSt := c.style(l.bg.Inherit(l.fg))
		switch {
		case i == v.selected:
			bg, fgSt = selSt, selSt
		case v.marked[i]:
			bg, fgSt = markSt, markSt
		}
		c.fill(r.x0, r.y0, r.x1, r.y1, bg)
		c.center(r.x0, r.x1, r.y0, l.top, fgSt)
		if r.y1 > r.y0 && l.bottom != "" {
			dim := fgSt
			if i != v.selected && !v.marked[i] {
				dim = c.style(l.bg.Foreground(t.muted))
			}
			c.center(r.x0, r.x1, r.y0+1, l.bottom, dim)
		}
	}
	return c.String()
}

func (v *kbView) hit(x, y int) int {
	for i, r := range v.rects {
		if r.has(x, y) {
			return i
		}
	}
	return -1
}

func (v *kbView) move(dx, dy int) {
	if len(v.keys) == 0 {
		return
	}
	cur := v.rects[v.selected]
	cx, cy := float64(cur.x0+cur.x1)/2/float64(v.unitW), float64(cur.y0+cur.y1)/2/float64(v.unitH)
	best, bestD := -1, math.Inf(1)
	for i, r := range v.rects {
		if i == v.selected {
			continue
		}
		x, y := float64(r.x0+r.x1)/2/float64(v.unitW), float64(r.y0+r.y1)/2/float64(v.unitH)
		ax, ay := x-cx, y-cy
		var along, across float64
		switch {
		case dx != 0:
			along, across = ax*float64(dx), math.Abs(ay)
		default:
			along, across = ay*float64(dy), math.Abs(ax)
		}
		if along <= 0.1 {
			continue
		}
		if dx != 0 && across > 0.5 {
			continue
		}
		d := along + across*3
		if d < bestD {
			best, bestD = i, d
		}
	}
	if best < 0 && dx != 0 {
		for i, r := range v.rects {
			if math.Abs(float64(r.y0-cur.y0)) <= 1 {
				if (dx > 0 && (best < 0 || r.x0 < v.rects[best].x0)) || (dx < 0 && (best < 0 || r.x0 > v.rects[best].x0)) {
					best = i
				}
			}
		}
	}
	if best >= 0 {
		v.selected = best
	}
}

func (v *kbView) find(row, col int) int {
	for i, k := range v.keys {
		if k.Row == row && k.Col == col {
			return i
		}
	}
	return -1
}
