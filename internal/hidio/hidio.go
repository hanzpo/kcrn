package hidio

import (
	"errors"
	"fmt"
	"sync"
	"time"

	"github.com/sstallion/go-hid"
)

const (
	KeychronVID = 0x3434

	PageVIA      = 0xFF60
	UsageVIA     = 0x61
	PageBridge   = 0x008C
	UsageBridge  = 0x01
	PageMouse8K  = 0xFFC1
	PageMouse4K  = 0xFF0A
	UsageMouseKC = 0x01
)

var (
	ErrTimeout     = errors.New("no reply from device")
	ErrClosed      = errors.New("device closed")
	ErrUnsupported = errors.New("command not supported by firmware")
)

type Info struct {
	Path      string
	VID, PID  uint16
	Product   string
	Serial    string
	UsagePage uint16
	Usage     uint16
	Interface int
	Release   uint16
}

func (i Info) VPID() uint32 { return uint32(i.VID)<<16 | uint32(i.PID) }

func (i Info) Kind() string {
	switch {
	case i.UsagePage == PageVIA && i.Usage == UsageVIA:
		return "via"
	case i.UsagePage == PageBridge && i.Usage == UsageBridge:
		return "bridge"
	case i.UsagePage == PageMouse8K && i.Usage == UsageMouseKC:
		return "mouse8k"
	case i.UsagePage == PageMouse4K && i.Usage == UsageMouseKC:
		return "mouse4k"
	}
	return ""
}

func Enumerate() ([]Info, error) {
	if err := hid.Init(); err != nil {
		return nil, err
	}
	var out []Info
	seen := map[string]bool{}
	err := hid.Enumerate(hid.VendorIDAny, hid.ProductIDAny, func(d *hid.DeviceInfo) error {
		in := Info{
			Path: d.Path, VID: d.VendorID, PID: d.ProductID, Product: d.ProductStr,
			Serial: d.SerialNbr, UsagePage: d.UsagePage, Usage: d.Usage,
			Interface: d.InterfaceNbr, Release: d.ReleaseNbr,
		}
		if in.Kind() == "" || seen[in.Path] {
			return nil
		}
		seen[in.Path] = true
		out = append(out, in)
		return nil
	})
	return out, err
}

type Transport interface {
	Write(report []byte) error
	Read(buf []byte, timeout time.Duration) (int, error)
	SendFeature(report []byte) error
	GetFeature(buf []byte) (int, error)
	Close() error
}

type hidTransport struct{ d *hid.Device }

func (t hidTransport) Write(report []byte) error {
	_, err := t.d.Write(report)
	return err
}

func (t hidTransport) Read(buf []byte, timeout time.Duration) (int, error) {
	n, err := t.d.ReadWithTimeout(buf, timeout)
	if errors.Is(err, hid.ErrTimeout) {
		return 0, nil
	}
	return n, err
}

func (t hidTransport) SendFeature(report []byte) error {
	_, err := t.d.SendFeatureReport(report)
	return err
}

func (t hidTransport) GetFeature(buf []byte) (int, error) { return t.d.GetFeatureReport(buf) }

func (t hidTransport) Close() error { return t.d.Close() }

func OpenPath(path string) (Transport, error) {
	if err := hid.Init(); err != nil {
		return nil, err
	}
	d, err := hid.OpenPath(path)
	if err != nil {
		return nil, fmt.Errorf("open %s: %w", path, err)
	}
	return hidTransport{d}, nil
}

type Match func(req, resp []byte) bool

type Conn struct {
	t        Transport
	size     int
	reportID byte
	Timeout  time.Duration
	Retries  int

	mu      sync.Mutex
	replies chan []byte
	events  chan []byte
	done    chan struct{}
	stop    chan struct{}
	readErr error
	waiting struct {
		sync.Mutex
		req   []byte
		match Match
	}
}

