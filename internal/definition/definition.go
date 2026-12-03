package definition

import (
	"encoding/json"
	"fmt"
	"strconv"
	"strings"
)

type Key struct {
	Row, Col  int
	X, Y      float64
	W, H      float64
	R, RX, RY float64
	Decal     bool
	Color     string
	Encoder   int
	Group     int
	Option    int
	LED       int
}

type Layout struct {
	Width, Height float64
	Keys          []Key
	Labels        []Label
}

type Label struct {
	Name    string
	Options []string
}

type Custom struct {
	Name      string `json:"name"`
	Title     string `json:"title"`
	ShortName string `json:"shortName"`
}

type Definition struct {
	Name            string
	VPID            uint32
	FirmwareVersion int
	Feature         []string
	Extra           map[string]json.RawMessage
	Menus           []Menu
	Keycodes        []string
	Custom          []Custom
	Rows, Cols      int
	Layout          Layout
	LayerNames      []string
	Bootloader      string
	Lighting        *Lighting
	Raw             json.RawMessage
}

type Lighting struct {
	Extends          string
	UnderglowEffects [][2]any
}

type Menu struct {
	Label   string
	Items   []Item
	Content []Menu
}

type Item struct {
	Label     string
	Type      string
	ShowIf    string
	ID        string
	Channel   int
	ValueID   int
	Extra     []int
	Options   json.RawMessage
	Dropdown  []Option
	Min, Max  int
	Toggle    [2]int
	HasToggle bool
}

type Option struct {
	Label string
	Value int
}

func (d *Definition) HasFeature(f string) bool {
	for _, x := range d.Feature {
		if strings.EqualFold(x, f) {
			return true
		}
	}
	return false
}

func (d *Definition) CustomNames() []string {
	out := make([]string, len(d.Custom))
	for i, c := range d.Custom {
		out[i] = c.ShortName
		if out[i] == "" {
			out[i] = c.Name
		}
	}
	return out
}

func (d *Definition) Modes() []string {
	var m []string
	if raw, ok := d.Extra["mode"]; ok && json.Unmarshal(raw, &m) == nil {
		return m
	}
	return []string{"USB", "BLE", "2.4G"}
}

func (d *Definition) DisabledKeys() map[[2]int]bool {
	out := map[[2]int]bool{}
	var keys [][2]int
	if raw, ok := d.Extra["disableKey"]; ok && json.Unmarshal(raw, &keys) == nil {
		for _, k := range keys {
			out[k] = true
		}
	}
	return out
}

type rawDef struct {
	Name            string                     `json:"name"`
	VendorProductID json.RawMessage            `json:"vendorProductId"`
	VendorID        string                     `json:"vendorId"`
	ProductID       string                     `json:"productId"`
	FirmwareVersion json.RawMessage            `json:"firmwareVersion"`
	Feature         []string                   `json:"feature"`
	Extra           map[string]json.RawMessage `json:"extra"`
	Menus           []json.RawMessage          `json:"menus"`
	Keycodes        []string                   `json:"keycodes"`
	CustomKeycodes  []Custom                   `json:"customKeycodes"`
	Matrix          struct{ Rows, Cols int }   `json:"matrix"`
	Layouts         json.RawMessage            `json:"layouts"`
	Layers          []string                   `json:"layers"`
	Bootloader      string                     `json:"bootloader"`
	Lighting        json.RawMessage            `json:"lighting"`
}

