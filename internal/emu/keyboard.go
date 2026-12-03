package emu

import (
	"sync"
	"time"
)

type Keyboard struct {
	mu sync.Mutex

	VID, PID       uint16
	Protocol       int
	KCVersion      int
	InstructionSet int
	Firmware       string
	JSONVersion    int
	Layers         int
	Rows, Cols     int
	Keymap         [][][]uint16
	Encoders       map[[3]int]uint16
	MacroCount     int
	Macros         []byte
	Custom         map[[2]int][]byte
	FeatureBits    uint32
	TransportBits  uint16
	Language       byte
	DebounceType   byte
	DebounceMS     byte
	Snap           [][3]byte
	Sleep          [3]uint16
	PollUSB        byte
	PollUSBMask    byte
	Poll24         byte
	Poll24Mask     byte
	NKRO           byte
	PerfVersion    byte
	PerfMode       byte
	Latches        [][5]byte
	MacroRepeat    []byte
	Matrix         [][]bool
	LEDs           int
	LEDIndex       [][]int
	PerKeyType     byte
	PerKey         [][3]byte
	IndicatorAvail byte
	IndicatorOff   byte
	IndicatorHSV   [3]byte
	MixedRegions   []byte
	MixedEffects   [][][8]byte
	HE             *HEState
	Unsupported    map[byte]bool
	Nape           *NapeState
	Screen         *ScreenState
	Silent         bool

	out    chan []byte
	closed bool
	Log    [][]byte
}

type HEState struct {
	Version  byte
	Features byte
	Current  byte
	Total    byte
	Unit     byte
	Profiles [][]byte
	Curve    [8]byte
	Gamepad  byte
	Travel   map[[2]int]int
	Calib    byte
}

func NewKeyboard(rows, cols, layers int) *Keyboard {
	k := &Keyboard{
		VID: 0x3434, PID: 0x0311, Protocol: 12, KCVersion: 4, InstructionSet: 2,
		Firmware: "v2.0.0 2025-11-03-12:22:00", Layers: layers, Rows: rows, Cols: cols,
		Encoders: map[[3]int]uint16{}, MacroCount: 16, Macros: make([]byte, 1024),
		Custom:       map[[2]int][]byte{{3, 1}: {200}, {3, 2}: {4}, {3, 3}: {128}, {3, 4}: {0, 255}},
		FeatureBits:  1<<0 | 1<<2 | 1<<6 | 1<<7 | 1<<8 | 1<<9 | 1<<16 | 1<<18 | 1<<20,
		DebounceType: 4, DebounceMS: 5, Sleep: [3]uint16{600, 7200, 0},
		PollUSB: 3, PollUSBMask: 0x7F, Poll24: 3, Poll24Mask: 0x08, NKRO: 0x03,
		Snap: make([][3]byte, 20), LEDs: rows * cols, PerKey: make([][3]byte, rows*cols),
		IndicatorAvail: 0x03, IndicatorHSV: [3]byte{0, 0, 255}, MixedRegions: make([]byte, rows*cols),
		Unsupported: map[byte]bool{}, out: make(chan []byte, 64),
	}
	k.Keymap = make([][][]uint16, layers)
	for l := range k.Keymap {
		k.Keymap[l] = make([][]uint16, rows)
		for r := range k.Keymap[l] {
			k.Keymap[l][r] = make([]uint16, cols)
			for c := range k.Keymap[l][r] {
				if l == 0 {
					k.Keymap[l][r][c] = uint16(4 + (r*cols+c)%26)
				} else {
					k.Keymap[l][r][c] = 1
				}
			}
		}
	}
	k.Matrix = make([][]bool, rows)
	k.LEDIndex = make([][]int, rows)
	for r := range k.Matrix {
		k.Matrix[r] = make([]bool, cols)
		k.LEDIndex[r] = make([]int, cols)
		for c := range k.LEDIndex[r] {
			k.LEDIndex[r][c] = r*cols + c
		}
	}
	for i := range k.PerKey {
		k.PerKey[i] = [3]byte{byte(i * 7), 255, 255}
	}
	k.MixedEffects = [][][8]byte{make([][8]byte, 5), make([][8]byte, 5)}
	k.MixedEffects[0][0] = [8]byte{4, 0, 255, 128, 0x10, 0x27, 0, 0}
	k.MacroRepeat = make([]byte, 16)
	return k
}

func (k *Keyboard) Write(report []byte) error {
	k.mu.Lock()
	defer k.mu.Unlock()
	if k.closed {
		return errClosed
	}
	req := make([]byte, max(32, len(report)-1))
	copy(req, report[1:])
	k.Log = append(k.Log, req)
	if k.Silent {
		return nil
	}
	resp := k.handle(req)
	if resp != nil {
		k.out <- resp
	}
	return nil
}

func (k *Keyboard) Push(report []byte) {
	r := make([]byte, 32)
	copy(r, report)
	k.out <- r
}

func (k *Keyboard) Read(buf []byte, timeout time.Duration) (int, error) {
	select {
	case r := <-k.out:
		return copy(buf, r), nil
	case <-time.After(timeout):
		return 0, nil
	}
}

