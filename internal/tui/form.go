package tui

import (
	"fmt"
	"strconv"
	"strings"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
)

type fieldKind int

const (
	fHeader fieldKind = iota
	fChoice
	fInt
	fToggle
	fAction
	fText
	fInfo
)

type field struct {
	label   string
	kind    fieldKind
	options []string
	values  []int
	min     int
	max     int
	step    int
	unit    string
	get     func() int
	set     func(int) error
	getText func() string
	setText func(string) error
	action  func() tea.Cmd
	hidden  func() bool
	format  func(int) string
	parse   func(string) (int, error)
	swatch  func() lipgloss.Style
}

type form struct {
	fields  []field
	cursor  int
	editing bool
	input   lineInput
	offset  int
}

func (f *form) visible() []int {
	var out []int
	for i, fl := range f.fields {
		if fl.hidden != nil && fl.hidden() {
			continue
		}
		out = append(out, i)
	}
	return out
}

func selectable(fl field) bool { return fl.kind != fHeader && fl.kind != fInfo }

func (f *form) current() *field {
	vis := f.visible()
	for _, i := range vis {
		if i == f.cursor && selectable(f.fields[i]) {
			return &f.fields[i]
		}
	}
	for _, i := range vis {
		if selectable(f.fields[i]) {
			f.cursor = i
			return &f.fields[i]
		}
	}
	return nil
}

func (f *form) moveCursor(d int) {
	f.current()
	vis := f.visible()
	pos := -1
	for p, i := range vis {
		if i == f.cursor {
			pos = p
		}
	}
	for p := pos + d; p >= 0 && p < len(vis); p += d {
		if selectable(f.fields[vis[p]]) {
			f.cursor = vis[p]
			return
		}
	}
}

func (fl *field) choiceIndex() int {
	v := fl.get()
	if fl.values == nil {
		return v
	}
	for i, x := range fl.values {
		if x == v {
			return i
		}
	}
	return 0
}

func (fl *field) choiceValue(i int) int {
	if fl.values == nil {
		return i
	}
	return fl.values[i]
}

func (f *form) capturing() bool { return f.editing }

func (f *form) update(msg tea.Msg) (tea.Cmd, error) {
	key, ok := msg.(tea.KeyPressMsg)
	if !ok {
		return nil, nil
	}
	fl := f.current()
	if f.editing && fl != nil {
		switch key.String() {
		case "esc":
			f.editing = false
		case "enter":
			f.editing = false
			s := trimSpaces(f.input.String())
			if fl.kind == fText {
				return nil, fl.setText(s)
			}
			var n int
			var err error
			if fl.parse != nil {
				n, err = fl.parse(s)
			} else {
				n, err = strconv.Atoi(s)
			}
			if err != nil {
				return nil, fmt.Errorf("%q is not a number", s)
			}
			if n < fl.min || n > fl.max {
				if fl.format != nil {
					return nil, fmt.Errorf("enter a value from %s to %s", fl.format(fl.min), fl.format(fl.max))
				}
				return nil, fmt.Errorf("enter a value from %d to %d", fl.min, fl.max)
			}
			return nil, fl.set(n)
		default:
			f.input.handle(key)
		}
		return nil, nil
	}
	switch key.String() {
	case "up", "k":
		f.moveCursor(-1)
	case "down", "j":
		f.moveCursor(1)
	case "left", "h", "right", "l", "shift+left", "shift+right", "H", "L":
		if fl == nil {
			return nil, nil
		}
		d := 1
		if s := key.String(); s == "left" || s == "h" || s == "shift+left" || s == "H" {
			d = -1
		}
		big := strings.HasPrefix(key.String(), "shift") || key.String() == "H" || key.String() == "L"
		switch fl.kind {
		case fChoice:
			i := fl.choiceIndex() + d
			if i < 0 || i >= len(fl.options) {
				return nil, nil
			}
			return nil, fl.set(fl.choiceValue(i))
		case fInt:
			step := max(fl.step, 1)
			if big {
				step *= 10
			}
			v := min(max(fl.get()+d*step, fl.min), fl.max)
			if v == fl.get() {
				return nil, nil
			}
			return nil, fl.set(v)
		case fToggle:
			want := 0
			if d > 0 {
				want = 1
			}
			if fl.get() != want {
				return nil, fl.set(want)
			}
		}
	case "enter", "space", " ":
		if fl == nil {
			return nil, nil
		}
		switch fl.kind {
		case fToggle:
			return nil, fl.set(1 - fl.get())
		case fAction:
			return fl.action(), nil
		case fChoice:
			if key.String() == "enter" {
				return nil, fl.set(fl.choiceValue((fl.choiceIndex() + 1) % len(fl.options)))
			}
		case fInt:
			txt := strconv.Itoa(fl.get())
			if fl.parse != nil && fl.format != nil {
				txt = strings.Fields(fl.format(fl.get()))[0]
			}
			f.editing, f.input = true, newInput(txt)
		case fText:
			f.editing, f.input = true, newInput(fl.getText())
		}
	}
	return nil, nil
}

