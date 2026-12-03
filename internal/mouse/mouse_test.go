package mouse

import (
	"testing"
	"time"
)

func open(t *testing.T, e *Emu, p Protocol, wm int) *Mouse {
	t.Helper()
	m := Open(e, Config{Protocol: p, WorkMode: wm})
	m.link.Timeout = 150 * time.Millisecond
	m.link.Retries = 1
	t.Cleanup(func() { m.Close() })
	return m
}

func ok(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}

func TestMouse8K(t *testing.T) {
	e, s := NewEmu8K()
	m := open(t, e, Proto8K, 0)
	info, err := m.Info()
	ok(t, err)
	eq(t, "pid", info.PID, uint16(0xD049))
	eq(t, "xy values", info.DPI.ValuesY, []int{400, 800, 1600, 3200, 5000})
	eq(t, "rate list", len(info.RateList), 2)
	eq(t, "rate count", info.Rate.Count, 6)

	fw, err := m.FirmwareVersion()
	ok(t, err)
	eq(t, "fw", fw, "1.0.1")

	d := info.DPI
	d.Values = []int{800, 1600, 2400, 3200, 6400}
	ok(t, m.SetDPI(d))
	xy, err := m.DPIXY()
	ok(t, err)
	eq(t, "dpi set", xy.Values, d.Values)

	ok(t, m.SetPollRate(info.RateList...))
	eqBytes(t, "rates kept", s.Rates[:17], DemoM6Rates[:17])

	sn := info.Sensor
	sn.ScrollReverse = true
	ok(t, m.SetSensor(sn))
	again, err := m.Info()
	ok(t, err)
	eq(t, "sensor", again.Sensor.ScrollReverse, true)
	eq(t, "sensor kept", again.Sensor.LOD, info.Sensor.LOD)

	ok(t, m.SetAngle(true, -3))
	eq(t, "angle", s.Config[55], byte(0xFD))

	ok(t, m.SetDebounce(8))
	eq(t, "debounce", s.Config[17], byte(8))

	ok(t, m.SetSleep(5))
	v, err := m.Sleep()
	ok(t, err)
	eq(t, "sleep", v, 5)

	pk, err := m.PairKey()
	ok(t, err)
	eq(t, "pair", pk, PairKey{Mask: 9, Time: 3})
	ok(t, m.SetPairKey(pk))

	l, err := m.Light()
	ok(t, err)
	l.Brightness = 4
	ok(t, m.SetLight(l))
	l2, err := m.Light()
	ok(t, err)
	eq(t, "light", l2, l)

	ok(t, m.SetProfile(2, 0))
	eq(t, "profile", s.Config[1], byte(2))

	keys, err := m.Keys([]int{0, 1, 2, 3, 4, 8, 9, 10, 11, 13, 14}, false)
	ok(t, err)
	eq(t, "keys", len(keys), 6)
	eq(t, "key 9", keys[1].Action.Game.Key, byte(6))

	fwd := must(BasicKey(Proto8K, "forward"))
	ok(t, m.SetKey(3, false, fwd))
	k, err := m.Key(3, false)
	ok(t, err)
	eq(t, "key 3", k.Action.Name, "forward")
	keys, err = m.Keys([]int{8, 9}, false)
	ok(t, err)
	eq(t, "packed included", keys[0].Index, 3)

	ok(t, m.SetKey(0, true, MacroAssign(1)))
	k, err = m.Key(0, true)
	ok(t, err)
	eq(t, "fn macro", k.Action.Macro, 1)
}

func TestMouse8KMacros(t *testing.T) {
	e, _ := NewEmu8K()
	m := open(t, e, Proto8K, 0)
	short := Macro{Index: 1, LoopMode: LoopPress, LoopNum: 3, Delay: 20, Actions: []MacroAction{
		{Kind: MacroKey, Press: true, Code: 4}, {Kind: MacroDelay, Delay: 50}, {Kind: MacroKey, Code: 4},
	}}
	ok(t, m.SetMacro(short))
	got, err := m.Macro(1)
	ok(t, err)
	eq(t, "short", got, short)

	var acts []MacroAction
	for i := 0; i < 30; i++ {
		acts = append(acts, MacroAction{Kind: MacroKey, Press: i%2 == 0, Code: byte(4 + i/2)})
	}
	long := Macro{Index: 2, LoopNum: 1, Actions: acts}
	ok(t, m.SetMacro(long))
	got, err = m.Macro(2)
	ok(t, err)
	eq(t, "long", got, long)
}

