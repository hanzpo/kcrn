package tui

import (
	"strings"

	tea "charm.land/bubbletea/v2"
)

type lineInput struct {
	value  []rune
	cursor int
	limit  int
}

func newInput(s string) lineInput {
	r := []rune(s)
	return lineInput{value: r, cursor: len(r)}
}

func (in *lineInput) String() string { return string(in.value) }

func (in *lineInput) handle(msg tea.KeyPressMsg) bool {
	switch msg.String() {
	case "left", "ctrl+b":
		if in.cursor > 0 {
			in.cursor--
		}
	case "right", "ctrl+f":
		if in.cursor < len(in.value) {
			in.cursor++
		}
	case "home", "ctrl+a":
		in.cursor = 0
	case "end", "ctrl+e":
		in.cursor = len(in.value)
	case "backspace", "ctrl+h":
		if in.cursor > 0 {
			in.value = append(in.value[:in.cursor-1], in.value[in.cursor:]...)
			in.cursor--
		}
	case "delete", "ctrl+d":
		if in.cursor < len(in.value) {
			in.value = append(in.value[:in.cursor], in.value[in.cursor+1:]...)
		}
	case "ctrl+u":
		in.value, in.cursor = nil, 0
	case "ctrl+w":
		i := in.cursor
		for i > 0 && in.value[i-1] == ' ' {
			i--
		}
		for i > 0 && in.value[i-1] != ' ' {
			i--
		}
		in.value = append(in.value[:i], in.value[in.cursor:]...)
		in.cursor = i
	default:
		txt := msg.Text
		if txt == "" {
			return false
		}
		rs := []rune(txt)
		if in.limit > 0 && len(in.value)+len(rs) > in.limit {
			return true
		}
		nv := append([]rune{}, in.value[:in.cursor]...)
		nv = append(nv, rs...)
		in.value = append(nv, in.value[in.cursor:]...)
		in.cursor += len(rs)
	}
	return true
}

func (in *lineInput) view(t theme, focused bool) string {
	if !focused {
		return t.text().Render(string(in.value))
	}
	before := string(in.value[:in.cursor])
	at, after := " ", ""
	if in.cursor < len(in.value) {
		at, after = string(in.value[in.cursor]), string(in.value[in.cursor+1:])
	}
	return t.text().Render(before) + t.sel().Render(at) + t.text().Render(after)
}

func trimSpaces(s string) string { return strings.TrimSpace(s) }
