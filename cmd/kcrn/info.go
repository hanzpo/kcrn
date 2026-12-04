package main

import (
	"flag"
	"fmt"
	"strings"

	"github.com/hanzpo/kcrn/internal/definition"
	"github.com/hanzpo/kcrn/internal/device"
	"github.com/hanzpo/kcrn/internal/kb"
)

func runList(args []string) error {
	cs, err := device.Discover()
	if err != nil {
		return err
	}
	if len(cs) == 0 {
		fmt.Println("No Keychron devices found.")
		return nil
	}
	for i, c := range cs {
		fmt.Printf("%d  %-28s %-9s %04x:%04x\n", i+1, c.Name, c.Kind, c.VID, c.PID)
	}
	return nil
}

func pickDevice(cs []device.Candidate, n int, fallback func([]device.Candidate) (device.Candidate, bool)) (device.Candidate, error) {
	switch {
	case len(cs) == 0:
		return device.Candidate{}, fmt.Errorf("no Keychron devices found")
	case n > 0 && n <= len(cs):
		return cs[n-1], nil
	case n > 0:
		return device.Candidate{}, fmt.Errorf("no device %d, run kcrn list", n)
	case len(cs) == 1:
		return cs[0], nil
	}
	if fallback != nil {
		if c, ok := fallback(cs); ok {
			return c, nil
		}
	}
	return device.Candidate{}, fmt.Errorf("%d devices found, choose one with --device N (see kcrn list)", len(cs))
}

func firstKeyboard(cs []device.Candidate) (device.Candidate, bool) {
	for _, c := range cs {
		if c.Kind == device.KindKeyboard {
			return c, true
		}
	}
	return device.Candidate{}, false
}

func runInfo(args []string) error {
	fs := flag.NewFlagSet("info", flag.ContinueOnError)
	devN := fs.Int("device", 0, "device number from kcrn list")
	if err := fs.Parse(args); err != nil {
		return err
	}
	cs, err := device.Discover()
	if err != nil {
		return err
	}
	c, err := pickDevice(cs, *devN, firstKeyboard)
	if err != nil {
		return err
	}
	s, err := device.Connect(c, definition.NewClient(), "")
	if err != nil {
		return err
	}
	defer s.Close()
	row := func(k, v string) { fmt.Printf("%-12s%s\n", k, v) }
	switch {
	case s.Recv != nil:
		row("Name", c.Name)
		row("Device", fmt.Sprintf("%04x:%04x", c.VID, c.PID))
		row("Firmware", orUnknown(kb.ShortFirmware(s.Recv.Firmware)))
		for _, sl := range s.Recv.Slots {
			name := fmt.Sprintf("Slot %d", sl.Index+1)
			if sl.Index < len(kb.SlotNames) {
				name = kb.SlotNames[sl.Index]
			}
			v := "empty"
			if !sl.Empty() {
				v = fmt.Sprintf("%04x:%04x", sl.VID, sl.PID)
				if sl.Connected {
					v += ", connected"
				}
			}
			row(name, v)
		}
	case s.KB != nil:
		printKeyboard(row, c, s.KB)
	case s.Mouse != nil:
		row("Name", s.Mouse.Name)
		row("Device", fmt.Sprintf("%04x:%04x", c.VID, c.PID))
		row("Firmware", orUnknown(s.Mouse.Info.Firmware))
		row("Buttons", fmt.Sprint(len(s.Mouse.Buttons)))
	case s.TB != nil:
		row("Name", s.TB.Name)
		row("Device", fmt.Sprintf("%04x:%04x", c.VID, c.PID))
		row("Firmware", orUnknown(s.TB.Firmware))
		row("Buttons", fmt.Sprint(len(s.TB.Buttons)))
		row("Layers", fmt.Sprint(s.TB.Layers))
	}
	return nil
}

func printKeyboard(row func(k, v string), c device.Candidate, k *device.Keyboard) {
	row("Name", k.Name())
	row("Device", fmt.Sprintf("%04x:%04x", c.VID, c.PID))
	row("Protocol", fmt.Sprintf("VIA %d", k.Protocol))
	row("Firmware", orUnknown(kb.ShortFirmware(k.Firmware)))
	row("Matrix", fmt.Sprintf("%d x %d, %d layers", k.Def.Rows, k.Def.Cols, k.Layers))
	row("Keys", fmt.Sprintf("%d visible", len(k.VisibleKeys())))
	row("Knobs", fmt.Sprint(len(k.EncoderIDs)))
	row("Macros", fmt.Sprintf("%d, %d of %d bytes", k.MacroCount, k.MacroBytesUsed(), k.MacroSize))
	row("Lighting", fmt.Sprintf("%d controls", len(k.LightingItems())))
	var keys []string
	for _, key := range k.VisibleKeys() {
		if key.Row == 0 {
			s, _ := k.Label(k.Keymap[0][key.Row][key.Col])
			keys = append(keys, s)
		}
	}
	row("Row 0", strings.Join(keys, " "))
	for _, w := range k.Warnings {
		row("Warning", w)
	}
}

func orUnknown(s string) string {
	if s == "" {
		return "unknown"
	}
	return s
}
