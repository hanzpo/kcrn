package mouse

import (
	"bytes"
	"reflect"
	"testing"
)

func eq(t *testing.T, name string, got, want any) {
	t.Helper()
	if !reflect.DeepEqual(got, want) {
		t.Errorf("%s: got %v, want %v", name, got, want)
	}
}

func eqBytes(t *testing.T, name string, got, want []byte) {
	t.Helper()
	if !bytes.Equal(got, want) {
		t.Errorf("%s:\n got % x\nwant % x", name, got, want)
	}
}

func TestParseBase8KRealM6(t *testing.T) {
	b := ParseBase8K(RealM6Base)
	eq(t, "version", b.Version, 4)
	eq(t, "vid", b.VID, uint16(0x3434))
	eq(t, "pid", b.PID, uint16(0xD060))
	eq(t, "fw", b.Firmware, "1.0.2")
	eq(t, "workMode", b.WorkMode, 1)
	eq(t, "bridge", b.BridgeSupport, 0)
	eq(t, "bridgeConfig", b.IsBridgeConfig(), false)
}

func TestParseConfig8KRealM6(t *testing.T) {
	info := ParseConfig8K(RealM6Config, ParseBase8K(RealM6Base), false)
	eq(t, "profile", info.Profile, 0)
	eq(t, "dpi values", info.DPI.Values, []int{400, 800, 1600, 3200, 5000})
	eq(t, "dpi level", info.DPI.Level, [3]int{2, 2, 2})
	eq(t, "dpi count", info.DPI.Count, 5)
	eq(t, "dpi step", info.DPI.Step, 50)
	eq(t, "rate level", info.Rate.Level, [3]int{2, 2, 0})
	eq(t, "rate table", info.Rate.Table, []int{0, 1, 2, 0, 0, 0})
	eq(t, "rate count", info.Rate.Count, 3)
	eq(t, "rate hz receiver", info.Rate.Hz(1), 1000)
	eq(t, "sensor", info.Sensor, Sensor{LOD: 1, Ripple: true, MotionSync: true})
	eq(t, "debounce", info.Debounce, 4)
	eq(t, "sleep", info.Sleep, 10)
	eq(t, "power", info.Power, Power{Value: 37})
	eq(t, "profiles", info.ProfileCount, 5)
	eq(t, "debounce table", info.DebounceTable, []int{4, 4, 20, 4, 4, 4, 4, 4, 4, 4})
	f := info.Features
	eq(t, "features", [5]bool{f.Scroll, f.Debounce, f.PollingGears, f.Profile, f.DPISeparate}, [5]bool{true, true, true, true, false})
}

func TestParseConfig8KDemo(t *testing.T) {
	info := ParseConfig8K(DemoM6Config, ParseBase8K(DemoM6Base), false)
	eq(t, "fw", info.Firmware, "1.0.1")
	eq(t, "pid", info.PID, uint16(0xD049))
	eq(t, "power", info.Power, Power{Value: 100, State: 1})
	eq(t, "rate table", info.Rate.Table, []int{0, 1, 2, 3, 4, 5})
	eq(t, "rate count", info.Rate.Count, 6)
	eq(t, "dpi sep", info.Features.DPISeparate, true)
	eq(t, "rate sep", info.Features.RateSeparate, true)
	eq(t, "pair", info.Features.PairKey, true)
	eq(t, "angle", info.Features.Angle, true)
	eq(t, "fps20k", info.Features.FPS20K, true)
}

func TestParseDPIXYDemo(t *testing.T) {
	d := ParseDPIXY(DemoM6DPIXY, false)
	eq(t, "level", d.Level, [3]int{2, 2, 2})
	eq(t, "levelY", d.LevelY, [3]int{2, 2, 2})
	eq(t, "count", d.Count, 5)
	eq(t, "x", d.Values, []int{400, 800, 1600, 3200, 5000})
	eq(t, "y", d.ValuesY, []int{400, 800, 1600, 3200, 5000})
	eq(t, "enable", d.Enable, []int{1, 1, 1, 1, 1, 1, 1, 1})
	enc := EncodeDPIXY(d, false)
	eqBytes(t, "round trip", enc[1:45], DemoM6DPIXY[1:45])
}

