package mouse

import (
	"fmt"
	"sort"
	"strings"
)

const (
	rep8KShort byte = 0xB5
	rep8KLong  byte = 0xB3
	ack8K      byte = 0xE4
)

func short(b ...byte) []byte { return pad(b, 20) }
func long(b ...byte) []byte  { return pad(b, 63) }

func isCmd(c byte) Match { return func(r []byte) bool { return r[0] == c } }

func isAck(c byte) Match { return func(r []byte) bool { return r[0] == ack8K && r[2] == c } }

func ackOr(c, alt byte) Match {
	return func(r []byte) bool { return (r[0] == ack8K && r[2] == c) || r[0] == alt }
}

func ackErr(r []byte) error {
	if r[0] == ack8K && r[1] != 0 {
		return fmt.Errorf("device rejected 0x%02x: status %d", r[2], r[1])
	}
	return nil
}

func (m *Mouse) cmdReport() byte {
	if m.Protocol == ProtoKCLite {
		return rep8KLong
	}
	return rep8KShort
}

func (m *Mouse) cmdPayload(b ...byte) []byte {
	if m.Protocol == ProtoKCLite {
		return long(b...)
	}
	return short(b...)
}

func (m *Mouse) set8K(b ...byte) error {
	r, err := m.link.do(m.cmdReport(), m.cmdPayload(b...), isAck(b[0]))
	if err != nil {
		return err
	}
	return ackErr(r)
}

func (m *Mouse) get8K(match Match, b ...byte) ([]byte, error) {
	return m.link.do(m.cmdReport(), m.cmdPayload(b...), match)
}

func (m *Mouse) fire8K(id byte, payload []byte) error {
	saved := m.link.Retries
	m.link.Retries = 0
	r, err := m.link.do(id, payload, isAck(payload[0]))
	m.link.Retries = saved
	if err == ErrTimeout {
		return nil
	}
	if err != nil {
		return err
	}
	return ackErr(r)
}

type Base8K struct {
	Version       int
	VID, PID      uint16
	Firmware      string
	WorkMode      int
	BridgeSupport int
	Flags         [5]byte
}

func ParseBase8K(r []byte) Base8K {
	r = pad(r, 20)
	return Base8K{
		Version:       int(r[2])<<8 | int(r[1]),
		VID:           uint16(r[4])<<8 | uint16(r[3]),
		PID:           uint16(r[6])<<8 | uint16(r[5]),
		Firmware:      fmt.Sprintf("%d.%d.%d", r[8], r[7]>>4, r[7]&15),
		WorkMode:      int(r[9] & 7),
		BridgeSupport: int(r[10]),
		Flags:         [5]byte{r[11], r[12], r[13], r[15], r[16]},
	}
}

func (b Base8K) IsBridgeConfig() bool { return b.BridgeSupport&16 != 0 && b.Version >= 6 }

func FeaturesFromFlags(f [5]byte) Features {
	f1, f2, f3, f4, f5 := f[0], f[1], f[2], f[3], f[4]
	ft := Features{
		Scroll:        f1&1 != 0,
		Debounce:      f1&2 != 0,
		MaxAndStep:    f1&8 != 0,
		PollingGears:  f1&16 != 0,
		Profile:       f1&32 != 0,
		RouseOrigin:   f1&64 != 0,
		FPS20K:        f1&128 != 0,
		Sleep:         true,
		LoopDPress:    true,
		PairKey:       f2>>1&1 != 0,
		ProfileSelect: true,
		Angle:         f2>>2&1 != 0,
		DPISeparate:   f3&1 != 0,
		RateSeparate:  f3>>1&1 != 0,
		Rate7Level:    f3&128 != 0,
		Motor:         f4>>2&1 != 0,
		CustomKey:     f4>>1&1 != 0,
		ScrollSustain: f2>>7&1 != 0,
		LODLevel:      f4&16 != 0,
		DynamicDPI:    f4&32 != 0,
		ScrollGuard:   f5&1 != 0,
	}
	for _, t := range []struct {
		bit  uint
		name string
	}{{3, "ALL"}, {5, "LIGHT"}, {6, "MAGNETIC"}} {
		if f2&(1<<t.bit) != 0 {
			ft.TriggerSense = t.name
			break
		}
	}
	return ft
}

func signedAngle(b byte) int {
	if b > 90 {
		return int(b) - 256
	}
	return int(b)
}

func le16At(r []byte, i int) int { return int(r[i+1])<<8 | int(r[i]) }

