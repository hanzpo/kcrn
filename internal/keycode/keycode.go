package keycode

import (
	"fmt"
	"sort"
	"strconv"
	"strings"
)

type entry struct {
	name  string
	value uint16
}

type Table struct {
	Protocol int
	byName   map[string]uint16
	byValue  map[uint16]string
	base     map[string]uint16
	Custom   []string
}

var cache = map[int]*Table{}

func ForProtocol(protocol int) *Table {
	key := tableKey(protocol)
	if t, ok := cache[key]; ok {
		return t.withProtocol(protocol)
	}
	var src []entry
	switch key {
	case 12:
		src = v12Names
	case 11:
		src = v11Names
	case 10:
		src = v10Names
	default:
		src = v9Names
	}
	t := &Table{byName: map[string]uint16{}, byValue: map[uint16]string{}, base: map[string]uint16{}}
	for _, e := range src {
		if strings.HasPrefix(e.name, "_QK") {
			t.base[e.name] = e.value
			continue
		}
		t.byName[e.name] = e.value
		if _, ok := t.byValue[e.value]; !ok {
			t.byValue[e.value] = e.name
		}
	}
	cache[key] = t
	return t.withProtocol(protocol)
}

func tableKey(protocol int) int {
	switch {
	case protocol >= 12:
		return 12
	case protocol == 11:
		return 11
	case protocol == 10:
		return 10
	}
	return 9
}

func (t *Table) withProtocol(p int) *Table {
	c := *t
	c.Protocol = p
	c.Custom = nil
	return &c
}

func (t *Table) WithCustom(names []string) *Table {
	c := *t
	c.Custom = names
	return &c
}

func (t *Table) Base(name string) uint16 { return t.base[name] }

func (t *Table) Value(name string) (uint16, bool) {
	v, ok := t.byName[name]
	return v, ok
}

func (t *Table) Name(v uint16) (string, bool) {
	n, ok := t.byValue[v]
	return n, ok
}

var modNames = []struct {
	bit  uint16
	name string
}{{0x01, "CTL"}, {0x02, "SFT"}, {0x04, "ALT"}, {0x08, "GUI"}}

func ModString(m uint16) string {
	side := "L"
	if m&0x10 != 0 {
		side = "R"
	}
	var parts []string
	for _, mn := range modNames {
		if m&mn.bit != 0 {
			parts = append(parts, "MOD_"+side+mn.name)
		}
	}
	if len(parts) == 0 {
		return "0"
	}
	return strings.Join(parts, "|")
}

func ParseMods(s string) (uint16, error) {
	var m uint16
	for _, p := range strings.Split(s, "|") {
		p = strings.TrimSpace(p)
		if p == "" || p == "0" {
			continue
		}
		if !strings.HasPrefix(p, "MOD_") || len(p) < 8 {
			return 0, fmt.Errorf("bad modifier %q", p)
		}
		side, name := p[4], p[5:]
		found := false
		for _, mn := range modNames {
			if mn.name == name {
				m |= mn.bit
				found = true
			}
		}
		if !found {
			return 0, fmt.Errorf("bad modifier %q", p)
		}
		if side == 'R' {
			m |= 0x10
		}
	}
	return m, nil
}

var modFuncs = map[uint16]string{
	0x01: "LCTL", 0x02: "LSFT", 0x04: "LALT", 0x08: "LGUI",
	0x11: "RCTL", 0x12: "RSFT", 0x14: "RALT", 0x18: "RGUI",
	0x03: "C_S", 0x05: "LCA", 0x06: "LSA", 0x0C: "LAG", 0x09: "LCG", 0x0A: "SGUI",
	0x07: "MEH", 0x0F: "HYPR", 0x0E: "LSAG", 0x0D: "LCAG", 0x0B: "LSCG",
	0x16: "RSA", 0x15: "RCA", 0x1C: "RAG", 0x19: "RCG", 0x1A: "RSG",
}

func (t *Table) inRange(v uint16, base string) (uint16, bool) {
	lo, ok1 := t.base[base]
	hi, ok2 := t.base[base+"_MAX"]
	if !ok1 || !ok2 || v < lo || v > hi {
		return 0, false
	}
	return v - lo, true
}

func (t *Table) basicName(v uint16) string {
	if n, ok := t.byValue[v]; ok {
		return n
	}
	return fmt.Sprintf("0x%04X", v)
}

