package tui

import (
	"image/color"

	"charm.land/lipgloss/v2"
)

type theme struct {
	dark      bool
	fg        color.Color
	muted     color.Color
	faint     color.Color
	accent    color.Color
	accentFg  color.Color
	alpha     color.Color
	mod       color.Color
	keyAccent color.Color
	keyFg     color.Color
	danger    color.Color
	ok        color.Color
	selBg     color.Color
}

func newTheme(dark bool) theme {
	ld := lipgloss.LightDark(dark)
	return theme{
		dark:      dark,
		fg:        ld(lipgloss.Color("#1d1d1f"), lipgloss.Color("#f2f2f2")),
		muted:     ld(lipgloss.Color("#6e6e73"), lipgloss.Color("#9a9aa0")),
		faint:     ld(lipgloss.Color("#c7c7cc"), lipgloss.Color("#48484a")),
		accent:    ld(lipgloss.Color("#0a66d8"), lipgloss.Color("#4c9bff")),
		accentFg:  lipgloss.Color("#ffffff"),
		alpha:     ld(lipgloss.Color("#e5e5ea"), lipgloss.Color("#3a3a3c")),
		mod:       ld(lipgloss.Color("#d1d1d6"), lipgloss.Color("#2c2c2e")),
		keyAccent: ld(lipgloss.Color("#f4c7a8"), lipgloss.Color("#7a4a2c")),
		keyFg:     ld(lipgloss.Color("#1d1d1f"), lipgloss.Color("#ececec")),
		danger:    ld(lipgloss.Color("#c4271d"), lipgloss.Color("#ff6961")),
		ok:        ld(lipgloss.Color("#1f8a3b"), lipgloss.Color("#5bd27a")),
		selBg:     ld(lipgloss.Color("#0a66d8"), lipgloss.Color("#3a82f7")),
	}
}

func (t theme) text() lipgloss.Style  { return lipgloss.NewStyle().Foreground(t.fg) }
func (t theme) dim() lipgloss.Style   { return lipgloss.NewStyle().Foreground(t.muted) }
func (t theme) bold() lipgloss.Style  { return lipgloss.NewStyle().Foreground(t.fg).Bold(true) }
func (t theme) title() lipgloss.Style { return lipgloss.NewStyle().Foreground(t.fg).Bold(true) }
func (t theme) errStyle() lipgloss.Style {
	return lipgloss.NewStyle().Foreground(t.danger)
}
func (t theme) okStyle() lipgloss.Style { return lipgloss.NewStyle().Foreground(t.ok) }
func (t theme) sel() lipgloss.Style {
	return lipgloss.NewStyle().Background(t.selBg).Foreground(t.accentFg)
}
func (t theme) accentText() lipgloss.Style { return lipgloss.NewStyle().Foreground(t.accent) }

func (t theme) capStyle() lipgloss.Style {
	return lipgloss.NewStyle().Background(t.alpha).Foreground(t.keyFg)
}

func (t theme) capFor(color string) lipgloss.Style {
	bg := t.alpha
	switch color {
	case "mod":
		bg = t.mod
	case "accent":
		bg = t.keyAccent
	}
	return lipgloss.NewStyle().Background(bg)
}
