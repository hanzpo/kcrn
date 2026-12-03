package tui

import (
	"regexp"
	"strings"

	"charm.land/lipgloss/v2"
)

type canvas struct {
	w, h   int
	runes  [][]rune
	styles [][]int
	pal    []lipgloss.Style
}

func newCanvas(w, h int) *canvas {
	c := &canvas{w: w, h: h, pal: []lipgloss.Style{lipgloss.NewStyle()}}
	c.runes = make([][]rune, h)
	c.styles = make([][]int, h)
	for y := range c.runes {
		c.runes[y] = []rune(strings.Repeat(" ", w))
		c.styles[y] = make([]int, w)
	}
	return c
}

func (c *canvas) style(s lipgloss.Style) int {
	c.pal = append(c.pal, s)
	return len(c.pal) - 1
}

func (c *canvas) fill(x0, y0, x1, y1 int, st int) {
	for y := max(y0, 0); y <= y1 && y < c.h; y++ {
		for x := max(x0, 0); x <= x1 && x < c.w; x++ {
			c.runes[y][x] = ' '
			c.styles[y][x] = st
		}
	}
}

func (c *canvas) text(x, y int, s string, st int) {
	if y < 0 || y >= c.h {
		return
	}
	for _, r := range s {
		if x >= 0 && x < c.w {
			c.runes[y][x] = r
			if st >= 0 {
				c.styles[y][x] = st
			}
		}
		x++
	}
}

func (c *canvas) center(x0, x1, y int, s string, st int) {
	w := x1 - x0 + 1
	rs := []rune(s)
	if len(rs) > w {
		rs = rs[:w]
	}
	c.text(x0+(w-len(rs))/2, y, string(rs), st)
}

func (c *canvas) String() string {
	var sb strings.Builder
	for y := 0; y < c.h; y++ {
		start := 0
		for x := 1; x <= c.w; x++ {
			if x == c.w || c.styles[y][x] != c.styles[y][start] {
				seg := string(c.runes[y][start:x])
				if c.styles[y][start] == 0 {
					sb.WriteString(seg)
				} else {
					sb.WriteString(c.pal[c.styles[y][start]].Render(seg))
				}
				start = x
			}
		}
		if y < c.h-1 {
			sb.WriteByte('\n')
		}
	}
	return sb.String()
}

var ansiRe = regexp.MustCompile("\x1b\\[[0-9;:]*[a-zA-Z]")
