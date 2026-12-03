package tui

import (
	"fmt"
	"image"
	"image/color"
	"image/gif"
	"os"
	"path/filepath"

	"github.com/hanzpo/kcrn/internal/emu"
	"github.com/hanzpo/kcrn/internal/hidio"

	"github.com/hanzpo/kcrn/internal/definition"

	"github.com/hanzpo/kcrn/internal/device"
	"github.com/hanzpo/kcrn/internal/mouse"
	"regexp"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
)

var ansi = regexp.MustCompile("\x1b\\[[0-9;:]*[a-zA-Z]")

func plain(s string) string { return ansi.ReplaceAllString(s, "") }

func demoApp(t *testing.T, w, h int) *App {
	t.Helper()
	a := New(Options{Demo: true})
	a.Update(tea.WindowSizeMsg{Width: w, Height: h})
	msg := a.connectDemo()
	if cm := msg.(connectedMsg); cm.err != nil {
		t.Fatal(cm.err)
	}
	a.Update(msg)
	a.render()
	t.Cleanup(func() { a.conn.Close() })
	return a
}

func press(a *App, keys ...string) {
	for _, k := range keys {
		var m tea.KeyPressMsg
		switch k {
		case "enter":
			m = tea.KeyPressMsg{Code: tea.KeyEnter}
		case "esc":
			m = tea.KeyPressMsg{Code: tea.KeyEscape}
		case "tab":
			m = tea.KeyPressMsg{Code: tea.KeyTab}
		case "left":
			m = tea.KeyPressMsg{Code: tea.KeyLeft}
		case "right":
			m = tea.KeyPressMsg{Code: tea.KeyRight}
		case "up":
			m = tea.KeyPressMsg{Code: tea.KeyUp}
		case "down":
			m = tea.KeyPressMsg{Code: tea.KeyDown}
		case "backspace":
			m = tea.KeyPressMsg{Code: tea.KeyBackspace}
		default:
			r := []rune(k)[0]
			m = tea.KeyPressMsg{Code: r, Text: k}
		}
		a.Update(m)
		a.render()
	}
}

func dump(t *testing.T, a *App, name string) string {
	s := plain(a.render())
	if dir := os.Getenv("KCRN_SCREENS"); dir != "" {
		os.WriteFile(dir+"/"+name+".txt", []byte(s), 0o644)
	}
	return s
}

func TestKeymapPage(t *testing.T) {
	a := demoApp(t, 140, 45)
	s := dump(t, a, "keymap")
	if !strings.Contains(s, "Demo 75") || !strings.Contains(s, "Layer 0") {
		t.Fatal(s)
	}
	press(a, "enter")
	press(a, "z")
	s = dump(t, a, "picker")
	if !strings.Contains(s, "KC_Z") {
		t.Fatal(s)
	}
	press(a, "enter")
	if a.kb.Keymap[0][0][0] != 0x1D {
		t.Fatalf("got %#x", a.kb.Keymap[0][0][0])
	}
}

func TestLightingPage(t *testing.T) {
	a := demoApp(t, 140, 50)
	press(a, "tab")
	s := dump(t, a, "lighting")
	if !strings.Contains(s, "Brightness") || !strings.Contains(s, "Per-key colors") {
		t.Fatal(s)
	}
	press(a, "down", "right")
	if a.kb.Values["id_qmk_rgb_matrix_effect"] == 0 {
		t.Fatal("effect not changed")
	}
	press(a, "]", " ", "right", " ", "enter", "down", "right")
	dump(t, a, "perkey")
	if a.kb.PerKey[0].H == 0 || a.kb.PerKey[0] != a.kb.PerKey[1] {
		t.Fatalf("per key %v %v", a.kb.PerKey[0], a.kb.PerKey[1])
	}
	press(a, "esc", "]", "1")
	dump(t, a, "mixed")
	press(a, "]")
	dump(t, a, "indicators")
}