func NewConn(t Transport, size int) *Conn {
	c := &Conn{
		t: t, size: size, Timeout: time.Second, Retries: 3,
		replies: make(chan []byte, 8),
		events:  make(chan []byte, 64),
		done:    make(chan struct{}),
		stop:    make(chan struct{}),
	}
	go c.readLoop()
	return c
}

func (c *Conn) Size() int { return c.size }

func (c *Conn) Transport() Transport { return c.t }

func (c *Conn) Lock()   { c.mu.Lock() }
func (c *Conn) Unlock() { c.mu.Unlock() }

func (c *Conn) SetReportID(id byte) { c.reportID = id }

func (c *Conn) Events() <-chan []byte { return c.events }

func (c *Conn) readLoop() {
	defer close(c.done)
	buf := make([]byte, c.size+1)
	for {
		n, err := c.t.Read(buf, 100*time.Millisecond)
		if err != nil {
			c.readErr = err
			return
		}
		select {
		case <-c.stop:
			return
		default:
		}
		if n == 0 {
			continue
		}
		pkt := make([]byte, c.size)
		copy(pkt, buf[:n])
		c.waiting.Lock()
		req, match := c.waiting.req, c.waiting.match
		taken := req != nil && (match(req, pkt) || isUnhandled(req, pkt))
		if taken {
			c.waiting.req = nil
		}
		c.waiting.Unlock()
		if taken {
			c.replies <- pkt
			continue
		}
		select {
		case c.events <- pkt:
		default:
		}
	}
}

func MatchCmd(req, resp []byte) bool {
	if resp[0] != req[0] {
		return false
	}
	switch req[0] {
	case 0xA7:
		if req[1] == 0x20 {
			return resp[1] == req[1] && resp[2] == req[2]
		}
		return resp[1] == req[1]
	case 0xA8, 0xA9, 0xAB, 0xAC:
		return resp[1] == req[1]
	}
	return true
}

func isUnhandled(req, resp []byte) bool {
	if resp[0] != 0xFF || req[0] == 0xFF {
		return false
	}
	for i := 1; i < 4 && i < len(req); i++ {
		if resp[i] != req[i] {
			return false
		}
	}
	return true
}

func MatchAny(req, resp []byte) bool { return true }

func (c *Conn) Do(req []byte) ([]byte, error) { return c.DoMatch(req, MatchCmd) }

func (c *Conn) DoMatch(req []byte, match Match) ([]byte, error) {
	if len(req) > c.size {
		return nil, fmt.Errorf("request is %d bytes, report is %d", len(req), c.size)
	}
	pkt := make([]byte, c.size)
	copy(pkt, req)
	c.mu.Lock()
	defer c.mu.Unlock()
	var lastErr error = ErrTimeout
	for try := 0; try <= c.Retries; try++ {
		c.drain()
		c.waiting.Lock()
		c.waiting.req, c.waiting.match = pkt, match
		c.waiting.Unlock()
		if err := c.t.Write(append([]byte{c.reportID}, pkt...)); err != nil {
			lastErr = err
			c.clearWait()
			continue
		}
		select {
		case r := <-c.replies:
			if isUnhandled(pkt, r) {
				return r, ErrUnsupported
			}
			return r, nil
		case <-time.After(c.Timeout):
			c.clearWait()
		case <-c.done:
			c.clearWait()
			if c.readErr != nil {
				return nil, c.readErr
			}
			return nil, ErrClosed
		}
	}
	return nil, lastErr
}

func (c *Conn) Send(req []byte) error {
	pkt := make([]byte, c.size)
	copy(pkt, req)
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.t.Write(append([]byte{c.reportID}, pkt...))
}

func (c *Conn) clearWait() {
	c.waiting.Lock()
	c.waiting.req = nil
	c.waiting.Unlock()
}

func (c *Conn) drain() {
	for {
		select {
		case <-c.replies:
		default:
			return
		}
	}
}

func (c *Conn) Close() error {
	select {
	case <-c.stop:
	default:
		close(c.stop)
	}
	<-c.done
	return c.t.Close()
}
