package kb

import (
	"fmt"
	"unicode/utf16"
)

const (
	heVersion       = 0x01
	heProfilesInfo  = 0x10
	heSelectProfile = 0x11
	heProfileBuffer = 0x12
	heProfileName   = 0x13
	heSetTravel     = 0x14
	heSetAdvance    = 0x15
	heSetAxisAct    = 0x16
	heResetKeys     = 0x1D
	heClearProfile  = 0x1E
	heSaveProfile   = 0x1F
	heGetCurve      = 0x20
	heSetCurve      = 0x21
	heGetGamepad    = 0x22
	heSetGamepad    = 0x23
	heRealtime      = 0x30
	heCalibrate     = 0x40
	heCalibState    = 0x41
	heCalibValue    = 0x42
	heGetAxisType   = 0x50
	heSetAxisType   = 0x51
	heSwitchMap     = 0x52
)

type HEInfo struct {
	Version           int
	SwitchAxis        bool
	ResetSingleKey    bool
	DKR               bool
	Turbo             bool
	GamepadDisable    bool
	SupportMechanical bool
}

func (c *Client) he(sub byte, args ...byte) ([]byte, error) {
	return c.do(append([]byte{cmdHE, sub}, args...)...)
}

func (c *Client) heSet(sub byte, args ...byte) error {
	r, err := c.he(sub, args...)
	if err != nil {
		return err
	}
	if r[2] != 0 {
		return ErrStatusFailed
	}
	return nil
}

func (c *Client) HEInfo() (HEInfo, error) {
	r, err := c.he(heVersion)
	if err != nil {
		return HEInfo{}, err
	}
	f := r[4]
	return HEInfo{Version: int(r[2]), SwitchAxis: f&1 != 0, ResetSingleKey: f&2 != 0, DKR: f&4 != 0,
		Turbo: f&8 != 0, GamepadDisable: f&16 != 0, SupportMechanical: f&32 != 0}, nil
}

type Profiles struct {
	Current   int
	Total     int
	Size      int
	DKSCount  int
	SnapCount int
	Unit      float64
}

func (c *Client) Profiles() (Profiles, error) {
	r, err := c.he(heProfilesInfo)
	if err != nil {
		return Profiles{}, err
	}
	p := Profiles{Current: int(r[2]), Total: int(r[3]), Size: le16(r[4:]), DKSCount: int(r[6]), SnapCount: int(r[7]), Unit: 0.1}
	switch r[8] {
	case 2:
		p.Unit = 0.01
	case 3:
		p.Unit = 0.001
	}
	return p, nil
}

func (c *Client) SelectProfile(p int) error { return c.heSet(heSelectProfile, byte(p)) }

func (c *Client) ProfileBytes(profile, offset, n int) ([]byte, error) {
	out := make([]byte, 0, n)
	for done := 0; done < n; done += 26 {
		k := min(26, n-done)
		off := offset + done
		r, err := c.he(heProfileBuffer, byte(profile), byte(off), byte(off>>8), byte(k))
		if err != nil {
			return nil, err
		}
		out = append(out, r[6:6+k]...)
	}
	return out, nil
}

func (c *Client) ProfileName(heVersion int, p Profiles, profile int) (string, error) {
	off, n := p.Size-32, 30
	if heVersion == 1 {
		off = p.Size - 33
	}
	if heVersion >= 5 {
		n = 26
	}
	b, err := c.ProfileBytes(profile, off, n)
	if err != nil {
		return "", err
	}
	var u []uint16
	for i := 0; i+1 < len(b); i += 2 {
		v := uint16(b[i])<<8 | uint16(b[i+1])
		if v != 0 {
			u = append(u, v)
		}
	}
	return string(utf16.Decode(u)), nil
}

func (c *Client) SetProfileName(heVersion, profile int, name string) error {
	max := 28
	if heVersion >= 5 {
		max = 26
	}
	var b []byte
	for _, v := range utf16.Encode([]rune(name)) {
		if len(b)+2 > max {
			break
		}
		b = append(b, byte(v>>8), byte(v))
	}
	return c.heSet(heProfileName, append([]byte{byte(profile), byte(len(b))}, b...)...)
}

