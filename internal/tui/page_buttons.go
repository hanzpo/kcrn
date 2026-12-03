package tui

import (
	"fmt"
	"strconv"
	"strings"

	tea "charm.land/bubbletea/v2"
	"github.com/hanzpo/kcrn/internal/device"
	"github.com/hanzpo/kcrn/internal/keycode"
	"github.com/hanzpo/kcrn/internal/mouse"
)

type btnMode int

const (
	bmList btnMode = iota
	bmCategory
	bmOption
	bmKey
	bmMacro
)

type actionChoice struct {
	label  string
	action func() (mouse.KeyAction, error)
}

type buttonsPage struct {
	cursor int
	mode   btnMode

	cat     int
	opts    []actionChoice
	opt     int
	input   lineInput
	loop    form
	macro   mouse.Macro
	keys    *keycode.Table
	focusMF bool
	dock    bool
}

func newButtonsPage(a *App) page {
	return &buttonsPage{keys: keycode.ForProtocol(12)}
}

func newDockKeysPage(a *App) page {
	return &buttonsPage{keys: keycode.ForProtocol(12), dock: true}
}

func (p *buttonsPage) cats() []string {
	if !p.dock {
		return mouseCats
	}
	var out []string
	for _, c := range mouseCats {
		if c != "Macro" && c != "Fire" {
			out = append(out, c)
		}
	}
	return out
}

func (p *buttonsPage) btns(a *App) []device.MouseButton {
	if p.dock {
		return a.mouse.DockBtns
	}
	return a.mouse.Buttons
}

func (p *buttonsPage) actions(a *App) map[int]mouse.KeyAction {
	if p.dock {
		return a.mouse.DockKeys
	}
	return a.mouse.Keys
}

func (p *buttonsPage) name() string {
	if p.dock {
		return "Dock keys"
	}
	return "Buttons"
}
func (p *buttonsPage) capturing() bool { return p.mode != bmList }

func (p *buttonsPage) help() string {
	switch p.mode {
	case bmCategory, bmOption:
		return "up down select   enter choose   esc back"
	case bmKey:
		return "type a key such as KC_A or LCTL(KC_C)   enter save   esc back"
	case bmMacro:
		return "{+KC_A} press   {-KC_A} release   {KC_A} tap   {+left} button   {50} wait ms   {scroll up}   tab loop options   enter save   esc back"
	}
	return "up down select   enter change"
}

var mouseCats = []string{"Mouse button", "Keyboard key", "Media", "Shortcut", "DPI", "Polling rate", "Macro", "Profile", "Lighting", "Fire", "Disable"}

func titleCase(s string) string { return buttonName(s) }

func (p *buttonsPage) options(a *App, cat string) []actionChoice {
	d := a.mouse
	pr := d.Info.Protocol
	var out []actionChoice
	named := func(list []mouse.Named, mk func(mouse.Protocol, string) (mouse.KeyAction, error)) {
		for _, n := range list {
			n := n
			out = append(out, actionChoice{label: titleCase(n.Name), action: func() (mouse.KeyAction, error) { return mk(pr, n.Name) }})
		}
	}
	switch cat {
	case "Mouse button":
		named(mouse.BasicKeys(pr), mouse.BasicKey)
	case "Media":
		named(mouse.MediaKeys(pr), mouse.MediaKey)
	case "Shortcut":
		named(mouse.ShortcutKeys(pr), mouse.ShortcutKey)
	case "Lighting":
		named(mouse.LightKeys(pr), mouse.LightKey)
	case "DPI":
		named(mouse.LoopKeys(), mouse.DPIKey)
	case "Polling rate":
		named(mouse.LoopKeys(), mouse.RateKey)
	case "Profile":
		for i := 0; i < max(d.Info.ProfileCount, 1); i++ {
			i := i
			out = append(out, actionChoice{label: fmt.Sprintf("Profile %d", i+1), action: func() (mouse.KeyAction, error) { return mouse.ProfileKey(pr, i) }})
		}
	case "Fire":
		for _, n := range []int{2, 3, 5, 10} {
			n := n
			out = append(out, actionChoice{label: fmt.Sprintf("Left click %d times", n), action: func() (mouse.KeyAction, error) {
				return mouse.GameKey(pr, mouse.Game{Mouse: true, Key: mouse.GameMouseLeft, Rate: 10, Count: n}), nil
			}})
		}
	}
	return out
}

