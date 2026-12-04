package device

import (
	"errors"
	"fmt"
	"runtime"
	"strconv"
	"strings"
	"time"

	"github.com/hanzpo/kcrn/internal/definition"
	"github.com/hanzpo/kcrn/internal/hidio"
	"github.com/hanzpo/kcrn/internal/kb"
	"github.com/hanzpo/kcrn/internal/keycode"
)

type Keyboard struct {
	Info     hidio.Info
	VPID     uint32
	Conn     *hidio.Conn
	KB       *kb.Client
	Def      *definition.Definition
	Product  *definition.Product
	Keycodes *keycode.Table
	Groups   []definition.KeycodeGroup
	Langs    []definition.KeymapLanguage
	defs     *definition.Client
	Wireless bool

	Protocol    int
	JSONVersion int
	Layers      int
	KCVersion   int
	IS          int
	HasKeychron bool
	Features    kb.Features
	Firmware    string
	Misc        kb.MiscInfo
	HasMisc     bool

	Keymap        [][][]uint16
	Encoders      map[[3]int]uint16
	EncoderIDs    []int
	LayoutOptions uint32
	CurrentLayer  int

	MacroCount   int
	MacroSize    int
	Macros       []kb.Macro
	MacroRepeats []int

	Values map[string]int
	Colors map[string][2]int

	RGB          bool
	RGBVersion   int
	LEDCount     int
	LEDMap       [][]int
	PerKeyType   int
	PerKey       []kb.HSV
	Indicators   kb.Indicators
	Mixed        kb.MixedInfo
	Regions      []int
	MixedEffects [][]kb.MixedEffect

	Debounce    *kb.Debounce
	Sleep       *kb.Sleep
	PollRate    *kb.PollRate
	NKRO        *kb.NKRO
	Performance *kb.Performance
	Language    *int
	DIP         *int
	SnapCount   int
	Snaps       []kb.SnapPair
	LatchLimit  int
	Latches     []kb.LatchKey

	HE        *kb.HEInfo
	Profiles  kb.Profiles
	Profile   *kb.Profile
	Pointer   bool
	Warnings  []string
	Customize Customize
}

type Customize struct {
	DPIIndex  int
	DPICount  int
	DPIs      []int
	Angle     int
	AutoMouse kb.AutoMouse
	Touch     kb.Touch
	Gesture   kb.Gesture
	Force     kb.ForceGesture
	Combos    []kb.Combo
	ComboSet  []bool
}

type Options struct {
	Definitions *definition.Client
	LocalDef    string
	Def         *definition.Definition
	Wireless    bool
	VPID        uint32
	Progress    func(string)
}

func (o Options) progress(s string) {
	if o.Progress != nil {
		o.Progress(s)
	}
}

