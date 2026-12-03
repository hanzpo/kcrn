package tui

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	tea "charm.land/bubbletea/v2"
	"github.com/hanzpo/kcrn/internal/kb"
)

type settingsPage struct {
	f       form
	path    string
	confirm string
}

func (p *settingsPage) name() string    { return "Settings" }
func (p *settingsPage) capturing() bool { return p.f.capturing() || p.confirm != "" }
func (p *settingsPage) help() string {
	if p.confirm != "" {
		return "y confirm   any other key cancel"
	}
	return "up down select   left right change   enter edit or run"
}

func fileName(s string) string {
	s = strings.ToLower(strings.TrimSpace(s))
	s = strings.Map(func(r rune) rune {
		if r >= 'a' && r <= 'z' || r >= '0' && r <= '9' {
			return r
		}
		return '-'
	}, s)
	return strings.Trim(s, "-")
}

func pollOptions(mask byte) ([]string, []int) {
	var names []string
	var vals []int
	for i := 0; i < 7; i++ {
		if mask == 0 && i < 3 {
			continue
		}
		if mask != 0 && mask&(1<<i) == 0 {
			continue
		}
		names, vals = append(names, fmt.Sprintf("%d Hz", kb.PollRateHz(i))), append(vals, i)
	}
	return names, vals
}

func newSettingsPage(a *App) page {
	k := a.kb
	p := &settingsPage{path: fileName(k.Name()) + "-keymap.json"}
	f := &p.f
	if labels := k.Def.Layout.Labels; len(labels) > 0 {
		f.fields = append(f.fields, field{label: "Layout", kind: fHeader})
		for i, l := range labels {
			i := i
			set := func(v int) error {
				err := k.SetLayoutOption(i, v)
				if km, ok := a.pages[0].(*keymapPage); ok {
					km.kv = nil
				}
				return err
			}
			if len(l.Options) == 0 {
				f.fields = append(f.fields, field{label: l.Name, kind: fToggle, get: func() int { return k.LayoutOption(i) }, set: set})
			} else {
				f.fields = append(f.fields, field{label: l.Name, kind: fChoice, options: l.Options, get: func() int { return k.LayoutOption(i) }, set: set})
			}
		}
	}
	if k.Debounce != nil || k.Sleep != nil || k.PollRate != nil || k.NKRO != nil || k.Performance != nil || k.Language != nil || k.DIP != nil {
		f.fields = append(f.fields, field{label: "Keyboard", kind: fHeader})
	}
	if d := k.Debounce; d != nil {
		save := func(fn func(v int)) func(int) error {
			return func(v int) error {
				old := *d
				fn(v)
				if err := k.KB.SetDebounce(*d); err != nil {
					*d = old
					return err
				}
				return nil
			}
		}
		if d.Kind == kb.DebounceTeLink {
			f.fields = append(f.fields,
				field{label: "Press debounce", kind: fInt, min: 0, max: 50, unit: " ms", get: func() int { return d.Press }, set: save(func(v int) { d.Press = v })},
				field{label: "Release debounce", kind: fInt, min: 0, max: 50, unit: " ms", get: func() int { return d.Release }, set: save(func(v int) { d.Release = v })})
		} else {
			names := []string{"Defer global", "Defer per row", "Defer per key", "Eager per row", "Eager per key", "Eager down, defer up", "None"}
			f.fields = append(f.fields,
				field{label: "Debounce mode", kind: fChoice, options: names, get: func() int { return d.Type }, set: save(func(v int) { d.Type = v })},
				field{label: "Debounce time", kind: fInt, min: 0, max: 50, unit: " ms", get: func() int { return d.TimeMS }, set: save(func(v int) { d.TimeMS = v }),
					hidden: func() bool { return d.Type == len(names)-1 }})
		}
	}
	if s := k.Sleep; s != nil {
		save := func(fn func(v int)) func(int) error {
			return func(v int) error {
				old := *s
				fn(v)
				if err := k.KB.SetSleep(*s); err != nil {
					*s = old
					return err
				}
				return nil
			}
		}
		f.fields = append(f.fields,
			field{label: "Backlight off after", kind: fInt, min: 5, max: 65535, step: 5, format: duration, get: func() int { return s.BacklightOff }, set: save(func(v int) { s.BacklightOff = v })},
			field{label: "Sleep after", kind: fInt, min: 60, max: 65535, step: 60, format: duration, get: func() int { return s.Sleep }, set: save(func(v int) { s.Sleep = v })})
		if s.HasHEScan {
			f.fields = append(f.fields, field{label: "Idle scan after", kind: fInt, min: 60, max: 65535, step: 60, format: duration, get: func() int { return s.HEScanOff }, set: save(func(v int) { s.HEScanOff = v })})
		}
	}
	if pr := k.PollRate; pr != nil {
		save := func(fn func(v int)) func(int) error {
			return func(v int) error {
				old := *pr
				fn(v)
				if err := k.KB.SetPollRate(*pr); err != nil {
					*pr = old
					return err
				}
				return nil
			}
		}
		n, v := pollOptions(pr.USBMask)
		f.fields = append(f.fields, field{label: "Polling rate, cable", kind: fChoice, options: n, values: v, get: func() int { return pr.USB }, set: save(func(x int) { pr.USB = x })})
		if pr.New && pr.WirelessMk != 0 {
			n, v := pollOptions(pr.WirelessMk)
			f.fields = append(f.fields, field{label: "Polling rate, 2.4 GHz", kind: fChoice, options: n, values: v, get: func() int { return pr.Wireless }, set: save(func(x int) { pr.Wireless = x })})
		}
	}
	if n := k.NKRO; n != nil {
		f.fields = append(f.fields, field{label: "N-key rollover", kind: fToggle, get: func() int { return b2i(n.On) },
			set: func(v int) error {
				if err := k.KB.SetNKRO(v == 1); err != nil {
					return err
				}
				n.On = v == 1
				return nil
			}})
	}
	if pf := k.Performance; pf != nil {
		f.fields = append(f.fields, field{label: "Power mode", kind: fChoice, options: []string{"Battery saver", "Normal", "High performance"},
			get: func() int { return pf.Mode },
			set: func(v int) error {
				np := *pf
				np.Mode = v
				if err := k.KB.SetPerformance(np); err != nil {
					return err
				}
				*pf = np
				return nil
			}})
	}
	if d := k.DIP; d != nil {
		f.fields = append(f.fields, field{label: "DIP switch controls", kind: fChoice, options: []string{"Polling rate", "Profile"}, values: []int{1, 2},
			get: func() int { return *d },
			set: func(v int) error {
				if err := k.KB.SetDIPFunction(v); err != nil {
					return err
				}
				*d = v
				return nil
			}})
	}
	if k.Language != nil && len(k.Langs) > 0 {
		var names []string
		var vals []int
		for i, l := range k.Langs {
			names, vals = append(names, l.Name), append(vals, i+1)
		}
		f.fields = append(f.fields, field{label: "Keymap language", kind: fChoice, options: names, values: vals,
			get: func() int { return *k.Language }, set: k.SetLanguage})
	}
	f.fields = append(f.fields,
		field{label: "Keymap file", kind: fHeader},
		field{label: "File", kind: fText, getText: func() string { return p.path }, setText: func(s string) error { p.path = s; return nil }},
		field{label: "Save keymap to file", kind: fAction, action: func() tea.Cmd { return p.export(a) }},
		field{label: "Load keymap from file", kind: fAction, action: func() tea.Cmd { return p.load(a) }},
		field{label: "Reset", kind: fHeader},
		field{label: "Reset keymap to default", kind: fAction, action: func() tea.Cmd { p.confirm = "keymap"; return nil }},
	)
	if k.MacroCount > 0 {
		f.fields = append(f.fields, field{label: "Clear all macros", kind: fAction, action: func() tea.Cmd { p.confirm = "macros"; return nil }})
	}
	if k.Features.BootloaderJump {
		f.fields = append(f.fields, field{label: "Restart into bootloader", kind: fAction, action: func() tea.Cmd { p.confirm = "bootloader"; return nil }})
	}
	return p
}