func (p *buttonsPage) assign(a *App, act mouse.KeyAction) {
	b := p.btns(a)[p.cursor]
	set := a.mouse.SetKey
	if p.dock {
		set = a.mouse.SetDockKey
	}
	a.setStatus(buttonName(b.ID)+" saved", set(b.Index, act))
	p.mode = bmList
}

func qmkToMouseMods(m uint16) byte {
	if m&0x10 != 0 {
		return byte(m&0xF) << 4
	}
	return byte(m & 0xF)
}

func (p *buttonsPage) parseKey(s string, pr mouse.Protocol) (mouse.KeyAction, error) {
	v, err := p.keys.Parse(strings.ToUpper(strings.TrimSpace(s)))
	if err != nil {
		return mouse.KeyAction{}, err
	}
	kc := byte(v)
	mods := byte(0)
	if v > 0xFF {
		if v>>13 != 0 {
			return mouse.KeyAction{}, fmt.Errorf("use a key with modifiers, such as LCTL(KC_C)")
		}
		mods = qmkToMouseMods(v >> 8 & 0x1F)
	}
	return mouse.KeyboardKey(pr, mods, kc), nil
}

func (p *buttonsPage) macroText(mc mouse.Macro) string {
	var sb strings.Builder
	acts := mc.Actions
	for i := 0; i < len(acts); i++ {
		x := acts[i]
		switch x.Kind {
		case mouse.MacroDelay:
			fmt.Fprintf(&sb, "{%d}", x.Delay)
		case mouse.MacroScroll:
			if x.Up {
				sb.WriteString("{scroll up}")
			} else {
				sb.WriteString("{scroll down}")
			}
		case mouse.MacroKey, mouse.MacroMouse:
			name := x.Button
			if x.Kind == mouse.MacroKey {
				name = p.keys.Format(uint16(x.Code))
			}
			if x.Press && i+1 < len(acts) && !acts[i+1].Press && acts[i+1].Kind == x.Kind && acts[i+1].Code == x.Code && acts[i+1].Button == x.Button {
				fmt.Fprintf(&sb, "{%s}", name)
				i++
				continue
			}
			if x.Press {
				fmt.Fprintf(&sb, "{+%s}", name)
			} else {
				fmt.Fprintf(&sb, "{-%s}", name)
			}
		}
	}
	return sb.String()
}

var mouseButtons = map[string]bool{"left": true, "right": true, "middle": true, "forward": true, "backward": true}

func (p *buttonsPage) parseMacro(s string) ([]mouse.MacroAction, error) {
	var out []mouse.MacroAction
	keyAct := func(name string, press bool) (mouse.MacroAction, error) {
		if mouseButtons[strings.ToLower(name)] {
			return mouse.MacroAction{Kind: mouse.MacroMouse, Press: press, Button: strings.ToLower(name)}, nil
		}
		n := strings.ToUpper(name)
		if !strings.HasPrefix(n, "KC_") {
			n = "KC_" + n
		}
		v, err := p.keys.Parse(n)
		if err != nil || v > 0xFF {
			return mouse.MacroAction{}, fmt.Errorf("unknown key %q", name)
		}
		return mouse.MacroAction{Kind: mouse.MacroKey, Press: press, Code: byte(v)}, nil
	}
	for i := 0; i < len(s); i++ {
		c := s[i]
		if c != '{' {
			name := string(c)
			if c == ' ' {
				name = "SPC"
			}
			shift := c >= 'A' && c <= 'Z'
			if shift {
				out = append(out, mouse.MacroAction{Kind: mouse.MacroKey, Press: true, Code: 0xE1})
			}
			for _, pr := range []bool{true, false} {
				a, err := keyAct(name, pr)
				if err != nil {
					return nil, err
				}
				out = append(out, a)
			}
			if shift {
				out = append(out, mouse.MacroAction{Kind: mouse.MacroKey, Press: false, Code: 0xE1})
			}
			continue
		}
		end := strings.IndexByte(s[i:], '}')
		if end < 0 {
			return nil, fmt.Errorf("missing }")
		}
		tok := strings.TrimSpace(s[i+1 : i+end])
		i += end
		switch {
		case tok == "scroll up" || tok == "scroll down":
			out = append(out, mouse.MacroAction{Kind: mouse.MacroScroll, Press: true, Up: tok == "scroll up"})
		case strings.HasPrefix(tok, "+") || strings.HasPrefix(tok, "-"):
			a, err := keyAct(tok[1:], tok[0] == '+')
			if err != nil {
				return nil, err
			}
			out = append(out, a)
		default:
			if ms, err := strconv.Atoi(tok); err == nil {
				out = append(out, mouse.MacroAction{Kind: mouse.MacroDelay, Delay: ms})
				continue
			}
			for _, pr := range []bool{true, false} {
				a, err := keyAct(tok, pr)
				if err != nil {
					return nil, err
				}
				out = append(out, a)
			}
		}
	}
	return out, nil
}

