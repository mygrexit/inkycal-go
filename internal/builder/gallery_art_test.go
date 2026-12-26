package builder

import (
	"fmt"
	"image"
	"image/color"
	"image/draw"
	"math"
	"strings"

	"golang.org/x/image/vector"

	"inkycal/internal/render"
)

// The pictures that the picture modules and Xkcd show in the gallery are painted here, so
// that the repo holds nobody else's work.

var (
	artWhite = color.Gray{255}
	artBlack = color.Gray{0}
	artRed   = color.RGBA{255, 0, 0, 255} // what the "bwr" palette calls red: not dithered
)

// sheet is a picture being painted. It is painted on as if it were 360 × 240; a higher one
// is stretched upwards, but its discs stay round.
type sheet struct {
	*image.RGBA
	sx, sy float64
}

func newSheet(w, h int) sheet {
	s := sheet{image.NewRGBA(image.Rect(0, 0, w, h)), float64(w) / 360, float64(h) / 240}
	draw.Draw(s.RGBA, s.Rect, image.White, image.Point{}, draw.Src)
	return s
}

// at is a point of the 360 × 240 sheet in the picture.
func (s sheet) at(x, y float64) (float32, float32) { return float32(x * s.sx), float32(y * s.sy) }

// fill paints the inside of a path: M, L, Q and C as in SVG, absolute, all separated by
// spaces.
func (s sheet) fill(path string, paint image.Image) {
	r := vector.NewRasterizer(s.Rect.Dx(), s.Rect.Dy())
	f := strings.Fields(path)
	for len(f) > 0 {
		var p [6]float64
		n := map[string]int{"M": 2, "L": 2, "Q": 4, "C": 6}[f[0]]
		if n == 0 {
			panic(fmt.Sprintf("path %q: unknown command %q", path, f[0]))
		}
		for i := range n {
			if _, err := fmt.Sscan(f[1+i], &p[i]); err != nil {
				panic(fmt.Sprintf("path %q: %v", path, err))
			}
		}
		x1, y1 := s.at(p[0], p[1])
		x2, y2 := s.at(p[2], p[3])
		x3, y3 := s.at(p[4], p[5])
		switch f[0] {
		case "M":
			r.ClosePath()
			r.MoveTo(x1, y1)
		case "L":
			r.LineTo(x1, y1)
		case "Q":
			r.QuadTo(x1, y1, x2, y2)
		case "C":
			r.CubeTo(x1, y1, x2, y2, x3, y3)
		}
		f = f[1+n:]
	}
	r.ClosePath()
	r.Draw(s.RGBA, s.Rect, paint, image.Point{})
}

func (s sheet) shape(path string, c color.Color) { s.fill(path, image.NewUniform(c)) }

// disc paints a circle from four Bézier curves.
func (s sheet) disc(x, y, r float64, c color.Color) {
	size := math.Sqrt(s.sx * s.sy)
	rx, ry := r*size/s.sx, r*size/s.sy
	kx, ky := rx*0.5523, ry*0.5523
	s.shape(fmt.Sprintf("M %g %g C %g %g %g %g %g %g C %g %g %g %g %g %g C %g %g %g %g %g %g C %g %g %g %g %g %g",
		x+rx, y, x+rx, y+ky, x+kx, y+ry, x, y+ry, x-kx, y+ry, x-rx, y+ky, x-rx, y, x-rx, y-ky, x-kx, y-ry, x, y-ry, x+kx, y-ry, x+rx, y-ky, x+rx, y), c)
}

// fade is a paint that goes from the grey a at y0 to b at y1.
func (s sheet) fade(y0, y1 float64, a, b int) image.Image {
	g := image.NewGray(s.Rect)
	for y := range s.Rect.Dy() {
		share := max(0, min(1, (float64(y)/s.sy-y0)/(y1-y0)))
		grey := color.Gray{uint8(float64(a) + share*float64(b-a))}
		draw.Draw(g, image.Rect(0, y, s.Rect.Dx(), y+1), image.NewUniform(grey), image.Point{}, draw.Src)
	}
	return g
}

