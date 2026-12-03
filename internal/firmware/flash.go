package firmware

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/hanzpo/kcrn/internal/definition"
)

type Target int

const (
	TargetMCU Target = iota
	TargetModule
	TargetReceiver
	TargetBridge
	TargetCFU
	TargetMouse
)

const (
	BootSTM     = "STM"
	BootWB      = "WB"
	BootPCA     = "PCA"
	BootXJ      = "XJ"
	BootXJNew   = "XJ_NEW"
	BootNations = "Nations"
	BootNXP     = "NXP"
	BootKLD     = "KLD"
)

type Plan struct {
	Target     Target
	Bootloader string

	Image    *Image
	Firmware *definition.Firmware
	Client   *definition.Client

	VID, PID       uint16
	SkipModelCheck bool

	Keyboard       KeyboardConn
	BootloaderJump bool
	Manual         bool
	DFUName        string
	OnBootState    func(BootState)

	Port       Port
	SerialPort string

	MassErase bool
	Verify    bool

	Devices     Devices
	WaitTimeout time.Duration
}

var (
	waitPoll   = 500 * time.Millisecond
	switchWait = time.Second
)

func Flash(ctx context.Context, plan Plan, prog Progress) error {
	if plan.Devices == nil {
		plan.Devices = System{}
	}
	if plan.WaitTimeout == 0 {
		plan.WaitTimeout = bootUserWait
	}
	img, err := plan.image(prog)
	if err != nil {
		return err
	}
	if len(img.Data) == 0 {
		return fmt.Errorf("%w: empty file", ErrBadImage)
	}
	switch plan.Target {
	case TargetMCU:
		err = plan.flashMCU(ctx, img.Data, prog)
	case TargetModule:
		err = plan.flashModule(ctx, img.Data, prog)
	case TargetReceiver, TargetBridge:
		err = plan.flashBridge(ctx, img.Data, prog)
	case TargetCFU:
		err = plan.flashCFU(ctx, img.Data, prog)
	case TargetMouse:
		err = plan.flashMouse(ctx, img.Data, prog)
	default:
		err = fmt.Errorf("unknown flash target %d", plan.Target)
	}
	if err != nil {
		return err
	}
	prog.report(StageDone, 1, 1)
	return nil
}

func (p *Plan) image(prog Progress) (*Image, error) {
	if p.Image != nil {
		return p.Image, nil
	}
	if p.Firmware == nil || p.Client == nil {
		return nil, fmt.Errorf("%w: no file and no download", ErrBadImage)
	}
	prog.report(StageDownload, 0, 1)
	img, err := Download(p.Client, *p.Firmware)
	if err != nil {
		return nil, fmt.Errorf("download firmware: %w", err)
	}
	prog.report(StageDownload, 1, 1)
	return img, nil
}

func waitFor[T any](ctx context.Context, timeout time.Duration, prog Progress, open func() (T, error)) (T, error) {
	start := time.Now()
	total := int(timeout / time.Second)
	for {
		v, err := open()
		if err == nil || !errors.Is(err, ErrNoDevice) {
			return v, err
		}
		if time.Since(start) >= timeout {
			return v, err
		}
		prog.report(StageWaitDevice, int(time.Since(start)/time.Second), total)
		if err := sleep(ctx, waitPoll); err != nil {
			return v, err
		}
	}
}

func (p *Plan) waitHID(ctx context.Context, f HIDFilter, prog Progress) (Port, string, error) {
	type found struct {
		port Port
		name string
	}
	r, err := waitFor(ctx, p.WaitTimeout, prog, func() (found, error) {
		port, name, err := p.Devices.HID(f)
		return found{port, name}, err
	})
	return r.port, r.name, err
}

func (p *Plan) enterBootloader(ctx context.Context, prog Progress) error {
	if p.Manual {
		return nil
	}
	if !p.BootloaderJump || p.Keyboard == nil {
		return ErrManualBootloader
	}
	if p.DFUName == "" {
		p.DFUName, _ = DFUName(p.Keyboard)
	}
	prog.report(StageEnterBootloader, 0, 1)
	if err := EnterBootloader(ctx, p.Keyboard, p.OnBootState); err != nil {
		return err
	}
	prog.report(StageEnterBootloader, 1, 1)
	return nil
}

