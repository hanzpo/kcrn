package firmware

import (
	"context"
	"fmt"
	"regexp"
	"strings"
	"time"
)

const (
	mouseSize    = 64
	mouseChunk   = 59
	mouseHeader  = 78
	mouseRetries = 3
)

var (
	mouseTimeout = time.Second
	mouseGap     = 10 * time.Millisecond
	mouseBetween = time.Second
)

var mouseFileRe = regexp.MustCompile(`(?i)^mcu([12]).+\.bin$`)

type MousePackage struct {
	MCU [2][]byte
}

func ParseMouseZip(data []byte) (*MousePackage, error) {
	files, err := unzip(data)
	if err != nil {
		return nil, err
	}
	pkg := &MousePackage{}
	for _, f := range files {
		if m := mouseFileRe.FindStringSubmatch(f.name); m != nil {
			pkg.MCU[m[1][0]-'1'] = f.data
		}
	}
	if pkg.MCU[0] == nil || pkg.MCU[1] == nil {
		return nil, fmt.Errorf("%w: mouse package needs mcu1 and mcu2 .bin files", ErrBadImage)
	}
	return pkg, nil
}

type MCUInfo struct {
	VID, PID uint16
	Version  string
	raw      [4]byte
}

func mcuInfo(e []byte) MCUInfo {
	return MCUInfo{
		PID:     uint16(e[1])<<8 | uint16(e[0]),
		VID:     uint16(e[3])<<8 | uint16(e[2]),
		Version: strings.Join(strings.Split(fmt.Sprintf("%x%x", e[5], e[4]), ""), "."),
		raw:     [4]byte{e[0], e[1], e[2], e[3]},
	}
}

type mouseImage struct {
	header  []byte
	data    []byte
	version []byte
}

type mouseBin struct {
	images   [2]mouseImage
	validate []byte
}

func parseMouseBin(b []byte) (*mouseBin, error) {
	if len(b) < mouseHeader {
		return nil, fmt.Errorf("%w: mouse image header too short", ErrBadImage)
	}
	s0 := int(getLE32(b[16:20]))
	s1 := int(getLE32(b[60:64]))
	if s0 < 0 || s1 < 0 || mouseHeader+s0+s1 > len(b) {
		return nil, fmt.Errorf("%w: mouse image sizes do not fit the file", ErrBadImage)
	}
	return &mouseBin{
		images: [2]mouseImage{
			{header: b[12:24], data: b[mouseHeader : mouseHeader+s0], version: b[24:26]},
			{header: b[56:68], data: b[mouseHeader+s0 : mouseHeader+s0+s1], version: b[68:70]},
		},
		validate: b[70:78],
	}, nil
}

type mouseDFU struct {
	ctx context.Context
	p   Port
	msg int
}

func mouseSum(b []byte) {
	s := 0
	for _, v := range b[:63] {
		s += int(v)
	}
	b[63] = byte(0xA1 - s&0xFF)
}

func (m *mouseDFU) exchange(op string, pkt []byte, match func([]byte) bool) ([]byte, error) {
	mouseSum(pkt)
	for try := 0; try <= mouseRetries; try++ {
		if err := m.p.Write(0, pkt); err != nil {
			return nil, fmt.Errorf("mouse %s: %w", op, err)
		}
		_, d, err := readUntil(m.ctx, m.p, mouseTimeout, func(_ byte, d []byte) bool { return len(d) >= mouseSize && match(d) })
		if err == nil {
			return d, nil
		}
		if err != ErrNoReply {
			return nil, err
		}
	}
	return nil, fmt.Errorf("mouse %s: %w", op, ErrNoReply)
}

func MouseMCUInfo(ctx context.Context, p Port) ([2]MCUInfo, error) {
	m := &mouseDFU{ctx: ctx, p: p}
	pkt := make([]byte, mouseSize)
	pkt[2] = 0x81
	d, err := m.exchange("info", pkt, func(d []byte) bool { return d[0] == 0 })
	if err != nil {
		return [2]MCUInfo{}, err
	}
	return [2]MCUInfo{mcuInfo(d[4:10]), mcuInfo(d[16:27])}, nil
}

