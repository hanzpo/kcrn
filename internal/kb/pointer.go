package kb

const (
	napeGetDPI           = 1
	napeSetDPI           = 2
	napeSetDPIValue      = 3
	napeGetDPIValue      = 4
	napeGetDPICount      = 5
	napeSetDPICount      = 6
	napeSetTapHold       = 7
	napeGetTapHold       = 8
	napeSetCombo         = 9
	napeGetCombo         = 10
	napeSetGesture       = 11
	napeGetGesture       = 12
	napeDelCombo         = 14
	napeDelTapHold       = 15
	napeSetForceGesture  = 18
	napeGetForceGesture  = 19
	napeGetAngle         = 20
	napeSetAngle         = 21
	napeGetCustomDPI     = 22
	napeSetCustomDPI     = 23
	napeGetLayerAngle    = 24
	napeSetLayerAngle    = 25
	napeGetLayerDPI      = 29
	napeSetLayerDPI      = 30
	napeGetLayerDPIValue = 31
	napeSetLayerDPIValue = 32
	napeGetAutoMouse     = 33
	napeSetAutoMouse     = 34
	napeGetAutoParams    = 35
	napeSetAutoParams    = 36
	napeGetTouch         = 37
	napeSetTouch         = 38
)

func (c *Client) napeGet(sub byte, args ...byte) ([]byte, error) {
	return c.misc(0x20, append([]byte{sub}, args...)...)
}

func (c *Client) napeSet(sub byte, args ...byte) error {
	r, err := c.misc(0x20, append([]byte{sub}, args...)...)
	if err != nil {
		return err
	}
	if r[3] != 0 {
		return ErrStatusFailed
	}
	return nil
}

func (c *Client) DPIIndex() (int, error) {
	r, err := c.napeGet(napeGetDPI)
	if err != nil {
		return 0, err
	}
	return int(r[3]), nil
}

func (c *Client) SetDPIIndex(i int) error { return c.napeSet(napeSetDPI, byte(i)) }

func (c *Client) DPICount() (int, error) {
	r, err := c.napeGet(napeGetDPICount)
	if err != nil {
		return 0, err
	}
	return int(r[3]), nil
}

func (c *Client) SetDPICount(n int) error { return c.napeSet(napeSetDPICount, byte(n)) }

func (c *Client) DPIValue(i int) (int, error) {
	r, err := c.napeGet(napeGetDPIValue, byte(i))
	if err != nil {
		return 0, err
	}
	return le16(r[3:]), nil
}

func (c *Client) SetDPIValue(i, dpi int) error {
	return c.napeSet(napeSetDPIValue, byte(i), byte(dpi), byte(dpi>>8))
}

func (c *Client) CustomDPI() (int, error) {
	r, err := c.napeGet(napeGetCustomDPI)
	if err != nil {
		return 0, err
	}
	return le16(r[3:]), nil
}

func (c *Client) SetCustomDPI(dpi int) error {
	return c.napeSet(napeSetCustomDPI, byte(dpi), byte(dpi>>8))
}

func (c *Client) LayerDPI(layer int) (int, error) {
	r, err := c.napeGet(napeGetLayerDPI, byte(layer))
	if err != nil {
		return 0, err
	}
	return int(r[3]), nil
}

func (c *Client) SetLayerDPI(layer, idx int) error {
	return c.napeSet(napeSetLayerDPI, byte(layer), byte(idx))
}

func (c *Client) LayerDPIValue(layer, idx int) (int, error) {
	r, err := c.napeGet(napeGetLayerDPIValue, byte(layer), byte(idx))
	if err != nil {
		return 0, err
	}
	return le16(r[3:]), nil
}

func (c *Client) SetLayerDPIValue(layer, idx, dpi int) error {
	return c.napeSet(napeSetLayerDPIValue, byte(layer), byte(idx), byte(dpi), byte(dpi>>8))
}

type TapHold struct {
	Layer, Row, Col int
	Tap, Hold       uint16
	Term            int
}

func (c *Client) TapHold(layer, row, col int) (TapHold, bool, error) {
	r, err := c.napeGet(napeGetTapHold, byte(layer), byte(row), byte(col))
	if err != nil {
		return TapHold{}, false, err
	}
	if r[3] != 0 {
		return TapHold{}, false, nil
	}
	return TapHold{Layer: layer, Row: row, Col: col, Tap: uint16(le16(r[6:])), Hold: uint16(le16(r[8:])), Term: le16(r[10:])}, true, nil
}

func (c *Client) SetTapHold(t TapHold) error {
	return c.napeSet(napeSetTapHold, byte(t.Layer), byte(t.Row), byte(t.Col),
		byte(t.Tap), byte(t.Tap>>8), byte(t.Hold), byte(t.Hold>>8), byte(t.Term), byte(t.Term>>8))
}

func (c *Client) DeleteTapHold(layer, row, col int) error {
	return c.napeSet(napeDelTapHold, byte(layer), byte(row), byte(col))
}