func (k *Keyboard) SendFeature([]byte) error       { return nil }
func (k *Keyboard) GetFeature([]byte) (int, error) { return 0, nil }

func (k *Keyboard) Close() error {
	k.mu.Lock()
	k.closed = true
	k.mu.Unlock()
	return nil
}

func le16(b []byte) uint16 { return uint16(b[0]) | uint16(b[1])<<8 }

func (k *Keyboard) handle(req []byte) []byte {
	r := append([]byte{}, req...)
	unhandled := func() []byte { r[0] = 0xFF; return r }
	if k.Unsupported[req[0]] {
		return unhandled()
	}
	switch req[0] {
	case 0x01:
		r[1], r[2] = byte(k.Protocol>>8), byte(k.Protocol)
	case 0x02:
		switch req[1] {
		case 0x02:
			r[2], r[3], r[4], r[5] = 0, 0, 0, 0
		case 0x03:
			off := 2
			if k.Protocol >= 12 {
				off = 3
			}
			per := (k.Cols + 7) / 8
			for row := range k.Matrix {
				for col, on := range k.Matrix[row] {
					if on {
						r[off+row*per+(per-1-col/8)] |= 1 << (col % 8)
					}
				}
			}
		case 0x04:
			r[2] = byte(k.JSONVersion)
		}
	case 0x03:
	case 0x04:
		v := k.Keymap[req[1]][req[2]][req[3]]
		r[4], r[5] = byte(v>>8), byte(v)
	case 0x05:
		k.Keymap[req[1]][req[2]][req[3]] = uint16(req[4])<<8 | uint16(req[5])
	case 0x06:
	case 0x07:
		k.Custom[[2]int{int(req[1]), int(req[2])}] = append([]byte{}, req[3:6]...)
	case 0x08:
		v, ok := k.Custom[[2]int{int(req[1]), int(req[2])}]
		if !ok {
			return unhandled()
		}
		copy(r[3:], v)
	case 0x09:
	case 0x0C:
		r[1] = byte(k.MacroCount)
	case 0x0D:
		r[1], r[2] = byte(len(k.Macros)>>8), byte(len(k.Macros))
	case 0x0E:
		off, n := int(req[1])<<8|int(req[2]), int(req[3])
		copy(r[4:4+n], k.Macros[off:])
	case 0x0F:
		off, n := int(req[1])<<8|int(req[2]), int(req[3])
		copy(k.Macros[off:], req[4:4+n])
	case 0x10:
		for i := range k.Macros {
			k.Macros[i] = 0
		}
	case 0x11:
		r[1] = byte(k.Layers)
	case 0x12:
		off, n := int(req[1])<<8|int(req[2]), int(req[3])
		flat := k.flatKeymap()
		for i := 0; i < n && off+i < len(flat); i++ {
			r[4+i] = flat[off+i]
		}
	case 0x14:
		v := k.Encoders[[3]int{int(req[1]), int(req[2]), int(req[3])}]
		r[4], r[5] = byte(v>>8), byte(v)
	case 0x15:
		k.Encoders[[3]int{int(req[1]), int(req[2]), int(req[3])}] = uint16(req[4])<<8 | uint16(req[5])
	case 0xA0:
		r[1], r[2], r[3] = byte(k.KCVersion), 0, byte(k.InstructionSet)
	case 0xA1:
		copy(r[1:], k.Firmware)
	case 0xA2:
		r[3], r[4] = byte(k.TransportBits), byte(k.TransportBits>>8)
		r[6], r[7], r[8] = byte(k.FeatureBits), byte(k.FeatureBits>>8), byte(k.FeatureBits>>16)
	case 0xA3:
		r[1], r[2] = 0, 0
	case 0xA7:
		return k.misc(r)
	case 0xA8:
		return k.rgb(r)
	case 0xA9:
		if k.HE == nil {
			return unhandled()
		}
		return k.he(r)
	case 0xAC:
		if k.Screen == nil {
			return unhandled()
		}
		return k.screen(r)
	default:
		return unhandled()
	}
	return r
}

func (k *Keyboard) flatKeymap() []byte {
	var out []byte
	for _, l := range k.Keymap {
		for _, row := range l {
			for _, v := range row {
				out = append(out, byte(v>>8), byte(v))
			}
		}
	}
	return out
}

