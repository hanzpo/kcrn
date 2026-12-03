package firmware

import (
	"bytes"
	"context"
	"errors"
	"hash/crc32"
	"testing"
)

func TestCRC16(t *testing.T) {
	if got := crc16CCITT([]byte("123456789")); got != 0x29B1 {
		t.Fatalf("crc16 = %04x", got)
	}
}

func TestSlipHeader(t *testing.T) {
	h := slipHeader(1, 1, 1, 14, 20)
	want := []byte{0xD1, 0x4E, 0x01, 0xE0}
	if !bytes.Equal(h, want) {
		t.Fatalf("header % x, want % x", h, want)
	}
}

func decodeSlip(t *testing.T, stream []byte) [][]byte {
	t.Helper()
	var frames [][]byte
	var cur []byte
	in := false
	for i := 0; i < len(stream); i++ {
		b := stream[i]
		if b == 0xC0 {
			if in && len(cur) > 0 {
				frames = append(frames, cur)
				cur = nil
				in = false
				continue
			}
			in = true
			continue
		}
		if b == 0xDB {
			i++
			switch stream[i] {
			case 0xDC:
				b = 0xC0
			case 0xDD:
				b = 0xDB
			}
		}
		cur = append(cur, b)
	}
	var payloads [][]byte
	for i, f := range frames {
		h := f[:4]
		if h[0]+h[1]+h[2]+h[3] != 0 {
			t.Fatalf("frame %d header checksum", i)
		}
		if h[0]&7 != byte(i+1)%8 || h[1]&0xF != 14 {
			t.Fatalf("frame %d header % x", i, h)
		}
		n := int(h[1]>>4) | int(h[2])<<4
		if n != len(f)-6 {
			t.Fatalf("frame %d length %d vs %d", i, n, len(f)-6)
		}
		crc := crc16CCITT(f[:len(f)-2])
		if f[len(f)-2] != byte(crc) || f[len(f)-1] != byte(crc>>8) {
			t.Fatalf("frame %d crc", i)
		}
		payloads = append(payloads, f[4:len(f)-2])
	}
	return payloads
}

func TestFlashNordicSerial(t *testing.T) {
	app := testImage(1100)
	app[5], app[6] = 0xC0, 0xDB
	z := makeZip(t, map[string][]byte{
		"manifest.json":  []byte(`{"manifest":{"application":{"bin_file":"app.bin","dat_file":"app.dat"}}}`),
		"nrf52_app.dat":  {9, 8, 7},
		"nrf52_app.bin":  app,
		"other/readme":   []byte("{}"),
		"emptydir/":      nil,
		"x/ignored.json": []byte("[]"),
	})
	pkg, err := ParseNordicZip(z)
	if err != nil {
		t.Fatal(err)
	}
	var out bytes.Buffer
	if err := FlashNordicSerial(context.Background(), &out, pkg, nil); err != nil {
		t.Fatal(err)
	}
	p := decodeSlip(t, out.Bytes())
	if len(p) != 1+1+3+1 {
		t.Fatalf("%d packets", len(p))
	}
	start := append(append(append(append(le32(3), le32(4)...), le32(0)...), le32(0)...), le32(1100)...)
	if !bytes.Equal(p[0], start) {
		t.Fatalf("start % x", p[0])
	}
	if !bytes.Equal(p[1], []byte{1, 0, 0, 0, 9, 8, 7, 0, 0}) {
		t.Fatalf("init % x", p[1])
	}
	var got []byte
	for _, d := range p[2:5] {
		if getLE32(d) != 4 {
			t.Fatalf("data type % x", d[:4])
		}
		got = append(got, d[4:]...)
	}
	if !bytes.Equal(got, app) || len(p[4]) != 4+76 {
		t.Fatal("app data differs")
	}
	if !bytes.Equal(p[5], le32(5)) {
		t.Fatalf("validate % x", p[5])
	}

	bad := makeZip(t, map[string][]byte{"manifest.json": []byte(`{"manifest":{"softdevice":{}}}`), "a.dat": {1}, "a.bin": {1}})
	if _, err := ParseNordicZip(bad); !errors.Is(err, ErrBadImage) {
		t.Fatalf("softdevice-only package: %v", err)
	}
}