func OpenKeyboard(info hidio.Info, conn *hidio.Conn, opts Options) (*Keyboard, error) {
	k := &Keyboard{Info: info, VPID: info.VPID(), Conn: conn, KB: kb.New(conn), Encoders: map[[3]int]uint16{},
		Values: map[string]int{}, Colors: map[string][2]int{}, Wireless: opts.Wireless}
	if opts.VPID != 0 {
		k.VPID = opts.VPID
	}
	if opts.Wireless {
		conn.Timeout = 2500 * time.Millisecond
	}
	opts.progress("Reading protocol version")
	if _, err := k.KB.ProtocolVersion(); err != nil {
		return nil, fmt.Errorf("protocol version: %w", err)
	}
	k.Protocol = k.KB.Protocol
	k.JSONVersion, _ = k.KB.DefinitionVersion()

	opts.progress("Loading keyboard definition")
	if opts.Definitions != nil {
		if p, err := opts.Definitions.Product(k.VPID); err == nil {
			k.Product = p
		}
	}
	var err error
	if opts.Def != nil {
		k.Def = opts.Def
	} else if opts.LocalDef != "" {
		k.Def, err = definition.LoadFile(opts.LocalDef)
	} else if opts.Definitions != nil {
		k.Def, err = opts.Definitions.Definition(k.VPID, k.Protocol, k.JSONVersion)
	} else {
		err = errors.New("no definition source")
	}
	if err != nil {
		return nil, fmt.Errorf("definition: %w", err)
	}
	if k.Product != nil {
		if n, err := strconv.Atoi(strings.TrimSpace(k.Product.Desc)); err == nil && n > conn.Size() {
			k.Warnings = append(k.Warnings, fmt.Sprintf("this board uses %d-byte reports", n))
		}
	}

	k.Keycodes = keycode.ForProtocol(k.Protocol).WithCustom(k.Def.CustomNames())
	k.defs = opts.Definitions

	opts.progress("Reading layers")
	if k.Layers, err = k.KB.LayerCount(); err != nil {
		return nil, fmt.Errorf("layer count: %w", err)
	}
	if v, is, err := k.KB.KeychronVersion(); err == nil {
		k.HasKeychron, k.KCVersion, k.IS = true, v, is
		k.Features, _ = k.KB.Features(v, is)
		if _, cur, err := k.KB.Layers(); err == nil && cur < k.Layers {
			k.CurrentLayer = cur
		}
		k.Firmware, _ = k.KB.FirmwareVersion()
		if m, err := k.KB.MiscInfo(); err == nil {
			k.Misc, k.HasMisc = m, true
		}
	}
	if k.Firmware == "" && !opts.Wireless && info.Release != 0 {
		k.Firmware = kb.FirmwareFromRelease(info.Release)
	}
	if len(k.Def.Layout.Labels) > 0 {
		k.LayoutOptions, _ = k.KB.LayoutOptions()
	}

	opts.progress("Reading keymap")
	if err := k.LoadKeymap(); err != nil {
		return nil, err
	}
	opts.progress("Reading macros")
	if err := k.LoadMacros(); err != nil {
		k.Warnings = append(k.Warnings, "macros: "+err.Error())
	}
	opts.progress("Reading lighting")
	k.LoadLighting()
	opts.progress("Reading settings")
	k.LoadSettings()
	k.LoadKeycodeGroups()
	if k.Def.HasFeature("HE") {
		opts.progress("Reading Hall effect settings")
		if err := k.LoadHE(); err != nil {
			k.Warnings = append(k.Warnings, "Hall effect: "+err.Error())
		}
	}
	if k.HasMisc && k.hasPointer() {
		opts.progress("Reading pointer settings")
		k.LoadPointer()
	}
	return k, nil
}

func (k *Keyboard) Name() string {
	if k.Product != nil && k.Product.Name != "" {
		return k.Product.Name
	}
	if k.Def != nil && k.Def.Name != "" {
		return k.Def.Name
	}
	return k.Info.Product
}

func (k *Keyboard) LoadKeymap() error {
	km, err := k.KB.Keymap(k.Layers, k.Def.Rows, k.Def.Cols)
	if err != nil {
		return fmt.Errorf("keymap: %w", err)
	}
	k.Keymap = km
	seen := map[int]bool{}
	k.EncoderIDs = nil
	for _, key := range k.Def.Layout.Keys {
		if key.Encoder >= 0 && !seen[key.Encoder] {
			seen[key.Encoder] = true
			k.EncoderIDs = append(k.EncoderIDs, key.Encoder)
		}
	}
	for _, id := range k.EncoderIDs {
		for l := 0; l < k.Layers; l++ {
			for _, cw := range []bool{false, true} {
				v, err := k.KB.Encoder(l, id, cw)
				if err != nil {
					return fmt.Errorf("knob %d: %w", id, err)
				}
				k.Encoders[[3]int{l, id, b2i(cw)}] = v
			}
		}
	}
	return nil
}

func (k *Keyboard) SetKey(layer, row, col int, v uint16) error {
	if err := k.KB.SetKeycode(layer, row, col, v); err != nil {
		return err
	}
	k.Keymap[layer][row][col] = v
	return nil
}

