package tui

import (
	"os"
	"regexp"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
)

var ansi = regexp.MustCompile("\x1b\\[[0-9;:]*[a-zA-Z]")

func plain(s string) string { return ansi.ReplaceAllString(s, "") }

func demoApp(t *testing.T, w, h int) *App {
	t.Helper()
	a := New(Options{Demo: true})
	a.Update(tea.WindowSizeMsg{Width: w, Height: h})
	msg := a.connectDemo()
	if cm := msg.(connectedMsg); cm.err != nil {
		t.Fatal(cm.err)
	}
	a.Update(msg)
	a.render()
	t.Cleanup(func() { a.conn.Close() })
	return a
}

func press(a *App, keys ...string) {
	for _, k := range keys {
		var m tea.KeyPressMsg
		switch k {
		case "enter":
			m = tea.KeyPressMsg{Code: tea.KeyEnter}
		case "esc":
			m = tea.KeyPressMsg{Code: tea.KeyEscape}
		case "tab":
			m = tea.KeyPressMsg{Code: tea.KeyTab}
		case "left":
			m = tea.KeyPressMsg{Code: tea.KeyLeft}
		case "right":
			m = tea.KeyPressMsg{Code: tea.KeyRight}
		case "up":
			m = tea.KeyPressMsg{Code: tea.KeyUp}
		case "down":
			m = tea.KeyPressMsg{Code: tea.KeyDown}
		case "backspace":
			m = tea.KeyPressMsg{Code: tea.KeyBackspace}
		default:
			r := []rune(k)[0]
			m = tea.KeyPressMsg{Code: r, Text: k}
		}
		a.Update(m)
		a.render()
	}
}

func dump(t *testing.T, a *App, name string) string {
	s := plain(a.render())
	if dir := os.Getenv("KCRN_SCREENS"); dir != "" {
		os.WriteFile(dir+"/"+name+".txt", []byte(s), 0o644)
	}
	return s
}

func TestKeymapPage(t *testing.T) {
	a := demoApp(t, 140, 45)
	s := dump(t, a, "keymap")
	if !strings.Contains(s, "Demo 75") || !strings.Contains(s, "Layer 0") {
		t.Fatal(s)
	}
	press(a, "enter")
	press(a, "z")
	s = dump(t, a, "picker")
	if !strings.Contains(s, "KC_Z") {
		t.Fatal(s)
	}
	press(a, "enter")
	if a.kb.Keymap[0][0][0] != 0x1D {
		t.Fatalf("got %#x", a.kb.Keymap[0][0][0])
	}
}

func TestLightingPage(t *testing.T) {
	a := demoApp(t, 140, 50)
	press(a, "tab")
	s := dump(t, a, "lighting")
	if !strings.Contains(s, "Brightness") || !strings.Contains(s, "Per-key colors") {
		t.Fatal(s)
	}
	press(a, "down", "right")
	if a.kb.Values["id_qmk_rgb_matrix_effect"] == 0 {
		t.Fatal("effect not changed")
	}
	press(a, "]", " ", "right", " ", "enter", "down", "right")
	dump(t, a, "perkey")
	if a.kb.PerKey[0].H == 0 || a.kb.PerKey[0] != a.kb.PerKey[1] {
		t.Fatalf("per key %v %v", a.kb.PerKey[0], a.kb.PerKey[1])
	}
	press(a, "esc", "]", "1")
	dump(t, a, "mixed")
	press(a, "]")
	dump(t, a, "indicators")
}
