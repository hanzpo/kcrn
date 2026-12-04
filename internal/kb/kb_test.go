package kb

import (
	"image"
	"image/color"
	"testing"

	"github.com/hanzpo/kcrn/internal/emu"
	"github.com/hanzpo/kcrn/internal/hidio"
)

func newTest(t *testing.T) (*Client, *emu.Keyboard) {
	t.Helper()
	k := emu.NewKeyboard(6, 16, 4)
	c := New(hidio.NewConn(k, 32))
	t.Cleanup(func() { c.Conn.Close() })
	if _, err := c.ProtocolVersion(); err != nil {
		t.Fatal(err)
	}
	return c, k
}

func TestKeymapRoundTrip(t *testing.T) {
	c, k := newTest(t)
	km, err := c.Keymap(4, 6, 16)
	if err != nil {
		t.Fatal(err)
	}
	if km[0][1][2] != k.Keymap[0][1][2] || km[3][5][15] != 1 {
		t.Fatalf("keymap mismatch %#x %#x", km[0][1][2], km[3][5][15])
	}
	if err := c.SetKeycode(2, 3, 4, 0x5221); err != nil {
		t.Fatal(err)
	}
	if v, _ := c.Keycode(2, 3, 4); v != 0x5221 {
		t.Fatalf("set keycode %#x", v)
	}
}

func TestKeychronBasics(t *testing.T) {
	c, _ := newTest(t)
	v, is, err := c.KeychronVersion()
	if err != nil || v != 4 || is != 2 {
		t.Fatalf("version %d %d %v", v, is, err)
	}
	f, err := c.Features(v, is)
	if err != nil {
		t.Fatal(err)
	}
	if !f.SnapClick || !f.Sleep || !f.PollRate || !f.KeychronRGB || !f.BootloaderJump || !f.Latch || f.PerformanceMode {
		t.Fatalf("features %+v", f)
	}
	fw, _ := c.FirmwareVersion()
	if ShortFirmware(fw) != "v2.0.0" {
		t.Fatalf("firmware %q", fw)
	}
	d, err := c.DFUInfo()
	if err != nil || d.Chip != "STM32F401" || d.Bootloader != 1 {
		t.Fatalf("dfu %+v %v", d, err)
	}
}

func TestOldFeatureBits(t *testing.T) {
	r := make([]byte, 32)
	r[2], r[3] = 0b1100_0001, 0b0000_1001
	f := ParseFeatures(r, 2, 2)
	if !f.DefaultLayer || !f.SnapClick || !f.KeychronRGB || f.Debounce || !f.BootloaderJump || f.PerformanceMode {
		t.Fatalf("%+v", f)
	}
}

func TestSettings(t *testing.T) {
	c, _ := newTest(t)
	s, err := c.Sleep()
	if err != nil || s.BacklightOff != 600 || s.Sleep != 7200 {
		t.Fatalf("sleep %+v %v", s, err)
	}
	if err := c.SetSleep(Sleep{BacklightOff: 30, Sleep: 120}); err != nil {
		t.Fatal(err)
	}
	if err := c.SetSleep(Sleep{BacklightOff: 1, Sleep: 120}); err == nil {
		t.Fatal("expected sleep validation error")
	}
	p, err := c.PollRate(3)
	if err != nil || !p.New || PollRateHz(p.USB) != 1000 {
		t.Fatalf("poll %+v %v", p, err)
	}
	d, err := c.Debounce()
	if err != nil || d.Type != 4 || d.TimeMS != 5 {
		t.Fatalf("debounce %+v %v", d, err)
	}
	if err := c.SetSnapClicks(0, []SnapPair{{Type: 2, Key1: 4, Key2: 7}}); err != nil {
		t.Fatal(err)
	}
	pairs, err := c.SnapClicks(20)
	if err != nil || pairs[0] != (SnapPair{2, 4, 7}) {
		t.Fatalf("snap %+v %v", pairs, err)
	}
	if err := c.SetLatch(LatchKey{Layer: 0, Row: 1, Col: 2, Type: LatchTurbo, Repeat: 3}); err != nil {
		t.Fatal(err)
	}
	ls, err := c.Latches(1)
	if err != nil || ls[0] != (LatchKey{0, 1, 2, LatchTurbo, 3}) {
		t.Fatalf("latch %+v %v", ls, err)
	}
}

