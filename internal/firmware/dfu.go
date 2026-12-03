package firmware

import (
	"bytes"
	"context"
	"fmt"
	"regexp"
	"strconv"
	"strings"
	"time"
)

type USBControl interface {
	Control(rType, request uint8, val, idx uint16, data []byte) (int, error)
}

const (
	dfuDetach    = 0
	dfuDnload    = 1
	dfuUpload    = 2
	dfuGetStatus = 3
	dfuClrStatus = 4
	dfuGetState  = 5
	dfuAbort     = 6

	reqOut = 0x21
	reqIn  = 0xA1

	dfuseSetAddress = 0x21
	dfuseErase      = 0x41
)

const (
	stateAppIdle       = 0
	stateAppDetach     = 1
	stateIdle          = 2
	stateDnloadSync    = 3
	stateDnBusy        = 4
	stateDnloadIdle    = 5
	stateManifestSync  = 6
	stateManifest      = 7
	stateManifestReset = 8
	stateUploadIdle    = 9
	stateError         = 10
)

type DFUStatus struct {
	Status byte
	Poll   time.Duration
	State  byte
}

type DFUInfo struct {
	Attributes   byte
	DetachTime   uint16
	TransferSize uint16
	Version      uint16
	Protocol     byte
}

func (i DFUInfo) CanDownload() bool           { return i.Attributes&1 != 0 }
func (i DFUInfo) CanUpload() bool             { return i.Attributes&2 != 0 }
func (i DFUInfo) ManifestationTolerant() bool { return i.Attributes&4 != 0 }
func (i DFUInfo) DfuSe() bool                 { return i.Version == 0x011A && i.Protocol == 2 }

type Segment struct {
	Start, End uint32
	SectorSize uint32
	Readable   bool
	Erasable   bool
	Writable   bool
}

type MemoryMap struct {
	Name     string
	Segments []Segment
}

var (
	memBlockRe  = regexp.MustCompile(`/\s*(0x[0-9a-fA-F]{1,8})\s*/((?:\s*[0-9]+\s*\*\s*[0-9]+\s?[ BKM]\s*[a-g]\s*,?\s*)+)`)
	memSectorRe = regexp.MustCompile(`([0-9]+)\s*\*\s*([0-9]+)\s?([ BKM])\s*([a-g])\s*,?\s*`)
)

func ParseMemoryMap(desc string) (*MemoryMap, error) {
	i := strings.Index(desc, "/")
	if !strings.HasPrefix(desc, "@") || i < 0 {
		return nil, fmt.Errorf("not a DfuSe memory descriptor: %q", desc)
	}
	m := &MemoryMap{Name: strings.TrimSpace(desc[1:i])}
	for _, blk := range memBlockRe.FindAllStringSubmatch(desc[i:], -1) {
		start, _ := strconv.ParseUint(blk[1][2:], 16, 32)
		addr := uint32(start)
		for _, s := range memSectorRe.FindAllStringSubmatch(blk[2], -1) {
			count, _ := strconv.Atoi(s[1])
			size, _ := strconv.Atoi(s[2])
			switch s[3] {
			case "K":
				size *= 1024
			case "M":
				size *= 1024 * 1024
			}
			props := s[4][0] - 'a' + 1
			seg := Segment{
				Start: addr, SectorSize: uint32(size), End: addr + uint32(size*count),
				Readable: props&1 != 0, Erasable: props&2 != 0, Writable: props&4 != 0,
			}
			m.Segments = append(m.Segments, seg)
			addr = seg.End
		}
	}
	if len(m.Segments) == 0 {
		return nil, fmt.Errorf("no segments in memory descriptor: %q", desc)
	}
	return m, nil
}

func (m *MemoryMap) segment(addr uint32) *Segment {
	for i := range m.Segments {
		if addr >= m.Segments[i].Start && addr < m.Segments[i].End {
			return &m.Segments[i]
		}
	}
	return nil
}

type DFUTarget struct {
	Dev       USBControl
	Interface uint16
	Alt       uint8
	AltName   string
}

type DFUOptions struct {
	Address   uint32
	MassErase bool
	Verify    bool
}

type dfu struct {
	t    DFUTarget
	ctx  context.Context
	info DFUInfo
}

