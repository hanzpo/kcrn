package mouse

import (
	"fmt"
	"strings"

	"github.com/hanzpo/kcrn/internal/hidio"
)

const (
	tbMisc   byte = 0xA7
	tbFW     byte = 0xA1
	tbLayer  byte = 0xA3
	tbChipID byte = 0xAB
)

const (
	TBGetOri             = 32
	TBGetDPI             = 33
	TBSetDPI             = 34
	TBSetDPIValue        = 35
	TBGetDPIValue        = 36
	TBSetTapHolds        = 37
	TBGetTapHolds        = 38
	TBSetCombos          = 39
	TBGetCombos          = 40
	TBSetGesture         = 41
	TBGetGesture         = 42
	TBSetLayer           = 45
	TBDelCombos          = 46
	TBDelTapHolds        = 47
	TBBatReport          = 48
	TBGetBat             = 49
	TBSetForceGestScroll = 50
	TBGetForceGestScroll = 51
	TBSetOri             = 52
	TBDefaultLayer       = 53
	TBGetCustomDPI       = 54
	TBSetCustomDPI       = 55
	TBGetLayerOri        = 56
	TBSetLayerOri        = 57
	TBGetScrollDPI       = 58
	TBSetScrollDPI       = 59
	TBGetDPICounts       = 60
	TBSetDPICounts       = 61
	TBGetLayerDPIValue   = 62
	TBSetLayerDPIValue   = 63
	TBGetLayerDPI        = 64
	TBSetLayerDPI        = 65
	TBGetAngle           = 66
	TBSetAngle           = 67
	TBGetLayerAngle      = 68
	TBSetLayerAngle      = 69
	TBResetLayerDPI      = 70
	TBResetLayerAngle    = 71
	TBGetLayerDPICounts  = 72
	TBSetLayerDPICounts  = 73
	tbGetPoll            = 0x0D
	tbSetPoll            = 0x0E
	tbGetSleep           = 0x0B
	tbSetSleep           = 0x0C
)

type Trackball struct {
	link *Link
}

func OpenTrackball(t hidio.Transport) *Trackball {
	return &Trackball{link: newLink(t, linkMode{})}
}

func (t *Trackball) Close() error { return t.link.Close() }

func (t *Trackball) Events() <-chan []byte { return t.link.events }

func (t *Trackball) Raw(b ...byte) ([]byte, error) {
	return t.link.do(0, pad(b, 32), func(r []byte) bool {
		if b[0] == tbMisc {
			return r[0] == tbMisc && r[1] == b[1]
		}
		return r[0] == b[0]
	})
}

func (t *Trackball) misc(sub byte, args ...byte) ([]byte, error) {
	return t.Raw(append([]byte{tbMisc, sub}, args...)...)
}

func (t *Trackball) Firmware() (string, error) {
	r, err := t.Raw(tbFW)
	if err != nil {
		return "", err
	}
	return strings.TrimRight(string(r[1:]), "\x00"), nil
}

func (t *Trackball) ChipID() ([]byte, error) {
	b := make([]byte, 31)
	b[0], b[1], b[30] = tbChipID, 9, 9
	r, err := t.Raw(b...)
	if err != nil {
		return nil, err
	}
	return append([]byte(nil), r[3:14]...), nil
}

func (t *Trackball) CurrentLayer() (int, error) {
	r, err := t.Raw(tbLayer)
	if err != nil {
		return 0, err
	}
	return int(r[1]), nil
}

type TBLive struct {
	Layer       int
	Orientation int
	DPI         int
}

func ParseTBLive(r []byte) (TBLive, bool) {
	if len(r) < 4 || r[0] != tbLayer {
		return TBLive{}, false
	}
	return TBLive{Layer: int(r[1]), Orientation: int(r[2]) * 45, DPI: int(r[3])}, true
}

func (t *Trackball) Orientation() (int, error) {
	r, err := t.misc(TBGetOri)
	if err != nil {
		return 0, err
	}
	return int(r[2]) * 45, nil
}