func TestMouse8KExtras(t *testing.T) {
	e, s := NewEmu8K()
	m := open(t, e, Proto8K, 0)
	hs := []HE{{Index: 0, DeadBand: [2]int{1, 1}, TriggerMode: 1, RTValue: [2]int{5, 5}}}
	ok(t, m.SetHE(hs))
	got, err := m.HE()
	ok(t, err)
	eq(t, "he", got, hs)

	mo, err := m.Motor()
	ok(t, err)
	eq(t, "motor", mo, Motor{LevelTotal: 6, LevelCount: 6, Level: [2][2]int{{1, 2}, {3, 4}}})
	ok(t, m.SetMotor(mo))

	ok(t, m.SetScrollGuard(ScrollGuard{Profile: 1, On: true}))
	g, err := m.ScrollGuard(1)
	ok(t, err)
	eq(t, "guard", g, ScrollGuard{Profile: 1, On: true, Time: 500})

	dd := DynamicDPI{Profile: 0, Enabled: true, Mode: 1, Points: []DynamicDPIPoint{{Speed: 10, Gain: 2}}}
	ok(t, m.SetDynamicDPI(dd))
	gd, err := m.DynamicDPI(0)
	ok(t, err)
	eq(t, "dynamic", gd, dd)

	ok(t, m.SetIndication(1))
	ind, err := m.Indication()
	ok(t, err)
	eq(t, "indication", ind, 1)

	ok(t, m.SetAppearance([3]int{2, 3, 4}))
	ap, err := m.Appearance()
	ok(t, err)
	eq(t, "appearance", ap, [3]int{2, 3, 4})

	ok(t, m.SetWheel(Wheel{Speed: 3, Inertia: 2, SPL: 1}))
	eqBytes(t, "wheel", s.Config[27:30], []byte{3, 2, 1})

	ok(t, m.Reset(Reset{PerProfile: true, ProfileSlot: 1, DPI: true}))
	last := e.Log()[len(e.Log())-1]
	eqBytes(t, "reset frame", last[:6], []byte{0xB5, 0x0F, 0, 1, 2, 0})

	b, err := m.Bonds()
	ok(t, err)
	eq(t, "bonds", len(b.Slots), 1)

	ok(t, m.WatchSpeed())
	select {
	case ev := <-m.Events():
		eq(t, "speed", ev.Speed, 12.3)
	case <-time.After(time.Second):
		t.Fatal("no speed event")
	}

	e.Push(pad([]byte{0xB6, 0xE2, 1, 1, 0, 55, 1, 2, 5}, 21))
	select {
	case ev := <-m.Events():
		eq(t, "base event", [3]int{int(ev.Kind), ev.Power.Value, ev.RateLevel}, [3]int{int(EventBase), 55, 2})
	case <-time.After(time.Second):
		t.Fatal("no base event")
	}
}

func TestMouseKCLite(t *testing.T) {
	e, s := NewEmuKCLite()
	m := open(t, e, ProtoKCLite, 0)
	info, err := m.Info()
	ok(t, err)
	eq(t, "step", info.DPI.Step, 100)
	eq(t, "rate count", info.Rate.Count, 3)
	ok(t, m.SetSensor(info.Sensor))
	eq(t, "sensor kept", s.Config[15], DemoM6Config[15])
	ok(t, m.SetDPI(info.DPI))
	for _, w := range e.Log() {
		if w[0] != 0xB3 {
			t.Fatalf("kc_lite wrote report %#x", w[0])
		}
	}
	if _, err := m.PairKey(); err != ErrUnsupported {
		t.Fatalf("pair key: %v", err)
	}
}

