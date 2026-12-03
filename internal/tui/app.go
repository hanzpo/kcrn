package tui

import (
	"fmt"
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/hanzpo/kcrn/internal/definition"
	"github.com/hanzpo/kcrn/internal/device"
	"github.com/hanzpo/kcrn/internal/emu"
	"github.com/hanzpo/kcrn/internal/hidio"
)

type Options struct {
	Demo    bool
	DefFile string
	Offline bool
}

type page interface {
	name() string
	update(a *App, msg tea.Msg) tea.Cmd
	view(a *App, w, h int) string
	help() string
	capturing() bool
}

type screen int

const (
	scrPick screen = iota
	scrLoading
	scrMain
)

type App struct {
	opts   Options
	t      theme
	w, h   int
	screen screen
	defs   *definition.Client

	cands   []device.Candidate
	candIdx int
	scanErr error
	loading string

	kb    *device.Keyboard
	mouse *device.Mouse
	recv  *device.Receiver
	conn  *hidio.Conn
	pages []page
	cur   int

	status    string
	statusErr bool
	statusAt  time.Time
	contentX  int
	contentY  int
	sidebarW  int
	quitting  bool
}

func New(opts Options) *App {
	d := definition.NewClient()
	d.Offline = opts.Offline
	return &App{opts: opts, t: newTheme(true), defs: d, sidebarW: 16}
}

type scanMsg struct {
	cands []device.Candidate
	err   error
}

type connectedMsg struct {
	kb    *device.Keyboard
	mouse *device.Mouse
	recv  *device.Receiver
	conn  *hidio.Conn
	err   error
}

type statusMsg struct {
	text string
	err  error
}

type tickMsg time.Time

func scan() tea.Msg {
	cs, err := device.Discover()
	return scanMsg{cs, err}
}

func (a *App) Init() tea.Cmd {
	if a.opts.Demo {
		a.screen = scrLoading
		a.loading = "Opening demo keyboard"
		return tea.Batch(tea.RequestBackgroundColor, a.connectDemo)
	}
	return tea.Batch(tea.RequestBackgroundColor, scan)
}

func (a *App) connectDemo() tea.Msg {
	def, err := definition.Parse(emu.DemoDefinition)
	if err != nil {
		return connectedMsg{err: err}
	}
	k := emu.NewDemo()
	conn := hidio.NewConn(k, 32)
	info := hidio.Info{VID: k.VID, PID: k.PID, Product: "Demo 75"}
	kbd, err := device.OpenKeyboard(info, conn, device.Options{Def: def})
	if err != nil {
		conn.Close()
		return connectedMsg{err: err}
	}
	return connectedMsg{kb: kbd, conn: conn}
}

func (a *App) connect(c device.Candidate) tea.Cmd {
	defs, defFile := a.defs, a.opts.DefFile
	return func() tea.Msg {
		if c.Kind == device.KindMouse || c.Kind == device.KindBridge {
			mc, ok := device.FindMouse(c.VID, c.PID)
			if !ok {
				return connectedMsg{err: fmt.Errorf("%s has no mouse interface kcrn can use", c.Name)}
			}
			wm := 0
			if c.Kind == device.KindBridge {
				wm = 1
			}
			m, err := device.OpenMouseCandidate(mc, wm, c.VPID(), defs)
			if err != nil {
				return connectedMsg{err: err}
			}
			return connectedMsg{mouse: m}
		}
		if c.VIA == nil {
			return connectedMsg{err: fmt.Errorf("%s has no configuration interface kcrn can use", c.Name)}
		}
		t, err := hidio.OpenPath(c.VIA.Path)
		if err != nil {
			return connectedMsg{err: openHint(err)}
		}
		conn := hidio.NewConn(t, 32)
		if c.Kind == device.KindReceiver {
			r, err := device.ProbeReceiver(conn)
			if err != nil {
				conn.Close()
				return connectedMsg{err: err}
			}
			out := connectedMsg{recv: r, conn: conn}
			if slot, ok := r.ConnectedKeyboard(); ok {
				kbd, err := device.OpenKeyboard(*c.VIA, conn, device.Options{Definitions: defs, LocalDef: defFile, Wireless: true, VPID: slot.VPID()})
				if err == nil {
					out.kb = kbd
				}
			}
			if slot, ok := r.ConnectedMouse(); ok {
				if mc, ok := device.FindMouse(c.VID, c.PID); ok {
					if m, err := device.OpenMouseCandidate(mc, 1, slot.VPID(), defs); err == nil {
						out.mouse = m
					}
				}
			}
			return out
		}
		kbd, err := device.OpenKeyboard(*c.VIA, conn, device.Options{Definitions: defs, LocalDef: defFile})
		if err != nil {
			conn.Close()
			return connectedMsg{err: err}
		}
		return connectedMsg{kb: kbd, conn: conn}
	}
}

func openHint(err error) error {
	return fmt.Errorf("could not open the device: %v. On Linux, install the udev rule from the README", err)
}