func ParseConfig8K(r []byte, b Base8K, kcLite bool) *BaseInfo {
	r = pad(r, 63)
	info := &BaseInfo{
		Version: b.Version, VID: b.VID, PID: b.PID, Firmware: b.Firmware, WorkMode: b.WorkMode,
		BridgeSupport: b.BridgeSupport,
		Profile:       int(r[1]),
		ProfileCount:  int(r[50]),
		Sleep:         int(r[18]),
		Debounce:      int(r[17]),
		Wheel:         Wheel{Speed: int(r[27]), Inertia: int(r[28]), SPL: int(r[29])},
		Power:         Power{Value: int(r[19] & 127), State: int(r[19] >> 7)},
	}
	for i := 0; i < 3; i++ {
		info.DPI.Level[i] = int(r[2+i] & 15)
		info.Rate.Level[i] = int(r[2+i] >> 4)
	}
	for i := 0; i < 5; i++ {
		info.DPI.Values = append(info.DPI.Values, le16At(r, 5+2*i))
	}
	info.DPI.Count = int(r[16])
	info.DPI.Max = le16At(r, 40)
	info.DPI.Step = int(r[42])
	if kcLite {
		info.DPI.Step = 100
	} else if info.DPI.Step == 0 {
		info.DPI.Step = 50
	}
	for _, v := range r[43:49] {
		info.Rate.Table = append(info.Rate.Table, int(v))
	}
	info.Rate.Count = int(r[49])
	if info.Rate.Count == 0 {
		info.Rate.Count = 6
		if kcLite {
			info.Rate.Count = 3
		}
	}
	info.Sensor = Sensor{
		LOD:           int(r[15] & 3),
		Ripple:        r[15]>>2&1 != 0,
		AngleSnap:     r[15]>>3&1 != 0,
		MotionSync:    r[15]>>4&1 != 0,
		ScrollReverse: r[15]>>6&1 != 0,
		FPS20K:        r[52]&1 != 0,
		Angle:         signedAngle(r[55]),
	}
	if !kcLite {
		info.Sensor.LODLevel = int(r[61] & 15)
		info.Sensor.LODCount = int(r[61] >> 4)
		info.Colors = [3]int{int(r[57]), int(r[58]), int(r[59])}
	}
	for _, v := range r[30:40] {
		info.DebounceTable = append(info.DebounceTable, int(v))
	}
	w := r[51]
	info.Wake = Wake{
		Key: w>>4&1 != 0, KeySupport: w&1 != 0,
		Scroll: w>>5&1 != 0, ScrollSupport: w&2 != 0,
		Move: w>>6&1 != 0, MoveSupport: w&4 != 0,
		SideScroll: w>>7&1 != 0, SideScrollSupport: w&8 != 0,
	}
	flags := b.Flags
	if kcLite || b.Version < 6 {
		flags = [5]byte{r[26], r[53], r[60], 0, 0}
	}
	info.Features = FeaturesFromFlags(flags)
	if kcLite {
		info.Features.Rate7Level = false
	}
	return info
}

func (m *Mouse) Base8K() (Base8K, error) {
	r, err := m.link.do(m.cmdReport(), m.cmdPayload(2, byte(m.WorkMode)), isCmd(2))
	if err != nil {
		return Base8K{}, err
	}
	return ParseBase8K(r), nil
}

func (m *Mouse) config8K() ([]byte, error) {
	return m.link.do(rep8KLong, long(6), isCmd(6))
}

func (m *Mouse) info8K() (*BaseInfo, error) {
	cfg, err := m.config8K()
	if err != nil {
		return nil, err
	}
	b, err := m.Base8K()
	if err != nil {
		return nil, err
	}
	info := ParseConfig8K(cfg, b, false)
	if info.Features.DPISeparate {
		m.info = info
		if d, err := m.DPIXY(); err == nil {
			mergeXY(&info.DPI, d)
		}
	}
	if info.Features.RateSeparate {
		if list, err := m.PollRateSeparate(); err == nil {
			info.RateList = list
			if m.WorkMode < len(list) {
				cur := list[m.WorkMode]
				info.Rate.Level = [3]int{list[0].Level[0], list[1].Level[0], 0}
				info.Rate.Count, info.Rate.Table = cur.Count, cur.Table
			}
		}
	}
	return info, nil
}

func (m *Mouse) infoKCLite() (*BaseInfo, error) {
	cfg, err := m.config8K()
	if err != nil {
		return nil, err
	}
	b, err := m.Base8K()
	if err != nil {
		return nil, err
	}
	return ParseConfig8K(cfg, b, true), nil
}

func mergeXY(dst *DPI, x DPI) {
	dst.Level, dst.LevelY = x.Level, x.LevelY
	dst.Count, dst.Values, dst.ValuesY, dst.Enable = x.Count, x.Values, x.ValuesY, x.Enable
}

func (m *Mouse) FirmwareVersion() (string, error) {
	switch m.Protocol {
	case Proto1K:
		r, err := m.link.do(rep1KShort, pad([]byte{4}, 20), isCmd(4))
		if err != nil {
			return "", err
		}
		return asciiField(r), nil
	case Proto4K, ProtoNordic:
		return m.version4K(true)
	}
	r, err := m.link.do(rep8KLong, long(4, byte(m.WorkMode)), isCmd(4))
	if err != nil {
		return "", err
	}
	return asciiField(r), nil
}

func asciiField(r []byte) string {
	n := int(r[1])
	if 2+n > len(r) {
		n = len(r) - 2
	}
	var sb strings.Builder
	for _, c := range r[2 : 2+n] {
		if c != 0 {
			sb.WriteByte(c)
		}
	}
	return sb.String()
}

func EncodeDPI8K(d DPI) []byte {
	b := short(0x40, byte(d.Level[0]), byte(d.Level[1]), byte(d.Level[2]))
	for i, v := range d.Values {
		if 4+2*i+1 >= 14 {
			break
		}
		b[4+2*i], b[5+2*i] = byte(v), byte(v>>8)
	}
	b[14] = byte(d.Count)
	return b
}

