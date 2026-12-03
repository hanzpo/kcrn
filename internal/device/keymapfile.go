package device

import (
	"github.com/hanzpo/kcrn/internal/kb"
)

func (k *Keyboard) matrixKeys() [][2]int {
	seen := map[[2]int]bool{}
	var out [][2]int
	for _, key := range k.Def.Layout.Keys {
		p := [2]int{key.Row, key.Col}
		if key.Row < 0 || key.Row >= k.Def.Rows || key.Col < 0 || key.Col >= k.Def.Cols || seen[p] {
			continue
		}
		seen[p] = true
		out = append(out, p)
	}
	return out
}

func (k *Keyboard) ExportKeymap() (*kb.KeymapFile, error) {
	keymap := make([][]kb.KeymapEntry, k.Layers)
	for l := 0; l < k.Layers; l++ {
		keymap[l] = []kb.KeymapEntry{}
		for _, p := range k.matrixKeys() {
			keymap[l] = append(keymap[l], kb.KeymapEntry{Col: p[1], Row: p[0], Val: k.Keymap[l][p[0]][p[1]]})
		}
	}
	var knobs []kb.KnobEntry
	for _, id := range k.EncoderIDs {
		for l := 0; l < k.Layers; l++ {
			knobs = append(knobs, kb.KnobEntry{EI: id, Layer: l, Left: k.Encoders[[3]int{l, id, 0}], Right: k.Encoders[[3]int{l, id, 1}]})
		}
	}
	return kb.NewKeymapFile(k.VPID, keymap, nil, knobs)
}

func (k *Keyboard) ImportKeymap(f *kb.KeymapFile, progress func(done, total int)) error {
	total := 0
	for _, l := range f.Keymap {
		total += len(l)
	}
	total += len(f.Knobs)
	done := 0
	step := func() {
		done++
		if progress != nil {
			progress(done, total)
		}
	}
	for layer, entries := range f.Keymap {
		if layer >= k.Layers {
			break
		}
		for _, e := range entries {
			if e.Row < k.Def.Rows && e.Col < k.Def.Cols && k.Keymap[layer][e.Row][e.Col] != e.Val {
				if err := k.SetKey(layer, e.Row, e.Col, e.Val); err != nil {
					return err
				}
			}
			step()
		}
	}
	known := map[int]bool{}
	for _, id := range k.EncoderIDs {
		known[id] = true
	}
	for _, n := range f.Knobs {
		if known[n.EI] && n.Layer < k.Layers {
			if err := k.SetEncoder(n.Layer, n.EI, false, n.Left); err != nil {
				return err
			}
			if err := k.SetEncoder(n.Layer, n.EI, true, n.Right); err != nil {
				return err
			}
		}
		step()
	}
	return nil
}

func (k *Keyboard) ResetKeymap() error {
	if err := k.KB.ResetKeymap(); err != nil {
		return err
	}
	return k.LoadKeymap()
}

func (k *Keyboard) ResetMacros() error {
	if err := k.KB.ResetMacros(); err != nil {
		return err
	}
	return k.LoadMacros()
}
