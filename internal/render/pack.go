package render

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"image"
	"image/color"
)

// Frame is the display-native bit-plane representation of a canvas.
type Frame struct {
	W, H  int    // native panel size (landscape)
	Black []byte // 1 bit/px, MSB first, 1 = white, 0 = black
	Red   []byte // 1 bit/px, MSB first, 1 = red, 0 = no red
}

// Pack converts the canvas to panel bit planes. A portrait canvas (panelH x panelW) is rotated
// 90° counter-clockwise like Python's getbuffer; orientation 180 flips the canvas first.
func Pack(c *Canvas, panelW, panelH, orientation int) (Frame, error) {
	var rotate bool
	switch {
	case c.W == panelW && c.H == panelH:
	case c.W == panelH && c.H == panelW:
		rotate = true
	default:
		return Frame{}, fmt.Errorf("canvas %dx%d does not fit panel %dx%d", c.W, c.H, panelW, panelH)
	}
	stride := (panelW + 7) / 8
	f := Frame{W: panelW, H: panelH, Black: make([]byte, stride*panelH), Red: make([]byte, stride*panelH)}
	fill(f.Black, 0xFF)
	// source is where in the canvas layers the panel's pixel (dx, dy) comes from.
	source := func(dx, dy int) int {
		x, y := dx, dy
		if rotate {
			x, y = c.W-1-dy, dx
		}
		if orientation == 180 {
			x, y = c.W-1-x, c.H-1-y
		}
		return y*c.W + x
	}
	for dy := range panelH {
		black, red := f.Black[dy*stride:], f.Red[dy*stride:]
		i := source(0, dy)
		step := source(1, dy) - i // the same along the whole line
		for dx := range panelW {
			bit := byte(0x80 >> (dx % 8))
			if c.Black.Pix[i] <= InkThreshold {
				black[dx/8] &^= bit
			}
			if c.Colour.Pix[i] <= InkThreshold {
				red[dx/8] |= bit
			}
			i += step
		}
	}
	return f, nil
}

// Hash identifies the frame content; equal hashes mean no refresh is needed.
func (f Frame) Hash() string {
	h := sha256.New()
	h.Write(f.Black)
	h.Write(f.Red)
	return hex.EncodeToString(h.Sum(nil))
}

// Preview renders the frame as the panel shows it (landscape): white, black and red.
func (f Frame) Preview() *image.RGBA {
	img := image.NewRGBA(image.Rect(0, 0, f.W, f.H))
	stride := (f.W + 7) / 8
	for y := range f.H {
		for x := range f.W {
			idx, bit := y*stride+x/8, byte(0x80>>(x%8))
			col := color.RGBA{255, 255, 255, 255}
			if f.Black[idx]&bit == 0 {
				col = color.RGBA{0, 0, 0, 255}
			}
			if f.Red[idx]&bit != 0 {
				col = color.RGBA{255, 0, 0, 255}
			}
			img.SetRGBA(x, y, col)
		}
	}
	return img
}