func EncodeDPIXY(d DPI, v6 bool) []byte {
	b := long(0x48)
	for i := 0; i < 3; i++ {
		if v6 {
			b[1+i] = byte(d.Level[i])
		} else {
			b[1+i] = byte(d.LevelY[i]<<4 | d.Level[i]&15)
		}
	}
	b[4] = byte(d.Count)
	ys := d.ValuesY
	if ys == nil {
		ys = d.Values
	}
	for i := 0; i < 8; i++ {
		if i < len(d.Values) {
			b[5+2*i], b[6+2*i] = byte(d.Values[i]), byte(d.Values[i]>>8)
		}
		if i < len(ys) {
			b[21+2*i], b[22+2*i] = byte(ys[i]), byte(ys[i]>>8)
		}
	}
	if v6 {
		var mask byte
		for i, e := range d.Enable {
			mask |= byte(e&1) << i
		}
		b[37] = mask
	} else {
		for i, e := range d.Enable {
			if i < 8 {
				b[37+i] = byte(e)
			}
		}
	}
	return b
}

func ParseDPIXY(r []byte, v6 bool) DPI {
	r = pad(r, 63)
	var d DPI
	for i := 0; i < 3; i++ {
		d.Level[i] = int(r[1+i] & 15)
		d.LevelY[i] = int(r[1+i] >> 4)
	}
	d.Count = int(r[4])
	n := 5
	if v6 && d.Count > 5 {
		n = d.Count
	}
	for i := 0; i < n && i < 8; i++ {
		d.Values = append(d.Values, le16At(r, 5+2*i))
		d.ValuesY = append(d.ValuesY, le16At(r, 21+2*i))
	}
	if v6 {
		if r[37] != 0 {
			for i := 0; i < 8; i++ {
				d.Enable = append(d.Enable, int(r[37]>>i&1))
			}
		}
	} else {
		for _, v := range r[37:45] {
			d.Enable = append(d.Enable, int(v))
		}
	}
	return d
}

func (m *Mouse) DPIXY() (DPI, error) {
	if err := m.only(Proto8K); err != nil {
		return DPI{}, err
	}
	info, err := m.base()
	if err != nil {
		return DPI{}, err
	}
	r, err := m.link.do(rep8KLong, long(0x49), isCmd(0x49))
	if err != nil {
		return DPI{}, err
	}
	return ParseDPIXY(r, info.Version >= 6), nil
}

func SortDPI(d DPI) DPI {
	type lv struct {
		v, y, en int
		sel      bool
	}
	n := len(d.Values)
	ls := make([]lv, n)
	for i := range ls {
		ls[i] = lv{v: d.Values[i], sel: i == d.Level[0]}
		if i < len(d.ValuesY) {
			ls[i].y = d.ValuesY[i]
		}
		if i < len(d.Enable) {
			ls[i].en = d.Enable[i]
		}
	}
	sort.SliceStable(ls, func(a, b int) bool { return ls[a].v < ls[b].v })
	out := d
	out.Values, out.ValuesY, out.Enable = make([]int, n), make([]int, n), make([]int, n)
	sel := 0
	for i, l := range ls {
		out.Values[i], out.ValuesY[i], out.Enable[i] = l.v, l.y, l.en
		if l.sel {
			sel = i
		}
	}
	out.Level = [3]int{sel, sel, sel}
	out.LevelY = out.Level
	return out
}

func (m *Mouse) SetDPI(d DPI) error {
	switch m.Protocol {
	case Proto1K:
		b := EncodeDPI8K(d)
		_, err := m.link.do(rep1KShort, b, nil)
		return err
	case Proto4K:
		return m.setDPI4K(d)
	case ProtoNordic:
		return m.setDPINordic(d)
	case ProtoKCLite:
		b := EncodeDPI8K(d)
		r, err := m.link.do(rep8KLong, pad(b, 63), ackOr(0x40, 0x40))
		if err != nil {
			return err
		}
		return ackErr(r)
	}
	info, err := m.base()
	if err != nil {
		return err
	}
	if info.Features.DPISeparate {
		r, err := m.link.do(rep8KLong, EncodeDPIXY(d, info.Version >= 6), isAck(0x48))
		if err != nil {
			return err
		}
		return ackErr(r)
	}
	r, err := m.link.do(rep8KShort, EncodeDPI8K(d), ackOr(0x40, 0x40))
	if err != nil {
		return err
	}
	return ackErr(r)
}

func EncodeRate8K(p PollRate) []byte {
	b := short(0x41, byte(p.Level[0]), byte(p.Level[1]))
	for i, v := range p.Table {
		if i < 6 {
			b[3+i] = byte(v)
		}
	}
	b[9] = byte(p.Count)
	return b
}

func EncodeRateSeparate(list []PollRate) []byte {
	b := short(0x4A)
	for i, p := range list {
		if i > 1 {
			break
		}
		b[1+i], b[3+i] = byte(p.Level[0]), byte(p.Count)
		for j := 0; j < 6; j++ {
			if j < len(p.Table) {
				b[5+6*i+j] = byte(p.Table[j])
			}
		}
	}
	return b
}

