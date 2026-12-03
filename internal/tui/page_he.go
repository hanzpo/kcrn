package tui

import (
	"encoding/json"
	"fmt"
	"strconv"
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/hanzpo/kcrn/internal/definition"
	"github.com/hanzpo/kcrn/internal/kb"
)

type heTab int

const (
	heActuation heTab = iota
	heAdvanced
	heSOCD
	heGamepad
	heCalibrate
)

var heTabNames = []string{"Actuation", "Advanced keys", "SOCD", "Gamepad", "Calibration"}

var gamepadSlots = map[int]string{0: "Left stick left", 1: "Left stick right", 2: "Left stick down", 3: "Left stick up",
	4: "Left trigger", 5: "Right trigger", 6: "Right stick left", 7: "Right stick right", 8: "Right stick down", 9: "Right stick up",
	13: "A", 14: "B", 15: "X", 16: "Y", 17: "LB", 18: "RB", 19: "Back", 20: "Start", 21: "Left stick press", 22: "Right stick press",
	23: "D-pad up", 24: "D-pad down", 25: "D-pad left", 26: "D-pad right", 27: "Guide"}

var dksActionNames = []string{"None", "Release", "Press", "Release, press", "Tap", "Release, tap"}
var dksActionValues = []int{0, 1, 2, 3, 6, 7}

var switchNames = map[string]string{
	"axis.Lime-fast_Magnetic_Switch": "Keychron Quick Lemon", "axis.Gateron_Jade_Magnetic_Switch": "Gateron Jade",
	"axis.TTC_KOM_Magnetic_Switch": "TTC KOM", "axis.Gateron_Jade_dragon_Switch": "Gateron Jade Dragon",
	"axis.Kailh_Aurora_Switch": "Kailh Aurora", "axis.Keychron_Lime-fast_Magnetic_Switch": "Keychron Lime-fast",
	"axis.Starry_Pupil_Magnetic_HE_Switch": "Starry Pupil", "axis.TTC_Horse_Switch": "TTC Horse",
}

type hePage struct {
	tabs    []heTab
	tab     int
	pane    keyPane
	keys    bool
	f       form
	edit    kb.KeyTravel
	adv     kb.Advance
	snapSel int
	snapTyp int
	curve   [4]kb.CurvePoint
	pad     kb.GamepadMode
	axis    *kb.AxisType
	calib   *kb.CalibState
	picker  *picker
	pickFor func(uint16)
	formY   int
}

func newHEPage(a *App) page {
	k := a.kb
	p := &hePage{keys: true, snapTyp: 2}
	p.tabs = []heTab{heActuation, heAdvanced}
	if k.Profiles.SnapCount > 0 {
		p.tabs = append(p.tabs, heSOCD)
	}
	if !k.HE.GamepadDisable {
		p.tabs = append(p.tabs, heGamepad)
		p.curve, _ = k.KB.Curve()
		p.pad, _ = k.KB.GamepadMode()
	}
	p.tabs = append(p.tabs, heCalibrate)
	if k.HE.SwitchAxis {
		if at, err := k.KB.AxisType(); err == nil {
			p.axis = &at
		}
	}
	p.edit = kb.KeyTravel{Mode: kb.TravelRapid, Actuation: p.raw(a, 1.5), RTPress: p.raw(a, 0.3), RTRelease: p.raw(a, 0.3)}
	p.adv = kb.Advance{Mode: kb.AdvDKS, DKS: kb.DKS{ShallowAct: p.raw(a, 1.5), DeepAct: p.raw(a, 3.5), DeepDeact: p.raw(a, 3.3), ShallowDeact: p.raw(a, 1.3)}}
	p.build(a)
	return p
}

func (p *hePage) name() string { return "Hall effect" }
func (p *hePage) cur() heTab   { return p.tabs[p.tab] }

func (p *hePage) capturing() bool { return p.f.capturing() || p.picker != nil }

func (p *hePage) help() string {
	switch {
	case p.picker != nil:
		return "type to search   arrows move   enter assign   esc close"
	case p.cur() == heCalibrate || p.cur() == heGamepad:
		return "up down select   left right change   enter run   [ ] tab   p profile"
	case p.keys:
		s := "arrows select   enter edit"
		if p.pane.multi {
			s += "   space mark   a all   n none"
		}
		return s + "   [ ] tab   p profile"
	}
	return "up down select   left right change   enter edit or run   esc back to keys"
}

