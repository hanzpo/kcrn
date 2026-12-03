package tui

import (
	"fmt"
	"strings"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/hanzpo/kcrn/internal/definition"
	"github.com/hanzpo/kcrn/internal/kb"
)

var perKeyTypes = []string{"Solid", "Breathing", "Reactive simple", "Reactive multi wide", "Reactive splash"}

var mixedEffectNames = []string{"None", "Solid color", "Breathing", "Band spiral val", "Cycle all", "Cycle left right",
	"Cycle up down", "Rainbow moving chevron", "Cycle out in", "Cycle out in dual", "Cycle pinwheel", "Cycle spiral",
	"Dual beacon", "Rainbow beacon", "Jellybean raindrops", "Pixel rain", "Typing heatmap", "Digital rain",
	"Reactive simple", "Reactive multiwide", "Reactive multinexus", "Splash", "Solid splash"}

type lightTab int

const (
	ltEffect lightTab = iota
	ltPerKey
	ltMixed
	ltIndicators
)

type lightingPage struct {
	tabs    []lightTab
	tab     int
	effect  form
	perKey  form
	mixed   form
	ind     form
	kv      *kbView
	kvW     int
	kbFocus bool
	region  int
	pkColor kb.HSV
	kbY     int
	formY   int
}

func newLightingPage(a *App) page {
	p := &lightingPage{kbFocus: true, pkColor: kb.HSV{H: 0, S: 255, V: 255}}
	k := a.kb
	if len(k.LightingItems()) > 0 {
		p.tabs = append(p.tabs, ltEffect)
	}
	if k.RGB && k.LEDCount > 0 {
		p.tabs = append(p.tabs, ltPerKey)
		if k.Mixed.Regions > 0 {
			p.tabs = append(p.tabs, ltMixed)
		}
		if k.Indicators.Available != 0 {
			p.tabs = append(p.tabs, ltIndicators)
		}
	}
	p.buildEffect(a)
	p.buildPerKey(a)
	p.buildMixed(a)
	p.buildIndicators(a)
	return p
}

func (p *lightingPage) name() string { return "Lighting" }

func (p *lightingPage) current() lightTab {
	if len(p.tabs) == 0 {
		return ltEffect
	}
	return p.tabs[p.tab]
}

func (p *lightingPage) capturing() bool {
	f := p.activeForm()
	return f != nil && f.capturing()
}

func (p *lightingPage) help() string {
	switch p.current() {
	case ltPerKey, ltMixed:
		if p.kbFocus {
			s := "arrows select   space mark   a mark all   n clear marks   enter edit"
			if p.current() == ltMixed {
				s += "   0-9 set region"
			}
			return s + "   [ ] tab"
		}
		return "arrows change   esc back to keys   [ ] tab"
	}
	return "up down select   left right change   enter edit   [ ] tab"
}

func (p *lightingPage) activeForm() *form {
	switch p.current() {
	case ltEffect:
		return &p.effect
	case ltPerKey:
		if !p.kbFocus {
			return &p.perKey
		}
	case ltMixed:
		if !p.kbFocus {
			return &p.mixed
		}
	case ltIndicators:
		return &p.ind
	}
	return nil
}

