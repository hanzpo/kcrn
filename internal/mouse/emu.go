package mouse

import (
	"sync"
	"time"

	"github.com/hanzpo/kcrn/internal/hidio"
)

type Handler func(id byte, payload []byte) [][]byte

type Emu struct {
	mu      sync.Mutex
	handle  Handler
	inputs  chan []byte
	feature []byte
	closed  chan struct{}
	once    sync.Once
	Writes  [][]byte
}

func NewEmu(h Handler) *Emu {
	return &Emu{handle: h, inputs: make(chan []byte, 256), closed: make(chan struct{})}
}

func (e *Emu) Push(report []byte) {
	select {
	case e.inputs <- append([]byte(nil), report...):
	default:
	}
}

func (e *Emu) Log() [][]byte {
	e.mu.Lock()
	defer e.mu.Unlock()
	return append([][]byte(nil), e.Writes...)
}

func (e *Emu) Write(report []byte) error {
	select {
	case <-e.closed:
		return ErrClosed
	default:
	}
	e.mu.Lock()
	e.Writes = append(e.Writes, append([]byte(nil), report...))
	out := e.handle(report[0], report[1:])
	e.mu.Unlock()
	for _, r := range out {
		e.Push(r)
	}
	return nil
}

func (e *Emu) Read(buf []byte, timeout time.Duration) (int, error) {
	select {
	case r := <-e.inputs:
		return copy(buf, r), nil
	case <-e.closed:
		return 0, ErrClosed
	case <-time.After(timeout):
		return 0, nil
	}
}

func (e *Emu) SendFeature(report []byte) error {
	e.mu.Lock()
	defer e.mu.Unlock()
	e.Writes = append(e.Writes, append([]byte(nil), report...))
	out := e.handle(report[0], report[1:])
	e.feature = nil
	if len(out) > 0 {
		e.feature = out[0]
	}
	return nil
}

func (e *Emu) GetFeature(buf []byte) (int, error) {
	e.mu.Lock()
	defer e.mu.Unlock()
	if e.feature == nil {
		return 0, hidio.ErrTimeout
	}
	return copy(buf, e.feature), nil
}

func (e *Emu) Close() error {
	e.once.Do(func() { close(e.closed) })
	return nil
}

var (
	DemoM6Base   = []byte{2, 4, 0, 52, 52, 73, 208, 1, 1, 16, 4}
	DemoM6Config = []byte{6, 0, 34, 34, 2, 144, 1, 32, 3, 64, 6, 128, 12, 136, 19, 21, 5, 4, 10, 228, 0, 0, 0, 0, 0, 0, 183, 0, 0, 12, 4, 4, 20, 4, 4, 4, 4, 4, 4, 4, 0, 0, 0, 0, 1, 2, 3, 4, 5, 6, 5, 0, 0, 22, 0, 0, 0, 0, 0, 0, 3}
	DemoM6FW     = []byte{4, 6, 49, 46, 48, 46, 49, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 12, 75, 101, 121, 99, 104, 114, 111, 110, 32, 77, 54}
	DemoM6DPIXY  = []byte{73, 34, 34, 34, 5, 144, 1, 32, 3, 64, 6, 128, 12, 136, 19, 0, 0, 0, 0, 0, 0, 144, 1, 32, 3, 64, 6, 128, 12, 136, 19, 0, 0, 0, 0, 0, 0, 1, 1, 1, 1, 1, 1, 1, 1}
	DemoM6Rates  = []byte{75, 2, 2, 6, 6, 0, 1, 2, 3, 4, 5, 0, 1, 2, 3, 4, 5, 0, 0, 0}

	RealM6Base   = []byte{0x02, 0x04, 0x00, 0x34, 0x34, 0x60, 0xd0, 0x02, 0x01, 0x11}
	RealM6Config = []byte{0x06, 0x00, 0x22, 0x22, 0x02, 0x90, 0x01, 0x20, 0x03, 0x40, 0x06, 0x80, 0x0c, 0x88, 0x13, 0x15, 0x05, 0x04, 0x0a, 0x25, 0, 0, 0, 0, 0, 0, 0x37, 0, 0, 0, 0x04, 0x04, 0x14, 0x04, 0x04, 0x04, 0x04, 0x04, 0x04, 0x04, 0, 0, 0, 0, 0x01, 0x02, 0, 0, 0, 0x03, 0x05}
	RealM6Bonds  = []byte{0x03, 0x01, 0x34, 0x34, 0x60, 0xd0, 0x01}
)