type KeyTravel struct {
	Mode      int
	Actuation int
	RTPress   int
	RTRelease int
	AdvMode   int
	AdvIndex  int
}

const (
	TravelGlobal  = 0
	TravelStatic  = 1
	TravelRapid   = 2
	AdvReadNone   = 0
	AdvReadDKS    = 3
	AdvReadPad    = 4
	AdvReadToggle = 5
	AdvReadDKR    = 7
	AdvReadTurbo  = 8
)

type DKS struct {
	Index        int
	ShallowAct   int
	DeepAct      int
	DeepDeact    int
	ShallowDeact int
	Keycodes     [4]uint16
	Actions      [4][4]int
	Row, Col     int
}

type SnapTap struct {
	Index      int
	Row1, Col1 int
	Row2, Col2 int
	Type       int
}

var SnapTapTypes = map[int]string{2: "Snap click", 3: "Last key priority", 4: "Absolute priority key 1", 5: "Absolute priority key 2", 6: "Neutral"}

type Profile struct {
	Global KeyTravel
	Keys   [][]KeyTravel
	DKS    []DKS
	Snap   []SnapTap
	Name   string
}

func DecodeProfile(buf []byte, heVersion, rows, cols int) (*Profile, error) {
	p := &Profile{Keys: make([][]KeyTravel, rows)}
	per, dksSize := 4, 19
	if heVersion >= 5 {
		per, dksSize = 7, 21
	}
	keyAt := func(off int) KeyTravel {
		if heVersion >= 5 {
			var v uint64
			for i := 5; i >= 0; i-- {
				v = v<<8 | uint64(buf[off+i])
			}
			return KeyTravel{Mode: int(v & 3), Actuation: int(v >> 2 & 0x3FFF), RTPress: int(v >> 16 & 0x3FFF),
				RTRelease: int(v >> 30 & 0x3FFF), AdvMode: int(v >> 44 & 0xF), AdvIndex: int(buf[off+6])}
		}
		v := uint32(buf[off]) | uint32(buf[off+1])<<8 | uint32(buf[off+2])<<16 | uint32(buf[off+3])<<24
		return KeyTravel{Mode: int(v & 3), Actuation: int(v >> 2 & 63), RTPress: int(v >> 8 & 63),
			RTRelease: int(v >> 14 & 63), AdvMode: int(v >> 20 & 0xF), AdvIndex: int(v >> 24)}
	}
	need := per + rows*cols*per + 20*dksSize
	if len(buf) < need {
		return nil, fmt.Errorf("profile buffer is %d bytes, need %d", len(buf), need)
	}
	p.Global = keyAt(0)
	dksOwner := map[int][2]int{}
	for r := 0; r < rows; r++ {
		p.Keys[r] = make([]KeyTravel, cols)
		for c := 0; c < cols; c++ {
			k := keyAt(per + (r*cols+c)*per)
			p.Keys[r][c] = k
			if k.AdvMode == AdvReadDKS {
				dksOwner[k.AdvIndex] = [2]int{r, c}
			}
		}
	}
	off := per + rows*cols*per
	for i := 0; i < 20; i++ {
		b := buf[off+i*dksSize:]
		owner, ok := dksOwner[i]
		if !ok {
			continue
		}
		d := DKS{Index: i, Row: owner[0], Col: owner[1]}
		ko := 3
		if heVersion >= 5 {
			v := uint64(b[0]) | uint64(b[1])<<8 | uint64(b[2])<<16 | uint64(b[3])<<24 | uint64(b[4])<<32
			d.ShallowAct, d.ShallowDeact, d.DeepAct, d.DeepDeact = int(v&0x3FF), int(v>>10&0x3FF), int(v>>20&0x3FF), int(v>>30&0x3FF)
			ko = 5
		} else {
			v := uint32(b[0]) | uint32(b[1])<<8 | uint32(b[2])<<16
			d.ShallowAct, d.ShallowDeact, d.DeepAct, d.DeepDeact = int(v&63), int(v>>6&63), int(v>>12&63), int(v>>18&63)
		}
		for k := 0; k < 4; k++ {
			d.Keycodes[k] = uint16(b[ko+2*k]) | uint16(b[ko+2*k+1])<<8
			a0, a1 := b[ko+8+2*k], b[ko+8+2*k+1]
			d.Actions[k] = [4]int{int(a0 & 0xF), int(a1 & 0xF), int(a1 >> 4), int(a0 >> 4)}
		}
		p.DKS = append(p.DKS, d)
	}
	off += 20 * dksSize
	if len(buf) >= off+60 {
		for i := 0; i < 20; i++ {
			b := buf[off+i*3:]
			if b[0] == 0 && b[1] == 0 {
				continue
			}
			p.Snap = append(p.Snap, SnapTap{Index: i, Row1: int(b[0] & 7), Col1: int(b[0] >> 3), Row2: int(b[1] & 7), Col2: int(b[1] >> 3), Type: int(b[2])})
		}
	}
	return p, nil
}

