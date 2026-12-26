package render

// Part is one module image and its section on the page.
type Part struct {
	Img        *Canvas
	X, Y, W, H int
	Inks       *InkMap // own colours: the section gets its paper, the image is pasted opaque
}

// Layout holds the page-level options of Assemble.
type Layout struct {
	Border     bool // rounded border around every module
	Dividers   bool // hairlines between sections, as long as the module image
	Info       string
	InfoHeight int // bottom pixels for the info line; 0 = none
}

// Assemble puts each image in the middle of its section and writes the info line into the
// bottom InfoHeight pixels. Dividers run along the top and left edge of every section not
// touching the page edge.
func Assemble(w, h int, parts []Part, l Layout) *Canvas {
	out := NewCanvas(w, h, FontDefault, 14)
	for _, p := range parts {
		if l.Border {
			p.Img.RoundedRect(1, 1, p.Img.W-2, p.Img.H-2, 5, InkBlack)
		}
		x := p.X + (p.W-p.Img.W)/2
		y := p.Y + (p.H-p.Img.H)/2
		if p.Inks == nil || *p.Inks == DefaultInks {
			out.Paste(p.Img, x, y)
		} else {
			out.fillSection(p.X, p.Y, p.W, p.H, p.Inks)
			out.PasteOpaque(p.Img, x, y) // with its paper, so white ink stays visible
		}
		if !l.Dividers {
			continue
		}
		if p.Y > 0 {
			out.HLine(x, x+p.Img.W-1, p.Y, InkBlack)
		}
		if p.X > 0 {
			out.VLine(p.X, y, y+p.Img.H-1, InkBlack)
		}
	}
	if l.InfoHeight > 0 && l.Info != "" {
		out.Write(0, h-l.InfoHeight, w, l.InfoHeight, l.Info, TextOpts{})
	}
	return out
}
