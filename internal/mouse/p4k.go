package mouse

import (
	"fmt"
	"math/bits"
	"time"
)

func Checksum4K(f []byte) byte {
	var s int
	for _, b := range f[:63] {
		s += int(b)
	}
	return byte(0xA1 - s&0xFF)
}

func frame4K(f []byte, workMode int) []byte {
	f = pad(f, 64)
	if workMode == WorkModeReceiver {
		f[0] |= 0x40
	}
	f[63] = Checksum4K(f)
	return f
}

func pkt4K(b ...byte) []byte { return pad(b, 64) }

func match4K(group, sub byte) Match {
	return func(r []byte) bool { return len(r) > 3 && r[0]&^0x40 == group && r[3] == sub }
}

func (m *Mouse) do4K(f []byte, group, sub byte) ([]byte, error) {
	return m.link.do(0, frame4K(f, m.WorkMode), match4K(group, sub))
}

func (m *Mouse) save4K() error {
	return m.link.send(0, frame4K(pkt4K(10, 0, 0x81, 1), m.WorkMode))
}

func DetectFrame() []byte {
	return frame4K(pkt4K(1, 0, 0x81, 1), WorkModeWired)
}

func DetectReply(r []byte) Protocol {
	if len(r) > 7 && r[0] == 1 && ((r[6] == 52 && r[7] == 52) || (r[6] == 45 && r[7] == 54)) {
		return ProtoNordic
	}
	return Proto4K
}

func Detect(t interface {
	Write([]byte) error
	Read([]byte, time.Duration) (int, error)
}) (Protocol, error) {
	if err := t.Write(append([]byte{0}, DetectFrame()...)); err != nil {
		return "", err
	}
	buf := make([]byte, 65)
	deadline := time.Now().Add(time.Second)
	for time.Now().Before(deadline) {
		n, err := t.Read(buf, 100*time.Millisecond)
		if err != nil {
			return "", err
		}
		if n > 0 && buf[0] == 1 {
			return DetectReply(buf[:n]), nil
		}
	}
	return Proto4K, nil
}

func (m *Mouse) version4K(_ bool) (string, error) {
	r, err := m.do4K(pkt4K(0, 0, 0x81, 0), 0, 0)
	if err != nil {
		return "", err
	}
	return fmt.Sprintf("%d.%d.%d", r[9], r[8]>>4, r[8]&15), nil
}

type Power4K struct {
	Power    Power
	Profile  int
	RateMax  int
	Connect  int
	VID, PID uint16
	DPILevel int
}

func ParsePower4K(r []byte) Power4K {
	r = pad(r, 64)
	return Power4K{Power: Power{State: int(r[5]), Value: int(r[6])}, Profile: int(r[7]), RateMax: int(r[10])}
}

func ParsePowerNordic(r []byte) Power4K {
	r = pad(r, 64)
	st := int(r[10])
	if st == 3 {
		st = 0
	}
	return Power4K{
		Power: Power{State: st, Value: int(r[11])}, Profile: int(r[12]), RateMax: int(r[5]), Connect: int(r[4]),
		VID: uint16(r[7])<<8 | uint16(r[6]), PID: uint16(r[9])<<8 | uint16(r[8]), DPILevel: int(r[13]),
	}
}

func (m *Mouse) power4K() ([]byte, error) {
	return m.do4K(pkt4K(1, 0, 0x81, 1), 1, 1)
}

func ParseSensor4K(r []byte) *BaseInfo {
	r = pad(r, 64)
	info := &BaseInfo{ProfileCount: 5, Debounce: int(r[54]), Sleep: le16At(r, 52)}
	lvl := int(r[7])
	info.DPI.Level = [3]int{lvl, lvl, lvl}
	info.DPI.LevelY = info.DPI.Level
	for i := 0; i < 5; i++ {
		info.DPI.Values = append(info.DPI.Values, le16At(r, 8+4*i))
		info.DPI.ValuesY = append(info.DPI.ValuesY, le16At(r, 10+4*i))
	}
	info.DPI.Count = bits.OnesCount8(r[6])
	info.DPI.Step = 50
	rl := 0
	if r[5] > 1 {
		rl = int(r[5]) - 1
	}
	info.Rate = PollRate{Level: [3]int{rl, rl, rl}, Table: []int{0, 1, 2, 3, 4, 5}}
	info.Sensor = Sensor{
		LOD:           int(r[43]),
		AngleSnap:     r[4]&1 != 0,
		Ripple:        r[4]>>4&1 != 0,
		MotionSync:    r[4]>>5&1 != 0,
		ScrollReverse: r[4]>>7&1 != 0,
	}
	return info
}

