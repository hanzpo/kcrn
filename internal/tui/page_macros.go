package tui

import (
	"fmt"
	"strings"

	tea "charm.land/bubbletea/v2"
	"github.com/hanzpo/kcrn/internal/kb"
)

type macrosPage struct {
	cursor    int
	editing   bool
	recording bool
	input     lineInput
	offset    int
}

func newMacrosPage(*App) page { return &macrosPage{} }

func (p *macrosPage) name() string    { return "Macros" }
func (p *macrosPage) capturing() bool { return p.editing || p.recording }
func (p *macrosPage) help() string {
	switch {
	case p.recording:
		return "type keys to record   esc stop"
	case p.editing:
		return "enter save   esc cancel   {KC_ENT} tap   {+KC_LSFT} hold   {-KC_LSFT} release   {100} wait ms"
	}
	return "up down select   enter edit   r record   backspace clear   + - repeat"
}

func (p *macrosPage) keyName(a *App) func(uint8) string {
	return func(v uint8) string { return a.kb.Keycodes.Format(uint16(v)) }
}

func (p *macrosPage) keyCode(a *App) func(string) (uint8, error) {
	return func(s string) (uint8, error) {
		name := strings.ToUpper(s)
		if !strings.HasPrefix(name, "KC_") {
			name = "KC_" + name
		}
		v, err := a.kb.Keycodes.Parse(name)
		if err != nil {
			return 0, err
		}
		if v > 0xFF {
			return 0, fmt.Errorf("%s cannot be used in a macro", s)
		}
		return uint8(v), nil
	}
}

func (p *macrosPage) save(a *App, i int, m kb.Macro) error {
	old := a.kb.Macros[i]
	a.kb.Macros[i] = m
	if used := a.kb.MacroBytesUsed(); used > a.kb.MacroSize {
		a.kb.Macros[i] = old
		return fmt.Errorf("macros use %d bytes, the keyboard holds %d", used, a.kb.MacroSize)
	}
	if err := a.kb.SaveMacros(); err != nil {
		a.kb.Macros[i] = old
		return err
	}
	return nil
}

var termKeys = map[string]string{
	"enter": "KC_ENT", "tab": "KC_TAB", "backspace": "KC_BSPC", "delete": "KC_DEL", "up": "KC_UP", "down": "KC_DOWN",
	"left": "KC_LEFT", "right": "KC_RGHT", "home": "KC_HOME", "end": "KC_END", "pgup": "KC_PGUP", "pgdown": "KC_PGDN",
	"insert": "KC_INS", "space": "KC_SPC",
}

func (p *macrosPage) record(a *App, k tea.KeyPressMsg) {
	s := k.String()
	m := a.kb.Macros[p.cursor]
	if k.Text != "" && len(s) == 1 {
		if n := len(m); n > 0 && m[n-1].Kind == kb.MacroText {
			m[n-1].Text += k.Text
		} else {
			m = append(m, kb.MacroAction{Kind: kb.MacroText, Text: k.Text})
		}
		a.kb.Macros[p.cursor] = m
		return
	}
	mods := []string{}
	base := s
	for _, pre := range []string{"ctrl+", "alt+", "shift+", "super+"} {
		if strings.HasPrefix(base, pre) {
			mods = append(mods, map[string]string{"ctrl+": "KC_LCTL", "alt+": "KC_LALT", "shift+": "KC_LSFT", "super+": "KC_LGUI"}[pre])
			base = strings.TrimPrefix(base, pre)
		}
	}
	name, ok := termKeys[base]
	if !ok {
		if len(base) >= 2 && base[0] == 'f' {
			name = "KC_" + strings.ToUpper(base)
		} else if len(base) == 1 {
			name = "KC_" + strings.ToUpper(base)
		}
	}
	code, err := p.keyCode(a)(name)
	if err != nil {
		a.setStatus("", fmt.Errorf("cannot record %s", s))
		return
	}
	for _, md := range mods {
		c, _ := p.keyCode(a)(md)
		m = append(m, kb.MacroAction{Kind: kb.MacroDown, Keycode: c})
	}
	m = append(m, kb.MacroAction{Kind: kb.MacroTap, Keycode: code})
	for i := len(mods) - 1; i >= 0; i-- {
		c, _ := p.keyCode(a)(mods[i])
		m = append(m, kb.MacroAction{Kind: kb.MacroUp, Keycode: c})
	}
	a.kb.Macros[p.cursor] = m
}