func TestDPIXYv6(t *testing.T) {
	d := DPI{Level: [3]int{1, 1, 1}, Count: 6, Values: []int{100, 200, 300, 400, 500, 600}, Enable: []int{1, 0, 1, 1, 1, 1}}
	enc := EncodeDPIXY(d, true)
	eqBytes(t, "head", enc[:5], []byte{0x48, 1, 1, 1, 6})
	eq(t, "mask", enc[37], byte(0x3D))
	got := ParseDPIXY(append([]byte{0x49}, enc[1:]...), true)
	eq(t, "values", got.Values, d.Values)
	eq(t, "enable", got.Enable[:6], d.Enable)
}

func TestRateSeparateDemo(t *testing.T) {
	l := ParseRateSeparate(DemoM6Rates)
	eq(t, "len", len(l), 2)
	eq(t, "wired", l[0], PollRate{Level: [3]int{2, 0, 0}, Count: 6, Table: []int{0, 1, 2, 3, 4, 5}})
	eqBytes(t, "encode", EncodeRateSeparate(l)[:17], append([]byte{0x4A}, DemoM6Rates[1:17]...))
}

func TestEncode8K(t *testing.T) {
	info := ParseConfig8K(RealM6Config, ParseBase8K(RealM6Base), false)
	eqBytes(t, "dpi", EncodeDPI8K(info.DPI), short(0x40, 2, 2, 2, 0x90, 0x01, 0x20, 0x03, 0x40, 0x06, 0x80, 0x0c, 0x88, 0x13, 5))
	eqBytes(t, "rate", EncodeRate8K(info.Rate), short(0x41, 2, 2, 0, 1, 2, 0, 0, 0, 3))
	eqBytes(t, "sensor M6", EncodeSensor8K(info.Sensor, false), short(0x42, 1, 1, 2, 1, 0, 1, 0, 1, 0, 0, 0))
	eqBytes(t, "sensor kc_lite", EncodeSensor8K(Sensor{ScrollReverse: true, FPS20K: true}, true), long(0x42, 1, 2, 2, 2, 0, 2, 0, 2))
	eqBytes(t, "angle", EncodeAngle8K(true, -5, true), short(0x42, 0, 0, 0, 0, 0, 0, 0, 0, 2, 0xFB, 0xFF))
	eqBytes(t, "reset all", EncodeReset8K(Reset{All: true}, false), []byte{0x0F, 0xFF})
	eqBytes(t, "reset profile", EncodeReset8K(Reset{PerProfile: true, ProfileSlot: 2, DPI: true, Sensor: true, Debounce: true}, false), []byte{0x0F, 0, 2, 0x0A, 0x01})
	eqBytes(t, "reset kc_lite", EncodeReset8K(Reset{Key: true, ReportRate: true}, true), []byte{0x0F, 0x01})
	eqBytes(t, "key", EncodeKey8K(3, false, KeyboardKey(Proto8K, ModCtrl, 0x06))[:7], []byte{0x52, 3, 0, 2, 1, 6, 0})
	eqBytes(t, "fn key", EncodeKey8K(1, true, MacroAssign(2))[:5], []byte{0x56, 1, 0, 4, 2})
}

func TestParseBonds(t *testing.T) {
	b := ParseBonds(RealM6Bonds)
	eq(t, "slots", b.Slots, []Slot{{VID: 0x3434, PID: 0xD060, State: 1}})
	s, ok := b.Current()
	eq(t, "current", ok, true)
	eq(t, "vpid", s.VPID(), uint32(0x3434D060))
}

func TestFirmwareString(t *testing.T) {
	eq(t, "demo", asciiField(DemoM6FW), "1.0.1")
	real := pad([]byte{0x04, 0x06, '1', '.', '0', '.', '2'}, 63)
	eq(t, "real", asciiField(real), "1.0.2")
}

