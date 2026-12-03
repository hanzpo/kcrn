package mouse

import (
	"time"

	"github.com/hanzpo/kcrn/internal/hidio"
)

type Config struct {
	Protocol Protocol
	WorkMode int
	VPID     uint32
}

type Mouse struct {
	Protocol Protocol
	WorkMode int
	VPID     uint32

	link   *Link
	info   *BaseInfo
	events chan Event
}

func linkModeFor(p Protocol, workMode int) linkMode {
	switch p {
	case Proto1K:
		m := linkMode{feature: true}
		if workMode == WorkModeReceiver {
			m.delay = 200 * time.Millisecond
		}
		return m
	case Proto4K, ProtoNordic:
		return linkMode{}
	}
	return linkMode{numbered: true}
}

func Open(t hidio.Transport, c Config) *Mouse {
	if c.Protocol == "" {
		c.Protocol = Proto8K
	}
	m := &Mouse{
		Protocol: c.Protocol, WorkMode: c.WorkMode, VPID: c.VPID,
		link:   newLink(t, linkModeFor(c.Protocol, c.WorkMode)),
		events: make(chan Event, 64),
	}
	go m.eventLoop()
	return m
}

func (m *Mouse) Link() *Link { return m.link }

func (m *Mouse) Close() error { return m.link.Close() }

func (m *Mouse) Events() <-chan Event { return m.events }

func (m *Mouse) Cached() *BaseInfo { return m.info }

func (m *Mouse) eventLoop() {
	defer close(m.events)
	for raw := range m.link.events {
		ev, ok := DecodeEvent(m.Protocol, raw)
		if !ok {
			continue
		}
		if ev.Kind == EventSpeedRestart {
			go m.link.send(rep8KShort, pad([]byte{0xAA}, 20))
			continue
		}
		select {
		case m.events <- ev:
		default:
		}
	}
}

func (m *Mouse) Info() (*BaseInfo, error) {
	var (
		info *BaseInfo
		err  error
	)
	switch m.Protocol {
	case Proto1K:
		info, err = m.info1K()
	case Proto4K:
		info, err = m.info4K()
	case ProtoNordic:
		info, err = m.infoNordic()
	case ProtoKCLite:
		info, err = m.infoKCLite()
	default:
		info, err = m.info8K()
	}
	if err != nil {
		return nil, err
	}
	info.Protocol = m.Protocol
	m.info = info
	return info, nil
}

func (m *Mouse) base() (*BaseInfo, error) {
	if m.info != nil {
		return m.info, nil
	}
	return m.Info()
}

func (m *Mouse) only(ps ...Protocol) error {
	for _, p := range ps {
		if p == m.Protocol {
			return nil
		}
	}
	return ErrUnsupported
}
