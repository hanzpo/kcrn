package firmware

import (
	"bytes"
	"context"
	"errors"
	"testing"
)

func TestEnterBootloader(t *testing.T) {
	k := newFakeKeyboard()
	k.onSend = func(req []byte) [][]byte {
		if len(k.sends) == 1 {
			return [][]byte{{0xA7, 0x15, 0, 1}, {0xA3, 0, 0}, {0xA7, 0x15, 0, 2}, {0xA7, 0x15, 0, 3}}
		}
		return [][]byte{{0xA7, 0x15, 0, 4}}
	}
	var states []BootState
	if err := EnterBootloader(context.Background(), k, func(s BootState) { states = append(states, s) }); err != nil {
		t.Fatal(err)
	}
	if len(k.sends) != 2 || !bytes.Equal(k.sends[1], []byte{0xA7, 0x15}) {
		t.Fatalf("sends %x", k.sends)
	}
	want := []BootState{BootWaiting, BootHolding, BootAwaitConfirm, BootConfirmed}
	if len(states) != len(want) {
		t.Fatalf("states %v", states)
	}
	for i := range want {
		if states[i] != want[i] {
			t.Fatalf("states %v", states)
		}
	}
}

func TestEnterBootloaderFailures(t *testing.T) {
	cases := []struct {
		reply [][]byte
		want  error
	}{
		{[][]byte{{0xFF, 0x00}}, ErrManualBootloader},
		{nil, ErrManualBootloader},
		{[][]byte{{0xA7, 0x15, 0, 6}}, ErrBootExceeded},
		{[][]byte{{0xA7, 0x15, 0, 5}}, ErrBootTimeout},
	}
	for _, c := range cases {
		k := newFakeKeyboard()
		k.onSend = func([]byte) [][]byte { return c.reply }
		if err := EnterBootloader(context.Background(), k, nil); !errors.Is(err, c.want) {
			t.Errorf("reply %x: got %v, want %v", c.reply, err, c.want)
		}
	}
}

func TestDFUName(t *testing.T) {
	k := newFakeKeyboard()
	k.onDo = func(req []byte) []byte {
		if !bytes.Equal(req, []byte{0xA7, 0x02, 0x03}) {
			t.Fatalf("request % x", req)
		}
		return append([]byte{0xA7, 0x02, 0, 3, 7}, "LPC5516"...)
	}
	name, err := DFUName(k)
	if err != nil || name != "LPC5516" {
		t.Fatalf("%q %v", name, err)
	}
	exp := BootloaderName(name, BootNXP)
	if exp != "LPC5516 / USB COMPOSITE DEVICE" {
		t.Fatalf("expected name %q", exp)
	}
	if CheckBootloaderName(exp, "USB COMPOSITE DEVICE") != nil || CheckBootloaderName(exp, "STM32 BOOTLOADER") == nil {
		t.Fatal("name check")
	}
	if BootloaderName("Keychron N32 DFU Device", BootNations) != "N32 DFU Device" {
		t.Fatal("Nations name")
	}
	if CheckBootloaderName("", "anything") != nil {
		t.Fatal("empty expected name must pass")
	}
}

func TestCheckModel(t *testing.T) {
	bin := append(testImage(100), 0x34, 0x34, 0x11, 0x03)
	if CheckModel(bin, 0x3434, 0x0311) != nil {
		t.Fatal("V1 bytes not found")
	}
	if !errors.Is(CheckModel(bin, 0x3434, 0x0312), ErrDiffModel) {
		t.Fatal("wrong PID accepted")
	}
	if CheckModel(nil, 0x3434, 0x0a33) != nil || CheckModel(nil, 0x3434, 0x0437) != nil {
		t.Fatal("exempt boards must pass")
	}
	z := makeZip(t, map[string][]byte{"app.bin": bin, "app.dat": {1}})
	if CheckModelZip(z, 0x3434, 0x0311) != nil || CheckModelZip(z, 0x3434, 0x0312) == nil {
		t.Fatal("zip model check")
	}
	if ResolveURL("upload/firmware/v1.bin") != "https://launcher.keychron.com/static/firmware/v1.bin" {
		t.Fatal(ResolveURL("upload/firmware/v1.bin"))
	}
	if ResolveURL("https://cdn.example/a.bin") != "https://cdn.example/a.bin" {
		t.Fatal("absolute URL changed")
	}
}

