package tui

import (
	"fmt"
	"strings"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/hanzpo/kcrn/internal/definition"
	"github.com/hanzpo/kcrn/internal/device"
)

type keyTarget int

const (
	tgtPress keyTarget = iota
	tgtCCW
	tgtCW
)

type keymapPage struct {
	layer   int
	kv      *kbView
	keysW   int
	target  keyTarget
	picker  *picker
	clip    *uint16
	kbY     int
	pickerY int
}

func newKeymapPage(a *App) *keymapPage {
	return &keymapPage{layer: a.kb.CurrentLayer}
}

func (p *keymapPage) name() string { return "Keymap" }

func (p *keymapPage) capturing() bool { return p.picker != nil }

func (p *keymapPage) help() string {
	if p.picker != nil {
		return "type to search   arrows move   tab group   enter assign   esc close"
	}
	h := "arrows select   enter change   0-9 layer   c copy   v paste   backspace clear"
	if p.selKey().Encoder >= 0 {
		h += "   e knob action"
	}
	return h
}

func layerName(k *device.Keyboard, l int) string {
	if l < len(k.Def.LayerNames) && k.Def.LayerNames[l] != "" {
		return k.Def.LayerNames[l]
	}
	return fmt.Sprintf("Layer %d", l)
}

func (p *keymapPage) ensure(a *App, w int) {
	keys := a.kb.VisibleKeys()
	if p.kv == nil || p.keysW != w || len(p.kv.keys) != len(keys) {
		sel := 0
		if p.kv != nil {
			sel = p.kv.selected
		}
		p.kv = layoutKeyboard(keys, w)
		p.kv.selected = min(sel, max(len(keys)-1, 0))
		p.keysW = w
	}
}

func (p *keymapPage) selKey() definition.Key {
	if p.kv == nil || len(p.kv.keys) == 0 {
		return definition.Key{Encoder: -1}
	}
	return p.kv.keys[p.kv.selected]
}

func (p *keymapPage) value(a *App, k definition.Key, t keyTarget) uint16 {
	switch t {
	case tgtCCW:
		return a.kb.Encoders[[3]int{p.layer, k.Encoder, 0}]
	case tgtCW:
		return a.kb.Encoders[[3]int{p.layer, k.Encoder, 1}]
	}
	return a.kb.Keymap[p.layer][k.Row][k.Col]
}

func (p *keymapPage) assign(a *App, v uint16) error {
	k := p.selKey()
	switch p.target {
	case tgtCCW:
		return a.kb.SetEncoder(p.layer, k.Encoder, false, v)
	case tgtCW:
		return a.kb.SetEncoder(p.layer, k.Encoder, true, v)
	}
	return a.kb.SetKey(p.layer, k.Row, k.Col, v)
}

func (p *keymapPage) update(a *App, msg tea.Msg) tea.Cmd {
	if p.kv == nil {
		return nil
	}
	if p.picker != nil {
		if c, ok := msg.(clickMsg); ok {
			c.y -= p.pickerY
			msg = c
		}
		done, ok, code := p.picker.update(a.kb, msg)
		if done {
			p.picker = nil
			if ok {
				name, _ := a.kb.Label(code)
				err := p.assign(a, code)
				a.setStatus("Set to "+strings.TrimSpace(name), err)
			}
		}
		return nil
	}
	switch msg := msg.(type) {
	case tea.KeyPressMsg:
		s := msg.String()
		switch s {
		case "left", "h":
			p.kv.move(-1, 0)
			p.target = tgtPress
		case "right", "l":
			p.kv.move(1, 0)
			p.target = tgtPress
		case "up", "k":
			p.kv.move(0, -1)
			p.target = tgtPress
		case "down", "j":
			p.kv.move(0, 1)
			p.target = tgtPress
		case "enter", "space":
			p.picker = newPicker(a.kb)
		case "e":
			if p.selKey().Encoder >= 0 {
				p.target = (p.target + 1) % 3
			}
		case "c":
			v := p.value(a, p.selKey(), p.target)
			p.clip = &v
			a.setStatus("Copied "+a.kb.Keycodes.Format(v), nil)
		case "v":
			if p.clip != nil {
				a.setStatus("Pasted", p.assign(a, *p.clip))
			}
		case "backspace", "delete":
			a.setStatus("Cleared", p.assign(a, 0))
		case "t":
			a.setStatus("Set to transparent", p.assign(a, 1))
		default:
			if len(s) == 1 && s[0] >= '0' && s[0] <= '9' && int(s[0]-'0') < a.kb.Layers {
				p.layer = int(s[0] - '0')
			}
		}
	case clickMsg:
		if msg.y == 0 {
			x := 0
			for l := 0; l < a.kb.Layers; l++ {
				n := len([]rune(layerName(a.kb, l))) + 2
				if msg.x >= x && msg.x < x+n {
					p.layer = l
				}
				x += n + 1
			}
			return nil
		}
		if i := p.kv.hit(msg.x, msg.y-p.kbY); i >= 0 {
			p.kv.selected = i
			p.target = tgtPress
			if msg.right {
				p.picker = newPicker(a.kb)
			}
		}
	}
	return nil
}

func (p *keymapPage) look(a *App) func(int, definition.Key) capLook {
	t := a.t
	return func(i int, k definition.Key) capLook {
		v := a.kb.Keymap[p.layer][k.Row][k.Col]
		top, _ := a.kb.Label(v)
		bottom := ""
		if strings.Contains(top, " ") && !strings.HasPrefix(top, "MO") {
			parts := strings.SplitN(top, " ", 2)
			top, bottom = parts[0], parts[1]
		}
		if k.Encoder >= 0 {
			bottom = "knob"
		}
		return capLook{top: top, bottom: bottom, bg: t.capFor(k.Color), fg: lipgloss.NewStyle().Foreground(t.keyFg)}
	}
}

func (p *keymapPage) view(a *App, w, h int) string {
	t := a.t
	p.ensure(a, w)
	var tabs []string
	for l := 0; l < a.kb.Layers; l++ {
		s := " " + layerName(a.kb, l) + " "
		if l == p.layer {
			tabs = append(tabs, t.sel().Render(s))
		} else {
			tabs = append(tabs, t.dim().Render(s))
		}
	}
	out := []string{strings.Join(tabs, " "), ""}
	p.kbY = 2
	out = append(out, p.kv.render(t, p.look(a)))
	out = append(out, "")
	p.pickerY = len(strings.Split(strings.Join(out, "\n"), "\n"))
	rest := h - p.pickerY
	if p.picker != nil {
		out = append(out, p.picker.view(t, w, rest))
	} else {
		out = append(out, p.details(a))
	}
	return strings.Join(out, "\n")
}

func (p *keymapPage) details(a *App) string {
	t := a.t
	k := p.selKey()
	line := func(label string, tg keyTarget) string {
		v := p.value(a, k, tg)
		name := a.kb.Keycodes.Format(v)
		_, title := a.kb.Label(v)
		s := padRight(label, 10) + name
		if title != name {
			s += t.dim().Render("  " + title)
		}
		if tg == p.target && k.Encoder >= 0 {
			return t.text().Render("› ") + s
		}
		return "  " + s
	}
	pos := t.dim().Render(fmt.Sprintf("  Row %d, column %d", k.Row, k.Col))
	out := []string{line("Press", tgtPress)}
	if k.Encoder >= 0 {
		out = append(out, line("Turn left", tgtCCW), line("Turn right", tgtCW))
	}
	return strings.Join(append(out, pos), "\n")
}