func TestMacrosPage(t *testing.T) {
	a := demoApp(t, 120, 40)
	press(a, "tab", "tab", "enter")
	for _, r := range "hi{KC_ENT}{250}" {
		press(a, string(r))
	}
	press(a, "enter")
	s := dump(t, a, "macros")
	if len(a.kb.Macros[0]) != 3 || !strings.Contains(s, "hi{KC_ENT}{250}") {
		t.Fatalf("%+v\n%s", a.kb.Macros[0], s)
	}
	press(a, "down", "r", "o", "k", "enter", "esc")
	if got := len(a.kb.Macros[1]); got != 2 {
		t.Fatalf("recorded %+v", a.kb.Macros[1])
	}
}

func TestSettingsPage(t *testing.T) {
	a := demoApp(t, 120, 50)
	for a.pages[a.cur].name() != "Settings" {
		press(a, "tab")
	}
	s := dump(t, a, "settings")
	if !strings.Contains(s, "Debounce mode") || !strings.Contains(s, "Sleep after") || !strings.Contains(s, "1000 Hz") {
		t.Fatal(s)
	}
	press(a, "down", "right")
	if a.kb.Debounce.TimeMS != 6 {
		t.Fatalf("debounce %+v", a.kb.Debounce)
	}
	dir := t.TempDir()
	sp := a.pages[a.cur].(*settingsPage)
	sp.path = dir + "/k.json"
	sp.export(a)
	a.kb.SetKey(0, 0, 0, 0x29)
	sp.load(a)
	if a.kb.Keymap[0][0][0] != 4 {
		t.Fatalf("import %#x, status %s", a.kb.Keymap[0][0][0], a.status)
	}
}

func TestHEPage(t *testing.T) {
	a := demoApp(t, 140, 60)
	for a.pages[a.cur].name() != "Hall effect" {
		press(a, "tab")
	}
	dump(t, a, "he")
	press(a, " ", "right", " ", "enter", "down", "right")
	p := a.kb.Profile
	if p.Keys[0][0].Mode != 2 || p.Keys[0][1].Mode != 2 || p.Keys[0][0].Actuation == 0 {
		t.Fatalf("travel %+v %+v", p.Keys[0][0], p.Keys[0][1])
	}
	s := dump(t, a, "he-act")
	if !strings.Contains(s, "RT") {
		t.Fatal(s)
	}
	press(a, "esc", "]", "enter", "up")
	for i := 0; i < 20 && a.pages[a.cur].(*hePage).f.current().label != "Save to selected key"; i++ {
		press(a, "down")
	}
	press(a, "enter")
	dump(t, a, "he-adv")
	if a.kb.Profile.Keys[0][1].AdvMode != 3 {
		t.Fatalf("adv %+v status %s", a.kb.Profile.Keys[0][1], a.status)
	}
	press(a, "esc", "]")
	dump(t, a, "he-socd")
}

func TestTestsAndKeySettings(t *testing.T) {
	a := demoApp(t, 140, 50)
	for a.pages[a.cur].name() != "Tests" {
		press(a, "tab")
	}
	press(a, "enter")
	tp := a.pages[a.cur].(*testsPage)
	if !tp.running {
		t.Fatal("not running")
	}
	a.Update(pollMsg{tp.gen})
	dump(t, a, "tests")
	press(a, "enter", "]", "]", "enter", "x", "y", "esc")
	if strings.Join(tp.events, ",") != "x,y" {
		t.Fatalf("events %v", tp.events)
	}
	for a.pages[a.cur].name() != "Key settings" {
		press(a, "tab")
	}
	press(a, "right", "enter", "right", "down", "down", "enter")
	dump(t, a, "keysettings")
	if len(a.kb.Latches) != 1 || a.kb.Latches[0].Type != 2 || a.kb.Latches[0].Col != 1 {
		t.Fatalf("latches %+v %s", a.kb.Latches, a.status)
	}
}

