package emu

import "time"

type ScreenState struct {
	Files     map[string][]byte
	Count     int
	Open      string
	Time      time.Time
	Font      [2]byte
	Wallpaper byte
	Formats   int
	BadSums   int
}

func (k *Keyboard) EnableScreen() {
	k.Screen = &ScreenState{Files: map[string][]byte{}, Time: time.Date(2026, 1, 2, 3, 4, 5, 0, time.Local)}
}

func (k *Keyboard) screen(r []byte) []byte {
	s := k.Screen
	n := len(r)
	sum := 0
	for _, v := range r[1 : n-2] {
		sum += int(v)
	}
	checked := r[n-2] == byte(sum) && r[n-1] == byte(sum>>8)
	op := r[1]
	out := make([]byte, n)
	out[0], out[2] = 0xAC, op
	switch op {
	case 4:
		if !checked {
			s.BadSums++
		}
		s.Open = string(r[4 : 4+int(r[2])])
		s.Files[s.Open] = nil
	case 5:
		if !checked {
			s.BadSums++
		}
		off := int(r[2]) | int(r[3])<<8 | int(r[4])<<16
		l := int(r[5])
		f := s.Files[s.Open]
		for len(f) < off+l {
			f = append(f, 0)
		}
		copy(f[off:], r[6:6+l])
		s.Files[s.Open] = f
		t := 0
		for _, v := range r[6 : 6+l] {
			t += int(v)
		}
		out[4], out[5], out[6] = byte(t), byte(t>>8), byte(t>>16)
	case 7:
		s.Open = ""
		return nil
	case 9:
		s.Files = map[string][]byte{}
		s.Formats++
	case 12:
		s.Count = int(r[2])
	case 15:
		out[1] = 15
		t := s.Time
		out[3], out[4], out[5], out[6], out[7], out[8] = byte(t.Year()-2000), byte(t.Month()), byte(t.Day()), byte(t.Hour()), byte(t.Minute()), byte(t.Second())
	case 16:
		s.Time = time.Date(2000+int(r[2]), time.Month(r[3]), int(r[4]), int(r[5]), int(r[6]), int(r[7]), 0, time.Local)
		return nil
	case 32:
		s.Font = [2]byte{r[2], r[3]}
		return nil
	case 33:
		s.Wallpaper = r[2]
		return nil
	}
	return out
}