func (k *Keyboard) SetEncoder(layer, id int, cw bool, v uint16) error {
	if err := k.KB.SetEncoder(layer, id, cw, v); err != nil {
		return err
	}
	k.Encoders[[3]int{layer, id, b2i(cw)}] = v
	return nil
}

func (k *Keyboard) LoadMacros() error {
	n, err := k.KB.MacroCount()
	if err != nil {
		return err
	}
	size, err := k.KB.MacroBufferSize()
	if err != nil {
		return err
	}
	buf, err := k.KB.MacroBuffer(size)
	if err != nil {
		return err
	}
	k.MacroCount, k.MacroSize = n, size
	k.Macros = nil
	for _, raw := range kb.SplitMacros(buf, n) {
		k.Macros = append(k.Macros, kb.DecodeMacro(raw, k.Protocol))
	}
	if k.Features.MacroRepeat {
		k.MacroRepeats, _ = k.KB.MacroRepeats()
	}
	return nil
}

func (k *Keyboard) SaveMacros() error {
	buf := kb.EncodeMacros(k.Macros, k.Protocol)
	return k.KB.SetMacroBuffer(buf, k.MacroSize)
}

func (k *Keyboard) MacroBytesUsed() int { return len(kb.EncodeMacros(k.Macros, k.Protocol)) }

func (k *Keyboard) LightingItems() []definition.Item {
	var out []definition.Item
	for _, m := range k.Def.Menus {
		for _, it := range m.AllItems() {
			if it.Channel > 0 {
				out = append(out, it)
			}
		}
	}
	return out
}

func (k *Keyboard) LoadLighting() {
	for _, it := range k.LightingItems() {
		n := 1
		if it.Type == "color" {
			n = 2
		}
		b, err := k.KB.CustomGet(it.Channel, it.ValueID, n)
		if err != nil {
			continue
		}
		if it.Type == "color" {
			k.Colors[it.ID] = [2]int{int(b[0]), int(b[1])}
		} else {
			k.Values[it.ID] = int(b[0])
		}
	}
	if !k.Features.KeychronRGB {
		return
	}
	info, err := k.KB.RGBInfo()
	if err != nil {
		return
	}
	k.RGB, k.RGBVersion = true, info.Version
	if n, err := k.KB.LEDCount(); err == nil {
		k.LEDCount = n
	}
	k.LEDMap, _ = k.KB.LEDMap(k.Def.Rows, k.Def.Cols)
	k.PerKeyType, _ = k.KB.PerKeyType()
	k.PerKey, _ = k.KB.PerKeyColors(k.LEDCount)
	k.Indicators, _ = k.KB.Indicators()
	if m, err := k.KB.MixedInfo(); err == nil && m.Regions > 0 {
		k.Mixed = m
		k.Regions, _ = k.KB.Regions(k.LEDCount)
		k.MixedEffects = make([][]kb.MixedEffect, m.Regions)
		for r := 0; r < m.Regions; r++ {
			k.MixedEffects[r], _ = k.KB.MixedEffects(r, m.EffectsPerRegion)
		}
	}
}

func (k *Keyboard) SetValue(it definition.Item, v int) error {
	if err := k.KB.CustomSet(it.Channel, it.ValueID, byte(v)); err != nil {
		return err
	}
	k.Values[it.ID] = v
	return k.KB.CustomSave(it.Channel)
}

func (k *Keyboard) SetColor(it definition.Item, h, s int) error {
	if err := k.KB.CustomSet(it.Channel, it.ValueID, byte(h), byte(s)); err != nil {
		return err
	}
	k.Colors[it.ID] = [2]int{h, s}
	return k.KB.CustomSave(it.Channel)
}

