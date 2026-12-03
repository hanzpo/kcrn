package emu

import "errors"

var errClosed = errors.New("emulated device closed")

func (k *Keyboard) EnableHE(version byte) {
	per, dks := 4, 19
	if version >= 5 {
		per, dks = 7, 21
	}
	size := per + k.Rows*k.Cols*per + 20*dks + 20*3 + 30 + 2
	h := &HEState{Version: version, Features: 0x0F, Total: 3, Unit: 0, Profiles: make([][]byte, 3),
		Curve: [8]byte{0, 0, 10, 31, 30, 95, 40, 127}, Travel: map[[2]int]int{}}
	if version >= 5 {
		h.Unit = 2
	}
	for p := range h.Profiles {
		h.Profiles[p] = make([]byte, size)
		if version >= 5 {
			k.encodeKey(h, p, 0, 0, 200, 40, 40, 0, 0)
		} else {
			k.encodeKey(h, p, 0, 0, 20, 4, 4, 0, 0)
		}
		for r := 0; r < k.Rows; r++ {
			for c := 0; c < k.Cols; c++ {
				k.encodeKey(h, p, per+(r*k.Cols+c)*per, 0, 0, 0, 0, 0, 0)
			}
		}
		name := []rune("Profile " + string(rune('1'+p)))
		off := size - 32
		for i, ch := range name {
			h.Profiles[p][off+2*i] = byte(ch >> 8)
			h.Profiles[p][off+2*i+1] = byte(ch)
		}
	}
	k.HE = h
}

func (k *Keyboard) encodeKey(h *HEState, p, off, mode, act, rtp, rtr, adv, idx int) {
	b := h.Profiles[p][off:]
	if h.Version >= 5 {
		v := uint64(mode&3) | uint64(act&0x3FFF)<<2 | uint64(rtp&0x3FFF)<<16 | uint64(rtr&0x3FFF)<<30 | uint64(adv&0xF)<<44
		for i := 0; i < 6; i++ {
			b[i] = byte(v >> (8 * i))
		}
		b[6] = byte(idx)
		return
	}
	v := uint32(mode&3) | uint32(act&63)<<2 | uint32(rtp&63)<<8 | uint32(rtr&63)<<14 | uint32(adv&0xF)<<20 | uint32(idx&0xFF)<<24
	for i := 0; i < 4; i++ {
		b[i] = byte(v >> (8 * i))
	}
}

func (k *Keyboard) he(r []byte) []byte {
	h := k.HE
	per := 4
	if h.Version >= 5 {
		per = 7
	}
	switch r[1] {
	case 0x01:
		r[2], r[4] = h.Version, h.Features
	case 0x10:
		size := len(h.Profiles[0])
		r[2], r[3], r[4], r[5], r[6], r[7], r[8] = h.Current, h.Total, byte(size), byte(size>>8), 20, 20, h.Unit
	case 0x11:
		h.Current = r[2]
		r[2] = 0
	case 0x12:
		p, off, n := int(r[2]), int(r[3])|int(r[4])<<8, int(r[5])
		for i := 0; i < n && off+i < len(h.Profiles[p]); i++ {
			r[6+i] = h.Profiles[p][off+i]
		}
	case 0x13:
		p, n := int(r[2]), int(r[3])
		off := len(h.Profiles[p]) - 32
		for i := 0; i < 30; i++ {
			h.Profiles[p][off+i] = 0
		}
		copy(h.Profiles[p][off:off+n], r[4:4+n])
		r[2] = 0
	case 0x14:
		p, mode := int(r[2]), int(r[3])
		var act, rtp, rtr, all int
		var mask []byte
		if h.Version >= 5 {
			act, rtp, rtr, all = int(le16(r[4:])), int(le16(r[6:])), int(le16(r[8:])), int(r[10])
			mask = r[11:]
		} else {
			act, rtp, rtr, all = int(r[4]), int(r[5]), int(r[6]), int(r[7])
			mask = r[8:]
		}
		if all == 1 {
			k.encodeKey(h, p, 0, mode, act, rtp, rtr, 0, 0)
		} else {
			for row := 0; row < k.Rows; row++ {
				for col := 0; col < k.Cols; col++ {
					if mask[row*3+col/8]&(1<<(col%8)) != 0 {
						k.encodeKey(h, p, per+(row*k.Cols+col)*per, mode, act, rtp, rtr, 0, 0)
					}
				}
			}
		}
		r[2] = 0
	case 0x15:
		p, adv, row, col, idx := int(r[2]), int(r[3]), int(r[4]), int(r[5]), int(r[6])
		read := map[int]int{0: 0, 1: 3, 2: 4, 3: 5, 4: 7, 5: 8}[adv]
		k.encodeKey(h, p, per+(row*k.Cols+col)*per, 0, 0, 0, 0, read, idx)
		r[2] = 0
	case 0x16, 0x1D, 0x1E, 0x1F, 0x40:
		r[2] = 0
	case 0x20:
		copy(r[2:10], h.Curve[:])
	case 0x21:
		copy(h.Curve[:], r[2:10])
		r[2] = 0
	case 0x22:
		r[2], r[3] = 0, h.Gamepad
	case 0x23:
		h.Gamepad = r[2]
	case 0x30:
		t := h.Travel[[2]int{int(r[2]), int(r[3])}]
		r[3], r[4] = r[2], r[3]
		if h.Version >= 5 {
			r[5], r[6] = byte(t), byte(t>>8)
		} else {
			r[2] = byte(t)
		}
	case 0x41:
		r[2], r[3] = 3, h.Calib
	default:
		r[0] = 0xFF
	}
	return r
}
