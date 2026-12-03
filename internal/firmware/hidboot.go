package firmware

import (
	"context"
	"fmt"
	"time"
)

var (
	hidStepTimeout = 10 * time.Second
	xjSettle       = 500 * time.Millisecond
)

const (
	xjReport    = 1
	xjSize      = 515
	xjChunk     = 508
	xjNewSize   = 64
	nationsSize = 64
	nationsBody = 128
	nxpSize     = 59
	nxpData     = 56
)

type xj struct {
	ctx context.Context
	p   Port
}

func (x *xj) send(b []byte) error { return x.p.Write(xjReport, pad(b, xjSize)) }

func (x *xj) wait(op string, match func([]byte) bool) error {
	_, _, err := readUntil(x.ctx, x.p, hidStepTimeout, func(_ byte, d []byte) bool { return match(d) })
	if err != nil {
		return fmt.Errorf("XJ %s: %w", op, err)
	}
	return nil
}

func (x *xj) ack() error {
	if err := x.send([]byte{0xA1}); err != nil {
		return err
	}
	return sleep(x.ctx, xjSettle)
}

func (x *xj) step(op string, cmd []byte, match func([]byte) bool, settle bool) error {
	if err := x.send(cmd); err != nil {
		return fmt.Errorf("XJ %s: %w", op, err)
	}
	if err := x.wait(op, match); err != nil {
		return err
	}
	if settle {
		if err := sleep(x.ctx, xjSettle); err != nil {
			return err
		}
	}
	return x.ack()
}

func isA5(d []byte) bool   { return len(d) > 0 && d[0] == 0xA5 }
func isA508(d []byte) bool { return len(d) > 1 && d[0] == 0xA5 && d[1] == 0x08 }

func FlashXJ(ctx context.Context, p Port, data []byte, prog Progress) error {
	x := &xj{ctx, p}
	steps := []struct {
		op     string
		cmd    []byte
		match  func([]byte) bool
		settle bool
	}{
		{"write memory", []byte{0xA5, 0x20, 0, 0x04, 0x03, 0, 0, 0, 0x02, 0, 0, 0x10, 0, 0, 0, 0, 0, 0, 0, 0x02, 0, 0xF9, 0xFC, 0x06, 0, 0, 0, 0, 0x10, 0, 0}, isA508, true},
		{"config memory", []byte{0xA5, 0x0C, 0, 0x03, 0x02, 0x02, 0, 0, 0, 0x01, 0, 0, 0x02, 0, 0}, isA508, false},
		{"erase", []byte{0xA5, 0x0C, 0, 0x01, 0x02, 0, 0, 0x04, 0, 0, 0, 0, 0, 0x01, 0}, isA5, true},
		{"erase 2", []byte{0xA5, 0x0C, 0, 0x07, 0x02, 0, 0, 0x01, 0, 0, 0, 0, 0, 0x01, 0}, isA5, true},
	}
	for i, s := range steps {
		prog.report(StageErase, i, len(steps))
		if err := x.step(s.op, s.cmd, s.match, s.settle); err != nil {
			return err
		}
	}
	prog.report(StageErase, len(steps), len(steps))

	stream := append([]byte{0, 4, 0, 0x80}, le32(uint32(len(data)))...)
	stream = append(stream, 0, 0, 1, 0)
	stream = append(stream, data...)
	chunks := (len(stream) + xjChunk - 1) / xjChunk
	for i := range chunks {
		if err := ctx.Err(); err != nil {
			return err
		}
		chunk := stream[i*xjChunk : min(len(stream), (i+1)*xjChunk)]
		pkt := append([]byte{0xA5}, le16(len(chunk)+4)...)
		if i == 0 {
			pkt = append(pkt, 4, 3, 0, 0)
		} else {
			pkt = append(pkt, 4, 0, 1, 0)
		}
		pkt = append(pkt, chunk...)
		if err := x.send(pkt); err != nil {
			return fmt.Errorf("XJ write: %w", err)
		}
		if err := x.wait("write", func(d []byte) bool { return len(d) > 0 && d[0] == 0xA1 }); err != nil {
			return err
		}
		prog.report(StageWrite, i+1, chunks)
	}
	if err := x.ack(); err != nil {
		return err
	}
	return x.step("reset", []byte{0xA5, 0x80, 0, 0x08, 0x01, 0, 0}, isA5, true)
}

func FlashXJNew(ctx context.Context, p Port, data []byte, prog Progress) error {
	if err := p.Write(0, pad([]byte{0x99, 0x55, 0x80, 0x03}, xjNewSize)); err != nil {
		return fmt.Errorf("XJ_NEW version: %w", err)
	}
	if _, _, err := readUntil(ctx, p, hidStepTimeout, func(_ byte, d []byte) bool { return len(d) > 3 && d[3] == 3 }); err != nil {
		return fmt.Errorf("XJ_NEW version: %w", err)
	}
	check := func(d []byte) (bool, error) {
		if len(d) < 5 {
			return false, nil
		}
		switch {
		case d[3] == 1 && d[4] == 0:
			return false, fmt.Errorf("%w: firmware not recognised", ErrRejected)
		case d[3] == 2 && d[4] == 0:
			return false, fmt.Errorf("%w: transfer error", ErrRejected)
		case d[3] == 2 && d[4] == 3:
			return true, nil
		}
		return false, nil
	}
	chunks := (len(data) + xjNewSize - 1) / xjNewSize
	for i := range chunks {
		if err := ctx.Err(); err != nil {
			return err
		}
		if err := p.Write(0, pad(data[i*xjNewSize:min(len(data), (i+1)*xjNewSize)], xjNewSize)); err != nil {
			return fmt.Errorf("XJ_NEW write: %w", err)
		}
		prog.report(StageWrite, i+1, chunks)
		if _, d, err := p.Read(0); err != nil {
			return err
		} else if d != nil {
			if done, err := check(d); err != nil || done {
				return err
			}
		}
	}
	var result error
	_, _, err := readUntil(ctx, p, hidStepTimeout, func(_ byte, d []byte) bool {
		done, err := check(d)
		result = err
		return done || err != nil
	})
	if result != nil {
		return result
	}
	if err != nil {
		return fmt.Errorf("XJ_NEW finish: %w", err)
	}
	return nil
}

