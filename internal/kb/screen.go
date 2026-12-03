package kb

import (
	"errors"
	"fmt"
	"time"
)

const (
	scrFileOpen   = 4
	scrFileWrite  = 5
	scrFileClose  = 7
	scrFileRemove = 8
	scrFormat     = 9
	scrSetCount   = 12
	scrGetTime    = 15
	scrSetTime    = 16
	scrFontColor  = 32
	scrWallpaper  = 33
)

const ScreenChunk = 56

var ErrScreenSum = errors.New("screen write check failed")

func (c *Client) screenFrame(op byte, args ...byte) []byte {
	n := c.Conn.Size()
	b := make([]byte, n)
	b[0], b[1] = cmdScreen, op
	copy(b[2:], args)
	sum := 0
	for _, v := range b[1 : n-2] {
		sum += int(v)
	}
	b[n-2], b[n-1] = byte(sum), byte(sum>>8)
	return b
}

func (c *Client) screenDo(op byte, args ...byte) ([]byte, error) {
	return c.Conn.DoMatch(c.screenFrame(op, args...), func(req, r []byte) bool { return r[0] == cmdScreen && r[2] == op })
}

func (c *Client) ScreenFormat() error {
	_, err := c.screenDo(scrFormat)
	return err
}

func (c *Client) ScreenSetCount(n int) error {
	r, err := c.screenDo(scrSetCount, byte(n))
	if err != nil {
		return err
	}
	if r[3] != 0 {
		return fmt.Errorf("screen refused the file count: status %d", r[3])
	}
	return nil
}

func (c *Client) ScreenOpen(name string, mode int) (int, error) {
	if len(name) > c.Conn.Size()-6 {
		return 0, fmt.Errorf("file name %q is too long", name)
	}
	r, err := c.screenDo(scrFileOpen, append([]byte{byte(len(name)), byte(mode)}, name...)...)
	if err != nil {
		return 0, err
	}
	return int(r[4]) | int(r[5])<<8 | int(r[6])<<16 | int(r[7])<<24, nil
}

func (c *Client) ScreenWrite(data []byte, progress func(done, total int)) error {
	if c.Conn.Size() < 64 {
		return fmt.Errorf("screen writes need 64-byte reports")
	}
	for off := 0; off < len(data); off += ScreenChunk {
		chunk := data[off:min(off+ScreenChunk, len(data))]
		want := 0
		for _, v := range chunk {
			want += int(v)
		}
		args := append([]byte{byte(off), byte(off >> 8), byte(off >> 16), byte(len(chunk))}, chunk...)
		var err error
		for try := 0; try < 3; try++ {
			var r []byte
			r, err = c.screenDo(scrFileWrite, args...)
			if err != nil {
				continue
			}
			got := int(r[4]) | int(r[5])<<8 | int(r[6])<<16
			if r[3] != 0 || got != want&0xFFFFFF {
				err = ErrScreenSum
				continue
			}
			break
		}
		if err != nil {
			return err
		}
		if progress != nil {
			progress(off+len(chunk), len(data))
		}
	}
	return nil
}

func (c *Client) ScreenClose() error { return c.Conn.Send(c.screenFrame(scrFileClose)) }

func (c *Client) ScreenRemove(name string) error {
	_, err := c.screenDo(scrFileRemove, append([]byte{byte(len(name))}, name...)...)
	return err
}

func (c *Client) ScreenWriteFile(name string, data []byte, progress func(done, total int)) error {
	if _, err := c.ScreenOpen(name, 0); err != nil {
		return err
	}
	if err := c.ScreenWrite(data, progress); err != nil {
		return err
	}
	return c.ScreenClose()
}

func (c *Client) ScreenTime() (time.Time, error) {
	r, err := c.Conn.DoMatch([]byte{cmdScreen, scrGetTime}, func(req, r []byte) bool { return r[0] == cmdScreen && r[1] == scrGetTime })
	if err != nil {
		return time.Time{}, err
	}
	return time.Date(2000+int(r[3]), time.Month(r[4]), int(r[5]), int(r[6]), int(r[7]), int(r[8]), 0, time.Local), nil
}

func (c *Client) SetScreenTime(t time.Time) error {
	return c.Conn.Send([]byte{cmdScreen, scrSetTime, byte(t.Year() - 2000), byte(t.Month()), byte(t.Day()), byte(t.Hour()), byte(t.Minute()), byte(t.Second())})
}

func RGB565(r, g, b uint8) uint16 {
	return uint16(r>>3)<<11 | uint16(g>>2)<<5 | uint16(b>>3)
}

func (c *Client) SetScreenFontColor(r, g, b uint8) error {
	v := RGB565(r, g, b)
	return c.Conn.Send([]byte{cmdScreen, scrFontColor, byte(v >> 8), byte(v)})
}

var WallpaperModes = map[int]byte{1: 0, 2: 2, 3: 3, 4: 4}

func (c *Client) SetScreenWallpaper(mode int) error {
	v, ok := WallpaperModes[mode]
	if !ok {
		return fmt.Errorf("wallpaper mode %d is not valid", mode)
	}
	return c.Conn.Send([]byte{cmdScreen, scrWallpaper, v})
}
