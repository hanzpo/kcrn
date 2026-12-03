package tui

import (
	"fmt"
	"strings"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/hanzpo/kcrn/internal/definition"
	"github.com/hanzpo/kcrn/internal/kb"
)

type pointerPage struct {
	tabs    []string
	tab     int
	main    form
	th      form
	combo   form
	pane    keyPane
	keys    bool
	layer   int
	edit    kb.TapHold
	thSet   bool
	ths     map[[3]int]kb.TapHold
	picking int
	picker  *picker
	pickFor func(uint16) error
}

func newPointerPage(a *App) page {
	k := a.kb
	c := &k.Customize
	p := &pointerPage{tabs: []string{"Pointer", "Tap-hold", "Combos"}, keys: true, picking: -1, ths: map[[3]int]kb.TapHold{},
		edit: kb.TapHold{Term: 200}}
	keyField := func(label string, get func() uint16, set func(uint16) error) field {
		return field{label: label, kind: fAction, getText: func() string {
			if get() == 0 {
				return "None"
			}
			return k.Keycodes.Format(get())
		},
			action: func() tea.Cmd {
				p.picker, p.pickFor = newPicker(k), set
				return nil
			}}
	}
	f := &p.main
	f.fields = append(f.fields, field{label: "DPI", kind: fHeader})
	lv := func() []string {
		var out []string
		for i := range c.DPIs {
			out = append(out, fmt.Sprintf("Level %d", i+1))
		}
		return out
	}
	f.fields = append(f.fields,
		field{label: "Active level", kind: fChoice, options: lv(), get: func() int { return c.DPIIndex }, set: func(v int) error {
			if err := k.KB.SetDPIIndex(v); err != nil {
				return err
			}
			c.DPIIndex = v
			return nil
		}},
		field{label: "Levels", kind: fInt, min: 1, max: 8, get: func() int { return c.DPICount }, set: func(v int) error {
			if err := k.KB.SetDPICount(v); err != nil {
				return err
			}
			c.DPICount = v
			for len(c.DPIs) < v {
				d, _ := k.KB.DPIValue(len(c.DPIs))
				c.DPIs = append(c.DPIs, d)
			}
			c.DPIIndex = min(c.DPIIndex, v-1)
			p.main.fields[1].options = lv()[:v]
			return nil
		}})
	for i := 0; i < 8; i++ {
		i := i
		f.fields = append(f.fields, field{label: fmt.Sprintf("Level %d", i+1), kind: fInt, min: 100, max: 12000, step: 100,
			hidden: func() bool { return i >= c.DPICount || i >= len(c.DPIs) },
			get:    func() int { return c.DPIs[i] },
			set: func(v int) error {
				if err := k.KB.SetDPIValue(i, v); err != nil {
					return err
				}
				c.DPIs[i] = v
				return nil
			}})
	}
	f.fields = append(f.fields, field{label: "Direction", kind: fHeader},
		field{label: "Rotate", kind: fInt, min: 0, max: 359, unit: "°", get: func() int { return c.Angle }, set: func(v int) error {
			if err := k.KB.SetAngle(v); err != nil {
				return err
			}
			c.Angle = v
			return nil
		}})
	setAuto := func(fn func(x *kb.AutoMouse)) error {
		n := c.AutoMouse
		fn(&n)
		if err := k.KB.SetAutoMouse(n); err != nil {
			return err
		}
		c.AutoMouse = n
		return nil
	}
	var layers []string
	for i := 0; i < k.Layers; i++ {
		layers = append(layers, layerName(k, i))
	}
	off := func() bool { return !c.AutoMouse.On }
	f.fields = append(f.fields, field{label: "Mouse layer", kind: fHeader},
		field{label: "Switch layer on move", kind: fToggle, get: func() int { return b2i(c.AutoMouse.On) },
			set: func(int) error { return setAuto(func(x *kb.AutoMouse) { x.On = !x.On }) }},
		field{label: "Layer", kind: fChoice, options: layers, hidden: off, get: func() int { return c.AutoMouse.Layer },
			set: func(v int) error { return setAuto(func(x *kb.AutoMouse) { x.Layer = v }) }},
		field{label: "Movement to switch", kind: fInt, min: 1, max: 255, hidden: off, get: func() int { return c.AutoMouse.Threshold },
			set: func(v int) error { return setAuto(func(x *kb.AutoMouse) { x.Threshold = v }) }},
		field{label: "Switch back after", kind: fInt, min: 100, max: 5000, step: 50, unit: " ms", hidden: off, get: func() int { return c.AutoMouse.Timeout },
			set: func(v int) error { return setAuto(func(x *kb.AutoMouse) { x.Timeout = v }) }},
	)
	if c.Touch.Speed > 0 {
		setTouch := func(fn func(x *kb.Touch)) error {
			n := c.Touch
			fn(&n)
			if err := k.KB.SetTouch(n); err != nil {
				return err
			}
			c.Touch = n
			return nil
		}
		f.fields = append(f.fields, field{label: "Touch", kind: fHeader},
			field{label: "Speed", kind: fInt, min: 1, max: 255, get: func() int { return c.Touch.Speed }, set: func(v int) error { return setTouch(func(x *kb.Touch) { x.Speed = v }) }},
			field{label: "Tap to left click", kind: fToggle, get: func() int { return b2i(c.Touch.LeftTap) }, set: func(int) error { return setTouch(func(x *kb.Touch) { x.LeftTap = !x.LeftTap }) }},
			field{label: "Tap to right click", kind: fToggle, get: func() int { return b2i(c.Touch.RightTap) }, set: func(int) error { return setTouch(func(x *kb.Touch) { x.RightTap = !x.RightTap }) }},
		)
	}
	setG := func(fn func(g *kb.Gesture)) func(uint16) error {
		return func(v uint16) error {
			n := c.Gesture
			fn(&n)
			if err := k.KB.SetGesture(n); err != nil {
				return err
			}
			c.Gesture = n
			return nil
		}
	}
	setF := func(fn func(x *kb.ForceGesture)) func(int) error {
		return func(int) error {
			n := c.Force
			fn(&n)
			if err := k.KB.SetForceGesture(n); err != nil {
				return err
			}
			c.Force = n
			return nil
		}
	}
	f.fields = append(f.fields, field{label: "Gestures", kind: fHeader},
		keyField("Swipe up", func() uint16 { return c.Gesture.Up }, func(v uint16) error { return setG(func(g *kb.Gesture) { g.Up = v })(v) }),
		keyField("Swipe down", func() uint16 { return c.Gesture.Down }, func(v uint16) error { return setG(func(g *kb.Gesture) { g.Down = v })(v) }),
		keyField("Swipe left", func() uint16 { return c.Gesture.Left }, func(v uint16) error { return setG(func(g *kb.Gesture) { g.Left = v })(v) }),
		keyField("Swipe right", func() uint16 { return c.Gesture.Right }, func(v uint16) error { return setG(func(g *kb.Gesture) { g.Right = v })(v) }),
		field{label: "Always use gestures", kind: fToggle, get: func() int { return b2i(c.Force.Gesture) }, set: setF(func(x *kb.ForceGesture) { x.Gesture = !x.Gesture })},
		field{label: "Always scroll", kind: fToggle, get: func() int { return b2i(c.Force.Scroll) }, set: setF(func(x *kb.ForceGesture) { x.Scroll = !x.Scroll })},
	)

	p.th.fields = []field{
		keyField("Tap", func() uint16 { return p.edit.Tap }, func(v uint16) error { p.edit.Tap = v; return nil }),
		keyField("Hold", func() uint16 { return p.edit.Hold }, func(v uint16) error { p.edit.Hold = v; return nil }),
		{label: "Hold time", kind: fInt, min: 50, max: 1000, step: 10, unit: " ms", get: func() int { return p.edit.Term }, set: func(v int) error { p.edit.Term = v; return nil }},
		{label: "Save to selected key", kind: fAction, action: func() tea.Cmd { a.setStatus("Saved", p.saveTH(a)); return nil }},
		{label: "Remove from selected key", kind: fAction, hidden: func() bool { return !p.thSet }, action: func() tea.Cmd { a.setStatus("Removed", p.deleteTH(a)); return nil }},
	}

	layerOpts := append([]string{"All layers"}, layers...)
	for i := range c.Combos {
		i := i
		cb := &c.Combos[i]
		save := func(fn func()) error {
			old := *cb
			fn()
			if err := k.KB.SetCombo(*cb); err != nil {
				*cb = old
				return err
			}
			c.ComboSet[i] = true
			return nil
		}
		unset := func() bool { return !c.ComboSet[i] }
		p.combo.fields = append(p.combo.fields, field{label: fmt.Sprintf("Combo %d", i+1), kind: fHeader},
			field{label: "Keys", kind: fAction, getText: func() string { return p.comboKeys(a, cb) },
				action: func() tea.Cmd {
					p.picking, p.keys = i, true
					p.pane.multi = true
					p.pane.kv = nil
					return nil
				}},
			withHidden(keyField("Sends", func() uint16 { return cb.Tap }, func(v uint16) error { return save(func() { cb.Tap = v }) }), unset),
			field{label: "Press within", kind: fInt, min: 10, max: 500, step: 5, unit: " ms", hidden: unset, get: func() int { return cb.Timeout },
				set: func(v int) error { return save(func() { cb.Timeout = v }) }},
			field{label: "Layers", kind: fChoice, options: layerOpts, hidden: unset, get: func() int { return comboLayer(cb.LayerMask) },
				set: func(v int) error {
					return save(func() {
						cb.LayerMask = 0xFF
						if v > 0 {
							cb.LayerMask = 1 << (v - 1)
						}
					})
				}},
			field{label: "Remove", kind: fAction, hidden: unset, action: func() tea.Cmd {
				err := k.KB.DeleteCombo(i)
				if err == nil {
					c.ComboSet[i] = false
					*cb = kb.Combo{Index: i, Timeout: 50, LayerMask: 0xFF, Keys: [4]int{-1, -1, -1, -1}}
				}
				a.setStatus("Removed", err)
				return nil
			}})
	}
	if len(c.Combos) == 0 {
		p.tabs = p.tabs[:2]
	}
	return p
}

