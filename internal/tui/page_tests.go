package tui

import (
	"fmt"
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/hanzpo/kcrn/internal/definition"
)

type testsPage struct {
	tabs    []string
	tab     int
	pane    keyPane
	running bool
	gen     int
	now     [][]bool
	seen    map[[2]int]bool
	travel  map[[2]int]int
	events  []string
	typing  typingTest
}

type pollMsg struct{ gen int }

func newTestsPage(a *App) page {
	p := &testsPage{tabs: []string{"Matrix", "Key events", "Typing"}, seen: map[[2]int]bool{}, travel: map[[2]int]int{}}
	if a.kb.HE != nil {
		p.tabs = []string{"Matrix", "Switch travel", "Key events", "Typing"}
	}
	return p
}

func (p *testsPage) name() string { return "Tests" }
func (p *testsPage) cur() string  { return p.tabs[p.tab] }
func (p *testsPage) capturing() bool {
	return p.running && p.cur() == "Key events" || p.cur() == "Typing" && p.typing.running
}

func (p *testsPage) help() string {
	switch {
	case p.cur() == "Typing" && p.typing.running:
		return "type the words   esc stop"
	case p.cur() == "Typing":
		return "enter new test   [ ] tab"
	case p.cur() == "Key events" && p.running:
		return "press keys to see what the computer gets   esc stop"
	case p.running:
		return "press keys on the keyboard   r clear   enter stop   [ ] tab"
	case p.cur() == "Switch travel":
		return "arrows select key   enter start   [ ] tab"
	}
	return "enter start   [ ] tab"
}

func (p *testsPage) poll() tea.Cmd {
	gen := p.gen
	return tea.Tick(40*time.Millisecond, func(time.Time) tea.Msg { return pollMsg{gen} })
}

func (p *testsPage) update(a *App, msg tea.Msg) tea.Cmd {
	k := a.kb
	switch m := msg.(type) {
	case enterMsg:
		p.running = false
		p.gen++
	case pollMsg:
		if m.gen != p.gen || !p.running || a.pages[a.cur] != page(p) {
			return nil
		}
		switch p.cur() {
		case "Matrix":
			st, err := k.KB.MatrixState(k.Def.Rows, k.Def.Cols)
			if err != nil {
				a.setStatus("", err)
				p.running = false
				return nil
			}
			p.now = st
			for r := range st {
				for c, on := range st[r] {
					if on {
						p.seen[[2]int{r, c}] = true
					}
				}
			}
		case "Switch travel":
			key := p.pane.current()
			v, err := k.KB.RealtimeTravel(k.HE.Version, key.Row, key.Col)
			if err != nil {
				a.setStatus("", err)
				p.running = false
				return nil
			}
			p.travel[[2]int{key.Row, key.Col}] = v
		}
		return p.poll()
	case tea.KeyPressMsg:
		s := m.String()
		if p.cur() == "Typing" {
			switch {
			case p.typing.running && s == "esc":
				p.typing.running = false
				return nil
			case p.typing.running:
				p.typing.key(s, m.Text)
				return nil
			case s == "enter":
				p.typing.reset(30)
				return nil
			}
		}
		if p.running && p.cur() == "Key events" {
			if s == "esc" {
				p.running = false
				return nil
			}
			p.events = append(p.events, s)
			if len(p.events) > 200 {
				p.events = p.events[len(p.events)-200:]
			}
			return nil
		}
		switch s {
		case "]", "[":
			d := 1
			if s == "[" {
				d = len(p.tabs) - 1
			}
			p.tab = (p.tab + d) % len(p.tabs)
			p.running = false
			p.gen++
			if p.cur() == "Typing" && len(p.typing.target) == 0 {
				p.typing.reset(30)
			}
		case "enter":
			p.running = !p.running
			p.gen++
			if p.running && p.cur() != "Key events" {
				return p.poll()
			}
		case "r":
			p.seen = map[[2]int]bool{}
			p.events = nil
		default:
			if p.cur() == "Switch travel" {
				p.pane.handle(msg)
			}
		}
	case clickMsg:
		if p.cur() == "Switch travel" {
			p.pane.handle(msg)
		}
	}
	return nil
}

func (p *testsPage) view(a *App, w, h int) string {
	t := a.t
	k := a.kb
	var tabs []string
	for i, s := range p.tabs {
		if i == p.tab {
			tabs = append(tabs, t.sel().Render(" "+s+" "))
		} else {
			tabs = append(tabs, t.dim().Render(" "+s+" "))
		}
	}
	state := t.dim().Render("   stopped")
	if p.running {
		state = t.okStyle().Render("   running")
	}
	out := []string{strings.Join(tabs, " ") + state, ""}
	if p.cur() == "Typing" {
		out[0] = strings.Join(tabs, " ")
		return strings.Join(append(out, p.typing.view(t, w)), "\n")
	}
	if p.cur() == "Key events" {
		if len(p.events) == 0 {
			out = append(out, t.dim().Render("Press enter, then type. Each key the computer gets shows here."))
		}
		line := strings.Join(p.events, "  ")
		rs := []rune(line)
		if len(rs) > w*(h-4) {
			rs = rs[len(rs)-w*(h-4):]
		}
		out = append(out, lipgloss.NewStyle().Width(w).Render(string(rs)))
		return strings.Join(out, "\n")
	}
	p.pane.ensure(k.VisibleKeys(), w)
	p.pane.y = len(out)
	pressed := lipgloss.NewStyle().Background(t.accent)
	seen := lipgloss.NewStyle().Background(t.ok)
	white := lipgloss.NewStyle().Foreground(lipgloss.Color("#ffffff"))
	if p.cur() == "Matrix" {
		p.pane.kv.selected = -1
	}
	out = append(out, p.pane.kv.render(t, func(i int, key definition.Key) capLook {
		top, _ := k.Label(k.Keymap[0][key.Row][key.Col])
		l := capLook{top: top, bg: t.capFor(key.Color), fg: lipgloss.NewStyle().Foreground(t.keyFg)}
		pos := [2]int{key.Row, key.Col}
		switch p.cur() {
		case "Matrix":
			if key.Row < len(p.now) && key.Col < len(p.now[key.Row]) && p.now[key.Row][key.Col] {
				l.bg, l.fg = pressed, white
			} else if p.seen[pos] {
				l.bg, l.fg = seen, white
			}
		case "Switch travel":
			if v, ok := p.travel[pos]; ok {
				l.bottom = fmt.Sprintf("%.2f", float64(v)*heUnit(a))
			}
		}
		return l
	}), "")
	if p.cur() == "Matrix" {
		p.pane.kv.selected = 0
		total := len(k.VisibleKeys())
		out = append(out, t.text().Render(fmt.Sprintf("%d of %d keys pressed at least once", len(p.seen), total)))
	} else {
		key := p.pane.current()
		v := p.travel[[2]int{key.Row, key.Col}]
		mm := float64(v) * heUnit(a)
		n := 40
		fill := min(int(mm/4.0*float64(n)), n)
		bar := lipgloss.NewStyle().Foreground(t.accent).Render(strings.Repeat("━", fill)) + lipgloss.NewStyle().Foreground(t.faint).Render(strings.Repeat("━", n-fill))
		out = append(out, t.text().Render(fmt.Sprintf("Travel  %.2f mm  ", mm))+bar)
	}
	return strings.Join(out, "\n")
}

func heUnit(a *App) float64 {
	if a.kb.Profiles.Unit > 0 {
		return a.kb.Profiles.Unit
	}
	return 0.1
}