func (a *App) setStatus(text string, err error) {
	if err != nil {
		a.status, a.statusErr = err.Error(), true
	} else {
		a.status, a.statusErr = text, false
	}
	a.statusAt = time.Now()
}

func (a *App) done(text string) func(error) {
	return func(err error) { a.setStatus(text, err) }
}

func (a *App) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		a.w, a.h = msg.Width, msg.Height
	case tea.BackgroundColorMsg:
		a.t = newTheme(msg.IsDark())
	case scanMsg:
		a.cands, a.scanErr = msg.cands, msg.err
		a.candIdx = 0
		if len(a.cands) == 1 && a.screen == scrPick {
			a.screen, a.loading = scrLoading, "Connecting to "+a.cands[0].Name
			return a, a.connect(a.cands[0])
		}
	case connectedMsg:
		if msg.err != nil {
			a.screen = scrPick
			a.setStatus("", msg.err)
			return a, nil
		}
		a.kb, a.mouse, a.recv, a.conn = msg.kb, msg.mouse, msg.recv, msg.conn
		a.buildPages()
		a.screen = scrMain
		if a.kb != nil && len(a.kb.Warnings) > 0 {
			a.setStatus(strings.Join(a.kb.Warnings, "; "), nil)
		}
		if len(a.pages) == 0 {
			a.screen = scrPick
			a.setStatus("", fmt.Errorf("nothing to configure on this device"))
			return a, nil
		}
		return a, a.enterPage()
	case statusMsg:
		a.setStatus(msg.text, msg.err)
		return a, nil
	case tea.KeyPressMsg:
		if msg.String() == "ctrl+c" {
			return a, a.quit()
		}
	}
	switch a.screen {
	case scrPick:
		return a, a.updatePick(msg)
	case scrMain:
		return a, a.updateMain(msg)
	}
	return a, nil
}

func (a *App) quit() tea.Cmd {
	a.quitting = true
	if a.conn != nil {
		a.conn.Close()
	}
	if a.mouse != nil {
		a.mouse.Close()
	}
	return tea.Quit
}

func (a *App) updatePick(msg tea.Msg) tea.Cmd {
	switch msg := msg.(type) {
	case tea.KeyPressMsg:
		switch msg.String() {
		case "q", "esc":
			return a.quit()
		case "up", "k":
			a.candIdx = max(a.candIdx-1, 0)
		case "down", "j":
			a.candIdx = min(a.candIdx+1, max(len(a.cands)-1, 0))
		case "r":
			return scan
		case "enter":
			if a.candIdx < len(a.cands) {
				c := a.cands[a.candIdx]
				a.screen, a.loading = scrLoading, "Connecting to "+c.Name
				return a.connect(c)
			}
		}
	case tea.MouseClickMsg:
		i := msg.Y - 3
		if i >= 0 && i < len(a.cands) {
			a.candIdx = i
			c := a.cands[i]
			a.screen, a.loading = scrLoading, "Connecting to "+c.Name
			return a.connect(c)
		}
	}
	return nil
}

func (a *App) updateMain(msg tea.Msg) tea.Cmd {
	if len(a.pages) == 0 {
		return nil
	}
	p := a.pages[a.cur]
	switch m := msg.(type) {
	case tea.KeyPressMsg:
		if !p.capturing() {
			switch m.String() {
			case "q":
				return a.quit()
			case "tab":
				a.cur = (a.cur + 1) % len(a.pages)
				return a.enterPage()
			case "shift+tab":
				a.cur = (a.cur + len(a.pages) - 1) % len(a.pages)
				return a.enterPage()
			}
		}
	case tea.MouseClickMsg:
		if m.X < a.sidebarW && m.Y >= 2 {
			i := m.Y - 2
			if i < len(a.pages) {
				a.cur = i
				return a.enterPage()
			}
			return nil
		}
		return p.update(a, clickMsg{x: m.X - a.contentX, y: m.Y - a.contentY, right: m.Button == tea.MouseRight})
	case tea.MouseWheelMsg:
		return p.update(a, wheelMsg{up: m.Button == tea.MouseWheelUp})
	}
	return p.update(a, msg)
}

type clickMsg struct {
	x, y  int
	right bool
}

type wheelMsg struct{ up bool }

type enterMsg struct{}

func (a *App) enterPage() tea.Cmd { return a.pages[a.cur].update(a, enterMsg{}) }

func (a *App) View() tea.View {
	v := tea.NewView(a.render())
	v.AltScreen = true
	v.MouseMode = tea.MouseModeCellMotion
	v.WindowTitle = "kcrn"
	return v
}

func (a *App) render() string {
	if a.w == 0 {
		return ""
	}
	t := a.t
	switch a.screen {
	case scrLoading:
		return lipgloss.Place(a.w, a.h, lipgloss.Center, lipgloss.Center, t.dim().Render(a.loading+"…"))
	case scrPick:
		return a.renderPick()
	}
	header := a.renderHeader()
	bodyH := a.h - 4
	side := a.renderSidebar(bodyH)
	a.contentX, a.contentY = a.sidebarW+2, 2
	cw := a.w - a.contentX - 1
	content := a.pages[a.cur].view(a, cw, bodyH)
	content = lipgloss.NewStyle().Width(cw).Height(bodyH).MaxHeight(bodyH).Render(content)
	body := lipgloss.JoinHorizontal(lipgloss.Top, side, "  ", content)
	return lipgloss.JoinVertical(lipgloss.Left, header, "", body, a.renderFooter())
}

