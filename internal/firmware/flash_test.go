package firmware

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"testing"
	"time"
)

type fakeDevices struct {
	usb     *USBBoot
	usbWait int
	hid     map[uint16]Port
	names   map[uint16]string
	opened  []uint16
	serial  *bytes.Buffer
}

func (d *fakeDevices) USBBootloader() (*USBBoot, error) {
	if d.usbWait > 0 {
		d.usbWait--
		return nil, ErrNoDevice
	}
	if d.usb == nil {
		return nil, ErrNoDevice
	}
	return d.usb, nil
}

func filterKey(f HIDFilter) uint16 {
	if f.UsagePage != 0 {
		return f.UsagePage
	}
	return f.VIDs[0]
}

func (d *fakeDevices) HID(f HIDFilter) (Port, string, error) {
	k := filterKey(f)
	p, ok := d.hid[k]
	if !ok {
		return nil, "", ErrNoDevice
	}
	if f.Accept != nil && !f.Accept(d.names[k]) {
		return nil, "", ErrNoDevice
	}
	d.opened = append(d.opened, k)
	return p, d.names[k], nil
}

type nopCloser struct{ io.Writer }

func (nopCloser) Read([]byte) (int, error) { return 0, io.EOF }
func (nopCloser) Close() error             { return nil }

func (d *fakeDevices) Serial(name string) (io.ReadWriteCloser, error) {
	if d.serial == nil {
		return nil, ErrNoDevice
	}
	return nopCloser{d.serial}, nil
}

func jumpingKeyboard(dfuName string) *fakeKeyboard {
	k := newFakeKeyboard()
	k.onSend = func([]byte) [][]byte { return [][]byte{{0xA7, 0x15, 0, 4}} }
	k.onDo = func(req []byte) []byte { return append([]byte{0xA7, 2, 0, 3, byte(len(dfuName))}, dfuName...) }
	return k
}

func v1Image(n int) []byte { return append(testImage(n), 0x34, 0x34, 0x11, 0x03) }

func TestFlashPlanSTM(t *testing.T) {
	f := newFakeDFU(true)
	devs := &fakeDevices{usbWait: 2, usb: &USBBoot{USBID: IDSTM32, Product: "STM32  BOOTLOADER", DFU: &DFUTarget{Dev: f, AltName: stm32Map}}}
	img := v1Image(40000)
	var log stageLog
	var states []BootState
	plan := Plan{
		Image: &Image{Data: img}, VID: 0x3434, PID: 0x0311,
		Keyboard: jumpingKeyboard("STM32 BOOTLOADER"), BootloaderJump: true,
		OnBootState: func(s BootState) { states = append(states, s) },
		Devices:     devs, WaitTimeout: time.Second,
	}
	if err := Flash(context.Background(), plan, log.progress()); err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(f.flash[:len(img)], img) || !f.leave {
		t.Fatal("DfuSe flash did not complete")
	}
	if fmt.Sprint(log) != "[enter bootloader wait for device erase write done]" {
		t.Fatalf("stages %v", log)
	}
	if len(states) != 1 || states[0] != BootConfirmed {
		t.Fatalf("states %v", states)
	}
}

func TestFlashPlanMCUErrors(t *testing.T) {
	f := newFakeDFU(true)
	devs := &fakeDevices{usb: &USBBoot{USBID: IDSTM32, Product: "STM32  BOOTLOADER", DFU: &DFUTarget{Dev: f, AltName: stm32Map}}}
	base := Plan{Image: &Image{Data: v1Image(100)}, VID: 0x3434, PID: 0x0311, Devices: devs, WaitTimeout: 10 * time.Millisecond}

	p := base
	if err := Flash(context.Background(), p, nil); !errors.Is(err, ErrManualBootloader) {
		t.Fatalf("no jump support: %v", err)
	}
	p.Manual = true
	if err := Flash(context.Background(), p, nil); err != nil {
		t.Fatalf("manual: %v", err)
	}

	p = base
	p.Manual = true
	p.PID = 0x0312
	if err := Flash(context.Background(), p, nil); !errors.Is(err, ErrDiffModel) {
		t.Fatalf("other model: %v", err)
	}
	p.SkipModelCheck = true
	if err := Flash(context.Background(), p, nil); err != nil {
		t.Fatalf("skip model check: %v", err)
	}

	p = base
	p.Keyboard, p.BootloaderJump = jumpingKeyboard("WB32 DFU"), true
	if err := Flash(context.Background(), p, nil); !errors.Is(err, ErrWrongBootloader) {
		t.Fatalf("wrong bootloader: %v", err)
	}

	p = base
	p.Manual = true
	p.Devices = &fakeDevices{}
	if err := Flash(context.Background(), p, nil); !errors.Is(err, ErrNoDevice) {
		t.Fatalf("no device: %v", err)
	}

	p = base
	p.Image = nil
	if err := Flash(context.Background(), p, nil); !errors.Is(err, ErrBadImage) {
		t.Fatalf("no image: %v", err)
	}
}