type key8K struct {
	fun  byte
	data []byte
}

type State8K struct {
	Base, Config, FW, DPIXY, Rates []byte
	Keys, FnKeys                   map[int]key8K
	Sleep                          byte
	Pair                           [2]byte
	Light                          [6]byte
	Indication                     byte
	Macros                         map[int][]byte
	HE                             []byte
	Motor                          [6]byte
	Guard                          map[int][3]byte
	Dynamic                        map[int][]byte
	Bonds                          []byte
	KCLite                         bool
	Dock                           map[int]key8K
	DockLight                      [6]byte
	Charge                         byte
	pending                        []byte
}

func (s *State8K) EnableDock() {
	s.Dock = map[int]key8K{0: {1, []byte{0, 0, 1}}, 1: {1, []byte{0, 0, 2}}, 2: {1, []byte{0, 0, 4}}}
	s.DockLight = [6]byte{1, 100, 3, 0, 255, 0}
}

func NewState8K() *State8K {
	return &State8K{
		Base: DemoM6Base, Config: pad(DemoM6Config, 63), FW: DemoM6FW, DPIXY: DemoM6DPIXY, Rates: DemoM6Rates,
		Keys: map[int]key8K{
			8: {7, []byte{8, 25}}, 9: {7, []byte{8, 6}},
			10: {}, 11: {}, 13: {}, 14: {},
		},
		FnKeys:  map[int]key8K{},
		Pair:    [2]byte{9, 3},
		Light:   [6]byte{1, 3, 2, 255, 0, 0},
		Macros:  map[int][]byte{},
		Motor:   [6]byte{6, 6, 1, 2, 3, 4},
		Guard:   map[int][3]byte{},
		Dynamic: map[int][]byte{},
		Bonds:   RealM6Bonds,
	}
}

func (s *State8K) Emu() *Emu {
	return NewEmu(s.Handle)
}

func ack(cmd byte) [][]byte { return [][]byte{pad([]byte{0xB6, 0xE4, 0, cmd}, 21)} }

func reply8K(id byte, b []byte) [][]byte {
	n := 21
	if id == 0xB4 {
		n = 64
	}
	return [][]byte{pad(append([]byte{id}, b...), n)}
}

