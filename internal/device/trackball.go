package device

import (
	"encoding/json"
	"sort"

	"github.com/hanzpo/kcrn/internal/definition"
	"github.com/hanzpo/kcrn/internal/hidio"
	"github.com/hanzpo/kcrn/internal/keycode"
	"github.com/hanzpo/kcrn/internal/mouse"
)

type Trackball struct {
	T        *mouse.Trackball
	Name     string
	Firmware string
	VPID     uint32
	Keys     *Keyboard
	Buttons  []MouseButton
	Layers   int
	Cols     int
	Keymap   [][]uint16
	Ori      int
	DPILevel int
	DPICount int
	DPIs     []int
	Angle    int
	Scroll   int
	Battery  mouse.Power
	Poll     mouse.TBPoll
	HasPoll  bool
	Sleep    mouse.TBSleep
	HasSleep bool
	Gesture  mouse.Gesture
	ForceG   int
	ForceS   int
}

func KeycodeContext(defs *definition.Client, layers int) *Keyboard {
	k := &Keyboard{Keycodes: keycode.ForProtocol(12), Def: &definition.Definition{}, Layers: layers, defs: defs}
	k.LoadKeycodeGroups()
	return k
}

func OpenTrackball(t hidio.Transport, vpid uint32, name string, defs *definition.Client) (*Trackball, error) {
	tb := mouse.OpenTrackball(t)
	d := &Trackball{T: tb, VPID: vpid, Name: name}
	fw, err := tb.Firmware()
	if err != nil {
		tb.Close()
		return nil, err
	}
	d.Firmware = fw
	var def mouseDef
	if defs != nil {
		if raw, err := defs.MouseDefinition(vpid); err == nil {
			json.Unmarshal(raw, &def)
		}
	}
	d.Buttons = def.Keys
	if len(d.Buttons) == 0 {
		for i, id := range []string{"left", "right", "middle", "backward", "forward", "dpi"} {
			d.Buttons = append(d.Buttons, MouseButton{Index: i, ID: id})
		}
	}
	sort.SliceStable(d.Buttons, func(i, j int) bool { return d.Buttons[i].Index < d.Buttons[j].Index })
	for _, b := range d.Buttons {
		d.Cols = max(d.Cols, b.Index+1)
	}
	if d.Layers, err = tb.LayerCount(); err != nil || d.Layers == 0 {
		d.Layers = 4
	}
	d.Keys = KeycodeContext(defs, d.Layers)
	d.LoadKeymap()
	d.Reload()
	return d, nil
}

func (d *Trackball) LoadKeymap() error {
	total := d.Layers * d.Cols * 2
	var codes []uint16
	for off := 0; off < total; off += 28 {
		n := min(28, total-off)
		part, err := d.T.Keymap(off, n)
		if err != nil {
			return err
		}
		codes = append(codes, part...)
	}
	d.Keymap = make([][]uint16, d.Layers)
	for l := range d.Keymap {
		d.Keymap[l] = make([]uint16, d.Cols)
		for c := range d.Keymap[l] {
			if i := l*d.Cols + c; i < len(codes) {
				d.Keymap[l][c] = codes[i]
			}
		}
	}
	d.Keys.Keymap = make([][][]uint16, d.Layers)
	for l := range d.Keymap {
		d.Keys.Keymap[l] = [][]uint16{d.Keymap[l]}
	}
	return nil
}

func (d *Trackball) SetKey(layer, col int, code uint16) error {
	if err := d.T.SetKeycode(layer, 0, col, code); err != nil {
		return err
	}
	d.Keymap[layer][col] = code
	return nil
}

func (d *Trackball) Reload() {
	t := d.T
	d.Ori, _ = t.Orientation()
	d.DPILevel, _ = t.DPILevel()
	d.DPICount, _ = t.DPICount()
	d.DPIs = make([]int, d.DPICount)
	for i := range d.DPIs {
		d.DPIs[i], _ = t.DPIValue(i)
	}
	d.Angle, _ = t.Angle()
	d.Scroll, _ = t.ScrollDPI()
	d.Battery, _ = t.Battery()
	var err error
	d.Poll, err = t.PollRate()
	d.HasPoll = err == nil && d.Poll.Support != 0
	d.Sleep, err = t.Sleep()
	d.HasSleep = err == nil
	d.Gesture, _ = t.Gesture()
	d.ForceG, d.ForceS, _ = t.ForceGestureScroll()
}

func (d *Trackball) Close() error { return d.T.Close() }
