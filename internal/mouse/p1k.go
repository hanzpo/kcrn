package mouse

import "fmt"

const (
	rep1KShort byte = 0x51
	rep1KLong  byte = 0x52
)

func Parse1KInfo(r []byte) Base8K {
	r = pad(r, 20)
	return Base8K{
		Version:  int(r[2])<<8 | int(r[1]),
		VID:      uint16(r[4])<<8 | uint16(r[3]),
		PID:      uint16(r[6])<<8 | uint16(r[5]),
		Firmware: fmt.Sprintf("%d.%d.%d", r[8], r[7]>>4, r[7]&15),
		WorkMode: int(r[9] & 7),
	}
}

func Parse1KConfig(r []byte, b Base8K, info6 []byte) *BaseInfo {
	r = pad(r, 20)
	info6 = pad(info6, 20)
	info := &BaseInfo{
		Version: b.Version, VID: b.VID, PID: b.PID, Firmware: b.Firmware, WorkMode: b.WorkMode,
		Profile:  int(r[1]),
		Debounce: int(r[17]),
		Power:    Power{Value: int(info6[10]), State: int(info6[11] & 3)},
	}
	for i := 0; i < 3; i++ {
		info.DPI.Level[i] = int(r[2+i] & 15)
		info.Rate.Level[i] = int(r[2+i] >> 4)
	}
	for i := 0; i < 5; i++ {
		info.DPI.Values = append(info.DPI.Values, le16At(r, 5+2*i))
	}
	info.DPI.Count = int(r[16])
	info.DPI.Step = 50
	info.Rate.Table = []int{0, 1, 2}
	info.Rate.Count = 3
	info.Sensor = Sensor{
		LOD:           int(r[15] & 3),
		Ripple:        r[15]&4 != 0,
		AngleSnap:     r[15]&8 != 0,
		MotionSync:    r[15]&16 != 0,
		ScrollReverse: r[15]&64 != 0,
	}
	info.Features = Features{Sleep: false, LoopDPress: info6[13]&1 != 0, PairKey: true, Debounce: true}
	return info
}

func (m *Mouse) info1K() (*BaseInfo, error) {
	r6, err := m.link.do(rep1KShort, short(6), isCmd(6))
	if err != nil {
		return nil, err
	}
	r7, err := m.link.do(rep1KShort, short(7), isCmd(7))
	if err != nil {
		return nil, err
	}
	return Parse1KConfig(r7, Parse1KInfo(r6), r6), nil
}

func (m *Mouse) light1K() (Light, error) {
	r, err := m.link.do(rep1KShort, short(0x12), isCmd(0x12))
	if err != nil {
		return Light{}, err
	}
	mode := r[3]
	r, err = m.link.do(rep1KShort, short(0x18, mode), isCmd(0x18))
	if err != nil {
		return Light{}, err
	}
	return Light{Mode: int(mode), RGB: [3]byte{r[2], r[3], r[4]}, Brightness: int(r[5]), Speed: int(r[6])}, nil
}

func Encode1KLight(l Light, part int) []byte {
	switch part {
	case 1:
		return short(0x22, 1, byte(l.Mode))
	case 2:
		return short(0x23, 1, byte(l.Mode), byte(l.Brightness))
	case 3:
		return short(0x27, 1, byte(l.Mode), byte(l.Speed))
	}
	return short(0x28, 1, byte(l.Mode), l.RGB[0], l.RGB[1], l.RGB[2])
}

func (m *Mouse) setLight1K(l Light) error {
	for part := 1; part <= 4; part++ {
		if _, err := m.link.do(rep1KShort, Encode1KLight(l, part), nil); err != nil {
			return err
		}
	}
	return nil
}

func Parse1KKeyTypes(r []byte) map[int]FunType {
	r = pad(r, 64)
	out := map[int]FunType{}
	for i := 0; i < 8; i++ {
		out[i] = FunType(r[1+i])
	}
	for i := 0; i < 7; i++ {
		out[8+i] = FunType(r[33+i])
	}
	return out
}

func (m *Mouse) keys1K() ([]Key, error) {
	r, err := m.link.do(rep1KLong, pad([]byte{0x61}, 64), isCmd(0x61))
	if err != nil {
		return nil, err
	}
	types := Parse1KKeyTypes(r)
	var out []Key
	for i := 0; i < 15; i++ {
		if types[i] == FunRemove {
			continue
		}
		k, err := m.key1K(i)
		if err != nil {
			return out, err
		}
		out = append(out, k)
	}
	return out, nil
}

func (m *Mouse) key1K(index int) (Key, error) {
	r, err := m.link.do(rep1KLong, pad([]byte{0x62, byte(index)}, 64), isCmd(0x62))
	if err != nil {
		return Key{}, err
	}
	return Key{Index: index, Action: Decode8KKey(Proto1K, r[3], r[4:])}, nil
}

func (m *Mouse) setKey1K(index int, a KeyAction) error {
	b := pad([]byte{0x52, byte(index), 0, byte(a.Type)}, 64)
	copy(b[4:], a.Data)
	_, err := m.link.do(rep1KLong, b, nil)
	return err
}
