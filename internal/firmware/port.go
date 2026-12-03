package firmware

import (
	"context"
	"time"

	"github.com/hanzpo/kcrn/internal/hidio"
)

type Port interface {
	Write(id byte, data []byte) error
	Read(timeout time.Duration) (id byte, data []byte, err error)
	Close() error
}

type hidPort struct {
	t        hidio.Transport
	numbered bool
}

func NewHIDPort(t hidio.Transport, numbered bool) Port { return &hidPort{t, numbered} }

func OpenHIDPort(path string, numbered bool) (Port, error) {
	t, err := hidio.OpenPath(path)
	if err != nil {
		return nil, err
	}
	return &hidPort{t, numbered}, nil
}

func (p *hidPort) Write(id byte, data []byte) error {
	return p.t.Write(append([]byte{id}, data...))
}

func (p *hidPort) Read(timeout time.Duration) (byte, []byte, error) {
	buf := make([]byte, 1025)
	n, err := p.t.Read(buf, timeout)
	if err != nil || n == 0 {
		return 0, nil, err
	}
	if p.numbered {
		return buf[0], buf[1:n], nil
	}
	return 0, buf[:n], nil
}

func (p *hidPort) Close() error { return p.t.Close() }

type connPort struct {
	kb       KeyboardConn
	raw      *hidio.Conn
	numbered bool
}

func NewConnPort(c *hidio.Conn, numbered bool) Port {
	return &connPort{kb: c, raw: c, numbered: numbered}
}

func (p *connPort) Write(id byte, data []byte) error {
	if !p.numbered || p.raw == nil {
		return p.kb.Send(data)
	}
	p.raw.Lock()
	defer p.raw.Unlock()
	return p.raw.Transport().Write(append([]byte{id}, data...))
}

func (p *connPort) Read(timeout time.Duration) (byte, []byte, error) {
	select {
	case pkt := <-p.kb.Events():
		if p.numbered && len(pkt) > 0 {
			return pkt[0], pkt[1:], nil
		}
		return 0, pkt, nil
	case <-time.After(timeout):
		return 0, nil, nil
	}
}

func (p *connPort) Close() error { return nil }

func readUntil(ctx context.Context, p Port, timeout time.Duration, match func(id byte, data []byte) bool) (byte, []byte, error) {
	deadline := time.Now().Add(timeout)
	for {
		if err := ctx.Err(); err != nil {
			return 0, nil, err
		}
		left := time.Until(deadline)
		if left <= 0 {
			return 0, nil, ErrNoReply
		}
		id, data, err := p.Read(min(left, 100*time.Millisecond))
		if err != nil {
			return 0, nil, err
		}
		if data != nil && match(id, data) {
			return id, data, nil
		}
	}
}