type fakeModule struct {
	variant  BTVariant
	model    string
	dfuVer   byte
	upgrade  byte
	data     []byte
	seqs     []byte
	crc      []byte
	switched bool
	boot     bool
	dropData int
	badCRC   bool
}

func (m *fakeModule) reply(seq, cmd byte, body ...byte) []report {
	r := make([]byte, 32)
	if m.variant == BTPassThrough {
		r[0] = 3
		copy(r[1:], []byte{0xAA, 0x57, byte(len(body) + 5), 0, seq, 0xA3, 0, cmd})
		copy(r[9:], body)
		return []report{{0, r}}
	}
	copy(r, []byte{0xAA, 0x55, byte(len(body) + 5), 0, 0, 0, seq, cmd, 0})
	copy(r[9:], body)
	return []report{{0, r}}
}

func (m *fakeModule) handle(id byte, d []byte) []report {
	if m.variant == BTModule && id != 0xB2 || m.variant == BTPassThrough && id != 0 || len(d) != 32 {
		panic("bad report framing")
	}
	n := d[2]
	if d[0] != 0xAA || d[3] != ^n {
		panic("bad header")
	}
	seq, cmd := d[4], d[5]
	switch cmd {
	case 0x60:
		body := make([]byte, 40)
		copy(body[0:], m.model)
		copy(body[12:], "1.2.3")
		copy(body[22:], "HW1")
		full := make([]byte, 9, 50)
		if m.variant == BTPassThrough {
			copy(full, []byte{0xAA, 0x57, byte(len(body) + 4), 0, seq, 0xA3, 0, cmd, 0})
		} else {
			copy(full, []byte{0xAA, 0x55, byte(len(body) + 4), 0, 0, 0, seq, cmd, 0})
		}
		full = append(full, body...)
		var out []report
		prefix := []byte{}
		if m.variant == BTPassThrough {
			prefix = []byte{3}
		}
		step := 32 - len(prefix)
		for off := 0; off < len(full); off += step {
			out = append(out, report{0, pad(append(append([]byte{}, prefix...), full[off:min(len(full), off+step)]...), 32)})
		}
		return out
	case 0x61:
		return m.reply(seq, cmd, m.dfuVer, m.upgrade)
	case 0x62, 0x63:
		if cmd == 0x63 && d[6] != m.upgrade {
			panic("wrong upgrade version")
		}
		return m.reply(seq, cmd)
	case 0x64:
		if m.dropData > 0 {
			m.dropData--
			return nil
		}
		var chunk []byte
		sum := 0
		switch {
		case m.variant == BTPassThrough:
			chunk = d[8 : 8+int(n)-5]
			sum = 0x64 + int(seq)
		case m.upgrade == 1:
			chunk = d[8 : 8+int(n)-3]
			sum = 0x64
		default:
			chunk = d[6 : 6+int(n)-3]
			sum = 0x64
		}
		for _, b := range chunk {
			sum += int(b)
		}
		end := len(d[:6]) + len(chunk)
		if m.variant == BTPassThrough || m.upgrade == 1 {
			end += 2
		}
		if d[end] != byte(sum) || d[end+1] != byte(sum>>8) {
			panic("bad data checksum")
		}
		m.data = append(m.data, chunk...)
		m.seqs = append(m.seqs, seq)
		return m.reply(seq, cmd)
	case 0x65:
		m.crc = append([]byte{}, d[6:14]...)
		status := byte(0)
		if m.badCRC {
			status = 1
		}
		if m.variant == BTPassThrough {
			return m.reply(seq, cmd, status, 0)
		}
		r := m.reply(seq, cmd)
		r[0].data[9] = status
		return r
	case 0x66:
		m.switched = true
	case 0x67:
		m.boot = true
	}
	return nil
}