func TestPackedKeys(t *testing.T) {
	r := pad([]byte{0x61, 3, 0x00, 1, 0x22, 2, 9, 0x03, 7}, 63)
	eq(t, "indexes", ParsePackedKeys(r), []int{0, 2, 3})
}

func TestKeyActions8K(t *testing.T) {
	cases := []struct {
		name string
		a    KeyAction
		data []byte
	}{
		{"forward 8k", must(BasicKey(Proto8K, "forward")), []byte{0x10, 0, 0}},
		{"forward 1k", must(BasicKey(Proto1K, "forward")), []byte{0x08, 0, 0}},
		{"left sustain", must(BasicKey(Proto8K, "leftScrollSustain")), []byte{0x40, 0x00, 0xFF}},
		{"volume up", must(MediaKey(Proto8K, "volumeUp")), []byte{233, 0}},
		{"player", must(MediaKey(Proto8K, "player")), []byte{0x83, 0x01}},
		{"dpi next", must(DPIKey(Proto8K, "next")), []byte{2, 0}},
		{"dpi next 1k", must(DPIKey(Proto1K, "next")), []byte{2}},
		{"rate prev", must(RateKey(Proto8K, "prev")), []byte{3, 0}},
		{"copy", must(ShortcutKey(Proto8K, "copy")), []byte{0x07, 0x01, 0x06}},
		{"light", must(LightKey(Proto8K, "colorSwitch")), []byte{3}},
		{"profile", must(ProfileKey(Proto8K, 2)), []byte{2}},
		{"game", GameKey(Proto8K, Game{Mouse: true, Key: GameMouseLeft, Rate: 300, Count: 10}), []byte{1, 1, 0x2C, 0x01, 10, 0}},
		{"cursor scroll", CursorScrollKey(), []byte{1, 15, 10, 10}},
		{"cursor key", CursorKey(DirUp, ModShift, 4), []byte{2, 1, 7, 2, 4}},
		{"ir he", IRHEModeKey(IRTargetAll, IRActHE), []byte{3, 204, 2}},
	}
	for _, c := range cases {
		eqBytes(t, c.name, c.a.Data, c.data)
		back := Decode8KKey(Proto8K, byte(c.a.Type), pad(c.a.Data, 10))
		eq(t, c.name+" type", back.Type, c.a.Type)
	}
	k := Decode8KKey(Proto8K, 7, []byte{8, 25})
	eq(t, "demo game key", k.Game, Game{Key: 25, Rate: 0, Count: 0})
	k = Decode8KKey(Proto8K, 1, []byte{0x10, 0, 0})
	eq(t, "name", k.Name, "forward")
	k = Decode8KKey(Proto1K, 1, []byte{0x10, 0, 0})
	eq(t, "1k name", k.Name, "backward")
}

func must(a KeyAction, err error) KeyAction {
	if err != nil {
		panic(err)
	}
	return a
}

