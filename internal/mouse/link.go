package mouse

import (
	"errors"
	"fmt"
	"sync"
	"time"

	"github.com/hanzpo/kcrn/internal/hidio"
)

var (
	ErrTimeout     = hidio.ErrTimeout
	ErrClosed      = hidio.ErrClosed
	ErrUnsupported = hidio.ErrUnsupported
	ErrNoDevice    = errors.New("no device connected to the receiver")
)

type Match func(reply []byte) bool

type Link struct {
	t        hidio.Transport
	numbered bool
	feature  bool
	delay    time.Duration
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
		match Match
		keep  bool
	}
}

type linkMode struct {
	numbered bool
	feature  bool
	delay    time.Duration
}

func newLink(t hidio.Transport, m linkMode) *Link {
	l := &Link{
		t: t, numbered: m.numbered, feature: m.feature, delay: m.delay,
		Timeout: time.Second, Retries: 3,
		replies: make(chan []byte, 8),
		events:  make(chan []byte, 64),
		done:    make(chan struct{}),
		stop:    make(chan struct{}),
	}
	go l.readLoop()
	return l
}

func (l *Link) Events() <-chan []byte { return l.events }

func (l *Link) readLoop() {
	defer close(l.done)
	buf := make([]byte, 65)
	for {
		n, err := l.t.Read(buf, 50*time.Millisecond)
		select {
		case <-l.stop:
			return
		default:
		}
		if err != nil {
			l.readErr = err
			return
		}
		if n == 0 {
			continue
		}
		data := buf[:n]
		if l.numbered {
			data = data[1:]
		}
		pkt := append([]byte(nil), data...)
		l.waiting.Lock()
		match := l.waiting.match
		taken := match != nil && match(pkt)
		if taken && !l.waiting.keep {
			l.waiting.match = nil
		}
		l.waiting.Unlock()
		if taken {
			l.replies <- pkt
			continue
		}
		select {
		case l.events <- pkt:
		default:
		}
	}
}

func (l *Link) frame(id byte, payload []byte) []byte {
	return append([]byte{id}, payload...)
}

func (l *Link) do(id byte, payload []byte, match Match) ([]byte, error) {
	if l.feature {
		return l.doFeature(id, payload, match)
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	var lastErr error = ErrTimeout
	for try := 0; try <= l.Retries; try++ {
		l.drain()
		l.setWait(match)
		if err := l.t.Write(l.frame(id, payload)); err != nil {
			lastErr = err
			l.setWait(nil)
			continue
		}
		select {
		case r := <-l.replies:
			return r, nil
		case <-time.After(l.Timeout):
			l.setWait(nil)
		case <-l.done:
			l.setWait(nil)
			if l.readErr != nil {
				return nil, l.readErr
			}
			return nil, ErrClosed
		}
	}
	return nil, lastErr
}

func (l *Link) doFeature(id byte, payload []byte, match Match) ([]byte, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	var lastErr error = ErrTimeout
	for try := 0; try <= l.Retries; try++ {
		if err := l.t.SendFeature(l.frame(id, payload)); err != nil {
			lastErr = err
			continue
		}
		if l.delay > 0 {
			time.Sleep(l.delay)
		}
		buf := make([]byte, len(payload)+1)
		buf[0] = id
		n, err := l.t.GetFeature(buf)
		if err != nil {
			lastErr = err
			continue
		}
		reply := []byte{id}
		if n > 1 {
			reply = buf[1:n]
		}
		if match == nil || match(reply) {
			return reply, nil
		}
		lastErr = fmt.Errorf("unexpected reply % x", reply)
	}
	return nil, lastErr
}

func (l *Link) doStream(id byte, payload []byte, match Match, done func([]byte) bool) ([][]byte, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.drain()
	l.waiting.Lock()
	l.waiting.match, l.waiting.keep = match, true
	l.waiting.Unlock()
	defer func() {
		l.waiting.Lock()
		l.waiting.match, l.waiting.keep = nil, false
		l.waiting.Unlock()
	}()
	if err := l.t.Write(l.frame(id, payload)); err != nil {
		return nil, err
	}
	var out [][]byte
	for {
		select {
		case r := <-l.replies:
			out = append(out, r)
			if done(r) {
				return out, nil
			}
		case <-time.After(l.Timeout):
			return out, ErrTimeout
		case <-l.done:
			return out, ErrClosed
		}
	}
}

func (l *Link) send(id byte, payload []byte) error {
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.feature {
		return l.t.SendFeature(l.frame(id, payload))
	}
	return l.t.Write(l.frame(id, payload))
}

func (l *Link) setWait(m Match) {
	l.waiting.Lock()
	l.waiting.match, l.waiting.keep = m, false
	l.waiting.Unlock()
}

func (l *Link) drain() {
	for {
		select {
		case <-l.replies:
		default:
			return
		}
	}
}

func (l *Link) Close() error {
	select {
	case <-l.stop:
	default:
		close(l.stop)
	}
	<-l.done
	return l.t.Close()
}