func (p *buttonsPage) openMacro(a *App) {
	b := p.btns(a)[p.cursor]
	mc, err := a.mouse.LoadMacro(b.Index)
	if err != nil {
		mc = mouse.Macro{Index: b.Index, LoopMode: mouse.LoopCount, LoopNum: 1}
	}
	mc.Index = b.Index
	if mc.LoopNum == 0 {
		mc.LoopNum = 1
	}
	p.macro = mc
	p.input = newInput(p.macroText(mc))
	p.focusMF = false
	p.loop.fields = []field{
		{label: "Run", kind: fChoice, options: []string{"A number of times", "Until released", "Until pressed again", "Until pressed twice"},
			get: func() int { return int(p.macro.LoopMode) }, set: func(v int) error { p.macro.LoopMode = mouse.LoopMode(v); return nil }},
		{label: "Times", kind: fInt, min: 1, max: 255, get: func() int { return p.macro.LoopNum }, set: func(v int) error { p.macro.LoopNum = v; return nil },
			hidden: func() bool { return p.macro.LoopMode != mouse.LoopCount }},
	}
	p.mode = bmMacro
}

func (p *buttonsPage) saveMacro(a *App) {
	acts, err := p.parseMacro(p.input.String())
	if err != nil {
		a.setStatus("", err)
		return
	}
	p.macro.Actions = acts
	if err := a.mouse.SaveMacro(p.macro); err != nil {
		a.setStatus("", err)
		return
	}
	p.assign(a, mouse.MacroAssign(p.macro.Index))
}

func (p *buttonsPage) update(a *App, msg tea.Msg) tea.Cmd {
	d := a.mouse
	km, ok := msg.(tea.KeyPressMsg)
	if c, isClick := msg.(clickMsg); isClick && p.mode == bmList {
		if i := c.y; i >= 0 && i < len(p.btns(a)) {
			p.cursor = i
		}
		return nil
	}
	if !ok {
		return nil
	}
	s := km.String()
	switch p.mode {
	case bmList:
		switch s {
		case "up", "k":
			p.cursor = max(p.cursor-1, 0)
		case "down", "j":
			p.cursor = min(p.cursor+1, len(p.btns(a))-1)
		case "enter":
			p.mode, p.cat = bmCategory, 0
		}
	case bmCategory:
		switch s {
		case "esc":
			p.mode = bmList
		case "up", "k":
			p.cat = max(p.cat-1, 0)
		case "down", "j":
			p.cat = min(p.cat+1, len(p.cats())-1)
		case "enter":
			switch p.cats()[p.cat] {
			case "Keyboard key":
				p.mode, p.input = bmKey, newInput("")
			case "Macro":
				p.openMacro(a)
			case "Disable":
				p.assign(a, mouse.DisableKey(d.Info.Protocol))
			default:
				p.opts, p.opt, p.mode = p.options(a, p.cats()[p.cat]), 0, bmOption
				if len(p.opts) == 0 {
					p.mode = bmCategory
					a.setStatus("", fmt.Errorf("this mouse has no %s functions", strings.ToLower(p.cats()[p.cat])))
				}
			}
		}
	case bmOption:
		switch s {
		case "esc":
			p.mode = bmCategory
		case "up", "k":
			p.opt = max(p.opt-1, 0)
		case "down", "j":
			p.opt = min(p.opt+1, len(p.opts)-1)
		case "enter":
			act, err := p.opts[p.opt].action()
			if err != nil {
				a.setStatus("", err)
				return nil
			}
			p.assign(a, act)
		}
	case bmKey:
		switch s {
		case "esc":
			p.mode = bmCategory
		case "enter":
			act, err := p.parseKey(p.input.String(), d.Info.Protocol)
			if err != nil {
				a.setStatus("", err)
				return nil
			}
			p.assign(a, act)
		default:
			p.input.handle(km)
		}
	case bmMacro:
		switch {
		case s == "esc" && !p.loop.capturing():
			p.mode = bmCategory
		case s == "tab" && !p.loop.capturing():
			p.focusMF = !p.focusMF
		case p.focusMF:
			if _, err := p.loop.update(msg); err != nil {
				a.setStatus("", err)
			}
		case s == "enter":
			p.saveMacro(a)
		default:
			p.input.handle(km)
		}
	}
	return nil
}