func TestFlashPlanWB32(t *testing.T) {
	b := &fakeBulk{}
	devs := &fakeDevices{usb: &USBBoot{USBID: IDWB32, Product: "WB Device in DFU Mode", Bulk: b}}
	plan := Plan{Image: &Image{Data: v1Image(300)}, VID: 0x3434, PID: 0x0311, Manual: true, Devices: devs}
	if err := Flash(context.Background(), plan, nil); err != nil {
		t.Fatal(err)
	}
	if len(b.writes) != 3 {
		t.Fatalf("%d bulk writes", len(b.writes))
	}
}

func TestFlashPlanHIDBootloaders(t *testing.T) {
	nxp := &fakeNXP{}
	devs := &fakeDevices{
		hid:   map[uint16]Port{0xFF00: &fakePort{handler: nxp.handle}},
		names: map[uint16]string{0xFF00: "USB COMPOSITE DEVICE"},
	}
	img := testImage(500)
	plan := Plan{Bootloader: BootNXP, Image: &Image{Data: img}, VID: 0x3434, PID: 0x0999, Keyboard: jumpingKeyboard("LPC5516"), BootloaderJump: true, Devices: devs}
	if err := Flash(context.Background(), plan, nil); err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(nxp.flash, img) {
		t.Fatal("NXP data differs")
	}

	serial := &bytes.Buffer{}
	devs = &fakeDevices{serial: serial}
	z := makeZip(t, map[string][]byte{"manifest.json": []byte(`{"manifest":{"application":{}}}`), "a.dat": {1}, "a.bin": v1Image(600)})
	plan = Plan{Bootloader: BootPCA, Image: &Image{Data: z}, VID: 0x3434, PID: 0x0311, Manual: true, Devices: devs}
	if err := Flash(context.Background(), plan, nil); !errors.Is(err, ErrNoSerialPort) {
		t.Fatalf("no port: %v", err)
	}
	plan.SerialPort = "/dev/cu.usbmodem1"
	if err := Flash(context.Background(), plan, nil); err != nil {
		t.Fatal(err)
	}
	if len(decodeSlip(t, serial.Bytes())) != 5 {
		t.Fatal("Nordic packets")
	}
}

func TestFlashPlanReceiverRematch(t *testing.T) {
	app := &fakeModule{variant: BTModule, model: "KCH_KB2", dfuVer: 2, upgrade: 2}
	boot := &fakeModule{variant: BTModule, model: "KCH_KB2", dfuVer: 2, upgrade: 1}
	appPort := &fakePort{handler: app.handle}
	devs := &fakeDevices{hid: map[uint16]Port{0x8C: &fakePort{handler: boot.handle}}}
	img := append(testImage(100), "KCH_KB2"...)
	plan := Plan{Target: TargetReceiver, Image: &Image{Data: img}, Port: appPort, Devices: devs}
	if err := Flash(context.Background(), plan, nil); err != nil {
		t.Fatal(err)
	}
	if !app.boot || len(app.data) != 0 {
		t.Fatalf("app module: boot %v data %d", app.boot, len(app.data))
	}
	if !bytes.Equal(boot.data, img) || !boot.switched {
		t.Fatal("bootloader module did not get the image")
	}

	app = &fakeModule{variant: BTModule, model: "KCH_KB2", dfuVer: 1, upgrade: 2}
	plan.Port = &fakePort{handler: app.handle}
	if err := Flash(context.Background(), plan, nil); err != nil {
		t.Fatal(err)
	}
	if app.boot || !bytes.Equal(app.data, img) {
		t.Fatal("DFU v1 receiver should flash in place")
	}

	plan.Image = &Image{Data: testImage(100)}
	plan.Port = &fakePort{handler: (&fakeModule{variant: BTModule, model: "KCH_KB2", dfuVer: 1}).handle}
	if err := Flash(context.Background(), plan, nil); !errors.Is(err, ErrDiffModel) {
		t.Fatalf("model check: %v", err)
	}
	plan.Target, plan.Bootloader = TargetBridge, BootKLD
	plan.Port = &fakePort{handler: (&fakeModule{variant: BTModule, model: "KCH_KB2", dfuVer: 1}).handle}
	if err := Flash(context.Background(), plan, nil); err != nil {
		t.Fatalf("KLD skips the model check: %v", err)
	}
}

func TestFlashPlanCFU(t *testing.T) {
	p := &fakePort{}
	devs := &fakeDevices{hid: map[uint16]Port{CFUVendor: p}}
	z := makeZip(t, map[string][]byte{"x_offer.bin": {1}, "x_payload.bin": make([]byte, 57)})
	plan := Plan{Target: TargetCFU, Image: &Image{Data: z}, Devices: devs}
	if err := Flash(context.Background(), plan, nil); err != nil {
		t.Fatal(err)
	}
	if len(p.writes) != 2 || p.writes[1].data[0] != 0x80 {
		t.Fatalf("writes %+v", p.writes)
	}
}