func (k *Keyboard) EffectIndex(name string) int {
	for _, it := range k.LightingItems() {
		if it.Type != "dropdown" {
			continue
		}
		for _, o := range it.Dropdown {
			if strings.EqualFold(strings.ReplaceAll(o.Label, " ", ""), strings.ReplaceAll(name, " ", "")) {
				return o.Value
			}
		}
	}
	return -1
}

func (k *Keyboard) LEDFor(row, col int) int {
	if row < len(k.LEDMap) && col < len(k.LEDMap[row]) {
		return k.LEDMap[row][col]
	}
	return -1
}

func (k *Keyboard) LoadSettings() {
	if !k.HasKeychron {
		return
	}
	if k.Def != nil && k.Def.HasFeature("DIP") {
		if v, err := k.KB.DIPFunction(); err == nil {
			k.DIP = &v
		}
	}
	misc := func(bit int) bool { return !k.HasMisc || k.Misc.Mask&byte(bit) != 0 }
	if k.Features.Debounce || (k.HasMisc && misc(kb.MiscDebounce)) {
		if d, err := k.KB.Debounce(); err == nil {
			k.Debounce = &d
		}
	}
	if k.Features.Sleep || (k.HasMisc && misc(kb.MiscWirelessLPM)) {
		if s, err := k.KB.Sleep(); err == nil && (s.Sleep != 0 || s.BacklightOff != 0) {
			k.Sleep = &s
		}
	}
	if k.Features.PollRate || (k.HasMisc && misc(kb.MiscReportRate)) {
		if p, err := k.KB.PollRate(k.Misc.Version); err == nil {
			k.PollRate = &p
		}
	}
	if k.Features.PerformanceMode {
		if p, err := k.KB.Performance(); err == nil {
			k.Performance = &p
		}
	} else if k.HasMisc && misc(kb.MiscNKRO) {
		if n, err := k.KB.NKRO(k.KCVersion); err == nil && n.Supported {
			k.NKRO = &n
		}
	}
	if k.HasMisc && misc(kb.MiscLanguage) {
		if l, err := k.KB.Language(); err == nil {
			k.Language = &l
		}
	}
	if k.Features.SnapClick && !k.Def.HasFeature("HE") {
		if n, err := k.KB.SnapClickCount(); err == nil && n > 0 {
			k.SnapCount = n
			k.Snaps, _ = k.KB.SnapClicks(n)
		}
	}
	if k.Features.Latch {
		if n, lim, err := k.KB.LatchInfo(); err == nil {
			k.LatchLimit = lim
			k.Latches, _ = k.KB.Latches(n)
		}
	}
}

func (k *Keyboard) LoadHE() error {
	info, err := k.KB.HEInfo()
	if err != nil {
		return err
	}
	k.HE = &info
	if k.Profiles, err = k.KB.Profiles(); err != nil {
		return err
	}
	return k.LoadProfile(k.Profiles.Current)
}

func (k *Keyboard) LoadProfile(p int) error {
	prof, err := k.KB.ReadProfile(k.HE.Version, k.Profiles, p, k.Def.Rows, k.Def.Cols)
	if err != nil {
		return err
	}
	k.Profile = prof
	k.Profiles.Current = p
	return nil
}

func (k *Keyboard) hasPointer() bool {
	if k.Product == nil {
		return true
	}
	m := k.Product.Dict["o_menu"]
	return strings.Contains(m, "POINTER_DPI") || strings.Contains(m, "ANGLE")
}

func (k *Keyboard) LoadPointer() error {
	c := &k.Customize
	var err error
	if c.DPICount, err = k.KB.DPICount(); err != nil {
		return err
	}
	c.DPIIndex, _ = k.KB.DPIIndex()
	c.DPIs = make([]int, c.DPICount)
	for i := range c.DPIs {
		c.DPIs[i], _ = k.KB.DPIValue(i)
	}
	c.Angle, _ = k.KB.Angle()
	c.AutoMouse, _ = k.KB.AutoMouse()
	c.Touch, _ = k.KB.Touch()
	c.Gesture, _ = k.KB.Gesture()
	c.Force, _ = k.KB.ForceGesture()
	c.Combos, c.ComboSet = nil, nil
	for i := 0; i < 16; i++ {
		cb, ok, err := k.KB.Combo(i)
		if err != nil {
			break
		}
		if !ok {
			cb = kb.Combo{Index: i, Timeout: 50, LayerMask: 0xFF, Keys: [4]int{-1, -1, -1, -1}}
		}
		c.Combos, c.ComboSet = append(c.Combos, cb), append(c.ComboSet, ok)
	}
	k.Pointer = c.DPICount > 0
	return nil
}

