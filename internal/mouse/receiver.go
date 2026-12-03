package mouse

import "github.com/hanzpo/kcrn/internal/hidio"

func ParseReceiverSlots(r []byte) []Slot {
	r = pad(r, 32)
	out := make([]Slot, 3)
	for i := range out {
		o := 2 + 5*i
		out[i] = Slot{VID: uint16(r[o+1])<<8 | uint16(r[o]), PID: uint16(r[o+3])<<8 | uint16(r[o+2]), State: int(r[o+4])}
	}
	return out
}

type Notify struct {
	Keyboard  [2]int
	Mouse     int
	Trackball bool
}

func ParseNotify(r []byte) Notify {
	r = pad(r, 4)
	return Notify{
		Keyboard:  [2]int{int(r[1]), int(r[2])},
		Mouse:     int(r[3]),
		Trackball: r[3]>>2&1 != 0,
	}
}

type Receiver struct {
	link *Link
}

func OpenReceiver(t hidio.Transport) *Receiver {
	return &Receiver{link: newLink(t, linkMode{})}
}

func (r *Receiver) Close() error { return r.link.Close() }

func (r *Receiver) Slots() ([]Slot, error) {
	rep, err := r.link.do(0, pad([]byte{0xB2}, 32), isCmd(0xB2))
	if err != nil {
		return nil, err
	}
	return ParseReceiverSlots(rep), nil
}

func (r *Receiver) Watch() error {
	return r.link.send(0, pad([]byte{0xBC}, 32))
}

func (r *Receiver) Notifications() <-chan Notify {
	out := make(chan Notify, 16)
	go func() {
		defer close(out)
		for raw := range r.link.events {
			if raw[0] != 0xBC {
				continue
			}
			select {
			case out <- ParseNotify(raw):
			default:
			}
		}
	}()
	return out
}

func (m *Mouse) ReceiverSlots() ([]Slot, error) {
	if m.Protocol != Proto8K && m.Protocol != ProtoKCLite {
		return nil, ErrUnsupported
	}
	r, err := m.get8K(func(r []byte) bool { return r[0] == 3 || r[0] == 0xB2 }, 3)
	if err != nil {
		return nil, err
	}
	return ParseReceiverSlots(r), nil
}
