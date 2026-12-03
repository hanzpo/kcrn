package tui

import (
	"fmt"
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/hanzpo/kcrn/internal/kb"
)

type receiverPage struct {
	f     form
	names map[uint32]string
	gen   int
}

type recvTick struct{ gen int }

func newReceiverPage(a *App) page {
	p := &receiverPage{names: map[uint32]string{}}
	r := a.recv
	p.f.fields = []field{
		{label: "Receiver", kind: fHeader},
		{label: "Firmware", kind: fInfo, getText: func() string { return r.Firmware }},
		{label: "Protocol version", kind: fInfo, getText: func() string { return fmt.Sprint(r.Info.Version) }},
		{label: "Devices", kind: fHeader},
	}
	for i := range kb.SlotNames {
		i := i
		p.f.fields = append(p.f.fields, field{label: kb.SlotNames[i], kind: fInfo, getText: func() string { return p.slotText(a, i) }})
	}
	if r.Gamepad != nil {
		p.f.fields = append(p.f.fields, field{label: "Options", kind: fHeader},
			field{label: "Gamepad", kind: fToggle, get: func() int { return b2i(*r.Gamepad) },
				set: func(v int) error {
					if err := r.KB.SetReceiverGamepad(v == 1); err != nil {
						return err
					}
					*r.Gamepad = v == 1
					return nil
				}})
	}
	p.f.fields = append(p.f.fields, field{label: "Refresh", kind: fAction, action: func() tea.Cmd { p.refresh(a); return nil }})
	return p
}

func (p *receiverPage) name() string    { return "Receiver" }
func (p *receiverPage) capturing() bool { return false }
func (p *receiverPage) help() string    { return "up down select   enter run" }

func (p *receiverPage) slotText(a *App, i int) string {
	if i >= len(a.recv.Slots) {
		return ""
	}
	s := a.recv.Slots[i]
	if s.Empty() {
		return a.t.dim().Render("Not paired")
	}
	name, ok := p.names[s.VPID()]
	if !ok {
		name = fmt.Sprintf("%04x:%04x", s.VID, s.PID)
		if pr, err := a.defs.Product(s.VPID()); err == nil && pr.Name != "" {
			name = pr.Name
		}
		p.names[s.VPID()] = name
	}
	state := a.t.dim().Render("  not connected")
	if s.Connected {
		state = a.t.okStyle().Render("  connected")
	}
	return name + state
}

func (p *receiverPage) refresh(a *App) {
	slots, err := a.recv.KB.ReceiverSlots()
	if err == nil {
		a.recv.Slots = slots
	}
	if err != nil {
		a.setStatus("", err)
	}
}

func (p *receiverPage) tick() tea.Cmd {
	gen := p.gen
	return tea.Tick(2*time.Second, func(time.Time) tea.Msg { return recvTick{gen} })
}

func (p *receiverPage) update(a *App, msg tea.Msg) tea.Cmd {
	switch m := msg.(type) {
	case enterMsg:
		p.gen++
		p.refresh(a)
		return p.tick()
	case recvTick:
		if m.gen != p.gen || a.pages[a.cur] != page(p) {
			return nil
		}
		p.refresh(a)
		return p.tick()
	}
	cmd, err := p.f.update(msg)
	if err != nil {
		a.setStatus("", err)
	}
	return cmd
}

func (p *receiverPage) view(a *App, w, h int) string {
	return strings.TrimRight(p.f.view(a.t, w, h), "\n")
}