func TestKeyActions4K(t *testing.T) {
	cases := []struct {
		p    Protocol
		a    KeyAction
		want FunType
		data []byte
	}{
		{Proto4K, must(BasicKey(Proto4K, "left")), FunMouse, []byte{1, 0, 0xF0, 0}},
		{Proto4K, must(MediaKey(Proto4K, "mute")), FunMedia, []byte{3, 0, 0xE2, 0}},
		{Proto4K, must(DPIKey(Proto4K, "loop")), FunDPI, []byte{7, 0, 0x03, 0}},
		{ProtoNordic, must(RateKey(ProtoNordic, "next")), FunPollingRate, []byte{5, 0, 1, 0}},
		{ProtoNordic, must(ProfileKey(ProtoNordic, 3)), FunProfile, []byte{8, 0, 4, 3}},
		{Proto4K, KeyboardKey(Proto4K, ModAlt, 0x2B), FunKeyboard, []byte{0, 4, 0x2B, 0}},
		{Proto4K, DisableKey(Proto4K), FunDisable, []byte{0, 0, 0, 0}},
		{Proto4K, GameKey(Proto4K, Game{Mouse: true, Key: 1, Count: 20, Rate: 5}), FunGame, []byte{16, 1, 20, 5}},
		{Proto4K, GameKey(Proto4K, Game{Key: 4, Count: 300, Rate: 5}), FunGame, []byte{49, 4, 44, 5}},
	}
	for _, c := range cases {
		eqBytes(t, c.want.String(), c.a.Data, c.data)
		var q [4]byte
		copy(q[:], c.a.Data)
		eq(t, c.want.String()+" decode", Decode4KKey(c.p, q).Type, c.want)
	}
	eq(t, "game count", Decode4KKey(Proto4K, [4]byte{49, 4, 44, 5}).Game.Count, 300)
	eq(t, "macro", Decode4KKey(Proto4K, [4]byte{9, 1, 2, 0}).Macro, 2)
	eqBytes(t, "set frame", Encode4KKey(2, must(BasicKey(Proto4K, "right")))[:9], []byte{3, 0, 0x85, 4, 2, 1, 0, 0xF1, 0})
	eqBytes(t, "macro bind", Encode4KKey(1, MacroAssign(1))[:9], []byte{3, 0, 0x88, 4, 1, 9, 1, 1, 0})
}

func TestSerializeMacro(t *testing.T) {
	acts := []MacroAction{
		{Kind: MacroKey, Press: true, Code: 224},
		{Kind: MacroKey, Press: true, Code: 4},
		{Kind: MacroDelay, Delay: 300},
		{Kind: MacroKey, Code: 4},
		{Kind: MacroMouse, Press: true, Button: "forward"},
		{Kind: MacroScroll, Up: true},
	}
	got, err := SerializeMacro(acts)
	if err != nil {
		t.Fatal(err)
	}
	want := []byte{0, 0x82, 1, 0, 0, 0x81, 4, 0, 0, 15, 0x2C, 0x01, 0, 1, 4, 0, 0, 0x88, 8, 0, 0, 0x85, 1, 0}
	eqBytes(t, "8k", got, want)
	eq(t, "parse", ParseMacroActions(got), []MacroAction{
		{Kind: MacroKey, Press: true, Code: 224},
		{Kind: MacroKey, Press: true, Code: 4},
		{Kind: MacroDelay, Delay: 300},
		{Kind: MacroKey, Code: 4},
		{Kind: MacroMouse, Press: true, Button: "forward"},
		{Kind: MacroScroll, Press: true, Up: true},
	})
	got4, err := SerializeMacro4K(acts, false)
	if err != nil {
		t.Fatal(err)
	}
	eqBytes(t, "4k", got4, []byte{1, 224, 10, 0, 1, 4, 0x2C, 1, 129, 4, 10, 0, 4, 8, 10, 0, 5, 1, 10, 0})
	gotN, _ := SerializeMacro4K(acts[4:5], true)
	eqBytes(t, "nordic forward", gotN, []byte{4, 16, 10, 0})
}

func TestEncodeMacro8K(t *testing.T) {
	m := Macro{Index: 1, LoopMode: LoopRelease, LoopNum: 2, Delay: 5, Actions: []MacroAction{{Kind: MacroKey, Press: true, Code: 4}, {Kind: MacroKey, Code: 4}}}
	frames, chunked, err := encodeMacro8K(m)
	if err != nil || chunked || len(frames) != 1 {
		t.Fatalf("frames %d chunked %v err %v", len(frames), chunked, err)
	}
	eqBytes(t, "short", frames[0][:19], []byte{0x54, 1, 0, 14, 0, 1, 0x02, 0x20, 5, 0, 2, 0, 0x81, 4, 0, 0, 1, 4, 0})
	var long []MacroAction
	for i := 0; i < 20; i++ {
		long = append(long, MacroAction{Kind: MacroKey, Press: i%2 == 0, Code: 5})
	}
	frames, chunked, _ = encodeMacro8K(Macro{Index: 2, Actions: long})
	eq(t, "chunked", chunked, true)
	eq(t, "frames", len(frames), 2)
	eqBytes(t, "chunk0 head", frames[0][:5], []byte{0x71, 1, 59, 0x54, 2})
	eqBytes(t, "chunk1 head", frames[1][:3], []byte{0x71, 4, 91 - 59})
}