func (s *State8K) Handle(id byte, p []byte) [][]byte {
	if len(p) == 0 {
		return nil
	}
	short, long := byte(0xB6), byte(0xB4)
	if s.KCLite {
		short = long
	}
	switch p[0] {
	case 0x02:
		return reply8K(short, s.Base)
	case 0x03:
		return reply8K(short, s.Bonds)
	case 0x04:
		return reply8K(long, s.FW)
	case 0x06:
		return reply8K(long, s.Config)
	case 0x0A:
		if p[1] == 1 {
			s.Sleep = p[2]
			return ack(0x0A)
		}
		return reply8K(short, []byte{0x0A, 0, s.Sleep})
	case 0x0B:
		if p[1] == 1 {
			s.Pair = [2]byte{p[2], p[3]}
			return ack(0x0B)
		}
		return reply8K(short, []byte{0x0B, 0, s.Pair[0], s.Pair[1]})
	case 0x0E:
		s.Config[1] = p[1]
		return ack(0x0E)
	case 0x0F:
		return ack(0x0F)
	case 0x08:
		copy(s.Config[57:60], p[1:4])
		return ack(0x08)
	case 0x32:
		if s.Dock == nil {
			return nil
		}
		out := []byte{0x32, 0}
		for i := 0; i < 32; i++ {
			if k, ok := s.Dock[i]; ok {
				out = append(out, byte(i), k.fun)
				out[1]++
			}
		}
		return reply8K(long, out)
	case 0x31:
		k := s.Dock[int(p[1])]
		return reply8K(long, append([]byte{0x31, p[1], 0, k.fun}, k.data...))
	case 0x30:
		s.Dock[int(p[1])] = key8K{p[3], append([]byte{}, p[4:12]...)}
		return ack(0x30)
	case 0x20:
		return reply8K(short, append([]byte{0x20, p[1], 0, 0}, s.DockLight[:]...))
	case 0x2A:
		return reply8K(short, []byte{0x2A, p[1], 0, 0, s.Charge})
	case 0x2B:
		s.Charge = p[4]
		return ack(0x2B)
	case 0x23:
		return reply8K(short, append([]byte{0x21}, s.Light[:]...))
	case 0x24:
		if s.Dock != nil {
			copy(s.DockLight[:], p[2:8])
			return nil
		}
		copy(s.Light[:], p[1:7])
		return nil
	case 0x26:
		if p[1] == 1 {
			s.Indication = p[2]
			return ack(0x26)
		}
		return reply8K(short, []byte{0x26, 0, s.Indication})
	case 0x40:
		for i := 0; i < 3; i++ {
			s.Config[2+i] = s.Config[2+i]&0xF0 | p[1+i]&15
		}
		copy(s.Config[5:15], p[4:14])
		s.Config[16] = p[14]
		return ack(0x40)
	case 0x41:
		for i := 0; i < 3; i++ {
			l := p[1]
			if i == 1 {
				l = p[2]
			}
			s.Config[2+i] = s.Config[2+i]&15 | l<<4
		}
		copy(s.Config[43:49], p[3:9])
		s.Config[49] = p[9]
		return ack(0x41)
	case 0x42:
		if p[2] == 0 {
			s.Config[55] = p[10]
			return ack(0x42)
		}
		b := p[1] & 3
		for i, v := range p[2:5] {
			if v == 1 {
				b |= 4 << i
			}
		}
		if p[6] == 2 {
			b |= 64
		}
		s.Config[15] = b
		s.Config[52] = s.Config[52]&^1 | bit(p[8] == 2)
		if !s.KCLite && p[11] != 0 && p[11] != 255 {
			s.Config[61] = s.Config[61]&0xF0 | p[11]&15
		}
		return ack(0x42)
	case 0x43:
		s.Config[17] = p[1]
		return ack(0x43)
	case 0x45:
		copy(s.Config[27:30], p[1:4])
		return ack(0x45)
	case 0x48:
		s.DPIXY = append([]byte{0x49}, p[1:45]...)
		return ack(0x48)
	case 0x49:
		return reply8K(long, s.DPIXY)
	case 0x4A:
		s.Rates = append([]byte{0x4B}, p[1:19]...)
		return ack(0x4A)
	case 0x4B:
		return reply8K(short, s.Rates)
	case 0x4E:
		s.Dynamic[int(p[1])] = append([]byte{0x4F}, p[1:]...)
		return ack(0x4E)
	case 0x4F:
		if d, ok := s.Dynamic[int(p[1])]; ok {
			return reply8K(long, d)
		}
		return reply8K(long, []byte{0x4F, p[1]})
	case 0x52, 0x56:
		m := s.Keys
		if p[0] == 0x56 {
			m = s.FnKeys
		}
		m[int(p[1])] = key8K{p[3], trimData(p[4:])}
		return ack(p[0])
	case 0x62, 0x66:
		m := s.Keys
		if p[0] == 0x66 {
			m = s.FnKeys
		}
		k := m[int(p[1])]
		return reply8K(long, append([]byte{p[0], p[1], 0, k.fun}, k.data...))
	case 0x61:
		out := []byte{0x61, 0}
		for i := 0; i <= 4; i++ {
			if k, ok := s.Keys[i]; ok && k.fun != 0 {
				out = append(out, byte(i), k.fun)
				out[1]++
			}
		}
		return reply8K(long, out)
	case 0x54:
		n := le16At(p, 3)
		s.Macros[int(p[1])] = append([]byte(nil), p[0:5+n]...)
		return ack(0x54)
	case 0x71:
		s.pending = append(s.pending, p[3:3+int(p[2])]...)
		if p[1]&1 == 0 {
			s.Macros[int(s.pending[1])] = s.pending
			s.pending = nil
		}
		return reply8K(long, []byte{0x72, p[1]})
	case 0x64:
		st, ok := s.Macros[int(p[1])]
		if !ok {
			return reply8K(long, []byte{0x64, p[1]})
		}
		if len(st) <= 62 {
			return reply8K(long, append([]byte{0x64}, st[1:]...))
		}
		var out [][]byte
		for seq := 0; seq*59 < len(st); seq++ {
			chunk := st[seq*59 : min(len(st), seq*59+59)]
			more := byte(0)
			if len(st)-seq*59 > 59 {
				more = 1
			}
			out = append(out, reply8K(long, append([]byte{0x71, byte(seq)<<2 | more, byte(len(chunk))}, chunk...))...)
		}
		return out
	case 0x55:
		s.HE = append([]byte{0x65}, p[1:]...)
		return ack(0x55)
	case 0x65:
		if s.HE == nil {
			return reply8K(long, []byte{0x65, 0})
		}
		return reply8K(long, s.HE)
	case 0x59:
		s.Motor[1] = p[1]
		copy(s.Motor[2:], p[2:6])
		return ack(0x59)
	case 0x69:
		return reply8K(short, append([]byte{0x69}, s.Motor[:]...))
	case 0x5A:
		s.Guard[int(p[1])] = [3]byte{p[2], p[3], p[4]}
		return ack(0x5A)
	case 0x6A:
		g := s.Guard[int(p[1])]
		return reply8K(short, []byte{0x6A, p[1], g[0], g[1], g[2]})
	case 0xAA:
		return reply8K(short, []byte{0xAA, 1, 0x7B, 0})
	}
	return nil
}