func TestMousePages(t *testing.T) {
	e, st := mouse.NewEmu8K()
	m, err := device.OpenMouse(e, mouse.Proto8K, 1, 0x3434d060, nil)
	if err != nil {
		t.Fatal(err)
	}
	a := New(Options{})
	a.Update(tea.WindowSizeMsg{Width: 120, Height: 50})
	a.Update(connectedMsg{mouse: m})
	a.render()
	t.Cleanup(func() { m.Close() })
	s := dump(t, a, "mouse")
	if !strings.Contains(s, "Polling rate") || !strings.Contains(s, "Level 1") {
		t.Fatal(s)
	}
	for a.pages[a.cur].(*mousePage).f.current().label != "Level 1" {
		press(a, "down")
	}
	before := m.Info.DPI.Values[0]
	press(a, "right")
	if m.Info.DPI.Values[0] == before {
		t.Fatal("dpi unchanged")
	}
	press(a, "tab", "enter", "down", "enter")
	press(a, "L", "C", "T", "L", "(", "K", "C", "_", "C", ")", "enter")
	s = dump(t, a, "buttons")
	if !strings.Contains(s, "Key Ctrl+C") {
		t.Fatal(s)
	}
	_ = st
}

func TestFirmwarePage(t *testing.T) {
	a := demoApp(t, 120, 40)
	a.opts.Demo = false
	a.buildPages()
	var fp *firmwarePage
	for i, p := range a.pages {
		if f, ok := p.(*firmwarePage); ok {
			a.cur, fp = i, f
		}
	}
	if fp == nil {
		t.Fatal("no firmware page")
	}
	fp.update(a, fwListMsg{vpid: a.kb.VPID, list: []definition.Firmware{{Version: "9.9.9", Path: "x.bin", UpdateTime: "2026-01-02T00:00:00Z"}}})
	a.render()
	s := dump(t, a, "firmware")
	if !strings.Contains(s, "Version 9.9.9, 2026-01-02") {
		t.Fatal(s)
	}
	for fp.f.current().label != "Install firmware" {
		press(a, "down")
	}
	press(a, "enter")
	if s := dump(t, a, "firmware-confirm"); !strings.Contains(s, "Press y to confirm") {
		t.Fatal(s)
	}
	press(a, "n")
	if fp.confirm || fp.running {
		t.Fatal("confirm not cancelled")
	}
}

func TestPointerPage(t *testing.T) {
	a := demoApp(t, 120, 50)
	var pp *pointerPage
	for i, p := range a.pages {
		if x, ok := p.(*pointerPage); ok {
			a.cur, pp = i, x
		}
	}
	if pp == nil {
		t.Fatal("no pointer page")
	}
	c := &a.kb.Customize
	if c.DPICount != 3 || c.DPIs[1] != 800 || len(c.Combos) != 8 {
		t.Fatalf("%+v", c)
	}
	a.render()
	s := dump(t, a, "pointer")
	if !strings.Contains(s, "Switch layer on move") || !strings.Contains(s, "Swipe up") {
		t.Fatal(s)
	}
	for pp.main.current().label != "Level 1" {
		press(a, "down")
	}
	press(a, "right")
	if c.DPIs[0] != 500 {
		t.Fatalf("dpi %d", c.DPIs[0])
	}
	if v, _ := a.kb.KB.DPIValue(0); v != 500 {
		t.Fatalf("device dpi %d", v)
	}
	press(a, "]", "enter", "enter")
	press(a, "k", "c", "_", "a", "enter")
	for pp.th.current().label != "Save to selected key" {
		press(a, "down")
	}
	press(a, "enter")
	key := pp.pane.current()
	th, ok, err := a.kb.KB.TapHold(0, key.Row, key.Col)
	if err != nil || !ok || th.Tap != 4 || th.Term != 200 {
		t.Fatalf("tap-hold %+v %v %v", th, ok, err)
	}
	dump(t, a, "pointer-taphold")
	press(a, "esc", "]", "enter")
	press(a, "space", "right", "space", "enter")
	if !c.ComboSet[0] || c.Combos[0].Keys[1] < 0 {
		t.Fatalf("combo %+v", c.Combos[0])
	}
	if s := dump(t, a, "pointer-combos"); !strings.Contains(s, " + ") {
		t.Fatal(s)
	}
}