func (p *hePage) unit(a *App) float64 {
	if u := a.kb.Profiles.Unit; u > 0 {
		return u
	}
	return 0.1
}

func (p *hePage) raw(a *App, mm float64) int { return int(mm/p.unit(a) + 0.5) }

func (p *hePage) mm(a *App) func(int) string {
	return func(v int) string {
		if p.unit(a) >= 0.1 {
			return fmt.Sprintf("%.1f mm", float64(v)*p.unit(a))
		}
		return fmt.Sprintf("%.2f mm", float64(v)*p.unit(a))
	}
}

func (p *hePage) parseMM(a *App) func(string) (int, error) {
	return func(s string) (int, error) {
		v, err := strconv.ParseFloat(strings.TrimSpace(strings.TrimSuffix(strings.TrimSpace(s), "mm")), 64)
		if err != nil {
			return 0, err
		}
		return p.raw(a, v), nil
	}
}

func (p *hePage) maxRaw(a *App) int {
	if a.kb.HE.Version >= 5 {
		return p.raw(a, 4.0)
	}
	return min(p.raw(a, 4.0), 63)
}

func (p *hePage) save(a *App) error {
	k := a.kb
	if err := k.KB.SaveProfile(k.Profiles.Current); err != nil {
		return err
	}
	return k.LoadProfile(k.Profiles.Current)
}