// mountains are ridges that fade into the mist under a red sun, with firs in front.
func mountains(w, h int) image.Image {
	s := newSheet(w, h)
	s.fill("M 0 0 L 360 0 L 360 240 L 0 240", s.fade(0, 80, 215, 255))
	s.disc(236, 98, 34, artRed)
	s.fill("M 0 128 L 28 106 L 46 114 L 84 72 L 102 88 L 116 80 L 152 118 L 178 100 L 200 116 L 222 111 L 244 119 L 270 106 L 300 78 L 318 94 L 332 88 L 360 112 L 360 240 L 0 240", s.fade(72, 160, 150, 245))
	s.fill("M 0 146 L 34 128 L 62 146 L 104 116 L 128 134 L 146 128 L 190 160 L 224 142 L 250 152 L 292 122 L 322 144 L 360 126 L 360 240 L 0 240", s.fade(116, 196, 90, 235))
	s.fill("M 0 160 L 40 172 L 84 156 L 130 180 L 176 168 L 226 188 L 278 164 L 318 178 L 360 160 L 360 240 L 0 240", s.fade(156, 232, 40, 190))
	s.shape("M 0 206 Q 60 190 120 210 Q 190 230 250 214 Q 310 198 360 210 L 360 240 L 0 240", artBlack)
	for _, f := range [][3]float64{{16, 212, 62}, {44, 210, 46}, {68, 212, 70}, {96, 216, 40}, {262, 218, 32}, {286, 214, 48}, {312, 212, 74}, {340, 214, 56}} {
		s.fir(f[0], f[1], f[2])
	}
	return s.RGBA
}

// fir paints a black fir with its foot at (x, y).
func (s sheet) fir(x, y, h float64) {
	for i := range 4 {
		top := y - h + h*0.2*float64(i)
		half := h * (0.1 + 0.055*float64(i))
		s.shape(fmt.Sprintf("M %g %g L %g %g L %g %g", x, top, x+half, top+h*0.36, x-half, top+h*0.36), artBlack)
	}
	s.shape(fmt.Sprintf("M %g %g L %g %g L %g %g L %g %g", x-2, y-8, x+2, y-8, x+2, y+8, x-2, y+8), artBlack)
}

// sailingBoat is a boat with a red sail under summer clouds.
func sailingBoat(w, h int) image.Image {
	s := newSheet(w, h)
	s.fill("M 18 92 C 10 78 30 66 44 74 C 48 52 84 46 94 66 C 112 54 134 68 126 84 C 136 86 136 92 130 92", s.fade(56, 100, 255, 120))
	s.fill("M 262 62 C 258 50 274 44 282 48 C 288 32 314 32 318 46 C 332 40 346 50 338 62", s.fade(36, 70, 255, 120))
	s.fill("M 244 168 C 262 150 280 152 292 144 C 306 134 322 150 334 148 C 346 146 354 152 360 150 L 360 168", s.fade(140, 170, 120, 170))
	s.fill("M 0 166 L 360 166 L 360 240 L 0 240", s.fade(166, 240, 165, 20))
	for _, g := range [][3]float64{{20, 178, 40}, {82, 192, 26}, {272, 180, 52}, {312, 194, 30}, {250, 204, 34}, {30, 208, 44}, {104, 218, 60}, {196, 214, 36}, {300, 220, 46}, {226, 230, 30}, {8, 230, 40}} {
		s.wave(g[0], g[1], g[2])
	}
	s.shape("M 178 28 C 172 80 146 126 104 152 L 178 152", artBlack)
	s.fill("M 178 44 C 170 90 146 128 114 149 L 178 149", s.fade(40, 150, 255, 195))
	s.shape("M 188 22 C 226 66 246 110 250 152 L 188 152", artRed)
	s.shape("M 180 14 L 185 14 L 185 166 L 180 166", artBlack)
	s.shape("M 185 14 L 206 19 L 185 25", artRed)
	s.shape("M 102 158 L 270 158 C 264 178 250 190 232 192 L 138 192 C 120 188 108 176 102 158", artBlack)
	s.shape("M 112 164 L 262 164 L 259 169 L 115 169", artWhite)
	for _, g := range [][2]float64{{64, 122}, {84, 112}, {296, 96}} {
		s.gull(g[0], g[1])
	}
	s.shape("M 92 192 Q 112 182 132 191 Q 156 200 180 191 Q 204 182 228 191 Q 250 199 276 188 Q 262 204 228 202 Q 204 194 180 202 Q 156 210 132 202 Q 112 196 92 192", artWhite)
	return s.RGBA
}

// wave paints a white glint on the water from (x, y) to the right.
func (s sheet) wave(x, y, l float64) {
	s.shape(fmt.Sprintf("M %g %g Q %g %g %g %g Q %g %g %g %g", x, y, x+l/2, y-5, x+l, y, x+l/2, y-1, x, y), artWhite)
}

// gull paints a gull far away: two wings.
func (s sheet) gull(x, y float64) {
	s.shape(fmt.Sprintf("M %g %g Q %g %g %g %g Q %g %g %g %g Q %g %g %g %g Q %g %g %g %g",
		x-10, y-4, x-4, y-7, x, y, x+4, y-7, x+10, y-4, x+4, y-4, x, y+3, x-4, y-4, x-10, y-4), artBlack)
}

