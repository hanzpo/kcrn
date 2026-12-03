package emu

type NapeState struct {
	DPIIndex int
	DPIs     []int
	Angle    int
	AutoOn   bool
	Auto     [8]byte
	Touch    [3]byte
	Gesture  [8]byte
	Force    [2]byte
	TapHolds map[[3]byte][6]byte
	Combos   map[byte][11]byte
}

func (k *Keyboard) EnablePointer() {
	k.Nape = &NapeState{DPIs: []int{400, 800, 1600}, DPIIndex: 1, Auto: [8]byte{5, 0xF4, 0x01, 3, 255, 255, 255, 255},
		Touch: [3]byte{5, 1, 0}, TapHolds: map[[3]byte][6]byte{}, Combos: map[byte][11]byte{}}
}

func (k *Keyboard) nape(r []byte, a []byte) {
	n := k.Nape
	d := r[3:]
	sub := a[0]
	args := a[1:]
	ok := func() { d[0] = 0 }
	switch sub {
	case 1:
		d[0] = byte(n.DPIIndex)
	case 2:
		n.DPIIndex = int(args[0])
		ok()
	case 3:
		n.DPIs[args[0]] = int(args[1]) | int(args[2])<<8
		ok()
	case 4:
		v := n.DPIs[args[0]]
		d[0], d[1] = byte(v), byte(v>>8)
	case 5:
		d[0] = byte(len(n.DPIs))
	case 6:
		c := int(args[0])
		for len(n.DPIs) < c {
			n.DPIs = append(n.DPIs, 1600)
		}
		n.DPIs = n.DPIs[:c]
		ok()
	case 7:
		var v [6]byte
		copy(v[:], args[3:9])
		n.TapHolds[[3]byte{args[0], args[1], args[2]}] = v
		ok()
	case 8:
		v, found := n.TapHolds[[3]byte{args[0], args[1], args[2]}]
		if !found {
			d[0] = 1
			break
		}
		d[0] = 0
		copy(r[6:], v[:])
	case 9:
		var v [11]byte
		copy(v[:], args[1:12])
		n.Combos[args[0]] = v
		ok()
	case 10:
		if args[0] >= 8 {
			r[0] = 0xFF
			copy(r[2:], a)
			return
		}
		v, found := n.Combos[args[0]]
		if !found {
			d[0] = 1
			break
		}
		d[0] = 0
		copy(r[4:], v[:])
	case 11:
		copy(n.Gesture[:], args[:8])
		ok()
	case 12:
		copy(d, n.Gesture[:])
	case 14:
		delete(n.Combos, args[0])
		ok()
	case 15:
		delete(n.TapHolds, [3]byte{args[0], args[1], args[2]})
		ok()
	case 18:
		copy(n.Force[:], args[:2])
		ok()
	case 19:
		copy(d, n.Force[:])
	case 20:
		d[0], d[1] = byte(n.Angle), byte(n.Angle>>8)
	case 21:
		n.Angle = int(args[0]) | int(args[1])<<8
		ok()
	case 33:
		d[0] = b2(n.AutoOn)
	case 34:
		n.AutoOn = args[0] == 1
		ok()
	case 35:
		copy(d, n.Auto[:])
	case 36:
		copy(n.Auto[:], args[:8])
		ok()
	case 37:
		copy(d, n.Touch[:])
	case 38:
		copy(n.Touch[:], args[:3])
		ok()
	default:
		r[0] = 0xFF
		copy(r[2:], a)
		return
	}
	r[2] = sub
}

func b2(v bool) byte {
	if v {
		return 1
	}
	return 0
}
