package kb

type HSV struct{ H, S, V uint8 }

type RGBInfo struct {
	Version int
}

func (c *Client) rgb(sub byte, args ...byte) ([]byte, error) {
	return c.do(append([]byte{cmdRGB, sub}, args...)...)
}

func (c *Client) RGBInfo() (RGBInfo, error) {
	r, err := c.rgb(0x01)
	if err != nil {
		return RGBInfo{}, err
	}
	return RGBInfo{Version: le16(r[3:])}, nil
}

func (c *Client) RGBSave() error {
	_, err := c.rgb(0x02)
	return err
}

type Indicators struct {
	Available byte
	Disabled  byte
	Color     HSV
}

var IndicatorNames = []string{"Num Lock", "Caps Lock", "Scroll Lock", "Compose", "Kana"}

func (c *Client) Indicators() (Indicators, error) {
	r, err := c.rgb(0x03)
	if err != nil {
		return Indicators{}, err
	}
	return Indicators{Available: r[3], Disabled: r[4], Color: HSV{r[5], r[6], r[7]}}, nil
}

func (c *Client) SetIndicators(in Indicators) error {
	v := in.Color.V
	if v < 128 {
		v = 128
	}
	if _, err := c.rgb(0x04, in.Disabled, in.Color.H, in.Color.S, v); err != nil {
		return err
	}
	return c.RGBSave()
}

func (c *Client) LEDCount() (int, error) {
	r, err := c.rgb(0x05)
	if err != nil {
		return 0, err
	}
	return int(r[3]), nil
}

func (c *Client) LEDMap(rows, cols int) ([][]int, error) {
	out := make([][]int, rows)
	for row := 0; row < rows; row++ {
		r, err := c.rgb(0x06, byte(row), 0xFF, 0xFF, 0xFF)
		if err != nil {
			return nil, err
		}
		out[row] = make([]int, cols)
		for col := 0; col < cols; col++ {
			v := 0xFF
			if 3+col < len(r) {
				v = int(r[3+col])
			}
			if v == 0xFF {
				out[row][col] = -1
			} else {
				out[row][col] = v
			}
		}
	}
	return out, nil
}

var PerKeyTypes = []string{"Solid", "Breathing", "Reactive simple", "Reactive multi wide", "Reactive splash"}

func (c *Client) PerKeyType() (int, error) {
	r, err := c.rgb(0x07)
	if err != nil {
		return 0, err
	}
	return int(r[3]), nil
}

func (c *Client) SetPerKeyType(t int) error {
	if _, err := c.rgb(0x08, byte(t)); err != nil {
		return err
	}
	return c.RGBSave()
}

func (c *Client) PerKeyColors(count int) ([]HSV, error) {
	out := make([]HSV, 0, count)
	for start := 0; start < count; start += 9 {
		n := min(9, count-start)
		r, err := c.rgb(0x09, byte(start), byte(n))
		if err != nil {
			return nil, err
		}
		for i := 0; i < n; i++ {
			b := r[3+i*3:]
			out = append(out, HSV{b[0], b[1], b[2]})
		}
	}
	return out, nil
}

func (c *Client) SetPerKeyColors(start int, colors []HSV) error {
	for off := 0; off < len(colors); off += 9 {
		n := min(9, len(colors)-off)
		args := []byte{byte(start + off), byte(n)}
		for _, h := range colors[off : off+n] {
			args = append(args, h.H, h.S, h.V)
		}
		if _, err := c.rgb(0x0A, args...); err != nil {
			return err
		}
	}
	return nil
}

type MixedInfo struct {
	Regions          int
	EffectsPerRegion int
}

func (c *Client) MixedInfo() (MixedInfo, error) {
	r, err := c.rgb(0x0B)
	if err != nil {
		return MixedInfo{}, err
	}
	return MixedInfo{Regions: int(r[3]), EffectsPerRegion: int(r[4])}, nil
}

func (c *Client) Regions(count int) ([]int, error) {
	out := make([]int, 0, count)
	for start := 0; start < count; start += 28 {
		n := min(28, count-start)
		r, err := c.rgb(0x0C, byte(start), byte(n))
		if err != nil {
			return nil, err
		}
		for i := 0; i < n; i++ {
			out = append(out, int(r[3+i]))
		}
	}
	return out, nil
}

func (c *Client) SetRegions(start int, regions []int) error {
	for off := 0; off < len(regions); off += 28 {
		n := min(28, len(regions)-off)
		args := []byte{byte(start + off), byte(n)}
		for _, v := range regions[off : off+n] {
			args = append(args, byte(v))
		}
		if _, err := c.rgb(0x0D, args...); err != nil {
			return err
		}
	}
	return nil
}

type MixedEffect struct {
	Effect   int
	Hue      int
	Sat      int
	Speed    int
	Duration uint32
}

func (c *Client) MixedEffects(region, count int) ([]MixedEffect, error) {
	var out []MixedEffect
	for start := 0; start < count; start += 3 {
		n := min(3, count-start)
		r, err := c.rgb(0x0E, byte(region), byte(start), byte(n))
		if err != nil {
			return nil, err
		}
		for i := 0; i < n; i++ {
			b := r[3+i*8:]
			out = append(out, MixedEffect{Effect: int(b[0]), Hue: int(b[1]), Sat: int(b[2]), Speed: int(b[3]),
				Duration: uint32(b[4]) | uint32(b[5])<<8 | uint32(b[6])<<16 | uint32(b[7])<<24})
		}
	}
	return out, nil
}

func satForced(effect int) bool {
	return (effect >= 4 && effect <= 17) || effect == 21 || effect == 23
}

func (c *Client) SetMixedEffects(region, start int, effects []MixedEffect) error {
	for off := 0; off < len(effects); off += 3 {
		n := min(3, len(effects)-off)
		args := []byte{byte(region), byte(start + off), byte(n)}
		for _, e := range effects[off : off+n] {
			sat := e.Sat
			if satForced(e.Effect) {
				sat = 255
			}
			args = append(args, byte(e.Effect), byte(e.Hue), byte(sat), byte(e.Speed),
				byte(e.Duration), byte(e.Duration>>8), byte(e.Duration>>16), byte(e.Duration>>24))
		}
		if _, err := c.rgb(0x0F, args...); err != nil {
			return err
		}
	}
	return nil
}

type MatrixLight struct {
	Brightness int
	Effect     int
	Speed      int
	Color      HSV
}

func (c *Client) RGBMatrix() (MatrixLight, error) {
	var m MatrixLight
	b, err := c.CustomGet(ChannelRGBMatrix, 1, 1)
	if err != nil {
		return m, err
	}
	m.Brightness = int(b[0])
	if b, err = c.CustomGet(ChannelRGBMatrix, 2, 1); err != nil {
		return m, err
	}
	m.Effect = int(b[0])
	if b, err = c.CustomGet(ChannelRGBMatrix, 3, 1); err != nil {
		return m, err
	}
	m.Speed = int(b[0])
	if b, err = c.CustomGet(ChannelRGBMatrix, 4, 2); err != nil {
		return m, err
	}
	m.Color = HSV{b[0], b[1], 255}
	return m, nil
}