func (a *App) renderHeader() string {
	t := a.t
	var parts []string
	if a.kb != nil {
		parts = append(parts, t.bold().Render(a.kb.Name()))
		if a.kb.Firmware != "" {
			parts = append(parts, t.dim().Render(a.kb.Firmware))
		}
		if a.kb.Wireless {
			parts = append(parts, t.dim().Render("via receiver"))
		}
		if a.opts.Demo {
			parts = append(parts, t.dim().Render("demo"))
		}
	} else if a.mouse != nil {
		parts = append(parts, t.bold().Render(a.mouse.Name))
		if a.mouse.Info.Firmware != "" {
			parts = append(parts, t.dim().Render(a.mouse.Info.Firmware))
		}
		parts = append(parts, t.dim().Render(fmt.Sprintf("battery %d%%", a.mouse.Info.Power.Value)))
		if a.recv != nil {
			parts = append(parts, t.dim().Render("via receiver"))
		}
	} else if a.recv != nil {
		parts = append(parts, t.bold().Render("Receiver"))
		parts = append(parts, t.dim().Render(a.recv.Firmware))
	}
	return " " + strings.Join(parts, t.dim().Render("  ·  "))
}

func (a *App) renderSidebar(h int) string {
	t := a.t
	var lines []string
	for i, p := range a.pages {
		name := padRight(" "+p.name(), a.sidebarW)
		if i == a.cur {
			lines = append(lines, lipgloss.NewStyle().Bold(true).Foreground(t.fg).Background(t.faint).Render(name))
		} else {
			lines = append(lines, t.dim().Render(name))
		}
	}
	for len(lines) < h {
		lines = append(lines, strings.Repeat(" ", a.sidebarW))
	}
	return strings.Join(lines[:h], "\n")
}

func (a *App) renderFooter() string {
	t := a.t
	help := ""
	if len(a.pages) > 0 {
		help = a.pages[a.cur].help()
	}
	help = strings.TrimSpace(help + "   tab page   q quit")
	status := ""
	if a.status != "" && time.Since(a.statusAt) < 8*time.Second {
		if a.statusErr {
			status = t.errStyle().Render(a.status)
		} else {
			status = t.okStyle().Render(a.status)
		}
	}
	return " " + status + "\n " + t.dim().Render(help)
}

func (a *App) renderPick() string {
	t := a.t
	var b strings.Builder
	b.WriteString("\n " + t.bold().Render("Choose a device") + "\n\n")
	if a.scanErr != nil {
		b.WriteString(" " + t.errStyle().Render(a.scanErr.Error()) + "\n")
	}
	if len(a.cands) == 0 {
		b.WriteString(" " + t.dim().Render("No Keychron devices found. Connect one with a cable or receiver, then press r.") + "\n")
	}
	for i, c := range a.cands {
		line := fmt.Sprintf(" %-30s %-9s %04x:%04x ", c.Name, c.Kind, c.VID, c.PID)
		if i == a.candIdx {
			b.WriteString(" " + t.sel().Render(line) + "\n")
		} else {
			b.WriteString(" " + t.text().Render(line) + "\n")
		}
	}
	b.WriteString("\n")
	if a.status != "" && a.statusErr {
		b.WriteString(" " + t.errStyle().Render(a.status) + "\n\n")
	}
	b.WriteString(" " + t.dim().Render("enter connect   r rescan   q quit"))
	return b.String()
}

func (a *App) buildPages() {
	a.pages = nil
	if k := a.kb; k != nil {
		a.pages = append(a.pages, newKeymapPage(a))
		if len(k.LightingItems()) > 0 || k.RGB {
			a.pages = append(a.pages, newLightingPage(a))
		}
		if k.MacroCount > 0 {
			a.pages = append(a.pages, newMacrosPage(a))
		}
		if k.HE != nil {
			a.pages = append(a.pages, newHEPage(a))
		}
		if k.SnapCount > 0 || k.Features.Latch || len(k.MacroRepeats) > 0 {
			a.pages = append(a.pages, newKeySettingsPage(a))
		}
		a.pages = append(a.pages, newSettingsPage(a))
		a.pages = append(a.pages, newTestsPage(a))
	}
	if a.mouse != nil {
		a.pages = append(a.pages, newMousePage(a), newButtonsPage(a))
		if a.mouse.HasLight {
			a.pages = append(a.pages, newMouseLightPage(a))
		}
	}
	if a.recv != nil {
		a.pages = append(a.pages, newReceiverPage(a))
	}
	a.cur = 0
}

func Run(opts Options) error {
	_, err := tea.NewProgram(New(opts)).Run()
	return err
}