func (c *Client) ReadProfile(heVersion int, info Profiles, profile, rows, cols int) (*Profile, error) {
	buf, err := c.ProfileBytes(profile, 0, info.Size)
	if err != nil {
		return nil, err
	}
	p, err := DecodeProfile(buf, heVersion, rows, cols)
	if err != nil {
		return nil, err
	}
	p.Name, _ = c.ProfileName(heVersion, info, profile)
	return p, nil
}

func RowMask(keys [][2]int, rows int) []byte {
	out := make([]byte, rows*3)
	for _, k := range keys {
		if k[0] < rows && k[1] < 24 {
			out[k[0]*3+k[1]/8] |= 1 << (k[1] % 8)
		}
	}
	return out
}

func (c *Client) SetTravel(heVersion, profile int, t KeyTravel, keys [][2]int, rows int) error {
	all := len(keys) == 0
	var args []byte
	if heVersion >= 5 {
		args = []byte{byte(profile), byte(t.Mode), byte(t.Actuation), byte(t.Actuation >> 8),
			byte(t.RTPress), byte(t.RTPress >> 8), byte(t.RTRelease), byte(t.RTRelease >> 8), b2b(all)}
	} else {
		args = []byte{byte(profile), byte(t.Mode), byte(t.Actuation), byte(t.RTPress), byte(t.RTRelease), b2b(all)}
	}
	if !all {
		args = append(args, RowMask(keys, rows)...)
	}
	return c.heSet(heSetTravel, args...)
}

const (
	AdvRemove  = 0
	AdvDKS     = 1
	AdvGamepad = 2
	AdvToggle  = 3
	AdvDKR     = 4
	AdvTurbo   = 5
)

type Advance struct {
	Mode     int
	Row, Col int
	Param    int
	DKS      DKS
}

func (c *Client) SetAdvance(heVersion, profile int, a Advance) error {
	if a.Mode == AdvRemove {
		return c.heSet(heSetAdvance, byte(profile), 0, byte(a.Row), byte(a.Col))
	}
	args := []byte{byte(profile), byte(a.Mode), byte(a.Row), byte(a.Col), byte(a.Param)}
	d := a.DKS
	dist := []int{d.ShallowAct, d.ShallowDeact, d.DeepAct, d.DeepDeact}
	for _, v := range dist {
		if heVersion >= 5 {
			args = append(args, byte(v), byte(v>>8))
		} else {
			args = append(args, byte(v))
		}
	}
	for _, k := range d.Keycodes {
		args = append(args, byte(k), byte(k>>8))
	}
	if a.Mode == AdvDKS {
		for _, act := range d.Actions {
			args = append(args, byte(act[0]&0xF|act[3]<<4), byte(act[1]&0xF|act[2]<<4))
		}
	}
	if len(args)+2 > c.Conn.Size() {
		args = args[:c.Conn.Size()-2]
	}
	return c.heSet(heSetAdvance, args...)
}

func (c *Client) SetSnapTap(profile int, s SnapTap) error {
	return c.heSet(heSetAxisAct, byte(profile), byte(s.Row1), byte(s.Col1), byte(s.Row2), byte(s.Col2), byte(s.Index), byte(s.Type))
}