func (p *macrosPage) update(a *App, msg tea.Msg) tea.Cmd {
	k := a.kb
	switch m := msg.(type) {
	case tea.KeyPressMsg:
		if p.recording {
			if m.String() == "esc" {
				p.recording = false
				a.setStatus("Macro saved", p.save(a, p.cursor, k.Macros[p.cursor]))
				return nil
			}
			p.record(a, m)
			return nil
		}
		if p.editing {
			switch m.String() {
			case "esc":
				p.editing = false
			case "enter":
				mac, err := kb.ParseMacro(p.input.String(), p.keyCode(a))
				if err != nil {
					a.setStatus("", err)
					return nil
				}
				p.editing = false
				a.setStatus("Macro saved", p.save(a, p.cursor, mac))
			default:
				p.input.handle(m)
			}
			return nil
		}
		switch m.String() {
		case "up", "k":
			p.cursor = max(p.cursor-1, 0)
		case "down", "j":
			p.cursor = min(p.cursor+1, len(k.Macros)-1)
		case "enter":
			p.editing = true
			p.input = newInput(kb.FormatMacro(k.Macros[p.cursor], p.keyName(a)))
		case "r":
			p.recording = true
			k.Macros[p.cursor] = nil
		case "backspace", "delete":
			a.setStatus("Macro cleared", p.save(a, p.cursor, nil))
		case "+", "=", "-":
			if p.cursor < len(k.MacroRepeats) {
				v := k.MacroRepeats[p.cursor]
				if m.String() == "-" {
					v = max(v-1, 0)
				} else {
					v = min(v+1, 255)
				}
				if err := k.KB.SetMacroRepeat(p.cursor, v); err != nil {
					a.setStatus("", err)
					return nil
				}
				k.MacroRepeats[p.cursor] = v
			}
		}
	case clickMsg:
		i := m.y - 2 + p.offset
		if i >= 0 && i < len(k.Macros) && !p.editing && !p.recording {
			p.cursor = i
		}
	}
	return nil
}

func (p *macrosPage) view(a *App, w, h int) string {
	t := a.t
	k := a.kb
	out := []string{t.dim().Render(fmt.Sprintf("%d of %d bytes used", k.MacroBytesUsed(), k.MacroSize)), ""}
	rows := max(h-6, 3)
	if p.cursor < p.offset {
		p.offset = p.cursor
	}
	if p.cursor >= p.offset+rows {
		p.offset = p.cursor - rows + 1
	}
	for i := p.offset; i < len(k.Macros) && i < p.offset+rows; i++ {
		label := padRight(fmt.Sprintf("M%d", i), 5)
		text := kb.FormatMacro(k.Macros[i], p.keyName(a))
		rep := ""
		if i < len(k.MacroRepeats) && k.MacroRepeats[i] > 1 {
			rep = t.dim().Render(fmt.Sprintf("  repeat %d", k.MacroRepeats[i]))
		}
		switch {
		case i == p.cursor && p.editing:
			out = append(out, t.text().Render(label)+p.input.view(t, true))
		case i == p.cursor && p.recording:
			out = append(out, t.text().Render(label)+t.text().Render(text)+t.errStyle().Render("  recording"))
		case i == p.cursor:
			if text == "" {
				text = " "
			}
			out = append(out, t.sel().Render(label+truncate(text, w-8))+rep)
		default:
			if text == "" {
				out = append(out, t.dim().Render(label))
			} else {
				out = append(out, t.dim().Render(label)+t.text().Render(truncate(text, w-8))+rep)
			}
		}
	}
	return strings.Join(out, "\n")
}

func truncate(s string, n int) string {
	r := []rune(s)
	if n <= 1 || len(r) <= n {
		return s
	}
	return string(r[:n-1]) + "…"
}
