package tui

import (
	"fmt"
	"strings"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/hanzpo/kcrn/internal/definition"
	"github.com/hanzpo/kcrn/internal/kb"
)

var latchNames = []string{"None", "Latch", "Turbo", "Repeat macro"}

type keySettingsPage struct {
	tabs    []string
	tab     int
	snap    form
	latch   form
	pane    keyPane
	keys    bool
	layer   int
	edit    kb.LatchKey
	picker  *picker
	pickFor func(uint16) error
}

func newKeySettingsPage(a *App) page {
	k := a.kb
	p := &keySettingsPage{keys: true, edit: kb.LatchKey{Type: kb.LatchKeyT, Repeat: 10}}
	if k.SnapCount > 0 {
		p.tabs = append(p.tabs, "Snap Click")
		for i := range k.Snaps {
			i := i
			pair := &k.Snaps[i]
			save := func(fn func()) error {
				old := *pair
				fn()
				if err := k.KB.SetSnapClicks(i, []kb.SnapPair{*pair}); err != nil {
					*pair = old
					return err
				}
				return nil
			}
			keyField := func(label string, ptr *int) field {
				return field{label: label, kind: fAction, hidden: func() bool { return pair.Type == 0 },
					getText: func() string { return k.Keycodes.Format(uint16(*ptr)) },
					action: func() tea.Cmd {
						p.picker = newPicker(k)
						p.pickFor = func(v uint16) error {
							if v > 0xFF {
								return fmt.Errorf("Snap Click needs a basic key")
							}
							return save(func() { *ptr = int(v) })
						}
						return nil
					}}
			}
			p.snap.fields = append(p.snap.fields,
				field{label: fmt.Sprintf("Pair %d", i+1), kind: fHeader},
				field{label: "Mode", kind: fChoice, options: kb.SnapTypes, get: func() int { return pair.Type }, set: func(v int) error { return save(func() { pair.Type = v }) }},
				keyField("First key", &pair.Key1), keyField("Second key", &pair.Key2))
		}
	}
	if k.Features.Latch {
		p.tabs = append(p.tabs, "Latch and turbo")
		p.latch.fields = []field{
			{label: "Function", kind: fChoice, options: latchNames, get: func() int { return p.edit.Type }, set: func(v int) error { p.edit.Type = v; return nil }},
			{label: "Repeat", kind: fInt, min: 1, max: 255, get: func() int { return p.edit.Repeat }, set: func(v int) error { p.edit.Repeat = v; return nil },
				hidden: func() bool { return p.edit.Type == kb.LatchDelete || p.edit.Type == kb.LatchKeyT }},
			{label: "Save to selected key", kind: fAction, action: func() tea.Cmd { a.setStatus("Saved", p.saveLatch(a)); return nil }},
		}
	}
	return p
}

func (p *keySettingsPage) name() string { return "Key settings" }
func (p *keySettingsPage) cur() string  { return p.tabs[p.tab] }
func (p *keySettingsPage) capturing() bool {
	return p.picker != nil || p.snap.capturing() || p.latch.capturing()
}

func (p *keySettingsPage) help() string {
	if p.picker != nil {
		return "type to search   arrows move   enter assign   esc close"
	}
	if p.cur() == "Latch and turbo" && p.keys {
		return "arrows select   0-9 layer   enter edit   [ ] tab"
	}
	if p.cur() == "Latch and turbo" {
		return "up down select   left right change   esc back to keys"
	}
	return "up down select   left right change   enter pick key   [ ] tab"
}

func (p *keySettingsPage) latchAt(a *App, layer, row, col int) *kb.LatchKey {
	for i := range a.kb.Latches {
		l := &a.kb.Latches[i]
		if l.Layer == layer && l.Row == row && l.Col == col && l.Type != kb.LatchDelete {
			return l
		}
	}
	return nil
}

