package tui

import (
	"encoding/json"
	"fmt"
	"strings"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/hanzpo/kcrn/internal/mouse"
)

type mousePage struct{ f form }

func (p *mousePage) name() string    { return "Mouse" }
func (p *mousePage) capturing() bool { return p.f.capturing() }
func (p *mousePage) help() string    { return "up down select   left right change   enter edit" }

func (p *mousePage) update(a *App, msg tea.Msg) tea.Cmd {
	cmd, err := p.f.update(msg)
	if err != nil {
		a.setStatus("", err)
	}
	return cmd
}

func (p *mousePage) view(a *App, w, h int) string { return p.f.view(a.t, w, h) }

func newMousePage(a *App) page {
	d := a.mouse
	in := d.Info
	m := d.M
	p := &mousePage{}
	f := &p.f
	reload := func() error {
		info, err := m.Info()
		if err != nil {
			return err
		}
		*in = *info
		return nil
	}
	f.fields = append(f.fields, field{label: "Status", kind: fHeader},
		field{label: "Battery", kind: fInfo, getText: func() string {
			s := fmt.Sprintf("%d%%", in.Power.Value)
			if in.Power.State != 0 {
				s += ", charging"
			}
			return s
		}},
		field{label: "Firmware", kind: fInfo, getText: func() string { return in.Firmware }})
	if in.ProfileCount > 1 {
		var names []string
		for i := 0; i < in.ProfileCount; i++ {
			names = append(names, fmt.Sprintf("Profile %d", i+1))
		}
		f.fields = append(f.fields, field{label: "Profile", kind: fChoice, options: names, get: func() int { return in.Profile },
			set: func(v int) error {
				if err := m.SetProfile(v, 0); err != nil {
					return err
				}
				return reload()
			}})
	}
	f.fields = append(f.fields, field{label: "DPI", kind: fHeader})
	setDPI := func(fn func(dp *mouse.DPI)) error {
		dp := in.DPI
		dp.Values = append([]int{}, in.DPI.Values...)
		dp.ValuesY = append([]int{}, in.DPI.ValuesY...)
		dp.Enable = append([]int{}, in.DPI.Enable...)
		fn(&dp)
		if err := m.SetDPI(dp); err != nil {
			return err
		}
		in.DPI = dp
		return nil
	}
	step := max(in.DPI.Step, 50)
	if len(in.DPI.Values) > 0 {
		var lv []string
		for i := range in.DPI.Values {
			lv = append(lv, fmt.Sprintf("Level %d", i+1))
		}
		f.fields = append(f.fields, field{label: "Active level", kind: fChoice, options: lv, get: func() int { return in.DPI.Level[0] },
			set: func(v int) error {
				return setDPI(func(dp *mouse.DPI) { dp.Level = [3]int{v, v, v}; dp.LevelY = dp.Level })
			}})
		if in.DPI.Count > 0 {
			f.fields = append(f.fields, field{label: "Levels in use", kind: fInt, min: 1, max: len(in.DPI.Values), get: func() int { return in.DPI.Count },
				set: func(v int) error { return setDPI(func(dp *mouse.DPI) { dp.Count = v }) }})
		}
	}
	for i := range in.DPI.Values {
		i := i
		f.fields = append(f.fields, field{label: fmt.Sprintf("Level %d", i+1), kind: fInt, min: d.DPIMin, max: d.DPIMax, step: step,
			hidden: func() bool { return in.DPI.Count > 0 && i >= in.DPI.Count },
			swatch: func() lipgloss.Style {
				if i < len(in.DPI.RGB) {
					c := in.DPI.RGB[i]
					return lipgloss.NewStyle().Background(lipgloss.Color(fmt.Sprintf("#%02x%02x%02x", c[0], c[1], c[2])))
				}
				return lipgloss.NewStyle()
			},
			get: func() int { return in.DPI.Values[i] },
			set: func(v int) error {
				return setDPI(func(dp *mouse.DPI) {
					dp.Values[i] = v
					if i < len(dp.ValuesY) {
						dp.ValuesY[i] = v
					}
				})
			}})
	}
	if len(in.Rate.Table) > 0 {
		var names []string
		for _, t := range in.Rate.Table {
			if t >= 0 && t < len(mouse.RateHz) {
				names = append(names, fmt.Sprintf("%d Hz", mouse.RateHz[t]))
			}
		}
		wm := min(d.WorkMode, 2)
		f.fields = append(f.fields, field{label: "Polling rate", kind: fChoice, options: names, get: func() int { return in.Rate.Level[wm] },
			set: func(v int) error {
				r := in.Rate
				r.Level[wm] = v
				if err := m.SetPollRate(r); err != nil {
					return err
				}
				in.Rate = r
				return nil
			}})
	}
	f.fields = append(f.fields, field{label: "Sensor", kind: fHeader})
	setSensor := func(fn func(s *mouse.Sensor)) func(int) error {
		return func(v int) error {
			s := in.Sensor
			fn(&s)
			if err := m.SetSensor(s); err != nil {
				return err
			}
			in.Sensor = s
			return nil
		}
	}
	lod, lodVals := d.LOD, d.LODVals
	if len(lod) == 0 {
		lod, lodVals = []string{"1 mm", "2 mm"}, []int{1, 2}
	}
	f.fields = append(f.fields,
		field{label: "Lift-off distance", kind: fChoice, options: lod, values: lodVals, get: func() int { return in.Sensor.LOD }, set: func(v int) error {
			return setSensor(func(s *mouse.Sensor) { s.LOD = v })(v)
		}},
		field{label: "Ripple control", kind: fToggle, get: func() int { return b2i(in.Sensor.Ripple) }, set: setSensor(func(s *mouse.Sensor) { s.Ripple = !s.Ripple })},
		field{label: "Angle snapping", kind: fToggle, get: func() int { return b2i(in.Sensor.AngleSnap) }, set: setSensor(func(s *mouse.Sensor) { s.AngleSnap = !s.AngleSnap })},
		field{label: "Motion sync", kind: fToggle, get: func() int { return b2i(in.Sensor.MotionSync) }, set: setSensor(func(s *mouse.Sensor) { s.MotionSync = !s.MotionSync })},
		field{label: "Reverse scroll", kind: fToggle, get: func() int { return b2i(in.Sensor.ScrollReverse) }, set: setSensor(func(s *mouse.Sensor) { s.ScrollReverse = !s.ScrollReverse })},
	)
	if in.Features.FPS20K {
		f.fields = append(f.fields, field{label: "20000 FPS mode", kind: fToggle, get: func() int { return b2i(in.Sensor.FPS20K) }, set: setSensor(func(s *mouse.Sensor) { s.FPS20K = !s.FPS20K })})
	}
	if in.Features.Angle {
		f.fields = append(f.fields, field{label: "Angle tuning", kind: fInt, min: -30, max: 30, unit: "°", get: func() int { return in.Sensor.Angle },
			set: func(v int) error {
				if err := m.SetAngle(true, v); err != nil {
					return err
				}
				in.Sensor.Angle = v
				return nil
			}})
	}
	if len(in.DebounceTable) > 0 || in.Features.Debounce {
		f.fields = append(f.fields, field{label: "Buttons", kind: fHeader})
		if len(in.DebounceTable) > 0 {
			var names []string
			for _, v := range in.DebounceTable {
				names = append(names, fmt.Sprintf("%d ms", v))
			}
			f.fields = append(f.fields, field{label: "Debounce", kind: fChoice, options: names, values: in.DebounceTable, get: func() int { return in.Debounce },
				set: func(v int) error {
					if err := m.SetDebounce(v); err != nil {
						return err
					}
					in.Debounce = v
					return nil
				}})
		} else {
			f.fields = append(f.fields, field{label: "Debounce", kind: fInt, min: 0, max: 30, unit: " ms", get: func() int { return in.Debounce },
				set: func(v int) error {
					if err := m.SetDebounce(v); err != nil {
						return err
					}
					in.Debounce = v
					return nil
				}})
		}
	}
	if in.Features.Sleep || in.Protocol == mouse.Proto8K {
		f.fields = append(f.fields, field{label: "Power", kind: fHeader},
			field{label: "Sleep after", kind: fInt, min: 1, max: 60, unit: " min", get: func() int { return in.Sleep },
				set: func(v int) error {
					if err := m.SetSleep(v); err != nil {
						return err
					}
					in.Sleep = v
					return nil
				}})
	}
	if pk := d.PairKey; pk != nil {
		f.fields = append(f.fields, field{label: "Pairing shortcut", kind: fHeader})
		for i, lbl := range mouse.PairKeyLabels(d.VPID) {
			bit := 1 << i
			f.fields = append(f.fields, field{label: "Hold " + buttonName(lbl), kind: fToggle, get: func() int { return b2i(pk.Mask&bit != 0) },
				set: func(v int) error {
					np := *pk
					np.Mask ^= bit
					if err := m.SetPairKey(np); err != nil {
						return err
					}
					*pk = np
					return nil
				}})
		}
		f.fields = append(f.fields, field{label: "Hold for", kind: fInt, min: 1, max: 10, unit: " s", get: func() int { return pk.Time },
			set: func(v int) error {
				np := *pk
				np.Time = v
				if err := m.SetPairKey(np); err != nil {
					return err
				}
				*pk = np
				return nil
			}})
	}
	if len(d.HE) > 0 {
		addTrigger(a, f)
	}
	if mo := d.Motor; mo != nil && len(mo.Level) > 0 {
		n := max(mo.LevelCount, 2)
		f.fields = append(f.fields, field{label: "Click feel", kind: fHeader})
		for b, lbl := range []string{"Left button", "Right button"} {
			b := b
			f.fields = append(f.fields, field{label: lbl, kind: fInt, min: 0, max: n - 1, get: func() int { return mo.Level[b][0] },
				set: func(v int) error {
					nm := *mo
					nm.Level[b] = [2]int{v, v}
					if err := m.SetMotor(nm); err != nil {
						return err
					}
					*mo = nm
					return nil
				}})
		}
	}
	if g := d.Guard; g != nil {
		setG := func(fn func(x *mouse.ScrollGuard)) error {
			ng := *g
			fn(&ng)
			ng.Profile = in.Profile
			if err := m.SetScrollGuard(ng); err != nil {
				return err
			}
			*g = ng
			return nil
		}
		f.fields = append(f.fields, field{label: "Scroll guard", kind: fHeader},
			field{label: "Block clicks while scrolling", kind: fToggle, get: func() int { return b2i(g.On) }, set: func(int) error { return setG(func(x *mouse.ScrollGuard) { x.On = !x.On }) }},
			field{label: "Block for", kind: fInt, min: 10, max: 2000, step: 10, unit: " ms", hidden: func() bool { return !g.On }, get: func() int { return g.Time },
				set: func(v int) error { return setG(func(x *mouse.ScrollGuard) { x.Time = v }) }})
	}
	if dd := d.DynDPI; dd != nil {
		setD := func(fn func(x *mouse.DynamicDPI)) error {
			nd := *dd
			nd.Points = append([]mouse.DynamicDPIPoint{}, dd.Points...)
			fn(&nd)
			nd.Profile = in.Profile
			if err := m.SetDynamicDPI(nd); err != nil {
				return err
			}
			*dd = nd
			return nil
		}
		f.fields = append(f.fields, field{label: "Dynamic DPI", kind: fHeader},
			field{label: "Speed up DPI with fast moves", kind: fToggle, get: func() int { return b2i(dd.Enabled) }, set: func(int) error { return setD(func(x *mouse.DynamicDPI) { x.Enabled = !x.Enabled }) }})
		for i := range dd.Points {
			i := i
			off := func() bool { return !dd.Enabled }
			f.fields = append(f.fields,
				field{label: fmt.Sprintf("Point %d speed", i+1), kind: fInt, min: 0, max: 65535, step: 10, hidden: off, get: func() int { return dd.Points[i].Speed },
					set: func(v int) error { return setD(func(x *mouse.DynamicDPI) { x.Mode = 0; x.Points[i].Speed = v }) }},
				field{label: fmt.Sprintf("Point %d gain", i+1), kind: fInt, min: 0, max: 255, hidden: off, get: func() int { return dd.Points[i].Gain },
					set: func(v int) error { return setD(func(x *mouse.DynamicDPI) { x.Mode = 0; x.Points[i].Gain = v }) }})
		}
	}
	f.fields = append(f.fields, field{label: "Reset", kind: fHeader},
		field{label: "Reset mouse to defaults", kind: fAction, action: func() tea.Cmd {
			err := m.Reset(mouse.Reset{All: true})
			if err == nil {
				err = reload()
			}
			a.setStatus("Mouse reset", err)
			return nil
		}})
	return p
}

