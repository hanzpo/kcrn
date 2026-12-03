package main

import (
	"bufio"
	"context"
	"errors"
	"flag"
	"fmt"
	"os"
	"os/signal"
	"strings"

	"github.com/hanzpo/kcrn/internal/definition"
	"github.com/hanzpo/kcrn/internal/device"
	"github.com/hanzpo/kcrn/internal/firmware"
)

var stageNames = map[firmware.Stage]string{
	firmware.StageDownload: "Downloading", firmware.StageEnterBootloader: "Restarting into the bootloader",
	firmware.StageWaitDevice: "Waiting for the bootloader", firmware.StageErase: "Erasing",
	firmware.StageWrite: "Writing", firmware.StageVerify: "Checking", firmware.StageDone: "Done",
}

func runFlash(args []string) error {
	fs := flag.NewFlagSet("flash", flag.ContinueOnError)
	devN := fs.Int("device", 0, "device number from kcrn list")
	target := fs.String("target", "", "keyboard, module, receiver or mouse")
	file := fs.String("file", "", "firmware file to install")
	version := fs.String("version", "", "firmware version to download")
	manual := fs.Bool("manual", false, "enter the bootloader by hand")
	list := fs.Bool("list", false, "show what can be updated and the versions on offer")
	yes := fs.Bool("yes", false, "do not ask before installing")
	if err := fs.Parse(args); err != nil {
		return err
	}
	cs, err := device.Discover()
	if err != nil {
		return err
	}
	if len(cs) == 0 {
		return fmt.Errorf("no Keychron devices found")
	}
	var c device.Candidate
	switch {
	case *devN > 0 && *devN <= len(cs):
		c = cs[*devN-1]
	case *devN > 0:
		return fmt.Errorf("no device %d, run kcrn list", *devN)
	case len(cs) == 1:
		c = cs[0]
	default:
		return fmt.Errorf("%d devices found, choose one with --device N (see kcrn list)", len(cs))
	}
	defs := definition.NewClient()
	s, err := device.Connect(c, defs, "")
	if err != nil {
		return err
	}
	defer s.Close()
	jobs := s.FlashJobs(defs)
	if len(jobs) == 0 {
		return fmt.Errorf("%s has nothing kcrn can update", c.Name)
	}
	if *list {
		for _, j := range jobs {
			cur := j.Current
			if cur == "" {
				cur = "unknown"
			}
			fmt.Printf("%s (installed %s)\n", j.Label, cur)
			if !j.Download {
				fmt.Println("  install from a file with --file")
				continue
			}
			fws, err := defs.FirmwareHistory(j.VPID)
			if err != nil {
				fmt.Printf("  could not get the firmware list: %v\n", err)
			}
			for _, fw := range fws {
				fmt.Printf("  %s  %s\n", fw.Version, strings.SplitN(fw.UpdateTime, "T", 2)[0])
			}
		}
		return nil
	}
	job := jobs[0]
	if *target != "" {
		found := false
		for _, j := range jobs {
			if strings.EqualFold(strings.Fields(j.Label)[len(strings.Fields(j.Label))-1], *target) || strings.EqualFold(strings.Fields(j.Label)[0], *target) {
				job, found = j, true
			}
		}
		if !found {
			return fmt.Errorf("%s has no %q target, run kcrn flash --list", c.Name, *target)
		}
	}
	plan := job.Plan
	plan.Manual = *manual || (plan.Target == firmware.TargetMCU && !job.Jump)
	what := ""
	switch {
	case *file != "":
		img, err := firmware.LoadFile(*file)
		if err != nil {
			return err
		}
		plan.Image, what = img, img.Name
	case !job.Download:
		return fmt.Errorf("the %s update needs a file, use --file", strings.ToLower(job.Label))
	default:
		fws, err := defs.FirmwareHistory(job.VPID)
		if err != nil || len(fws) == 0 {
			fw, lerr := firmware.Latest(defs, job.VPID)
			if lerr != nil {
				return fmt.Errorf("no firmware found for %s", c.Name)
			}
			fws = []definition.Firmware{*fw}
		}
		pick := fws[0]
		if fw, err := firmware.Latest(defs, job.VPID); err == nil {
			pick = *fw
		}
		if *version != "" {
			ok := false
			for _, fw := range fws {
				if strings.TrimPrefix(fw.Version, "v") == strings.TrimPrefix(*version, "v") {
					pick, ok = fw, true
				}
			}
			if !ok {
				return fmt.Errorf("version %s not found, run kcrn flash --list", *version)
			}
		}
		plan.Firmware, what = &pick, "version "+pick.Version
	}
	cur := job.Current
	if cur == "" {
		cur = "unknown"
	}
	fmt.Printf("%s: %s, installed %s, installing %s\n", c.Name, strings.ToLower(job.Label), cur, what)
	if !*yes {
		fmt.Print("Do not unplug the device until this is done. Continue? [y/N] ")
		line, _ := bufio.NewReader(os.Stdin).ReadString('\n')
		if strings.TrimSpace(strings.ToLower(line)) != "y" {
			return fmt.Errorf("stopped")
		}
	}
	if plan.Manual && plan.Target == firmware.TargetMCU {
		fmt.Println("Unplug the keyboard, hold Esc, and plug it in again.")
	}
	if job.Before != nil {
		job.Before()
	}
	if job.Open != nil {
		port, err := job.Open()
		if err != nil {
			return err
		}
		defer port.Close()
		plan.Port = port
	}
	plan.OnBootState = func(st firmware.BootState) {
		if st == firmware.BootConfirmed {
			fmt.Print("\r\033[KThe keyboard is in its bootloader.\n")
		}
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()
	last := firmware.Stage(-1)
	err = firmware.Flash(ctx, plan, func(st firmware.Stage, done, total int) {
		if st != last && last >= 0 {
			fmt.Println()
		}
		last = st
		if total > 0 && st != firmware.StageWaitDevice {
			fmt.Printf("\r\033[K%-32s %3d%%", stageNames[st], done*100/total)
		} else {
			fmt.Printf("\r\033[K%s", stageNames[st])
		}
	})
	fmt.Println()
	if errors.Is(err, firmware.ErrManualBootloader) {
		return fmt.Errorf("this keyboard cannot restart into its bootloader by itself, run again with --manual")
	}
	if err != nil {
		return err
	}
	fmt.Println("Firmware installed.")
	return nil
}
