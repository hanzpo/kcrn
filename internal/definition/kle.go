package definition

import (
	"encoding/json"
	"fmt"
	"math"
	"regexp"
	"sort"
	"strconv"
	"strings"
)

var (
	encoderRe = regexp.MustCompile(`^[eE]\d+\s*$`)
	ledRe     = regexp.MustCompile(`^[lL]\d+\s*$`)
)

var alignment = [8][12]int{
	{0, 6, 2, 8, 9, 11, 3, 5, 1, 4, 7, 10},
	{1, 7, -1, -1, 9, 11, 4, -1, -1, -1, -1, 10},
	{3, -1, 5, -1, 9, 11, -1, -1, 4, -1, -1, 10},
	{4, -1, -1, -1, 9, 11, -1, -1, -1, -1, -1, 10},
	{0, 6, 2, 8, 10, -1, 3, 5, 1, 4, 7, -1},
	{1, 7, -1, -1, 10, -1, 4, -1, -1, -1, -1, -1},
	{3, -1, 5, -1, 10, -1, -1, -1, 4, -1, -1, -1},
	{4, -1, -1, -1, 10, -1, -1, -1, -1, -1, -1, -1},
}

type kleKey struct {
	Key
	x2, y2, w2, h2 float64
	colorKey       string
}

func ParseKLE(raw json.RawMessage) ([]Key, error) {
	var rows []json.RawMessage
	if err := json.Unmarshal(raw, &rows); err != nil {
		return nil, fmt.Errorf("kle: %w", err)
	}
	type state struct {
		c, t           string
		r, rx, ry      float64
		a              int
		w, h           float64
		x2, y2, w2, h2 float64
		d              bool
	}
	st := state{c: "#cccccc", t: "#000000", w: 1, h: 1}
	var keys []kleKey
	cx, cy := 0.0, 0.0
	colorCount := map[string]int{}
	for _, rowRaw := range rows {
		var row []json.RawMessage
		if json.Unmarshal(rowRaw, &row) != nil {
			continue
		}
		st.w, st.h, st.d = 1, 1, false
		st.x2, st.y2, st.w2, st.h2 = 0, 0, 0, 0
		for _, elem := range row {
			var label string
			if json.Unmarshal(elem, &label) == nil {
				labels := normalizeLabels(label, st.a)
				k := kleKey{Key: Key{X: cx + st.rx, Y: cy, W: st.w, H: st.h, R: st.r, RX: st.rx, RY: st.ry,
					Decal: st.d, Encoder: -1, Group: -1, Option: 0, LED: -1}, x2: st.x2, y2: st.y2, w2: st.w2, h2: st.h2}
				if err := fillKeyData(&k.Key, labels); err != nil {
					return nil, err
				}
				k.colorKey = st.c + ":" + st.t
				colorCount[k.colorKey]++
				keys = append(keys, k)
				cx += st.w
				st.w, st.h, st.d = 1, 1, false
				st.x2, st.y2, st.w2, st.h2 = 0, 0, 0, 0
				continue
			}
			var o map[string]any
			if err := json.Unmarshal(elem, &o); err != nil {
				continue
			}
			num := func(name string) (float64, bool) {
				v, ok := o[name].(float64)
				return v, ok
			}
			for _, p := range []struct {
				name string
				dst  *float64
			}{{"y2", &st.y2}, {"x2", &st.x2}, {"w2", &st.w2}, {"h2", &st.h2}, {"r", &st.r}, {"rx", &st.rx}, {"ry", &st.ry}, {"h", &st.h}, {"w", &st.w}} {
				if v, ok := num(p.name); ok {
					*p.dst = v
				}
			}
			if v, ok := o["d"].(bool); ok {
				st.d = v
			}
			_, hasRX := o["rx"]
			_, hasRY := o["ry"]
			if hasRX || hasRY {
				cy = st.ry
			}
			if v, ok := num("y"); ok {
				cy += v
			}
			if v, ok := num("x"); ok {
				cx += v
			}
			if v, ok := num("a"); ok {
				st.a = int(v)
			}
			if v, ok := o["c"].(string); ok {
				st.c = v
			}
			if v, ok := o["t"].(string); ok {
				st.t = v
			}
		}
		cx, cy = 0, cy+1
	}

	type cc struct {
		k string
		n int
	}
	var counts []cc
	for k, n := range colorCount {
		counts = append(counts, cc{k, n})
	}
	sort.Slice(counts, func(i, j int) bool {
		if counts[i].n != counts[j].n {
			return counts[i].n > counts[j].n
		}
		return counts[i].k < counts[j].k
	})
	names := []string{"alpha", "mod", "accent"}
	colorMap := map[string]string{}
	for i, c := range counts {
		if i < len(names) {
			colorMap[c.k] = names[i]
		}
	}

	var out []Key
	groups := map[int]map[int][]kleKey{}
	for _, k := range keys {
		k.Color = colorMap[k.colorKey]
		if k.Color == "" {
			k.Color = "alpha"
		}
		if k.Group >= 0 {
			if groups[k.Group] == nil {
				groups[k.Group] = map[int][]kleKey{}
			}
			groups[k.Group][k.Option] = append(groups[k.Group][k.Option], k)
			continue
		}
		out = append(out, k.Key)
	}
	for _, opts := range groups {
		zero, ok := opts[0]
		if !ok {
			continue
		}
		zp := pivot(findPivot(zero))
		for _, ks := range opts {
			p := pivot(findPivot(ks))
			dx, dy := p[0]-zp[0], p[1]-zp[1]
			for _, k := range ks {
				k.X -= dx
				k.Y -= dy
				k.RX -= dx
				k.RY -= dy
				out = append(out, k.Key)
			}
		}
	}
	minX, minY := math.Inf(1), math.Inf(1)
	for _, k := range out {
		if k.Group >= 0 && k.Option != 0 {
			continue
		}
		minX = math.Min(minX, k.X)
		minY = math.Min(minY, k.Y)
	}
	if !math.IsInf(minX, 1) {
		for i := range out {
			out[i].X -= minX
			out[i].Y -= minY
			if out[i].R != 0 {
				out[i].RX -= minX
				out[i].RY -= minY
			}
		}
	}
	return out, nil
}