func (t *Trackball) SetOrientation(deg int) error {
	_, err := t.misc(TBSetOri, byte(deg/45))
	return err
}

func (t *Trackball) LayerOrientation(layer int) (int, error) {
	r, err := t.misc(TBGetLayerOri, byte(layer))
	if err != nil {
		return 0, err
	}
	return int(r[2]) * 45, nil
}

func (t *Trackball) SetLayerOrientation(layer, deg int) error {
	_, err := t.misc(TBSetLayerOri, byte(layer), byte(deg/45))
	return err
}

func (t *Trackball) DPILevel() (int, error) {
	r, err := t.misc(TBGetDPI)
	if err != nil {
		return 0, err
	}
	return int(r[2]), nil
}

func (t *Trackball) SetDPILevel(l int) error {
	_, err := t.misc(TBSetDPI, byte(l))
	return err
}

func (t *Trackball) DPIValue(idx int) (int, error) {
	r, err := t.misc(TBGetDPIValue, byte(idx))
	if err != nil {
		return 0, err
	}
	return le16At(r, 2), nil
}

func (t *Trackball) SetDPIValue(idx, v int) error {
	_, err := t.misc(TBSetDPIValue, byte(idx), byte(v), byte(v>>8))
	return err
}

func (t *Trackball) DPICount() (int, error) {
	r, err := t.misc(TBGetDPICounts)
	if err != nil {
		return 0, err
	}
	if r[2] == 0 {
		return 5, nil
	}
	return int(r[2]), nil
}

func (t *Trackball) SetDPICount(n int) error {
	r, err := t.misc(TBSetDPICounts, byte(n))
	if err != nil {
		return err
	}
	return tbStatus(r)
}

func tbStatus(r []byte) error {
	if r[2] != 0 {
		return fmt.Errorf("trackball rejected 0x%02x: status %d", r[1], r[2])
	}
	return nil
}

func (t *Trackball) LayerDPICount(layer int) (int, error) {
	r, err := t.misc(TBGetLayerDPICounts, byte(layer))
	if err != nil {
		return 0, err
	}
	return int(r[2]), nil
}

func (t *Trackball) SetLayerDPICount(layer, n int) error {
	_, err := t.misc(TBSetLayerDPICounts, byte(layer), byte(n))
	return err
}

func (t *Trackball) LayerDPIValue(layer, slot int) (int, error) {
	r, err := t.misc(TBGetLayerDPIValue, byte(layer), byte(slot))
	if err != nil {
		return 0, err
	}
	if err := tbStatus(r); err != nil {
		return 0, err
	}
	return le16At(r, 5), nil
}

func (t *Trackball) SetLayerDPIValue(layer, slot, v int) error {
	_, err := t.misc(TBSetLayerDPIValue, byte(layer), byte(slot), byte(v), byte(v>>8))
	return err
}

func (t *Trackball) LayerDPI(layer int) (int, error) {
	r, err := t.misc(TBGetLayerDPI, byte(layer))
	if err != nil {
		return 0, err
	}
	return int(r[2]), nil
}

func (t *Trackball) SetLayerDPI(layer, level int) error {
	_, err := t.misc(TBSetLayerDPI, byte(layer), byte(level))
	return err
}

func (t *Trackball) ResetLayerDPI(layer int) error {
	_, err := t.misc(TBResetLayerDPI, byte(layer))
	return err
}

func (t *Trackball) CustomDPI() (int, error) {
	r, err := t.misc(TBGetCustomDPI)
	if err != nil {
		return 0, err
	}
	return le16At(r, 2), nil
}

func (t *Trackball) SetCustomDPI(v int) error {
	_, err := t.misc(TBSetCustomDPI, byte(v), byte(v>>8))
	return err
}