type mouseLightPage struct {
	f    form
	dock bool
}

func (p *mouseLightPage) name() string {
	if p.dock {
		return "Dock lighting"
	}
	return "Lighting"
}
func (p *mouseLightPage) capturing() bool { return p.f.capturing() }
func (p *mouseLightPage) help() string    { return "up down select   left right change   enter edit" }
func (p *mouseLightPage) update(a *App, msg tea.Msg) tea.Cmd {
	cmd, err := p.f.update(msg)
	if err != nil {
		a.setStatus("", err)
	}
	return cmd
}
func (p *mouseLightPage) view(a *App, w, h int) string { return p.f.view(a.t, w, h) }

func lightModes(raw json.RawMessage) ([]string, []int) {
	var list []map[string]any
	if json.Unmarshal(raw, &list) == nil && len(list) > 0 {
		var names []string
		var vals []int
		for i, it := range list {
			name := fmt.Sprint(it["name"])
			if l, ok := it["label"].(string); ok {
				name = l
			}
			v := i
			for _, k := range []string{"value", "mode", "index"} {
				if n, ok := it[k].(float64); ok {
					v = int(n)
				}
			}
			names, vals = append(names, name), append(vals, v)
		}
		return names, vals
	}
	return []string{"Off", "Static", "Breathing", "Colour cycle", "Wave", "Reactive"}, []int{0, 1, 2, 3, 4, 5}
}