func TestMouse1K(t *testing.T) {
	e, s := NewEmu1K()
	m := open(t, e, Proto1K, 0)
	info, err := m.Info()
	ok(t, err)
	eq(t, "fw", info.Firmware, "1.0.2")
	eq(t, "dpi", info.DPI.Values, []int{400, 800, 1600, 3200, 5000})
	eq(t, "power", info.Power, Power{Value: 80, State: 1})
	ok(t, m.SetSensor(info.Sensor))
	eq(t, "sensor kept", s.Config[15], byte(0x15))
	l, err := m.Light()
	ok(t, err)
	eq(t, "light", l, Light{Mode: 1, RGB: [3]byte{255, 0, 0}, Brightness: 3, Speed: 2})
	l.Speed = 4
	ok(t, m.SetLight(l))
	l2, err := m.Light()
	ok(t, err)
	eq(t, "light set", l2, l)
	keys, err := m.Keys(nil, false)
	ok(t, err)
	eq(t, "keys", len(keys), 3)
	eq(t, "middle", keys[1].Action.Name, "middle")
	pk, err := m.PairKey()
	ok(t, err)
	eq(t, "pair", pk, PairKey{Mask: 9, Time: 3})
	ok(t, m.SetMacro(Macro{Index: 0, Actions: []MacroAction{{Kind: MacroKey, Press: true, Code: 4}}}))
	eq(t, "macro stored", s.Macros[0][0], byte(0x55))
}

func TestMouse4K(t *testing.T) {
	e, s := NewEmu4K(false)
	m := open(t, e, Proto4K, 1)
	info, err := m.Info()
	ok(t, err)
	eq(t, "fw", info.Firmware, "1.1.0")
	eq(t, "pid", info.PID, uint16(0xD046))
	eq(t, "dpi", info.DPI.Values, []int{400, 800, 1600, 3200, 6400})
	eq(t, "rate", info.Rate.Level[0], 2)
	eq(t, "rate count", info.Rate.Count, 4)
	eq(t, "sensor", info.Sensor, Sensor{LOD: 1, AngleSnap: true, Ripple: true, MotionSync: true})
	before := append([]byte(nil), s.Sensor...)
	ok(t, m.SetSensor(info.Sensor))
	eqBytes(t, "no-op sensor write", s.Sensor[4:55], before[4:55])
	eq(t, "saved", s.Saves, 1)
	for _, w := range e.Log() {
		if w[1]&0x40 == 0 && w[1] != 0x40 {
			t.Fatalf("receiver frame without work mode bit: % x", w[:5])
		}
	}
	pk, err := m.PairKey()
	ok(t, err)
	eq(t, "pair", pk, PairKey{Mask: 9, Time: 3})
	keys, err := m.Keys([]int{0, 1, 2, 3, 4}, false)
	ok(t, err)
	eq(t, "backward", keys[3].Action.Name, "backward")
	ok(t, m.SetKey(1, false, KeyboardKey(Proto4K, ModAlt, 0x2B)))
	k, err := m.Key(1, false)
	ok(t, err)
	eq(t, "kbd", [2]any{k.Action.Type, k.Action.Mods}, [2]any{FunKeyboard, byte(ModAlt)})
	ok(t, m.SetMacro(Macro{Index: 0, Actions: []MacroAction{{Kind: MacroKey, Press: true, Code: 4}, {Kind: MacroKey, Code: 4}}}))
	eq(t, "macro frame", s.Macro[0][2], byte(0x80|50))
}

