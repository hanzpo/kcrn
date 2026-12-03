package firmware

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"testing"
)

const stm32Map = "@Internal Flash  /0x08000000/04*016Kg,01*064Kg,03*128Kg"

func TestParseMemoryMap(t *testing.T) {
	m, err := ParseMemoryMap(stm32Map)
	if err != nil {
		t.Fatal(err)
	}
	if m.Name != "Internal Flash" || len(m.Segments) != 3 {
		t.Fatalf("got %+v", m)
	}
	want := []Segment{
		{Start: 0x08000000, End: 0x08010000, SectorSize: 16384, Readable: true, Erasable: true, Writable: true},
		{Start: 0x08010000, End: 0x08020000, SectorSize: 65536, Readable: true, Erasable: true, Writable: true},
		{Start: 0x08020000, End: 0x08080000, SectorSize: 131072, Readable: true, Erasable: true, Writable: true},
	}
	for i, s := range want {
		if m.Segments[i] != s {
			t.Errorf("segment %d = %+v, want %+v", i, m.Segments[i], s)
		}
	}
	m, err = ParseMemoryMap("@Option Bytes  /0x1FFFC000/01*016 e")
	if err != nil || m.Segments[0].Erasable || !m.Segments[0].Writable || !m.Segments[0].Readable || m.Segments[0].SectorSize != 16 {
		t.Fatalf("option bytes: %+v %v", m, err)
	}
	if _, err := ParseMemoryMap("Internal Flash"); err == nil {
		t.Fatal("bad descriptor accepted")
	}
}

type fakeDFU struct {
	dfuse   bool
	xfer    int
	attrs   byte
	base    uint32
	flash   []byte
	state   byte
	status  byte
	addr    uint32
	pending func()
	erased  []uint32
	mass    bool
	plain   []byte
	leave   bool
	failAt  uint32
	uploads int
}

func newFakeDFU(dfuse bool) *fakeDFU {
	f := &fakeDFU{dfuse: dfuse, xfer: 2048, attrs: 0x0B, base: 0x08000000, flash: bytes.Repeat([]byte{0x5A}, 512*1024), state: stateIdle}
	return f
}

func (f *fakeDFU) config() []byte {
	proto, ver := byte(1), uint16(0x0110)
	if f.dfuse {
		proto, ver = 2, 0x011A
	}
	d := []byte{9, 2, 27, 0, 1, 1, 0, 0x80, 50}
	d = append(d, 9, 4, 0, 0, 0, 0xFE, 1, proto, 4)
	d = append(d, 9, 0x21, f.attrs, 0xFF, 0, byte(f.xfer), byte(f.xfer>>8), byte(ver), byte(ver>>8))
	return d
}

func (f *fakeDFU) sectorOf(addr uint32) (uint32, uint32) {
	m, _ := ParseMemoryMap(stm32Map)
	s := m.segment(addr)
	return s.Start + (addr-s.Start)/s.SectorSize*s.SectorSize, s.SectorSize
}

func (f *fakeDFU) Control(rType, req uint8, val, idx uint16, data []byte) (int, error) {
	switch {
	case rType == 0x80 && req == 6:
		return copy(data, f.config()), nil
	case rType == reqOut && req == dfuDnload:
		return f.dnload(val, data)
	case rType == reqIn && req == dfuGetStatus:
		switch f.state {
		case stateDnloadSync:
			f.state = stateDnBusy
		case stateDnBusy:
			if f.pending != nil {
				f.pending()
				f.pending = nil
			}
			if f.status == 0 {
				f.state = stateDnloadIdle
			} else {
				f.state = stateError
			}
		case stateManifestSync:
			f.state = stateManifest
			f.leave = true
		}
		return copy(data, []byte{f.status, 1, 0, 0, f.state, 0}), nil
	case rType == reqOut && req == dfuClrStatus:
		f.status, f.state = 0, stateIdle
		return 0, nil
	case rType == reqOut && req == dfuAbort:
		f.state = stateIdle
		return 0, nil
	case rType == reqIn && req == dfuUpload:
		f.uploads++
		off := f.addr - f.base + uint32(int(val-2)*f.xfer)
		return copy(data, f.flash[off:]), nil
	}
	return 0, fmt.Errorf("unexpected control %02x %d", rType, req)
}

func (f *fakeDFU) dnload(val uint16, data []byte) (int, error) {
	f.state = stateDnloadSync
	if !f.dfuse {
		if len(data) == 0 {
			f.state = stateManifestSync
			return 0, nil
		}
		f.plain = append(f.plain, data...)
		return len(data), nil
	}
	if val == 0 {
		switch {
		case len(data) == 0:
			f.state = stateManifestSync
		case data[0] == dfuseSetAddress && len(data) == 5:
			a := getLE32(data[1:])
			f.pending = func() { f.addr = a }
		case data[0] == dfuseErase && len(data) == 1:
			f.pending = func() {
				f.mass = true
				for i := range f.flash {
					f.flash[i] = 0xFF
				}
			}
		case data[0] == dfuseErase && len(data) == 5:
			a := getLE32(data[1:])
			f.pending = func() {
				start, size := f.sectorOf(a)
				if start != a {
					f.status = 10
					return
				}
				f.erased = append(f.erased, a)
				for i := a - f.base; i < a-f.base+size; i++ {
					f.flash[i] = 0xFF
				}
			}
		default:
			return 0, fmt.Errorf("bad DfuSe command % x", data)
		}
		return len(data), nil
	}
	off := f.addr - f.base + uint32(int(val-2)*f.xfer)
	chunk := append([]byte{}, data...)
	f.pending = func() {
		if f.failAt != 0 && f.addr >= f.failAt {
			f.status = 4
			return
		}
		for i, b := range chunk {
			if f.flash[int(off)+i] != 0xFF {
				f.status = 7
				return
			}
			f.flash[int(off)+i] = b
		}
	}
	return len(data), nil
}