func TestEncodeMacro1KAndLite(t *testing.T) {
	var acts []MacroAction
	for i := 0; i < 16; i++ {
		acts = append(acts, MacroAction{Kind: MacroKey, Press: i%2 == 0, Code: 6})
	}
	frames, _ := encodeMacro1K(Macro{Index: 3, Actions: acts})
	eq(t, "1k frames", len(frames), 2)
	eqBytes(t, "1k first", frames[0][:12], []byte{0x55, 3, 1, 0, 0, 58, 1, 0, 0, 0, 0, 16})
	eqBytes(t, "1k second", frames[1][:7], []byte{0x55, 3, 0, 58, 0, 12, 0})
	lite, _ := encodeMacroKCLite(Macro{Index: 0, Actions: acts})
	eq(t, "lite frames", len(lite), 2)
	eq(t, "lite flags", []byte{lite[0][2], lite[1][2]}, []byte{64, 128})
}

func TestChecksum4K(t *testing.T) {
	f := DetectFrame()
	eq(t, "detect", f[63], byte(0x1E))
	eq(t, "detect reply nordic", DetectReply(pad([]byte{1, 0, 0x81, 1, 0, 0, 52, 52}, 64)), ProtoNordic)
	eq(t, "detect reply 4k", DetectReply(pad([]byte{1, 0, 0x81, 1}, 64)), Proto4K)
	r := frame4K(pkt4K(4, 0, 0x81, 1), WorkModeReceiver)
	eq(t, "receiver bit", r[0], byte(0x44))
	eq(t, "checksum", r[63], byte(0xDB))
}

func TestParseHE(t *testing.T) {
	hs := []HE{{Index: 0, DeadBand: [2]int{1, 2}, PercentPoint: [2]int{3, 4}, ScalePoint: [2]int{500, 600}, PercentValue: 50, ScaleValue: 700, TriggerMode: 2, RT: 1, RTValue: [2]int{10, 20}}}
	enc := EncodeHE(hs)
	eqBytes(t, "encode", enc[:19], []byte{0x55, 1, 0, 1, 2, 3, 4, 0xF4, 1, 0x58, 2, 50, 0xBC, 2, 0x12, 10, 0, 20, 0})
	r := append([]byte{0x65}, enc[1:]...)
	r[19], r[20], r[21], r[22], r[23] = 1, 0x10, 0, 0x20, 0
	got := ParseHE(r)
	hs[0].ADCFlag, hs[0].ADC = 1, [2]int{16, 32}
	eq(t, "parse", got, hs)
}

func TestDynamicDPI(t *testing.T) {
	d := DynamicDPI{Profile: 1, Enabled: true, Mode: 2, Points: []DynamicDPIPoint{{Speed: 100, Gain: 5}, {Speed: 300, Gain: 9}}}
	enc := EncodeDynamicDPI(d)
	eqBytes(t, "encode", enc[:14], []byte{0x4E, 1, 1, 2, 0, 2, 100, 0, 5, 0, 0x2C, 1, 9, 0})
	eq(t, "parse", ParseDynamicDPI(append([]byte{0x4F}, enc[1:]...)), d)
}

