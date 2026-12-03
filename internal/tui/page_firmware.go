package tui

import (
	"context"
	"errors"
	"fmt"
	"strings"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/hanzpo/kcrn/internal/definition"
	"github.com/hanzpo/kcrn/internal/device"
	"github.com/hanzpo/kcrn/internal/firmware"
)

type fwListMsg struct {
	vpid uint32
	list []definition.Firmware
	err  error
}

type fwProgMsg struct {
	stage       firmware.Stage
	done, total int
	boot        firmware.BootState
	isBoot      bool
}

type fwDoneMsg struct{ err error }

type firmwarePage struct {
	f       form
	jobs    []device.FlashJob
	job     int
	lists   map[uint32][]definition.Firmware
	listErr map[uint32]error
	src     int
	path    string
	manual  bool
	confirm bool
	running bool
	ch      chan tea.Msg
	cancel  context.CancelFunc
	prog    fwProgMsg
	boot    string
	result  string
	failed  bool
}

func firmwareJobs(a *App) []device.FlashJob {
	s := device.Session{Cand: a.cand, KB: a.kb, Mouse: a.mouse, Recv: a.recv, TB: a.tb}
	return s.FlashJobs(a.defs)
}

func newFirmwarePage(a *App, jobs []device.FlashJob) page {
	p := &firmwarePage{jobs: jobs, lists: map[uint32][]definition.Firmware{}, listErr: map[uint32]error{}}
	p.manual = !jobs[0].Jump
	var labels []string
	for _, j := range jobs {
		labels = append(labels, j.Label)
	}
	f := &p.f
	if len(jobs) > 1 {
		f.fields = append(f.fields, field{label: "Device", kind: fChoice, options: labels, get: func() int { return p.job },
			set: func(v int) error { p.job, p.src = v, 0; p.manual = !p.jobs[v].Jump; return nil }})
	}
	f.fields = append(f.fields,
		field{label: "Installed", kind: fInfo, getText: func() string {
			if c := p.cur().Current; c != "" {
				return c
			}
			return "Unknown"
		}},
		field{label: "Install", kind: fChoice, get: func() int { return p.src }, set: func(v int) error { p.src = v; return nil }},
		field{label: "File", kind: fText, hidden: func() bool { return !p.fromFile() },
			getText: func() string { return p.path }, setText: func(s string) error { p.path = strings.TrimSpace(s); return nil }},
		field{label: "Enter bootloader by hand", kind: fToggle, hidden: func() bool { return p.cur().Plan.Target != firmware.TargetMCU },
			get: func() int { return b2i(p.manual) }, set: func(int) error { p.manual = !p.manual; return nil }},
		field{label: "Install firmware", kind: fAction, action: func() tea.Cmd {
			if p.fromFile() && p.path == "" {
				a.setStatus("", fmt.Errorf("type the path of a firmware file"))
				return nil
			}
			p.confirm = true
			return nil
		}},
	)
	return p
}

func (p *firmwarePage) cur() *device.FlashJob { return &p.jobs[p.job] }

func (p *firmwarePage) sources() []string {
	var out []string
	j := p.cur()
	if j.Download {
		for _, fw := range p.lists[j.VPID] {
			s := "Version " + fw.Version
			if t := strings.SplitN(fw.UpdateTime, "T", 2)[0]; t != "" {
				s += ", " + t
			}
			out = append(out, s)
		}
	}
	return append(out, "A file")
}

func (p *firmwarePage) fromFile() bool { return p.src >= len(p.sources())-1 }

func (p *firmwarePage) name() string    { return "Firmware" }
func (p *firmwarePage) capturing() bool { return p.f.capturing() || p.confirm || p.running }

func (p *firmwarePage) help() string {
	switch {
	case p.running:
		return "esc stop"
	case p.confirm:
		return "y confirm   any other key cancel"
	}
	return "up down select   left right change   enter run"
}

func (p *firmwarePage) load(a *App) tea.Cmd {
	j := p.cur()
	if !j.Download {
		return nil
	}
	if _, ok := p.lists[j.VPID]; ok {
		return nil
	}
	if _, ok := p.listErr[j.VPID]; ok {
		return nil
	}
	vpid, defs := j.VPID, a.defs
	return func() tea.Msg {
		list, err := defs.FirmwareHistory(vpid)
		if err == nil && len(list) == 0 {
			if fw, lerr := firmware.Latest(defs, vpid); lerr == nil {
				list = []definition.Firmware{*fw}
			}
		}
		return fwListMsg{vpid, list, err}
	}
}

func waitFW(ch chan tea.Msg) tea.Cmd {
	return func() tea.Msg { return <-ch }
}

func (p *firmwarePage) start(a *App) tea.Cmd {
	j := *p.cur()
	plan := j.Plan
	plan.Manual = p.manual
	plan.Image, plan.Firmware = nil, nil
	if p.fromFile() {
		img, err := firmware.LoadFile(expand(p.path))
		if err != nil {
			a.setStatus("", err)
			return nil
		}
		plan.Image = img
	} else {
		fw := p.lists[j.VPID][p.src]
		plan.Firmware = &fw
	}
	if j.Before != nil {
		j.Before()
	}
	if j.Open != nil {
		port, err := j.Open()
		if err != nil {
			a.setStatus("", err)
			return nil
		}
		plan.Port = port
	}
	ch := make(chan tea.Msg, 64)
	ctx, cancel := context.WithCancel(context.Background())
	p.ch, p.cancel, p.running, p.result, p.boot, p.prog = ch, cancel, true, "", "", fwProgMsg{}
	plan.OnBootState = func(s firmware.BootState) { ch <- fwProgMsg{boot: s, isBoot: true} }
	go func() {
		err := firmware.Flash(ctx, plan, func(s firmware.Stage, done, total int) {
			select {
			case ch <- fwProgMsg{stage: s, done: done, total: total}:
			default:
			}
		})
		if plan.Port != nil {
			plan.Port.Close()
		}
		ch <- fwDoneMsg{err}
	}()
	return waitFW(ch)
}