func TestFlashXJ(t *testing.T) {
	img := testImage(1200)
	var stream []byte
	steps := 0
	p := &fakePort{}
	p.handler = func(id byte, d []byte) []report {
		if id != 1 || len(d) != 515 {
			t.Fatalf("report %d len %d", id, len(d))
		}
		if d[0] != 0xA5 {
			return nil
		}
		steps++
		switch {
		case steps <= 2:
			return []report{{1, []byte{0xA5, 0x08}}}
		case steps <= 4 || d[1] == 0x80:
			return []report{{1, []byte{0xA5, 0x00}}}
		}
		n := int(d[1]) | int(d[2])<<8
		stream = append(stream, d[7:3+n]...)
		return []report{{1, []byte{0xA1}}}
	}
	if err := FlashXJ(context.Background(), p, img, nil); err != nil {
		t.Fatal(err)
	}
	cmds := 0
	for _, w := range p.writes {
		if w.data[0] == 0xA5 {
			cmds++
		}
	}
	if cmds != 4+3+1 {
		t.Fatalf("%d A5 commands", cmds)
	}
	head := []byte{0, 4, 0, 0x80, 0xB0, 0x04, 0, 0, 0, 0, 1, 0}
	if !bytes.Equal(stream[:12], head) || !bytes.Equal(stream[12:], img) {
		t.Fatalf("stream head % x", stream[:12])
	}
	first := p.writes[8].data
	if !bytes.Equal(first[:7], []byte{0xA5, 0x00, 0x02, 4, 3, 0, 0}) {
		t.Fatalf("first chunk header % x", first[:7])
	}
	second := p.writes[9].data
	if !bytes.Equal(second[:7], []byte{0xA5, 0x00, 0x02, 4, 0, 1, 0}) {
		t.Fatalf("second chunk header % x", second[:7])
	}
	last := p.writes[len(p.writes)-2].data
	if !bytes.Equal(last[:7], []byte{0xA5, 0x80, 0, 0x08, 0x01, 0, 0}) {
		t.Fatalf("reset % x", last[:7])
	}
	if p.writes[len(p.writes)-1].data[0] != 0xA1 {
		t.Fatal("no final ack")
	}
}

func TestFlashXJNoReply(t *testing.T) {
	err := FlashXJ(context.Background(), &fakePort{}, testImage(10), nil)
	if !errors.Is(err, ErrNoReply) {
		t.Fatalf("got %v", err)
	}
}

func TestFlashXJNew(t *testing.T) {
	img := testImage(200)
	var got []byte
	p := &fakePort{}
	p.handler = func(id byte, d []byte) []report {
		if id != 0 || len(d) != 64 {
			t.Fatalf("report %d len %d", id, len(d))
		}
		if bytes.HasPrefix(d, []byte{0x99, 0x55, 0x80, 0x03}) {
			return []report{{0, []byte{0x99, 0x55, 0x80, 3, 1, 2}}}
		}
		got = append(got, d...)
		if len(got) >= len(img) {
			return []report{{0, []byte{0x99, 0x55, 0x80, 2, 3}}}
		}
		return nil
	}
	if err := FlashXJNew(context.Background(), p, img, nil); err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(got[:200], img) || len(got) != 256 {
		t.Fatalf("got %d bytes", len(got))
	}

	p = &fakePort{}
	p.handler = func(id byte, d []byte) []report {
		if d[0] == 0x99 {
			return []report{{0, []byte{0, 0, 0, 3, 1, 2}}}
		}
		return []report{{0, []byte{0, 0, 0, 1, 0}}}
	}
	if err := FlashXJNew(context.Background(), p, img, nil); !errors.Is(err, ErrRejected) {
		t.Fatalf("got %v", err)
	}
}