func FlashMouseNordic(ctx context.Context, p Port, pkg *MousePackage, prog Progress) error {
	info, err := MouseMCUInfo(ctx, p)
	if err != nil {
		return err
	}
	m := &mouseDFU{ctx: ctx, p: p}
	for n, mcu := range []int{1, 0} {
		bin, err := parseMouseBin(pkg.MCU[mcu])
		if err != nil {
			return err
		}
		if n > 0 {
			if err := sleep(ctx, mouseBetween); err != nil {
				return err
			}
		}
		if err := m.flashMCU(mcu, info[mcu], bin, prog); err != nil {
			return err
		}
	}
	return nil
}

func (m *mouseDFU) flashMCU(mcu int, info MCUInfo, bin *mouseBin, prog Progress) error {
	cmd := byte(29 | mcu<<5)
	same := func(pkt []byte) func([]byte) bool {
		return func(d []byte) bool { return d[0] == pkt[0] && d[3] == pkt[3] }
	}

	req := make([]byte, mouseSize)
	req[0], req[2], req[3] = cmd, 0x8B, 1
	req[4], req[5], req[6], req[8] = info.raw[0], info.raw[1], info.raw[2], info.raw[3]
	d, err := m.exchange("update request", req, func(d []byte) bool { return d[0] == req[0] || d[3] == req[3] })
	if err != nil {
		return err
	}
	mac := append([]byte{}, d[5:10]...)
	image := d[18]

	val := make([]byte, mouseSize)
	val[0], val[2], val[3] = cmd, 0x8D, 2
	copy(val[4:9], mac)
	copy(val[9:17], bin.validate)
	if d, err = m.exchange("validate", val, same(val)); err != nil {
		return err
	}
	if d[4] != 0 {
		return fmt.Errorf("%w: mouse MCU %d refused the image", ErrRejected, mcu)
	}

	target := 1
	if image == 1 {
		target = 0
	}
	img := bin.images[target]
	up := make([]byte, mouseSize)
	up[0], up[2], up[3] = cmd, 0x8D, 6
	copy(up[4:16], img.header)
	if d, err = m.exchange("upgrade", up, same(up)); err != nil {
		return err
	}
	rng := append([]byte{}, d[4:9]...)

	m.msg = 0
	chunks := (len(img.data) + mouseChunk - 1) / mouseChunk
	for i := range chunks {
		if err := m.ctx.Err(); err != nil {
			return err
		}
		chunk := img.data[i*mouseChunk : min(len(img.data), (i+1)*mouseChunk)]
		pkt := make([]byte, mouseSize)
		pkt[0] = byte(158 | mcu<<5)
		copy(pkt[1:3], le16(m.msg))
		m.msg = (m.msg + 1) % 65536
		pkt[3] = byte(len(chunk))
		if i == chunks-1 {
			pkt[3] |= 0x80
		}
		copy(pkt[4:], chunk)
		if _, err := m.exchange("write", pkt, func(d []byte) bool { return d[0] == pkt[0] && d[1] == pkt[1] && d[2] == pkt[2] }); err != nil {
			return err
		}
		prog.report(StageWrite, i+1, chunks)
		if i+1 < chunks {
			if err := sleep(m.ctx, mouseGap); err != nil {
				return err
			}
		}
	}

	done := make([]byte, mouseSize)
	done[0], done[2], done[3] = cmd, 0x89, 7
	done[5] = (rng[0] + rng[1]) ^ rng[4]
	done[6] = (rng[1] + rng[2]) ^ rng[3]
	done[7] = (rng[4] + rng[3]) ^ rng[1]
	done[8] = (rng[3] + rng[4]) ^ rng[0]
	copy(done[9:11], bin.images[image&1].version)
	if d, err = m.exchange("complete", done, same(done)); err != nil {
		return err
	}
	if d[4] != 0 {
		return fmt.Errorf("%w: mouse MCU %d did not accept the update", ErrRejected, mcu)
	}
	return nil
}
