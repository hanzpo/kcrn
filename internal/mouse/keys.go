package mouse

import "fmt"

type FunType byte

const (
	FunRemove      FunType = 0
	FunMouse       FunType = 1
	FunKeyboard    FunType = 2
	FunMedia       FunType = 3
	FunMacro       FunType = 4
	FunDPI         FunType = 5
	FunLight       FunType = 6
	FunGame        FunType = 7
	FunShortcut    FunType = 8
	FunDisable     FunType = 9
	FunProfile     FunType = 10
	FunFn          FunType = 11
	FunPollingRate FunType = 13
	FunCustom      FunType = 15
)

func (f FunType) String() string {
	switch f {
	case FunRemove:
		return "Remove"
	case FunMouse:
		return "Mouse"
	case FunKeyboard:
		return "Keyboard"
	case FunMedia:
		return "Media"
	case FunMacro:
		return "Macro"
	case FunDPI:
		return "Dpi"
	case FunLight:
		return "Light"
	case FunGame:
		return "Game"
	case FunShortcut:
		return "ShortCut"
	case FunDisable:
		return "Disable"
	case FunProfile:
		return "Profile"
	case FunFn:
		return "Fn"
	case FunPollingRate:
		return "PollingRate"
	case FunCustom:
		return "Custom"
	}
	return fmt.Sprintf("FunType(%d)", byte(f))
}

const (
	ModCtrl   = 1
	ModShift  = 2
	ModAlt    = 4
	ModWin    = 8
	ModCtrlR  = 16
	ModShiftR = 32
	ModAltR   = 64
	ModWinR   = 128
)

const (
	DirUp    = 1
	DirDown  = 2
	DirLeft  = 4
	DirRight = 8
)

const (
	CustomCursorScroll = 1
	CustomCursorKey    = 2
	CustomIRHEMode     = 3
)

const (
	IRTargetLeft  = 0
	IRTargetRight = 2
	IRTargetAll   = 204
	IRActToggle   = 0
	IRActIR       = 1
	IRActHE       = 2
)

const (
	GameMouseLeft   = 1
	GameMouseRight  = 2
	GameMouseMiddle = 4
	GameMouseFront  = 8
	GameMouseBack   = 16
)

type Named struct {
	Name  string
	Value uint32
}

type table []Named

func (t table) value(name string) (uint32, bool) {
	for _, n := range t {
		if n.Name == name {
			return n.Value, true
		}
	}
	return 0, false
}

func (t table) name(v uint32) string {
	for _, n := range t {
		if n.Value == v {
			return n.Name
		}
	}
	return ""
}

var basic1K = table{
	{"left", 65536}, {"right", 131072}, {"middle", 262144}, {"forward", 524288}, {"backward", 1048576},
	{"leftDouble", 8388608}, {"upScroll", 512}, {"downScroll", 65024}, {"leftScroll", 254}, {"rightScroll", 2},
	{"leftScrollSustain", 4194559}, {"rightScrollSustain", 4194305},
}

var basic8K = table{
	{"left", 65536}, {"right", 131072}, {"middle", 262144}, {"forward", 1048576}, {"backward", 524288},
	{"leftDouble", 8388608}, {"upScroll", 512}, {"downScroll", 65024}, {"leftScroll", 254}, {"rightScroll", 2},
	{"leftScrollSustain", 4194559}, {"rightScrollSustain", 4194305},
}

var basic4K = table{
	{"left", 16838656}, {"right", 16838912}, {"middle", 16839168}, {"forward", 16839680}, {"backward", 16839424},
	{"leftDouble", 16840960}, {"upScroll", 16840705}, {"downScroll", 16840959}, {"leftScroll", 16840191},
	{"rightScroll", 16840193}, {"scrollLeftClick", 16840447}, {"scrollRightClick", 16839937},
}

var media8K = table{
	{"volumeUp", 233}, {"volumeDown", 234}, {"mute", 226}, {"player", 387}, {"pause", 205},
	{"previous", 182}, {"next", 181}, {"stop", 183},
}

var media4K = table{
	{"volumeUp", 50391296}, {"volumeDown", 50391552}, {"mute", 50389504}, {"player", 50365185},
	{"pause", 50384128}, {"previous", 50378240}, {"next", 50377984}, {"stop", 50378496},
}

var loop8K = table{{"loop", 1}, {"next", 2}, {"prev", 3}}

var dpiLoop4K = table{{"loop", 117441280}, {"next", 117440768}, {"prev", 117441024}}

var rateLoop4K = table{{"loop", 83886848}, {"next", 83886336}, {"prev", 83886592}}