func ParseRateSeparate(r []byte) []PollRate {
	r = pad(r, 20)
	var out []PollRate
	for i := 0; i < 2; i++ {
		p := PollRate{Count: int(r[3+i])}
		p.Level[0] = int(r[1+i])
		for _, v := range r[5+6*i : 11+6*i] {
			p.Table = append(p.Table, int(v))
		}
		out = append(out, p)
	}
	return out
}

func (m *Mouse) PollRateSeparate() ([]PollRate, error) {
	switch m.Protocol {
	case Proto8K:
		r, err := m.link.do(rep8KShort, short(0x4B), isCmd(0x4B))
		if err != nil {
			return nil, err
		}
		return ParseRateSeparate(r), nil
	case ProtoNordic:
		info, err := m.base()
		if err != nil {
			return nil, err
		}
		return info.RateList, nil
	}
	return nil, ErrUnsupported
}

func SortRate(p PollRate) PollRate {
	n := min(p.Count, len(p.Table))
	lvl := min(p.Level[0], n-1)
	type e struct{ v, i int }
	es := make([]e, n)
	for i := range es {
		es[i] = e{p.Table[i], i}
	}
	hz := func(v int) int {
		if v >= 0 && v < len(RateHz) {
			return RateHz[v]
		}
		return 0
	}
	sort.SliceStable(es, func(a, b int) bool { return hz(es[a].v) < hz(es[b].v) })
	out := p
	out.Table = append([]int(nil), p.Table...)
	for i, x := range es {
		out.Table[i] = x.v
		if x.i == lvl {
			out.Level = [3]int{i, i, i}
		}
	}
	return out
}

func (m *Mouse) SetPollRate(list ...PollRate) error {
	if len(list) == 0 {
		return fmt.Errorf("no polling rate given")
	}
	p := list[0]
	switch m.Protocol {
	case Proto1K:
		b := short(0x41)
		lvl := byte(min(p.Level[0], 2))
		b[1], b[2] = lvl, lvl
		for i, v := range p.Table {
			if 3+i < 20 {
				b[3+i] = byte(v)
			}
		}
		_, err := m.link.do(rep1KShort, b, nil)
		return err
	case Proto4K:
		return m.setRate4K(p)
	case ProtoNordic:
		return m.setRateNordic(list)
	case ProtoKCLite:
		b := EncodeRate8K(p)
		b[2], b[9] = b[1], byte(min(p.Count, 3))
		r, err := m.link.do(rep8KLong, pad(b, 63), ackOr(0x41, 0x41))
		if err != nil {
			return err
		}
		return ackErr(r)
	}
	info, err := m.base()
	if err != nil {
		return err
	}
	var b []byte
	if info.Features.RateSeparate {
		b = EncodeRateSeparate(list)
	} else {
		b = EncodeRate8K(p)
		b[2] = b[1]
	}
	r, err := m.link.do(rep8KShort, b, ackOr(b[0], 0x41))
	if err != nil {
		return err
	}
	return ackErr(r)
}

func onOff(b bool) byte {
	if b {
		return 1
	}
	return 2
}

func EncodeSensor8K(s Sensor, kcLite bool) []byte {
	lod := byte(s.LOD)
	if kcLite && lod == 0 {
		lod = 1
	}
	b := []byte{0x42, lod, onOff(s.Ripple), onOff(s.AngleSnap), onOff(s.MotionSync), 0, bit(s.ScrollReverse) + 1, 0, bit(s.FPS20K) + 1}
	if kcLite {
		return long(b...)
	}
	b = append(b, 0, 0, byte(s.LODLevel))
	return short(b...)
}

func EncodeAngle8K(enable bool, angle int, lodLevel bool) []byte {
	b := short(0x42)
	if enable {
		b[9] = 2
	}
	b[10] = byte(int8(angle))
	if lodLevel {
		b[11] = 255
	}
	return b
}

func (m *Mouse) SetSensor(s Sensor) error {
	switch m.Protocol {
	case Proto1K:
		b := short(0x42, byte(s.LOD), onOff(s.Ripple), onOff(s.AngleSnap), onOff(s.MotionSync), 0, bit(s.ScrollReverse)+1)
		_, err := m.link.do(rep1KShort, b, nil)
		return err
	case Proto4K:
		return m.setSensor4K(s)
	case ProtoNordic:
		return m.setSensorNordic(s)
	case ProtoKCLite:
		r, err := m.link.do(rep8KLong, EncodeSensor8K(s, true), isAck(0x42))
		if err != nil {
			return err
		}
		return ackErr(r)
	}
	r, err := m.link.do(rep8KShort, EncodeSensor8K(s, false), isAck(0x42))
	if err != nil {
		return err
	}
	return ackErr(r)
}

func (m *Mouse) SetAngle(enable bool, angle int) error {
	switch m.Protocol {
	case Proto1K, Proto4K:
		return ErrUnsupported
	case ProtoNordic:
		return m.setAngleNordic(angle)
	}
	info, err := m.base()
	if err != nil {
		return err
	}
	r, err := m.link.do(m.cmdReport(), pad(EncodeAngle8K(enable, angle, info.Features.LODLevel), len(m.cmdPayload())), isAck(0x42))
	if err != nil {
		return err
	}
	return ackErr(r)
}

