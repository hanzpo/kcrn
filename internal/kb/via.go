package kb

import (
	"errors"
	"fmt"

	"github.com/hanzpo/kcrn/internal/hidio"
)

const (
	cmdProtocolVersion   = 0x01
	cmdGetKeyboardValue  = 0x02
	cmdSetKeyboardValue  = 0x03
	cmdGetKeycode        = 0x04
	cmdSetKeycode        = 0x05
	cmdResetKeymap       = 0x06
	cmdCustomSet         = 0x07
	cmdCustomGet         = 0x08
	cmdCustomSave        = 0x09
	cmdMacroCount        = 0x0C
	cmdMacroBufferSize   = 0x0D
	cmdMacroGetBuffer    = 0x0E
	cmdMacroSetBuffer    = 0x0F
	cmdMacroReset        = 0x10
	cmdLayerCount        = 0x11
	cmdKeymapGetBuffer   = 0x12
	cmdKeymapSetBuffer   = 0x13
	cmdGetEncoder        = 0x14
	cmdSetEncoder        = 0x15
	kvUptime             = 0x01
	kvLayoutOptions      = 0x02
	kvSwitchMatrix       = 0x03
	kvFirmwareJSONVer    = 0x04
	ChannelBacklight     = 1
	ChannelRGBLight      = 2
	ChannelRGBMatrix     = 3
	ChannelAudio         = 4
	ChannelLEDMatrix     = 5
	ChannelLightStrip    = 6
	ChannelLightStripAlt = 7
)

type Client struct {
	Conn     *hidio.Conn
	Protocol int
}

func New(c *hidio.Conn) *Client { return &Client{Conn: c} }

func (c *Client) chunk() int { return c.Conn.Size() - 4 }

func (c *Client) do(req ...byte) ([]byte, error) { return c.Conn.Do(req) }

func (c *Client) ProtocolVersion() (int, error) {
	r, err := c.do(cmdProtocolVersion)
	if err != nil {
		return 0, err
	}
	c.Protocol = int(r[1])<<8 | int(r[2])
	return c.Protocol, nil
}

func (c *Client) keyboardValue(id byte) ([]byte, error) { return c.do(cmdGetKeyboardValue, id) }

func (c *Client) DefinitionVersion() (int, error) {
	r, err := c.keyboardValue(kvFirmwareJSONVer)
	if err != nil {
		return 0, err
	}
	n := int(r[2])
	if n > 100 {
		n = 0
	}
	return n, nil
}

func (c *Client) LayoutOptions() (uint32, error) {
	r, err := c.keyboardValue(kvLayoutOptions)
	if err != nil {
		return 0, err
	}
	return uint32(r[2])<<24 | uint32(r[3])<<16 | uint32(r[4])<<8 | uint32(r[5]), nil
}

func (c *Client) SetLayoutOptions(v uint32) error {
	_, err := c.do(cmdSetKeyboardValue, kvLayoutOptions, byte(v>>24), byte(v>>16), byte(v>>8), byte(v))
	return err
}

func (c *Client) MatrixState(rows, cols int) ([][]bool, error) {
	r, err := c.keyboardValue(kvSwitchMatrix)
	if err != nil {
		return nil, err
	}
	off := 2
	if c.Protocol >= 12 {
		off = 3
	}
	per := (cols + 7) / 8
	out := make([][]bool, rows)
	for row := 0; row < rows; row++ {
		out[row] = make([]bool, cols)
		for col := 0; col < cols; col++ {
			idx := off + row*per + (per - 1 - col/8)
			if idx >= len(r) {
				continue
			}
			out[row][col] = r[idx]&(1<<(col%8)) != 0
		}
	}
	return out, nil
}

func (c *Client) LayerCount() (int, error) {
	r, err := c.do(cmdLayerCount)
	if err != nil {
		return 0, err
	}
	return int(r[1]), nil
}

func (c *Client) Keycode(layer, row, col int) (uint16, error) {
	r, err := c.do(cmdGetKeycode, byte(layer), byte(row), byte(col))
	if err != nil {
		return 0, err
	}
	return uint16(r[4])<<8 | uint16(r[5]), nil
}

func (c *Client) SetKeycode(layer, row, col int, kc uint16) error {
	_, err := c.do(cmdSetKeycode, byte(layer), byte(row), byte(col), byte(kc>>8), byte(kc))
	return err
}