func Parse(data []byte) (*Definition, error) {
	var r rawDef
	if err := json.Unmarshal(data, &r); err != nil {
		return nil, fmt.Errorf("definition: %w", err)
	}
	d := &Definition{
		Name: r.Name, Feature: r.Feature, Extra: r.Extra,
		Keycodes: r.Keycodes, Custom: r.CustomKeycodes, Rows: r.Matrix.Rows, Cols: r.Matrix.Cols,
		LayerNames: r.Layers, Bootloader: r.Bootloader, Raw: data,
	}
	if n, err := strconv.ParseInt(strings.Trim(string(r.FirmwareVersion), `" `), 0, 32); err == nil {
		d.FirmwareVersion = int(n)
	}
	if d.Extra == nil {
		d.Extra = map[string]json.RawMessage{}
	}
	if d.Bootloader == "" {
		var b string
		if raw, ok := d.Extra["bootloader"]; ok && json.Unmarshal(raw, &b) == nil {
			d.Bootloader = b
		}
	}
	d.VPID = parseVPID(r)
	lay, err := parseLayouts(r.Layouts)
	if err != nil {
		return nil, err
	}
	d.Layout = lay
	for _, m := range r.Menus {
		menu, err := parseMenu(m)
		if err != nil {
			return nil, err
		}
		if menu != nil {
			d.Menus = append(d.Menus, *menu)
		}
	}
	if len(r.Lighting) > 0 && r.Lighting[0] == '{' {
		var l struct {
			Extends          string  `json:"extends"`
			UnderglowEffects [][]any `json:"underglowEffects"`
		}
		if json.Unmarshal(r.Lighting, &l) == nil {
			d.Lighting = &Lighting{Extends: l.Extends}
			for _, e := range l.UnderglowEffects {
				if len(e) == 2 {
					d.Lighting.UnderglowEffects = append(d.Lighting.UnderglowEffects, [2]any{e[0], e[1]})
				}
			}
		}
	} else if len(r.Lighting) > 0 {
		var s string
		if json.Unmarshal(r.Lighting, &s) == nil {
			d.Lighting = &Lighting{Extends: s}
		}
	}
	return d, nil
}

func parseVPID(r rawDef) uint32 {
	var n float64
	if json.Unmarshal(r.VendorProductID, &n) == nil && n > 0 {
		return uint32(n)
	}
	var vid, pid uint32
	fmt.Sscanf(strings.TrimPrefix(strings.ToLower(r.VendorID), "0x"), "%x", &vid)
	fmt.Sscanf(strings.TrimPrefix(strings.ToLower(r.ProductID), "0x"), "%x", &pid)
	return vid<<16 | pid
}

func parseLayouts(raw json.RawMessage) (Layout, error) {
	var probe struct {
		Keys   json.RawMessage `json:"keys"`
		Keymap json.RawMessage `json:"keymap"`
		Labels []any           `json:"labels"`
		Width  float64         `json:"width"`
		Height float64         `json:"height"`
	}
	if err := json.Unmarshal(raw, &probe); err != nil {
		return Layout{}, fmt.Errorf("layouts: %w", err)
	}
	var lay Layout
	lay.Labels = parseLabels(probe.Labels)
	if len(probe.Keys) > 0 {
		var keys []struct {
			Row, Col  int
			X, Y      float64
			W, H      float64
			R, RX, RY float64
			D         bool
			Color     string
			EI        *int `json:"ei"`
		}
		if err := json.Unmarshal(probe.Keys, &keys); err != nil {
			return lay, fmt.Errorf("layouts.keys: %w", err)
		}
		for _, k := range keys {
			key := Key{Row: k.Row, Col: k.Col, X: k.X, Y: k.Y, W: k.W, H: k.H, R: k.R, RX: k.RX, RY: k.RY,
				Decal: k.D, Color: k.Color, Encoder: -1, Group: -1, Option: -1, LED: -1}
			if k.EI != nil {
				key.Encoder = *k.EI
			}
			if key.W == 0 {
				key.W = 1
			}
			if key.H == 0 {
				key.H = 1
			}
			lay.Keys = append(lay.Keys, key)
		}
		lay.Width, lay.Height = probe.Width, probe.Height
		return lay, nil
	}
	if len(probe.Keymap) > 0 {
		keys, err := ParseKLE(probe.Keymap)
		if err != nil {
			return lay, err
		}
		lay.Keys = keys
		for _, k := range keys {
			if k.X+k.W > lay.Width {
				lay.Width = k.X + k.W
			}
			if k.Y+k.H > lay.Height {
				lay.Height = k.Y + k.H
			}
		}
		return lay, nil
	}
	return lay, fmt.Errorf("layouts: no keys")
}