func (m *Mouse) SetDebounce(v int) error {
	switch m.Protocol {
	case Proto1K:
		_, err := m.link.do(rep1KShort, short(0x43, byte(v)), nil)
		return err
	case Proto4K:
		return m.setDebounce4K(v)
	case ProtoNordic:
		return m.setSystemNordic(func(s *NordicSystem) { s.Debounce = v })
	}
	return m.set8K(0x43, byte(v))
}

func (m *Mouse) SetKeyDebounce(key, v int) error {
	if m.Protocol != Proto8K && m.Protocol != ProtoKCLite {
		return ErrUnsupported
	}
	return m.set8K(0x43, byte(v), 17, byte(key), byte(v))
}

func (m *Mouse) Sleep() (int, error) {
	switch m.Protocol {
	case Proto8K, ProtoKCLite:
		r, err := m.get8K(isCmd(0x0A), 0x0A, 2)
		if err != nil {
			return 0, err
		}
		return int(r[2]), nil
	case ProtoNordic:
		info, err := m.base()
		if err != nil {
			return 0, err
		}
		return info.Sleep / 60, nil
	}
	return 0, ErrUnsupported
}

func (m *Mouse) SetSleep(minutes int) error {
	switch m.Protocol {
	case Proto8K, ProtoKCLite:
		t := byte(minutes)
		if t == 0 {
			t = 255
		}
		return m.set8K(0x0A, 1, t)
	case ProtoNordic:
		return m.setSystemNordic(func(s *NordicSystem) { s.Sleep, s.BLESleep = 60*minutes, 60*minutes })
	}
	return ErrUnsupported
}

func defaultPairMask(mask int) int {
	if mask == 0 {
		return 1 | 8
	}
	return mask
}

func (m *Mouse) PairKey() (PairKey, error) {
	switch m.Protocol {
	case Proto1K:
		r, err := m.link.do(rep1KShort, short(0x36), isCmd(0x36))
		if err != nil {
			return PairKey{}, err
		}
		return PairKey{Mask: defaultPairMask(int(r[1])), Time: int(r[2])}, nil
	case Proto4K:
		r, err := m.link.do(0, frame4K(pkt4K(4, 0, 0x81, 1), m.WorkMode), match4K(4, 1))
		if err != nil {
			return PairKey{}, err
		}
		return PairKey{Mask: defaultPairMask(int(r[49])), Time: int(r[50])}, nil
	case ProtoKCLite:
		return PairKey{}, ErrUnsupported
	}
	r, err := m.link.do(rep8KShort, short(0x0B, 2), isCmd(0x0B))
	if err != nil {
		return PairKey{}, err
	}
	return PairKey{Mask: defaultPairMask(int(r[2])), Time: int(r[3])}, nil
}

func PairKeyLabels(vpid uint32) []string {
	if vpid == 875876436 {
		return []string{"left", "right", "middle", "forward", "backward"}
	}
	return []string{"left", "middle", "right", "forward", "backward"}
}

func (m *Mouse) SetPairKey(p PairKey) error {
	mask := byte(p.Mask)
	if mask == 0 {
		mask = 17
	}
	switch m.Protocol {
	case Proto1K:
		_, err := m.link.do(rep1KShort, short(0x46, mask, byte(p.Time)), nil)
		return err
	case Proto4K:
		return m.setPairKey4K(int(mask))
	case ProtoKCLite:
		return ErrUnsupported
	}
	return m.set8K(0x0B, 1, mask, byte(p.Time))
}

func (m *Mouse) Light() (Light, error) {
	switch m.Protocol {
	case Proto1K:
		return m.light1K()
	case Proto4K:
		return Light{}, ErrUnsupported
	}
	r, err := m.link.do(rep8KShort, short(0x23), isCmd(0x21))
	if err != nil {
		return Light{}, err
	}
	return Light{Mode: int(r[1]), Brightness: int(r[2]), Speed: int(r[3]), RGB: [3]byte{r[4], r[5], r[6]}}, nil
}

func (m *Mouse) SetLight(l Light) error {
	switch m.Protocol {
	case Proto1K:
		return m.setLight1K(l)
	case Proto4K:
		return ErrUnsupported
	}
	return m.fire8K(rep8KShort, short(0x24, byte(l.Mode), byte(l.Brightness), byte(l.Speed), l.RGB[0], l.RGB[1], l.RGB[2]))
}

func (m *Mouse) Indication() (int, error) {
	if err := m.only(Proto8K); err != nil {
		return 0, err
	}
	r, err := m.link.do(rep8KShort, short(0x26, 0), isCmd(0x26))
	if err != nil {
		return 0, err
	}
	return int(r[2]), nil
}

func (m *Mouse) SetIndication(v int) error {
	if err := m.only(Proto8K); err != nil {
		return err
	}
	_, err := m.link.do(rep8KShort, short(0x26, 1, byte(v)), func(r []byte) bool {
		return (r[0] == 0x26 && r[1] == 1) || (r[0] == ack8K && r[2] == 0x26)
	})
	return err
}