func (t *Trackball) ScrollDPI() (int, error) {
	r, err := t.misc(TBGetScrollDPI)
	if err != nil {
		return 0, err
	}
	return le16At(r, 2), nil
}

func (t *Trackball) SetScrollDPI(v int) error {
	_, err := t.misc(TBSetScrollDPI, byte(v), byte(v>>8))
	return err
}

func (t *Trackball) Angle() (int, error) {
	r, err := t.misc(TBGetAngle)
	if err != nil {
		return 0, err
	}
	return le16At(r, 2) % 360, nil
}

func (t *Trackball) SetAngle(v int) error {
	r, err := t.misc(TBSetAngle, byte(v), byte(v>>8))
	if err != nil {
		return err
	}
	return tbStatus(r)
}

func (t *Trackball) LayerAngle(layer int) (int, error) {
	r, err := t.misc(TBGetLayerAngle, byte(layer))
	if err != nil {
		return 0, err
	}
	if err := tbStatus(r); err != nil {
		return 0, err
	}
	return le16At(r, 3) % 360, nil
}

func (t *Trackball) SetLayerAngle(layer, v int) error {
	_, err := t.misc(TBSetLayerAngle, byte(layer), byte(v), byte(v>>8))
	return err
}

func (t *Trackball) ResetLayerAngle(layer int) error {
	_, err := t.misc(TBResetLayerAngle, byte(layer))
	return err
}

type TapHold struct {
	Layer, Row, Col int
	Tap, Held, Term int
}

func ParseTapHold(r []byte) TapHold {
	r = pad(r, 32)
	return TapHold{Layer: int(r[2]), Row: int(r[3]), Col: int(r[4]), Tap: le16At(r, 5), Held: le16At(r, 7), Term: le16At(r, 9)}
}

func (t *Trackball) TapHold(layer, col int) (TapHold, error) {
	r, err := t.misc(TBGetTapHolds, byte(layer), 0, byte(col))
	if err != nil {
		return TapHold{}, err
	}
	return ParseTapHold(r), nil
}

func (t *Trackball) SetTapHold(h TapHold) error {
	_, err := t.misc(TBSetTapHolds, byte(h.Layer), 0, byte(h.Col), byte(h.Tap), byte(h.Tap>>8), byte(h.Held), byte(h.Held>>8), byte(h.Term), byte(h.Term>>8))
	return err
}

func (t *Trackball) DeleteTapHold(layer, col int) error {
	_, err := t.misc(TBDelTapHolds, byte(layer), 0, byte(col))
	return err
}

type Combo struct {
	Index   int
	Timeout int
	Layer   int
	Cols    int
	Tap     int
	Held    int
	Valid   bool
}

func ParseCombo(r []byte) Combo {
	r = pad(r, 32)
	return Combo{Index: int(r[2]), Timeout: le16At(r, 3), Layer: int(r[5]), Cols: int(r[6]), Tap: le16At(r, 7), Held: le16At(r, 9), Valid: r[6] != 0}
}

func (t *Trackball) Combo(idx int) (Combo, error) {
	r, err := t.misc(TBGetCombos, byte(idx))
	if err != nil {
		return Combo{}, err
	}
	return ParseCombo(r), nil
}

func (t *Trackball) SetCombo(c Combo) error {
	_, err := t.misc(TBSetCombos, byte(c.Index), byte(c.Timeout), byte(c.Timeout>>8), byte(c.Layer), byte(c.Cols), byte(c.Tap), byte(c.Tap>>8), byte(c.Held), byte(c.Held>>8))
	return err
}

func (t *Trackball) DeleteCombo(idx int) error {
	_, err := t.misc(TBDelCombos, byte(idx))
	return err
}

type Gesture struct{ Up, Down, Left, Right int }

func (t *Trackball) Gesture() (Gesture, error) {
	r, err := t.misc(TBGetGesture)
	if err != nil {
		return Gesture{}, err
	}
	return Gesture{le16At(r, 2), le16At(r, 4), le16At(r, 6), le16At(r, 8)}, nil
}