func TestBTModuleFlash(t *testing.T) {
	for _, upgrade := range []byte{1, 2} {
		img := testImage(16*300 + 5)
		m := &fakeModule{variant: BTModule, model: "KCH_KB1", dfuVer: 2, upgrade: upgrade, dropData: 2}
		b := &BTDFU{Port: &fakePort{handler: m.handle}, Variant: BTModule}
		info, err := b.Version(context.Background())
		if err != nil {
			t.Fatal(err)
		}
		if info.Name != "KCH_KB1" || info.Firmware != "1.2.3" || info.Hardware != "HW1" {
			t.Fatalf("info %+v", info)
		}
		if err := CheckModuleModel(append(testImage(50), "KCH_KB1"...), info.Model); err != nil {
			t.Fatal(err)
		}
		if err := b.Flash(context.Background(), img, nil); err != nil {
			t.Fatal(err)
		}
		if !bytes.Equal(m.data, img) || !m.switched {
			t.Fatalf("upgrade %d: data %d bytes, switched %v", upgrade, len(m.data), m.switched)
		}
		if m.seqs[0] != 4 || m.seqs[251] != 255 || m.seqs[252] != 1 {
			t.Fatalf("seq wrap %d %d %d", m.seqs[0], m.seqs[251], m.seqs[252])
		}
		crc := le32(^crc32.ChecksumIEEE(img))
		if !bytes.Equal(m.crc, append(crc, crc...)) {
			t.Fatalf("crc % x", m.crc)
		}
	}
}

func TestBTModuleErrors(t *testing.T) {
	m := &fakeModule{variant: BTModule, model: "X", dfuVer: 3, upgrade: 2}
	b := &BTDFU{Port: &fakePort{handler: m.handle}, Variant: BTModule}
	if err := b.Flash(context.Background(), testImage(32), nil); !errors.Is(err, ErrDFUVersion) {
		t.Fatalf("dfu version 3: %v", err)
	}
	m = &fakeModule{variant: BTModule, model: "X", dfuVer: 1, upgrade: 2, badCRC: true}
	b = &BTDFU{Port: &fakePort{handler: m.handle}, Variant: BTModule}
	if err := b.Flash(context.Background(), testImage(32), nil); !errors.Is(err, ErrRejected) || m.switched {
		t.Fatalf("bad crc: %v switched %v", err, m.switched)
	}
	m = &fakeModule{variant: BTModule, model: "X", dfuVer: 1, upgrade: 2, dropData: 6}
	b = &BTDFU{Port: &fakePort{handler: m.handle}, Variant: BTModule}
	if err := b.Flash(context.Background(), testImage(32), nil); !errors.Is(err, ErrNoReply) {
		t.Fatalf("dropped data: %v", err)
	}
}

func TestBTFrames(t *testing.T) {
	cases := []struct {
		got, want []byte
	}{
		{btFrame(btNoAck, 1, btCmdVersion), []byte{0xAA, 0x55, 3, 0xFC, 1, 0x60, 0x60, 0}},
		{btFrame(btNoAck, 2, btCmdStart, 0), []byte{0xAA, 0x55, 4, 0xFB, 2, 0x62, 0, 0x62, 0}},
		{btFrame(btAck, 3, btCmdSetVersion, 2), []byte{0xAA, 0x56, 4, 0xFB, 3, 0x63, 2, 0x65, 0}},
		{btFrame(btNoAck, 1, btCmdBootloader), []byte{0xAA, 0x55, 3, 0xFC, 1, 0x67, 0x67, 0}},
		{(&BTDFU{UpgradeVersion: 1}).dataFrame(9, []byte{1, 2}), []byte{0xAA, 0x56, 5, 0xFA, 9, 0x64, 0, 9, 1, 2, 0x67, 0}},
		{(&BTDFU{UpgradeVersion: 2}).dataFrame(9, []byte{1, 2}), []byte{0xAA, 0x56, 5, 0xFA, 9, 0x64, 1, 2, 0x67, 0}},
		{(&BTDFU{Variant: BTPassThrough}).dataFrame(9, []byte{1, 2}), []byte{0xAA, 0x56, 7, 0xF8, 9, 0x64, 0, 9, 1, 2, 0x70, 0}},
	}
	for i, c := range cases {
		if !bytes.Equal(c.got, c.want) {
			t.Errorf("case %d: % x, want % x", i, c.got, c.want)
		}
	}
}

