package definition

import (
	"os"
	"path/filepath"
	"testing"
)

const kleDef = `{
 "name": "Test", "vendorId": "0x3434", "productId": "0x0311", "matrix": {"rows": 2, "cols": 3},
 "menus": [{"label": "Lighting", "content": [{"label": "Backlight", "content": [
   {"label": "Effect", "type": "dropdown", "content": ["id_effect", 3, 2], "options": [["None", 0], ["Solid", 1]]},
   {"showIf": "{id_effect} > 0", "label": "Speed", "type": "range", "options": [0, 255], "content": ["id_speed", 3, 3]}
 ]}]}],
 "layouts": {"labels": [["Enter", "ANSI", "ISO"]], "keymap": [
   [{"c": "#aaaaaa"}, "0,0", {"c": "#cccccc", "w": 2}, "0,1\n\n\n0,0", {"x": -2, "w": 1.25, "h": 2, "w2": 1.5, "h2": 1, "x2": -0.25}, "0,1\n\n\n0,1"],
   ["1,0", "1,1", {"d": true}, "", "\n\n\n\n\n\n\n\n\ne0"]
 ]}
}`

func TestParseKLE(t *testing.T) {
	d, err := Parse([]byte(kleDef))
	if err != nil {
		t.Fatal(err)
	}
	if d.VPID != 0x34340311 {
		t.Errorf("vpid %x", d.VPID)
	}
	if len(d.Layout.Labels) != 1 || d.Layout.Labels[0].Options[1] != "ISO" {
		t.Errorf("labels %+v", d.Layout.Labels)
	}
	vis := VisibleKeys(d.Layout.Keys, map[int]int{0: 0})
	if len(vis) != 5 {
		t.Fatalf("visible %d: %+v", len(vis), vis)
	}
	var enc *Key
	for i := range vis {
		if vis[i].Encoder == 0 {
			enc = &vis[i]
		}
	}
	if enc == nil || enc.Row != -1 {
		t.Errorf("encoder %+v", enc)
	}
	iso := VisibleKeys(d.Layout.Keys, map[int]int{0: 1})
	for _, k := range iso {
		if k.Group == 0 && (k.X != 1.25 || k.Y != 0) {
			t.Errorf("ISO enter not aligned to ANSI pivot: %+v", k)
		}
	}
	items := d.Menus[0].AllItems()
	if len(items) != 2 || items[0].Channel != 3 || items[0].ValueID != 2 || len(items[0].Dropdown) != 2 {
		t.Errorf("menu %+v", items)
	}
}

func TestShowIf(t *testing.T) {
	cases := []struct {
		expr string
		want bool
	}{
		{"{a} > 1 && {a} < 23", true},
		{"({a} >= 1 && {a} <= 3) || ({a} >= 18 && {a} <= 20) || {a} == 22", false},
		{"!({a} == 5)", false},
		{"{b} == 0", true},
		{"", true},
	}
	for _, c := range cases {
		got, err := EvalShowIf(c.expr, map[string]int{"a": 5})
		if err != nil || got != c.want {
			t.Errorf("%q = %v %v", c.expr, got, err)
		}
	}
}

func TestLocalFixtures(t *testing.T) {
	dir := os.Getenv("KCRN_FIXTURES")
	if dir == "" {
		t.Skip("KCRN_FIXTURES not set")
	}
	files, _ := filepath.Glob(filepath.Join(dir, "kb_*.json"))
	for _, f := range files {
		if _, err := LoadFile(f); err != nil {
			t.Errorf("%s: %v", f, err)
		}
	}
}
