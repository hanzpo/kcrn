package mouse

import "fmt"

type MacroKind int

const (
	MacroKey MacroKind = iota
	MacroMouse
	MacroScroll
	MacroDelay
)

type MacroAction struct {
	Kind   MacroKind
	Press  bool
	Code   byte
	Button string
	Up     bool
	Delay  int
}

type LoopMode int

const (
	LoopCount LoopMode = iota
	LoopRelease
	LoopPress
	LoopDoublePress
)

func (l LoopMode) code(p Protocol) int {
	if is4KFamily(p) {
		return [...]int{4, 2, 3, 5}[l]
	}
	return int(l)
}

type Macro struct {
	Index     int
	LoopMode  LoopMode
	LoopNum   int
	Delay     int
	Actions   []MacroAction
	ID        string
	DelayNone bool
}

var macroButton = map[string]byte{"left": 1, "right": 2, "middle": 4, "forward": 8, "backward": 16}

var macroButton54L = map[string]byte{"left": 1, "right": 2, "middle": 4, "forward": 16, "backward": 8}

var modBits = map[byte]byte{224: 1, 225: 2, 226: 4, 227: 8, 228: 16, 229: 32, 230: 64, 231: 128}

func bit(b bool) byte {
	if b {
		return 1
	}
	return 0
}

func SerializeMacro(actions []MacroAction) ([]byte, error) {
	var out []byte
	for _, a := range actions {
		switch a.Kind {
		case MacroDelay:
			out = append(out, 0, 15, byte(a.Delay), byte(a.Delay>>8))
		case MacroKey:
			if m, ok := modBits[a.Code]; ok {
				out = append(out, 0, bit(a.Press)<<7|2, m, 0)
			} else {
				out = append(out, 0, bit(a.Press)<<7|1, a.Code, 0)
			}
		case MacroScroll:
			d := byte(0xFF)
			if a.Up {
				d = 1
			}
			out = append(out, 0, 1<<7|5, d, 0)
		case MacroMouse:
			b, ok := macroButton[a.Button]
			if !ok {
				return nil, fmt.Errorf("unknown mouse button %q", a.Button)
			}
			out = append(out, 0, bit(a.Press)<<7|8, b, 0)
		}
	}
	return out, nil
}

func ParseMacroActions(data []byte) []MacroAction {
	var out []MacroAction
	for i := 0; i+3 < len(data); i += 4 {
		f, v, x := data[i+1], data[i+2], data[i+3]
		press := f>>7 == 1
		switch f & 0x7F {
		case 15:
			out = append(out, MacroAction{Kind: MacroDelay, Delay: int(v) | int(x)<<8})
		case 1:
			out = append(out, MacroAction{Kind: MacroKey, Press: press, Code: v})
		case 2:
			for code, m := range modBits {
				if m == v {
					out = append(out, MacroAction{Kind: MacroKey, Press: press, Code: code})
				}
			}
		case 5:
			out = append(out, MacroAction{Kind: MacroScroll, Press: true, Up: v == 1})
		case 8:
			for name, b := range macroButton {
				if b == v {
					out = append(out, MacroAction{Kind: MacroMouse, Press: press, Button: name})
				}
			}
		}
	}
	return out
}

func SerializeMacro4K(actions []MacroAction, nordic bool) ([]byte, error) {
	buttons := macroButton
	if nordic {
		buttons = macroButton54L
	}
	var out []byte
	for i, a := range actions {
		delay := 10
		if i+1 < len(actions) && actions[i+1].Kind == MacroDelay {
			delay = actions[i+1].Delay
		}
		switch a.Kind {
		case MacroScroll:
			d := byte(0xFF)
			if a.Up {
				d = 1
			}
			out = append(out, 5, d, byte(delay), byte(delay>>8))
		case MacroMouse:
			b, ok := buttons[a.Button]
			if !ok {
				return nil, fmt.Errorf("unknown mouse button %q", a.Button)
			}
			op := byte(132)
			if a.Press {
				op = 4
			}
			out = append(out, op, b, byte(delay), byte(delay>>8))
		case MacroKey:
			op := byte(129)
			if a.Press {
				op = 1
			}
			out = append(out, op, a.Code, byte(delay), byte(delay>>8))
		}
	}
	return out, nil
}

func macroLoopWord(m Macro, p Protocol) int {
	return m.LoopMode.code(p)<<13 | m.LoopNum
}

func encodeMacro8K(m Macro) ([][]byte, bool, error) {
	data, err := SerializeMacro(m.Actions)
	if err != nil {
		return nil, false, err
	}
	loop := macroLoopWord(m, Proto8K)
	st := []byte{0x54, byte(m.Index), 0, byte(len(data) + 6), byte((len(data) + 6) >> 8), 1, byte(loop), byte(loop >> 8), byte(m.Delay), byte(m.Delay >> 8), byte(len(data) / 4)}
	st = append(st, data...)
	if len(st) <= 62 {
		return [][]byte{pad(st, 63)}, false, nil
	}
	var frames [][]byte
	for seq := 0; seq*59 < len(st); seq++ {
		chunk := st[seq*59 : min(len(st), seq*59+59)]
		more := byte(0)
		if len(st)-seq*59 > 59 {
			more = 1
		}
		f := append([]byte{0x71, byte(seq)<<2 | more, byte(len(chunk))}, chunk...)
		frames = append(frames, pad(f, 63))
	}
	return frames, true, nil
}