func TestMouseNordic(t *testing.T) {
	e, s := NewEmu4K(true)
	m := open(t, e, ProtoNordic, 0)
	info, err := m.Info()
	ok(t, err)
	eq(t, "fw", info.Firmware, "1.6.0")
	eq(t, "vid pid", [2]uint16{info.VID, info.PID}, [2]uint16{0x3434, 0xD046})
	eq(t, "rate list", len(info.RateList), 2)
	eq(t, "sleep min", info.Sleep, 600)
	beforeS := append([]byte(nil), s.Sensor...)
	beforeY := append([]byte(nil), s.System...)
	ok(t, m.SetSensor(info.Sensor))
	eqBytes(t, "sensor no-op", s.Sensor[4:58], beforeS[4:58])
	eqBytes(t, "system no-op", s.System[4:36], beforeY[4:36])
	ok(t, m.SetPollRate(info.RateList...))
	eqBytes(t, "rate no-op", s.System[4:36], beforeY[4:36])
	ok(t, m.SetQuickResponse(1))
	eq(t, "quick", s.System[10], byte(1))
	min, err := m.Sleep()
	ok(t, err)
	eq(t, "sleep", min, 10)
	d := info.DPI
	d.Values = []int{3200, 400, 800, 1600, 6400}
	ok(t, m.SetDPI(d))
	_, dpi := ParseSensorNordic(s.Sensor)
	eq(t, "sorted", dpi.Values, []int{400, 800, 1600, 3200, 6400})
	ok(t, m.SetMacros([]Macro{{Index: 0, ID: "a", Actions: []MacroAction{{Kind: MacroKey, Press: true, Code: 4}}}}))
	eq(t, "macro total", s.Macro[0][4], byte(48))
}

func TestTrackball(t *testing.T) {
	e, s := NewEmuTrackball()
	tb := OpenTrackball(e)
	tb.link.Timeout = 150 * time.Millisecond
	defer tb.Close()
	fw, err := tb.Firmware()
	ok(t, err)
	eq(t, "fw", fw, "1.0.4")
	o, err := tb.Orientation()
	ok(t, err)
	eq(t, "ori", o, 45)
	ok(t, tb.SetOrientation(90))
	o, _ = tb.Orientation()
	eq(t, "ori set", o, 90)
	p, err := tb.PollRate()
	ok(t, err)
	eq(t, "usb rates", p.Rates(false), []int{1000, 500, 250, 125})
	eq(t, "usb hz", TBLevelHz(p.USB), 1000)
	sl, err := tb.Sleep()
	ok(t, err)
	eq(t, "sleep", sl, TBSleep{Backlight: 300, Sleep: 600, MagnetScan: 10})
	ok(t, tb.SetSleep(sl))
	eq(t, "writes", s.Writes, 2)
	g, err := tb.Gesture()
	ok(t, err)
	eq(t, "gesture", g, Gesture{10, 20, 30, 40})
	b, err := tb.Battery()
	ok(t, err)
	eq(t, "battery", b.Value, 90)
}

func TestReceiver(t *testing.T) {
	e, _ := NewEmuReceiver()
	r := OpenReceiver(e)
	r.link.Timeout = 150 * time.Millisecond
	defer r.Close()
	slots, err := r.Slots()
	ok(t, err)
	eq(t, "slot 1", slots[1], Slot{VID: 0x3434, PID: 0xD060, State: 1})
	n := r.Notifications()
	ok(t, r.Watch())
	select {
	case got := <-n:
		eq(t, "notify", got, Notify{Keyboard: [2]int{1, 0}, Mouse: 1})
	case <-time.After(time.Second):
		t.Fatal("no notify")
	}
}

func TestLinkRetryAndTimeout(t *testing.T) {
	calls := 0
	e := NewEmu(func(id byte, p []byte) [][]byte {
		calls++
		if calls < 3 {
			return nil
		}
		return [][]byte{pad([]byte{0xB6, p[0]}, 21)}
	})
	l := newLink(e, linkMode{numbered: true})
	l.Timeout = 50 * time.Millisecond
	defer l.Close()
	r, err := l.do(0xB5, short(0x02), isCmd(0x02))
	ok(t, err)
	eq(t, "reply", r[0], byte(0x02))
	eq(t, "calls", calls, 3)
	calls = -100
	if _, err := l.do(0xB5, short(0x02), isCmd(0x02)); err != ErrTimeout {
		t.Fatalf("want timeout, got %v", err)
	}
}
