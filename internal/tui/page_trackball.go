package tui

import (
	"fmt"
	"strings"

	tea "charm.land/bubbletea/v2"
	"github.com/hanzpo/kcrn/internal/device"
	"github.com/hanzpo/kcrn/internal/mouse"
)

type formPage struct {
	title  string
	f      form
	picker *picker
	pickFn func(uint16) error
	k      *device.Keyboard
}

func (p *formPage) name() string    { return p.title }
func (p *formPage) capturing() bool { return p.picker != nil || p.f.capturing() }
func (p *formPage) help() string {
	if p.picker != nil {
		return "type to search   arrows move   enter assign   esc close"
	}
	return "up down select   left right change   enter edit"
}

func (p *formPage) update(a *App, msg tea.Msg) tea.Cmd {
	if p.picker != nil {
		done, ok, code := p.picker.update(p.k, msg)
		if done {
			p.picker = nil
			if ok {
				a.setStatus("Saved", p.pickFn(code))
			}
		}
		return nil
	}
	cmd, err := p.f.update(msg)
	if err != nil {
		a.setStatus("", err)
	}
	return cmd
}

func (p *formPage) view(a *App, w, h int) string {
	if p.picker != nil {
		return p.picker.view(a.t, w, h)
	}
	return p.f.view(a.t, w, h)
}

func (p *formPage) keyField(label string, get func() uint16, set func(uint16) error) field {
	return field{label: label, kind: fAction, getText: func() string {
		if get() == 0 {
			return "None"
		}
		return p.k.Keycodes.Format(get())
	}, action: func() tea.Cmd {
		p.picker, p.pickFn = newPicker(p.k), set
		return nil
	}}
}