func (m *Mouse) Appearance() ([3]int, error) {
	if err := m.only(Proto8K); err != nil {
		return [3]int{}, err
	}
	r, err := m.config8K()
	if err != nil {
		return [3]int{}, err
	}
	return [3]int{int(r[57]), int(r[58]), int(r[59])}, nil
}

func (m *Mouse) SetAppearance(c [3]int) error {
	if err := m.only(Proto8K); err != nil {
		return err
	}
	if err := m.fire8K(rep8KShort, short(0x08, byte(c[0]), byte(c[1]), byte(c[2]))); err != nil {
		return err
	}
	if m.info != nil {
		m.info.Colors[0] = c[0]
	}
	return nil
}

func (m *Mouse) SetWheel(w Wheel) error {
	if err := m.only(Proto8K); err != nil {
		return err
	}
	return m.fire8K(rep8KShort, short(0x45, byte(w.Speed), byte(w.Inertia), byte(w.SPL)))
}

func (m *Mouse) SetProfile(profile, x int) error {
	switch m.Protocol {
	case Proto1K:
		return ErrUnsupported
	case Proto4K:
		return m.setProfile4K(profile, 1)
	case ProtoNordic:
		return m.setProfile4K(profile, 2)
	}
	r, err := m.link.do(m.cmdReport(), m.cmdPayload(0x0E, byte(profile), byte(x)), func(r []byte) bool {
		return r[0] == ack8K && r[1] == 0 && r[2] == 0x0E
	})
	if err != nil {
		return err
	}
	return ackErr(r)
}

func EncodeReset8K(r Reset, kcLite bool) []byte {
	m1, m2 := r.mask1(), r.mask2()
	if kcLite {
		m1 &= 63
	}
	if r.All {
		m1 = 255
	}
	if !r.PerProfile {
		return []byte{0x0F, m1}
	}
	if kcLite {
		return []byte{0x0F, 0, byte(r.ProfileSlot), m1}
	}
	return []byte{0x0F, 0, byte(r.ProfileSlot), m1, m2}
}

func (m *Mouse) Reset(r Reset) error {
	switch m.Protocol {
	case Proto1K:
		b := short(0x0B, 170)
		if !r.All {
			b[1], b[2] = 1, r.mask1()&15
		}
		_, err := m.link.do(rep1KShort, b, nil)
		return err
	case Proto4K, ProtoNordic:
		return m.reset4K(r)
	}
	return m.set8K(EncodeReset8K(r, m.Protocol == ProtoKCLite)...)
}

func ParseBonds(r []byte) Bonds {
	b := Bonds{Active: -1}
	n := int(r[1])
	for i := 0; i < n && 6+5*i < len(r); i++ {
		o := 2 + 5*i
		s := Slot{VID: uint16(r[o+1])<<8 | uint16(r[o]), PID: uint16(r[o+3])<<8 | uint16(r[o+2]), State: int(r[o+4])}
		b.Slots = append(b.Slots, s)
		if b.Active < 0 && s.State == 1 {
			b.Active = i
		}
	}
	return b
}

func (m *Mouse) Bonds() (Bonds, error) {
	switch m.Protocol {
	case Proto1K:
		r, err := m.link.do(rep1KShort, short(3), isCmd(3))
		if err != nil {
			return Bonds{}, err
		}
		return ParseBonds(r), nil
	case Proto4K:
		return m.bonds4K()
	case ProtoNordic:
		return m.bondsNordic()
	}
	r, err := m.get8K(isCmd(3), 3)
	if err != nil {
		return Bonds{}, err
	}
	return ParseBonds(r), nil
}

func (m *Mouse) packedKeyIndexes() ([]int, error) {
	r, err := m.link.do(rep8KLong, long(0x61), isCmd(0x61))
	if err != nil {
		return nil, err
	}
	return ParsePackedKeys(r), nil
}

func ParsePackedKeys(r []byte) []int {
	var out []int
	n := int(r[1])
	rest := r[2:]
	for i := 0; i < n && len(rest) > 0; i++ {
		out = append(out, int(rest[0]&31))
		step := 2 + int(rest[0]>>5)
		if step > len(rest) {
			break
		}
		rest = rest[step:]
	}
	return out
}

func (m *Mouse) Keys(indexes []int, fn bool) ([]Key, error) {
	switch m.Protocol {
	case Proto1K:
		return m.keys1K()
	case Proto4K, ProtoNordic:
		return m.keys4K(indexes)
	}
	var want []int
	if fn {
		want = indexes
	} else {
		for _, i := range indexes {
			if i > 4 {
				want = append(want, i)
			}
		}
		packed, err := m.packedKeyIndexes()
		if err != nil {
			return nil, err
		}
		want = append(want, packed...)
	}
	var out []Key
	seen := map[int]bool{}
	for _, i := range want {
		if seen[i] {
			continue
		}
		seen[i] = true
		k, err := m.Key(i, fn)
		if err != nil {
			return out, err
		}
		out = append(out, k)
	}
	sort.Slice(out, func(a, b int) bool { return out[a].Index < out[b].Index })
	return out, nil
}

