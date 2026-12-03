package firmware

import (
	"context"
	"errors"
	"fmt"
	"io"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/google/gousb"
	"github.com/sstallion/go-hid"
	"go.bug.st/serial"

	"github.com/hanzpo/kcrn/internal/hidio"
)

type USBID struct{ VID, PID uint16 }

var (
	IDSTM32 = USBID{0x0483, 0xDF11}
	IDAT32  = USBID{0x2E3C, 0xDF11}
	IDWB32  = USBID{0x342D, 0xDFA0}
)

type USBBoot struct {
	USBID
	Product string
	DFU     *DFUTarget
	Bulk    Bulk
	close   func() error
}

func (u *USBBoot) Close() error {
	if u.close == nil {
		return nil
	}
	return u.close()
}

type HIDFilter struct {
	VIDs      []uint16
	PID       uint16
	UsagePage uint16
	Usage     uint16
	Name      *regexp.Regexp
	Accept    func(product string) bool
	Numbered  bool
}

func (f HIDFilter) match(d *hid.DeviceInfo) bool {
	if len(f.VIDs) > 0 && !slices.Contains(f.VIDs, d.VendorID) {
		return false
	}
	if f.PID != 0 && d.ProductID != f.PID {
		return false
	}
	if f.UsagePage != 0 && (d.UsagePage != f.UsagePage || d.Usage != f.Usage) {
		return false
	}
	if f.Accept != nil && !f.Accept(d.ProductStr) {
		return false
	}
	return f.Name == nil || f.Name.MatchString(d.ProductStr)
}

var bootName = regexp.MustCompile(`DFU|Bootloader|Boot ROM|XJ|USB COMPOSITE DEVICE`)

func bootloaderAccept(expected string) func(string) bool {
	return func(product string) bool {
		if expected != "" {
			return CheckBootloaderName(expected, product) == nil
		}
		return bootName.MatchString(product)
	}
}

var (
	FilterXJ       = HIDFilter{VIDs: []uint16{0x34B7}, Numbered: true}
	FilterXJNew    = HIDFilter{UsagePage: 0xFF00, Usage: 1}
	FilterNations  = HIDFilter{VIDs: []uint16{0x19F5, 0x3434}, Name: bootName}
	FilterNXP      = HIDFilter{UsagePage: 0xFF00, Usage: 1, Numbered: true}
	FilterCFU      = HIDFilter{VIDs: []uint16{CFUVendor}, PID: CFUProduct, Numbered: true}
	FilterBTModule = HIDFilter{UsagePage: hidio.PageBridge, Usage: hidio.UsageBridge, Numbered: true}
)

type Devices interface {
	USBBootloader() (*USBBoot, error)
	HID(f HIDFilter) (Port, string, error)
	Serial(name string) (io.ReadWriteCloser, error)
}

type System struct{}

func isDfuSeName(name string) bool {
	return strings.Contains(name, "STM") || strings.Contains(name, "DFU in FS Mode")
}