func ReadDFUInfo(dev USBControl, intf uint16, alt uint8) (DFUInfo, error) {
	head := make([]byte, 9)
	if _, err := dev.Control(0x80, 6, 0x0200, 0, head); err != nil {
		return DFUInfo{}, fmt.Errorf("read configuration descriptor: %w", err)
	}
	total := int(head[2]) | int(head[3])<<8
	desc := make([]byte, total)
	n, err := dev.Control(0x80, 6, 0x0200, 0, desc)
	if err != nil {
		return DFUInfo{}, fmt.Errorf("read configuration descriptor: %w", err)
	}
	desc = desc[:n]
	var info DFUInfo
	found := false
	inTarget := false
	for i := 0; i+2 <= len(desc); {
		l := int(desc[i])
		if l < 2 || i+l > len(desc) {
			break
		}
		d := desc[i : i+l]
		switch d[1] {
		case 4:
			if l >= 9 {
				inTarget = uint16(d[2]) == intf && d[3] == alt
				if inTarget {
					info.Protocol = d[7]
				}
			}
		case 0x21:
			if l >= 9 && (!found || inTarget) {
				info.Attributes = d[2]
				info.DetachTime = uint16(d[3]) | uint16(d[4])<<8
				info.TransferSize = uint16(d[5]) | uint16(d[6])<<8
				info.Version = uint16(d[7]) | uint16(d[8])<<8
				found = true
			}
		}
		i += l
	}
	if !found {
		return DFUInfo{}, fmt.Errorf("%w: no DFU functional descriptor", ErrNoDevice)
	}
	return info, nil
}

func (d *dfu) status() (DFUStatus, error) {
	buf := make([]byte, 6)
	n, err := d.t.Dev.Control(reqIn, dfuGetStatus, 0, d.t.Interface, buf)
	if err != nil {
		return DFUStatus{}, fmt.Errorf("DFU get status: %w", err)
	}
	if n < 6 {
		return DFUStatus{}, fmt.Errorf("DFU get status: short reply (%d bytes)", n)
	}
	poll := int(buf[1]) | int(buf[2])<<8 | int(buf[3])<<16
	return DFUStatus{Status: buf[0], Poll: time.Duration(poll) * time.Millisecond, State: buf[4]}, nil
}

func (d *dfu) clearStatus() error {
	_, err := d.t.Dev.Control(reqOut, dfuClrStatus, 0, d.t.Interface, nil)
	return err
}

func (d *dfu) abort() error {
	_, err := d.t.Dev.Control(reqOut, dfuAbort, 0, d.t.Interface, nil)
	return err
}

func (d *dfu) download(block uint16, data []byte) error {
	_, err := d.t.Dev.Control(reqOut, dfuDnload, block, d.t.Interface, data)
	if err != nil {
		return fmt.Errorf("DFU download block %d: %w", block, err)
	}
	return nil
}

func (d *dfu) pollUntil(done func(state byte) bool) (DFUStatus, error) {
	st, err := d.status()
	for err == nil && !done(st.State) && st.State != stateError {
		if err := sleep(d.ctx, st.Poll); err != nil {
			return st, err
		}
		st, err = d.status()
	}
	return st, err
}

func (d *dfu) checked(st DFUStatus, err error, op string) error {
	if err != nil {
		return err
	}
	if st.Status != 0 || st.State == stateError {
		return &StatusError{Op: op, Status: uint32(st.Status)}
	}
	return nil
}

func (d *dfu) command(payload []byte, op string) error {
	if err := d.download(0, payload); err != nil {
		return err
	}
	st, err := d.pollUntil(func(s byte) bool { return s != stateDnBusy })
	return d.checked(st, err, op)
}

func (d *dfu) setAddress(addr uint32) error {
	return d.command(append([]byte{dfuseSetAddress}, le32(addr)...), "DfuSe set address")
}

func (d *dfu) prepare() error {
	st, err := d.status()
	if err != nil {
		return err
	}
	if st.State == stateError {
		if err := d.clearStatus(); err != nil {
			return err
		}
		if st, err = d.status(); err != nil {
			return err
		}
	}
	if st.State != stateIdle {
		if err := d.abort(); err != nil {
			return err
		}
	}
	return nil
}

func FlashDFU(ctx context.Context, t DFUTarget, data []byte, opt DFUOptions, prog Progress) error {
	info, err := ReadDFUInfo(t.Dev, t.Interface, t.Alt)
	if err != nil {
		return err
	}
	d := &dfu{t: t, ctx: ctx, info: info}
	if info.TransferSize == 0 {
		return fmt.Errorf("%w: DFU transfer size is 0", ErrNoDevice)
	}
	if err := d.prepare(); err != nil {
		return err
	}
	if info.DfuSe() {
		return d.flashDfuSe(data, opt, prog)
	}
	return d.flashPlain(data, prog)
}