type stageLog []string

func (l *stageLog) progress() Progress {
	return func(s Stage, done, total int) {
		e := s.String()
		if n := len(*l); n == 0 || (*l)[n-1] != e {
			*l = append(*l, e)
		}
	}
}

func TestFlashDfuSe(t *testing.T) {
	f := newFakeDFU(true)
	f.state = stateError
	f.status = 10
	img := testImage(70000)
	var log stageLog
	err := FlashDFU(context.Background(), DFUTarget{Dev: f, AltName: stm32Map}, img, DFUOptions{Verify: true}, log.progress())
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(f.flash[:len(img)], img) {
		t.Fatal("flash content differs")
	}
	if f.flash[len(img)] != 0xFF {
		t.Fatal("byte after image should stay erased")
	}
	want := []uint32{0x08000000, 0x08004000, 0x08008000, 0x0800C000, 0x08010000}
	if fmt.Sprint(f.erased) != fmt.Sprint(want) {
		t.Fatalf("erased %x, want %x", f.erased, want)
	}
	if f.flash[0x20000] != 0x5A {
		t.Fatal("sector beyond image was erased")
	}
	if !f.leave || f.addr != 0x08000000 {
		t.Fatalf("leave=%v addr=%x", f.leave, f.addr)
	}
	if f.uploads == 0 {
		t.Fatal("verify did not read back")
	}
	if fmt.Sprint(log) != "[erase write verify]" {
		t.Fatalf("stages %v", log)
	}
}

func TestFlashDfuSeMassErase(t *testing.T) {
	f := newFakeDFU(true)
	img := testImage(5000)
	if err := FlashDFU(context.Background(), DFUTarget{Dev: f, AltName: stm32Map}, img, DFUOptions{MassErase: true}, nil); err != nil {
		t.Fatal(err)
	}
	if !f.mass || len(f.erased) != 0 || !bytes.Equal(f.flash[:len(img)], img) {
		t.Fatalf("mass=%v erased=%v", f.mass, f.erased)
	}
}

func TestFlashDfuSeWriteError(t *testing.T) {
	f := newFakeDFU(true)
	f.failAt = 0x08000800
	err := FlashDFU(context.Background(), DFUTarget{Dev: f, AltName: stm32Map}, testImage(9000), DFUOptions{}, nil)
	var se *StatusError
	if !errors.As(err, &se) || se.Status != 4 {
		t.Fatalf("got %v", err)
	}
}

func TestFlashDfuSeNeedsMemoryMap(t *testing.T) {
	err := FlashDFU(context.Background(), DFUTarget{Dev: newFakeDFU(true)}, testImage(10), DFUOptions{}, nil)
	if err == nil {
		t.Fatal("flash without a memory map should fail")
	}
}

func TestFlashPlainDFU(t *testing.T) {
	f := newFakeDFU(false)
	img := testImage(5000)
	if err := FlashDFU(context.Background(), DFUTarget{Dev: f}, img, DFUOptions{}, nil); err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(f.plain, img) || !f.leave {
		t.Fatalf("plain DFU wrote %d bytes, leave=%v", len(f.plain), f.leave)
	}
}

type fakeBulk struct {
	writes [][]byte
	reads  int
}

func (b *fakeBulk) Write(p []byte) (int, error) {
	b.writes = append(b.writes, append([]byte{}, p...))
	return len(p), nil
}

func (b *fakeBulk) Read(p []byte) (int, error) {
	b.reads++
	return copy(p, []byte{0x5E}), nil
}

func TestFlashWB32(t *testing.T) {
	b := &fakeBulk{}
	img := testImage(600)
	if err := FlashWB32(context.Background(), b, img, nil); err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(b.writes[0], []byte{0x5E, 0xF0}) {
		t.Fatalf("erase % x", b.writes[0])
	}
	if len(b.writes) != 4 || b.reads != 4 {
		t.Fatalf("%d writes %d reads", len(b.writes), b.reads)
	}
	var got []byte
	for i, w := range b.writes[1:] {
		if len(w) != 268 {
			t.Fatalf("packet %d is %d bytes", i, len(w))
		}
		head := []byte{0x6A, 0, 0, 0, 0, byte(i), 0, 0x08, 0, 1, 0, 0}
		if !bytes.Equal(w[:12], head) {
			t.Fatalf("packet %d header % x, want % x", i, w[:12], head)
		}
		got = append(got, w[12:]...)
	}
	if !bytes.Equal(got[:600], img) || !bytes.Equal(got[600:], make([]byte, 168)) {
		t.Fatal("WB32 data differs")
	}
}