func TestBTPassThroughFlash(t *testing.T) {
	img := testImage(16*260 + 3)
	m := &fakeModule{variant: BTPassThrough, model: "CKBT51", upgrade: 2}
	k := newFakeKeyboard()
	k.onSend = func(req []byte) [][]byte {
		var out [][]byte
		for _, r := range m.handle(0, pad(req, 32)) {
			out = append(out, r.data)
		}
		return out
	}
	plan := Plan{Target: TargetModule, Image: &Image{Data: append(img, "CKBT51"...)}, Keyboard: k}
	if err := Flash(context.Background(), plan, nil); err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(m.data, plan.Image.Data) || !m.switched {
		t.Fatalf("data %d bytes switched %v", len(m.data), m.switched)
	}
	if m.seqs[0] != 1 || m.seqs[254] != 255 || m.seqs[255] != 0 {
		t.Fatalf("seq wrap %v", m.seqs[253:257])
	}

	m = &fakeModule{variant: BTPassThrough, model: "OTHER", upgrade: 2}
	plan.Image = &Image{Data: append(testImage(10), "OTHER"...)}
	if err := Flash(context.Background(), plan, nil); !errors.Is(err, ErrUnknownModule) {
		t.Fatalf("unknown module: %v", err)
	}
	m = &fakeModule{variant: BTPassThrough, model: "CKBT51", upgrade: 2}
	plan.Image = &Image{Data: testImage(10)}
	if err := Flash(context.Background(), plan, nil); !errors.Is(err, ErrDiffModel) {
		t.Fatalf("missing model: %v", err)
	}
}

func TestPatchVersion(t *testing.T) {
	v := uint32(1) | 0<<4 | 183<<12 | 14<<27
	p := &fakePort{handler: func(id byte, d []byte) []report {
		if !bytes.Equal(d[:7], []byte{0xAA, 0x56, 3, 0xFC, 1, 0x6E, 0x6E}) {
			t.Fatalf("request % x", d[:7])
		}
		r := make([]byte, 32)
		copy(r, []byte{0xAA, 0x55, 10, 0, 0, 0, 1, 0x6E, 0, 0, 0})
		copy(r[11:], le32(v))
		return []report{{0xB2, r}}
	}}
	b := &BTDFU{Port: p}
	got, err := b.PatchVersion(context.Background())
	if err != nil || got != "1.0.183.14" {
		t.Fatalf("%q %v", got, err)
	}
	if !UseCFU(got, true) || UseCFU("1.0.184.0", true) || UseCFU(got, false) {
		t.Fatal("UseCFU")
	}
}

func TestFlashCFU(t *testing.T) {
	payload := make([]byte, 57*3)
	for i := range payload {
		payload[i] = byte(i)
	}
	z := makeZip(t, map[string][]byte{"fw_offer.bin": {1, 2, 3, 4}, "fw_payload.bin": payload})
	pkg, err := ParseCFUZip(z)
	if err != nil {
		t.Fatal(err)
	}
	p := &fakePort{}
	if err := FlashCFU(context.Background(), p, pkg, nil); err != nil {
		t.Fatal(err)
	}
	if len(p.writes) != 4 || p.writes[0].id != 45 || !bytes.Equal(p.writes[0].data, []byte{1, 2, 3, 4}) {
		t.Fatalf("offer %+v", p.writes[0])
	}
	for i, w := range p.writes[1:] {
		if w.id != 42 || len(w.data) != 60 {
			t.Fatalf("payload %d framing", i)
		}
		flag := []byte{0x80, 0, 0x40}[i]
		head := append([]byte{flag, 52}, le16(i)...)
		head = append(head, le32(uint32(52*i))...)
		if !bytes.Equal(w.data[:8], head) || !bytes.Equal(w.data[8:], payload[57*i+5:57*i+57]) {
			t.Fatalf("payload %d: % x", i, w.data[:8])
		}
	}
}

type fakeMouse struct {
	order    []byte
	data     [2][]byte
	info     []byte
	idx      []int
	complete [][]byte
	image    byte
}

