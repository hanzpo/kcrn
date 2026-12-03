package main

import (
	"fmt"
	"os"
)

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
	case "probe":
		err = runProbe(args[1:])
	default:
		err = fmt.Errorf("unknown command %q", cmd)
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, "kcrn:", err)
		os.Exit(1)
	}
}
