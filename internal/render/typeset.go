package render

import (
	"image"
	"strings"

	"golang.org/x/image/font"
	"golang.org/x/image/math/fixed"
)

// Style is one step of a typographic scale: a font at a pixel size.
type Style struct {
	Font FontID
	Size int
}

// Advance is the width the text occupies when set in st.
func (c *Canvas) Advance(s string, st Style) int {
	return font.MeasureString(c.face(st.Font, st.Size), s).Ceil()
}

// Ascent and descent of the style's font metrics, in pixels.
func (c *Canvas) Metrics(st Style) (ascent, descent int) {
	m := c.face(st.Font, st.Size).Metrics()
	return m.Ascent.Ceil(), m.Descent.Ceil()
}

// CapHeight is the inked height of "H" in st (digits share it in Noto).
func (c *Canvas) CapHeight(st Style) int {
	b, _ := font.BoundString(c.face(st.Font, st.Size), "H")
	return (b.Max.Y - b.Min.Y).Ceil()
}

// SizeForCap returns the font size whose capitals are about capPx tall (8–600).
func (c *Canvas) SizeForCap(id FontID, capPx int) int {
	size := 8
	for size < 600 && c.CapHeight(Style{Font: id, Size: size + 1}) <= capPx {
		size++
	}
	return size
}

// Text sets s with its baseline at y, starting at x, and returns the advance width.
func (c *Canvas) Text(x, y int, s string, st Style, ink Ink) int {
	face := c.face(st.Font, st.Size)
	imgs, col := c.layers(ink)
	for _, img := range imgs {
		d := font.Drawer{Dst: img, Src: image.NewUniform(col), Face: face, Dot: fixed.P(x, y)}
		d.DrawString(s)
	}
	return font.MeasureString(face, s).Ceil()
}

// TextRight sets s so that it ends at x.
func (c *Canvas) TextRight(x, y int, s string, st Style, ink Ink) {
	c.Text(x-c.Advance(s, st), y, s, st, ink)
}

// TextCenter sets s centred on x.
func (c *Canvas) TextCenter(x, y int, s string, st Style, ink Ink) {
	c.Text(x-c.Advance(s, st)/2, y, s, st, ink)
}

// Fit shortens s with "…" until it is at most maxW wide in st ("" if nothing fits).
func (c *Canvas) Fit(s string, st Style, maxW int) string {
	if c.Advance(s, st) <= maxW {
		return s
	}
	face := c.face(st.Font, st.Size)
	dots := font.MeasureString(face, "…")
	r := []rune(s)
	cut := -1 // r[:cut] is the longest beginning that fits with "…"; it never ends in a space
	// One pass over the widths of all beginnings (added up as MeasureString does):
	// measuring every cut anew takes minutes for a long text without spaces.
	var w fixed.Int26_6
	for i := range len(r) - 1 {
		if i > 0 {
			w += face.Kern(r[i-1], r[i])
		}
		adv, _ := face.GlyphAdvance(r[i])
		w += adv
		switch {
		case r[i] != ' ':
			if (w + face.Kern(r[i], '…') + dots).Ceil() <= maxW {
				cut = i + 1
			}
		case i == 0 && dots.Ceil() <= maxW:
			cut = 0
		}
	}
	if cut < 0 {
		return ""
	}
	return string(r[:cut]) + "…"
}

// FillRect paints the rectangle x..x+w-1, y..y+h-1.
func (c *Canvas) FillRect(x, y, w, h int, ink Ink) {
	for yy := y; yy < y+h; yy++ {
		c.HLine(x, x+w-1, yy, ink)
	}
}

// WrapStyle breaks text on whitespace into lines set in st: the first line at most
// first wide, the following ones rest. A word wider than its line is shortened with
// an ellipsis, so nothing is clipped mid-glyph.
func (c *Canvas) WrapStyle(text string, st Style, first, rest int) []string {
	var lines []string
	width := first
	cur := ""
	for word := range strings.FieldsSeq(text) {
		if cur == "" {
			cur = word
		} else if c.Advance(cur+" "+word, st) <= width {
			cur += " " + word
		} else {
			lines = append(lines, c.Fit(cur, st, width))
			cur, width = word, rest
		}
	}
	if cur != "" {
		lines = append(lines, c.Fit(cur, st, width))
	}
	return lines
}

// Clip keeps at most n lines and marks a cut with "…" on the last one kept.
func (c *Canvas) Clip(lines []string, n int, st Style, width int) []string {
	if len(lines) <= n {
		return lines
	}
	lines = lines[:max(0, n)]
	if n > 0 {
		lines[n-1] = c.Fit(lines[n-1]+" …", st, width)
	}
	return lines
}