func (d *dfu) flashDfuSe(data []byte, opt DFUOptions, prog Progress) error {
	mm, err := ParseMemoryMap(d.t.AltName)
	if err != nil {
		return err
	}
	start := opt.Address
	if start == 0 {
		start = mm.Segments[0].Start
	}
	if mm.segment(start) == nil {
		return fmt.Errorf("%w: address 0x%08x is outside the memory map", ErrBadImage, start)
	}
	if err := d.erase(mm, start, uint32(len(data)), opt.MassErase, prog); err != nil {
		return err
	}
	xfer := int(d.info.TransferSize)
	for sent := 0; sent < len(data); {
		if err := d.ctx.Err(); err != nil {
			return err
		}
		n := min(xfer, len(data)-sent)
		if err := d.setAddress(start + uint32(sent)); err != nil {
			return err
		}
		if err := d.download(2, data[sent:sent+n]); err != nil {
			return err
		}
		st, err := d.pollUntil(func(s byte) bool { return s == stateDnloadIdle })
		if err := d.checked(st, err, "DfuSe write"); err != nil {
			return err
		}
		sent += n
		prog.report(StageWrite, sent, len(data))
	}
	if opt.Verify && d.info.CanUpload() {
		if err := d.verify(start, data, prog); err != nil {
			return err
		}
	}
	if err := d.setAddress(start); err != nil {
		return err
	}
	if err := d.download(0, nil); err != nil {
		return err
	}
	d.pollUntil(func(s byte) bool { return s == stateManifest })
	return nil
}

func (d *dfu) erase(mm *MemoryMap, start, length uint32, mass bool, prog Progress) error {
	if mass {
		prog.report(StageErase, 0, 1)
		if err := d.command([]byte{dfuseErase}, "DfuSe mass erase"); err != nil {
			return err
		}
		prog.report(StageErase, 1, 1)
		return nil
	}
	seg := mm.segment(start)
	addr := seg.Start + (start-seg.Start)/seg.SectorSize*seg.SectorSize
	last := start + length - 1
	endSeg := mm.segment(last)
	if endSeg == nil {
		return fmt.Errorf("%w: image does not fit in flash", ErrBadImage)
	}
	end := endSeg.Start + ((last-endSeg.Start)/endSeg.SectorSize+1)*endSeg.SectorSize
	total := int(end - addr)
	done := 0
	for addr < end {
		if err := d.ctx.Err(); err != nil {
			return err
		}
		if seg.End <= addr {
			if seg = mm.segment(addr); seg == nil {
				return fmt.Errorf("%w: gap in memory map at 0x%08x", ErrBadImage, addr)
			}
		}
		if !seg.Erasable {
			done = min(done+int(seg.End-addr), total)
			addr = seg.End
			prog.report(StageErase, done, total)
			continue
		}
		sector := seg.Start + (addr-seg.Start)/seg.SectorSize*seg.SectorSize
		if err := d.command(append([]byte{dfuseErase}, le32(sector)...), "DfuSe erase"); err != nil {
			return err
		}
		addr = sector + seg.SectorSize
		done = min(done+int(seg.SectorSize), total)
		prog.report(StageErase, done, total)
	}
	return nil
}

func (d *dfu) verify(start uint32, data []byte, prog Progress) error {
	if err := d.setAddress(start); err != nil {
		return err
	}
	if err := d.abort(); err != nil {
		return err
	}
	xfer := int(d.info.TransferSize)
	got := make([]byte, 0, len(data))
	for block := uint16(2); len(got) < len(data); block++ {
		if err := d.ctx.Err(); err != nil {
			return err
		}
		buf := make([]byte, min(xfer, len(data)-len(got)))
		n, err := d.t.Dev.Control(reqIn, dfuUpload, block, d.t.Interface, buf)
		if err != nil {
			return fmt.Errorf("DFU upload block %d: %w", block, err)
		}
		if n == 0 {
			break
		}
		got = append(got, buf[:n]...)
		prog.report(StageVerify, len(got), len(data))
	}
	if err := d.abort(); err != nil {
		return err
	}
	if !bytes.Equal(got, data) {
		return fmt.Errorf("%w: read-back does not match", ErrRejected)
	}
	return nil
}

func (d *dfu) flashPlain(data []byte, prog Progress) error {
	xfer := int(d.info.TransferSize)
	block := uint16(0)
	for sent := 0; sent < len(data); block++ {
		if err := d.ctx.Err(); err != nil {
			return err
		}
		n := min(xfer, len(data)-sent)
		if err := d.download(block, data[sent:sent+n]); err != nil {
			return err
		}
		st, err := d.pollUntil(func(s byte) bool { return s == stateDnloadIdle })
		if err := d.checked(st, err, "DFU write"); err != nil {
			return err
		}
		sent += n
		prog.report(StageWrite, sent, len(data))
	}
	if err := d.download(block, nil); err != nil {
		return err
	}
	if d.info.ManifestationTolerant() {
		st, err := d.pollUntil(func(s byte) bool { return s == stateIdle || s == stateManifestReset })
		return d.checked(st, err, "DFU manifest")
	}
	d.status()
	return nil
}
