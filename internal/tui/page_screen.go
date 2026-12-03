package tui

import (
	"fmt"
	"os"
	"strconv"
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/hanzpo/kcrn/internal/kb"
)

type scrProgMsg struct {
	step        string
	done, total int
}

type scrDoneMsg struct{ err error }

type scrTimeMsg struct {
	t   time.Time
	err error
}

type screenPage struct {
	f         form
	clock     string
	wallpaper int
	color     string
	path      string
	running   bool
	ch        chan tea.Msg
	prog      scrProgMsg
}

func parseHex(s string) (r, g, b uint8, err error) {
	s = strings.TrimPrefix(strings.TrimSpace(s), "#")
	if len(s) != 6 {
		return 0, 0, 0, fmt.Errorf("type a colour such as #FF0000")
	}
	v, err := strconv.ParseUint(s, 16, 32)
	if err != nil {
		return 0, 0, 0, fmt.Errorf("type a colour such as #FF0000")
	}
	return uint8(v >> 16), uint8(v >> 8), uint8(v), nil
}

func newScreenPage(a *App) page {
	k := a.kb
	p := &screenPage{color: "#FF0000", clock: "Reading"}
	p.f.fields = []field{
		{label: "Clock", kind: fHeader},
		{label: "Time on the keyboard", kind: fInfo, getText: func() string { return p.clock }},
		{label: "Set to this computer's time", kind: fAction, action: func() tea.Cmd {
			if err := k.KB.SetScreenTime(time.Now()); err != nil {
				a.setStatus("", err)
				return nil
			}
			a.setStatus("Clock set", nil)
			return p.readTime(a)
		}},
		{label: "Clock colour", kind: fText, getText: func() string { return strings.ToUpper(p.color) },
			swatch: func() lipgloss.Style {
				r, g, b, err := parseHex(p.color)
				if err != nil {
					return lipgloss.NewStyle()
				}
				return lipgloss.NewStyle().Background(lipgloss.Color(fmt.Sprintf("#%02x%02x%02x", r, g, b)))
			},
			setText: func(s string) error {
				r, g, b, err := parseHex(s)
				if err != nil {
					return err
				}
				if err := k.KB.SetScreenFontColor(r, g, b); err != nil {
					return err
				}
				p.color = "#" + strings.TrimPrefix(strings.TrimSpace(s), "#")
				return nil
			}},
		{label: "Wallpaper", kind: fHeader},
		{label: "Style", kind: fChoice, options: []string{"1", "2", "3", "4"}, get: func() int { return p.wallpaper }, set: func(v int) error {
			if err := k.KB.SetScreenWallpaper(v + 1); err != nil {
				return err
			}
			p.wallpaper = v
			return nil
		}},
		{label: "Image file", kind: fText, getText: func() string { return p.path }, setText: func(s string) error { p.path = strings.TrimSpace(s); return nil }},
		{label: "Upload image", kind: fAction, action: func() tea.Cmd { return p.upload(a) }},
	}
	return p
}

func (p *screenPage) readTime(a *App) tea.Cmd {
	k := a.kb
	return func() tea.Msg {
		t, err := k.KB.ScreenTime()
		return scrTimeMsg{t, err}
	}
}

func (p *screenPage) upload(a *App) tea.Cmd {
	if p.path == "" {
		a.setStatus("", fmt.Errorf("type the path of a PNG, JPEG or GIF file"))
		return nil
	}
	data, err := os.ReadFile(expand(p.path))
	if err != nil {
		a.setStatus("", err)
		return nil
	}
	frames, err := kb.ScreenImages(data)
	if err != nil {
		a.setStatus("", err)
		return nil
	}
	ch := make(chan tea.Msg, 64)
	p.ch, p.running, p.prog = ch, true, scrProgMsg{step: "Getting the screen icons"}
	k := a.kb
	go func() {
		err := k.UploadWallpaper(frames, func(step string, done, total int) {
			select {
			case ch <- scrProgMsg{step, done, total}:
			default:
			}
		})
		ch <- scrDoneMsg{err}
	}()
	return waitFW(ch)
}

func (p *screenPage) name() string    { return "Screen" }
func (p *screenPage) capturing() bool { return p.running || p.f.capturing() }
func (p *screenPage) help() string {
	if p.running {
		return "uploading"
	}
	return "up down select   left right change   enter edit"
}

func (p *screenPage) update(a *App, msg tea.Msg) tea.Cmd {
	switch m := msg.(type) {
	case enterMsg:
		return p.readTime(a)
	case scrTimeMsg:
		if m.err != nil {
			p.clock = "Unknown"
		} else {
			p.clock = m.t.Format("2006-01-02 15:04")
		}
		return nil
	case scrProgMsg:
		p.prog = m
		return waitFW(p.ch)
	case scrDoneMsg:
		p.running = false
		a.setStatus("Wallpaper uploaded", m.err)
		return nil
	}
	if p.running {
		return nil
	}
	cmd, err := p.f.update(msg)
	if err != nil {
		a.setStatus("", err)
	}
	return cmd
}

func (p *screenPage) view(a *App, w, h int) string {
	t := a.t
	body := p.f.view(t, w, h-3)
	if !p.running {
		return body
	}
	line := p.prog.step
	if p.prog.total > 0 {
		bw := max(min(w-40, 40), 10)
		n := p.prog.done * bw / p.prog.total
		line = fmt.Sprintf("%-28s %s%s %3d%%", p.prog.step, t.accentText().Render(strings.Repeat("━", n)), t.dim().Render(strings.Repeat("━", bw-n)), p.prog.done*100/p.prog.total)
	}
	return body + "\n\n" + t.bold().Render(line)
}
