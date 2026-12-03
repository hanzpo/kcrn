package firmware

import (
	"archive/zip"
	"bytes"
	"context"
	"os"
	"sync"
	"testing"
	"time"
)

func TestMain(m *testing.M) {
	sleep = func(ctx context.Context, d time.Duration) error { return ctx.Err() }
	hidStepTimeout = 50 * time.Millisecond
	btTimeout = 50 * time.Millisecond
	btDataTimeout = 20 * time.Millisecond
	mouseTimeout = 20 * time.Millisecond
	bootReplyWait = 50 * time.Millisecond
	os.Exit(m.Run())
}

type report struct {
	id   byte
	data []byte
}

type fakePort struct {
	mu      sync.Mutex
	handler func(id byte, data []byte) []report
	queue   []report
	writes  []report
}

func (p *fakePort) Write(id byte, data []byte) error {
	p.mu.Lock()
	defer p.mu.Unlock()
	d := append([]byte{}, data...)
	p.writes = append(p.writes, report{id, d})
	if p.handler != nil {
		p.queue = append(p.queue, p.handler(id, d)...)
	}
	return nil
}

func (p *fakePort) Read(timeout time.Duration) (byte, []byte, error) {
	p.mu.Lock()
	if len(p.queue) == 0 {
		p.mu.Unlock()
		time.Sleep(min(timeout, time.Millisecond))
		return 0, nil, nil
	}
	r := p.queue[0]
	p.queue = p.queue[1:]
	p.mu.Unlock()
	return r.id, r.data, nil
}

func (p *fakePort) Close() error { return nil }

type fakeKeyboard struct {
	events chan []byte
	sends  [][]byte
	onSend func(req []byte) [][]byte
	onDo   func(req []byte) []byte
}

func newFakeKeyboard() *fakeKeyboard { return &fakeKeyboard{events: make(chan []byte, 64)} }

func (k *fakeKeyboard) Send(req []byte) error {
	k.sends = append(k.sends, append([]byte{}, req...))
	if k.onSend != nil {
		for _, r := range k.onSend(req) {
			k.events <- pad(r, 32)
		}
	}
	return nil
}

func (k *fakeKeyboard) Do(req []byte) ([]byte, error) {
	if k.onDo == nil {
		return nil, ErrNoReply
	}
	return pad(k.onDo(req), 32), nil
}

func (k *fakeKeyboard) Events() <-chan []byte { return k.events }

func makeZip(t *testing.T, files map[string][]byte) []byte {
	t.Helper()
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	for name, data := range files {
		w, err := zw.Create(name)
		if err != nil {
			t.Fatal(err)
		}
		w.Write(data)
	}
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func testImage(n int) []byte {
	b := make([]byte, n)
	for i := range b {
		b[i] = byte(i*7 + i/251)
	}
	return b
}
