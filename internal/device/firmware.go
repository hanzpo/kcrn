package device

import (
	"strings"

	"github.com/hanzpo/kcrn/internal/definition"
	"github.com/hanzpo/kcrn/internal/firmware"
	"github.com/hanzpo/kcrn/internal/kb"
	"github.com/hanzpo/kcrn/internal/mouse"
)

type FlashJob struct {
	Label    string
	Current  string
	VPID     uint32
	Download bool
	Jump     bool
	Plan     firmware.Plan
	Open     func() (firmware.Port, error)
	Before   func()
}

func (k *Keyboard) Bootloader() string {
	if k.Def != nil && k.Def.Bootloader != "" {
		return k.Def.Bootloader
	}
	if d, err := k.KB.DFUInfo(); err == nil && strings.HasPrefix(strings.ToUpper(d.Chip), "WB32") {
		return firmware.BootWB
	}
	return firmware.BootSTM
}

func (k *Keyboard) FlashJobs() []FlashJob {
	vid, pid := uint16(k.VPID>>16), uint16(k.VPID)
	var out []FlashJob
	if !k.Wireless {
		out = append(out, FlashJob{Label: "Keyboard", Current: kb.ShortFirmware(k.Firmware), VPID: k.VPID, Download: true, Jump: k.Features.BootloaderJump,
			Plan: firmware.Plan{Target: firmware.TargetMCU, Bootloader: k.Bootloader(), Client: k.defs, VID: vid, PID: pid,
				Keyboard: k.Conn, BootloaderJump: k.Features.BootloaderJump}})
		if k.Product != nil && (k.Product.SupportBTUpdate || k.Product.SupportBluetooth) {
			out = append(out, FlashJob{Label: "Wireless module", VPID: k.VPID,
				Plan: firmware.Plan{Target: firmware.TargetModule, Client: k.defs, Keyboard: k.Conn}})
		}
	}
	return out
}

func ReceiverFlashJob(r *Receiver, c Candidate, defs *definition.Client) FlashJob {
	return FlashJob{Label: "Receiver", Current: kb.ShortFirmware(r.Firmware), VPID: c.VPID(), Download: true,
		Plan: firmware.Plan{Target: firmware.TargetReceiver, Client: defs, VID: c.VID, PID: c.PID}}
}

func (d *Mouse) FlashJob(defs *definition.Client) (FlashJob, bool) {
	p := d.Info.Protocol
	if d.WorkMode != 0 || d.Path == "" || p == mouse.Proto4K || p == mouse.ProtoNordic {
		return FlashJob{}, false
	}
	path := d.Path
	return FlashJob{Label: "Mouse", Current: d.Info.Firmware, VPID: d.VPID, Download: true,
		Plan:   firmware.Plan{Target: firmware.TargetMouse, Client: defs},
		Before: func() { d.Close() },
		Open:   func() (firmware.Port, error) { return firmware.OpenHIDPort(path, false) }}, true
}

func (d *Trackball) FlashJob(defs *definition.Client) FlashJob {
	return FlashJob{Label: "Trackball", Current: d.Firmware, VPID: d.VPID, Download: true,
		Plan: firmware.Plan{Target: firmware.TargetBridge, Bootloader: firmware.BootKLD, Client: defs, VID: uint16(d.VPID >> 16), PID: uint16(d.VPID)}}
}