func (p *lightingPage) buildEffect(a *App) {
	k := a.kb
	visible := func(it definition.Item) func() bool {
		return func() bool {
			if it.ShowIf == "" {
				return false
			}
			ok, err := definition.EvalShowIf(it.ShowIf, k.Values)
			return err == nil && !ok
		}
	}
	for _, m := range k.Def.Menus {
		subs := m.Content
		if len(subs) == 0 {
			subs = []definition.Menu{m}
		}
		for _, sm := range subs {
			if len(sm.AllItems()) == 0 {
				continue
			}
			p.effect.fields = append(p.effect.fields, field{label: sm.Label, kind: fHeader})
			for _, it := range sm.AllItems() {
				it := it
				if it.Channel == 0 {
					continue
				}
				switch it.Type {
				case "range":
					lo, hi := it.Min, it.Max
					if hi == 0 {
						hi = 255
					}
					p.effect.fields = append(p.effect.fields, field{label: it.Label, kind: fInt, min: lo, max: hi, step: max((hi-lo)/32, 1),
						get: func() int { return k.Values[it.ID] }, set: func(v int) error { return k.SetValue(it, v) }, hidden: visible(it)})
				case "dropdown":
					var opts []string
					var vals []int
					for _, o := range it.Dropdown {
						opts, vals = append(opts, o.Label), append(vals, o.Value)
					}
					p.effect.fields = append(p.effect.fields, field{label: it.Label, kind: fChoice, options: opts, values: vals,
						get: func() int { return k.Values[it.ID] }, set: func(v int) error { return k.SetValue(it, v) }, hidden: visible(it)})
				case "toggle":
					off, on := 0, 1
					if it.HasToggle {
						off, on = it.Toggle[0], it.Toggle[1]
					}
					p.effect.fields = append(p.effect.fields, field{label: it.Label, kind: fToggle,
						get: func() int { return b2i(k.Values[it.ID] == on) },
						set: func(v int) error {
							if v == 1 {
								return k.SetValue(it, on)
							}
							return k.SetValue(it, off)
						}, hidden: visible(it)})
				case "color":
					sw := func() lipgloss.Style { c := k.Colors[it.ID]; return swatch(c[0], c[1], 255) }
					p.effect.fields = append(p.effect.fields,
						field{label: it.Label + " hue", kind: fInt, min: 0, max: 255, step: 4, swatch: sw,
							get: func() int { return k.Colors[it.ID][0] }, set: func(v int) error { return k.SetColor(it, v, k.Colors[it.ID][1]) }, hidden: visible(it)},
						field{label: it.Label + " saturation", kind: fInt, min: 0, max: 255, step: 8,
							get: func() int { return k.Colors[it.ID][1] }, set: func(v int) error { return k.SetColor(it, k.Colors[it.ID][0], v) }, hidden: visible(it)})
				}
			}
		}
	}
}

func (p *lightingPage) targets(a *App) []int {
	var leds []int
	add := func(i int) {
		key := p.kv.keys[i]
		if l := a.kb.LEDFor(key.Row, key.Col); l >= 0 {
			leds = append(leds, l)
		}
	}
	for i := range p.kv.keys {
		if p.kv.marked[i] {
			add(i)
		}
	}
	if len(leds) == 0 && p.kv != nil {
		add(p.kv.selected)
	}
	return leds
}

func (p *lightingPage) applyPerKey(a *App) error {
	k := a.kb
	for _, l := range p.targets(a) {
		if l < len(k.PerKey) {
			k.PerKey[l] = p.pkColor
		}
		if err := k.KB.SetPerKeyColors(l, []kb.HSV{p.pkColor}); err != nil {
			return err
		}
	}
	return k.KB.RGBSave()
}

func (p *lightingPage) buildPerKey(a *App) {
	k := a.kb
	set := func(fn func(int)) func(int) error {
		return func(v int) error { fn(v); return p.applyPerKey(a) }
	}
	sw := func() lipgloss.Style { return swatch(int(p.pkColor.H), int(p.pkColor.S), int(p.pkColor.V)) }
	p.perKey.fields = []field{
		{label: "Effect", kind: fChoice, options: perKeyTypes, get: func() int { return k.PerKeyType },
			set: func(v int) error {
				if err := k.KB.SetPerKeyType(v); err != nil {
					return err
				}
				k.PerKeyType = v
				return k.KB.RGBSave()
			}},
		{label: "Hue", kind: fInt, min: 0, max: 255, step: 4, swatch: sw, get: func() int { return int(p.pkColor.H) }, set: set(func(v int) { p.pkColor.H = uint8(v) })},
		{label: "Saturation", kind: fInt, min: 0, max: 255, step: 8, get: func() int { return int(p.pkColor.S) }, set: set(func(v int) { p.pkColor.S = uint8(v) })},
		{label: "Brightness", kind: fInt, min: 0, max: 255, step: 8, get: func() int { return int(p.pkColor.V) }, set: set(func(v int) { p.pkColor.V = uint8(v) })},
	}
}