func (f *form) view(t theme, w, h int) string {
	f.current()
	vis := f.visible()
	labelW := 0
	for _, i := range vis {
		if f.fields[i].kind != fHeader {
			labelW = max(labelW, lipgloss.Width(f.fields[i].label))
		}
	}
	labelW = min(labelW+2, w/2)
	var lines []string
	curLine := 0
	for n, i := range vis {
		fl := &f.fields[i]
		if fl.kind == fHeader {
			if n > 0 {
				lines = append(lines, "")
			}
			lines = append(lines, t.bold().Render(fl.label))
			continue
		}
		active := i == f.cursor
		if active {
			curLine = len(lines)
		}
		label := t.dim().Render(padRight(fl.label, labelW))
		if active {
			label = t.text().Render(padRight(fl.label, labelW))
		}
		lines = append(lines, label+f.value(t, fl, active))
	}
	if h > 0 && len(lines) > h {
		if curLine < f.offset {
			f.offset = curLine
		}
		if curLine >= f.offset+h {
			f.offset = curLine - h + 1
		}
		f.offset = min(f.offset, len(lines)-h)
		lines = lines[f.offset : f.offset+h]
	}
	return strings.Join(lines, "\n")
}

func (f *form) value(t theme, fl *field, active bool) string {
	if active && f.editing {
		return f.input.view(t, true) + t.dim().Render("  enter to save, esc to cancel")
	}
	var s string
	switch fl.kind {
	case fChoice:
		i := fl.choiceIndex()
		if i >= 0 && i < len(fl.options) {
			s = fl.options[i]
		} else {
			s = strconv.Itoa(fl.get())
		}
		if active {
			l, r := " ", " "
			if i > 0 {
				l = "‹"
			}
			if i < len(fl.options)-1 {
				r = "›"
			}
			return t.dim().Render(l+" ") + t.sel().Render(" "+s+" ") + t.dim().Render(" "+r)
		}
	case fInt:
		v := fl.get()
		if fl.format != nil {
			s = fl.format(v)
		} else {
			s = strconv.Itoa(v) + fl.unit
		}
		bar := ""
		if fl.max > fl.min && fl.max-fl.min <= 1000 {
			n := 20
			fill := (v - fl.min) * n / (fl.max - fl.min)
			bar = "  " + lipgloss.NewStyle().Foreground(t.accent).Render(strings.Repeat("━", fill)) + lipgloss.NewStyle().Foreground(t.faint).Render(strings.Repeat("━", n-fill))
		}
		if fl.swatch != nil {
			bar += "  " + fl.swatch().Render("    ")
		}
		if active {
			return t.sel().Render(" "+s+" ") + bar
		}
		return t.text().Render(" "+s+" ") + bar
	case fToggle:
		on := fl.get() != 0
		s = "Off"
		if on {
			s = "On"
		}
		box := "[ ]"
		if on {
			box = "[x]"
		}
		if active {
			return t.sel().Render(" " + box + " " + s + " ")
		}
		return t.text().Render(" " + box + " " + s)
	case fAction:
		label := "Run"
		if fl.getText != nil {
			label = fl.getText()
		}
		if active {
			return t.sel().Render(" " + label + " ")
		}
		return t.dim().Render(" " + label + " ")
	case fText:
		s = fl.getText()
		if s == "" {
			s = " "
		}
		if active {
			return t.sel().Render(" " + s + " ")
		}
	case fInfo:
		return t.text().Render(fl.getText())
	}
	return t.text().Render(s)
}

func padRight(s string, w int) string {
	n := lipgloss.Width(s)
	if n >= w {
		return s
	}
	return s + strings.Repeat(" ", w-n)
}