func (System) USBBootloader() (*USBBoot, error) {
	ctx := gousb.NewContext()
	devs, err := ctx.OpenDevices(func(d *gousb.DeviceDesc) bool {
		id := USBID{uint16(d.Vendor), uint16(d.Product)}
		return id == IDSTM32 || id == IDAT32 || id == IDWB32
	})
	for _, d := range devs[min(1, len(devs)):] {
		d.Close()
	}
	if len(devs) == 0 {
		ctx.Close()
		if err != nil {
			return nil, fmt.Errorf("%w: %v", ErrNoDevice, err)
		}
		return nil, ErrNoDevice
	}
	dev := devs[0]
	fail := func(err error) (*USBBoot, error) {
		dev.Close()
		ctx.Close()
		return nil, err
	}
	dev.ControlTimeout = 5 * time.Second
	dev.SetAutoDetach(true)
	name, _ := dev.Product()
	boot := &USBBoot{USBID: USBID{uint16(dev.Desc.Vendor), uint16(dev.Desc.Product)}, Product: name}
	cfgNum, err := dev.ActiveConfigNum()
	if err != nil || cfgNum == 0 {
		cfgNum = 1
	}
	cfg, err := dev.Config(cfgNum)
	if err != nil {
		return fail(err)
	}
	wb := !isDfuSeName(name) && (strings.Contains(name, "WB") || boot.USBID == IDWB32)
	if wb {
		intf, err := cfg.Interface(0, 0)
		if err != nil {
			cfg.Close()
			return fail(err)
		}
		out, err := intf.OutEndpoint(1)
		if err == nil {
			var in *gousb.InEndpoint
			if in, err = intf.InEndpoint(1); err == nil {
				boot.Bulk = &usbBulk{in: in, out: out}
			}
		}
		if err != nil {
			intf.Close()
			cfg.Close()
			return fail(err)
		}
		boot.close = func() error { intf.Close(); cfg.Close(); dev.Close(); return ctx.Close() }
		return boot, nil
	}
	for _, d := range cfg.Desc.Interfaces {
		for _, alt := range d.AltSettings {
			if alt.Class != 0xFE || alt.SubClass != 0x01 {
				continue
			}
			intf, err := cfg.Interface(alt.Number, alt.Alternate)
			if err != nil {
				cfg.Close()
				return fail(err)
			}
			altName, _ := dev.InterfaceDescription(cfgNum, alt.Number, alt.Alternate)
			boot.DFU = &DFUTarget{Dev: dev, Interface: uint16(alt.Number), Alt: uint8(alt.Alternate), AltName: altName}
			boot.close = func() error { intf.Close(); cfg.Close(); dev.Close(); return ctx.Close() }
			return boot, nil
		}
	}
	cfg.Close()
	return fail(fmt.Errorf("%w: %s has no DFU interface", ErrNoDevice, name))
}

type usbBulk struct {
	in  *gousb.InEndpoint
	out *gousb.OutEndpoint
}

func (b *usbBulk) Write(p []byte) (int, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	return b.out.WriteContext(ctx, p)
}

func (b *usbBulk) Read(p []byte) (int, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	return b.in.ReadContext(ctx, p)
}

func (System) HID(f HIDFilter) (Port, string, error) {
	if err := hid.Init(); err != nil {
		return nil, "", err
	}
	var found *hid.DeviceInfo
	errStop := errors.New("stop")
	err := hid.Enumerate(hid.VendorIDAny, hid.ProductIDAny, func(d *hid.DeviceInfo) error {
		if f.match(d) {
			found = d
			return errStop
		}
		return nil
	})
	if err != nil && err != errStop {
		return nil, "", err
	}
	if found == nil {
		return nil, "", ErrNoDevice
	}
	p, err := OpenHIDPort(found.Path, f.Numbered)
	if err != nil {
		return nil, "", err
	}
	return p, found.ProductStr, nil
}

func (System) Serial(name string) (io.ReadWriteCloser, error) {
	return serial.Open(name, &serial.Mode{BaudRate: 115200})
}

func SerialPorts() ([]string, error) { return serial.GetPortsList() }

type USBDevice struct {
	USBID
	Product string
}

func ListUSBBootloaders() ([]USBDevice, error) {
	ctx := gousb.NewContext()
	defer ctx.Close()
	devs, err := ctx.OpenDevices(func(d *gousb.DeviceDesc) bool {
		id := USBID{uint16(d.Vendor), uint16(d.Product)}
		return id == IDSTM32 || id == IDAT32 || id == IDWB32
	})
	var out []USBDevice
	for _, d := range devs {
		name, _ := d.Product()
		out = append(out, USBDevice{USBID{uint16(d.Desc.Vendor), uint16(d.Desc.Product)}, name})
		d.Close()
	}
	return out, err
}
