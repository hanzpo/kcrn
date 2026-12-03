package tui

import (
	"fmt"

	"charm.land/lipgloss/v2"
)

func hsvHex(h, s, v int) string {
	hf := float64(h) / 255 * 360
	sf := float64(s) / 255
	vf := float64(v) / 255
	c := vf * sf
	x := c * (1 - abs(mod(hf/60, 2)-1))
	m := vf - c
	var r, g, b float64
	switch {
	case hf < 60:
		r, g, b = c, x, 0
	case hf < 120:
		r, g, b = x, c, 0
	case hf < 180:
		r, g, b = 0, c, x
	case hf < 240:
		r, g, b = 0, x, c
	case hf < 300:
		r, g, b = x, 0, c
	default:
		r, g, b = c, 0, x
	}
	return fmt.Sprintf("#%02x%02x%02x", int((r+m)*255), int((g+m)*255), int((b+m)*255))
}

func abs(f float64) float64 {
	if f < 0 {
		return -f
	}
	return f
}

func mod(a, b float64) float64 {
	for a >= b {
		a -= b
	}
	return a
}

func swatch(h, s, v int) lipgloss.Style {
	return lipgloss.NewStyle().Background(lipgloss.Color(hsvHex(h, s, v)))
}

func readableOn(h, s, v int) lipgloss.Style {
	if v > 150 && (s < 140 || (h > 20 && h < 140)) {
		return lipgloss.NewStyle().Foreground(lipgloss.Color("#1d1d1f"))
	}
	return lipgloss.NewStyle().Foreground(lipgloss.Color("#ffffff"))
}
