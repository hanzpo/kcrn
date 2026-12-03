package mouse

type EventKind int

const (
	EventLight EventKind = iota + 1
	EventBase
	EventProfile
	EventHE
	EventSleep
	EventSpeed
	EventSpeedRestart
	EventBridge
)

type Event struct {
	Kind      EventKind
	Raw       []byte
	Light     Light
	WorkMode  int
	Connect   int
	Power     Power
	DPILevel  int
	DPICount  int
	RateLevel int
	Profile   int
	Button    int
	Trigger   int
	Awake     bool
	Speed     float64
	Bridge    [3]int
}

func DecodeEvent(p Protocol, r []byte) (Event, bool) {
	if len(r) < 4 {
		return Event{}, false
	}
	at := func(i int) int {
		if i < len(r) {
			return int(r[i])
		}
		return 0
	}
	ev := Event{Raw: r}
	if r[0] == 0xBC {
		ev.Kind, ev.Bridge = EventBridge, [3]int{at(1), at(2), at(3)}
		return ev, true
	}
	switch p {
	case Proto4K, ProtoNordic:
		if r[0] != 1 && r[0] != 65 {
			return ev, false
		}
		if p == ProtoNordic && r[2] == 0x87 && r[3] == 3 {
			ev.Kind, ev.Awake = EventSleep, r[4] != 0
			return ev, true
		}
		if r[3] != 1 {
			return ev, false
		}
		if p == Proto4K && (r[2] == 0x8C || r[2] == 0x8E) {
			rate := at(9)
			if rate > 0 {
				rate--
			}
			ev.Kind, ev.Power, ev.DPILevel, ev.RateLevel = EventBase, Power{Value: at(6), State: at(5)}, at(8), rate
			return ev, true
		}
		if p == ProtoNordic && (r[2] == 0x8C || r[2] == 0x99) {
			st := at(10)
			if st == 3 {
				st = 0
			}
			ev.Kind, ev.Connect, ev.Power = EventBase, at(4), Power{Value: at(11), State: st}
			ev.Profile, ev.DPILevel, ev.RateLevel = at(12), at(13), at(27)
			return ev, true
		}
		return ev, false
	case ProtoKCLite:
		switch {
		case r[0] == 0xE7 && r[1] == 1:
			ev.Kind, ev.Light = EventLight, Light{Mode: at(2), Speed: at(4), Brightness: at(5), RGB: [3]byte{byte(at(6)), byte(at(7)), byte(at(8))}}
			return ev, true
		case r[0] == 0xE7 && r[1] == 2:
			ev.Kind, ev.WorkMode, ev.Connect = EventBase, at(2), at(3)
			ev.Power, ev.DPILevel, ev.RateLevel, ev.DPICount = Power{State: at(4), Value: at(5)}, at(6), at(7), at(8)
			return ev, true
		case r[0] == 0xE5:
			ev.Kind, ev.Profile = EventProfile, at(1)
			return ev, true
		}
		return ev, false
	}
	switch r[0] {
	case 0xE1:
		ev.Kind, ev.Light = EventLight, Light{Mode: at(1), Speed: at(3), Brightness: at(4), RGB: [3]byte{byte(at(5)), byte(at(6)), byte(at(7))}}
		return ev, true
	case 0xE2:
		ev.Kind, ev.WorkMode = EventBase, at(1)
		if at(2) == 1 {
			ev.Connect = 1
		}
		ev.Power, ev.DPILevel, ev.RateLevel, ev.DPICount = Power{State: at(3), Value: at(4)}, at(5), at(6), at(7)
		return ev, true
	}
	if p == Proto1K {
		return ev, false
	}
	switch {
	case r[0] == 0xE5:
		ev.Kind, ev.Profile = EventProfile, at(1)
		return ev, true
	case r[0] == 0xE3 && r[1] == 3:
		ev.Kind, ev.Button, ev.Trigger = EventHE, at(2), at(3)
		return ev, true
	case r[0] == 0xAA && (r[1] == 1 || r[1] == 2):
		ev.Kind, ev.Speed = EventSpeed, float64(at(2)|at(3)<<8)/10
		return ev, true
	case r[0] == 0xAA && r[1] == 3:
		ev.Kind = EventSpeedRestart
		return ev, true
	}
	return ev, false
}