// windowCat is a cat on the window sill in front of the full moon.
func windowCat(w, h int) image.Image {
	s := newSheet(w, h)
	s.shape("M 0 0 L 360 0 L 360 192 L 0 192", artBlack)
	s.disc(184, 122, 78, artWhite)
	for _, p := range [][3]float64{{98, 34, 7}, {84, 132, 4}, {282, 66, 5}, {278, 150, 4}, {286, 22, 3}, {106, 78, 3}, {244, 26, 6}, {92, 168, 3}, {290, 112, 3}, {146, 20, 3}} {
		s.star(p[0], p[1], p[2])
	}
	// curtains with their folds, held by a black band
	s.shape("M 0 0 L 80 0 C 84 52 68 98 32 126 C 48 148 56 170 58 192 L 0 192", artRed)
	s.shape("M 360 0 L 296 0 C 292 52 304 98 332 126 C 318 148 310 170 308 192 L 360 192", artRed)
	s.shape("M 26 0 C 28 50 22 92 8 122 C 26 92 32 50 30 0", artBlack)
	s.shape("M 52 0 C 56 52 44 96 18 124 C 48 96 60 52 56 0", artBlack)
	s.shape("M 12 134 C 24 154 30 172 32 192 L 35 192 C 33 172 26 154 12 134", artBlack)
	s.shape("M 334 0 C 332 50 336 92 348 122 C 332 92 327 50 330 0", artBlack)
	s.shape("M 352 134 C 340 154 334 172 332 192 L 329 192 C 331 172 338 154 352 134", artBlack)
	s.shape("M 0 118 L 36 122 L 36 132 L 0 129", artBlack)
	s.shape("M 360 118 L 328 122 L 328 132 L 360 129", artBlack)
	// the sill
	s.shape("M 0 196 L 360 196 L 360 199 L 0 199", artBlack)
	s.shape("M 0 208 L 360 208 L 360 211 L 0 211", artBlack)
	// the cat, from behind
	s.shape("M 158 118 C 158 110 159 105 160 100 L 160 80 L 176 94 C 181 92 187 92 192 94 L 208 80 L 208 100 C 209 105 210 110 210 118 C 210 129 205 135 199 139 C 212 152 218 170 218 188 C 218 195 215 199 209 199 L 159 199 C 153 199 150 195 150 188 C 150 170 156 152 169 139 C 163 135 158 129 158 118", artBlack)
	s.shape("M 204 186 C 230 186 246 199 244 215 C 242 231 226 235 218 227 C 214 221 220 215 225 218 C 230 221 234 217 233 210 C 231 201 218 198 200 199", artBlack)
	return s.RGBA
}

// star paints a white star with four points.
func (s sheet) star(x, y, r float64) {
	k := r / 5
	s.shape(fmt.Sprintf("M %g %g L %g %g L %g %g L %g %g L %g %g L %g %g L %g %g L %g %g",
		x, y-r, x+k, y-k, x+r, y, x+k, y+k, x, y+r, x-k, y+k, x-r, y, x-k, y-k), artWhite)
}

// stickFigures is a comic of our own for Xkcd, drawn at the size the tile shows it in.
func stickFigures() image.Image {
	const w, h = 328, 194
	c := render.NewCanvas(w, h, render.FontRegular, 15)
	for i := range 2 {
		c.RoundedRect(i, i, w-2*i, h-2*i, 0, render.InkBlack)
	}
	line := func(points ...int) {
		for i := 2; i < len(points); i += 2 {
			c.Line(points[i-2], points[i-1], points[i], points[i+1], 3, render.InkBlack)
		}
	}
	figure := func(x int, arms ...int) {
		c.FillCircle(x, 110, 12, render.InkBlack)
		c.FillCircle(x, 110, 9, render.InkWhite)
		line(x, 122, x, 154)
		line(x-11, 184, x, 154, x+11, 184)
		line(arms...)
	}
	figure(92, 80, 148, 92, 128, 118, 136)
	figure(236, 226, 150, 236, 128, 246, 150)
	// the screen in the hand of the left one
	for i := range 3 {
		c.RoundedRect(118+i, 118+i, 42-2*i, 30-2*i, 0, render.InkBlack)
	}
	for i := range 3 {
		c.HLine(125, 152-6*i, 126+6*i, render.InkBlack)
	}
	say := render.Style{Font: render.FontRegular, Size: 15}
	c.Text(16, 26, "My new screen needs", say, render.InkBlack)
	c.Text(16, 44, "no power at all.", say, render.InkBlack)
	c.Text(188, 58, "What does it show?", say, render.InkBlack)
	c.Text(56, 84, "Last Tuesday.", say, render.InkBlack)
	return c.Preview()
}
