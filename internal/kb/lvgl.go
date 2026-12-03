package kb

import (
	"bytes"
	"fmt"
	"image"
	"image/color"
	"image/draw"
	"image/gif"
	_ "image/jpeg"
	_ "image/png"
)

const (
	ScreenMaxSide = 240
	ScreenMaxFile = 500 * 1024
)

func quant(v uint8, bits uint) uint8 {
	s := 1 << (8 - bits)
	r := (int(v) + s/2) / s * s
	limit := 256 - s
	if r > limit {
		r = limit
	}
	return uint8(r)
}

func LVGLImage(img image.Image) []byte {
	b := img.Bounds()
	w, h := b.Dx(), b.Dy()
	out := make([]byte, 4, 4+2*w*h)
	hdr := uint32(4) | uint32(w)<<10 | uint32(h)<<21
	out[0], out[1], out[2], out[3] = byte(hdr), byte(hdr>>8), byte(hdr>>16), byte(hdr>>24)
	for y := b.Min.Y; y < b.Max.Y; y++ {
		for x := b.Min.X; x < b.Max.X; x++ {
			c := color.RGBAModel.Convert(img.At(x, y)).(color.RGBA)
			r, g, bl := quant(c.R, 5), quant(c.G, 6), quant(c.B, 5)
			v := uint16(r)<<8 | uint16(g)<<3 | uint16(bl)>>3
			out = append(out, byte(v>>8), byte(v))
		}
	}
	return out
}

func ScreenImages(data []byte) ([][]byte, error) {
	if len(data) > ScreenMaxFile {
		return nil, fmt.Errorf("the image is %d KB, the limit is 500 KB", len(data)/1024)
	}
	if _, _, err := image.DecodeConfig(bytes.NewReader(data)); err != nil {
		return nil, fmt.Errorf("not a PNG, JPEG or GIF image: %w", err)
	}
	if g, err := gif.DecodeAll(bytes.NewReader(data)); err == nil && len(g.Image) > 1 {
		canvas := image.NewRGBA(image.Rect(0, 0, g.Config.Width, g.Config.Height))
		var out [][]byte
		for i, frame := range g.Image {
			var prev *image.RGBA
			if i < len(g.Disposal) && g.Disposal[i] == gif.DisposalPrevious {
				prev = image.NewRGBA(canvas.Bounds())
				copy(prev.Pix, canvas.Pix)
			}
			draw.Draw(canvas, frame.Bounds(), frame, frame.Bounds().Min, draw.Over)
			out = append(out, LVGLImage(Fit(canvas, ScreenMaxSide)))
			if i < len(g.Disposal) {
				switch g.Disposal[i] {
				case gif.DisposalBackground:
					draw.Draw(canvas, frame.Bounds(), image.Transparent, image.Point{}, draw.Src)
				case gif.DisposalPrevious:
					copy(canvas.Pix, prev.Pix)
				}
			}
		}
		return out, nil
	}
	img, _, err := image.Decode(bytes.NewReader(data))
	if err != nil {
		return nil, err
	}
	return [][]byte{LVGLImage(Fit(img, ScreenMaxSide))}, nil
}

func Fit(img image.Image, side int) image.Image {
	b := img.Bounds()
	w, h := b.Dx(), b.Dy()
	if w <= side && h <= side {
		return img
	}
	nw, nh := side, h*side/w
	if h > w {
		nw, nh = w*side/h, side
	}
	nw, nh = max(nw, 1), max(nh, 1)
	out := image.NewRGBA(image.Rect(0, 0, nw, nh))
	for y := 0; y < nh; y++ {
		y0, y1 := b.Min.Y+y*h/nh, b.Min.Y+max((y+1)*h/nh, y*h/nh+1)
		for x := 0; x < nw; x++ {
			x0, x1 := b.Min.X+x*w/nw, b.Min.X+max((x+1)*w/nw, x*w/nw+1)
			var r, g, bl, a, n uint32
			for sy := y0; sy < y1; sy++ {
				for sx := x0; sx < x1; sx++ {
					cr, cg, cb, ca := img.At(sx, sy).RGBA()
					r, g, bl, a, n = r+cr, g+cg, bl+cb, a+ca, n+1
				}
			}
			out.Set(x, y, color.RGBA64{uint16(r / n), uint16(g / n), uint16(bl / n), uint16(a / n)})
		}
	}
	return out
}
