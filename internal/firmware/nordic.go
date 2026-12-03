package firmware

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"strings"
	"time"
)

type NordicPackage struct {
	Init []byte
	App  []byte
}

func ParseNordicZip(data []byte) (*NordicPackage, error) {
	files, err := unzip(data)
	if err != nil {
		return nil, err
	}
	pkg := &NordicPackage{}
	hasApp := false
	for _, f := range files {
		switch {
		case strings.Index(f.name, "dat") > 0:
			pkg.Init = f.data
		case strings.Index(f.name, "bin") > 0:
			pkg.App = f.data
		default:
			var m struct {
				Manifest struct {
					Application json.RawMessage `json:"application"`
				} `json:"manifest"`
			}
			if json.Unmarshal(f.data, &m) == nil && len(m.Manifest.Application) > 0 && string(m.Manifest.Application) != "null" {
				hasApp = true
			}
		}
	}
	if !hasApp {
		return nil, fmt.Errorf("%w: Nordic package has no application", ErrBadImage)
	}
	if pkg.Init == nil || pkg.App == nil {
		return nil, fmt.Errorf("%w: Nordic package needs a .dat and a .bin", ErrBadImage)
	}
	return pkg, nil
}

const (
	nordicStart    = 3
	nordicInit     = 1
	nordicData     = 4
	nordicValidate = 5
	nordicModeApp  = 4
	nordicChunk    = 512
)

var nordicGap = 200 * time.Millisecond

func crc16CCITT(b []byte) uint16 {
	crc := uint16(0xFFFF)
	for _, v := range b {
		crc = crc>>8 | crc<<8
		crc ^= uint16(v)
		crc ^= (crc & 0xFF) >> 4
		crc ^= crc << 12
		crc ^= (crc & 0xFF) << 5
	}
	return crc
}

func slipHeader(seq, dip, rp, pktType byte, n int) []byte {
	h := []byte{
		seq | (seq+1)%8<<3 | dip<<6 | rp<<7,
		pktType | byte(n&0xF)<<4,
		byte((n & 0xFF0) >> 4),
	}
	return append(h, -(h[0] + h[1] + h[2]))
}

func slipEscape(b []byte) []byte {
	out := make([]byte, 0, len(b)+8)
	for _, v := range b {
		switch v {
		case 0xC0:
			out = append(out, 0xDB, 0xDC)
		case 0xDB:
			out = append(out, 0xDB, 0xDD)
		default:
			out = append(out, v)
		}
	}
	return out
}

type nordic struct {
	w   io.Writer
	seq byte
}

func (n *nordic) packet(payload []byte) error {
	n.seq = (n.seq + 1) % 8
	frame := append(slipHeader(n.seq, 1, 1, 14, len(payload)), payload...)
	crc := crc16CCITT(frame)
	frame = append(frame, byte(crc), byte(crc>>8))
	out := append([]byte{0xC0}, slipEscape(frame)...)
	out = append(out, 0xC0)
	_, err := n.w.Write(out)
	return err
}

func FlashNordicSerial(ctx context.Context, w io.Writer, pkg *NordicPackage, prog Progress) error {
	n := &nordic{w: w}
	start := append(le32(nordicStart), le32(nordicModeApp)...)
	start = append(start, le32(0)...)
	start = append(start, le32(0)...)
	start = append(start, le32(uint32(len(pkg.App)))...)
	if err := n.packet(start); err != nil {
		return fmt.Errorf("Nordic start: %w", err)
	}
	init := append(le32(nordicInit), pkg.Init...)
	if err := n.packet(append(init, 0, 0)); err != nil {
		return fmt.Errorf("Nordic init packet: %w", err)
	}
	chunks := (len(pkg.App) + nordicChunk - 1) / nordicChunk
	for i := range chunks {
		if err := ctx.Err(); err != nil {
			return err
		}
		chunk := pkg.App[i*nordicChunk : min(len(pkg.App), (i+1)*nordicChunk)]
		if err := n.packet(append(le32(nordicData), chunk...)); err != nil {
			return fmt.Errorf("Nordic data: %w", err)
		}
		prog.report(StageWrite, i+1, chunks)
		if i+1 < chunks {
			if err := sleep(ctx, nordicGap); err != nil {
				return err
			}
		}
	}
	prog.report(StageVerify, 0, 1)
	if err := n.packet(le32(nordicValidate)); err != nil {
		return fmt.Errorf("Nordic validate: %w", err)
	}
	prog.report(StageVerify, 1, 1)
	return nil
}
