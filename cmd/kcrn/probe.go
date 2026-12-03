package main

import (
	"fmt"
	"strings"

	"github.com/hanzpo/kcrn/internal/hidio"
)

func runProbe(args []string) error {
	devs, err := hidio.Enumerate()
	if err != nil {
		return err
	}
	if len(devs) == 0 {
		fmt.Println("no devices found")
		return nil
	}
	cmds := [][]byte{
		{0x01}, {0x02, 0x04}, {0x11}, {0xA0}, {0xA1}, {0xA2}, {0xA3, 0, 255},
		{0xA7, 0x01}, {0xA7, 0x02, 3}, {0xA8, 0x01}, {0xA9, 0x01},
		{0xB1}, {0xB2}, {0xB3},
	}
	for _, d := range devs {
		fmt.Printf("%s  %04x:%04x  page %04x usage %02x  if %d  %s\n", d.Product, d.VID, d.PID, d.UsagePage, d.Usage, d.Interface, d.Kind())
		if d.Kind() != "via" {
			continue
		}
		t, err := hidio.OpenPath(d.Path)
		if err != nil {
			fmt.Println("  open:", err)
			continue
		}
		c := hidio.NewConn(t, 32)
		c.Retries = 0
		for _, cmd := range cmds {
			r, err := c.Do(cmd)
		drain:
			for {
				select {
				case e := <-c.Events():
					fmt.Printf("  event % x\n", trim(e))
				default:
					break drain
				}
			}
			if err != nil {
				fmt.Printf("  % x -> %v\n", cmd, err)
				continue
			}
			fmt.Printf("  % x -> % x  %q\n", cmd, trim(r), printable(r))
		}
		c.Close()
	}
	return nil
}

func trim(b []byte) []byte {
	n := len(b)
	for n > 0 && b[n-1] == 0 {
		n--
	}
	return b[:n]
}

func printable(b []byte) string {
	var sb strings.Builder
	for _, c := range trim(b) {
		if c >= 0x20 && c < 0x7f {
			sb.WriteByte(c)
		} else {
			sb.WriteByte('.')
		}
	}
	return sb.String()
}