func TestTrackballPages(t *testing.T) {
	e, st := mouse.NewEmuTrackball()
	tb, err := device.OpenTrackball(e, 0x34340111, "Test trackball", nil)
	if err != nil {
		t.Fatal(err)
	}
	a := New(Options{})
	a.Update(tea.WindowSizeMsg{Width: 120, Height: 60})
	a.Update(connectedMsg{tb: tb})
	t.Cleanup(func() { tb.Close() })
	a.render()
	s := dump(t, a, "trackball")
	if !strings.Contains(s, "Orientation") || !strings.Contains(s, "90%") || !strings.Contains(s, "1.0.4") {
		t.Fatal(s)
	}
	f := &a.pages[a.cur].(*formPage).f
	for f.current().label != "Orientation" {
		press(a, "down")
	}
	press(a, "right")
	if tb.Ori != 90 || st.Values[mouse.TBGetOri][0] != 2 {
		t.Fatalf("orientation %d %v", tb.Ori, st.Values[mouse.TBGetOri])
	}
	press(a, "tab")
	s = dump(t, a, "trackball-buttons")
	if !strings.Contains(s, "Left button") || !strings.Contains(s, "Combo") {
		t.Fatal(s)
	}
}

func TestScreenPage(t *testing.T) {
	dir := t.TempDir()
	os.MkdirAll(filepath.Join(dir, "screen"), 0o755)
	for i := 0; i < 5; i++ {
		os.WriteFile(filepath.Join(dir, "screen", fmt.Sprintf("ui_l1_icon_p%d.bin", i)), []byte{byte(i), 1, 2, 3}, 0o644)
	}
	defs := &definition.Client{CacheDir: dir, Offline: true}
	def, err := definition.Parse(emu.DemoDefinition)
	if err != nil {
		t.Fatal(err)
	}
	def.Feature = append(def.Feature, "SCREEN")
	k := emu.NewDemo()
	k.EnableScreen()
	conn := hidio.NewConn(k, 64)
	kbd, err := device.OpenKeyboard(hidio.Info{VID: k.VID, PID: k.PID, Product: "Screen test"}, conn, device.Options{Def: def, Definitions: defs})
	if err != nil {
		t.Fatal(err)
	}
	a := New(Options{})
	a.Update(tea.WindowSizeMsg{Width: 120, Height: 50})
	a.Update(connectedMsg{kb: kbd, conn: conn})
	t.Cleanup(func() { conn.Close() })
	var sp *screenPage
	for i, p := range a.pages {
		if x, ok := p.(*screenPage); ok {
			a.cur, sp = i, x
		}
	}
	if sp == nil {
		t.Fatal("no screen page")
	}
	if m := sp.readTime(a)(); m != nil {
		a.Update(m)
	}
	if s := dump(t, a, "screen"); !strings.Contains(s, "2026-01-02 03:04") {
		t.Fatal(s)
	}
	g := &gif.GIF{}
	for i := 0; i < 3; i++ {
		img := image.NewPaletted(image.Rect(0, 0, 300, 200), color.Palette{color.Black, color.White})
		img.SetColorIndex(i, i, 1)
		g.Image, g.Delay = append(g.Image, img), append(g.Delay, 10)
	}
	path := filepath.Join(dir, "anim.gif")
	f, _ := os.Create(path)
	gif.EncodeAll(f, g)
	f.Close()
	sp.path = path
	cmd := sp.upload(a)
	for cmd != nil {
		m := cmd()
		_, cmd = a.Update(m)
		if _, done := m.(scrDoneMsg); done {
			break
		}
	}
	if a.statusErr {
		t.Fatal(a.status)
	}
	s := k.Screen
	if s.Formats != 1 || s.Count != 3 || len(s.Files) != 8 || s.BadSums != 0 {
		t.Fatalf("formats %d count %d files %d bad %d", s.Formats, s.Count, len(s.Files), s.BadSums)
	}
	hdr := s.Files["user2.bin"]
	if v := uint32(hdr[0]) | uint32(hdr[1])<<8 | uint32(hdr[2])<<16 | uint32(hdr[3])<<24; v>>10&0x7FF != 240 || v>>21 != 160 {
		t.Fatalf("frame header %x", v)
	}
}