func (p *keySettingsPage) saveLatch(a *App) error {
	k := a.kb
	key := p.pane.current()
	e := p.edit
	e.Layer, e.Row, e.Col = p.layer, key.Row, key.Col
	existing := p.latchAt(a, e.Layer, e.Row, e.Col)
	if existing == nil && e.Type != kb.LatchDelete && k.LatchLimit > 0 && len(k.Latches) >= k.LatchLimit {
		return fmt.Errorf("the keyboard holds %d latch and turbo keys", k.LatchLimit)
	}
	if err := k.KB.SetLatch(e); err != nil {
		return err
	}
	if existing != nil {
		*existing = e
	} else if e.Type != kb.LatchDelete {
		k.Latches = append(k.Latches, e)
	}
	var keep []kb.LatchKey
	for _, l := range k.Latches {
		if l.Type != kb.LatchDelete {
			keep = append(keep, l)
		}
	}
	k.Latches = keep
	return nil
}

func (p *keySettingsPage) update(a *App, msg tea.Msg) tea.Cmd {
	if p.picker != nil {
		done, ok, code := p.picker.update(a.kb, msg)
		if done {
			p.picker = nil
			if ok {
				a.setStatus("Saved", p.pickFor(code))
			}
		}
		return nil
	}
	if km, ok := msg.(tea.KeyPressMsg); ok && !p.capturing() {
		switch km.String() {
		case "]":
			p.tab = (p.tab + 1) % len(p.tabs)
			return nil
		case "[":
			p.tab = (p.tab + len(p.tabs) - 1) % len(p.tabs)
			return nil
		}
	}
	var f *form
	if p.cur() == "Snap Click" {
		f = &p.snap
	} else {
		f = &p.latch
		if p.keys {
			if p.pane.handle(msg) {
				return nil
			}
			if km, ok := msg.(tea.KeyPressMsg); ok {
				s := km.String()
				switch {
				case s == "enter":
					p.keys = false
					key := p.pane.current()
					if l := p.latchAt(a, p.layer, key.Row, key.Col); l != nil {
						p.edit = *l
					} else {
						p.edit.Type = kb.LatchKeyT
					}
				case len(s) == 1 && s[0] >= '0' && s[0] <= '9' && int(s[0]-'0') < a.kb.Layers:
					p.layer = int(s[0] - '0')
				}
			}
			return nil
		}
		if km, ok := msg.(tea.KeyPressMsg); ok && km.String() == "esc" && !f.capturing() {
			p.keys = true
			return nil
		}
	}
	cmd, err := f.update(msg)
	if err != nil {
		a.setStatus("", err)
	}
	return cmd
}

func (p *keySettingsPage) view(a *App, w, h int) string {
	t := a.t
	if p.picker != nil {
		return p.picker.view(t, w, h)
	}
	var tabs []string
	for i, s := range p.tabs {
		if i == p.tab {
			tabs = append(tabs, t.sel().Render(" "+s+" "))
		} else {
			tabs = append(tabs, t.dim().Render(" "+s+" "))
		}
	}
	out := []string{strings.Join(tabs, " "), ""}
	if p.cur() == "Snap Click" {
		out = append(out, p.snap.view(t, w, h-2))
		return strings.Join(out, "\n")
	}
	out[0] += t.dim().Render("   " + layerName(a.kb, p.layer))
	p.pane.ensure(a.kb.VisibleKeys(), w)
	p.pane.y = len(out)
	out = append(out, p.pane.kv.render(t, func(i int, key definition.Key) capLook {
		top, _ := a.kb.Label(a.kb.Keymap[p.layer][key.Row][key.Col])
		l := capLook{top: top, bg: t.capFor(key.Color), fg: lipgloss.NewStyle().Foreground(t.keyFg)}
		if lt := p.latchAt(a, p.layer, key.Row, key.Col); lt != nil {
			l.bottom = latchNames[lt.Type]
		}
		return l
	}), "")
	body := p.latch.view(t, w, h-len(strings.Split(strings.Join(out, "\n"), "\n")))
	if p.keys {
		body = t.dim().Render(plainForm(body))
	}
	out = append(out, body)
	return strings.Join(out, "\n")
}