func (c *Client) SetActOnAxis(profile int, on bool) error {
	return c.heSet(heSetAxisAct, byte(profile), b2b(on))
}

func (c *Client) HEResetKeys(profile int, keys [][2]int) error {
	args := []byte{byte(profile)}
	for _, k := range keys {
		if len(args)+2 > c.Conn.Size()-3 {
			break
		}
		args = append(args, byte(k[0]), byte(k[1]))
	}
	_, err := c.he(heResetKeys, args...)
	return err
}

func (c *Client) ClearProfile(profile int) error { return c.heSet(heClearProfile, byte(profile)) }

func (c *Client) SaveProfile(profile int) error { return c.heSet(heSaveProfile, byte(profile)) }

type CurvePoint struct{ X, Y int }

func (c *Client) Curve() ([4]CurvePoint, error) {
	var out [4]CurvePoint
	r, err := c.he(heGetCurve)
	if err != nil {
		return out, err
	}
	for i := range out {
		out[i] = CurvePoint{int(r[2+2*i]), int(r[3+2*i])}
	}
	return out, nil
}

func (c *Client) SetCurve(pts [4]CurvePoint) error {
	var args []byte
	for _, p := range pts {
		args = append(args, byte(p.X), byte(p.Y))
	}
	return c.heSet(heSetCurve, args...)
}

type GamepadMode struct{ XInput, Typing bool }

func (c *Client) GamepadMode() (GamepadMode, error) {
	r, err := c.he(heGetGamepad)
	if err != nil {
		return GamepadMode{}, err
	}
	return GamepadMode{XInput: r[3]&1 != 0, Typing: r[3]&2 != 0}, nil
}

func (c *Client) SetGamepadMode(m GamepadMode) error {
	var v byte
	if m.XInput {
		v |= 1
	}
	if m.Typing {
		v |= 2
	}
	_, err := c.he(heSetGamepad, v)
	return err
}

func (c *Client) RealtimeTravel(heVersion, row, col int) (int, error) {
	r, err := c.he(heRealtime, byte(row), byte(col))
	if err != nil {
		return 0, err
	}
	if heVersion >= 5 {
		return le16(r[5:]), nil
	}
	return int(r[2]), nil
}

const (
	CalibOff = iota
	CalibPowerOn
	CalibZero
	CalibFull
	CalibSave
	CalibClear
)

func (c *Client) StartCalibration() error { return c.heSet(heCalibrate, 2) }

func (c *Client) StopCalibration() error { return c.heSet(heCalibrate, 4) }

type CalibState struct {
	Flags int
	State int
	Done  [][]bool
}

func (c *Client) CalibrationState(rows, cols int) (CalibState, error) {
	r, err := c.he(heCalibState)
	if err != nil {
		return CalibState{}, err
	}
	s := CalibState{Flags: int(r[2]), State: int(r[3]), Done: make([][]bool, rows)}
	for row := 0; row < rows; row++ {
		s.Done[row] = make([]bool, cols)
		for col := 0; col < cols && col < 24; col++ {
			i := 4 + row*3 + col/8
			if i < len(r) {
				s.Done[row][col] = r[i]&(1<<(col%8)) != 0
			}
		}
	}
	return s, nil
}

type AxisType struct {
	Type   int
	MaxRaw int
}

func (c *Client) AxisType() (AxisType, error) {
	r, err := c.he(heGetAxisType)
	if err != nil {
		return AxisType{}, err
	}
	return AxisType{Type: int(r[2]), MaxRaw: le16(r[3:])}, nil
}

func (c *Client) SetAxisType(t int) error {
	_, err := c.he(heSetAxisType, byte(t))
	return err
}

func (c *Client) SwitchMap() ([][]bool, error) {
	r, err := c.he(heSwitchMap)
	if err != nil {
		return nil, err
	}
	rows, cols := int(r[2]), int(r[3])
	out := make([][]bool, rows)
	for row := 0; row < rows; row++ {
		out[row] = make([]bool, cols)
		for col := 0; col < cols && col < 24; col++ {
			i := 4 + row*3 + col/8
			if i < len(r) {
				out[row][col] = r[i]&(1<<(col%8)) != 0
			}
		}
	}
	return out, nil
}
