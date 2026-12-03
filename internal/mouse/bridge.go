package mouse

import "sort"

func (m *Mouse) BridgeKeys() ([]Key, error) {
	if err := m.only(Proto8K); err != nil {
		return nil, err
	}
	r, err := m.link.do(rep8KLong, long(0x32), isCmd(0x32))
	if err != nil {
		return nil, err
	}
	var out []Key
	for _, i := range ParsePackedKeys(r) {
		k, err := m.BridgeKey(i)
		if err != nil {
			return out, err
		}
		out = append(out, k)
	}
	sort.Slice(out, func(a, b int) bool { return out[a].Index < out[b].Index })
	return out, nil
}

func (m *Mouse) BridgeKey(index int) (Key, error) {
	if err := m.only(Proto8K); err != nil {
		return Key{}, err
	}
	r, err := m.link.do(rep8KLong, long(0x31, byte(index)), func(r []byte) bool { return r[0] == 0x31 && int(r[1]) == index })
	if err != nil {
		return Key{}, err
	}
	return Key{Index: index, Action: Decode8KKey(Proto8K, r[3], r[4:])}, nil
}

func EncodeBridgeKey(index int, a KeyAction) []byte {
	b := long(0x30, byte(index), 0, byte(a.Type))
	copy(b[4:], a.Data)
	return b
}

func (m *Mouse) SetBridgeKey(index int, a KeyAction) error {
	if err := m.only(Proto8K); err != nil {
		return err
	}
	r, err := m.link.do(rep8KLong, EncodeBridgeKey(index, a), isAck(0x30))
	if err != nil {
		return err
	}
	return ackErr(r)
}

func (m *Mouse) RecoverBridgeKeys(indexes []int) error {
	for _, i := range indexes {
		if err := m.SetBridgeKey(i, RemoveKey()); err != nil {
			return err
		}
	}
	return nil
}

func (m *Mouse) BridgeLight(target int) (Light, error) {
	if err := m.only(Proto8K); err != nil {
		return Light{}, err
	}
	r, err := m.link.do(rep8KShort, short(0x20, byte(target)), func(r []byte) bool { return r[0] == 0x20 && int(r[1]) == target })
	if err != nil {
		return Light{}, err
	}
	return Light{Mode: int(r[4]), Brightness: int(r[5]), Speed: int(r[6]), RGB: [3]byte{r[7], r[8], r[9]}}, nil
}

func (m *Mouse) SetBridgeLight(target int, l Light) error {
	if err := m.only(Proto8K); err != nil {
		return err
	}
	return m.fire8K(rep8KShort, short(0x24, byte(target), byte(l.Mode), byte(l.Brightness), byte(l.Speed), l.RGB[0], l.RGB[1], l.RGB[2]))
}

func (m *Mouse) ChargeIndicator(target int) (int, error) {
	if err := m.only(Proto8K); err != nil {
		return 0, err
	}
	r, err := m.link.do(rep8KShort, short(0x2A, byte(target)), func(r []byte) bool { return r[0] == 0x2A && int(r[1]) == target })
	if err != nil {
		return 0, err
	}
	return int(r[4]), nil
}

func (m *Mouse) SetChargeIndicator(target, v int) error {
	if err := m.only(Proto8K); err != nil {
		return err
	}
	return m.set8K(0x2B, byte(target), 0, 0, byte(v))
}