func (t *Trackball) SetGesture(g Gesture) error {
	b := []byte{}
	for _, v := range []int{g.Up, g.Down, g.Left, g.Right} {
		b = append(b, le16(v)...)
	}
	_, err := t.misc(TBSetGesture, b...)
	return err
}

func (t *Trackball) ForceGestureScroll() (gesture, scroll int, err error) {
	r, err := t.misc(TBGetForceGestScroll)
	if err != nil {
		return 0, 0, err
	}
	return int(r[2]), int(r[3]), nil
}

func (t *Trackball) SetForceGestureScroll(gesture, scroll int) error {
	r, err := t.misc(TBSetForceGestScroll, byte(gesture), byte(scroll))
	if err != nil {
		return err
	}
	return tbStatus(r)
}

func (t *Trackball) SetLayer(layer int) error {
	_, err := t.misc(TBSetLayer, byte(layer))
	return err
}

func (t *Trackball) Battery() (Power, error) {
	r, err := t.misc(TBGetBat)
	if err != nil {
		return Power{}, err
	}
	return Power{Value: int(r[2]), State: int(r[3])}, nil
}

type TBPoll struct {
	Support  int
	USB      int
	Wireless int
	WSupport int
}

var tbRates = []int{8000, 4000, 2000, 1000, 500, 250, 125}

func (p TBPoll) Rates(wireless bool) []int {
	mask := p.Support
	if wireless {
		mask = p.WSupport
	}
	var out []int
	for i, hz := range tbRates {
		if mask>>i&1 != 0 {
			out = append(out, hz)
		}
	}
	return out
}

func TBLevelHz(level int) int { return 8000 >> level }

func (t *Trackball) PollRate() (TBPoll, error) {
	r, err := t.misc(tbGetPoll)
	if err != nil {
		return TBPoll{}, err
	}
	return TBPoll{Support: int(r[5]), USB: int(r[6]), WSupport: int(r[10]), Wireless: int(r[11])}, nil
}

func (t *Trackball) SetPollRate(usb, wireless int) error {
	_, err := t.misc(tbSetPoll, byte(usb), byte(wireless))
	return err
}

type TBSleep struct {
	Backlight  int
	Sleep      int
	MagnetScan int
}

func (t *Trackball) Sleep() (TBSleep, error) {
	r, err := t.misc(tbGetSleep)
	if err != nil {
		return TBSleep{}, err
	}
	return TBSleep{Backlight: le16At(r, 3), Sleep: le16At(r, 5), MagnetScan: le16At(r, 7)}, nil
}

func (t *Trackball) SetSleep(s TBSleep) error {
	r, err := t.misc(tbSetSleep, byte(s.Backlight), byte(s.Backlight>>8), byte(s.Sleep), byte(s.Sleep>>8), byte(s.MagnetScan), byte(s.MagnetScan>>8))
	if err != nil {
		return err
	}
	return tbStatus(r)
}

func (t *Trackball) ResetKey(layer, col int) error {
	_, err := t.misc(0x20, byte(1<<layer), byte(col))
	return err
}

func (t *Trackball) LayerCount() (int, error) {
	r, err := t.Raw(0x11)
	if err != nil {
		return 0, err
	}
	return int(r[1]), nil
}

func (t *Trackball) Keymap(offset, size int) ([]uint16, error) {
	r, err := t.Raw(0x12, byte(offset>>8), byte(offset), byte(size))
	if err != nil {
		return nil, err
	}
	var out []uint16
	for i := 0; i+1 < size && 4+i+1 < len(r); i += 2 {
		out = append(out, uint16(r[4+i])<<8|uint16(r[5+i]))
	}
	return out, nil
}

func (t *Trackball) SetKeycode(layer, row, col int, code uint16) error {
	_, err := t.Raw(0x05, byte(layer), byte(row), byte(col), byte(code>>8), byte(code))
	return err
}