func newMouseLightPage(a *App) page {
	d := a.mouse
	return lightForm(&mouseLightPage{}, &d.Light, d.M.SetLight, d.LightDef)
}

func newDockLightPage(a *App) page {
	d := a.mouse
	p := lightForm(&mouseLightPage{dock: true}, &d.DockLED, func(l mouse.Light) error { return d.M.SetBridgeLight(0, l) }, nil)
	if c := d.Charge; c != nil {
		p.f.fields = append(p.f.fields, field{label: "Charging light", kind: fToggle, get: func() int { return b2i(*c != 0) },
			set: func(int) error {
				v := 1 - b2i(*c != 0)
				if err := d.M.SetChargeIndicator(0, v); err != nil {
					return err
				}
				*c = v
				return nil
			}})
	}
	return p
}

func lightForm(p *mouseLightPage, l *mouse.Light, apply func(mouse.Light) error, def json.RawMessage) *mouseLightPage {
	set := func(fn func(x *mouse.Light, v int)) func(int) error {
		return func(v int) error {
			n := *l
			fn(&n, v)
			if err := apply(n); err != nil {
				return err
			}
			*l = n
			return nil
		}
	}
	names, vals := lightModes(def)
	p.f.fields = []field{
		{label: "Effect", kind: fChoice, options: names, values: vals, get: func() int { return l.Mode }, set: set(func(x *mouse.Light, v int) { x.Mode = v })},
		{label: "Brightness", kind: fInt, min: 0, max: 255, step: 8, get: func() int { return l.Brightness }, set: set(func(x *mouse.Light, v int) { x.Brightness = v })},
		{label: "Speed", kind: fInt, min: 0, max: 255, step: 8, get: func() int { return l.Speed }, set: set(func(x *mouse.Light, v int) { x.Speed = v })},
	}
	sw := func() lipgloss.Style {
		return lipgloss.NewStyle().Background(lipgloss.Color(fmt.Sprintf("#%02x%02x%02x", l.RGB[0], l.RGB[1], l.RGB[2])))
	}
	for i, n := range []string{"Red", "Green", "Blue"} {
		i := i
		p.f.fields = append(p.f.fields, field{label: n, kind: fInt, min: 0, max: 255, step: 8, swatch: sw, get: func() int { return int(l.RGB[i]) },
			set: set(func(x *mouse.Light, v int) { x.RGB[i] = byte(v) })})
	}
	return p
}