func actionLabel(d *device.Mouse, kt *keycode.Table, act mouse.KeyAction) string {
	switch act.Type {
	case mouse.FunRemove:
		return "Default"
	case mouse.FunKeyboard:
		var parts []string
		for i, n := range []string{"Ctrl", "Shift", "Alt", "Win", "RCtrl", "RShift", "RAlt", "RWin"} {
			if act.Mods&(1<<i) != 0 {
				parts = append(parts, n)
			}
		}
		for _, k := range act.Keys {
			if k != 0 {
				parts = append(parts, ShortKey(kt, k))
			}
		}
		return "Key " + strings.Join(parts, "+")
	case mouse.FunMacro:
		return fmt.Sprintf("Macro %d", act.Macro)
	case mouse.FunDisable:
		return "Disabled"
	case mouse.FunFn:
		return "Fn"
	case mouse.FunProfile:
		return fmt.Sprintf("Profile %d", act.Profile+1)
	case mouse.FunGame:
		return "Fire"
	}
	if act.Name != "" {
		prefix := map[mouse.FunType]string{mouse.FunDPI: "DPI ", mouse.FunPollingRate: "Polling rate ", mouse.FunLight: ""}[act.Type]
		return prefix + strings.ToLower(titleCase(act.Name))
	}
	return act.Type.String()
}

func ShortKey(kt *keycode.Table, k byte) string {
	return strings.TrimPrefix(kt.Format(uint16(k)), "KC_")
}

func (p *buttonsPage) view(a *App, w, h int) string {
	t := a.t
	d := a.mouse
	var out []string
	for i, b := range p.btns(a) {
		line := padRight(buttonName(b.ID), 22) + actionLabel(d, p.keys, p.actions(a)[b.Index])
		if i == p.cursor {
			out = append(out, t.sel().Render(line))
		} else {
			out = append(out, t.text().Render(line))
		}
	}
	out = append(out, "")
	switch p.mode {
	case bmCategory:
		out = append(out, t.bold().Render("Set "+buttonName(p.btns(a)[p.cursor].ID)+" to"))
		for i, c := range p.cats() {
			if i == p.cat {
				out = append(out, t.sel().Render(" "+c+" "))
			} else {
				out = append(out, t.text().Render(" "+c))
			}
		}
	case bmOption:
		out = append(out, t.bold().Render(p.cats()[p.cat]))
		for i, o := range p.opts {
			if i == p.opt {
				out = append(out, t.sel().Render(" "+o.label+" "))
			} else {
				out = append(out, t.text().Render(" "+o.label))
			}
		}
	case bmKey:
		out = append(out, t.bold().Render("Keyboard key"), p.input.view(t, true))
	case bmMacro:
		out = append(out, t.bold().Render("Macro"), p.input.view(t, !p.focusMF), "")
		lv := p.loop.view(t, w, 4)
		if !p.focusMF {
			lv = t.dim().Render(plainForm(lv))
		}
		out = append(out, lv)
	}
	return strings.Join(out, "\n")
}
