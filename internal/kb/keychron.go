package kb

import (
	"errors"
	"fmt"
	"strings"
)

const (
	cmdKCVersion    = 0xA0
	cmdKCFirmware   = 0xA1
	cmdKCFeatures   = 0xA2
	cmdKCLayer      = 0xA3
	cmdMisc         = 0xA7
	cmdRGB          = 0xA8
	cmdHE           = 0xA9
	cmdFactory      = 0xAB
	cmdScreen       = 0xAC
	cmdLegacyDbSet  = 0xB0
	cmdLegacyDbGet  = 0xB1
	ErrStatusFailed = statusErr("keyboard rejected the change")
)

type statusErr string

func (e statusErr) Error() string { return string(e) }

type Features struct {
	DefaultLayer       bool
	Bluetooth          bool
	Wireless24G        bool
	MockKey            bool
	UploadDefaultLayer bool
	Debounce           bool
	SnapClick          bool
	KeychronRGB        bool
	Sleep              bool
	PollRate           bool
	PerformanceMode    bool
	BootloaderJump     bool
	Latch              bool
	MacroRepeat        bool
	QuickStart         bool
}

type Info struct {
	KCVersion      int
	InstructionSet int
	Firmware       string
	Features       Features
	DefaultLayer   int
	CurrentLayer   int
}

func (c *Client) KeychronVersion() (version, instructionSet int, err error) {
	r, err := c.do(cmdKCVersion)
	if err != nil {
		return 0, 0, err
	}
	return int(r[1]), int(r[3]), nil
}

func (c *Client) FirmwareVersion() (string, error) {
	r, err := c.do(cmdKCFirmware)
	if err != nil {
		return "", err
	}
	return cString(r[1:]), nil
}

func FirmwareFromRelease(r uint16) string {
	if r>>12 != 0 {
		return fmt.Sprintf("v%x%x.%x.%x", r>>12, r>>8&0xf, r>>4&0xf, r&0xf)
	}
	return fmt.Sprintf("v%x.%x.%x", r>>8&0xf, r>>4&0xf, r&0xf)
}

func ShortFirmware(s string) string {
	if i := strings.IndexByte(s, ' '); i >= 0 {
		s = s[:i]
	}
	return s
}

func (c *Client) Features(kcVersion, instructionSet int) (Features, error) {
	r, err := c.do(cmdKCFeatures)
	if err != nil {
		return Features{}, err
	}
	return ParseFeatures(r, kcVersion, instructionSet), nil
}

func ParseFeatures(r []byte, kcVersion, is int) Features {
	if kcVersion >= 4 {
		le := uint32(r[3]) | uint32(r[4])<<8
		t := uint32(r[6]) | uint32(r[7])<<8 | uint32(r[8])<<16
		bit := func(v uint32, i uint) bool { return v&(1<<i) != 0 }
		return Features{
			DefaultLayer: bit(t, 0), Bluetooth: bit(le, 0), Wireless24G: bit(le, 1),
			UploadDefaultLayer: bit(t, 12), Debounce: bit(t, 6), SnapClick: bit(t, 7), Sleep: bit(t, 8),
			PollRate: bit(t, 9), KeychronRGB: bit(t, 2), PerformanceMode: bit(t, 17), BootloaderJump: bit(t, 16),
			Latch: bit(t, 18), MacroRepeat: bit(t, 20), QuickStart: r[3] != 0,
		}
	}
	var a, b byte
	switch is {
	case 1, 3:
		a, b = r[1], r[2]
	case 2, 4:
		a, b = r[2], r[3]
	}
	bit := func(v byte, i uint) bool { return v&(1<<i) != 0 }
	return Features{
		DefaultLayer: bit(a, 0), Bluetooth: bit(a, 1), Wireless24G: bit(a, 2), MockKey: bit(a, 3),
		UploadDefaultLayer: bit(a, 4), Debounce: bit(a, 5), SnapClick: bit(a, 6), KeychronRGB: bit(a, 7),
		PerformanceMode: bit(b, 0) && is != 2,
		BootloaderJump:  bit(b, 3) && (is == 2 || is == 4),
		QuickStart:      r[3] != 0,
	}
}

func (c *Client) Layers() (def, cur int, err error) {
	r, err := c.do(cmdKCLayer, 0, 255)
	if err != nil {
		return 0, 0, err
	}
	return int(r[1]), int(r[2]), nil
}

func (c *Client) misc(sub byte, args ...byte) ([]byte, error) {
	return c.do(append([]byte{cmdMisc, sub}, args...)...)
}

func (c *Client) miscSet(sub byte, args ...byte) error {
	r, err := c.misc(sub, args...)
	if err != nil {
		return err
	}
	if r[2] != 0 {
		return ErrStatusFailed
	}
	return nil
}

type MiscInfo struct {
	Version  int
	Mask     byte
	Flags    byte
	SingleKR bool
}

const (
	MiscDFUInfo = 1 << iota
	MiscLanguage
	MiscDebounce
	MiscSnapClick
	MiscWirelessLPM
	MiscReportRate
	MiscQuickStart
	MiscNKRO
)