func comboLayer(mask int) int {
	for i := 0; i < 8; i++ {
		if mask == 1<<i {
			return i + 1
		}
	}
	return 0
}

func (p *pointerPage) comboKeys(a *App, cb *kb.Combo) string {
	k := a.kb
	var names []string
	for _, pos := range cb.Keys {
		if pos < 0 || k.Def == nil {
			continue
		}
		cols := k.Def.Cols
		r, c := pos/cols, pos%cols
		top, _ := k.Label(k.Keymap[0][r][c])
		if top == "" {
			top = fmt.Sprintf("%d,%d", r, c)
		}
		names = append(names, top)
	}
	if len(names) == 0 {
		return "None"
	}
	return strings.Join(names, " + ")
}

func (p *pointerPage) loadTH(a *App, key definition.Key) {
	id := [3]int{p.layer, key.Row, key.Col}
	t, ok, err := a.kb.KB.TapHold(p.layer, key.Row, key.Col)
	if err != nil {
		a.setStatus("", err)
		return
	}
	p.thSet = ok
	if ok {
		p.ths[id] = t
		p.edit = t
	} else {
		delete(p.ths, id)
		p.edit = kb.TapHold{Term: 200}
	}
}

func (p *pointerPage) saveTH(a *App) error {
	key := p.pane.current()
	e := p.edit
	e.Layer, e.Row, e.Col = p.layer, key.Row, key.Col
	if err := a.kb.KB.SetTapHold(e); err != nil {
		return err
	}
	p.ths[[3]int{e.Layer, e.Row, e.Col}] = e
	p.thSet = true
	return nil
}