func (p *hePage) build(a *App) {
	k := a.kb
	f := &p.f
	f.fields, f.cursor = nil, 0
	p.pane.multi = p.cur() == heActuation || p.cur() == heSOCD
	mm := p.mm(a)
	hi := p.maxRaw(a)
	lo := p.raw(a, 0.1)
	pm := p.parseMM(a)
	st := max(p.raw(a, 0.1), 1)
	switch p.cur() {
	case heActuation:
		g := &k.Profile.Global
		setGlobal := func(fn func(t *kb.KeyTravel, v int)) func(int) error {
			return func(v int) error {
				t := *g
				fn(&t, v)
				if err := k.KB.SetTravel(k.HE.Version, k.Profiles.Current, t, nil, k.Def.Rows); err != nil {
					return err
				}
				return p.save(a)
			}
		}
		apply := func(fn func(v int)) func(int) error {
			return func(v int) error { fn(v); return p.applyTravel(a) }
		}
		f.fields = []field{
			{label: "Selected keys", kind: fHeader},
			{label: "Mode", kind: fChoice, options: []string{"Use global", "Fixed point", "Rapid trigger"}, get: func() int { return p.edit.Mode }, set: apply(func(v int) { p.edit.Mode = v })},
			{label: "Actuation", kind: fInt, min: lo, max: hi, format: mm, parse: pm, step: st, get: func() int { return p.edit.Actuation }, set: apply(func(v int) { p.edit.Actuation = v }),
				hidden: func() bool { return p.edit.Mode == kb.TravelGlobal }},
			{label: "Rapid press", kind: fInt, min: max(lo/10, 1), max: hi, format: mm, parse: pm, step: st, get: func() int { return p.edit.RTPress }, set: apply(func(v int) { p.edit.RTPress = v }),
				hidden: func() bool { return p.edit.Mode != kb.TravelRapid }},
			{label: "Rapid release", kind: fInt, min: max(lo/10, 1), max: hi, format: mm, parse: pm, step: st, get: func() int { return p.edit.RTRelease }, set: apply(func(v int) { p.edit.RTRelease = v }),
				hidden: func() bool { return p.edit.Mode != kb.TravelRapid }},
			{label: "Global", kind: fHeader},
			{label: "Mode", kind: fChoice, options: []string{"Fixed point", "Rapid trigger"}, values: []int{kb.TravelStatic, kb.TravelRapid},
				get: func() int { return max(g.Mode, kb.TravelStatic) }, set: setGlobal(func(t *kb.KeyTravel, v int) { t.Mode = v })},
			{label: "Actuation", kind: fInt, min: lo, max: hi, format: mm, parse: pm, step: st, get: func() int { return g.Actuation }, set: setGlobal(func(t *kb.KeyTravel, v int) { t.Actuation = v })},
			{label: "Rapid press", kind: fInt, min: max(lo/10, 1), max: hi, format: mm, parse: pm, step: st, get: func() int { return g.RTPress }, set: setGlobal(func(t *kb.KeyTravel, v int) { t.RTPress = v }),
				hidden: func() bool { return g.Mode != kb.TravelRapid }},
			{label: "Rapid release", kind: fInt, min: max(lo/10, 1), max: hi, format: mm, parse: pm, step: st, get: func() int { return g.RTRelease }, set: setGlobal(func(t *kb.KeyTravel, v int) { t.RTRelease = v }),
				hidden: func() bool { return g.Mode != kb.TravelRapid }},
			{label: "Profile", kind: fHeader},
			{label: "Name", kind: fText, getText: func() string { return k.Profile.Name }, setText: func(s string) error {
				if err := k.KB.SetProfileName(k.HE.Version, k.Profiles.Current, s); err != nil {
					return err
				}
				return p.save(a)
			}},
			{label: "Reset selected keys", kind: fAction, action: func() tea.Cmd {
				var keys [][2]int
				for _, t := range p.pane.targets() {
					keys = append(keys, [2]int{t.Row, t.Col})
				}
				err := k.KB.HEResetKeys(k.Profiles.Current, keys)
				if err == nil {
					err = p.save(a)
				}
				a.setStatus("Keys reset", err)
				return nil
			}},
			{label: "Clear profile", kind: fAction, action: func() tea.Cmd {
				err := k.KB.ClearProfile(k.Profiles.Current)
				if err == nil {
					err = p.save(a)
				}
				a.setStatus("Profile cleared", err)
				return nil
			}},
		}
	case heAdvanced:
		names := []string{"None", "Dynamic keystroke", "Toggle"}
		vals := []int{kb.AdvRemove, kb.AdvDKS, kb.AdvToggle}
		if !k.HE.GamepadDisable {
			names, vals = append(names, "Gamepad"), append(vals, kb.AdvGamepad)
		}
		if k.HE.DKR {
			names, vals = append(names, "Press depth repeat"), append(vals, kb.AdvDKR)
		}
		if k.HE.Turbo {
			names, vals = append(names, "Turbo"), append(vals, kb.AdvTurbo)
		}
		d := &p.adv.DKS
		dks := func() bool { return p.adv.Mode != kb.AdvDKS }
		var padNames []string
		var padVals []int
		for i := 0; i <= 27; i++ {
			if n, ok := gamepadSlots[i]; ok {
				padNames, padVals = append(padNames, n), append(padVals, i)
			}
		}
		f.fields = []field{
			{label: "Function", kind: fChoice, options: names, values: vals, get: func() int { return p.adv.Mode }, set: func(v int) error { p.adv.Mode = v; return nil }},
			{label: "Gamepad input", kind: fChoice, options: padNames, values: padVals, get: func() int { return p.adv.Param }, set: func(v int) error { p.adv.Param = v; return nil },
				hidden: func() bool { return p.adv.Mode != kb.AdvGamepad }},
			{label: "Repeat count", kind: fInt, min: 6, max: 100, get: func() int { return max(p.adv.Param, 6) }, set: func(v int) error { p.adv.Param = v; return nil },
				hidden: func() bool { return p.adv.Mode != kb.AdvDKR }},
			{label: "Speed", kind: fInt, min: 1, max: 50, unit: " per s", get: func() int { return max(p.adv.Param, 1) }, set: func(v int) error { p.adv.Param = v; return nil },
				hidden: func() bool { return p.adv.Mode != kb.AdvTurbo }},
			{label: "Press point 1", kind: fInt, min: lo, max: hi, format: mm, parse: pm, step: st, hidden: dks, get: func() int { return d.ShallowAct }, set: func(v int) error { d.ShallowAct = v; return nil }},
			{label: "Press point 2", kind: fInt, min: lo, max: hi, format: mm, parse: pm, step: st, hidden: dks, get: func() int { return d.DeepAct }, set: func(v int) error { d.DeepAct = v; return nil }},
			{label: "Release point 2", kind: fInt, min: lo, max: hi, format: mm, parse: pm, step: st, hidden: dks, get: func() int { return d.DeepDeact }, set: func(v int) error { d.DeepDeact = v; return nil }},
			{label: "Release point 1", kind: fInt, min: lo, max: hi, format: mm, parse: pm, step: st, hidden: dks, get: func() int { return d.ShallowDeact }, set: func(v int) error { d.ShallowDeact = v; return nil }},
		}
		phase := []string{"at press 1", "at press 2", "at release 2", "at release 1"}
		for i := 0; i < 4; i++ {
			i := i
			f.fields = append(f.fields, field{label: fmt.Sprintf("Key %d", i+1), kind: fAction, hidden: dks,
				getText: func() string { return a.kb.Keycodes.Format(d.Keycodes[i]) },
				action: func() tea.Cmd {
					p.picker = newPicker(a.kb)
					p.pickFor = func(v uint16) { d.Keycodes[i] = v }
					return nil
				}})
			for j := 0; j < 4; j++ {
				j := j
				f.fields = append(f.fields, field{label: fmt.Sprintf("  %s", phase[j]), kind: fChoice, options: dksActionNames, values: dksActionValues, hidden: func() bool { return dks() || d.Keycodes[i] == 0 },
					get: func() int { return d.Actions[i][j] }, set: func(v int) error { d.Actions[i][j] = v; return nil }})
			}
		}
		f.fields = append(f.fields, field{label: "Save to selected key", kind: fAction, action: func() tea.Cmd { a.setStatus("Saved", p.applyAdvance(a)); return nil }})
	case heSOCD:
		var tn []string
		var tv []int
		for _, v := range []int{2, 3, 4, 5, 6} {
			tn, tv = append(tn, kb.SnapTapTypes[v]), append(tv, v)
		}
		f.fields = []field{
			{label: "Type", kind: fChoice, options: tn, values: tv, get: func() int { return p.snapTyp }, set: func(v int) error { p.snapTyp = v; return nil }},
			{label: "Pair the two marked keys", kind: fAction, action: func() tea.Cmd { a.setStatus("Pair saved", p.addSnap(a)); return nil }},
		}
	case heGamepad:
		setPad := func(fn func(v bool)) func(int) error {
			return func(v int) error {
				old := p.pad
				fn(v == 1)
				if err := k.KB.SetGamepadMode(p.pad); err != nil {
					p.pad = old
					return err
				}
				return nil
			}
		}
		f.fields = []field{
			{label: "Mode", kind: fHeader},
			{label: "XInput controller", kind: fToggle, get: func() int { return b2i(p.pad.XInput) }, set: setPad(func(v bool) { p.pad.XInput = v })},
			{label: "Keys still type", kind: fToggle, get: func() int { return b2i(p.pad.Typing) }, set: setPad(func(v bool) { p.pad.Typing = v })},
			{label: "Analog curve", kind: fHeader},
		}
		for i := 0; i < 4; i++ {
			i := i
			setC := func(fn func(v int)) func(int) error {
				return func(v int) error {
					old := p.curve
					fn(v)
					if err := k.KB.SetCurve(p.curve); err != nil {
						p.curve = old
						return err
					}
					return nil
				}
			}
			f.fields = append(f.fields,
				field{label: fmt.Sprintf("Point %d travel", i+1), kind: fInt, min: 0, max: 40, format: func(v int) string { return fmt.Sprintf("%.1f mm", float64(v)/10) },
					get: func() int { return p.curve[i].X }, set: setC(func(v int) { p.curve[i].X = v })},
				field{label: fmt.Sprintf("Point %d output", i+1), kind: fInt, min: 0, max: 127, step: 4, get: func() int { return p.curve[i].Y }, set: setC(func(v int) { p.curve[i].Y = v })})
		}
	case heCalibrate:
		f.fields = []field{
			{label: "Calibration", kind: fHeader},
			{label: "Start calibration", kind: fAction, action: func() tea.Cmd {
				if err := k.KB.StartCalibration(); err != nil {
					a.setStatus("", err)
					return nil
				}
				a.setStatus("Press every key all the way down, then release it.", nil)
				return calibTick()
			}},
			{label: "Finish calibration", kind: fAction, action: func() tea.Cmd {
				err := k.KB.StopCalibration()
				p.calib = nil
				a.setStatus("Calibration saved", err)
				return nil
			}},
		}
		if p.axis != nil {
			ids, labels := p.switchList(a)
			f.fields = append(f.fields, field{label: "Switches", kind: fHeader},
				field{label: "Switch type", kind: fChoice, options: labels, values: ids, get: func() int { return p.axis.Type },
					set: func(v int) error {
						if err := k.KB.SetAxisType(v); err != nil {
							return err
						}
						p.axis.Type = v
						a.setStatus("Switch type changed. Calibrate all keys now.", nil)
						return nil
					}})
		}
	}
}