func (p *firmwarePage) update(a *App, msg tea.Msg) tea.Cmd {
	switch m := msg.(type) {
	case enterMsg:
		return p.load(a)
	case fwListMsg:
		if m.err != nil {
			p.listErr[m.vpid] = m.err
		} else {
			p.lists[m.vpid] = m.list
		}
		return nil
	case fwProgMsg:
		if m.isBoot {
			p.boot = bootText(m.boot)
		} else {
			p.prog = m
		}
		return waitFW(p.ch)
	case fwDoneMsg:
		p.running = false
		p.cancel()
		if m.err != nil {
			p.failed, p.result = true, flashErrText(m.err)
			return nil
		}
		a.setStatus("Firmware installed. Connecting again when the device is back.", nil)
		return a.disconnect()
	case tea.KeyPressMsg:
		if p.running {
			if m.String() == "esc" {
				p.cancel()
			}
			return nil
		}
		if p.confirm {
			p.confirm = false
			if m.String() == "y" {
				return p.start(a)
			}
			return nil
		}
	}
	old := p.job
	cmd, err := p.f.update(msg)
	if err != nil {
		a.setStatus("", err)
	}
	if p.job != old {
		return tea.Batch(cmd, p.load(a))
	}
	return cmd
}

func bootText(s firmware.BootState) string {
	switch s {
	case firmware.BootWaiting, firmware.BootHolding:
		return "Waiting for the keyboard to restart into its bootloader."
	case firmware.BootAwaitConfirm:
		return "Confirming the restart."
	case firmware.BootConfirmed:
		return "The keyboard is in its bootloader."
	}
	return ""
}

func flashErrText(err error) string {
	switch {
	case errors.Is(err, firmware.ErrManualBootloader):
		return "This keyboard cannot restart into its bootloader by itself. Unplug it, hold Esc, plug it in again, then turn on \"Enter bootloader by hand\" and install again."
	case errors.Is(err, firmware.ErrNoDevice):
		return "No bootloader device found. Put the device in its bootloader and try again."
	case errors.Is(err, context.Canceled):
		return "Stopped."
	}
	return err.Error()
}

var stageNames = map[firmware.Stage]string{
	firmware.StageDownload: "Downloading", firmware.StageEnterBootloader: "Restarting into the bootloader",
	firmware.StageWaitDevice: "Waiting for the bootloader", firmware.StageErase: "Erasing",
	firmware.StageWrite: "Writing", firmware.StageVerify: "Checking", firmware.StageDone: "Done",
}

func (p *firmwarePage) view(a *App, w, h int) string {
	t := a.t
	opts := p.sources()
	for i := range p.f.fields {
		if p.f.fields[i].label == "Install" {
			p.f.fields[i].options = opts
		}
	}
	if p.src >= len(opts) {
		p.src = len(opts) - 1
	}
	j := p.cur()
	body := p.f.view(t, w, h-8)
	var extra []string
	if j.Download {
		if err, ok := p.listErr[j.VPID]; ok {
			extra = append(extra, t.dim().Render("Could not get the firmware list: "+err.Error()))
		} else if _, ok := p.lists[j.VPID]; !ok {
			extra = append(extra, t.dim().Render("Getting the firmware list"))
		}
	}
	if p.confirm {
		extra = append(extra, t.errStyle().Render("Install this firmware on the "+strings.ToLower(j.Label)+"? Do not unplug it until this is done. Press y to confirm."))
	}
	if p.running {
		label := stageNames[p.prog.stage]
		line := label
		if p.prog.total > 0 && p.prog.stage != firmware.StageWaitDevice {
			bw := max(min(w-24, 40), 10)
			n := p.prog.done * bw / p.prog.total
			line = fmt.Sprintf("%-32s %s%s %3d%%", label, t.accentText().Render(strings.Repeat("━", n)), t.dim().Render(strings.Repeat("━", bw-n)), p.prog.done*100/p.prog.total)
		}
		extra = append(extra, t.bold().Render(line))
		if p.prog.stage == firmware.StageWaitDevice && p.manual && p.cur().Plan.Target == firmware.TargetMCU {
			extra = append(extra, t.text().Render("Unplug the keyboard, hold Esc, and plug it in again."))
		}
		if p.boot != "" {
			extra = append(extra, t.dim().Render(p.boot))
		}
	}
	if p.result != "" {
		if p.failed {
			extra = append(extra, t.errStyle().Render(p.result))
		} else {
			extra = append(extra, t.text().Render(p.result))
		}
	}
	if len(extra) == 0 {
		return body
	}
	return body + "\n\n" + lipgloss.NewStyle().Width(w).Render(strings.Join(extra, "\n"))
}
