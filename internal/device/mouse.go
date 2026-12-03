package device

import (
	"encoding/json"
	"fmt"
	"sort"

	"github.com/hanzpo/kcrn/internal/definition"
	"github.com/hanzpo/kcrn/internal/hidio"
	"github.com/hanzpo/kcrn/internal/mouse"
)

type MouseButton struct {
	Index int    `json:"index"`
	ID    string `json:"id"`
}

type mouseDef struct {
	Name string        `json:"name"`
	Keys []MouseButton `json:"keys"`
	DPI  struct {
		Limit  []int    `json:"limit"`
		Colors []string `json:"colors"`
	} `json:"dpi"`
	Sys struct {
		LOD []struct {
			Index int    `json:"index"`
			Value string `json:"value"`
		} `json:"lod"`
		PairKeyModify bool `json:"pairKeyModify"`
	} `json:"sys"`
	Light json.RawMessage `json:"light"`
}

type Mouse struct {
	M        *mouse.Mouse
	Info     *mouse.BaseInfo
	Name     string
	VPID     uint32
	WorkMode int
	Buttons  []MouseButton
	Keys     map[int]mouse.KeyAction
	Macros   map[int]mouse.Macro
	LOD      []string
	LODVals  []int
	HasLight bool
	Light    mouse.Light
	LightDef json.RawMessage
	PairKey  *mouse.PairKey
	DPIMin   int
	DPIMax   int
	Path     string
	HE       []mouse.HE
	Motor    *mouse.Motor
	Guard    *mouse.ScrollGuard
	DynDPI   *mouse.DynamicDPI
	Travel   []int
	RT       []int
	Dock     bool
	DockBtns []MouseButton
	DockKeys map[int]mouse.KeyAction
	DockLED  mouse.Light
	Charge   *int
}

func OpenMouse(t hidio.Transport, proto mouse.Protocol, workMode int, vpid uint32, defs *definition.Client) (*Mouse, error) {
	m := mouse.Open(t, mouse.Config{Protocol: proto, WorkMode: workMode, VPID: vpid})
	info, err := m.Info()
	if err != nil {
		m.Close()
		return nil, fmt.Errorf("mouse info: %w", err)
	}
	if info.VID != 0 {
		vpid = uint32(info.VID)<<16 | uint32(info.PID)
	}
	d := &Mouse{M: m, Info: info, VPID: vpid, WorkMode: workMode, Keys: map[int]mouse.KeyAction{}, Macros: map[int]mouse.Macro{}, DPIMin: 50, DPIMax: info.DPI.Max}
	var def mouseDef
	if defs != nil {
		if p, err := defs.Product(vpid); err == nil {
			d.Name = p.Name
		}
		if raw, err := defs.MouseDefinition(vpid); err == nil {
			json.Unmarshal(raw, &def)
		}
	}
	if d.Name == "" {
		d.Name = def.Name
	}
	if d.Name == "" {
		d.Name = "Keychron mouse"
	}
	if len(def.DPI.Limit) == 2 {
		d.DPIMin, d.DPIMax = def.DPI.Limit[0], def.DPI.Limit[1]
	}
	if d.DPIMax == 0 {
		d.DPIMax = 26000
	}
	for _, l := range def.Sys.LOD {
		d.LOD, d.LODVals = append(d.LOD, l.Value), append(d.LODVals, l.Index)
	}
	d.Buttons = def.Keys
	if len(d.Buttons) == 0 {
		for i, id := range []string{"left", "middle", "right", "backward", "forward"} {
			d.Buttons = append(d.Buttons, MouseButton{Index: i, ID: id})
		}
	}
	sort.SliceStable(d.Buttons, func(i, j int) bool { return d.Buttons[i].Index < d.Buttons[j].Index })
	var idx []int
	for _, b := range d.Buttons {
		idx = append(idx, b.Index)
	}
	if keys, err := m.Keys(idx, false); err == nil {
		for _, k := range keys {
			d.Keys[k.Index] = k.Action
		}
	}
	if len(def.Light) > 0 && string(def.Light) != "false" && string(def.Light) != "null" {
		if l, err := m.Light(); err == nil {
			d.HasLight, d.Light, d.LightDef = true, l, def.Light
		}
	}
	if info.Features.TriggerSense != "" {
		if hs, err := m.HE(); err == nil && len(hs) > 0 {
			d.HE = hs
		}
	}
	if info.Features.Motor {
		if mo, err := m.Motor(); err == nil {
			d.Motor = &mo
		}
	}
	if info.Features.ScrollGuard {
		if g, err := m.ScrollGuard(info.Profile); err == nil {
			d.Guard = &g
		}
	}
	if info.Features.DynamicDPI {
		if dd, err := m.DynamicDPI(info.Profile); err == nil {
			d.DynDPI = &dd
		}
	}
	d.Travel, d.RT = levels(10, 65, 12), levels(0, 55, 12)
	if info.BridgeSupport&16 != 0 && info.Version >= 6 {
		d.loadDock()
	}
	if info.Features.PairKey || def.Sys.PairKeyModify {
		if pk, err := m.PairKey(); err == nil {
			d.PairKey = &pk
		}
	}
	return d, nil
}