func (p *hePage) switchList(a *App) ([]int, []string) {
	ids, labels := []int{1, 2, 3}, []string{"Keychron Quick Lemon", "Gateron Jade", "TTC KOM"}
	if raw, ok := a.kb.Def.Extra["axisList"]; ok {
		var list []struct {
			ID    int    `json:"id"`
			Label string `json:"label"`
		}
		if json.Unmarshal(raw, &list) == nil && len(list) > 0 {
			ids, labels = nil, nil
			for _, it := range list {
				name := switchNames[it.Label]
				if name == "" {
					name = strings.ReplaceAll(strings.TrimPrefix(it.Label, "axis."), "_", " ")
				}
				ids, labels = append(ids, it.ID), append(labels, name)
			}
		}
	}
	return ids, labels
}

type calibMsg struct{}

func calibTick() tea.Cmd {
	return tea.Tick(300*time.Millisecond, func(time.Time) tea.Msg { return calibMsg{} })
}

func (p *hePage) applyTravel(a *App) error {
	k := a.kb
	var keys [][2]int
	for _, t := range p.pane.targets() {
		keys = append(keys, [2]int{t.Row, t.Col})
	}
	if err := k.KB.SetTravel(k.HE.Version, k.Profiles.Current, p.edit, keys, k.Def.Rows); err != nil {
		return err
	}
	return p.save(a)
}