func TestFlashNations(t *testing.T) {
	img := testImage(300)
	var got []byte
	var frame []byte
	seqs := []byte{}
	p := &fakePort{}
	p.handler = func(id byte, d []byte) []report {
		if id != 0 || len(d) != 64 {
			t.Fatalf("report %d len %d", id, len(d))
		}
		frame = append(frame, d...)
		if len(frame) < 192 {
			return nil
		}
		f := frame[:133]
		frame = nil
		var sum byte
		for _, b := range f {
			sum += b
		}
		if sum != 0 || f[0] != 1 || f[1] != 1 || f[3] != 128 {
			t.Fatalf("bad frame % x", f[:5])
		}
		seqs = append(seqs, f[2])
		got = append(got, f[4:132]...)
		return []report{{0, []byte{1, 1}}}
	}
	if err := FlashNations(context.Background(), p, img, nil); err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(got[:300], img) || !bytes.Equal(got[300:], make([]byte, 84)) {
		t.Fatal("Nations data differs")
	}
	if !bytes.Equal(seqs, []byte{0, 1, 2}) {
		t.Fatalf("seqs %v", seqs)
	}
	end := p.writes[len(p.writes)-1].data
	if !bytes.Equal(end[:5], []byte{1, 1, 3, 0, 0xFB}) {
		t.Fatalf("end % x", end[:5])
	}
}

type fakeNXP struct {
	flash    []byte
	writing  int
	erased   bool
	cmds     []byte
	failTag  byte
	resetted bool
}

func (f *fakeNXP) handle(id byte, d []byte) []report {
	l := int(d[1]) | int(d[2])<<8
	pkt := d[3 : 3+l]
	resp := func(tag byte, status uint32) []report {
		r := append([]byte{0xA0, 0, 0, 2}, le32(status)...)
		r = append(r, tag, 0, 0, 0)
		return []report{{3, append(append([]byte{0}, le16(len(r))...), r...)}}
	}
	if id == 2 {
		f.flash = append(f.flash, pkt...)
		if len(f.flash) == f.writing {
			return resp(4, 0)
		}
		return nil
	}
	tag := pkt[0]
	f.cmds = append(f.cmds, tag)
	status := uint32(0)
	if tag == f.failTag {
		status = 10200
	}
	switch tag {
	case 7:
		return []report{{3, []byte{0, 12, 0, 0xA7, 0, 0, 2, 0, 0, 0, 0, 1, 0, 0, 0}}}
	case 2:
		f.erased = getLE32(pkt[4:8]) == 0
		return resp(tag, status)
	case 4:
		f.writing = int(getLE32(pkt[8:12]))
		if pkt[1] != 1 {
			panic("write-memory without data phase flag")
		}
		return resp(tag, status)
	case 11:
		f.resetted = true
	}
	return nil
}

func TestFlashNXP(t *testing.T) {
	img := testImage(1000)
	f := &fakeNXP{}
	p := &fakePort{handler: f.handle}
	if err := FlashNXP(context.Background(), p, img, nil); err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(f.flash, img) || !f.erased || !f.resetted {
		t.Fatalf("flash %d bytes erased %v reset %v", len(f.flash), f.erased, f.resetted)
	}
	if !bytes.Equal(f.cmds, []byte{7, 2, 4, 11}) {
		t.Fatalf("commands %v", f.cmds)
	}
	for _, w := range p.writes {
		if len(w.data) != 59 || w.data[0] != 0 {
			t.Fatalf("bad report %d % x", w.id, w.data[:4])
		}
	}
	erase := p.writes[1].data
	want := []byte{0, 16, 0, 2, 0, 0, 3, 0, 0, 0, 0, 0xE8, 3, 0, 0, 0, 0, 0, 0}
	if !bytes.Equal(erase[:len(want)], want) {
		t.Fatalf("erase % x", erase[:len(want)])
	}

	f = &fakeNXP{failTag: 2}
	err := FlashNXP(context.Background(), &fakePort{handler: f.handle}, img, nil)
	var se *StatusError
	if !errors.As(err, &se) || se.Status != 10200 {
		t.Fatalf("got %v", err)
	}
}
