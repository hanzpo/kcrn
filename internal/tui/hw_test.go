package tui

import (
	"os"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/hanzpo/kcrn/internal/device"
)

func TestHardware(t *testing.T) {
	if os.Getenv("KCRN_HW") == "" {
		t.Skip("set KCRN_HW=1 to read from connected devices")
	}
	cs, err := device.Discover()
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range cs {
		a := New(Options{})
		a.Update(tea.WindowSizeMsg{Width: 140, Height: 50})
		msg := a.connect(c)()
		cm := msg.(connectedMsg)
		if cm.err != nil {
			t.Logf("%s: %v", c.Name, cm.err)
			continue
		}
		a.Update(msg)
		for i, p := range a.pages {
			a.cur = i
			if cmd := a.enterPage(); cmd != nil && p.name() == "Firmware" {
				if m := cmd(); m != nil {
					a.Update(m)
				}
			}
			a.render()
			dump(t, a, fileName(c.Name+"-"+p.name()))
		}
		a.conn.Close()
	}
}