func duration(s int) string {
	switch {
	case s%3600 == 0:
		return fmt.Sprintf("%d h", s/3600)
	case s >= 60 && s%60 == 0:
		return fmt.Sprintf("%d min", s/60)
	case s > 60:
		return fmt.Sprintf("%d min %d s", s/60, s%60)
	}
	return fmt.Sprintf("%d s", s)
}

func expand(path string) string {
	if strings.HasPrefix(path, "~/") {
		if h, err := os.UserHomeDir(); err == nil {
			return filepath.Join(h, path[2:])
		}
	}
	return path
}

func (p *settingsPage) export(a *App) tea.Cmd {
	f, err := a.kb.ExportKeymap()
	if err == nil {
		var data []byte
		data, err = json.MarshalIndent(f, "", "  ")
		if err == nil {
			err = os.WriteFile(expand(p.path), data, 0o644)
		}
	}
	a.setStatus("Saved keymap to "+p.path, err)
	return nil
}

func (p *settingsPage) load(a *App) tea.Cmd {
	data, err := os.ReadFile(expand(p.path))
	if err != nil {
		a.setStatus("", err)
		return nil
	}
	f, err := kb.ParseKeymapFile(data, a.kb.VPID)
	if err != nil {
		a.setStatus("", err)
		return nil
	}
	a.setStatus("Loaded keymap from "+p.path, a.kb.ImportKeymap(f, nil))
	return nil
}

func (p *settingsPage) update(a *App, msg tea.Msg) tea.Cmd {
	if p.confirm != "" {
		km, ok := msg.(tea.KeyPressMsg)
		if !ok {
			return nil
		}
		what := p.confirm
		p.confirm = ""
		if km.String() != "y" {
			a.setStatus("Cancelled", nil)
			return nil
		}
		switch what {
		case "keymap":
			a.setStatus("Keymap reset", a.kb.ResetKeymap())
		case "macros":
			a.setStatus("Macros cleared", a.kb.ResetMacros())
		case "bootloader":
			st, err := a.kb.KB.JumpBootloader()
			if err == nil {
				a.setStatus(fmt.Sprintf("Keyboard is restarting into the bootloader (state %d). Use the Firmware page to flash it.", st), nil)
			} else {
				a.setStatus("", err)
			}
		}
		return nil
	}
	cmd, err := p.f.update(msg)
	if err != nil {
		a.setStatus("", err)
	}
	return cmd
}

func (p *settingsPage) view(a *App, w, h int) string {
	body := p.f.view(a.t, w, h-2)
	if p.confirm != "" {
		q := map[string]string{
			"keymap":     "Reset every layer to the default keymap?",
			"macros":     "Delete all macros?",
			"bootloader": "Restart the keyboard into its bootloader? It stops typing until you flash it or unplug it.",
		}[p.confirm]
		body += "\n\n" + a.t.errStyle().Render(q+" Press y to confirm.")
	}
	return body
}
