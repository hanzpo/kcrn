package tui

import (
	tea "charm.land/bubbletea/v2"
	"github.com/hanzpo/kcrn/internal/definition"
)

type keyPane struct {
	kv    *kbView
	w     int
	y     int
	multi bool
}

func (kp *keyPane) ensure(keys []definition.Key, w int) {
	if kp.kv == nil || kp.w != w || len(kp.kv.keys) != len(keys) {
		sel, marks := 0, map[int]bool{}
		if kp.kv != nil {
			sel, marks = kp.kv.selected, kp.kv.marked
		}
		kp.kv = layoutKeyboard(keys, w)
		kp.kv.selected = min(sel, max(len(keys)-1, 0))
		kp.kv.marked = marks
		kp.w = w
	}
}

func (kp *keyPane) handle(msg tea.Msg) bool {
	if kp.kv == nil {
		return false
	}
	switch m := msg.(type) {
	case tea.KeyPressMsg:
		switch m.String() {
		case "left", "h":
			kp.kv.move(-1, 0)
		case "right", "l":
			kp.kv.move(1, 0)
		case "up", "k":
			kp.kv.move(0, -1)
		case "down", "j":
			kp.kv.move(0, 1)
		case "space", " ":
			if kp.multi {
				kp.kv.marked[kp.kv.selected] = !kp.kv.marked[kp.kv.selected]
			}
		case "a":
			if !kp.multi {
				return false
			}
			for i := range kp.kv.keys {
				kp.kv.marked[i] = true
			}
		case "n":
			if !kp.multi {
				return false
			}
			kp.kv.marked = map[int]bool{}
		default:
			return false
		}
		return true
	case clickMsg:
		if i := kp.kv.hit(m.x, m.y-kp.y); i >= 0 {
			kp.kv.selected = i
			if kp.multi {
				kp.kv.marked[i] = !kp.kv.marked[i]
			}
			return true
		}
	}
	return false
}

func (kp *keyPane) targets() []definition.Key {
	var out []definition.Key
	for i, k := range kp.kv.keys {
		if kp.kv.marked[i] {
			out = append(out, k)
		}
	}
	if len(out) == 0 && len(kp.kv.keys) > 0 {
		out = append(out, kp.kv.keys[kp.kv.selected])
	}
	return out
}

func (kp *keyPane) current() definition.Key { return kp.kv.keys[kp.kv.selected] }