func (p *hePage) applyAdvance(a *App) error {
	k := a.kb
	key := p.pane.current()
	adv := p.adv
	adv.Row, adv.Col = key.Row, key.Col
	cur := k.Profile.Keys[key.Row][key.Col]
	switch adv.Mode {
	case kb.AdvDKS:
		slot := -1
		if cur.AdvMode == kb.AdvReadDKS {
			slot = cur.AdvIndex
		} else {
			used := map[int]bool{}
			for _, d := range k.Profile.DKS {
				used[d.Index] = true
			}
			for i := 0; i < k.Profiles.DKSCount; i++ {
				if !used[i] {
					slot = i
					break
				}
			}
		}
		if slot < 0 {
			return fmt.Errorf("all %d dynamic keystroke slots are in use", k.Profiles.DKSCount)
		}
		adv.Param = slot
	case kb.AdvToggle:
		adv.Param = 0
	case kb.AdvDKR:
		adv.Param = max(adv.Param, 6)
	case kb.AdvTurbo:
		adv.Param = max(adv.Param, 1)
	}
	if cur.AdvMode != kb.AdvReadNone && adv.Mode != kb.AdvRemove {
		if err := k.KB.SetAdvance(k.HE.Version, k.Profiles.Current, kb.Advance{Mode: kb.AdvRemove, Row: key.Row, Col: key.Col}); err != nil {
			return err
		}
	}
	if err := k.KB.SetAdvance(k.HE.Version, k.Profiles.Current, adv); err != nil {
		return err
	}
	return p.save(a)
}

func (p *hePage) addSnap(a *App) error {
	k := a.kb
	t := p.pane.targets()
	if len(t) != 2 {
		return fmt.Errorf("mark exactly two keys, %d are marked", len(t))
	}
	used := map[int]bool{}
	for _, s := range k.Profile.Snap {
		used[s.Index] = true
	}
	idx := -1
	for i := 0; i < k.Profiles.SnapCount; i++ {
		if !used[i] {
			idx = i
			break
		}
	}
	if idx < 0 {
		return fmt.Errorf("all %d pairs are in use", k.Profiles.SnapCount)
	}
	s := kb.SnapTap{Index: idx, Row1: t[0].Row, Col1: t[0].Col, Row2: t[1].Row, Col2: t[1].Col, Type: p.snapTyp}
	if err := k.KB.SetSnapTap(k.Profiles.Current, s); err != nil {
		return err
	}
	p.pane.kv.marked = map[int]bool{}
	return p.save(a)
}