func twosSum(b []byte) byte {
	var s byte
	for _, v := range b {
		s += v
	}
	return -s
}

func FlashNations(ctx context.Context, p Port, data []byte, prog Progress) error {
	blocks := (len(data) + nationsBody - 1) / nationsBody
	seq := byte(0)
	for i := range blocks {
		if err := ctx.Err(); err != nil {
			return err
		}
		body := pad(data[i*nationsBody:min(len(data), (i+1)*nationsBody)], nationsBody)
		frame := append([]byte{1, 1, seq, nationsBody}, body...)
		frame = append(frame, twosSum(frame))
		seq++
		for off := 0; off < len(frame); off += nationsSize {
			if err := p.Write(0, pad(frame[off:min(len(frame), off+nationsSize)], nationsSize)); err != nil {
				return fmt.Errorf("Nations write: %w", err)
			}
		}
		_, d, err := readUntil(ctx, p, hidStepTimeout, func(byte, []byte) bool { return true })
		if err != nil {
			return fmt.Errorf("Nations block %d: %w", i, err)
		}
		if len(d) < 2 || d[0] != 1 || d[1] != 1 {
			return fmt.Errorf("%w: Nations block %d reply % x", ErrRejected, i, d[:min(len(d), 8)])
		}
		prog.report(StageWrite, i+1, blocks)
	}
	end := make([]byte, nationsSize)
	end[0], end[1], end[2] = 1, 1, seq
	end[4] = twosSum(end)
	if err := p.Write(0, end); err != nil {
		return fmt.Errorf("Nations finish: %w", err)
	}
	return nil
}

const (
	nxpCmdReport  = 1
	nxpDataReport = 2
	nxpRespReport = 3

	nxpTagErase       = 2
	nxpTagWrite       = 4
	nxpTagGetProperty = 7
	nxpTagReset       = 11
)

type nxp struct {
	ctx context.Context
	p   Port
}

func (n *nxp) send(id byte, packet []byte) error {
	buf := make([]byte, nxpSize)
	copy(buf[1:3], le16(len(packet)))
	copy(buf[3:], packet)
	return n.p.Write(id, buf)
}

func nxpCommand(tag, flags byte, params ...uint32) []byte {
	b := []byte{tag, flags, 0, byte(len(params))}
	for _, v := range params {
		b = append(b, le32(v)...)
	}
	return b
}

func (n *nxp) response(op string) ([]byte, error) {
	_, d, err := readUntil(n.ctx, n.p, hidStepTimeout, func(id byte, _ []byte) bool { return id == nxpRespReport })
	if err != nil {
		return nil, fmt.Errorf("NXP %s: %w", op, err)
	}
	if len(d) < 3 {
		return nil, fmt.Errorf("NXP %s: response too short", op)
	}
	l := int(d[1]) | int(d[2])<<8
	return d[3:min(len(d), 3+l)], nil
}

func (n *nxp) status(op string) error {
	r, err := n.response(op)
	if err != nil {
		return err
	}
	if len(r) < 8 {
		return fmt.Errorf("NXP %s: response too short", op)
	}
	if s := getLE32(r[4:8]); s != 0 {
		return &StatusError{Op: "NXP " + op, Status: s}
	}
	return nil
}

func FlashNXP(ctx context.Context, p Port, data []byte, prog Progress) error {
	n := &nxp{ctx, p}
	const addr = 0
	prog.report(StageErase, 0, 1)
	if err := n.send(nxpCmdReport, nxpCommand(nxpTagGetProperty, 0, 1, 0)); err != nil {
		return err
	}
	if _, err := n.response("get-property"); err != nil {
		return err
	}
	if err := n.send(nxpCmdReport, nxpCommand(nxpTagErase, 0, addr, uint32(len(data)), 0)); err != nil {
		return err
	}
	if err := n.status("flash-erase-region"); err != nil {
		return err
	}
	prog.report(StageErase, 1, 1)
	if err := n.send(nxpCmdReport, nxpCommand(nxpTagWrite, 1, addr, uint32(len(data)), 0)); err != nil {
		return err
	}
	if err := n.status("write-memory"); err != nil {
		return err
	}
	for off := 0; off < len(data); off += nxpData {
		if err := ctx.Err(); err != nil {
			return err
		}
		end := min(len(data), off+nxpData)
		if err := n.send(nxpDataReport, data[off:end]); err != nil {
			return fmt.Errorf("NXP write: %w", err)
		}
		prog.report(StageWrite, end, len(data))
	}
	if err := n.status("write-memory final"); err != nil {
		return err
	}
	if err := n.send(nxpCmdReport, nxpCommand(nxpTagReset, 0)); err != nil {
		return err
	}
	n.response("reset")
	return nil
}