func NewEmu8K() (*Emu, *State8K) {
	s := NewState8K()
	return s.Emu(), s
}

func NewEmuKCLite() (*Emu, *State8K) {
	s := NewState8K()
	s.KCLite = true
	s.Base = []byte{2, 3, 0, 52, 52, 73, 208, 1, 1, 0}
	s.Config[42], s.Config[49], s.Config[61] = 0, 3, 0
	return s.Emu(), s
}

type State1K struct {
	Info, Config []byte
	Pair         [2]byte
	LightMode    byte
	Lights       map[byte][5]byte
	Keys         map[int]key8K
	Macros       map[int][]byte
}

func NewEmu1K() (*Emu, *State1K) {
	s := &State1K{
		Info:   []byte{6, 1, 0, 0x34, 0x34, 0x10, 0xD0, 0x02, 0x01, 0x00, 80, 1, 0, 1},
		Config: pad([]byte{7, 0, 0x01, 0x01, 0x01, 0x90, 0x01, 0x20, 0x03, 0x40, 0x06, 0x80, 0x0C, 0x88, 0x13, 0x15, 5, 4}, 20),
		Pair:   [2]byte{9, 3},
		Lights: map[byte][5]byte{1: {255, 0, 0, 3, 2}},
		Keys:   map[int]key8K{0: {1, []byte{1, 0, 0}}, 1: {1, []byte{4, 0, 0}}, 2: {1, []byte{2, 0, 0}}},
		Macros: map[int][]byte{},
	}
	s.LightMode = 1
	return NewEmu(s.Handle), s
}

func (s *State1K) Handle(id byte, p []byte) [][]byte {
	n := 21
	if id == rep1KLong {
		n = 65
	}
	r := func(b ...byte) [][]byte { return [][]byte{pad(append([]byte{id}, b...), n)} }
	switch p[0] {
	case 6:
		return r(s.Info...)
	case 7:
		return r(s.Config...)
	case 4:
		return r(4, 5, '1', '.', '0', '.', '2')
	case 3:
		return r(RealM6Bonds...)
	case 0x36:
		return r(0x36, s.Pair[0], s.Pair[1])
	case 0x46:
		s.Pair = [2]byte{p[1], p[2]}
		return r(0x46)
	case 0x12:
		return r(0x12, 0, 0, s.LightMode)
	case 0x18:
		l := s.Lights[p[1]]
		return r(0x18, p[1], l[0], l[1], l[2], l[3], l[4])
	case 0x22:
		s.LightMode = p[2]
		return r(0x22)
	case 0x23, 0x27, 0x28:
		l := s.Lights[p[2]]
		switch p[0] {
		case 0x23:
			l[3] = p[3]
		case 0x27:
			l[4] = p[3]
		default:
			copy(l[:3], p[3:6])
		}
		s.Lights[p[2]] = l
		return r(p[0])
	case 0x40:
		for i := 0; i < 3; i++ {
			s.Config[2+i] = s.Config[2+i]&0xF0 | p[1+i]&15
		}
		copy(s.Config[5:15], p[4:14])
		s.Config[16] = p[14]
		return r(0x40)
	case 0x41:
		for i := 0; i < 3; i++ {
			s.Config[2+i] = s.Config[2+i]&15 | p[1]<<4
		}
		return r(0x41)
	case 0x42:
		b := p[1] & 3
		for i, v := range p[2:5] {
			if v == 1 {
				b |= 4 << i
			}
		}
		if p[6] == 2 {
			b |= 64
		}
		s.Config[15] = b
		return r(0x42)
	case 0x43:
		s.Config[17] = p[1]
		return r(0x43)
	case 0x0B:
		return r(0x0B)
	case 0x61:
		out := make([]byte, 64)
		out[0] = 0x61
		for i, k := range s.Keys {
			if i < 8 {
				out[1+i] = k.fun
			} else if i < 15 {
				out[33+i-8] = k.fun
			}
		}
		return r(out...)
	case 0x62:
		k := s.Keys[int(p[1])]
		return r(append([]byte{0x62, p[1], 0, k.fun}, k.data...)...)
	case 0x52:
		s.Keys[int(p[1])] = key8K{p[3], trimData(p[4:])}
		return r(0x52)
	case 0x55:
		s.Macros[int(p[1])] = append(s.Macros[int(p[1])], p...)
		return r(0x55)
	}
	return nil
}