func newTrackballPage(a *App) page {
	d := a.tb
	t := d.T
	p := &formPage{title: "Trackball", k: d.Keys}
	f := &p.f
	f.fields = append(f.fields, field{label: "Status", kind: fHeader},
		field{label: "Battery", kind: fInfo, getText: func() string {
			s := fmt.Sprintf("%d%%", d.Battery.Value)
			if d.Battery.State != 0 {
				s += ", charging"
			}
			return s
		}},
		field{label: "Firmware", kind: fInfo, getText: func() string { return d.Firmware }},
		field{label: "DPI", kind: fHeader})
	lv := func() []string {
		var out []string
		for i := 0; i < d.DPICount; i++ {
			out = append(out, fmt.Sprintf("Level %d", i+1))
		}
		return out
	}
	f.fields = append(f.fields,
		field{label: "Active level", kind: fChoice, options: lv(), get: func() int { return d.DPILevel }, set: func(v int) error {
			if err := t.SetDPILevel(v); err != nil {
				return err
			}
			d.DPILevel = v
			return nil
		}},
		field{label: "Levels", kind: fInt, min: 1, max: 8, get: func() int { return d.DPICount }, set: func(v int) error {
			if err := t.SetDPICount(v); err != nil {
				return err
			}
			d.DPICount = v
			for len(d.DPIs) < v {
				x, _ := t.DPIValue(len(d.DPIs))
				d.DPIs = append(d.DPIs, x)
			}
			d.DPILevel = min(d.DPILevel, v-1)
			p.f.fields[4].options = lv()
			return nil
		}})
	for i := 0; i < 8; i++ {
		i := i
		f.fields = append(f.fields, field{label: fmt.Sprintf("Level %d", i+1), kind: fInt, min: 100, max: 26000, step: 50,
			hidden: func() bool { return i >= d.DPICount || i >= len(d.DPIs) },
			get:    func() int { return d.DPIs[i] },
			set: func(v int) error {
				if err := t.SetDPIValue(i, v); err != nil {
					return err
				}
				d.DPIs[i] = v
				return nil
			}})
	}
	f.fields = append(f.fields, field{label: "Movement", kind: fHeader},
		field{label: "Orientation", kind: fChoice, options: []string{"0°", "45°", "90°", "135°", "180°", "225°", "270°", "315°"},
			get: func() int { return d.Ori / 45 }, set: func(v int) error {
				if err := t.SetOrientation(v * 45); err != nil {
					return err
				}
				d.Ori = v * 45
				return nil
			}},
		field{label: "Fine angle", kind: fInt, min: 0, max: 359, unit: "°", get: func() int { return d.Angle }, set: func(v int) error {
			if err := t.SetAngle(v); err != nil {
				return err
			}
			d.Angle = v
			return nil
		}},
		field{label: "Scroll speed", kind: fInt, min: 1, max: 2000, step: 10, get: func() int { return d.Scroll }, set: func(v int) error {
			if err := t.SetScrollDPI(v); err != nil {
				return err
			}
			d.Scroll = v
			return nil
		}})
	if d.HasPoll {
		rates := d.Poll.Rates(false)
		var names []string
		var vals []int
		for _, hz := range rates {
			names = append(names, fmt.Sprintf("%d Hz", hz))
			lvl := 0
			for 8000>>lvl != hz {
				lvl++
			}
			vals = append(vals, lvl)
		}
		if len(names) > 0 {
			f.fields = append(f.fields, field{label: "Polling rate", kind: fChoice, options: names, values: vals, get: func() int { return d.Poll.USB },
				set: func(v int) error {
					if err := t.SetPollRate(v, d.Poll.Wireless); err != nil {
						return err
					}
					d.Poll.USB = v
					return nil
				}})
		}
	}
	if d.HasSleep {
		f.fields = append(f.fields, field{label: "Power", kind: fHeader},
			field{label: "Sleep after", kind: fInt, min: 1, max: 120, unit: " min", get: func() int { return max(d.Sleep.Sleep/60, 1) },
				set: func(v int) error {
					s := d.Sleep
					s.Sleep = v * 60
					if err := t.SetSleep(s); err != nil {
						return err
					}
					d.Sleep = s
					return nil
				}})
	}
	setG := func(fn func(g *mouse.Gesture, v int)) func(uint16) error {
		return func(v uint16) error {
			n := d.Gesture
			fn(&n, int(v))
			if err := t.SetGesture(n); err != nil {
				return err
			}
			d.Gesture = n
			return nil
		}
	}
	setF := func(g, s *int) func(int) error {
		return func(int) error {
			ng, ns := d.ForceG, d.ForceS
			if g != nil {
				ng = 1 - ng
			}
			if s != nil {
				ns = 1 - ns
			}
			if err := t.SetForceGestureScroll(ng, ns); err != nil {
				return err
			}
			d.ForceG, d.ForceS = ng, ns
			return nil
		}
	}
	f.fields = append(f.fields, field{label: "Gestures", kind: fHeader},
		p.keyField("Swipe up", func() uint16 { return uint16(d.Gesture.Up) }, setG(func(g *mouse.Gesture, v int) { g.Up = v })),
		p.keyField("Swipe down", func() uint16 { return uint16(d.Gesture.Down) }, setG(func(g *mouse.Gesture, v int) { g.Down = v })),
		p.keyField("Swipe left", func() uint16 { return uint16(d.Gesture.Left) }, setG(func(g *mouse.Gesture, v int) { g.Left = v })),
		p.keyField("Swipe right", func() uint16 { return uint16(d.Gesture.Right) }, setG(func(g *mouse.Gesture, v int) { g.Right = v })),
		field{label: "Always use gestures", kind: fToggle, get: func() int { return d.ForceG }, set: setF(&d.ForceG, nil)},
		field{label: "Always scroll", kind: fToggle, get: func() int { return d.ForceS }, set: setF(nil, &d.ForceS)},
	)
	return p
}

