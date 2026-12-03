package firmware

import (
	"context"
	"errors"
	"fmt"
	"time"
)

type Stage int

const (
	StageDownload Stage = iota
	StageEnterBootloader
	StageWaitDevice
	StageErase
	StageWrite
	StageVerify
	StageDone
)

func (s Stage) String() string {
	switch s {
	case StageDownload:
		return "download"
	case StageEnterBootloader:
		return "enter bootloader"
	case StageWaitDevice:
		return "wait for device"
	case StageErase:
		return "erase"
	case StageWrite:
		return "write"
	case StageVerify:
		return "verify"
	case StageDone:
		return "done"
	}
	return fmt.Sprintf("stage %d", int(s))
}

type Progress func(stage Stage, done, total int)

func (p Progress) report(s Stage, done, total int) {
	if p != nil {
		p(s, done, total)
	}
}

var (
	ErrManualBootloader = errors.New("firmware cannot jump to the bootloader; enter it by hand")
	ErrBootTimeout      = errors.New("keyboard did not enter the bootloader in time")
	ErrBootExceeded     = errors.New("bootloader jump refused: too many attempts")
	ErrDiffModel        = errors.New("firmware file is for a different model")
	ErrNoDevice         = errors.New("bootloader device not found")
	ErrWrongBootloader  = errors.New("connected bootloader does not match this keyboard")
	ErrBadImage         = errors.New("firmware file is not valid")
	ErrNoReply          = errors.New("no reply from bootloader")
	ErrDFUVersion       = errors.New("module DFU version not supported")
	ErrUnknownModule    = errors.New("wireless module model not supported")
	ErrNoSerialPort     = errors.New("no serial port chosen")
	ErrRejected         = errors.New("device rejected the firmware")
)

type StatusError struct {
	Op     string
	Status uint32
}

func (e *StatusError) Error() string {
	return fmt.Sprintf("%s failed, status 0x%x", e.Op, e.Status)
}

var sleep = func(ctx context.Context, d time.Duration) error {
	if d <= 0 {
		return ctx.Err()
	}
	t := time.NewTimer(d)
	defer t.Stop()
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-t.C:
		return nil
	}
}

func pad(b []byte, n int) []byte {
	out := make([]byte, n)
	copy(out, b)
	return out
}

func le16(v int) []byte { return []byte{byte(v), byte(v >> 8)} }

func le32(v uint32) []byte { return []byte{byte(v), byte(v >> 8), byte(v >> 16), byte(v >> 24)} }

func getLE32(b []byte) uint32 {
	return uint32(b[0]) | uint32(b[1])<<8 | uint32(b[2])<<16 | uint32(b[3])<<24
}
