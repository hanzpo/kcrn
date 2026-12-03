package tui

import (
	"fmt"
	"strings"

	tea "charm.land/bubbletea/v2"
	"github.com/hanzpo/kcrn/internal/device"
)

type pickItem struct {
	code  uint16
	name  string
	label string
	title string
}

type pickGroup struct {
	label string
	items []pickItem
}

type picker struct {
	groups  []pickGroup
	group   int
	cursor  int
	search  lineInput
	cols    int
	cells   []rect
	results []pickItem
	parsed  *pickItem
}

func newPicker(k *device.Keyboard) *picker {
	p := &picker{cols: 8}
	seen := map[string]bool{}
	add := func(g *pickGroup, name, label, title string) {
		v, err := k.Keycodes.Parse(name)
		if err != nil {
			return
		}
		if label == "" {
			label, _ = k.Label(v)
		}
		if title == "" {
			title = name
		}
		g.items = append(g.items, pickItem{code: v, name: k.Keycodes.Format(v), label: label, title: title})
		seen[name] = true
	}
	for _, g := range k.Groups {
		if g.ID == "custom" || g.ID == "macro" {
			continue
		}
		pg := pickGroup{label: groupLabel(g.ID, g.Label)}
		for _, kc := range g.Keycodes {
			label := kc.ShortName
			if label == "" {
				label = kc.Name
			}
			add(&pg, kc.Code, strings.ReplaceAll(label, "<br/>", " "), kc.Title)
		}
		if len(pg.items) > 0 {
			p.groups = append(p.groups, pg)
		}
	}
	if len(p.groups) == 0 {
		basic := pickGroup{label: "Basic"}
		for _, n := range k.Keycodes.Names() {
			if strings.HasPrefix(n, "KC_") && !seen[n] {
				add(&basic, n, "", "")
			}
		}
		p.groups = append(p.groups, basic)
	}
	layers := pickGroup{label: "Layers"}
	for _, fn := range []string{"MO", "TG", "TO", "TT", "OSL", "DF"} {
		for l := 0; l < k.Layers; l++ {
			add(&layers, fmt.Sprintf("%s(%d)", fn, l), fmt.Sprintf("%s %d", fn, l), layerTitle(fn, l))
		}
	}
	p.groups = append(p.groups, layers)
	if k.MacroCount > 0 {
		mg := pickGroup{label: "Macros"}
		for i := 0; i < k.MacroCount; i++ {
			add(&mg, fmt.Sprintf("MACRO(%d)", i), fmt.Sprintf("M%d", i), fmt.Sprintf("Macro %d", i))
		}
		p.groups = append(p.groups, mg)
	}
	if len(k.Def.Custom) > 0 {
		cg := pickGroup{label: "Keychron"}
		for i, c := range k.Def.Custom {
			label := c.ShortName
			if label == "" {
				label = c.Name
			}
			add(&cg, fmt.Sprintf("CUSTOM(%d)", i), label, c.Title)
		}
		p.groups = append(p.groups, cg)
	}
	p.refresh(k)
	return p
}

func groupLabel(id, label string) string {
	m := map[string]string{"basic": "Basic", "wt_lighting": "Lighting", "media": "Media", "mouse": "Mouse",
		"modtap": "Mod tap", "special": "Shifted", "qmk_lighting": "QMK lighting"}
	if s, ok := m[id]; ok {
		return s
	}
	if label == "" {
		return id
	}
	return strings.ToUpper(label[:1]) + label[1:]
}

func layerTitle(fn string, l int) string {
	return map[string]string{
		"MO": "Hold for layer %d", "TG": "Toggle layer %d", "TO": "Switch to layer %d",
		"TT": "Hold or tap to toggle layer %d", "OSL": "Next key uses layer %d", "DF": "Make layer %d the default",
	}[fn]
}

func (p *picker) refresh(k *device.Keyboard) {
	q := strings.ToLower(trimSpaces(p.search.String()))
	p.parsed = nil
	if q == "" {
		p.results = p.groups[p.group].items
	} else {
		p.results = nil
		for _, g := range p.groups {
			for _, it := range g.items {
				if strings.Contains(strings.ToLower(it.name), q) || strings.Contains(strings.ToLower(it.label), q) || strings.Contains(strings.ToLower(it.title), q) {
					p.results = append(p.results, it)
				}
			}
		}
		if v, err := k.Keycodes.Parse(strings.ToUpper(trimSpaces(p.search.String()))); err == nil {
			l, _ := k.Label(v)
			p.parsed = &pickItem{code: v, name: k.Keycodes.Format(v), label: l}
		}
	}
	if p.cursor >= len(p.results) {
		p.cursor = max(len(p.results)-1, 0)
	}
}