func (p *hePage) deleteSnap(a *App) error {
	k := a.kb
	if p.snapSel >= len(k.Profile.Snap) {
		return nil
	}
	s := k.Profile.Snap[p.snapSel]
	s.Type = 0
	if err := k.KB.SetSnapTap(k.Profiles.Current, s); err != nil {
		return err
	}
	return p.save(a)
}

func (p *hePage) loadSelected(a *App) {
	key := p.pane.current()
	kt := a.kb.Profile.Keys[key.Row][key.Col]
	switch p.cur() {
	case heActuation:
		if kt.Mode != kb.TravelGlobal {
			p.edit.Mode, p.edit.Actuation, p.edit.RTPress, p.edit.RTRelease = kt.Mode, kt.Actuation, kt.RTPress, kt.RTRelease
		}
	case heAdvanced:
		switch kt.AdvMode {
		case kb.AdvReadDKS:
			for _, d := range a.kb.Profile.DKS {
				if d.Index == kt.AdvIndex {
					p.adv.Mode, p.adv.DKS = kb.AdvDKS, d
				}
			}
		case kb.AdvReadToggle:
			p.adv.Mode = kb.AdvToggle
		case kb.AdvReadPad:
			p.adv.Mode, p.adv.Param = kb.AdvGamepad, kt.AdvIndex
		case kb.AdvReadDKR:
			p.adv.Mode, p.adv.Param = kb.AdvDKR, kt.AdvIndex
		case kb.AdvReadTurbo:
			p.adv.Mode, p.adv.Param = kb.AdvTurbo, kt.AdvIndex
		}
	}
}

func (p *hePage) update(a *App, msg tea.Msg) tea.Cmd {
	k := a.kb
	if _, ok := msg.(calibMsg); ok {
		if p.cur() != heCalibrate {
			return nil
		}
		st, err := k.KB.CalibrationState(k.Def.Rows, k.Def.Cols)
		if err != nil {
			a.setStatus("", err)
			return nil
		}
		p.calib = &st
		if st.State == kb.CalibOff || st.State == kb.CalibSave {
			a.setStatus("Calibration finished", nil)
			return nil
		}
		return calibTick()
	}
	if p.picker != nil {
		done, ok, code := p.picker.update(k, msg)
		if done {
			p.picker = nil
			if ok && p.pickFor != nil {
				p.pickFor(code)
			}
		}
		return nil
	}
	if km, ok := msg.(tea.KeyPressMsg); ok && !p.f.capturing() {
		switch km.String() {
		case "]", "[":
			d := 1
			if km.String() == "[" {
				d = len(p.tabs) - 1
			}
			p.tab = (p.tab + d) % len(p.tabs)
			p.keys = true
			p.build(a)
			return nil
		case "p":
			next := (k.Profiles.Current + 1) % max(k.Profiles.Total, 1)
			err := k.KB.SelectProfile(next)
			if err == nil {
				err = k.LoadProfile(next)
			}
			a.setStatus(fmt.Sprintf("Profile %d", next+1), err)
			p.build(a)
			return nil
		}
	}
	if c, ok := msg.(clickMsg); ok && c.y == 0 {
		x := 0
		for i, t := range p.tabs {
			n := len(heTabNames[t]) + 2
			if c.x >= x && c.x < x+n {
				p.tab, p.keys = i, true
				p.build(a)
			}
			x += n + 1
		}
		return nil
	}
	keyed := p.cur() == heActuation || p.cur() == heAdvanced || p.cur() == heSOCD
	if keyed && p.keys {
		if p.pane.handle(msg) {
			return nil
		}
		if km, ok := msg.(tea.KeyPressMsg); ok {
			switch km.String() {
			case "enter":
				p.keys = false
				p.loadSelected(a)
			case "x", "delete", "backspace":
				if p.cur() == heSOCD {
					a.setStatus("Pair removed", p.deleteSnap(a))
				}
			case "tab":
			}
			if p.cur() == heSOCD {
				switch km.String() {
				case "<", ",":
					p.snapSel = max(p.snapSel-1, 0)
				case ">", ".":
					p.snapSel = min(p.snapSel+1, max(len(k.Profile.Snap)-1, 0))
				}
			}
		}
		return nil
	}
	if km, ok := msg.(tea.KeyPressMsg); ok && km.String() == "esc" && keyed && !p.f.capturing() {
		p.keys = true
		return nil
	}
	cmd, err := p.f.update(msg)
	if err != nil {
		a.setStatus("", err)
	}
	return cmd
}

