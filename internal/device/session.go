package device

import (
	"fmt"

	"github.com/hanzpo/kcrn/internal/definition"
	"github.com/hanzpo/kcrn/internal/hidio"
)

type Session struct {
	Cand  Candidate
	KB    *Keyboard
	Mouse *Mouse
	Recv  *Receiver
	Conn  *hidio.Conn
	TB    *Trackball
}

func (s *Session) Close() {
	if s.Conn != nil {
		s.Conn.Close()
	}
	if s.Mouse != nil {
		s.Mouse.Close()
	}
	if s.TB != nil {
		s.TB.Close()
	}
}

func Connect(c Candidate, defs *definition.Client, defFile string) (*Session, error) {
	s := &Session{Cand: c}
	if c.Kind == KindMouse || c.Kind == KindBridge {
		mc, ok := FindMouse(c.VID, c.PID)
		if !ok {
			return nil, fmt.Errorf("%s has no mouse interface kcrn can use", c.Name)
		}
		wm := 0
		if c.Kind == KindBridge {
			wm = 1
		}
		m, err := OpenMouseCandidate(mc, wm, c.VPID(), defs)
		if err != nil {
			return nil, openHint(err)
		}
		s.Mouse = m
		return s, nil
	}
	if c.VIA == nil {
		return nil, fmt.Errorf("%s has no configuration interface kcrn can use", c.Name)
	}
	t, err := hidio.OpenPath(c.VIA.Path)
	if err != nil {
		return nil, openHint(err)
	}
	if c.Kind == KindKeyboard && defs != nil {
		if p, err := defs.Product(c.VPID()); err == nil && p.CategoryType == definition.CategoryTrackball {
			tb, err := OpenTrackball(t, c.VPID(), p.Name, defs)
			if err != nil {
				return nil, err
			}
			s.TB = tb
			return s, nil
		}
	}
	s.Conn = hidio.NewConn(t, 32)
	if c.Kind == KindReceiver {
		r, err := ProbeReceiver(s.Conn)
		if err != nil {
			s.Close()
			return nil, err
		}
		s.Recv = r
		if slot, ok := r.ConnectedKeyboard(); ok {
			if k, err := OpenKeyboard(*c.VIA, s.Conn, Options{Definitions: defs, LocalDef: defFile, Wireless: true, VPID: slot.VPID()}); err == nil {
				s.KB = k
			}
		}
		if slot, ok := r.ConnectedMouse(); ok {
			if mc, ok := FindMouse(c.VID, c.PID); ok {
				if m, err := OpenMouseCandidate(mc, 1, slot.VPID(), defs); err == nil {
					s.Mouse = m
				}
			}
		}
		return s, nil
	}
	k, err := OpenKeyboard(*c.VIA, s.Conn, Options{Definitions: defs, LocalDef: defFile})
	if err != nil {
		s.Close()
		return nil, err
	}
	s.KB = k
	return s, nil
}

func openHint(err error) error {
	return fmt.Errorf("could not open the device: %v. On Linux, install the udev rule from the README", err)
}

func (s *Session) FlashJobs(defs *definition.Client) []FlashJob {
	var jobs []FlashJob
	if s.KB != nil {
		jobs = append(jobs, s.KB.FlashJobs()...)
	}
	if s.Recv != nil {
		jobs = append(jobs, ReceiverFlashJob(s.Recv, s.Cand, defs))
	}
	if s.TB != nil {
		jobs = append(jobs, s.TB.FlashJob(defs))
	}
	if s.Mouse != nil {
		if j, ok := s.Mouse.FlashJob(defs); ok {
			jobs = append(jobs, j)
		}
	}
	return jobs
}