func (c *Client) MiscInfo() (MiscInfo, error) {
	r, err := c.misc(0x01)
	if err != nil {
		return MiscInfo{}, err
	}
	return MiscInfo{Version: int(r[3]) | int(r[4])<<8, Mask: r[5], Flags: r[6], SingleKR: r[6]&0x02 != 0}, nil
}

type DFUInfo struct {
	Chip       string
	Bootloader int
}

func (c *Client) DFUInfo() (DFUInfo, error) {
	r, err := c.misc(0x02, 3)
	if err != nil {
		return DFUInfo{}, err
	}
	var d DFUInfo
	for i := 3; i+1 < len(r); {
		t, n := r[i], int(r[i+1])
		if t == 0 || i+2+n > len(r) {
			break
		}
		v := r[i+2 : i+2+n]
		switch t {
		case 1:
			d.Chip = string(v)
		case 2:
			if n > 0 {
				d.Bootloader = int(v[0])
			}
		}
		i += 2 + n
	}
	return d, nil
}

func (c *Client) Language() (int, error) {
	r, err := c.misc(0x03)
	if err != nil {
		return 0, err
	}
	return int(r[3]), nil
}

func (c *Client) SetLanguage(v int) error { return c.miscSet(0x04, byte(v)) }

type Debounce struct {
	Kind    int
	Type    int
	TimeMS  int
	Press   int
	Release int
	Legacy  bool
	Scan    int
}

const (
	DebounceQMK    = 0
	DebounceTeLink = 1
)

var DebounceTypes = []string{"sym_defer_g", "sym_defer_pr", "sym_defer_pk", "sym_eager_pr", "sym_eager_pk", "asym_eager_defer_pk", "none"}

func (c *Client) Debounce() (Debounce, error) {
	r, err := c.misc(0x05, 255)
	if err != nil {
		return Debounce{}, err
	}
	d := Debounce{Kind: int(r[3])}
	if d.Kind == DebounceTeLink {
		d.Press, d.Release = int(r[4]), int(r[5])
	} else {
		d.Type, d.TimeMS = int(r[4]), int(r[5])
	}
	return d, nil
}

func (c *Client) SetDebounce(d Debounce) error {
	if d.Legacy {
		_, err := c.do(cmdLegacyDbSet, byte(d.Scan), byte(d.Press), byte(d.Release))
		return err
	}
	if d.Kind == DebounceTeLink {
		return c.miscSet(0x06, byte(d.Press), byte(d.Release))
	}
	return c.miscSet(0x06, byte(d.Type), byte(d.TimeMS))
}

func (c *Client) LegacyDebounce() (Debounce, error) {
	r, err := c.do(cmdLegacyDbGet)
	if err != nil {
		return Debounce{}, err
	}
	return Debounce{Legacy: true, Scan: int(r[1]), Press: int(r[2]), Release: int(r[3])}, nil
}

type SnapPair struct {
	Type       int
	Key1, Key2 int
}

var SnapTypes = []string{"Off", "Regular", "Last input", "First key", "Second key", "Neutral"}

func (c *Client) SnapClickCount() (int, error) {
	r, err := c.misc(0x07)
	if err != nil {
		return 0, err
	}
	return int(r[3]), nil
}

func (c *Client) SnapClicks(count int) ([]SnapPair, error) {
	var out []SnapPair
	for start := 0; start < count; start += 9 {
		n := min(9, count-start)
		r, err := c.misc(0x08, byte(start), byte(n))
		if err != nil {
			return nil, err
		}
		for i := 0; i < n; i++ {
			b := r[3+i*3:]
			out = append(out, SnapPair{Type: int(b[0]), Key1: int(b[1]), Key2: int(b[2])})
		}
	}
	return out, nil
}

func (c *Client) SetSnapClicks(start int, pairs []SnapPair) error {
	for off := 0; off < len(pairs); off += 9 {
		n := min(9, len(pairs)-off)
		args := []byte{byte(start + off), byte(n)}
		for _, p := range pairs[off : off+n] {
			args = append(args, byte(p.Type), byte(p.Key1), byte(p.Key2))
		}
		if err := c.miscSet(0x09, args...); err != nil {
			return err
		}
	}
	return c.miscSet(0x0A)
}

type Sleep struct {
	BacklightOff int
	Sleep        int
	HEScanOff    int
	HasHEScan    bool
}

func (c *Client) Sleep() (Sleep, error) {
	r, err := c.misc(0x0B)
	if err != nil {
		return Sleep{}, err
	}
	s := Sleep{BacklightOff: le16(r[3:]), Sleep: le16(r[5:]), HEScanOff: le16(r[7:])}
	s.HasHEScan = s.HEScanOff != 0
	return s, nil
}

func (c *Client) SetSleep(s Sleep) error {
	if s.Sleep < 60 || s.BacklightOff < 5 {
		return fmt.Errorf("sleep must be at least 60 s and backlight off at least 5 s")
	}
	return c.miscSet(0x0C, byte(s.BacklightOff), byte(s.BacklightOff>>8), byte(s.Sleep), byte(s.Sleep>>8),
		byte(s.HEScanOff), byte(s.HEScanOff>>8))
}

