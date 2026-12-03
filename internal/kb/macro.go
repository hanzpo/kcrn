package kb

import (
	"fmt"
	"strconv"
	"strings"
)

type MacroKind int

const (
	MacroText MacroKind = iota
	MacroTap
	MacroDown
	MacroUp
	MacroDelay
)

type MacroAction struct {
	Kind    MacroKind
	Text    string
	Keycode uint8
	Delay   int
}

type Macro []MacroAction

func SplitMacros(buf []byte, count int) [][]byte {
	out := make([][]byte, 0, count)
	start := 0
	for i := 0; i < len(buf) && len(out) < count; i++ {
		if buf[i] == 0 {
			out = append(out, buf[start:i])
			start = i + 1
		}
	}
	for len(out) < count {
		out = append(out, nil)
	}
	return out
}

func DecodeMacro(b []byte, protocol int) Macro {
	var m Macro
	var text strings.Builder
	flush := func() {
		if text.Len() > 0 {
			m = append(m, MacroAction{Kind: MacroText, Text: text.String()})
			text.Reset()
		}
	}
	for i := 0; i < len(b); i++ {
		if protocol >= 11 {
			if b[i] == 1 && i+1 < len(b) {
				flush()
				switch b[i+1] {
				case 1, 2, 3:
					if i+2 < len(b) {
						m = append(m, MacroAction{Kind: MacroKind(b[i+1]), Keycode: b[i+2]})
					}
					i += 2
				case 4:
					j := i + 2
					for j < len(b) && b[j] != '|' {
						j++
					}
					ms, _ := strconv.Atoi(string(b[i+2 : j]))
					m = append(m, MacroAction{Kind: MacroDelay, Delay: ms})
					i = j
				default:
					i++
				}
				continue
			}
			text.WriteByte(b[i])
			continue
		}
		switch b[i] {
		case 1, 2, 3:
			flush()
			if i+1 < len(b) {
				m = append(m, MacroAction{Kind: MacroKind(b[i]), Keycode: b[i+1]})
			}
			i++
		default:
			text.WriteByte(b[i])
		}
	}
	flush()
	return m
}

func EncodeMacro(m Macro, protocol int) []byte {
	var out []byte
	for _, a := range m {
		switch a.Kind {
		case MacroText:
			out = append(out, []byte(a.Text)...)
		case MacroTap, MacroDown, MacroUp:
			if protocol >= 11 {
				out = append(out, 1)
			}
			out = append(out, byte(a.Kind), a.Keycode)
		case MacroDelay:
			if protocol >= 11 {
				out = append(out, 1, 4)
				out = append(out, []byte(strconv.Itoa(a.Delay))...)
				out = append(out, '|')
			}
		}
	}
	return out
}

func EncodeMacros(ms []Macro, protocol int) []byte {
	var out []byte
	for _, m := range ms {
		out = append(out, EncodeMacro(m, protocol)...)
		out = append(out, 0)
	}
	return out
}

func FormatMacro(m Macro, name func(uint8) string) string {
	var sb strings.Builder
	for _, a := range m {
		switch a.Kind {
		case MacroText:
			sb.WriteString(strings.NewReplacer("{", "{{", "}", "}}").Replace(a.Text))
		case MacroTap:
			fmt.Fprintf(&sb, "{%s}", name(a.Keycode))
		case MacroDown:
			fmt.Fprintf(&sb, "{+%s}", name(a.Keycode))
		case MacroUp:
			fmt.Fprintf(&sb, "{-%s}", name(a.Keycode))
		case MacroDelay:
			fmt.Fprintf(&sb, "{%d}", a.Delay)
		}
	}
	return sb.String()
}

func ParseMacro(s string, code func(string) (uint8, error)) (Macro, error) {
	var m Macro
	var text strings.Builder
	flush := func() {
		if text.Len() > 0 {
			m = append(m, MacroAction{Kind: MacroText, Text: text.String()})
			text.Reset()
		}
	}
	for i := 0; i < len(s); i++ {
		ch := s[i]
		if ch == '{' && i+1 < len(s) && s[i+1] == '{' {
			text.WriteByte('{')
			i++
			continue
		}
		if ch == '}' && i+1 < len(s) && s[i+1] == '}' {
			text.WriteByte('}')
			i++
			continue
		}
		if ch != '{' {
			text.WriteByte(ch)
			continue
		}
		end := strings.IndexByte(s[i:], '}')
		if end < 0 {
			return nil, fmt.Errorf("missing } after %q", s[i:])
		}
		tok := strings.TrimSpace(s[i+1 : i+end])
		i += end
		flush()
		if ms, err := strconv.Atoi(tok); err == nil {
			m = append(m, MacroAction{Kind: MacroDelay, Delay: ms})
			continue
		}
		kind := MacroTap
		switch {
		case strings.HasPrefix(tok, "+"):
			kind, tok = MacroDown, tok[1:]
		case strings.HasPrefix(tok, "-"):
			kind, tok = MacroUp, tok[1:]
		}
		for _, part := range strings.Split(tok, ",") {
			kc, err := code(strings.TrimSpace(part))
			if err != nil {
				return nil, err
			}
			m = append(m, MacroAction{Kind: kind, Keycode: kc})
		}
	}
	flush()
	return m, nil
}