func (p *pointerPage) deleteTH(a *App) error {
	key := p.pane.current()
	if err := a.kb.KB.DeleteTapHold(p.layer, key.Row, key.Col); err != nil {
		return err
	}
	delete(p.ths, [3]int{p.layer, key.Row, key.Col})
	p.thSet = false
	p.edit = kb.TapHold{Term: 200}
	return nil
}

func (p *pointerPage) name() string { return "Pointer" }
func (p *pointerPage) cur() string  { return p.tabs[p.tab] }

func (p *pointerPage) capturing() bool {
	return p.picker != nil || p.picking >= 0 || p.main.capturing() || p.th.capturing() || p.combo.capturing()
}

func (p *pointerPage) help() string {
	switch {
	case p.picker != nil:
		return "type to search   arrows move   enter assign   esc close"
	case p.picking >= 0:
		return "arrows move   space mark up to 4 keys   enter save   esc cancel"
	case p.cur() == "Tap-hold" && p.keys:
		return "arrows select   0-9 layer   enter edit   [ ] tab"
	case p.cur() == "Tap-hold":
		return "up down select   left right change   esc back to keys"
	}
	return "up down select   left right change   enter edit   [ ] tab"
}

func (p *pointerPage) update(a *App, msg tea.Msg) tea.Cmd {
	k := a.kb
	if p.picker != nil {
		done, ok, code := p.picker.update(k, msg)
		if done {
			p.picker = nil
			if ok {
				a.setStatus("Saved", p.pickFor(code))
			}
		}
		return nil
	}
	if p.picking >= 0 {
		if p.pane.handle(msg) {
			return nil
		}
		if km, ok := msg.(tea.KeyPressMsg); ok {
			switch km.String() {
			case "esc":
				p.picking = -1
			case "enter":
				var pos []int
				for _, key := range p.pane.targets() {
					pos = append(pos, key.Row*k.Def.Cols+key.Col)
				}
				if len(pos) < 2 || len(pos) > 4 {
					a.setStatus("", fmt.Errorf("mark 2 to 4 keys with space"))
					return nil
				}
				c := &k.Customize
				cb := c.Combos[p.picking]
				cb.Keys = [4]int{-1, -1, -1, -1}
				copy(cb.Keys[:], pos)
				if err := k.KB.SetCombo(cb); err != nil {
					a.setStatus("", err)
					return nil
				}
				c.Combos[p.picking], c.ComboSet[p.picking] = cb, true
				p.picking = -1
				a.setStatus("Saved", nil)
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
	switch p.cur() {
	case "Pointer":
		f = &p.main
	case "Combos":
		f = &p.combo
	default:
		f = &p.th
		p.pane.multi = false
		if p.keys {
			if p.pane.handle(msg) {
				return nil
			}
			if km, ok := msg.(tea.KeyPressMsg); ok {
				s := km.String()
				switch {
				case s == "enter":
					p.keys = false
					p.loadTH(a, p.pane.current())
				case len(s) == 1 && s[0] >= '0' && s[0] <= '9' && int(s[0]-'0') < k.Layers:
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

func (p *pointerPage) view(a *App, w, h int) string {
	t := a.t
	k := a.kb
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
	keyboard := func(label func(key definition.Key) string) {
		p.pane.ensure(k.VisibleKeys(), w)
		p.pane.y = len(out)
		out = append(out, p.pane.kv.render(t, func(i int, key definition.Key) capLook {
			top, _ := k.Label(k.Keymap[p.layer][key.Row][key.Col])
			return capLook{top: top, bottom: label(key), bg: t.capFor(key.Color), fg: lipgloss.NewStyle().Foreground(t.keyFg)}
		}), "")
	}
	rest := func() int { return h - len(strings.Split(strings.Join(out, "\n"), "\n")) }
	switch {
	case p.picking >= 0:
		keyboard(func(definition.Key) string { return "" })
		out = append(out, t.bold().Render(fmt.Sprintf("Keys for combo %d", p.picking+1)))
	case p.cur() == "Pointer":
		out = append(out, p.main.view(t, w, h-2))
	case p.cur() == "Combos":
		out = append(out, p.combo.view(t, w, h-2))
	default:
		out[0] += t.dim().Render("   " + layerName(k, p.layer))
		keyboard(func(key definition.Key) string {
			if th, ok := p.ths[[3]int{p.layer, key.Row, key.Col}]; ok {
				if th.Hold == 0 {
					return "TH"
				}
				return "TH " + strings.TrimPrefix(k.Keycodes.Format(th.Hold), "KC_")
			}
			return ""
		})
		body := p.th.view(t, w, rest())
		if p.keys {
			body = t.dim().Render(plainForm(body))
		}
		out = append(out, body)
	}
	return strings.Join(out, "\n")
}

func withHidden(f field, h func() bool) field {
	f.hidden = h
	return f
}
