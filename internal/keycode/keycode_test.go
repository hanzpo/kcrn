package keycode

import "testing"

func TestRoundTrip(t *testing.T) {
	cases := map[int]map[string]uint16{
		12: {"KC_A": 0x04, "MO(1)": 0x5221, "TO(2)": 0x5202, "LT(1,KC_SPC)": 0x412C, "MT(MOD_LCTL,KC_A)": 0x2104,
			"LCTL(KC_C)": 0x0106, "LSFT(KC_1)": 0x021E, "MACRO(3)": 0x7703, "CUSTOM(2)": 0x7E02, "OSM(MOD_LSFT)": 0x52A2,
			"MT(MOD_RCTL|MOD_RSFT,KC_B)": 0x3305},
		9: {"MO(1)": 0x5101, "MACRO(0)": 0x5F12, "CUSTOM(1)": 0x5F81, "MT(MOD_LCTL,KC_A)": 0x6104, "TO(1)": 0x5011},
	}
	for proto, m := range cases {
		tb := ForProtocol(proto)
		for s, want := range m {
			got, err := tb.Parse(s)
			if err != nil || got != want {
				t.Errorf("v%d Parse(%s) = %#x, %v; want %#x", proto, s, got, err, want)
			}
			if back := tb.Format(want); back != s {
				t.Errorf("v%d Format(%#x) = %s; want %s", proto, want, back, s)
			}
		}
	}
	if v, err := ForProtocol(12).Parse("S(KC_GRV)"); err != nil || v != 0x0235 {
		t.Errorf("S(KC_GRV) = %#x %v", v, err)
	}
}