func (m *Mouse) sensor4K() ([]byte, error) {
	return m.do4K(pkt4K(4, 0, 0x81, 1), 4, 1)
}

func (m *Mouse) info4K() (*BaseInfo, error) {
	s, err := m.sensor4K()
	if err != nil {
		return nil, err
	}
	info := ParseSensor4K(s)
	if info.Firmware, err = m.version4K(true); err != nil {
		return nil, err
	}
	p, err := m.power4K()
	if err != nil {
		return nil, err
	}
	pw := ParsePower4K(p)
	info.Power, info.Profile, info.Rate.Count = pw.Power, pw.Profile, pw.RateMax
	info.WorkMode = m.WorkMode
	info.Features = Features{Sleep: false}
	if b, err := m.bonds4K(); err == nil {
		if s, ok := b.Current(); ok {
			info.VID, info.PID = s.VID, s.PID
		}
	}
	return info, nil
}

var receiver4KPID = map[uint16]uint16{0x0624: 0xD046, 0x0622: 0xD041, 0x0623: 0xD045, 0x0620: 0xD037, 0x0621: 0xD040, 0x07A0: 0xD03C}

func ParseReceiver4K(r []byte) Slot {
	r = pad(r, 64)
	id := uint16(r[5])<<8 | uint16(r[4])
	pid, ok := receiver4KPID[id]
	if !ok {
		pid = id
	}
	return Slot{VID: 0x3434, PID: pid, State: int(r[6])}
}

func (m *Mouse) bonds4K() (Bonds, error) {
	f := pkt4K(0x40, 0, 0x81, 0)
	f[63] = Checksum4K(f)
	r, err := m.link.do(0, f, func(r []byte) bool { return r[0] == 0x40 && r[3] == 0 })
	if err != nil {
		return Bonds{}, err
	}
	return Bonds{Slots: []Slot{ParseReceiver4K(r)}, Active: 0}, nil
}

func sensorBits4K(raw byte, s Sensor) byte {
	set := func(b byte, pos uint, on bool) byte {
		if on {
			return b | 1<<pos
		}
		return b &^ (1 << pos)
	}
	raw = set(raw, 0, s.AngleSnap)
	raw = set(raw, 4, s.Ripple)
	raw = set(raw, 5, s.MotionSync)
	return set(raw, 7, s.ScrollReverse)
}

func Encode4KSensorSet(raw []byte, info *BaseInfo) []byte {
	raw = pad(raw, 64)
	f := pkt4K(4, 0, 0xB5, 2)
	f[4] = sensorBits4K(raw[4], info.Sensor)
	if l := info.Rate.Level[0]; l > 0 {
		f[5] = byte(l + 1)
	}
	if n := info.DPI.Count; n >= 1 && n <= 5 {
		f[6] = [5]byte{1, 3, 7, 15, 31}[n-1]
	}
	f[7] = byte(info.DPI.Level[0])
	for i, v := range info.DPI.Values {
		if i >= 8 {
			break
		}
		o := 8 + 4*i
		f[o], f[o+1], f[o+2], f[o+3] = byte(v), byte(v>>8), byte(v), byte(v>>8)
	}
	f[43] = byte(info.Sensor.LOD)
	f[50], f[51], f[52], f[53] = byte(info.Sleep), byte(info.Sleep>>8), byte(info.Sleep), byte(info.Sleep>>8)
	f[54] = byte(info.Debounce)
	return f
}

func (m *Mouse) apply4K(change func(*BaseInfo)) error {
	raw, err := m.sensor4K()
	if err != nil {
		return err
	}
	info := ParseSensor4K(raw)
	change(info)
	if _, err := m.do4K(Encode4KSensorSet(raw, info), 4, 2); err != nil {
		return err
	}
	return m.save4K()
}

func (m *Mouse) setDPI4K(d DPI) error {
	return m.apply4K(func(i *BaseInfo) { i.DPI.Level, i.DPI.Values, i.DPI.Count = d.Level, d.Values, d.Count })
}

func (m *Mouse) setRate4K(p PollRate) error {
	return m.apply4K(func(i *BaseInfo) { i.Rate.Level = p.Level })
}

func (m *Mouse) setSensor4K(s Sensor) error {
	return m.apply4K(func(i *BaseInfo) { i.Sensor = s })
}

func (m *Mouse) setDebounce4K(v int) error {
	return m.apply4K(func(i *BaseInfo) { i.Debounce = v })
}