func (k *Keyboard) misc(r []byte) []byte {
	a := append([]byte{}, r[2:]...)
	r[2] = 0
	switch r[1] {
	case 0x01:
		r[3], r[4], r[5], r[6] = 3, 0, 0xFF, 0x02
	case 0x02:
		chip := "STM32F401"
		r[3], r[4] = 1, byte(len(chip))
		copy(r[5:], chip)
		r[5+len(chip)], r[6+len(chip)], r[7+len(chip)] = 2, 1, 1
	case 0x03:
		r[3] = k.Language
	case 0x04:
		k.Language = a[0]
		r[2] = 0
	case 0x05:
		r[3], r[4], r[5] = 0, k.DebounceType, k.DebounceMS
	case 0x06:
		k.DebounceType, k.DebounceMS = a[0], r[3]
		r[2] = 0
	case 0x07:
		r[3] = byte(len(k.Snap))
	case 0x08:
		start, n := int(a[0]), int(r[3])
		r[2] = 0
		for i := 0; i < n; i++ {
			copy(r[3+i*3:], k.Snap[start+i][:])
		}
	case 0x09:
		start, n := int(a[0]), int(r[3])
		for i := 0; i < n; i++ {
			copy(k.Snap[start+i][:], r[4+i*3:])
		}
		r[2] = 0
	case 0x0A:
	case 0x0B:
		for i, v := range k.Sleep {
			r[3+2*i], r[4+2*i] = byte(v), byte(v>>8)
		}
	case 0x0C:
		k.Sleep = [3]uint16{le16(a[0:]), le16(a[2:]), le16(a[4:])}
		if k.Sleep[0] < 5 || k.Sleep[1] < 60 {
			r[2] = 1
		} else {
			r[2] = 0
		}
	case 0x0D:
		r[5], r[6], r[10], r[11] = k.PollUSBMask, k.PollUSB, k.Poll24Mask, k.Poll24
	case 0x0E:
		k.PollUSB, k.Poll24 = a[0], r[3]
		r[2] = 0
	case 0x11:
		r[3], r[4] = k.PerfVersion, k.PerfMode
	case 0x12:
		r[3] = k.NKRO
	case 0x13:
		if a[0] == 1 {
			k.NKRO |= 4
		} else {
			k.NKRO &^= 4
		}
		r[2] = 0
	case 0x14:
	case 0x15:
		r[3] = 4
	case 0x16:
		r[3], r[4] = byte(len(k.Latches)), 10
	case 0x17:
		start, n := int(a[0]), int(r[3])
		for i := 0; i < n && start+i < len(k.Latches); i++ {
			copy(r[5+i*5:], k.Latches[start+i][:])
		}
	case 0x18:
		var e [5]byte
		copy(e[:], r[3:8])
		k.Latches = append(k.Latches, e)
		r[2] = 0
	case 0x1B:
		r[3] = byte(len(k.MacroRepeat))
		copy(r[5:], k.MacroRepeat)
	case 0x1C:
		k.MacroRepeat[r[3]] = r[4]
	case 0x20:
		if k.Nape == nil {
			r[0] = 0xFF
			copy(r[2:], a)
			break
		}
		k.nape(r, a)
	default:
		r[0] = 0xFF
		copy(r[2:], a)
	}
	return r
}

func (k *Keyboard) rgb(r []byte) []byte {
	sub := r[1]
	args := append([]byte{}, r[2:]...)
	r[2] = 0
	switch sub {
	case 0x01:
		r[3], r[4] = 1, 0
	case 0x02:
	case 0x03:
		r[3], r[4], r[5], r[6], r[7] = k.IndicatorAvail, k.IndicatorOff, k.IndicatorHSV[0], k.IndicatorHSV[1], k.IndicatorHSV[2]
	case 0x04:
		k.IndicatorOff = args[0]
		k.IndicatorHSV = [3]byte{args[1], args[2], args[3]}
	case 0x05:
		r[3] = byte(k.LEDs)
	case 0x06:
		row := int(args[0])
		for c := 0; c < k.Cols; c++ {
			v := 0xFF
			if row < len(k.LEDIndex) && k.LEDIndex[row][c] >= 0 {
				v = k.LEDIndex[row][c]
			}
			r[3+c] = byte(v)
		}
	case 0x07:
		r[3] = k.PerKeyType
	case 0x08:
		k.PerKeyType = args[0]
	case 0x09:
		start, n := int(args[0]), int(args[1])
		for i := 0; i < n && start+i < len(k.PerKey); i++ {
			copy(r[3+i*3:], k.PerKey[start+i][:])
		}
	case 0x0A:
		start, n := int(args[0]), int(args[1])
		for i := 0; i < n && start+i < len(k.PerKey); i++ {
			copy(k.PerKey[start+i][:], args[2+i*3:])
		}
	case 0x0B:
		r[3], r[4] = byte(len(k.MixedEffects)), byte(len(k.MixedEffects[0]))
	case 0x0C:
		start, n := int(args[0]), int(args[1])
		copy(r[3:3+n], k.MixedRegions[start:])
	case 0x0D:
		start, n := int(args[0]), int(args[1])
		copy(k.MixedRegions[start:start+n], args[2:])
	case 0x0E:
		reg, start, n := int(args[0]), int(args[1]), int(args[2])
		for i := 0; i < n; i++ {
			copy(r[3+i*8:], k.MixedEffects[reg][start+i][:])
		}
	case 0x0F:
		reg, start, n := int(args[0]), int(args[1]), int(args[2])
		for i := 0; i < n; i++ {
			copy(k.MixedEffects[reg][start+i][:], args[3+i*8:])
		}
	default:
		r[0] = 0xFF
	}
	return r
}