func parseLabels(raw []any) []Label {
	var out []Label
	for _, l := range raw {
		switch v := l.(type) {
		case string:
			out = append(out, Label{Name: v, Options: []string{"Off", "On"}})
		case []any:
			lab := Label{}
			for i, s := range v {
				str, _ := s.(string)
				if i == 0 {
					lab.Name = str
				} else {
					lab.Options = append(lab.Options, str)
				}
			}
			out = append(out, lab)
		}
	}
	return out
}

func parseMenu(raw json.RawMessage) (*Menu, error) {
	if len(raw) > 0 && raw[0] == '"' {
		return nil, nil
	}
	var m struct {
		Label   string            `json:"label"`
		Content []json.RawMessage `json:"content"`
	}
	if err := json.Unmarshal(raw, &m); err != nil {
		return nil, fmt.Errorf("menu: %w", err)
	}
	out := &Menu{Label: m.Label}
	for _, c := range m.Content {
		var probe struct {
			Type    string          `json:"type"`
			Content json.RawMessage `json:"content"`
		}
		json.Unmarshal(c, &probe)
		if probe.Type == "" {
			sub, err := parseMenu(c)
			if err != nil {
				return nil, err
			}
			if sub != nil {
				out.Content = append(out.Content, *sub)
			}
			continue
		}
		it, err := parseItem(c)
		if err != nil {
			return nil, err
		}
		out.Items = append(out.Items, it)
	}
	return out, nil
}

func parseItem(raw json.RawMessage) (Item, error) {
	var r struct {
		Label   string          `json:"label"`
		Type    string          `json:"type"`
		ShowIf  string          `json:"showIf"`
		Options json.RawMessage `json:"options"`
		Content []any           `json:"content"`
	}
	if err := json.Unmarshal(raw, &r); err != nil {
		return Item{}, fmt.Errorf("menu item: %w", err)
	}
	it := Item{Label: r.Label, Type: r.Type, ShowIf: r.ShowIf, Options: r.Options}
	for i, c := range r.Content {
		switch v := c.(type) {
		case string:
			if i == 0 {
				it.ID = v
			}
		case float64:
			switch i {
			case 1:
				it.Channel = int(v)
			case 2:
				it.ValueID = int(v)
			default:
				it.Extra = append(it.Extra, int(v))
			}
		}
	}
	switch r.Type {
	case "range":
		var mm []int
		if json.Unmarshal(r.Options, &mm) == nil && len(mm) == 2 {
			it.Min, it.Max = mm[0], mm[1]
		} else {
			it.Max = 255
		}
	case "dropdown":
		var opts []any
		json.Unmarshal(r.Options, &opts)
		for i, o := range opts {
			switch v := o.(type) {
			case string:
				it.Dropdown = append(it.Dropdown, Option{Label: v, Value: i})
			case []any:
				if len(v) == 2 {
					s, _ := v[0].(string)
					n, _ := v[1].(float64)
					it.Dropdown = append(it.Dropdown, Option{Label: s, Value: int(n)})
				}
			}
		}
	case "toggle":
		it.Toggle = [2]int{0, 1}
		var tv []int
		if json.Unmarshal(r.Options, &tv) == nil && len(tv) == 2 {
			it.Toggle = [2]int{tv[0], tv[1]}
		}
		it.HasToggle = true
	}
	return it, nil
}

func (m Menu) AllItems() []Item {
	out := append([]Item{}, m.Items...)
	for _, c := range m.Content {
		out = append(out, c.AllItems()...)
	}
	return out
}