func newTBButtonsPage(a *App) page {
	d := a.tb
	t := d.T
	p := &formPage{title: "Buttons", k: d.Keys}
	f := &p.f
	layer := 0
	var layers []string
	for i := 0; i < d.Layers; i++ {
		layers = append(layers, fmt.Sprintf("Layer %d", i))
	}
	var names []string
	for _, b := range d.Buttons {
		names = append(names, buttonName(b.ID))
	}
	f.fields = append(f.fields, field{label: "Layer", kind: fChoice, options: layers, get: func() int { return layer }, set: func(v int) error { layer = v; return nil }},
		field{label: "Keys", kind: fHeader})
	for _, b := range d.Buttons {
		col := b.Index
		f.fields = append(f.fields, p.keyField(buttonName(b.ID), func() uint16 { return d.Keymap[layer][col] },
			func(v uint16) error { return d.SetKey(layer, col, v) }))
	}

	th := mouse.TapHold{Term: 200}
	thBtn := 0
	loadTH := func() {
		col := d.Buttons[thBtn].Index
		if x, err := t.TapHold(layer, col); err == nil && (x.Tap != 0 || x.Held != 0) {
			th = x
		} else {
			th = mouse.TapHold{Layer: layer, Col: col, Term: 200}
		}
	}
	loadTH()
	f.fields = append(f.fields, field{label: "Tap-hold", kind: fHeader},
		field{label: "Button", kind: fChoice, options: names, get: func() int { return thBtn }, set: func(v int) error { thBtn = v; loadTH(); return nil }},
		p.keyField("Tap", func() uint16 { return uint16(th.Tap) }, func(v uint16) error { th.Tap = int(v); return nil }),
		p.keyField("Hold", func() uint16 { return uint16(th.Held) }, func(v uint16) error { th.Held = int(v); return nil }),
		field{label: "Hold time", kind: fInt, min: 50, max: 1000, step: 10, unit: " ms", get: func() int { return th.Term }, set: func(v int) error { th.Term = v; return nil }},
		field{label: "Save tap-hold", kind: fAction, action: func() tea.Cmd {
			th.Layer, th.Col = layer, d.Buttons[thBtn].Index
			a.setStatus("Saved", t.SetTapHold(th))
			return nil
		}},
		field{label: "Remove tap-hold", kind: fAction, action: func() tea.Cmd {
			err := t.DeleteTapHold(layer, d.Buttons[thBtn].Index)
			if err == nil {
				loadTH()
			}
			a.setStatus("Removed", err)
			return nil
		}})

	cb := mouse.Combo{Timeout: 50}
	cbIdx := 0
	loadCB := func() {
		if x, err := t.Combo(cbIdx); err == nil && x.Valid {
			cb = x
		} else {
			cb = mouse.Combo{Index: cbIdx, Timeout: 50, Layer: layer}
		}
	}
	loadCB()
	var slots []string
	for i := 0; i < 8; i++ {
		slots = append(slots, fmt.Sprintf("Combo %d", i+1))
	}
	f.fields = append(f.fields, field{label: "Combos", kind: fHeader},
		field{label: "Combo", kind: fChoice, options: slots, get: func() int { return cbIdx }, set: func(v int) error { cbIdx = v; loadCB(); return nil }})
	for _, b := range d.Buttons {
		bit := 1 << b.Index
		f.fields = append(f.fields, field{label: "Press " + lowerFirst(buttonName(b.ID)), kind: fToggle, get: func() int { return b2i(cb.Cols&bit != 0) },
			set: func(int) error { cb.Cols ^= bit; return nil }})
	}
	f.fields = append(f.fields,
		p.keyField("Sends", func() uint16 { return uint16(cb.Tap) }, func(v uint16) error { cb.Tap = int(v); return nil }),
		field{label: "Press within", kind: fInt, min: 10, max: 500, step: 5, unit: " ms", get: func() int { return cb.Timeout }, set: func(v int) error { cb.Timeout = v; return nil }},
		field{label: "Save combo", kind: fAction, action: func() tea.Cmd {
			cb.Index, cb.Layer = cbIdx, layer
			a.setStatus("Saved", t.SetCombo(cb))
			return nil
		}},
		field{label: "Remove combo", kind: fAction, action: func() tea.Cmd {
			err := t.DeleteCombo(cbIdx)
			if err == nil {
				loadCB()
			}
			a.setStatus("Removed", err)
			return nil
		}})
	return p
}

func lowerFirst(s string) string {
	if len(s) > 1 && s[1] >= 'A' && s[1] <= 'Z' {
		return s
	}
	return strings.ToLower(s[:1]) + s[1:]
}