func (m *Mouse) Key(index int, fn bool) (Key, error) {
	switch m.Protocol {
	case Proto1K:
		return m.key1K(index)
	case Proto4K, ProtoNordic:
		return m.key4K(index)
	}
	cmd := byte(0x62)
	if fn {
		cmd = 0x66
	}
	r, err := m.link.do(rep8KLong, long(cmd, byte(index)), func(r []byte) bool { return r[0] == cmd && int(r[1]) == index })
	if err != nil {
		return Key{}, err
	}
	return Key{Index: index, Action: Decode8KKey(m.Protocol, r[3], r[4:])}, nil
}

func EncodeKey8K(index int, fn bool, a KeyAction) []byte {
	cmd := byte(0x52)
	if fn {
		cmd = 0x56
	}
	b := long(cmd, byte(index), 0, byte(a.Type))
	copy(b[4:], a.Data)
	return b
}

func (m *Mouse) SetKey(index int, fn bool, a KeyAction) error {
	switch m.Protocol {
	case Proto1K:
		return m.setKey1K(index, a)
	case Proto4K, ProtoNordic:
		return m.setKey4K(index, a)
	}
	b := EncodeKey8K(index, fn, a)
	r, err := m.link.do(rep8KLong, b, func(r []byte) bool { return r[0] == ack8K && r[1] == 0 && r[2] == b[0] })
	if err != nil {
		return err
	}
	return ackErr(r)
}

func (m *Mouse) SetMacro(mc Macro) error {
	switch m.Protocol {
	case Proto1K:
		frames, err := encodeMacro1K(mc)
		if err != nil {
			return err
		}
		for _, f := range frames {
			if _, err := m.link.do(rep1KLong, f, nil); err != nil {
				return err
			}
		}
		return nil
	case Proto4K:
		return m.setMacro4K(mc)
	case ProtoNordic:
		return fmt.Errorf("8k_nordic stores all macros at once, use SetMacros: %w", ErrUnsupported)
	case ProtoKCLite:
		frames, err := encodeMacroKCLite(mc)
		if err != nil {
			return err
		}
		for _, f := range frames {
			if _, err := m.link.do(rep8KLong, f, ackOr(0x54, 0x54)); err != nil {
				return err
			}
		}
		return nil
	}
	frames, chunked, err := encodeMacro8K(mc)
	if err != nil {
		return err
	}
	match := ackOr(0x54, 0x54)
	if chunked {
		match = isCmd(0x72)
	}
	for _, f := range frames {
		if _, err := m.link.do(rep8KLong, f, match); err != nil {
			return err
		}
	}
	return nil
}

func (m *Mouse) MacroData(index int) ([]byte, error) {
	if err := m.only(Proto8K); err != nil {
		return nil, err
	}
	match := func(r []byte) bool { return r[0] == 0x64 || r[0] == 0x71 }
	reps, err := m.link.doStream(rep8KLong, long(0x64, byte(index)), match, func(r []byte) bool {
		return r[0] == 0x64 || r[1]&1 == 0
	})
	if err != nil {
		return nil, err
	}
	var data []byte
	for _, r := range reps {
		if r[0] == 0x64 {
			n := le16At(r, 3)
			return append(data, r[5:min(len(r), 5+n)]...), nil
		}
		data = append(data, r[3:min(len(r), 3+int(r[2]))]...)
	}
	return data, nil
}

func (m *Mouse) Macro(index int) (Macro, error) {
	d, err := m.MacroData(index)
	if err != nil {
		return Macro{}, err
	}
	if len(d) > 5 && d[0] == 0x54 {
		d = d[5:]
	}
	return ParseMacroBody(index, d), nil
}

func ParseMacroBody(index int, d []byte) Macro {
	d = pad(d, max(len(d), 6))
	loop := int(d[2])<<8 | int(d[1])
	return Macro{
		Index:    index,
		LoopMode: LoopMode(loop >> 13),
		LoopNum:  loop & 0x1FFF,
		Delay:    int(d[4])<<8 | int(d[3]),
		Actions:  ParseMacroActions(d[6:]),
	}
}

func ParseHE(r []byte) []HE {
	r = pad(r, 63)
	var out []HE
	for i := 0; i < int(r[1]); i++ {
		o := 22 * i
		if 23+o >= len(r) {
			break
		}
		h := HE{
			Index:        int(r[2+o]),
			DeadBand:     [2]int{int(r[3+o]), int(r[4+o])},
			PercentPoint: [2]int{int(r[5+o]), int(r[6+o])},
			ScalePoint:   [2]int{le16At(r, 7+o), le16At(r, 9+o)},
			PercentValue: int(r[11+o]),
			ScaleValue:   le16At(r, 12+o),
			TriggerMode:  int(r[14+o] & 15),
			RT:           int(r[14+o] >> 4),
			RTValue:      [2]int{le16At(r, 15+o), le16At(r, 17+o)},
			ADCFlag:      int(r[19+o]),
		}
		switch h.ADCFlag {
		case 1:
			h.ADC = [2]int{le16At(r, 20+o), le16At(r, 22+o)}
		case 2:
			h.IRTrigger = int(r[20+o])
		}
		out = append(out, h)
	}
	return out
}