func (m *Mouse) setPairKey4K(mask int) error {
	raw, err := m.sensor4K()
	if err != nil {
		return err
	}
	f := pad(raw, 64)
	f[0] &^= 0x40
	f[3], f[49] = 2, byte(mask)
	if _, err := m.do4K(f, 4, 2); err != nil {
		return err
	}
	return m.save4K()
}

func (m *Mouse) setProfile4K(p int, sub byte) error {
	_, err := m.do4K(pkt4K(2, 0, 0x82, sub, byte(p)), 2, sub)
	return err
}

func Encode4KReset(r Reset) [][]byte {
	switch {
	case r.All:
		return [][]byte{pkt4K(9, 0, 0x81, 255)}
	case r.Key:
		return [][]byte{pkt4K(9, 0, 0x82, 2, 255)}
	case r.DPI:
		return [][]byte{pkt4K(9, 0, 0x82, 3, 5), pkt4K(9, 0, 0x82, 3, 6), pkt4K(9, 0, 0x82, 3, 7)}
	}
	return nil
}

func (m *Mouse) reset4K(r Reset) error {
	fs := Encode4KReset(r)
	if fs == nil {
		return ErrUnsupported
	}
	for i, f := range fs {
		if i > 0 {
			time.Sleep(time.Second)
		}
		if err := m.link.send(0, frame4K(f, m.WorkMode)); err != nil {
			return err
		}
	}
	return nil
}

func ParseKeys4K(r []byte) [][4]byte {
	r = pad(r, 64)
	var out [][4]byte
	for o := 4; o+4 <= 63; o += 4 {
		out = append(out, [4]byte{r[o], r[o+1], r[o+2], r[o+3]})
	}
	return out
}

func (m *Mouse) keys4K(indexes []int) ([]Key, error) {
	r, err := m.do4K(pkt4K(3, 0, 0x81, 1), 3, 1)
	if err != nil {
		return nil, err
	}
	all := ParseKeys4K(r)
	var out []Key
	for _, i := range indexes {
		if i < len(all) {
			out = append(out, Key{Index: i, Action: Decode4KKey(m.Protocol, all[i])})
		}
	}
	return out, nil
}

func (m *Mouse) key4K(index int) (Key, error) {
	r, err := m.do4K(pkt4K(3, 0, 0x82, 3, byte(index)), 3, 3)
	if err != nil {
		return Key{}, err
	}
	return Key{Index: index, Action: Decode4KKey(m.Protocol, [4]byte{r[5], r[6], r[7], r[8]})}, nil
}

func Encode4KKey(index int, a KeyAction) []byte {
	data := a.Data
	if a.Type == FunMacro {
		data = []byte{9, 1, byte(a.Macro), 0}
		return pkt4K(append([]byte{3, 0, 0x88, 4, byte(index)}, data...)...)
	}
	data = pad(data, 4)
	return pkt4K(append([]byte{3, 0, byte(0x80 | (len(data) + 1)), 4, byte(index)}, data...)...)
}

func MacroAssign(index int) KeyAction {
	return KeyAction{Type: FunMacro, Data: []byte{byte(index)}, Macro: index}
}

func (m *Mouse) setKey4K(index int, a KeyAction) error {
	if _, err := m.do4K(Encode4KKey(index, a), 3, 4); err != nil {
		return err
	}
	return m.save4K()
}

func (m *Mouse) setMacro4K(mc Macro) error {
	frames, err := encodeMacro4K(mc, m.WorkMode)
	if err != nil {
		return err
	}
	for _, f := range frames {
		if _, err := m.link.do(0, f, match4K(7, 2)); err != nil {
			return err
		}
	}
	return m.save4K()
}

func (m *Mouse) SetMacros(ms []Macro) error {
	if err := m.only(ProtoNordic); err != nil {
		return err
	}
	frames, err := encodeNordicMacros(ms, m.WorkMode)
	if err != nil {
		return err
	}
	for _, f := range frames {
		if _, err := m.link.do(0, f, match4K(7, 2)); err != nil {
			return err
		}
	}
	return m.save4K()
}

func ParseSensorNordic(r []byte) (Sensor, DPI) {
	r = pad(r, 64)
	u := r[4:]
	s := Sensor{
		AngleSnap: u[0] != 0, Ripple: u[1] != 0, MotionSync: u[2] != 0, FullSpeed: u[3] != 0,
		FPS20K: u[4] != 0, LiftDown: u[5] != 0, Glass: u[6] != 0, LOD: int(u[7]), Angle: signedAngle(u[8]),
	}
	var d DPI
	d.Level = [3]int{int(u[9]), int(u[9]), int(u[9])}
	d.LevelY = d.Level
	d.Count = bits.OnesCount8(u[10])
	d.Step = 50
	for i := 0; i < 5; i++ {
		x, y := le16At(u, 11+4*i), le16At(u, 13+4*i)
		d.Values, d.ValuesY = append(d.Values, x), append(d.ValuesY, y)
		e := 0
		if x == y {
			e = 1
		}
		d.Enable = append(d.Enable, e)
		d.RGB = append(d.RGB, [3]byte{u[39+3*i], u[40+3*i], u[41+3*i]})
	}
	return s, d
}