func mouseBinFile(a, b []byte) []byte {
	h := make([]byte, 78)
	copy(h[12:], le32(0x1000))
	copy(h[16:], le32(uint32(len(a))))
	copy(h[20:], le32(0xAABBCCDD))
	h[24], h[25] = 0x02, 0x01
	copy(h[56:], le32(0x2000))
	copy(h[60:], le32(uint32(len(b))))
	copy(h[64:], le32(0x11223344))
	h[68], h[69] = 0x04, 0x03
	copy(h[70:], "VALIDATE")
	return append(append(h, a...), b...)
}

func (m *fakeMouse) handle(id byte, d []byte) []report {
	s := 0
	for _, b := range d[:63] {
		s += int(b)
	}
	if id != 0 || len(d) != 64 || d[63] != byte(0xA1-s&0xFF) {
		panic("bad mouse frame")
	}
	r := make([]byte, 64)
	mcu := d[0] >> 5 & 1
	switch {
	case d[2] == 0x81 && d[0] == 0:
		copy(r[4:], []byte{0x11, 0x00, 0x34, 0x34, 0x23, 0x01})
		copy(r[16:], []byte{0x12, 0x00, 0x34, 0x34, 0x45, 0x00})
	case d[0]&0x1F == 29 && d[2] == 0x8B:
		m.order = append(m.order, mcu)
		m.info = append(m.info, d[4], d[5], d[6], d[8])
		copy(r, d[:4])
		copy(r[5:], "MACAD")
		r[18] = m.image
	case d[0]&0x1F == 29 && d[2] == 0x8D && d[3] == 2:
		copy(r, d[:4])
		if !bytes.Equal(d[4:9], []byte("MACAD")) || !bytes.Equal(d[9:17], []byte("VALIDATE")) {
			r[4] = 1
		}
	case d[0]&0x1F == 29 && d[2] == 0x8D && d[3] == 6:
		copy(r, d[:4])
		copy(r[4:], []byte{1, 2, 3, 4, 5})
	case d[0]&0x1F == 0x1E:
		copy(r, d[:3])
		m.idx = append(m.idx, int(d[1])|int(d[2])<<8)
		m.data[mcu] = append(m.data[mcu], d[4:4+int(d[3]&0x7F)]...)
	case d[2] == 0x89:
		copy(r, d[:4])
		m.complete = append(m.complete, append([]byte{}, d[5:11]...))
	default:
		return nil
	}
	return []report{{0, r}}
}

func TestFlashMouseNordic(t *testing.T) {
	a1, b1 := testImage(200), testImage(130)
	a2, b2 := testImage(61), testImage(300)
	z := makeZip(t, map[string][]byte{"MCU1_rf.bin": mouseBinFile(a1, b1), "mcu2_usb.bin": mouseBinFile(a2, b2)})
	m := &fakeMouse{image: 1}
	p := &fakePort{handler: m.handle}
	plan := Plan{Target: TargetMouse, Image: &Image{Data: z}, Port: p}
	if err := Flash(context.Background(), plan, nil); err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(m.order, []byte{1, 0}) {
		t.Fatalf("order %v", m.order)
	}
	if !bytes.Equal(m.data[1], a2) || !bytes.Equal(m.data[0], a1) {
		t.Fatalf("mcu1 got %d bytes, mcu0 got %d bytes", len(m.data[1]), len(m.data[0]))
	}
	if !bytes.Equal(m.info, []byte{0x12, 0x00, 0x34, 0x34, 0x11, 0x00, 0x34, 0x34}) {
		t.Fatalf("product bytes % x", m.info)
	}
	if m.idx[0] != 0 || m.idx[1] != 1 || m.idx[2] != 0 {
		t.Fatalf("message index %v", m.idx)
	}
	want := []byte{(1 + 2) ^ 5, (2 + 3) ^ 4, (5 + 4) ^ 2, (4 + 5) ^ 1, 0x04, 0x03}
	if !bytes.Equal(m.complete[0], want) {
		t.Fatalf("complete % x, want % x", m.complete[0], want)
	}
	info, err := MouseMCUInfo(context.Background(), &fakePort{handler: m.handle})
	if err != nil || info[0].Version != "1.2.3" || info[0].PID != 0x0011 || info[0].VID != 0x3434 {
		t.Fatalf("info %+v %v", info, err)
	}
}
