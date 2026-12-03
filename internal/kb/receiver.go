package kb

import "fmt"

const (
	cmdFRVersion  = 0xB1
	cmdFRState    = 0xB2
	cmdFRFirmware = 0xB3
	cmdFRGamepad  = 0xB5
	cmdFRNotify   = 0xBC
)

type ReceiverInfo struct {
	Version           int
	StateNotify       bool
	MultiDevice       bool
	MouseDriverOver   bool
	GamepadDisableVia bool
}

type Slot struct {
	Index     int
	VID, PID  uint16
	Connected bool
}

func (s Slot) VPID() uint32 { return uint32(s.VID)<<16 | uint32(s.PID) }

func (s Slot) Empty() bool { return s.VID == 0 && s.PID == 0 }

var SlotNames = []string{"Keyboard 1", "Keyboard 2", "Mouse"}

func (c *Client) ReceiverInfo() (ReceiverInfo, error) {
	r, err := c.do(cmdFRVersion)
	if err != nil {
		return ReceiverInfo{}, err
	}
	f := r[3]
	return ReceiverInfo{
		Version:     int(r[1]) | int(r[2])<<8,
		StateNotify: f&1 != 0, MultiDevice: f&2 != 0, MouseDriverOver: f&4 != 0, GamepadDisableVia: f&8 != 0,
	}, nil
}

func (c *Client) ReceiverSlots() ([]Slot, error) {
	r, err := c.do(cmdFRState)
	if err != nil {
		return nil, err
	}
	return ParseSlots(r), nil
}

func ParseSlots(r []byte) []Slot {
	var out []Slot
	for i, off := range []int{2, 7, 12} {
		out = append(out, Slot{
			Index:     i,
			VID:       uint16(r[off]) | uint16(r[off+1])<<8,
			PID:       uint16(r[off+2]) | uint16(r[off+3])<<8,
			Connected: r[off+4] == 1,
		})
	}
	return out
}

func (c *Client) ReceiverFirmware() (string, error) {
	r, err := c.do(cmdFRFirmware)
	if err != nil {
		return "", err
	}
	return cString(r[1:]), nil
}

func (c *Client) ReceiverGamepad() (bool, error) {
	r, err := c.do(cmdFRGamepad, 2)
	if err != nil {
		return false, err
	}
	return r[2] != 0, nil
}

func (c *Client) SetReceiverGamepad(on bool) error {
	_, err := c.do(cmdFRGamepad, 1, b2b(on))
	return err
}

func (c *Client) StartReceiverNotify() error { return c.Conn.Send([]byte{cmdFRNotify}) }

type WirelessIdentity struct {
	VID, PID, Version uint16
}

func (c *Client) WirelessIdentity() (WirelessIdentity, error) {
	r, err := c.do(cmdProtocolVersion)
	if err != nil {
		return WirelessIdentity{}, err
	}
	w := WirelessIdentity{VID: uint16(r[3])<<8 | uint16(r[4]), PID: uint16(r[5])<<8 | uint16(r[6]), Version: uint16(r[7])<<8 | uint16(r[8])}
	if w.VID == 0 {
		return w, fmt.Errorf("no keyboard identity in reply")
	}
	return w, nil
}