func buttonName(id string) string {
	m := map[string]string{"left": "Left button", "right": "Right button", "middle": "Middle button", "forward": "Forward button",
		"backward": "Back button", "leftTilt": "Wheel tilt left", "rightTilt": "Wheel tilt right", "upScroll": "Scroll up",
		"downScroll": "Scroll down", "leftScroll": "Side scroll left", "rightScroll": "Side scroll right", "dpi": "DPI button"}
	if s, ok := m[id]; ok {
		return s
	}
	var b strings.Builder
	for i, r := range id {
		if i > 0 && r >= 'A' && r <= 'Z' {
			b.WriteByte(' ')
			r += 'a' - 'A'
		}
		b.WriteRune(r)
	}
	s := b.String()
	if s == "" {
		return s
	}
	return strings.ToUpper(s[:1]) + s[1:]
}

func nearest(vals []int, v int) int {
	best := 0
	for i, x := range vals {
		if absInt(x-v) < absInt(vals[best]-v) {
			best = i
		}
	}
	return best
}

func addTrigger(a *App, f *form) {
	d := a.mouse
	m := d.M
	save := func(fn func(h *mouse.HE)) error {
		hs := append([]mouse.HE{}, d.HE...)
		for i := range hs {
			fn(&hs[i])
		}
		if err := m.SetHE(hs); err != nil {
			return err
		}
		d.HE = hs
		return nil
	}
	h0 := func() *mouse.HE { return &d.HE[0] }
	var modes []string
	var vals []int
	switch d.Info.Features.TriggerSense {
	case "LIGHT":
		modes, vals = []string{"Optical"}, []int{1}
	case "MAGNETIC":
		modes, vals = []string{"Magnetic"}, []int{2}
	default:
		modes, vals = []string{"Optical", "Magnetic"}, []int{1, 2}
	}
	var travel, rt []string
	for i := range d.Travel {
		travel = append(travel, fmt.Sprintf("Level %d", i+1))
	}
	for i := range d.RT {
		rt = append(rt, fmt.Sprintf("Level %d", i))
	}
	magnetic := func() bool { return h0().TriggerMode == 2 }
	f.fields = append(f.fields, field{label: "Click trigger", kind: fHeader},
		field{label: "Sensor", kind: fChoice, options: modes, values: vals, get: func() int { return h0().TriggerMode },
			set: func(v int) error { return save(func(h *mouse.HE) { h.TriggerMode = v }) }},
		field{label: "Trigger point", kind: fChoice, options: travel, hidden: func() bool { return !magnetic() },
			get: func() int { return nearest(d.Travel, h0().ScalePoint[0]) },
			set: func(v int) error {
				return save(func(h *mouse.HE) {
					h.ScalePoint[0] = d.Travel[v]
					h.ScalePoint[1] = max(5, d.Travel[v]-10)
				})
			}},
		field{label: "Rapid trigger", kind: fToggle, hidden: func() bool { return !magnetic() }, get: func() int { return b2i(h0().RT != 0) },
			set: func(int) error {
				on := h0().RT == 0
				return save(func(h *mouse.HE) {
					h.RT = b2i(on)
					if on && h.RTValue[0] == 0 {
						h.RTValue = [2]int{d.RT[len(d.RT)/2], d.RT[len(d.RT)/2]}
					}
				})
			}},
		field{label: "Rapid trigger level", kind: fChoice, options: rt, hidden: func() bool { return !magnetic() || h0().RT == 0 },
			get: func() int { return nearest(d.RT, h0().RTValue[0]) },
			set: func(v int) error { return save(func(h *mouse.HE) { h.RTValue = [2]int{d.RT[v], d.RT[v]} }) }},
	)
}

func absInt(v int) int {
	if v < 0 {
		return -v
	}
	return v
}