func (p *picker) chosen() (pickItem, bool) {
	if p.cursor < len(p.results) {
		return p.results[p.cursor], true
	}
	if p.parsed != nil {
		return *p.parsed, true
	}
	return pickItem{}, false
}

func (p *picker) update(k *device.Keyboard, msg tea.Msg) (done, ok bool, code uint16) {
	switch msg := msg.(type) {
	case tea.KeyPressMsg:
		switch msg.String() {
		case "esc":
			return true, false, 0
		case "enter":
			if it, ok := p.chosen(); ok {
				return true, true, it.code
			}
		case "tab":
			if trimSpaces(p.search.String()) == "" {
				p.group, p.cursor = (p.group+1)%len(p.groups), 0
			}
		case "shift+tab":
			if trimSpaces(p.search.String()) == "" {
				p.group, p.cursor = (p.group+len(p.groups)-1)%len(p.groups), 0
			}
		case "left":
			p.cursor = max(p.cursor-1, 0)
		case "right":
			p.cursor = min(p.cursor+1, max(len(p.results)-1, 0))
		case "up":
			if p.cursor >= p.cols {
				p.cursor -= p.cols
			}
		case "down":
			if p.cursor+p.cols < len(p.results) {
				p.cursor += p.cols
			}
		default:
			if p.search.handle(msg) {
				p.cursor = 0
			}
		}
		p.refresh(k)
	case clickMsg:
		for i, r := range p.cells {
			if r.has(msg.x, msg.y) {
				if i < len(p.groups) && r.y0 == 0 {
					p.group, p.cursor = i, 0
					p.search = lineInput{}
					p.refresh(k)
					return false, false, 0
				}
				idx := i - len(p.groups)
				if idx >= 0 && idx < len(p.results) {
					return true, true, p.results[idx].code
				}
			}
		}
	}
	return false, false, 0
}

func (p *picker) view(t theme, w, h int) string {
	p.cells = nil
	var tabs []string
	x := 0
	searching := trimSpaces(p.search.String()) != ""
	for i, g := range p.groups {
		s := " " + g.label + " "
		if i == p.group && !searching {
			tabs = append(tabs, t.sel().Render(s))
		} else {
			tabs = append(tabs, t.dim().Render(s))
		}
		p.cells = append(p.cells, rect{x, 0, x + len([]rune(s)) - 1, 0})
		x += len([]rune(s)) + 1
	}
	lines := []string{strings.Join(tabs, " ")}
	lines = append(lines, t.dim().Render("Search ")+p.search.view(t, true))
	cellW := 12
	p.cols = max(w/cellW, 1)
	rows := max(h-4, 1)
	first := (p.cursor / p.cols) - rows + 1
	if first < 0 {
		first = 0
	}
	for r := first; r < first+rows; r++ {
		var cells []string
		for c := 0; c < p.cols; c++ {
			i := r*p.cols + c
			if i >= len(p.results) {
				break
			}
			lbl := p.results[i].label
			if lbl == "" {
				lbl = p.results[i].name
			}
			rs := []rune(lbl)
			if len(rs) > cellW-2 {
				rs = rs[:cellW-2]
			}
			s := padRight(" "+string(rs), cellW-1)
			if i == p.cursor {
				cells = append(cells, t.sel().Render(s))
			} else {
				cells = append(cells, t.capStyle().Render(s))
			}
			for len(p.cells) < len(p.groups)+i {
				p.cells = append(p.cells, rect{-1, -1, -1, -1})
			}
			p.cells = append(p.cells, rect{c * cellW, len(lines), c*cellW + cellW - 2, len(lines)})
		}
		if len(cells) == 0 {
			break
		}
		lines = append(lines, strings.Join(cells, " "))
	}
	info := ""
	if it, ok := p.chosen(); ok {
		info = t.text().Render(it.name)
		if it.title != "" && it.title != it.name {
			info += t.dim().Render("  " + it.title)
		}
	} else if searching {
		info = t.dim().Render("No match. Type a keycode such as LT(1,KC_A) or LCTL(KC_C).")
	}
	lines = append(lines, info)
	return strings.Join(lines, "\n")
}