var shortcut8K = table{
	{"brightnessUp", 814848}, {"brightnessDown", 815104}, {"calculate", 823809}, {"myComputer", 824321},
	{"homePage", 795394}, {"email", 821761}, {"refresh", 458814}, {"switchApp", 459819}, {"task", 827138},
	{"launchPad", 827394}, {"home", 460807}, {"screenshot", 461334}, {"copy", 459014}, {"cut", 459035},
	{"paste", 459033}, {"screenshotMac", 461345}, {"copyMac", 460806}, {"cutMac", 460827}, {"pasteMac", 460825},
	{"webLessen", 459053}, {"webMagnify", 459054}, {"webLessenMac", 460845}, {"webMagnifyMac", 460846},
}

var shortcut4K = table{
	{"brightnessUp", 50360064}, {"brightnessDown", 50360320}, {"calculate", 50369025}, {"myComputer", 50369537},
	{"homePage", 50340610}, {"email", 50366977}, {"refresh", 15872}, {"switchApp", 167837696}, {"task", 86528},
	{"launchPad", 50372610}, {"dock", 788224}, {"home", 526080}, {"screenshot", 660992}, {"copy", 67072},
	{"cut", 72448}, {"paste", 71936}, {"screenshotMac", 663808}, {"copyMac", 525824}, {"cutMac", 531200},
	{"pasteMac", 530688}, {"webLessen", 77056}, {"webMagnify", 77312}, {"webLessenMac", 535808},
	{"webMagnifyMac", 536064},
}

var light8K = table{
	{"swichLight", 1}, {"speedSwitch", 2}, {"colorSwitch", 3}, {"lightBrightnessUp", 4}, {"lightBrightnessDown", 5},
}

var light4K = table{
	{"swichLight", 167903232}, {"speedSwitch", 167968768}, {"colorSwitch", 168034304},
	{"lightBrightnessUp", 168099840}, {"lightBrightnessDown", 168165376},
}

var profile4K = table{
	{"profile1", 134218752}, {"profile2", 134218753}, {"profile3", 134218754}, {"profile4", 134218755},
	{"profile5", 134218756},
}

func is4KFamily(p Protocol) bool { return p == Proto4K || p == ProtoNordic }

func BasicKeys(p Protocol) []Named {
	switch {
	case p == Proto1K:
		return basic1K
	case is4KFamily(p):
		return basic4K
	}
	return basic8K
}

func MediaKeys(p Protocol) []Named {
	if is4KFamily(p) {
		return media4K
	}
	return media8K
}

func ShortcutKeys(p Protocol) []Named {
	if is4KFamily(p) {
		return shortcut4K
	}
	return shortcut8K
}

func LightKeys(p Protocol) []Named {
	if is4KFamily(p) {
		return light4K
	}
	return light8K
}

func LoopKeys() []Named { return loop8K }

type Game struct {
	Mouse bool
	Key   byte
	Rate  int
	Count int
}

type KeyAction struct {
	Type    FunType
	Data    []byte
	Name    string
	Value   uint32
	Mods    byte
	Keys    []byte
	Game    Game
	Macro   int
	Profile int
	Custom  byte
	Dir     byte
	Target  byte
	Action  byte
}

type Key struct {
	Index  int
	Action KeyAction
}

func be(v uint32, n int) []byte {
	out := make([]byte, n)
	for i := 0; i < n; i++ {
		out[n-1-i] = byte(v >> (8 * i))
	}
	return out
}

func le16(v int) []byte { return []byte{byte(v), byte(v >> 8)} }

func beNum(b []byte) uint32 {
	var v uint32
	for _, x := range b {
		v = v<<8 | uint32(x)
	}
	return v
}

func lookup(t table, kind, name string) (uint32, error) {
	v, ok := t.value(name)
	if !ok {
		return 0, fmt.Errorf("unknown %s key %q", kind, name)
	}
	return v, nil
}

func BasicKey(p Protocol, name string) (KeyAction, error) {
	v, err := lookup(BasicKeys(p), "mouse", name)
	if err != nil {
		return KeyAction{}, err
	}
	n := 3
	if is4KFamily(p) {
		n = 4
	}
	return KeyAction{Type: FunMouse, Data: be(v, n), Name: name, Value: v}, nil
}

func KeyboardKey(p Protocol, mods byte, keys ...byte) KeyAction {
	if is4KFamily(p) {
		var k byte
		if len(keys) > 0 {
			k = keys[0]
		}
		return KeyAction{Type: FunKeyboard, Data: []byte{0, mods, k, 0}, Mods: mods, Keys: keys[:min(len(keys), 1)]}
	}
	return KeyAction{Type: FunKeyboard, Data: append([]byte{mods}, keys...), Mods: mods, Keys: keys}
}