func EncodeSensorNordic(s Sensor, d DPI) []byte {
	f := pkt4K(4, 0, 0xBC, 2, bit(s.AngleSnap), bit(s.Ripple), bit(s.MotionSync), bit(s.FullSpeed), bit(s.FPS20K), bit(s.LiftDown), bit(s.Glass), byte(s.LOD), byte(int8(s.Angle)), byte(d.Level[0]), byte(1<<d.Count-1))
	for i := 0; i < 5 && i < len(d.Values); i++ {
		x, y := d.Values[i], d.Values[i]
		if i < len(d.ValuesY) && d.ValuesY[i] != 0 {
			y = d.ValuesY[i]
		}
		o := 15 + 4*i
		f[o], f[o+1], f[o+2], f[o+3] = byte(x), byte(x>>8), byte(y), byte(y>>8)
	}
	for i := 0; i < 5 && i < len(d.RGB); i++ {
		o := 43 + 3*i
		f[o], f[o+1], f[o+2] = d.RGB[i][0], d.RGB[i][1], d.RGB[i][2]
	}
	return f
}

func ParseSystemNordic(r []byte) NordicSystem {
	r = pad(r, 64)
	u := r[4:]
	s := NordicSystem{
		Sleep: le16At(u, 0), BLESleep: le16At(u, 2), Rate: [2]int{int(u[4]), int(u[24])},
		Debounce: int(u[5]), QuickResponse: int(u[6]), ButtonWake: int(u[7]), MoveWake: int(u[8]),
		WheelWake: int(u[9]), WheelReverse: int(u[10]), IRButtonMode: int(u[11]), LeftKeyMode: int(u[12]),
		RightKeyMode: int(u[13]), RFPower: int(u[14]), BLENum: int(u[15]), RateFlag: [2]int{int(u[16]), int(u[25])},
	}
	for i := 0; i < 6; i++ {
		s.RateTable[0][i], s.RateTable[1][i] = int(u[17+i]), int(u[26+i])
	}
	return s
}

func (s NordicSystem) RateList() []PollRate {
	var out []PollRate
	for k := 0; k < 2; k++ {
		p := PollRate{Level: [3]int{s.Rate[k], s.Rate[k], s.Rate[k]}, Count: bits.OnesCount8(byte(s.RateFlag[k]))}
		for _, v := range s.RateTable[k] {
			if v > 0 {
				v--
			}
			p.Table = append(p.Table, v)
		}
		out = append(out, p)
	}
	return out
}

func EncodeSystemNordic(s NordicSystem, separate bool) []byte {
	f := pkt4K(4, 0, 0x80|24, 4, byte(s.Sleep), byte(s.Sleep>>8), byte(s.BLESleep), byte(s.BLESleep>>8),
		byte(s.Rate[0]), byte(s.Debounce), byte(s.QuickResponse), byte(s.ButtonWake), byte(s.MoveWake),
		byte(s.WheelWake), byte(s.WheelReverse), byte(s.IRButtonMode), byte(s.LeftKeyMode), byte(s.RightKeyMode),
		byte(s.RFPower), byte(s.BLENum), byte(s.RateFlag[0]))
	for i := 0; i < 6; i++ {
		f[21+i] = byte(s.RateTable[0][i])
	}
	if separate {
		f[2] = 0x80 | 32
		f[28], f[29] = byte(s.Rate[1]), byte(s.RateFlag[1])
		for i := 0; i < 6; i++ {
			f[30+i] = byte(s.RateTable[1][i])
		}
	}
	return f
}

func versionAtLeast(v string, major, minor, patch int) bool {
	var a, b, c int
	fmt.Sscanf(v, "%d.%d.%d", &a, &b, &c)
	if a != major {
		return a > major
	}
	if b != minor {
		return b > minor
	}
	return c >= patch
}