func TestRGB(t *testing.T) {
	c, _ := newTest(t)
	colors := []HSV{{1, 2, 3}, {4, 5, 6}, {7, 8, 9}, {10, 11, 12}, {13, 14, 15}, {16, 17, 18}, {19, 20, 21}, {22, 23, 24}, {25, 26, 27}, {28, 29, 30}}
	if err := c.SetPerKeyColors(5, colors); err != nil {
		t.Fatal(err)
	}
	got, err := c.PerKeyColors(20)
	if err != nil || got[5] != colors[0] || got[14] != colors[9] {
		t.Fatalf("per key %v %v", got[5:15], err)
	}
	effects := []MixedEffect{{Effect: 2, Hue: 10, Sat: 20, Speed: 30, Duration: 5000}, {Effect: 5, Hue: 1, Sat: 9, Speed: 2, Duration: 70000}}
	if err := c.SetMixedEffects(1, 0, effects); err != nil {
		t.Fatal(err)
	}
	me, err := c.MixedEffects(1, 2)
	if err != nil || me[0] != effects[0] || me[1].Sat != 255 || me[1].Duration != 70000 {
		t.Fatalf("mixed %+v %v", me, err)
	}
}

func TestMacros(t *testing.T) {
	c, _ := newTest(t)
	m := Macro{{Kind: MacroText, Text: "hi"}, {Kind: MacroTap, Keycode: 0x28}, {Kind: MacroDelay, Delay: 250}, {Kind: MacroDown, Keycode: 0xE1}}
	buf := EncodeMacros([]Macro{m, nil, {{Kind: MacroText, Text: "x"}}}, 12)
	if err := c.SetMacroBuffer(buf, 1024); err != nil {
		t.Fatal(err)
	}
	raw, err := c.MacroBuffer(1024)
	if err != nil {
		t.Fatal(err)
	}
	parts := SplitMacros(raw, 16)
	back := DecodeMacro(parts[0], 12)
	if len(back) != 4 || back[2].Delay != 250 || back[1].Keycode != 0x28 || string(parts[2]) != "x" {
		t.Fatalf("macro %+v", back)
	}
	text := FormatMacro(back, func(k uint8) string { return map[uint8]string{0x28: "KC_ENT", 0xE1: "KC_LSFT"}[k] })
	if text != "hi{KC_ENT}{250}{+KC_LSFT}" {
		t.Fatalf("format %q", text)
	}
	parsed, err := ParseMacro(text, func(s string) (uint8, error) { return map[string]uint8{"KC_ENT": 0x28, "KC_LSFT": 0xE1}[s], nil })
	if err != nil || len(parsed) != 4 {
		t.Fatalf("parse %+v %v", parsed, err)
	}
}

func TestHE(t *testing.T) {
	for _, ver := range []byte{4, 5} {
		c, k := newTest(t)
		k.EnableHE(ver)
		info, err := c.HEInfo()
		if err != nil || info.Version != int(ver) {
			t.Fatalf("he info %+v %v", info, err)
		}
		p, err := c.Profiles()
		if err != nil || p.Total != 3 {
			t.Fatalf("profiles %+v %v", p, err)
		}
		if err := c.SetTravel(int(ver), 0, KeyTravel{Mode: TravelRapid, Actuation: 15, RTPress: 3, RTRelease: 4}, [][2]int{{1, 2}, {5, 15}}, 6); err != nil {
			t.Fatal(err)
		}
		if err := c.SetAdvance(int(ver), 0, Advance{Mode: AdvDKS, Row: 2, Col: 3, Param: 7}); err != nil {
			t.Fatal(err)
		}
		prof, err := c.ReadProfile(int(ver), p, 0, 6, 16)
		if err != nil {
			t.Fatal(err)
		}
		wantAct := 20
		if ver >= 5 {
			wantAct = 200
		}
		if prof.Global.Actuation != wantAct {
			t.Fatalf("v%d global %+v", ver, prof.Global)
		}
		kt := prof.Keys[1][2]
		if kt.Mode != TravelRapid || kt.Actuation != 15 || kt.RTPress != 3 || kt.RTRelease != 4 || prof.Keys[5][15].Actuation != 15 {
			t.Fatalf("v%d key %+v", ver, kt)
		}
		if prof.Keys[2][3].AdvMode != AdvReadDKS || prof.Keys[2][3].AdvIndex != 7 {
			t.Fatalf("v%d adv %+v", ver, prof.Keys[2][3])
		}
		if prof.Name != "Profile 1" {
			t.Fatalf("v%d name %q", ver, prof.Name)
		}
	}
}