func encodeMacroKCLite(m Macro) ([][]byte, error) {
	data, err := SerializeMacro(m.Actions)
	if err != nil {
		return nil, err
	}
	loop := macroLoopWord(m, ProtoKCLite)
	var frames [][]byte
	for off := 0; off < len(data); off += 52 {
		chunk := data[off:min(len(data), off+52)]
		var flags byte
		if off == 0 {
			flags |= 64
		}
		if off+len(chunk) >= len(data) {
			flags |= 128
		}
		f := []byte{0x54, byte(m.Index), flags, byte(len(data) + 6), byte((len(data) + 6) >> 8), 1, byte(loop), byte(loop >> 8), byte(m.Delay), byte(m.Delay >> 8), byte(len(data) / 4)}
		frames = append(frames, pad(append(f, chunk...), 63))
	}
	return frames, nil
}

func encodeMacro1K(m Macro) ([][]byte, error) {
	data, err := SerializeMacro(m.Actions)
	if err != nil {
		return nil, err
	}
	loop := macroLoopWord(m, Proto1K)
	var frames [][]byte
	for off, n := 0, 0; off < len(data); n++ {
		first := n == 0
		size := 58
		if first {
			size = 52
		}
		chunk := data[off:min(len(data), off+size)]
		more := byte(1)
		if off+len(chunk) >= len(data) {
			more = 0
		}
		f := make([]byte, 64)
		f[0], f[1], f[2] = 0x55, byte(m.Index), more
		if first {
			f[5], f[6] = byte(len(chunk)+6), 1
			f[7], f[8] = byte(loop), byte(loop>>8)
			f[9], f[10] = byte(m.Delay), byte(m.Delay>>8)
			f[11] = byte(len(data) / 4)
			copy(f[12:], chunk)
		} else {
			o := off + 6
			f[3], f[4] = byte(o), byte(o>>8)
			f[5] = byte(len(chunk))
			copy(f[6:], chunk)
		}
		frames = append(frames, f)
		off += len(chunk)
	}
	return frames, nil
}

func encodeMacro4K(m Macro, workMode int) ([][]byte, error) {
	data, err := SerializeMacro4K(m.Actions, false)
	if err != nil {
		return nil, err
	}
	total := len(data)
	rest := append([]byte(nil), data...)
	var frames [][]byte
	for seq := 0; len(rest) > 0; seq++ {
		f := make([]byte, 64)
		f[0], f[3], f[4] = 7, 2, byte(m.Index)
		st := 5
		if seq == 0 {
			f[5], f[6] = byte(m.LoopMode.code(Proto4K)), byte(m.LoopNum)
			f[41], f[42] = byte(m.Delay), byte(m.Delay>>8)
			f[43], f[44] = byte(len(rest)/4), byte(len(rest)/4>>8)
			st = 45
		}
		last := len(rest) <= 63-st
		n := min(len(rest), 63-st)
		copy(f[st:], rest[:n])
		rest = rest[n:]
		f[1] = byte(seq)
		switch {
		case total < 18:
			f[2] = byte(0x80 | (42 + total))
		case len(rest) != 0:
			f[2] = 188
		default:
			f[2] = byte(0x80 | (n + 2))
		}
		frames = append(frames, frame4K(f, workMode))
		if last {
			break
		}
	}
	return frames, nil
}

func encodeNordicMacros(macros []Macro, workMode int) ([][]byte, error) {
	type entry struct {
		m    Macro
		data []byte
		size int
	}
	var es []entry
	for _, m := range macros {
		d, err := SerializeMacro4K(m.Actions, true)
		if err != nil {
			return nil, err
		}
		if len(d) == 0 {
			continue
		}
		es = append(es, entry{m, d, 44 + len(d)})
	}
	if len(es) == 0 {
		f := make([]byte, 64)
		f[0], f[2], f[3] = 7, 130, 2
		return [][]byte{frame4K(f, workMode)}, nil
	}
	total := 0
	for _, e := range es {
		total += e.size
	}
	var stream []byte
	for i, e := range es {
		loopType := e.m.LoopMode.code(ProtoNordic)
		loopCount := e.m.LoopNum
		if loopCount == 0 {
			loopCount = 1
		}
		delay := 0
		if e.m.DelayNone {
			delay = 10
		}
		var h []byte
		if i == 0 {
			h = append(h, byte(total), byte(total>>8))
		}
		h = append(h, byte(e.size), byte(e.size>>8), byte(loopCount), byte(loopCount>>8), byte(e.m.Index), byte(loopType))
		id := make([]byte, 34)
		copy(id, e.m.ID)
		h = append(h, id...)
		h = append(h, byte(delay), byte(delay>>8), byte(len(e.data)/4), byte(len(e.data)/4>>8))
		stream = append(stream, h...)
		stream = append(stream, e.data...)
	}
	var frames [][]byte
	for seq := 0; len(stream) > 0; seq++ {
		f := make([]byte, 64)
		f[0], f[3] = 7, 2
		n := min(59, len(stream))
		copy(f[4:], stream[:n])
		stream = stream[n:]
		f[1] = byte(seq)
		if len(stream) != 0 {
			f[2] = 188
		} else {
			f[2] = byte(0x80 | (n + 2))
		}
		frames = append(frames, frame4K(f, workMode))
	}
	return frames, nil
}

func pad(b []byte, n int) []byte {
	out := make([]byte, n)
	copy(out, b)
	return out
}