func EncodeHE(hs []HE) []byte {
	b := long(0x55, byte(len(hs)))
	for i, h := range hs {
		o := 22 * i
		if 19+o > 63 {
			break
		}
		b[2+o], b[3+o], b[4+o] = byte(h.Index), byte(h.DeadBand[0]), byte(h.DeadBand[1])
		b[5+o], b[6+o] = byte(h.PercentPoint[0]), byte(h.PercentPoint[1])
		b[7+o], b[8+o] = byte(h.ScalePoint[0]), byte(h.ScalePoint[0]>>8)
		b[9+o], b[10+o] = byte(h.ScalePoint[1]), byte(h.ScalePoint[1]>>8)
		b[11+o] = byte(h.PercentValue)
		b[12+o], b[13+o] = byte(h.ScaleValue), byte(h.ScaleValue>>8)
		b[14+o] = byte(h.RT<<4 | h.TriggerMode&15)
		b[15+o], b[16+o] = byte(h.RTValue[0]), byte(h.RTValue[0]>>8)
		b[17+o], b[18+o] = byte(h.RTValue[1]), byte(h.RTValue[1]>>8)
	}
	return b
}

func (m *Mouse) HE() ([]HE, error) {
	if m.Protocol == Proto1K || m.Protocol == Proto4K {
		return nil, ErrUnsupported
	}
	r, err := m.link.do(rep8KLong, long(0x65), isCmd(0x65))
	if err != nil {
		return nil, err
	}
	return ParseHE(r), nil
}

func (m *Mouse) SetHE(hs []HE) error {
	if m.Protocol == Proto1K || m.Protocol == Proto4K {
		return ErrUnsupported
	}
	r, err := m.link.do(rep8KLong, EncodeHE(hs), isAck(0x55))
	if err != nil {
		return err
	}
	return ackErr(r)
}

func (m *Mouse) Motor() (Motor, error) {
	if err := m.only(Proto8K); err != nil {
		return Motor{}, err
	}
	r, err := m.link.do(rep8KShort, short(0x69), isCmd(0x69))
	if err != nil {
		return Motor{}, err
	}
	mo := Motor{LevelTotal: int(r[1]), LevelCount: int(r[2]), Level: [2][2]int{{int(r[3]), int(r[4])}, {int(r[5]), int(r[6])}}}
	if mo.LevelCount == 0 {
		mo.LevelCount = mo.LevelTotal
	}
	return mo, nil
}

func (m *Mouse) SetMotor(mo Motor) error {
	if err := m.only(Proto8K); err != nil {
		return err
	}
	n := mo.LevelCount
	if n == 0 {
		n = 6
	}
	return m.set8K(0x59, byte(n), byte(mo.Level[0][0]), byte(mo.Level[0][1]), byte(mo.Level[1][0]), byte(mo.Level[1][1]))
}

func (m *Mouse) ScrollGuard(profile int) (ScrollGuard, error) {
	if err := m.only(Proto8K); err != nil {
		return ScrollGuard{}, err
	}
	r, err := m.link.do(rep8KShort, short(0x6A, byte(profile)), isCmd(0x6A))
	if err != nil {
		return ScrollGuard{}, err
	}
	return ScrollGuard{Profile: profile, On: r[2] == 3, Time: le16At(r, 3)}, nil
}

func (m *Mouse) SetScrollGuard(g ScrollGuard) error {
	if err := m.only(Proto8K); err != nil {
		return err
	}
	t := g.Time
	if t == 0 {
		t = 500
	}
	var on byte
	if g.On {
		on = 3
	}
	return m.set8K(0x5A, byte(g.Profile), on, byte(t), byte(t>>8), byte(t), byte(t>>8))
}

func ParseDynamicDPI(r []byte) DynamicDPI {
	r = pad(r, 63)
	d := DynamicDPI{Profile: int(r[1]), Enabled: r[2]&1 != 0, Mode: int(r[3])}
	for i := 0; i < int(r[5]) && 8+4*i < 63; i++ {
		d.Points = append(d.Points, DynamicDPIPoint{Speed: le16At(r, 6+4*i), Gain: int(r[8+4*i])})
	}
	return d
}

func EncodeDynamicDPI(d DynamicDPI) []byte {
	b := long(0x4E, byte(d.Profile), bit(d.Enabled), byte(d.Mode), 0, byte(len(d.Points)))
	for i, p := range d.Points {
		if 8+4*i >= 63 {
			break
		}
		b[6+4*i], b[7+4*i], b[8+4*i] = byte(p.Speed), byte(p.Speed>>8), byte(p.Gain)
	}
	return b
}

func (m *Mouse) DynamicDPI(profile int) (DynamicDPI, error) {
	if err := m.only(Proto8K); err != nil {
		return DynamicDPI{}, err
	}
	r, err := m.link.do(rep8KLong, long(0x4F, byte(profile)), func(r []byte) bool { return r[0] == 0x4F && int(r[1]) == profile })
	if err != nil {
		return DynamicDPI{}, err
	}
	return ParseDynamicDPI(r), nil
}

func (m *Mouse) SetDynamicDPI(d DynamicDPI) error {
	if err := m.only(Proto8K); err != nil {
		return err
	}
	return m.fire8K(rep8KLong, EncodeDynamicDPI(d))
}

func (m *Mouse) WatchSpeed() error {
	if err := m.only(Proto8K); err != nil {
		return err
	}
	return m.link.send(rep8KShort, short(0xAA))
}