func (c *Client) ResetKeymap() error {
	_, err := c.do(cmdResetKeymap)
	return err
}

func (c *Client) Keymap(layers, rows, cols int) ([][][]uint16, error) {
	total := layers * rows * cols * 2
	buf := make([]byte, 0, total)
	step := c.chunk()
	if step > 28 {
		step = 28
	}
	for off := 0; off < total; off += step {
		n := step
		if total-off < n {
			n = total - off
		}
		r, err := c.do(cmdKeymapGetBuffer, byte(off>>8), byte(off), byte(n))
		if err != nil {
			return nil, fmt.Errorf("keymap at %d: %w", off, err)
		}
		buf = append(buf, r[4:4+n]...)
	}
	out := make([][][]uint16, layers)
	i := 0
	for l := range out {
		out[l] = make([][]uint16, rows)
		for r := range out[l] {
			out[l][r] = make([]uint16, cols)
			for cc := range out[l][r] {
				out[l][r][cc] = uint16(buf[i])<<8 | uint16(buf[i+1])
				i += 2
			}
		}
	}
	return out, nil
}

func (c *Client) Encoder(layer, id int, clockwise bool) (uint16, error) {
	r, err := c.do(cmdGetEncoder, byte(layer), byte(id), b2b(clockwise))
	if err != nil {
		return 0, err
	}
	return uint16(r[4])<<8 | uint16(r[5]), nil
}

func (c *Client) SetEncoder(layer, id int, clockwise bool, kc uint16) error {
	_, err := c.do(cmdSetEncoder, byte(layer), byte(id), b2b(clockwise), byte(kc>>8), byte(kc))
	return err
}

func (c *Client) CustomGet(channel, id int, n int) ([]byte, error) {
	r, err := c.do(cmdCustomGet, byte(channel), byte(id))
	if err != nil {
		return nil, err
	}
	if r[0] == 0xFF {
		return nil, hidio.ErrUnsupported
	}
	return append([]byte{}, r[3:3+n]...), nil
}

func (c *Client) CustomSet(channel, id int, data ...byte) error {
	_, err := c.do(append([]byte{cmdCustomSet, byte(channel), byte(id)}, data...)...)
	return err
}

func (c *Client) CustomSave(channel int) error {
	_, err := c.do(cmdCustomSave, byte(channel))
	return err
}

func (c *Client) MacroCount() (int, error) {
	r, err := c.do(cmdMacroCount)
	if err != nil {
		return 0, err
	}
	return int(r[1]), nil
}

func (c *Client) MacroBufferSize() (int, error) {
	r, err := c.do(cmdMacroBufferSize)
	if err != nil {
		return 0, err
	}
	return int(r[1])<<8 | int(r[2]), nil
}

func (c *Client) MacroBuffer(size int) ([]byte, error) {
	buf := make([]byte, 0, size)
	step := c.chunk()
	if step > 28 {
		step = 28
	}
	for off := 0; off < size; off += step {
		n := step
		if size-off < n {
			n = size - off
		}
		r, err := c.do(cmdMacroGetBuffer, byte(off>>8), byte(off), byte(n))
		if err != nil {
			return nil, err
		}
		buf = append(buf, r[4:4+n]...)
	}
	return buf, nil
}

var ErrMacroTooLarge = errors.New("macros do not fit in the keyboard's macro memory")

func (c *Client) SetMacroBuffer(data []byte, size int) error {
	if len(data) > size {
		return ErrMacroTooLarge
	}
	step := c.chunk()
	if step > 28 {
		step = 28
	}
	if err := c.writeMacro(size-1, []byte{0xFF}); err != nil {
		return err
	}
	for off := 0; off < len(data); off += step {
		end := off + step
		if end > len(data) {
			end = len(data)
		}
		if err := c.writeMacro(off, data[off:end]); err != nil {
			return err
		}
	}
	return c.writeMacro(size-1, []byte{0x00})
}

func (c *Client) writeMacro(off int, data []byte) error {
	req := append([]byte{cmdMacroSetBuffer, byte(off >> 8), byte(off), byte(len(data))}, data...)
	_, err := c.do(req...)
	return err
}

func (c *Client) ResetMacros() error {
	_, err := c.do(cmdMacroReset)
	return err
}

func b2b(b bool) byte {
	if b {
		return 1
	}
	return 0
}