func (d *Mouse) SetKey(index int, a mouse.KeyAction) error {
	if err := d.M.SetKey(index, false, a); err != nil {
		return err
	}
	d.Keys[index] = a
	return nil
}

func (d *Mouse) LoadMacro(index int) (mouse.Macro, error) {
	if mc, ok := d.Macros[index]; ok {
		return mc, nil
	}
	mc, err := d.M.Macro(index)
	if err != nil {
		return mouse.Macro{Index: index}, err
	}
	d.Macros[index] = mc
	return mc, nil
}

func (d *Mouse) SaveMacro(mc mouse.Macro) error {
	if d.Info.Protocol == mouse.ProtoNordic {
		var all []mouse.Macro
		d.Macros[mc.Index] = mc
		for _, m := range d.Macros {
			all = append(all, m)
		}
		return d.M.SetMacros(all)
	}
	if err := d.M.SetMacro(mc); err != nil {
		return err
	}
	d.Macros[mc.Index] = mc
	return nil
}

func (d *Mouse) Close() error { return d.M.Close() }

func FindMouse(vid, pid uint16) (mouse.Candidate, bool) {
	infos, err := hidio.Enumerate()
	if err != nil {
		return mouse.Candidate{}, false
	}
	for _, c := range mouse.Candidates(infos) {
		if c.VID == vid && c.PID == pid {
			return c, true
		}
	}
	return mouse.Candidate{}, false
}

func OpenMouseCandidate(c mouse.Candidate, workMode int, vpid uint32, defs *definition.Client) (*Mouse, error) {
	t, err := hidio.OpenPath(c.Path)
	if err != nil {
		return nil, err
	}
	proto := c.Protocol
	if c.Detect {
		if p, err := mouse.Detect(t); err == nil {
			proto = p
		}
	}
	m, err := OpenMouse(t, proto, workMode, vpid, defs)
	if err != nil {
		return nil, err
	}
	m.Path = c.Path
	return m, nil
}

func levels(lo, hi, n int) []int {
	step := (hi - lo) / (n - 1)
	var out []int
	for i := 0; i < n-1; i++ {
		out = append(out, lo+step*i)
	}
	return append(out, hi)
}

func (d *Mouse) loadDock() {
	keys, err := d.M.BridgeKeys()
	if err != nil {
		return
	}
	d.Dock, d.DockKeys = true, map[int]mouse.KeyAction{}
	for _, k := range keys {
		d.DockBtns = append(d.DockBtns, MouseButton{Index: k.Index, ID: fmt.Sprintf("Key %d", k.Index+1)})
		d.DockKeys[k.Index] = k.Action
	}
	d.DockLED, _ = d.M.BridgeLight(0)
	if v, err := d.M.ChargeIndicator(0); err == nil {
		d.Charge = &v
	}
}

func (d *Mouse) SetDockKey(index int, a mouse.KeyAction) error {
	if err := d.M.SetBridgeKey(index, a); err != nil {
		return err
	}
	d.DockKeys[index] = a
	return nil
}
