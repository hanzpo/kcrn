package mouse

import (
	"github.com/hanzpo/kcrn/internal/hidio"
	"github.com/sstallion/go-hid"
)

func TopPages(desc []byte) []uint16 {
	var pages []uint16
	var page uint16
	depth := 0
	for i := 0; i < len(desc); {
		b := desc[i]
		if b == 0xFE {
			if i+2 >= len(desc) {
				break
			}
			i += 3 + int(desc[i+1])
			continue
		}
		size := int(b & 3)
		if size == 3 {
			size = 4
		}
		var v uint32
		for k := 0; k < size && i+1+k < len(desc); k++ {
			v |= uint32(desc[i+1+k]) << (8 * k)
		}
		switch b &^ 3 {
		case 0x04:
			page = uint16(v)
		case 0xA0:
			if depth == 0 {
				pages = append(pages, page)
			}
			depth++
		case 0xC0:
			if depth > 0 {
				depth--
			}
		}
		i += 1 + size
	}
	return pages
}

func DescriptorPages(path string) ([]uint16, error) {
	d, err := hid.OpenPath(path)
	if err != nil {
		return nil, err
	}
	defer d.Close()
	buf := make([]byte, 4096)
	n, err := d.GetReportDescriptor(buf)
	if err != nil {
		return nil, err
	}
	return TopPages(buf[:n]), nil
}

type Candidate struct {
	Path     string
	VID, PID uint16
	Product  string
	Protocol Protocol
	Detect   bool
}

func Candidates(infos []hidio.Info) []Candidate {
	type group struct {
		info                hidio.Info
		mouse8k, bridge, m4 bool
	}
	var order []string
	groups := map[string]*group{}
	for _, i := range infos {
		g, ok := groups[i.Path]
		if !ok {
			g = &group{info: i}
			groups[i.Path] = g
			order = append(order, i.Path)
		}
		switch i.Kind() {
		case "mouse8k":
			g.mouse8k = true
		case "bridge":
			g.bridge = true
		case "mouse4k":
			g.m4 = true
		}
	}
	var out []Candidate
	for _, path := range order {
		g := groups[path]
		if g.bridge && !g.mouse8k {
			if pages, err := DescriptorPages(path); err == nil {
				for _, p := range pages {
					g.mouse8k = g.mouse8k || p == hidio.PageMouse8K
				}
			}
		}
		c := Candidate{Path: path, VID: g.info.VID, PID: g.info.PID, Product: g.info.Product}
		switch {
		case g.mouse8k:
			c.Protocol = Proto8K
		case g.bridge:
			c.Protocol = Proto1K
		case g.m4:
			c.Protocol, c.Detect = Proto4K, true
		default:
			continue
		}
		out = append(out, c)
	}
	return out
}