func (p *lightingPage) buildMixed(a *App) {
	k := a.kb
	if k.Mixed.Regions == 0 {
		return
	}
	p.mixed.fields = nil
	for slot := 0; slot < k.Mixed.EffectsPerRegion; slot++ {
		slot := slot
		eff := func() *kb.MixedEffect { return &k.MixedEffects[p.region][slot] }
		save := func(fn func(e *kb.MixedEffect, v int)) func(int) error {
			return func(v int) error {
				e := *eff()
				fn(&e, v)
				if err := k.KB.SetMixedEffects(p.region, slot, []kb.MixedEffect{e}); err != nil {
					return err
				}
				*eff() = e
				return k.KB.RGBSave()
			}
		}
		off := func() bool { return eff().Effect == 0 }
		p.mixed.fields = append(p.mixed.fields,
			field{label: fmt.Sprintf("Step %d", slot+1), kind: fHeader},
			field{label: "Effect", kind: fChoice, options: mixedEffectNames, get: func() int { return eff().Effect }, set: save(func(e *kb.MixedEffect, v int) { e.Effect = v })},
			field{label: "Hue", kind: fInt, min: 0, max: 255, step: 4, hidden: off, get: func() int { return eff().Hue }, set: save(func(e *kb.MixedEffect, v int) { e.Hue = v }),
				swatch: func() lipgloss.Style { return swatch(eff().Hue, eff().Sat, 255) }},
			field{label: "Saturation", kind: fInt, min: 0, max: 255, step: 8, hidden: off, get: func() int { return eff().Sat }, set: save(func(e *kb.MixedEffect, v int) { e.Sat = v })},
			field{label: "Speed", kind: fInt, min: 0, max: 255, step: 8, hidden: off, get: func() int { return eff().Speed }, set: save(func(e *kb.MixedEffect, v int) { e.Speed = v })},
			field{label: "Duration", kind: fInt, min: 0, max: 600, step: 1, unit: " s", hidden: off, get: func() int { return int(eff().Duration / 1000) },
				set: save(func(e *kb.MixedEffect, v int) { e.Duration = uint32(v) * 1000 })},
		)
	}
}

func (p *lightingPage) buildIndicators(a *App) {
	k := a.kb
	in := &k.Indicators
	save := func() error { return k.KB.SetIndicators(*in) }
	for i, n := range kb.IndicatorNames {
		bit := byte(1) << i
		if in.Available&bit == 0 {
			continue
		}
		p.ind.fields = append(p.ind.fields, field{label: n, kind: fToggle,
			get: func() int { return b2i(in.Disabled&bit == 0) },
			set: func(v int) error {
				if v == 1 {
					in.Disabled &^= bit
				} else {
					in.Disabled |= bit
				}
				return save()
			}})
	}
	p.ind.fields = append(p.ind.fields,
		field{label: "Hue", kind: fInt, min: 0, max: 255, step: 4, get: func() int { return int(in.Color.H) },
			set:    func(v int) error { in.Color.H = uint8(v); return save() },
			swatch: func() lipgloss.Style { return swatch(int(in.Color.H), int(in.Color.S), int(max(in.Color.V, 128))) }},
		field{label: "Saturation", kind: fInt, min: 0, max: 255, step: 8, get: func() int { return int(in.Color.S) }, set: func(v int) error { in.Color.S = uint8(v); return save() }},
		field{label: "Brightness", kind: fInt, min: 128, max: 255, step: 8, get: func() int { return int(max(in.Color.V, 128)) }, set: func(v int) error { in.Color.V = uint8(v); return save() }},
	)
}

func (p *lightingPage) tabName(t lightTab) string {
	return [...]string{"Effect", "Per-key colors", "Mixed", "Indicators"}[t]
}

func (p *lightingPage) update(a *App, msg tea.Msg) tea.Cmd {
	if km, ok := msg.(tea.KeyPressMsg); ok && !p.capturing() {
		switch km.String() {
		case "]":
			p.tab = (p.tab + 1) % max(len(p.tabs), 1)
			return nil
		case "[":
			p.tab = (p.tab + len(p.tabs) - 1) % max(len(p.tabs), 1)
			return nil
		}
	}
	if c, ok := msg.(clickMsg); ok && c.y == 0 {
		x := 0
		for i, t := range p.tabs {
			n := len(p.tabName(t)) + 2
			if c.x >= x && c.x < x+n {
				p.tab = i
			}
			x += n + 1
		}
		return nil
	}
	cur := p.current()
	if (cur == ltPerKey || cur == ltMixed) && p.kv != nil {
		if p.kbFocus {
			return p.updateKeys(a, msg)
		}
		if km, ok := msg.(tea.KeyPressMsg); ok && km.String() == "esc" && !p.capturing() {
			p.kbFocus = true
			return nil
		}
	}
	f := p.activeForm()
	if f == nil {
		return nil
	}
	cmd, err := f.update(msg)
	if err != nil {
		a.setStatus("", err)
	}
	return cmd
}