func (p *hePage) look(a *App) func(int, definition.Key) capLook {
	k := a.kb
	t := a.t
	mm := p.mm(a)
	snapOf := map[[2]int]int{}
	for i, s := range k.Profile.Snap {
		snapOf[[2]int{s.Row1, s.Col1}] = i + 1
		snapOf[[2]int{s.Row2, s.Col2}] = i + 1
	}
	return func(i int, key definition.Key) capLook {
		top, _ := k.Label(k.Keymap[0][key.Row][key.Col])
		l := capLook{top: top, bg: t.capFor(key.Color), fg: lipgloss.NewStyle().Foreground(t.keyFg)}
		if key.Row >= len(k.Profile.Keys) || key.Col >= len(k.Profile.Keys[key.Row]) {
			return l
		}
		kt := k.Profile.Keys[key.Row][key.Col]
		switch p.cur() {
		case heActuation:
			switch kt.Mode {
			case kb.TravelStatic:
				l.bottom = strings.TrimSuffix(mm(kt.Actuation), " mm")
			case kb.TravelRapid:
				l.bottom = "RT " + strings.TrimSuffix(mm(kt.Actuation), " mm")
			}
		case heAdvanced:
			l.bottom = map[int]string{kb.AdvReadDKS: "DKS", kb.AdvReadPad: "Pad", kb.AdvReadToggle: "Toggle", kb.AdvReadDKR: "Repeat", kb.AdvReadTurbo: "Turbo"}[kt.AdvMode]
		case heSOCD:
			if n := snapOf[[2]int{key.Row, key.Col}]; n > 0 {
				l.bottom = fmt.Sprintf("Pair %d", n)
			}
		case heCalibrate:
			if p.calib != nil && key.Row < len(p.calib.Done) && key.Col < len(p.calib.Done[key.Row]) && p.calib.Done[key.Row][key.Col] {
				l.bg = lipgloss.NewStyle().Background(t.ok)
				l.fg = lipgloss.NewStyle().Foreground(lipgloss.Color("#ffffff"))
				l.bottom = "done"
			}
		}
		return l
	}
}

func (p *hePage) view(a *App, w, h int) string {
	t := a.t
	k := a.kb
	if p.picker != nil {
		return p.picker.view(t, w, h)
	}
	var tabs []string
	for i, tb := range p.tabs {
		s := " " + heTabNames[tb] + " "
		if i == p.tab {
			tabs = append(tabs, t.sel().Render(s))
		} else {
			tabs = append(tabs, t.dim().Render(s))
		}
	}
	prof := t.dim().Render(fmt.Sprintf("   Profile %d of %d", k.Profiles.Current+1, k.Profiles.Total))
	if k.Profile.Name != "" {
		prof += t.dim().Render(": ") + t.text().Render(k.Profile.Name)
	}
	out := []string{strings.Join(tabs, " ") + prof, ""}
	p.pane.ensure(k.VisibleKeys(), w)
	p.pane.y = len(out)
	out = append(out, p.pane.kv.render(t, p.look(a)), "")
	if p.cur() == heSOCD {
		if len(k.Profile.Snap) == 0 {
			out = append(out, t.dim().Render("No pairs yet. Mark two keys, press enter, then pair them."))
		}
		for i, s := range k.Profile.Snap {
			n1, _ := k.Label(k.Keymap[0][s.Row1][s.Col1])
			n2, _ := k.Label(k.Keymap[0][s.Row2][s.Col2])
			line := fmt.Sprintf("Pair %d  %s + %s  %s", i+1, n1, n2, kb.SnapTapTypes[s.Type])
			if i == p.snapSel {
				out = append(out, t.sel().Render(line)+t.dim().Render("   x remove   < > select"))
			} else {
				out = append(out, t.text().Render(line))
			}
		}
		out = append(out, "")
	}
	rest := h - len(strings.Split(strings.Join(out, "\n"), "\n"))
	body := p.f.view(t, w, rest)
	if p.keys && (p.cur() == heActuation || p.cur() == heAdvanced || p.cur() == heSOCD) {
		body = t.dim().Render(plainForm(body))
	}
	out = append(out, body)
	return strings.Join(out, "\n")
}
