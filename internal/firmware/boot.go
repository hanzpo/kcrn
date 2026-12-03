package firmware

import (
	"context"
	"strings"
	"time"
)

type BootState byte

const (
	BootIdle BootState = iota
	BootWaiting
	BootHolding
	BootAwaitConfirm
	BootConfirmed
	BootTimeout
	BootExceeded
)

func (s BootState) String() string {
	switch s {
	case BootIdle:
		return "idle"
	case BootWaiting:
		return "waiting"
	case BootHolding:
		return "holding"
	case BootAwaitConfirm:
		return "await confirm"
	case BootConfirmed:
		return "confirmed"
	case BootTimeout:
		return "timeout"
	case BootExceeded:
		return "exceeded"
	}
	return "unknown"
}

type KeyboardConn interface {
	Do(req []byte) ([]byte, error)
	Send(req []byte) error
	Events() <-chan []byte
}

const (
	cmdMisc      = 0xA7
	miscDFUInfo  = 0x02
	miscJumpBoot = 0x15
	idUnhandled  = 0xFF
	bootUserWait = 60 * time.Second
)

var bootReplyWait = time.Second

func EnterBootloader(ctx context.Context, c KeyboardConn, onState func(BootState)) error {
	req := []byte{cmdMisc, miscJumpBoot}
	if err := c.Send(req); err != nil {
		return err
	}
	timer := time.NewTimer(bootReplyWait)
	defer timer.Stop()
	replied := false
	for {
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-timer.C:
			if !replied {
				return ErrManualBootloader
			}
			return ErrBootTimeout
		case pkt := <-c.Events():
			if len(pkt) < 4 {
				continue
			}
			if !replied && pkt[0] == idUnhandled && (pkt[1] == 0 || pkt[1] == miscJumpBoot) {
				return ErrManualBootloader
			}
			if pkt[0] != cmdMisc || pkt[1] != miscJumpBoot {
				continue
			}
			if !replied {
				replied = true
				timer.Reset(bootUserWait)
			}
			st := BootState(pkt[3])
			if onState != nil {
				onState(st)
			}
			switch st {
			case BootWaiting:
				timer.Reset(bootUserWait)
			case BootAwaitConfirm:
				if err := c.Send(req); err != nil {
					return err
				}
			case BootConfirmed:
				return nil
			case BootTimeout:
				return ErrBootTimeout
			case BootExceeded:
				return ErrBootExceeded
			}
		}
	}
}

func DFUName(c KeyboardConn) (string, error) {
	r, err := c.Do([]byte{cmdMisc, miscDFUInfo, 3})
	if err != nil {
		return "", err
	}
	n := int(r[4])
	if 5+n > len(r) {
		n = len(r) - 5
	}
	return string(r[5 : 5+n]), nil
}

func BootloaderName(dfuName, bootloader string) string {
	switch {
	case dfuName == "HPM DFU Device":
		return dfuName + "/L0_HE_8K OTA"
	case dfuName == "LPC5516":
		return dfuName + " / USB COMPOSITE DEVICE"
	case dfuName == "Keychron N32 DFU Device" && bootloader == "Nations":
		return dfuName[9:]
	}
	return dfuName
}

func CheckBootloaderName(expected, product string) error {
	if expected == "" {
		return nil
	}
	e := strings.ReplaceAll(expected, " ", "")
	p := strings.ReplaceAll(product, " ", "")
	if !strings.Contains(e, p) {
		return ErrWrongBootloader
	}
	return nil
}
