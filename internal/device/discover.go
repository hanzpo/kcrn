package device

import (
	"errors"
	"sort"
	"strings"
	"time"

	"github.com/hanzpo/kcrn/internal/hidio"
	"github.com/hanzpo/kcrn/internal/kb"
)

type Kind int

const (
	KindKeyboard Kind = iota
	KindReceiver
	KindMouse
	KindBridge
)

func (k Kind) String() string {
	return [...]string{"Keyboard", "Receiver", "Mouse", "Receiver"}[k]
}

type Candidate struct {
	Name   string
	Kind   Kind
	VIA    *hidio.Info
	Bridge *hidio.Info
	Mouse  *hidio.Info
	VID    uint16
	PID    uint16
}

func (c Candidate) VPID() uint32 { return uint32(c.VID)<<16 | uint32(c.PID) }

func Discover() ([]Candidate, error) {
	infos, err := hidio.Enumerate()
	if err != nil {
		return nil, err
	}
	byDev := map[[3]any]*Candidate{}
	var order [][3]any
	for i := range infos {
		in := infos[i]
		key := [3]any{in.VID, in.PID, in.Serial}
		c, ok := byDev[key]
		if !ok {
			c = &Candidate{Name: in.Product, VID: in.VID, PID: in.PID}
			byDev[key] = c
			order = append(order, key)
		}
		switch in.Kind() {
		case "via":
			c.VIA = &in
		case "bridge":
			c.Bridge = &in
		case "mouse8k", "mouse4k":
			c.Mouse = &in
		}
	}
	var out []Candidate
	for _, key := range order {
		c := byDev[key]
		switch {
		case c.Mouse != nil:
			c.Kind = KindMouse
		case c.VIA != nil && c.Bridge != nil:
			c.Kind = KindReceiver
		case c.VIA != nil:
			c.Kind = KindKeyboard
		case c.Bridge != nil:
			c.Kind = KindBridge
		default:
			continue
		}
		if c.Name == "" {
			c.Name = "Unknown device"
		}
		out = append(out, *c)
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].Kind < out[j].Kind })
	return out, nil
}

type Receiver struct {
	Info     kb.ReceiverInfo
	Firmware string
	Slots    []kb.Slot
	Conn     *hidio.Conn
	KB       *kb.Client
	Gamepad  *bool
}

var ErrNotReceiver = errors.New("not a receiver")

func ProbeReceiver(conn *hidio.Conn) (*Receiver, error) {
	c := kb.New(conn)
	old := conn.Timeout
	conn.Timeout = 400 * time.Millisecond
	oldRetries := conn.Retries
	conn.Retries = 1
	defer func() { conn.Timeout, conn.Retries = old, oldRetries }()
	info, err := c.ReceiverInfo()
	if err != nil {
		return nil, ErrNotReceiver
	}
	r := &Receiver{Info: info, Conn: conn, KB: c}
	if r.Slots, err = c.ReceiverSlots(); err != nil {
		return nil, err
	}
	r.Firmware, _ = c.ReceiverFirmware()
	if info.GamepadDisableVia {
		if g, err := c.ReceiverGamepad(); err == nil {
			r.Gamepad = &g
		}
	}
	return r, nil
}

func (r *Receiver) ConnectedKeyboard() (kb.Slot, bool) {
	for _, s := range r.Slots {
		if s.Index < 2 && s.Connected && !s.Empty() {
			return s, true
		}
	}
	return kb.Slot{}, false
}

func (r *Receiver) ConnectedMouse() (kb.Slot, bool) {
	for _, s := range r.Slots {
		if s.Index == 2 && s.Connected && !s.Empty() {
			return s, true
		}
	}
	return kb.Slot{}, false
}

var shortNames = map[string]string{
	"KC_NO": "", "KC_TRNS": "▽", "KC_ESC": "Esc", "KC_ENT": "Enter", "KC_BSPC": "Bksp", "KC_TAB": "Tab",
	"KC_SPC": "Space", "KC_MINS": "-", "KC_EQL": "=", "KC_LBRC": "[", "KC_RBRC": "]", "KC_BSLS": "\\",
	"KC_NUHS": "#", "KC_SCLN": ";", "KC_QUOT": "'", "KC_GRV": "`", "KC_COMM": ",", "KC_DOT": ".",
	"KC_SLSH": "/", "KC_CAPS": "Caps", "KC_PSCR": "PrtSc", "KC_SLCK": "ScrLk", "KC_PAUS": "Pause",
	"KC_INS": "Ins", "KC_HOME": "Home", "KC_PGUP": "PgUp", "KC_DEL": "Del", "KC_END": "End",
	"KC_PGDN": "PgDn", "KC_RGHT": "→", "KC_LEFT": "←", "KC_DOWN": "↓", "KC_UP": "↑", "KC_NLCK": "NumLk",
	"KC_LCTL": "Ctrl", "KC_LSFT": "Shift", "KC_LALT": "Alt", "KC_LGUI": "Super", "KC_RCTL": "RCtrl",
	"KC_RSFT": "RShift", "KC_RALT": "RAlt", "KC_RGUI": "RSuper", "KC_APP": "Menu", "KC_MUTE": "Mute",
	"KC_VOLU": "Vol+", "KC_VOLD": "Vol-", "KC_MNXT": "Next", "KC_MPRV": "Prev", "KC_MPLY": "Play",
	"KC_BRIU": "Bri+", "KC_BRID": "Bri-", "KC_PENT": "PEnt", "KC_PDOT": "P.", "KC_PPLS": "P+",
	"KC_PMNS": "P-", "KC_PAST": "P*", "KC_PSLS": "P/", "KC_NUBS": "\\", "KC_LPAD": "LPad", "KC_MIC": "Mic",
}

func ShortName(name string) string {
	if s, ok := shortNames[name]; ok {
		return s
	}
	if strings.HasPrefix(name, "KC_P") && len(name) == 5 && name[4] >= '0' && name[4] <= '9' {
		return "P" + name[4:]
	}
	if strings.HasPrefix(name, "KC_") {
		return name[3:]
	}
	if i := strings.IndexByte(name, '('); i > 0 {
		inner := strings.TrimSuffix(name[i+1:], ")")
		if j := strings.LastIndexByte(inner, ','); j >= 0 {
			inner = inner[j+1:]
		}
		return name[:i] + " " + ShortName(strings.TrimSpace(inner))
	}
	return name
}
