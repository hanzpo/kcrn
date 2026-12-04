package main

import (
	"fmt"
	"os"

	"github.com/hanzpo/kcrn/internal/tui"
)

var version = "dev"

func main() {
	args := os.Args[1:]
	var err error
	cmd := ""
	if len(args) > 0 {
		cmd = args[0]
	}
	switch cmd {
	case "list":
		err = runList(args[1:])
	case "info":
		err = runInfo(args[1:])
	case "flash":
		err = runFlash(args[1:])
	case "probe":
		err = runProbe(args[1:])
	case "", "--demo", "demo", "--offline", "--def":
		err = runTUI(args)
	case "version", "--version":
		fmt.Println("kcrn", version)
	case "help", "-h", "--help":
		usage()
	default:
		err = fmt.Errorf("unknown command %q, run kcrn help", cmd)
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, "kcrn:", err)
		os.Exit(1)
	}
}

func runTUI(args []string) error {
	var o tui.Options
	for i := 0; i < len(args); i++ {
		switch args[i] {
		case "--demo", "demo":
			o.Demo = true
		case "--offline":
			o.Offline = true
		case "--def":
			if i+1 >= len(args) {
				return fmt.Errorf("--def needs a file")
			}
			i++
			o.DefFile = args[i]
		default:
			return fmt.Errorf("unknown option %q", args[i])
		}
	}
	return tui.Run(o)
}

func usage() {
	fmt.Print(`kcrn configures Keychron keyboards, mice and receivers.

Usage:
  kcrn                 open the configurator
  kcrn --demo          open it with an emulated keyboard
  kcrn --offline       use only cached definitions
  kcrn --def FILE      use a local definition file
  kcrn list            list connected devices
  kcrn info            show the first keyboard
    --device N         show this device instead
  kcrn flash           install the latest firmware
    --list             show what can be updated and the versions on offer
    --device N         device number from kcrn list
    --target T         keyboard, module, receiver or mouse
    --version V        install this version
    --file FILE        install a firmware file
    --manual           enter the bootloader by hand
    --yes              do not ask first
  kcrn probe           print raw replies from each device
  kcrn version         print the version
`)
}