func (p *Plan) flashMCU(ctx context.Context, data []byte, prog Progress) error {
	usb := true
	switch p.Bootloader {
	case BootPCA, BootXJ, BootXJNew, BootNations, BootNXP:
		usb = false
	}
	if !p.SkipModelCheck {
		var err error
		switch {
		case p.Bootloader == BootPCA:
			err = CheckModelZip(data, p.VID, p.PID)
		case usb:
			err = CheckModel(data, p.VID, p.PID)
		}
		if err != nil {
			return err
		}
	}
	var nordic *NordicPackage
	if p.Bootloader == BootPCA {
		if p.SerialPort == "" {
			return ErrNoSerialPort
		}
		pkg, err := ParseNordicZip(data)
		if err != nil {
			return err
		}
		nordic = pkg
	}
	if err := p.enterBootloader(ctx, prog); err != nil {
		return err
	}
	expected := BootloaderName(p.DFUName, p.Bootloader)

	if nordic != nil {
		port, err := p.Devices.Serial(p.SerialPort)
		if err != nil {
			return err
		}
		defer port.Close()
		return FlashNordicSerial(ctx, port, nordic, prog)
	}

	if !usb {
		var f HIDFilter
		var flash func(context.Context, Port, []byte, Progress) error
		switch p.Bootloader {
		case BootXJ:
			f, flash = FilterXJ, FlashXJ
		case BootXJNew:
			f, flash = FilterXJNew, FlashXJNew
		case BootNations:
			f, flash = FilterNations, FlashNations
		case BootNXP:
			f, flash = FilterNXP, FlashNXP
		}
		f.Accept = bootloaderAccept(expected)
		port, name, err := p.waitHID(ctx, f, prog)
		if err != nil {
			return err
		}
		defer port.Close()
		if err := CheckBootloaderName(expected, name); err != nil {
			return err
		}
		return flash(ctx, port, data, prog)
	}

	boot, err := waitFor(ctx, p.WaitTimeout, prog, p.Devices.USBBootloader)
	if err != nil {
		return err
	}
	defer boot.Close()
	if err := CheckBootloaderName(expected, boot.Product); err != nil {
		return err
	}
	if boot.Bulk != nil {
		return FlashWB32(ctx, boot.Bulk, data, prog)
	}
	if boot.DFU == nil {
		return fmt.Errorf("%w: %s is not a DFU device", ErrNoDevice, boot.Product)
	}
	return FlashDFU(ctx, *boot.DFU, data, DFUOptions{MassErase: p.MassErase, Verify: p.Verify}, prog)
}

func (p *Plan) flashModule(ctx context.Context, data []byte, prog Progress) error {
	port := p.Port
	if port == nil {
		if p.Keyboard == nil {
			return fmt.Errorf("%w: no keyboard connection", ErrNoDevice)
		}
		port = &connPort{kb: p.Keyboard}
	}
	b := &BTDFU{Port: port, Variant: BTPassThrough}
	info, err := b.Version(ctx)
	if err != nil {
		return err
	}
	if _, ok := KnownModules[info.Name]; !ok {
		return fmt.Errorf("%w: %q", ErrUnknownModule, info.Name)
	}
	if !p.SkipModelCheck {
		if err := CheckModuleModel(data, info.Model); err != nil {
			return err
		}
	}
	return b.Flash(ctx, data, prog)
}

func (p *Plan) bridgePort(ctx context.Context, prog Progress) (Port, func(), error) {
	if p.Port != nil {
		return p.Port, func() {}, nil
	}
	port, _, err := p.waitHID(ctx, FilterBTModule, prog)
	if err != nil {
		return nil, nil, err
	}
	return port, func() { port.Close() }, nil
}

func (p *Plan) flashBridge(ctx context.Context, data []byte, prog Progress) error {
	port, done, err := p.bridgePort(ctx, prog)
	if err != nil {
		return err
	}
	defer func() { done() }()
	b := &BTDFU{Port: port, Variant: BTModule}
	info, err := b.Version(ctx)
	if err != nil {
		return err
	}
	if p.Target == TargetReceiver {
		if _, err := b.ReadDFUVersion(ctx); err != nil {
			return err
		}
	}
	if !p.SkipModelCheck && p.Bootloader != BootKLD {
		if err := CheckModuleModel(data, info.Model); err != nil {
			return err
		}
	}
	if p.Target == TargetReceiver && b.DFUVersion == 2 {
		prog.report(StageEnterBootloader, 0, 1)
		if err := b.SwitchToBootloader(); err != nil {
			return err
		}
		done()
		if err := sleep(ctx, switchWait); err != nil {
			return err
		}
		prog.report(StageEnterBootloader, 1, 1)
		np, _, err := p.waitHID(ctx, FilterBTModule, prog)
		if err != nil {
			return err
		}
		done = func() { np.Close() }
		b = &BTDFU{Port: np, Variant: BTModule}
		if _, err := b.Version(ctx); err != nil {
			return err
		}
	}
	return b.Flash(ctx, data, prog)
}

func (p *Plan) flashCFU(ctx context.Context, data []byte, prog Progress) error {
	pkg, err := ParseCFUZip(data)
	if err != nil {
		return err
	}
	port := p.Port
	if port == nil {
		hp, _, err := p.waitHID(ctx, FilterCFU, prog)
		if err != nil {
			return err
		}
		defer hp.Close()
		port = hp
	}
	return FlashCFU(ctx, port, pkg, prog)
}

func (p *Plan) flashMouse(ctx context.Context, data []byte, prog Progress) error {
	if p.Port == nil {
		return fmt.Errorf("%w: no mouse connection", ErrNoDevice)
	}
	pkg, err := ParseMouseZip(data)
	if err != nil {
		return err
	}
	return FlashMouseNordic(ctx, p.Port, pkg, prog)
}