func (p *lightingPage) updateKeys(a *App, msg tea.Msg) tea.Cmd {
	switch m := msg.(type) {
	case tea.KeyPressMsg:
		s := m.String()
		switch s {
		case "left", "h":
			p.kv.move(-1, 0)
		case "right", "l":
			p.kv.move(1, 0)
		case "up", "k":
			p.kv.move(0, -1)
		case "down", "j":
			p.kv.move(0, 1)
		case "space", " ":
			p.kv.marked[p.kv.selected] = !p.kv.marked[p.kv.selected]
		case "a":
			for i := range p.kv.keys {
				p.kv.marked[i] = true
			}
		case "n":
			p.kv.marked = map[int]bool{}
		case "enter":
			p.kbFocus = false
			if p.current() == ltPerKey {
				leds := p.targets(a)
				if len(leds) > 0 && leds[0] < len(a.kb.PerKey) {
					p.pkColor = a.kb.PerKey[leds[0]]
				}
			}
		case "r":
			if p.current() == ltMixed {
				p.region = (p.region + 1) % a.kb.Mixed.Regions
			}
		default:
			if p.current() == ltMixed && len(s) == 1 && s[0] >= '0' && s[0] <= '9' {
				r := int(s[0] - '0')
				if r < a.kb.Mixed.Regions {
					a.setStatus(fmt.Sprintf("Keys set to region %d", r), p.setRegion(a, r))
				}
			}
		}
	case clickMsg:
		if i := p.kv.hit(m.x, m.y-p.kbY); i >= 0 {
			p.kv.selected = i
			p.kv.marked[i] = !p.kv.marked[i]
		}
	}
	return nil
}

func (p *lightingPage) setRegion(a *App, r int) error {
	k := a.kb
	for _, l := range p.targets(a) {
		if l < len(k.Regions) {
			k.Regions[l] = r
			if err := k.KB.SetRegions(l, []int{r}); err != nil {
				return err
			}
		}
	}
	p.region = r
	return k.KB.RGBSave()
}

func (p *lightingPage) view(a *App, w, h int) string {
	t := a.t
	if len(p.tabs) == 0 {
		return t.dim().Render("This keyboard has no lighting controls.")
	}
	var tabs []string
	for i, tb := range p.tabs {
		s := " " + p.tabName(tb) + " "
		if i == p.tab {
			tabs = append(tabs, t.sel().Render(s))
		} else {
			tabs = append(tabs, t.dim().Render(s))
		}
	}
	out := []string{strings.Join(tabs, " "), ""}
	cur := p.current()
	if cur == ltPerKey || cur == ltMixed {
		if p.kv == nil || p.kvW != w {
			p.kv = layoutKeyboard(a.kb.VisibleKeys(), w)
			p.kvW = w
		}
		p.kbY = len(out)
		out = append(out, p.kv.render(t, p.lookFor(a, cur)), "")
		if cur == ltMixed {
			out = append(out, t.bold().Render(fmt.Sprintf("Region %d", p.region))+t.dim().Render("   r next region"), "")
		}
		f := &p.perKey
		if cur == ltMixed {
			f = &p.mixed
		}
		rest := h - len(strings.Split(strings.Join(out, "\n"), "\n"))
		body := f.view(t, w, rest)
		if p.kbFocus {
			body = t.dim().Render(plainForm(body))
		}
		out = append(out, body)
		return strings.Join(out, "\n")
	}
	out = append(out, p.activeForm().view(t, w, h-2))
	return strings.Join(out, "\n")
}

func plainForm(s string) string { return ansiRe.ReplaceAllString(s, "") }

func (p *lightingPage) lookFor(a *App, cur lightTab) func(int, definition.Key) capLook {
	k := a.kb
	regionColors := []int{0, 85, 170, 42, 128, 212, 21, 106, 191, 64}
	return func(i int, key definition.Key) capLook {
		l := k.LEDFor(key.Row, key.Col)
		top, _ := k.Label(k.Keymap[0][key.Row][key.Col])
		if l < 0 {
			return capLook{top: top, bg: a.t.capFor(key.Color), fg: a.t.dim()}
		}
		if cur == ltMixed {
			r := 0
			if l < len(k.Regions) {
				r = k.Regions[l]
			}
			hue := regionColors[r%len(regionColors)]
			return capLook{top: top, bottom: fmt.Sprintf("R%d", r), bg: swatch(hue, 140, 200), fg: readableOn(hue, 140, 200)}
		}
		c := kb.HSV{}
		if l < len(k.PerKey) {
			c = k.PerKey[l]
		}
		return capLook{top: top, bg: swatch(int(c.H), int(c.S), int(c.V)), fg: readableOn(int(c.H), int(c.S), int(c.V))}
	}
}

func b2i(b bool) int {
	if b {
		return 1
	}
	return 0
}