type Combo struct {
	Index     int
	Timeout   int
	LayerMask int
	Keys      [4]int
	Tap, Held uint16
}

func (c *Client) Combo(i int) (Combo, bool, error) {
	r, err := c.napeGet(napeGetCombo, byte(i))
	if err != nil {
		return Combo{}, false, err
	}
	if r[3] != 0 {
		return Combo{}, false, nil
	}
	cb := Combo{Index: i, Timeout: le16(r[4:]), LayerMask: int(r[6]), Tap: uint16(le16(r[11:])), Held: uint16(le16(r[13:]))}
	for k := range cb.Keys {
		cb.Keys[k] = int(r[7+k])
		if cb.Keys[k] == 255 {
			cb.Keys[k] = -1
		}
	}
	return cb, true, nil
}

func (c *Client) SetCombo(cb Combo) error {
	args := []byte{byte(cb.Index), byte(cb.Timeout), byte(cb.Timeout >> 8), byte(cb.LayerMask)}
	for _, k := range cb.Keys {
		if k < 0 {
			k = 255
		}
		args = append(args, byte(k))
	}
	args = append(args, byte(cb.Tap), byte(cb.Tap>>8), byte(cb.Held), byte(cb.Held>>8))
	return c.napeSet(napeSetCombo, args...)
}

func (c *Client) DeleteCombo(i int) error { return c.napeSet(napeDelCombo, byte(i)) }

type Gesture struct{ Up, Down, Left, Right uint16 }

func (c *Client) Gesture() (Gesture, error) {
	r, err := c.napeGet(napeGetGesture)
	if err != nil {
		return Gesture{}, err
	}
	return Gesture{uint16(le16(r[3:])), uint16(le16(r[5:])), uint16(le16(r[7:])), uint16(le16(r[9:]))}, nil
}

func (c *Client) SetGesture(g Gesture) error {
	return c.napeSet(napeSetGesture, byte(g.Up), byte(g.Up>>8), byte(g.Down), byte(g.Down>>8),
		byte(g.Left), byte(g.Left>>8), byte(g.Right), byte(g.Right>>8))
}

type ForceGesture struct{ Gesture, Scroll bool }

func (c *Client) ForceGesture() (ForceGesture, error) {
	r, err := c.napeGet(napeGetForceGesture)
	if err != nil {
		return ForceGesture{}, err
	}
	return ForceGesture{r[3] == 1, r[4] == 1}, nil
}

func (c *Client) SetForceGesture(f ForceGesture) error {
	return c.napeSet(napeSetForceGesture, b2b(f.Gesture), b2b(f.Scroll))
}

func (c *Client) Angle() (int, error) {
	r, err := c.napeGet(napeGetAngle)
	if err != nil {
		return 0, err
	}
	return le16(r[3:]), nil
}

func (c *Client) SetAngle(a int) error { return c.napeSet(napeSetAngle, byte(a), byte(a>>8)) }

func (c *Client) LayerAngle(layer int) (int, error) {
	r, err := c.napeGet(napeGetLayerAngle, byte(layer))
	if err != nil {
		return 0, err
	}
	return le16(r[3:]), nil
}

func (c *Client) SetLayerAngle(layer, a int) error {
	return c.napeSet(napeSetLayerAngle, byte(layer), byte(a), byte(a>>8))
}

type AutoMouse struct {
	On        bool
	Threshold int
	Timeout   int
	Layer     int
	HoldKeys  [4]int
}

func (c *Client) AutoMouse() (AutoMouse, error) {
	r, err := c.napeGet(napeGetAutoMouse)
	if err != nil {
		return AutoMouse{}, err
	}
	a := AutoMouse{On: r[3] == 1}
	p, err := c.napeGet(napeGetAutoParams)
	if err != nil {
		return a, err
	}
	a.Threshold, a.Timeout, a.Layer = int(p[3]), le16(p[4:]), int(p[6])
	for i := range a.HoldKeys {
		a.HoldKeys[i] = int(p[7+i])
	}
	return a, nil
}

func (c *Client) SetAutoMouse(a AutoMouse) error {
	if err := c.napeSet(napeSetAutoMouse, b2b(a.On)); err != nil {
		return err
	}
	args := []byte{byte(a.Threshold), byte(a.Timeout), byte(a.Timeout >> 8), byte(a.Layer)}
	for _, k := range a.HoldKeys {
		args = append(args, byte(k))
	}
	return c.napeSet(napeSetAutoParams, args...)
}

type Touch struct {
	Speed             int
	LeftTap, RightTap bool
}

func (c *Client) Touch() (Touch, error) {
	r, err := c.napeGet(napeGetTouch)
	if err != nil {
		return Touch{}, err
	}
	return Touch{int(r[3]), r[4] == 1, r[5] == 1}, nil
}

func (c *Client) SetTouch(t Touch) error {
	return c.napeSet(napeSetTouch, byte(t.Speed), b2b(t.LeftTap), b2b(t.RightTap))
}