func TestDecodeEvent(t *testing.T) {
	ev, ok := DecodeEvent(Proto8K, pad([]byte{0xE2, 1, 1, 0, 80, 2, 1, 5}, 20))
	eq(t, "ok", ok, true)
	eq(t, "base", [6]int{int(ev.Kind), ev.WorkMode, ev.Connect, ev.Power.Value, ev.DPILevel, ev.DPICount}, [6]int{int(EventBase), 1, 1, 80, 2, 5})
	ev, _ = DecodeEvent(Proto8K, pad([]byte{0xE1, 3, 0, 2, 4, 1, 2, 3}, 20))
	eq(t, "light", ev.Light, Light{Mode: 3, Speed: 2, Brightness: 4, RGB: [3]byte{1, 2, 3}})
	ev, _ = DecodeEvent(Proto8K, pad([]byte{0xAA, 1, 0xE8, 3}, 20))
	eq(t, "speed", ev.Speed, 100.0)
	ev, _ = DecodeEvent(Proto8K, pad([]byte{0xE3, 3, 1, 2}, 20))
	eq(t, "he", [2]int{ev.Button, ev.Trigger}, [2]int{1, 2})
	ev, _ = DecodeEvent(Proto4K, pad([]byte{0x41, 0, 0x8C, 1, 0, 1, 60, 0, 2, 3}, 64))
	eq(t, "4k", [4]int{int(ev.Kind), ev.Power.Value, ev.DPILevel, ev.RateLevel}, [4]int{int(EventBase), 60, 2, 2})
	ev, _ = DecodeEvent(ProtoKCLite, pad([]byte{0xE5, 2}, 20))
	eq(t, "lite profile", [2]int{int(ev.Kind), ev.Profile}, [2]int{int(EventProfile), 2})
	_, ok = DecodeEvent(Proto1K, pad([]byte{0xE5, 2}, 20))
	eq(t, "1k no profile", ok, false)
}

func TestSortDPI(t *testing.T) {
	d := SortDPI(DPI{Level: [3]int{0, 0, 0}, Values: []int{1600, 400, 800}})
	eq(t, "values", d.Values, []int{400, 800, 1600})
	eq(t, "level", d.Level, [3]int{2, 2, 2})
}

func TestNordicCodec(t *testing.T) {
	_, s := NewEmu4K(true)
	sensor, dpi := ParseSensorNordic(s.Sensor)
	eq(t, "sensor", sensor, Sensor{AngleSnap: true, MotionSync: true, LOD: 1})
	eq(t, "dpi", dpi.Values, []int{400, 800, 1600, 3200, 6400})
	eq(t, "count", dpi.Count, 5)
	enc := EncodeSensorNordic(sensor, dpi)
	eqBytes(t, "sensor round trip", enc[4:63], s.Sensor[4:63])
	sys := ParseSystemNordic(s.System)
	eq(t, "sleep", sys.Sleep, 600)
	eq(t, "rate", sys.Rate, [2]int{2, 2})
	eq(t, "list", sys.RateList()[0], PollRate{Level: [3]int{2, 2, 2}, Count: 6, Table: []int{0, 1, 2, 3, 4, 5}})
	encSys := EncodeSystemNordic(sys, true)
	eq(t, "header", encSys[2], byte(0xA0))
	eqBytes(t, "system round trip", encSys[4:36], s.System[4:36])
}

func TestTopPages(t *testing.T) {
	desc := []byte{
		0x06, 0x8C, 0x00, 0x09, 0x01, 0xA1, 0x01, 0x85, 0xB1, 0x09, 0x02, 0xA1, 0x00, 0xC0, 0xC0,
		0x06, 0xC1, 0xFF, 0x09, 0x01, 0xA1, 0x01, 0x85, 0xB5, 0xC0,
		0x05, 0x01, 0x09, 0x05, 0xA1, 0x01, 0xC0,
	}
	eq(t, "pages", TopPages(desc), []uint16{0x8C, 0xFFC1, 0x01})
}

func TestKeyDebounceFrames(t *testing.T) {
	e, s := NewEmu8K()
	m := open(t, e, Proto8K, 1)
	ok(t, m.SetKeyDebounce(2, 20))
	ok(t, m.SetDebounce(4))
	log := e.Log()
	eqBytes(t, "per key", log[0][:6], []byte{0xB5, 0x43, 20, 17, 2, 20})
	eqBytes(t, "global", log[1][:3], []byte{0xB5, 0x43, 4})
	eq(t, "global value", s.Config[17], byte(4))
}