func MediaKey(p Protocol, name string) (KeyAction, error) {
	v, err := lookup(MediaKeys(p), "media", name)
	if err != nil {
		return KeyAction{}, err
	}
	if is4KFamily(p) {
		return KeyAction{Type: FunMedia, Data: be(v, 4), Name: name, Value: v}, nil
	}
	return KeyAction{Type: FunMedia, Data: le16(int(v)), Name: name, Value: v}, nil
}

func DPIKey(p Protocol, name string) (KeyAction, error) {
	if is4KFamily(p) {
		v, err := lookup(dpiLoop4K, "dpi", name)
		if err != nil {
			return KeyAction{}, err
		}
		return KeyAction{Type: FunDPI, Data: be(v, 4), Name: name, Value: v}, nil
	}
	v, err := lookup(loop8K, "dpi", name)
	if err != nil {
		return KeyAction{}, err
	}
	if p == Proto1K {
		return KeyAction{Type: FunDPI, Data: []byte{byte(v)}, Name: name, Value: v}, nil
	}
	return KeyAction{Type: FunDPI, Data: le16(int(v)), Name: name, Value: v}, nil
}

func RateKey(p Protocol, name string) (KeyAction, error) {
	switch p {
	case Proto4K:
		v, err := lookup(dpiLoop4K, "polling rate", name)
		if err != nil {
			return KeyAction{}, err
		}
		return KeyAction{Type: FunPollingRate, Data: be(v, 4), Name: name, Value: v}, nil
	case ProtoNordic:
		v, err := lookup(rateLoop4K, "polling rate", name)
		if err != nil {
			return KeyAction{}, err
		}
		return KeyAction{Type: FunPollingRate, Data: be(v, 4), Name: name, Value: v}, nil
	}
	v, err := lookup(loop8K, "polling rate", name)
	if err != nil {
		return KeyAction{}, err
	}
	if p == Proto1K {
		return KeyAction{Type: FunPollingRate, Data: []byte{byte(v)}, Name: name, Value: v}, nil
	}
	return KeyAction{Type: FunPollingRate, Data: le16(int(v)), Name: name, Value: v}, nil
}

func GameKey(p Protocol, g Game) KeyAction {
	if is4KFamily(p) {
		hi := g.Count / 255
		lo := g.Count
		if g.Count > 255 {
			lo = g.Count - 255*hi - hi
		}
		b0 := byte(48 + hi)
		if g.Mouse {
			b0 = byte(16 + hi)
		}
		return KeyAction{Type: FunGame, Data: []byte{b0, g.Key, byte(lo), byte(g.Rate)}, Game: g}
	}
	t := byte(2)
	if g.Mouse {
		t = 1
	}
	d := append([]byte{t, g.Key}, le16(g.Rate)...)
	return KeyAction{Type: FunGame, Data: append(d, le16(g.Count)...), Game: g}
}

func ShortcutKey(p Protocol, name string) (KeyAction, error) {
	v, err := lookup(ShortcutKeys(p), "shortcut", name)
	if err != nil {
		return KeyAction{}, err
	}
	n := 3
	if is4KFamily(p) {
		n = 4
	}
	return KeyAction{Type: FunShortcut, Data: be(v, n), Name: name, Value: v}, nil
}

func ProfileKey(p Protocol, n int) (KeyAction, error) {
	switch p {
	case Proto1K:
		return KeyAction{}, ErrUnsupported
	case ProtoNordic:
		return KeyAction{Type: FunProfile, Data: []byte{8, 0, 4, byte(n)}, Profile: n}, nil
	}
	return KeyAction{Type: FunProfile, Data: []byte{byte(n)}, Profile: n}, nil
}

func LightKey(p Protocol, name string) (KeyAction, error) {
	v, err := lookup(LightKeys(p), "light", name)
	if err != nil {
		return KeyAction{}, err
	}
	if is4KFamily(p) {
		return KeyAction{Type: FunLight, Data: be(v, 4), Name: name, Value: v}, nil
	}
	return KeyAction{Type: FunLight, Data: []byte{byte(v)}, Name: name, Value: v}, nil
}

func DisableKey(p Protocol) KeyAction {
	if is4KFamily(p) {
		return KeyAction{Type: FunDisable, Data: []byte{0, 0, 0, 0}}
	}
	return KeyAction{Type: FunDisable}
}

func RemoveKey() KeyAction { return KeyAction{Type: FunRemove} }

func FnKey() KeyAction { return KeyAction{Type: FunFn} }

func CursorScrollKey() KeyAction {
	return KeyAction{Type: FunCustom, Data: []byte{CustomCursorScroll, 15, 10, 10}, Custom: CustomCursorScroll}
}

