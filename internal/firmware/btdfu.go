package firmware

import (
	"bytes"
	"context"
	"fmt"
	"hash/crc32"
	"time"
)

type BTVariant int

const (
	BTModule BTVariant = iota
	BTPassThrough
)

const (
	btHeader   = 0xAA
	btNoAck    = 0x55
	btAck      = 0x56
	btReply    = 0x57
	btReportID = 0xB2
	btSize     = 32
	btChunk    = 16

	btCmdVersion    = 0x60
	btCmdDFUVersion = 0x61
	btCmdStart      = 0x62
	btCmdSetVersion = 0x63
	btCmdData       = 0x64
	btCmdVerify     = 0x65
	btCmdSwitch     = 0x66
	btCmdBootloader = 0x67
	btCmdPatch      = 0x6E

	ptPrefix = 0x03
)

var (
	btTimeout     = 1500 * time.Millisecond
	btDataTimeout = 200 * time.Millisecond
)

const btDataRetries = 5

var KnownModules = map[string]uint32{
	"CKBT51":  4288282520,
	"KCH_KB1": 4288282521,
	"KCH_KB2": 4288282519,
}

type ModuleInfo struct {
	Model    []byte
	Name     string
	Firmware string
	Hardware string
}

type BTDFU struct {
	Port    Port
	Variant BTVariant

	DFUVersion     byte
	UpgradeVersion byte
}

func ascii(b []byte) string {
	var out []byte
	for _, c := range b {
		if c != 0 {
			out = append(out, c)
		}
	}
	return string(out)
}

func btFrame(flag byte, seq byte, cmd byte, params ...byte) []byte {
	payload := append([]byte{cmd}, params...)
	sum := 0
	for _, v := range payload {
		sum += int(v)
	}
	payload = append(payload, le16(sum)...)
	n := byte(len(payload))
	return append([]byte{btHeader, flag, n, ^n, seq}, payload...)
}

func (b *BTDFU) write(pkt []byte) error {
	if b.Variant == BTModule {
		return b.Port.Write(btReportID, pad(pkt, btSize))
	}
	return b.Port.Write(0, pad(pkt, btSize))
}

func (b *BTDFU) strip(d []byte) []byte {
	if b.Variant == BTPassThrough {
		if len(d) == 0 || d[0] != ptPrefix {
			return nil
		}
		return d[1:]
	}
	return d
}

func (b *BTDFU) first(req []byte) func([]byte) bool {
	if b.Variant == BTModule {
		return func(d []byte) bool {
			return len(d) >= 9 && d[0] == btHeader && d[1] == btNoAck && d[6] == req[4] && d[7] == req[5]
		}
	}
	return func(d []byte) bool { return len(d) >= 2 && d[0] == btHeader }
}

func (b *BTDFU) request(ctx context.Context, req []byte, timeout time.Duration, retries int, multi bool) ([]byte, error) {
	match := b.first(req)
	var lastErr error
	for try := 0; try <= retries; try++ {
		if err := b.write(req); err != nil {
			return nil, err
		}
		_, d, err := readUntil(ctx, b.Port, timeout, func(_ byte, d []byte) bool {
			d = b.strip(d)
			return d != nil && match(d)
		})
		if err != nil {
			lastErr = err
			if err == ErrNoReply {
				continue
			}
			return nil, err
		}
		d = b.strip(d)
		if b.Variant == BTModule && d[8] == 0xFF {
			return nil, fmt.Errorf("%w: module answered 0x%02x with an error", ErrRejected, req[5])
		}
		if !multi {
			return d, nil
		}
		total := int(d[2]) + 5
		out := append([]byte{}, d[:min(len(d), total)]...)
		for len(out) < total {
			_, c, err := readUntil(ctx, b.Port, timeout, func(_ byte, c []byte) bool {
				c = b.strip(c)
				if c == nil || len(c) == 0 {
					return false
				}
				if b.Variant == BTModule {
					return !(len(c) > 1 && c[0] == btHeader && c[1] == btNoAck) && c[0] != 0xE2 && c[0] != 0xBC
				}
				return true
			})
			if err != nil {
				return nil, err
			}
			c = b.strip(c)
			out = append(out, c[:min(len(c), total-len(out))]...)
		}
		return out, nil
	}
	return nil, fmt.Errorf("module command 0x%02x: %w", req[5], lastErr)
}

func (b *BTDFU) Version(ctx context.Context) (ModuleInfo, error) {
	d, err := b.request(ctx, btFrame(btNoAck, 1, btCmdVersion), btTimeout, 0, true)
	if err != nil {
		return ModuleInfo{}, err
	}
	if len(d) < 41 {
		return ModuleInfo{}, fmt.Errorf("%w: short version reply", ErrNoReply)
	}
	fwEnd := 31
	if b.Variant == BTPassThrough {
		fwEnd = 30
	}
	model := []byte(ascii(d[9:19]))
	return ModuleInfo{Model: model, Name: string(model), Firmware: ascii(d[21:fwEnd]), Hardware: ascii(d[31:41])}, nil
}