type State4K struct {
	Nordic  bool
	Version [2]byte
	Sensor  []byte
	System  []byte
	Power   []byte
	Keys    [][4]byte
	Profile byte
	Saves   int
	Macro   [][]byte
}

func NewEmu4K(nordic bool) (*Emu, *State4K) {
	s := &State4K{Nordic: nordic, Version: [2]byte{0x10, 1}}
	if nordic {
		s.Version = [2]byte{0x60, 1}
		s.Sensor = pkt4K(4, 0, 0x81, 1, 1, 0, 1, 0, 0, 0, 0, 1, 0, 1, 31)
		for i, v := range []int{400, 800, 1600, 3200, 6400} {
			o := 15 + 4*i
			s.Sensor[o], s.Sensor[o+1], s.Sensor[o+2], s.Sensor[o+3] = byte(v), byte(v>>8), byte(v), byte(v>>8)
		}
		s.System = pkt4K(4, 0, 0x83, 3, 0x58, 2, 0x58, 2, 2, 4, 0, 1, 1, 1, 0, 0, 0, 0, 0, 0, 63, 1, 2, 3, 4, 5, 6, 0, 2, 63, 1, 2, 3, 4, 5, 6)
		s.Power = pkt4K(1, 0, 0x81, 1, 1, 6, 0x34, 0x34, 0x46, 0xD0, 0, 77, 0, 1)
	} else {
		s.Sensor = pkt4K(4, 0, 0x81, 1, 0x31, 3, 31, 1)
		for i, v := range []int{400, 800, 1600, 3200, 6400} {
			o := 8 + 4*i
			s.Sensor[o], s.Sensor[o+1], s.Sensor[o+2], s.Sensor[o+3] = byte(v), byte(v>>8), byte(v), byte(v>>8)
		}
		s.Sensor[43], s.Sensor[49], s.Sensor[50], s.Sensor[52], s.Sensor[54] = 1, 9, 3, 10, 4
		s.Power = pkt4K(1, 0, 0x81, 1, 0, 0, 88, 0, 0, 0, 4)
	}
	basic := []uint32{16838656, 16838912, 16839168, 16839424, 16839680}
	for _, v := range basic {
		var q [4]byte
		copy(q[:], be(v, 4))
		s.Keys = append(s.Keys, q)
	}
	return NewEmu(s.Handle), s
}