func TestMouseExtras(t *testing.T) {
	e, st := mouse.NewEmu8K()
	st.Base = append(append([]byte{}, mouse.DemoM6Base...), 0, 1<<3|2, 0, 0, 4|32, 1)
	st.Base[1] = 6
	enc := mouse.EncodeHE([]mouse.HE{{Index: 0, TriggerMode: 2, ScalePoint: [2]int{30, 20}}, {Index: 2, TriggerMode: 2, ScalePoint: [2]int{30, 20}}})
	st.HE = append([]byte{0x65}, enc[1:]...)
	m, err := device.OpenMouse(e, mouse.Proto8K, 0, 0x3434d049, nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { m.Close() })
	if len(m.HE) != 2 || m.Motor == nil || m.Guard == nil || m.DynDPI == nil {
		t.Fatalf("he %d motor %v guard %v dyn %v", len(m.HE), m.Motor, m.Guard, m.DynDPI)
	}
	a := New(Options{})
	a.Update(tea.WindowSizeMsg{Width: 120, Height: 80})
	a.Update(connectedMsg{mouse: m})
	s := dump(t, a, "mouse-extras")
	for _, want := range []string{"Click trigger", "Trigger point", "Click feel", "Scroll guard", "Dynamic DPI"} {
		if !strings.Contains(s, want) {
			t.Fatalf("missing %q\n%s", want, s)
		}
	}
	f := &a.pages[a.cur].(*mousePage).f
	for f.current().label != "Trigger point" {
		press(a, "down")
	}
	press(a, "right")
	if m.HE[0].ScalePoint[0] != 35 || m.HE[1].ScalePoint[1] != 25 {
		t.Fatalf("trigger %+v", m.HE)
	}
	got := mouse.ParseHE(st.HE)
	if got[1].ScalePoint[0] != 35 {
		t.Fatalf("device trigger %+v", got)
	}
}

func TestDockPages(t *testing.T) {
	e, st := mouse.NewEmu8K()
	st.Base = append([]byte{}, mouse.DemoM6Base...)
	st.Base[1], st.Base[10] = 6, 16
	st.EnableDock()
	m, err := device.OpenMouse(e, mouse.Proto8K, 1, 0x3434d049, nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { m.Close() })
	if !m.Dock || len(m.DockBtns) != 3 || m.DockLED.Brightness != 100 {
		t.Fatalf("dock %v %d %+v", m.Dock, len(m.DockBtns), m.DockLED)
	}
	a := New(Options{})
	a.Update(tea.WindowSizeMsg{Width: 120, Height: 50})
	a.Update(connectedMsg{mouse: m})
	for i, p := range a.pages {
		if p.name() == "Dock keys" {
			a.cur = i
		}
	}
	press(a, "enter", "enter", "down", "enter")
	s := dump(t, a, "dock-keys")
	fun, data := st.DockKey(0)
	if !strings.Contains(s, "Key 1") || fun != 1 || data[2] == 1 {
		t.Fatalf("dock key %d %v\n%s", fun, data, s)
	}
	press(a, "tab", "down")
	press(a, "right")
	if st.DockLight[1] == 100 {
		t.Fatal("dock light unchanged")
	}
	dump(t, a, "dock-light")
}

func TestTypingTest(t *testing.T) {
	a := demoApp(t, 120, 40)
	for i, p := range a.pages {
		if p.name() == "Tests" {
			a.cur = i
		}
	}
	p := a.pages[a.cur].(*testsPage)
	for p.cur() != "Typing" {
		press(a, "]")
	}
	if !p.typing.running || len(p.typing.target) == 0 {
		t.Fatal("typing test did not start")
	}
	target := p.typing.target
	for i, r := range target {
		if i == 3 {
			a.Update(tea.KeyPressMsg{Code: 'q', Text: "q"})
			press(a, "backspace")
		}
		if r == ' ' {
			press(a, "space")
		} else {
			a.Update(tea.KeyPressMsg{Code: r, Text: string(r)})
		}
	}
	if p.typing.running {
		t.Fatal("test still running")
	}
	_, acc := p.typing.stats()
	if acc >= 100 || acc < 90 {
		t.Fatalf("accuracy %.1f", acc)
	}
	s := dump(t, a, "typing")
	if !strings.Contains(s, "wpm") {
		t.Fatal(s)
	}
}
