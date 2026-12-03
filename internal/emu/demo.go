package emu

import _ "embed"

//go:embed demo.json
var DemoDefinition []byte

func NewDemo() *Keyboard {
	k := NewKeyboard(6, 16, 4)
	k.PID = 0x0999
	k.JSONVersion = 0
	k.EnableHE(5)
	k.EnablePointer()
	return k
}