type PollRate struct {
	New        bool
	USB        int
	USBMask    byte
	Wireless   int
	WirelessMk byte
}

func PollRateHz(idx int) int { return 8000 >> idx }

func (c *Client) PollRate(miscVersion int) (PollRate, error) {
	r, err := c.misc(0x0D)
	if err != nil {
		return PollRate{}, err
	}
	if miscVersion >= 3 {
		return PollRate{New: true, USBMask: r[5], USB: int(r[6]), WirelessMk: r[10], Wireless: int(r[11])}, nil
	}
	return PollRate{USB: int(r[3]), USBMask: r[4]}, nil
}

func (c *Client) SetPollRate(p PollRate) error {
	if p.New {
		return c.miscSet(0x0E, byte(p.USB), byte(p.Wireless))
	}
	return c.miscSet(0x0E, byte(p.USB))
}

func (c *Client) DIPFunction() (int, error) {
	r, err := c.misc(0x0F)
	if err != nil {
		return 0, err
	}
	return int(r[5]), nil
}

func (c *Client) SetDIPFunction(v int) error { return c.miscSet(0x10, byte(v)) }

type Performance struct {
	Version int
	Mode    int
}

func (c *Client) Performance() (Performance, error) {
	r, err := c.misc(0x11)
	if err != nil {
		return Performance{}, err
	}
	return Performance{Version: int(r[3]), Mode: int(r[4])}, nil
}

func (c *Client) SetPerformance(p Performance) error {
	return c.miscSet(0x12, byte(p.Version), byte(p.Mode))
}

type NKRO struct {
	Supported bool
	Auto      bool
	On        bool
}

func (c *Client) NKRO(kcVersion int) (NKRO, error) {
	r, err := c.misc(0x12)
	if err != nil {
		return NKRO{}, err
	}
	b := r[3]
	if kcVersion >= 4 {
		return NKRO{Supported: b&1 != 0, Auto: b&2 != 0, On: b&4 != 0}, nil
	}
	return NKRO{On: b&1 != 0, Supported: b&2 != 0, Auto: b&4 != 0}, nil
}

func (c *Client) SetNKRO(on bool) error { return c.miscSet(0x13, b2b(on)) }

func (c *Client) ResetKeys(layer int, keys [][2]int) error {
	for off := 0; off < len(keys); off += 13 {
		n := min(13, len(keys)-off)
		args := []byte{byte(1 << layer), byte(n)}
		for _, k := range keys[off : off+n] {
			args = append(args, byte(k[0]), byte(k[1]))
		}
		if _, err := c.misc(0x14, args...); err != nil {
			return err
		}
	}
	return nil
}

const (
	BLIdle = iota
	BLWaiting
	BLHolding
	BLAwaitConfirm
	BLConfirmed
	BLTimeout
	BLExceeded
)

func (c *Client) JumpBootloader() (int, error) {
	r, err := c.misc(0x15)
	if err != nil {
		return 0, err
	}
	return int(r[3]), nil
}

type LatchKey struct {
	Layer, Row, Col int
	Type            int
	Repeat          int
}

const (
	LatchDelete = iota
	LatchKeyT
	LatchTurbo
	LatchMacro
)

func (c *Client) LatchInfo() (count, limit int, err error) {
	r, err := c.misc(0x16)
	if err != nil {
		return 0, 0, err
	}
	return int(r[3]), int(r[4]), nil
}

func (c *Client) Latches(count int) ([]LatchKey, error) {
	var out []LatchKey
	for off := 0; off < count; off += 5 {
		n := min(5, count-off)
		r, err := c.misc(0x17, byte(off), byte(n))
		if err != nil {
			return nil, err
		}
		for i := 0; i < n; i++ {
			b := r[5+i*5:]
			out = append(out, LatchKey{Layer: int(b[0]), Row: int(b[1]), Col: int(b[2]), Type: int(b[3]), Repeat: int(b[4])})
		}
	}
	return out, nil
}

func (c *Client) SetLatch(k LatchKey) error {
	return c.miscSet(0x18, 1, byte(k.Layer), byte(k.Row), byte(k.Col), byte(k.Type), byte(k.Repeat))
}

func (c *Client) MacroRepeats() ([]int, error) {
	r, err := c.misc(0x1B, 0)
	if err != nil {
		return nil, err
	}
	n := int(r[3])
	out := make([]int, 0, n)
	for i := 0; i < n && 5+i < len(r); i++ {
		out = append(out, int(r[5+i]))
	}
	return out, nil
}

func (c *Client) SetMacroRepeat(idx, times int) error {
	_, err := c.misc(0x1C, 1, byte(idx), byte(times))
	return err
}

var ErrBadReply = errors.New("unexpected reply from keyboard")

func le16(b []byte) int { return int(b[0]) | int(b[1])<<8 }

func cString(b []byte) string {
	n := 0
	for n < len(b) && b[n] != 0 {
		n++
	}
	return string(b[:n])
}