func (s *State4K) Handle(id byte, p []byte) [][]byte {
	if len(p) < 64 {
		return nil
	}
	wm := p[0] & 0x40
	g := p[0] &^ 0x40
	out := func(b []byte) [][]byte {
		r := pad(b, 64)
		r[0] |= wm
		r[63] = Checksum4K(r)
		return [][]byte{r}
	}
	switch {
	case g == 0 && p[3] == 0:
		return out(pkt4K(0, 0, 0x81, 0, 0x24, 0x06, 1, 0, s.Version[0], s.Version[1]))
	case g == 1 && p[3] == 1:
		return out(s.Power)
	case g == 2:
		s.Profile = p[4]
		return out(pkt4K(2, 0, 0x82, p[3]))
	case g == 3 && p[3] == 1:
		r := pkt4K(3, 0, 0x81, 1)
		for i, k := range s.Keys {
			copy(r[4+4*i:], k[:])
		}
		return out(r)
	case g == 3 && p[3] == 3:
		k := s.Keys[p[4]]
		return out(pkt4K(3, 0, 0x82, 3, p[4], k[0], k[1], k[2], k[3]))
	case g == 3 && p[3] == 4:
		var q [4]byte
		copy(q[:], p[5:9])
		if p[2] == 0x88 {
			q = [4]byte{p[5], p[6], p[7], p[8]}
		}
		for int(p[4]) >= len(s.Keys) {
			s.Keys = append(s.Keys, [4]byte{})
		}
		s.Keys[p[4]] = q
		return out(pkt4K(3, 0, p[2], 4))
	case g == 4 && p[3] == 1:
		return out(s.Sensor)
	case g == 4 && p[3] == 2:
		f := append([]byte(nil), p...)
		f[0], f[2], f[3] = 4, 0x81, 1
		switch {
		case s.Nordic:
			copy(s.Sensor[4:58], f[4:58])
		case p[2] == 0xB5:
			copy(s.Sensor[4:49], f[4:49])
			copy(s.Sensor[52:55], f[52:55])
		default:
			copy(s.Sensor[49:51], f[49:51])
		}
		return out(pkt4K(4, 0, p[2], 2))
	case g == 4 && p[3] == 3:
		return out(s.System)
	case g == 4 && p[3] == 4:
		copy(s.System[4:36], p[4:36])
		return out(pkt4K(4, 0, p[2], 4))
	case g == 7:
		s.Macro = append(s.Macro, append([]byte(nil), p...))
		return out(pkt4K(7, p[1], 0, 2))
	case g == 9:
		return nil
	case g == 10:
		s.Saves++
		return nil
	}
	return nil
}

type StateTrackball struct {
	Values map[byte][]byte
	Writes int
}

func NewEmuTrackball() (*Emu, *StateTrackball) {
	s := &StateTrackball{Values: map[byte][]byte{
		TBGetOri:       {1},
		TBGetDPI:       {2},
		TBGetDPICounts: {5},
		TBGetBat:       {90, 0},
		TBGetAngle:     {10, 0},
		TBGetCustomDPI: {0x20, 0x03},
		TBGetGesture:   {10, 0, 20, 0, 30, 0, 40, 0},
		tbGetPoll:      {0, 0, 0, 0x78, 3, 0, 0, 0, 0x78, 4},
		tbGetSleep:     {0, 0x2C, 1, 0x58, 2, 10, 0},
	}}
	return NewEmu(s.Handle), s
}

func (s *StateTrackball) Handle(id byte, p []byte) [][]byte {
	r := func(b ...byte) [][]byte { return [][]byte{pad(b, 32)} }
	switch p[0] {
	case tbFW:
		return r(append([]byte{tbFW}, "1.0.4"...)...)
	case tbLayer:
		return r(tbLayer, 0)
	case 0x11:
		return r(0x11, 4)
	case tbMisc:
		sub := p[1]
		if v, ok := s.Values[sub]; ok {
			return r(append([]byte{tbMisc, sub}, v...)...)
		}
		s.Writes++
		switch sub {
		case TBSetOri:
			s.Values[TBGetOri] = []byte{p[2]}
		case TBSetDPI:
			s.Values[TBGetDPI] = []byte{p[2]}
		case TBSetAngle:
			s.Values[TBGetAngle] = []byte{p[2], p[3]}
		case tbSetPoll:
			v := s.Values[tbGetPoll]
			v[4], v[9] = p[2], p[3]
		case tbSetSleep:
			s.Values[tbGetSleep] = []byte{0, p[2], p[3], p[4], p[5], p[6], p[7]}
		}
		return r(tbMisc, sub, 0)
	}
	return r(p[0])
}

type StateReceiver struct {
	Slots []Slot
}

func NewEmuReceiver() (*Emu, *StateReceiver) {
	s := &StateReceiver{Slots: []Slot{{0x3434, 0x0350, 1}, {0x3434, 0xD060, 1}, {}}}
	return NewEmu(s.Handle), s
}

func (s *StateReceiver) Handle(id byte, p []byte) [][]byte {
	switch p[0] {
	case 0xB2:
		r := pad([]byte{0xB2}, 32)
		for i, sl := range s.Slots {
			o := 2 + 5*i
			r[o], r[o+1], r[o+2], r[o+3], r[o+4] = byte(sl.VID), byte(sl.VID>>8), byte(sl.PID), byte(sl.PID>>8), byte(sl.State)
		}
		return [][]byte{r}
	case 0xBC:
		return [][]byte{pad([]byte{0xBC, 1, 0, 1}, 32)}
	}
	return nil
}

func (s *State8K) DockKey(i int) (byte, []byte) {
	k := s.Dock[i]
	return k.fun, k.data
}