func (k *Keyboard) optionBits(i int) int {
	n := len(k.Def.Layout.Labels[i].Options)
	bits := 1
	for n > 2 && (1<<bits) < n {
		bits++
	}
	return bits
}

func (k *Keyboard) optionShift(i int) int {
	shift := 0
	for j := i + 1; j < len(k.Def.Layout.Labels); j++ {
		shift += k.optionBits(j)
	}
	return shift
}

func (k *Keyboard) LayoutOption(i int) int {
	return int(k.LayoutOptions>>k.optionShift(i)) & (1<<k.optionBits(i) - 1)
}

func (k *Keyboard) SetLayoutOption(i, v int) error {
	mask := uint32(1<<k.optionBits(i)-1) << k.optionShift(i)
	nv := k.LayoutOptions&^mask | uint32(v)<<k.optionShift(i)&mask
	if err := k.KB.SetLayoutOptions(nv); err != nil {
		return err
	}
	k.LayoutOptions = nv
	return nil
}

func (k *Keyboard) VisibleKeys() []definition.Key {
	opts := map[int]int{}
	for i := range k.Def.Layout.Labels {
		opts[i] = k.LayoutOption(i)
	}
	disabled := k.Def.DisabledKeys()
	var out []definition.Key
	for _, key := range definition.VisibleKeys(k.Def.Layout.Keys, opts) {
		if disabled[[2]int{key.Row, key.Col}] {
			continue
		}
		out = append(out, key)
	}
	return out
}

func (k *Keyboard) Label(v uint16) (short, long string) {
	name := k.Keycodes.Format(v)
	if strings.HasPrefix(name, "CUSTOM(") {
		var i int
		fmt.Sscanf(name, "CUSTOM(%d)", &i)
		if i < len(k.Def.Custom) {
			c := k.Def.Custom[i]
			s := c.ShortName
			if s == "" {
				s = c.Name
			}
			return s, c.Title
		}
	}
	for _, g := range k.Groups {
		for _, kc := range g.Keycodes {
			if kc.Code == name {
				s := kc.ShortName
				if s == "" {
					s = kc.Name
				}
				t := kc.Title
				if t == "" {
					t = name
				}
				return strings.ReplaceAll(s, "<br/>", " "), t
			}
		}
	}
	return ShortName(name), name
}

func (k *Keyboard) LoadKeycodeGroups() {
	if k.defs == nil {
		return
	}
	if k.Langs == nil {
		k.Langs, _ = k.defs.KeymapLanguages()
	}
	osName := "win"
	if runtime.GOOS == "darwin" {
		osName = "mac"
	}
	code := "us"
	if k.Language != nil && *k.Language >= 1 && *k.Language <= len(k.Langs) {
		code = k.Langs[*k.Language-1].Code
	}
	if g, err := k.defs.KeycodeGroups(code, osName); err == nil {
		k.Groups = g
	} else if code != "us" {
		k.Groups, _ = k.defs.KeycodeGroups("us", osName)
	}
}

func (k *Keyboard) SetLanguage(v int) error {
	if err := k.KB.SetLanguage(v); err != nil {
		return err
	}
	k.Language = &v
	k.LoadKeycodeGroups()
	return nil
}

func (k *Keyboard) Close() error { return k.Conn.Close() }

func b2i(b bool) int {
	if b {
		return 1
	}
	return 0
}
