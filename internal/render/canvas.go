// Package render draws Inkycal module images on a two-layer (black + colour) canvas.
package render

import (
	"image"
	"image/color"

	"golang.org/x/image/font"
	"golang.org/x/image/font/opentype"
)

// InkThreshold: a pixel value <= InkThreshold counts as ink (same as Python's _optimize_im).
const InkThreshold = 220

// Ink selects the layer(s) a drawing operation affects.
type Ink int

const (
	InkBlack  Ink = iota // black layer only
	InkColour            // colour layer only (shown red)
	InkWhite             // white on both layers
)

type faceKey struct {
	id   FontID
	size int
}

// Canvas holds two greyscale layers; 255 is white (no ink).
type Canvas struct {
	W, H   int
	Black  *image.Gray
	Colour *image.Gray

	fontID   FontID
	fontSize int
	faces    map[faceKey]font.Face
	theme    *Theme // nil: the default fonts
}

// NewCanvas returns a white canvas using the given font as current font.
func NewCanvas(w, h int, id FontID, size int) *Canvas {
	return &Canvas{
		W: w, H: h,
		Black:  whiteLayer(w, h),
		Colour: whiteLayer(w, h),
		fontID: id, fontSize: size,
		faces: map[faceKey]font.Face{},
	}
}

func whiteLayer(w, h int) *image.Gray {
	img := image.NewGray(image.Rect(0, 0, w, h))
	fill(img.Pix, 255)
	return img
}

func fill(p []byte, v byte) {
	for i := range p {
		p[i] = v
	}
}

// SetFont changes the current font.
func (c *Canvas) SetFont(id FontID, size int) { c.fontID, c.fontSize = id, size }

// Font returns the current font.
func (c *Canvas) Font() (FontID, int) { return c.fontID, c.fontSize }

// face returns a cached face; faces are per canvas because they are not goroutine-safe.
func (c *Canvas) face(id FontID, size int) font.Face {
	k := faceKey{id, size}
	if f, ok := c.faces[k]; ok {
		return f
	}
	f := newFace(embeddedFont(fontFiles[id]), size)
	if tf := c.themedFont(id); tf != nil {
		f = &fallbackFace{primary: newFace(tf, size), fallback: f, font: tf, known: map[rune]bool{}}
	}
	c.faces[k] = f
	return f
}

func newFace(f *opentype.Font, size int) font.Face {
	face, err := opentype.NewFace(f, &opentype.FaceOptions{Size: float64(size), DPI: 72, Hinting: font.HintingNone})
	if err != nil {
		panic(err) // only fails for invalid options
	}
	return face
}

// layers returns the images an ink draws on and the colour to draw with.
func (c *Canvas) layers(ink Ink) ([]*image.Gray, color.Gray) {
	switch ink {
	case InkColour:
		return []*image.Gray{c.Colour}, color.Gray{Y: 0}
	case InkWhite:
		return []*image.Gray{c.Black, c.Colour}, color.Gray{Y: 255}
	default:
		return []*image.Gray{c.Black}, color.Gray{Y: 0}
	}
}

// Set inks one pixel; points outside the canvas are ignored.
func (c *Canvas) Set(x, y int, ink Ink) {
	if x < 0 || y < 0 || x >= c.W || y >= c.H {
		return
	}
	imgs, col := c.layers(ink)
	for _, img := range imgs {
		img.SetGray(x, y, col)
	}
}

// InkAt reports whether the pixel carries ink on the black and/or colour layer.
func (c *Canvas) InkAt(x, y int) (black, colour bool) {
	return c.Black.GrayAt(x, y).Y <= InkThreshold, c.Colour.GrayAt(x, y).Y <= InkThreshold
}

// Paste copies the ink (not the white background) of src to (x, y).
func (c *Canvas) Paste(src *Canvas, x, y int) {
	c.eachRow(src, x, y, func(dst, src []byte) {
		for i, v := range src {
			if v <= InkThreshold {
				dst[i] = v
			}
		}
	})
}

// PasteOpaque copies src including its paper, so white ink on a dark tile survives.
func (c *Canvas) PasteOpaque(src *Canvas, x, y int) {
	c.eachRow(src, x, y, func(dst, src []byte) { copy(dst, src) })
}

// eachRow hands put every row of src's two layers, placed at (x, y) and cut to the canvas.
// Pages are pasted together from whole tiles on every wake, so this works on rows, not pixels.
func (c *Canvas) eachRow(src *Canvas, x, y int, put func(dst, src []byte)) {
	left, right := max(0, -x), min(src.W, c.W-x)
	if left >= right {
		return
	}
	for sy := max(0, -y); sy < min(src.H, c.H-y); sy++ {
		to, from := (y+sy)*c.W+x+left, sy*src.W+left
		n := right - left
		put(c.Black.Pix[to:to+n], src.Black.Pix[from:from+n])
		put(c.Colour.Pix[to:to+n], src.Colour.Pix[from:from+n])
	}
}