func TestDKSDecode(t *testing.T) {
	buf := make([]byte, 4+1*1*4+20*19+60)
	buf[6] = 3 << 4
	v := uint32(5) | 30<<6 | 12<<12 | 25<<18
	d := buf[8:]
	d[0], d[1], d[2] = byte(v), byte(v>>8), byte(v>>16)
	d[3], d[4] = 0x04, 0x00
	d[11], d[12] = 0x21, 0x43
	p, err := DecodeProfile(buf, 4, 1, 1)
	if err != nil || len(p.DKS) != 1 {
		t.Fatalf("%v %+v", err, p)
	}
	x := p.DKS[0]
	if x.ShallowAct != 5 || x.ShallowDeact != 30 || x.DeepAct != 12 || x.DeepDeact != 25 || x.Keycodes[0] != 4 || x.Actions[0] != [4]int{1, 3, 4, 2} {
		t.Fatalf("%+v", x)
	}
}

func TestKeymapFile(t *testing.T) {
	f, err := NewKeymapFile(875823889, [][]KeymapEntry{{{Col: 0, Row: 0, Val: 41}}}, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	if f.MD5 != "0f7f1e1b4fa4e1b2bd9ff58c0ac1a26c" && len(f.MD5) != 32 {
		t.Fatal(f.MD5)
	}
	data := []byte(`{"id":875823889,"keymap":[[{"col":0,"row":0,"val":41}]],"version":"1.0.0","MD5":"` + f.MD5 + `"}`)
	if _, err := ParseKeymapFile(data, 875823889); err != nil {
		t.Fatal(err)
	}
	if _, err := ParseKeymapFile(data, 1); err == nil {
		t.Fatal("expected id mismatch")
	}
}

func TestUnsupported(t *testing.T) {
	c, k := newTest(t)
	k.Unsupported[0xA0] = true
	if _, _, err := c.KeychronVersion(); err != hidio.ErrUnsupported {
		t.Fatalf("got %v", err)
	}
}

func TestScreen(t *testing.T) {
	k := emu.NewKeyboard(6, 16, 4)
	k.EnableScreen()
	c := New(hidio.NewConn(k, 64))
	t.Cleanup(func() { c.Conn.Close() })
	data := make([]byte, 300)
	for i := range data {
		data[i] = byte(i * 7)
	}
	if err := c.ScreenFormat(); err != nil {
		t.Fatal(err)
	}
	if err := c.ScreenSetCount(1); err != nil {
		t.Fatal(err)
	}
	if err := c.ScreenWriteFile("user1.bin", data, nil); err != nil {
		t.Fatal(err)
	}
	if got := k.Screen.Files["user1.bin"]; string(got) != string(data) || k.Screen.BadSums != 0 || k.Screen.Count != 1 {
		t.Fatalf("file %d bytes, bad sums %d", len(got), k.Screen.BadSums)
	}
	tm, err := c.ScreenTime()
	if err != nil || tm.Year() != 2026 || tm.Minute() != 4 {
		t.Fatalf("time %v %v", tm, err)
	}
	if err := c.SetScreenFontColor(255, 0, 0); err != nil {
		t.Fatal(err)
	}
	if err := c.SetScreenWallpaper(3); err != nil {
		t.Fatal(err)
	}
	c.ProtocolVersion()
	if k.Screen.Font != [2]byte{0xF8, 0} || k.Screen.Wallpaper != 3 {
		t.Fatalf("font %v wallpaper %d", k.Screen.Font, k.Screen.Wallpaper)
	}
}

func TestLVGL(t *testing.T) {
	img := image.NewRGBA(image.Rect(0, 0, 3, 2))
	img.Set(0, 0, color.RGBA{255, 255, 255, 255})
	img.Set(1, 0, color.RGBA{255, 0, 0, 255})
	b := LVGLImage(img)
	hdr := uint32(b[0]) | uint32(b[1])<<8 | uint32(b[2])<<16 | uint32(b[3])<<24
	if hdr&0x1F != 4 || hdr>>10&0x7FF != 3 || hdr>>21 != 2 || len(b) != 4+12 {
		t.Fatalf("header %x len %d", hdr, len(b))
	}
	if b[4] != 0xFF || b[5] != 0xFF || b[6] != 0xF8 || b[7] != 0 {
		t.Fatalf("pixels % x", b[4:8])
	}
}

func TestFirmwareFromRelease(t *testing.T) {
	for r, want := range map[uint16]string{0x0107: "v1.0.7", 0x0121: "v1.2.1", 0x1234: "v12.3.4", 0x0200: "v2.0.0"} {
		if got := FirmwareFromRelease(r); got != want {
			t.Errorf("%#04x: got %s, want %s", r, got, want)
		}
	}
}