func CursorKey(dir, mods, key byte) KeyAction {
	return KeyAction{Type: FunCustom, Data: []byte{CustomCursorKey, dir, 7, mods, key}, Custom: CustomCursorKey, Dir: dir, Mods: mods, Keys: []byte{key}}
}

func IRHEModeKey(target, action byte) KeyAction {
	return KeyAction{Type: FunCustom, Data: []byte{CustomIRHEMode, target, action}, Custom: CustomIRHEMode, Target: target, Action: action}
}

func Decode8KKey(p Protocol, funType byte, d []byte) KeyAction {
	k := KeyAction{Type: FunType(funType), Data: trimData(d)}
	at := func(i int) byte {
		if i < len(d) {
			return d[i]
		}
		return 0
	}
	switch k.Type {
	case FunMouse:
		k.Value = beNum([]byte{at(0), at(1), at(2)})
		k.Name = table(BasicKeys(p)).name(k.Value)
	case FunKeyboard:
		k.Mods = at(0)
		for _, c := range []byte{at(1), at(2)} {
			if c != 0 {
				k.Keys = append(k.Keys, c)
			}
		}
	case FunMedia:
		k.Value = uint32(at(1))<<8 | uint32(at(0))
		k.Name = media8K.name(k.Value)
	case FunDPI, FunPollingRate:
		k.Value = uint32(at(0))
		k.Name = loop8K.name(k.Value)
	case FunLight:
		k.Value = uint32(at(0))
		k.Name = light8K.name(k.Value)
	case FunGame:
		k.Game = Game{Mouse: at(0) == 1, Key: at(1), Rate: int(at(3))<<8 | int(at(2)), Count: int(at(5))<<8 | int(at(4))}
	case FunShortcut:
		k.Value = beNum([]byte{at(0), at(1), at(2)})
		k.Name = shortcut8K.name(k.Value)
	case FunProfile:
		k.Profile = int(at(0))
	case FunMacro:
		k.Macro = int(at(0))
	case FunCustom:
		k.Custom = at(0)
		switch k.Custom {
		case CustomIRHEMode:
			k.Target, k.Action = at(1), at(2)
		case CustomCursorKey:
			k.Dir, k.Mods, k.Keys = at(1), at(3), []byte{at(4)}
		}
	}
	return k
}

func trimData(d []byte) []byte {
	n := len(d)
	for n > 0 && d[n-1] == 0 {
		n--
	}
	return append([]byte(nil), d[:n]...)
}

func Decode4KKey(p Protocol, q [4]byte) KeyAction {
	v := beNum(q[:])
	k := KeyAction{Data: append([]byte(nil), q[:]...), Value: v}
	switch {
	case q[0] == 9:
		k.Type, k.Macro = FunMacro, int(q[2])
		return k
	case v == 0:
		k.Type = FunDisable
		return k
	}
	if n := basic4K.name(v); n != "" {
		k.Type, k.Name = FunMouse, n
		return k
	}
	if n := dpiLoop4K.name(v); n != "" {
		k.Type, k.Name = FunDPI, n
		return k
	}
	if p == ProtoNordic {
		if n := rateLoop4K.name(v); n != "" {
			k.Type, k.Name = FunPollingRate, n
			return k
		}
	}
	if n := media4K.name(v); n != "" {
		k.Type, k.Name = FunMedia, n
		return k
	}
	if n := light4K.name(v); n != "" {
		k.Type, k.Name = FunLight, n
		return k
	}
	if p == ProtoNordic {
		if n := profile4K.name(v); n != "" {
			k.Type, k.Name, k.Profile = FunProfile, n, int(q[3])
			return k
		}
	}
	if n := shortcut4K.name(v); n != "" {
		k.Type, k.Name = FunShortcut, n
		return k
	}
	if q[0] == 0 {
		k.Type, k.Mods = FunKeyboard, q[1]
		if q[2] != 0 {
			k.Keys = []byte{q[2]}
		}
		return k
	}
	switch {
	case q[0] >= 16 && q[0] <= 31:
		k.Type, k.Game = FunGame, Game{Mouse: true, Key: q[1], Count: int(q[2]), Rate: int(q[3])}
	case q[0] >= 32 && q[0] <= 47:
		k.Type, k.Game = FunGame, Game{Key: q[1], Count: int(q[2]), Rate: int(q[3])}
	case q[0] >= 48 && q[0] <= 63:
		hi := int(q[0]) - 48
		k.Type, k.Game = FunGame, Game{Key: q[1], Count: 255*hi + int(q[2]) + hi, Rate: int(q[3])}
	default:
		k.Type = FunRemove
	}
	return k
}