func (t *Table) Format(v uint16) string {
	if n, ok := t.byValue[v]; ok {
		return n
	}
	if off, ok := t.inRange(v, "_QK_KB"); ok {
		return fmt.Sprintf("CUSTOM(%d)", off)
	}
	if off, ok := t.inRange(v, "_QK_MACRO"); ok {
		return fmt.Sprintf("MACRO(%d)", off)
	}
	layerFns := []struct{ base, fn string }{
		{"_QK_TO", "TO"}, {"_QK_MOMENTARY", "MO"}, {"_QK_DEF_LAYER", "DF"},
		{"_QK_TOGGLE_LAYER", "TG"}, {"_QK_ONE_SHOT_LAYER", "OSL"}, {"_QK_LAYER_TAP_TOGGLE", "TT"},
	}
	for _, l := range layerFns {
		if off, ok := t.inRange(v, l.base); ok {
			return fmt.Sprintf("%s(%d)", l.fn, off&0x1F)
		}
	}
	if off, ok := t.inRange(v, "_QK_ONE_SHOT_MOD"); ok {
		return fmt.Sprintf("OSM(%s)", ModString(off&0x1F))
	}
	if off, ok := t.inRange(v, "_QK_LAYER_MOD"); ok {
		mask := t.base["_QK_LAYER_MOD_MASK"]
		shift := uint(4)
		if mask == 0x1F {
			shift = 5
		}
		return fmt.Sprintf("LM(%d,%s)", off>>shift, ModString(off&mask))
	}
	if off, ok := t.inRange(v, "_QK_LAYER_TAP"); ok {
		return fmt.Sprintf("LT(%d,%s)", (off>>8)&0xF, t.basicName(off&0xFF))
	}
	if off, ok := t.inRange(v, "_QK_MOD_TAP"); ok {
		return fmt.Sprintf("MT(%s,%s)", ModString((off>>8)&0x1F), t.basicName(off&0xFF))
	}
	if _, ok := t.inRange(v, "_QK_MODS"); ok {
		m := (v >> 8) & 0x1F
		if fn, ok := modFuncs[m]; ok {
			return fmt.Sprintf("%s(%s)", fn, t.basicName(v&0xFF))
		}
	}
	return fmt.Sprintf("0x%04X", v)
}

func (t *Table) Parse(s string) (uint16, error) {
	s = strings.TrimSpace(s)
	if v, ok := t.byName[s]; ok {
		return v, nil
	}
	if strings.HasPrefix(s, "0x") || strings.HasPrefix(s, "0X") {
		n, err := strconv.ParseUint(s[2:], 16, 16)
		return uint16(n), err
	}
	open := strings.IndexByte(s, '(')
	if open < 0 || !strings.HasSuffix(s, ")") {
		return 0, fmt.Errorf("unknown keycode %q", s)
	}
	fn := s[:open]
	args := splitArgs(s[open+1 : len(s)-1])
	num := func(i int) (uint16, error) {
		if i >= len(args) {
			return 0, fmt.Errorf("%s: missing argument", fn)
		}
		n, err := strconv.Atoi(args[i])
		return uint16(n), err
	}
	withBase := func(base string, off uint16) (uint16, error) {
		lo, ok := t.base[base]
		hi := t.base[base+"_MAX"]
		if !ok || lo+off > hi {
			return 0, fmt.Errorf("%s out of range", s)
		}
		return lo + off, nil
	}
	switch fn {
	case "CUSTOM":
		n, err := num(0)
		if err != nil {
			return 0, err
		}
		return withBase("_QK_KB", n)
	case "MACRO":
		n, err := num(0)
		if err != nil {
			return 0, err
		}
		return withBase("_QK_MACRO", n)
	case "TO", "MO", "DF", "TG", "OSL", "TT":
		n, err := num(0)
		if err != nil {
			return 0, err
		}
		base := map[string]string{"TO": "_QK_TO", "MO": "_QK_MOMENTARY", "DF": "_QK_DEF_LAYER", "TG": "_QK_TOGGLE_LAYER", "OSL": "_QK_ONE_SHOT_LAYER", "TT": "_QK_LAYER_TAP_TOGGLE"}[fn]
		return withBase(base, n)
	case "OSM":
		m, err := ParseMods(strings.Join(args, ","))
		if err != nil {
			return 0, err
		}
		return withBase("_QK_ONE_SHOT_MOD", m)
	case "LM":
		n, err := num(0)
		if err != nil || len(args) < 2 {
			return 0, fmt.Errorf("bad %s", s)
		}
		m, err := ParseMods(args[1])
		if err != nil {
			return 0, err
		}
		shift := uint(4)
		if t.base["_QK_LAYER_MOD_MASK"] == 0x1F {
			shift = 5
		}
		return withBase("_QK_LAYER_MOD", n<<shift|m)
	case "LT":
		n, err := num(0)
		if err != nil || len(args) < 2 {
			return 0, fmt.Errorf("bad %s", s)
		}
		kc, err := t.Parse(args[1])
		if err != nil {
			return 0, err
		}
		return withBase("_QK_LAYER_TAP", (n&0xF)<<8|kc&0xFF)
	case "MT":
		if len(args) < 2 {
			return 0, fmt.Errorf("bad %s", s)
		}
		m, err := ParseMods(args[0])
		if err != nil {
			return 0, err
		}
		kc, err := t.Parse(args[1])
		if err != nil {
			return 0, err
		}
		return withBase("_QK_MOD_TAP", m<<8|kc&0xFF)
	case "S":
		fn = "LSFT"
	}
	for m, name := range modFuncs {
		if name == fn && len(args) == 1 {
			kc, err := t.Parse(args[0])
			if err != nil {
				return 0, err
			}
			return m<<8 | kc&0xFF, nil
		}
	}
	return 0, fmt.Errorf("unknown keycode %q", s)
}

func splitArgs(s string) []string {
	var out []string
	depth, start := 0, 0
	for i, c := range s {
		switch c {
		case '(':
			depth++
		case ')':
			depth--
		case ',':
			if depth == 0 {
				out = append(out, strings.TrimSpace(s[start:i]))
				start = i + 1
			}
		}
	}
	return append(out, strings.TrimSpace(s[start:]))
}

func (t *Table) Names() []string {
	out := make([]string, 0, len(t.byName))
	for n := range t.byName {
		out = append(out, n)
	}
	sort.Strings(out)
	return out
}
