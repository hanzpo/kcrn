package main

import (
	"fmt"
	"strings"

	"github.com/hanzpo/kcrn/internal/definition"
	"github.com/hanzpo/kcrn/internal/device"
	"github.com/hanzpo/kcrn/internal/hidio"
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

func runInfo(args []string) error {
	cs, err := device.Discover()
	if err != nil {
		return err
	}
	for _, c := range cs {
		if c.VIA == nil || c.Kind != device.KindKeyboard {
			continue
		}
		t, err := hidio.OpenPath(c.VIA.Path)
		if err != nil {
			return err
		}
		k, err := device.OpenKeyboard(*c.VIA, hidio.NewConn(t, 32), device.Options{Definitions: definition.NewClient()})
		if err != nil {
			t.Close()
			return err
		}
		defer k.Close()
		fmt.Printf("Name        %s\n", k.Name())
		fmt.Printf("Device      %04x:%04x\n", c.VID, c.PID)
		fmt.Printf("Protocol    VIA %d\n", k.Protocol)
		if k.Firmware != "" {
			fmt.Printf("Firmware    %s\n", k.Firmware)
		}
		fmt.Printf("Matrix      %d x %d, %d layers\n", k.Def.Rows, k.Def.Cols, k.Layers)
		fmt.Printf("Keys        %d visible\n", len(k.VisibleKeys()))
		fmt.Printf("Knobs       %d\n", len(k.EncoderIDs))
		fmt.Printf("Macros      %d, %d of %d bytes\n", k.MacroCount, k.MacroBytesUsed(), k.MacroSize)
		fmt.Printf("Lighting    %d controls\n", len(k.LightingItems()))
		var row []string
		for _, key := range k.VisibleKeys() {
			if key.Row == 0 {
				s, _ := k.Label(k.Keymap[0][key.Row][key.Col])
				row = append(row, s)
			}
		}
		fmt.Printf("Row 0       %s\n", strings.Join(row, " "))
		for _, w := range k.Warnings {
			fmt.Println("Warning    ", w)
		}
		return nil
	}
	return fmt.Errorf("no keyboard found")
}