func (m *Mouse) infoNordic() (*BaseInfo, error) {
	sr, err := m.do4K(pkt4K(4, 0, 0x81, 1), 4, 1)
	if err != nil {
		return nil, err
	}
	sysr, err := m.do4K(pkt4K(4, 0, 0x83, 3), 4, 3)
	if err != nil {
		return nil, err
	}
	pr, err := m.power4K()
	if err != nil {
		return nil, err
	}
	ver, err := m.version4K(true)
	if err != nil {
		return nil, err
	}
	s, d := ParseSensorNordic(sr)
	sys := ParseSystemNordic(sysr)
	pw := ParsePowerNordic(pr)
	sep := versionAtLeast(ver, 1, 6, 0)
	list := sys.RateList()
	cur := list[0]
	if sep && m.WorkMode < len(list) {
		cur = list[m.WorkMode]
	}
	s.ScrollReverse = sys.WheelReverse != 0
	info := &BaseInfo{
		Firmware: ver, WorkMode: m.WorkMode, VID: pw.VID, PID: pw.PID,
		Power: pw.Power, Profile: pw.Profile, ProfileCount: 5,
		DPI: d, Rate: PollRate{Level: [3]int{sys.Rate[0], sys.Rate[1], sys.Rate[0]}, Table: cur.Table, Count: cur.Count},
		Sensor: s, Sleep: sys.Sleep, Debounce: sys.Debounce, Nordic: &sys,
		Features: Features{
			PollingGears: true, Profile: true, Sleep: true, FPS20K: true, QuickResponse: true,
			Angle: true, RateSeparate: sep, DPISeparate: true,
		},
	}
	if sep {
		info.RateList = list
	}
	return info, nil
}

func (m *Mouse) sensorNordic(change func(*Sensor, *DPI)) error {
	sr, err := m.do4K(pkt4K(4, 0, 0x81, 1), 4, 1)
	if err != nil {
		return err
	}
	s, d := ParseSensorNordic(sr)
	change(&s, &d)
	if _, err := m.do4K(EncodeSensorNordic(s, d), 4, 2); err != nil {
		return err
	}
	return m.save4K()
}

func (m *Mouse) setSensorNordic(in Sensor) error {
	if err := m.sensorNordic(func(s *Sensor, _ *DPI) {
		lod := in.LOD
		if lod == 3 {
			lod = 0
		}
		angle := s.Angle
		*s = in
		s.LOD, s.Angle = lod, angle
	}); err != nil {
		return err
	}
	return m.setSystemNordic(func(sys *NordicSystem) { sys.WheelReverse = int(bit(in.ScrollReverse)) })
}

func (m *Mouse) setAngleNordic(angle int) error {
	return m.sensorNordic(func(s *Sensor, _ *DPI) { s.Angle = angle })
}

func (m *Mouse) setDPINordic(in DPI) error {
	in = SortDPI(in)
	return m.sensorNordic(func(_ *Sensor, d *DPI) {
		rgb := d.RGB
		*d = in
		if d.RGB == nil {
			d.RGB = rgb
		}
	})
}

func (m *Mouse) setSystemNordic(change func(*NordicSystem)) error {
	sysr, err := m.do4K(pkt4K(4, 0, 0x83, 3), 4, 3)
	if err != nil {
		return err
	}
	ver, err := m.version4K(true)
	if err != nil {
		return err
	}
	sys := ParseSystemNordic(sysr)
	change(&sys)
	if _, err := m.do4K(EncodeSystemNordic(sys, versionAtLeast(ver, 1, 6, 0)), 4, 4); err != nil {
		return err
	}
	return m.save4K()
}

func (m *Mouse) setRateNordic(list []PollRate) error {
	return m.setSystemNordic(func(s *NordicSystem) {
		for k := 0; k < 2; k++ {
			p := list[min(k, len(list)-1)]
			s.Rate[k] = p.Level[0]
			if p.Count > 0 {
				s.RateFlag[k] = 1<<p.Count - 1
			}
			for i := 0; i < 6 && i < len(p.Table); i++ {
				s.RateTable[k][i] = p.Table[i] + 1
			}
		}
	})
}

func (m *Mouse) SetQuickResponse(v int) error {
	if err := m.only(ProtoNordic); err != nil {
		return err
	}
	return m.setSystemNordic(func(s *NordicSystem) { s.QuickResponse = v })
}

func (m *Mouse) SetNordicSystem(change func(*NordicSystem)) error {
	if err := m.only(ProtoNordic); err != nil {
		return err
	}
	return m.setSystemNordic(change)
}

func (m *Mouse) bondsNordic() (Bonds, error) {
	r, err := m.power4K()
	if err != nil {
		return Bonds{}, err
	}
	p := ParsePowerNordic(r)
	return Bonds{Slots: []Slot{{VID: p.VID, PID: p.PID, State: p.Connect}}, Active: 0}, nil
}