func (b *BTDFU) ReadDFUVersion(ctx context.Context) (byte, error) {
	d, err := b.request(ctx, btFrame(btNoAck, 2, btCmdDFUVersion), btTimeout, 0, false)
	if err != nil {
		return 0, err
	}
	if b.Variant == BTPassThrough {
		if len(d) < 10 {
			return 0, ErrDFUVersion
		}
		b.DFUVersion, b.UpgradeVersion = d[9], d[9]
		return d[9], nil
	}
	if len(d) < 11 || (d[9] != 1 && d[9] != 2) {
		return 0, ErrDFUVersion
	}
	b.DFUVersion, b.UpgradeVersion = d[9], d[10]
	return d[9], nil
}

func (b *BTDFU) PatchVersion(ctx context.Context) (string, error) {
	req := []byte{btHeader, btAck, 3, 0xFC, 1, btCmdPatch, btCmdPatch}
	if err := b.write(req); err != nil {
		return "", err
	}
	_, d, err := readUntil(ctx, b.Port, btTimeout, func(_ byte, d []byte) bool {
		return len(d) >= 15 && d[0] == btHeader && d[1] == btNoAck && d[7] == btCmdPatch
	})
	if err != nil {
		return "", fmt.Errorf("patch version: %w", err)
	}
	v := getLE32(d[11:15])
	return fmt.Sprintf("%d.%d.%d.%d", v&0xF, v>>4&0xFF, v>>12&0x7FFF, v>>27), nil
}

func UseCFU(patchVersion string, hasPatch bool) bool {
	return hasPatch && patchVersion <= "1.0.183.14"
}

func (b *BTDFU) SwitchToBootloader() error {
	return b.write(btFrame(btNoAck, 1, btCmdBootloader))
}

func btCRC(data []byte) uint32 {
	c := ^crc32.ChecksumIEEE(data)
	if c == 0xFFFFFFFF {
		return 0
	}
	return c
}

func (b *BTDFU) dataFrame(seq byte, chunk []byte) []byte {
	if b.Variant == BTPassThrough {
		f := btFrame(btAck, seq, btCmdData, append([]byte{0, seq}, chunk...)...)
		return f
	}
	f := btFrame(btAck, seq, btCmdData, chunk...)
	if b.UpgradeVersion == 1 {
		f = append(f[:6], append([]byte{0, seq}, f[6:]...)...)
	}
	return f
}

func (b *BTDFU) Flash(ctx context.Context, data []byte, prog Progress) error {
	if len(data) == 0 {
		return ErrBadImage
	}
	if _, err := b.ReadDFUVersion(ctx); err != nil {
		return err
	}
	if _, err := b.request(ctx, btFrame(btNoAck, 2, btCmdStart, 0), btTimeout, 0, false); err != nil {
		return fmt.Errorf("module start: %w", err)
	}
	if _, err := b.request(ctx, btFrame(btAck, 3, btCmdSetVersion, b.UpgradeVersion), btTimeout, 0, false); err != nil {
		return fmt.Errorf("module set version: %w", err)
	}
	seq := 4
	if b.Variant == BTPassThrough {
		seq = 1
	}
	chunks := (len(data) + btChunk - 1) / btChunk
	for i := range chunks {
		if err := ctx.Err(); err != nil {
			return err
		}
		pkt := b.dataFrame(byte(seq), data[i*btChunk:min(len(data), (i+1)*btChunk)])
		var err error
		if b.Variant == BTModule {
			_, err = b.request(ctx, pkt, btDataTimeout, btDataRetries, false)
		} else {
			err = b.write(pkt)
			if err == nil {
				_, _, err = readUntil(ctx, b.Port, btTimeout, func(_ byte, d []byte) bool {
					return len(d) > 2 && d[0] == ptPrefix && d[1] == btHeader && d[2] == btReply
				})
			}
		}
		if err != nil {
			return fmt.Errorf("module write chunk %d: %w", i, err)
		}
		prog.report(StageWrite, i+1, chunks)
		seq++
		if seq > 255 {
			if b.Variant == BTPassThrough {
				seq = 0
			} else {
				seq = 1
			}
		}
	}
	prog.report(StageVerify, 0, 1)
	if err := b.verify(ctx, data); err != nil {
		return err
	}
	prog.report(StageVerify, 1, 1)
	return b.write(btFrame(btNoAck, 1, btCmdSwitch))
}

func (b *BTDFU) verify(ctx context.Context, data []byte) error {
	crc := le32(btCRC(data))
	req := btFrame(btNoAck, 1, btCmdVerify, append(crc, crc...)...)
	if b.Variant == BTModule {
		d, err := b.request(ctx, req, btTimeout, 0, false)
		if err != nil {
			return fmt.Errorf("module CRC32: %w", err)
		}
		if len(d) < 10 || d[9] > 0 {
			return fmt.Errorf("%w: module CRC32 check failed", ErrRejected)
		}
		return nil
	}
	if err := b.write(req); err != nil {
		return err
	}
	_, d, err := readUntil(ctx, b.Port, btTimeout, func(_ byte, d []byte) bool { return len(d) > 0 && d[0] == ptPrefix })
	if err != nil {
		return fmt.Errorf("module CRC32: %w", err)
	}
	if i := bytes.Index(d, []byte{btHeader, btReply, 0x04, 0xFB}); i >= 0 && i+10 <= len(d) && d[i+5] == 0xA3 && d[i+7] == btCmdVerify {
		if d[i+8] != 0 || d[i+9] != 0 {
			return fmt.Errorf("%w: module CRC32 check failed", ErrRejected)
		}
	}
	return nil
}
