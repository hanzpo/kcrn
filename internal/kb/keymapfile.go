package kb

import (
	"bytes"
	"crypto/md5"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
)

type KeymapEntry struct {
	Col int    `json:"col"`
	Row int    `json:"row"`
	Val uint16 `json:"val"`
}

type TapHoldEntry struct {
	Layer   int    `json:"layer"`
	Row     int    `json:"row"`
	Col     int    `json:"col"`
	Tap     uint16 `json:"tap"`
	Hold    uint16 `json:"hold"`
	TapTerm int    `json:"tapTerm"`
}

type KnobEntry struct {
	EI    int    `json:"ei"`
	Layer int    `json:"layer"`
	Left  uint16 `json:"left"`
	Right uint16 `json:"right"`
}

type KeymapFile struct {
	ID      uint32          `json:"id"`
	Keymap  [][]KeymapEntry `json:"keymap"`
	Version string          `json:"version"`
	MD5     string          `json:"MD5"`
	TapHold []TapHoldEntry  `json:"tapHold,omitempty"`
	Knobs   []KnobEntry     `json:"knobs,omitempty"`
}

const KeymapFileVersion = "1.0.0"

func NewKeymapFile(vpid uint32, keymap [][]KeymapEntry, taps []TapHoldEntry, knobs []KnobEntry) (*KeymapFile, error) {
	raw, err := json.Marshal(keymap)
	if err != nil {
		return nil, err
	}
	sum := md5.Sum(raw)
	return &KeymapFile{ID: vpid, Keymap: keymap, Version: KeymapFileVersion, MD5: hex.EncodeToString(sum[:]), TapHold: taps, Knobs: knobs}, nil
}

var ErrKeymapChecksum = errors.New("keymap file checksum does not match")

func ParseKeymapFile(data []byte, vpid uint32) (*KeymapFile, error) {
	var probe struct {
		ID     json.RawMessage `json:"id"`
		Keymap json.RawMessage `json:"keymap"`
		MD5    string          `json:"MD5"`
	}
	if err := json.Unmarshal(data, &probe); err != nil {
		return nil, fmt.Errorf("keymap file: %w", err)
	}
	if probe.Keymap == nil || probe.MD5 == "" || probe.ID == nil {
		return nil, errors.New("keymap file: missing id, keymap or MD5")
	}
	var compact bytes.Buffer
	if err := json.Compact(&compact, probe.Keymap); err != nil {
		return nil, err
	}
	sum := md5.Sum(compact.Bytes())
	if hex.EncodeToString(sum[:]) != probe.MD5 {
		return nil, ErrKeymapChecksum
	}
	var f KeymapFile
	if err := json.Unmarshal(data, &f); err != nil {
		var loose struct {
			Keymap  [][]KeymapEntry `json:"keymap"`
			TapHold []TapHoldEntry  `json:"tapHold"`
			Knobs   []KnobEntry     `json:"knobs"`
		}
		if err2 := json.Unmarshal(data, &loose); err2 != nil {
			return nil, err
		}
		f.Keymap, f.TapHold, f.Knobs = loose.Keymap, loose.TapHold, loose.Knobs
	}
	var id float64
	if json.Unmarshal(probe.ID, &id) == nil && uint32(id) != vpid {
		return nil, fmt.Errorf("keymap file is for device %d, this device is %d", uint32(id), vpid)
	}
	return &f, nil
}