func findPivot(ks []kleKey) kleKey {
	best := ks[0]
	for _, k := range ks[1:] {
		if k.Y < best.Y || (k.Y == best.Y && k.X < best.X) {
			best = k
		}
	}
	return best
}

func pivot(k kleKey) [2]float64 {
	second := k.y2 < 0
	if k.y2 == 0 {
		second = k.x2 < 0
	}
	if second {
		return [2]float64{k.X + k.x2, k.Y + k.y2}
	}
	return [2]float64{k.X, k.Y}
}

func normalizeLabels(s string, a int) []string {
	if a < 0 || a > 7 {
		a = 0
	}
	out := make([]string, 12)
	for i, l := range strings.Split(s, "\n") {
		if i >= 12 {
			break
		}
		if idx := alignment[a][i]; idx >= 0 {
			out[idx] = strings.TrimSpace(l)
		}
	}
	return out
}

func fillKeyData(k *Key, labels []string) error {
	if l := labels[4]; l != "" && encoderRe.MatchString(l) {
		k.Encoder, _ = strconv.Atoi(strings.TrimSpace(l[1:]))
	}
	if l := labels[6]; l != "" && ledRe.MatchString(l) {
		k.LED, _ = strconv.Atoi(strings.TrimSpace(l[1:]))
	}
	rc := labels[0]
	if k.Decal || (k.Encoder >= 0 && rc == "") {
		k.Row, k.Col = -1, -1
	} else {
		r, c, err := pair(rc)
		if err != nil {
			return err
		}
		k.Row, k.Col = r, c
	}
	if g := labels[8]; g != "" {
		gr, op, err := pair(g)
		if err != nil {
			return err
		}
		k.Group, k.Option = gr, op
	}
	return nil
}

func pair(s string) (int, int, error) {
	parts := strings.FieldsFunc(s, func(r rune) bool { return r == ',' || r == '，' })
	if len(parts) != 2 {
		return 0, 0, fmt.Errorf("kle: %q is not a row,col pair", s)
	}
	a, err1 := strconv.Atoi(strings.TrimSpace(parts[0]))
	b, err2 := strconv.Atoi(strings.TrimSpace(parts[1]))
	if err1 != nil || err2 != nil {
		return 0, 0, fmt.Errorf("kle: bad pair %q", s)
	}
	return a, b, nil
}

func VisibleKeys(keys []Key, options map[int]int) []Key {
	var out []Key
	for _, k := range keys {
		if k.Decal {
			continue
		}
		if k.Group >= 0 && options[k.Group] != k.Option {
			continue
		}
		out = append(out, k)
	}
	return out
}
