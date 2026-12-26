package fullweather

import (
	"math"

	"inkycal/internal/forecast"
	"inkycal/internal/render"
)

// Weather Icons glyphs beyond the ones in package forecast.
const (
	glyphRaindrop = ""
	glyphHumidity = ""
	glyphUV       = "" // wi-hot
)

// Design heights (px at scale 1, i.e. a 904 px wide module).
const (
	headerH  = 230.0 // tear-off date and current conditions
	gapH     = 18.0  // whitespace above and below a hairline
	chartMin = 220.0
	daysH    = 196.0 // one row of day columns
	dateRowH = 26.0  // the date line under the weekday, dropped when space is short
)

// draw lays out the view in three bands separated by hairlines:
//
//	13          ☁  14°        ≋ 3–7 m/s
//	Dienstag       gefühlt 12°  ⸙ 0,4 mm
//	Oktober 2026  Leichter Regen   ◌ 82 %
//	──────────────────────────────────────────
//	15° ┆    ╱‾‾╲          ┆      ╱‾╲         5 mm
//	 9° ●───╱    ╲____     ┆ ____╱   ╲___
//	      ▒▒          ▒▒▒  ┆     ▒▒
//	     12   18        Mi  6   12   18
//	──────────────────────────────────────────
//	Heute   Mi     Do     Fr     Sa
//	  ☂     ☁      ☀      ☀      ☁
//	14° 8° 13° 7° ...
//
// Shorter areas drop the chart, then the day columns; everything scales with the
// width (904 px = 1) or, if that does not fit, with the height.
func draw(c *render.Canvas, v view) {
	w, h := float64(c.W), float64(c.H)
	u := w / 904
	switch {
	case h >= 520*u:
		s := min(u, h/(headerH+4*gapH+chartMin+daysH))
		drawHeader(c, v, 0, s)
		y := px(headerH+gapH, s)
		c.HLine(0, c.W-1, y, render.InkBlack)
		y += px(gapH, s)
		rest := c.H - y
		dayMin := daysH
		if s < u { // height-limited: the day row gives up its date line first
			dayMin -= dateRowH
		}
		dh := clamp(int(float64(rest)*0.36), px(dayMin, s), px(1.5*daysH, s))
		ch := rest - dh - 2*px(gapH, s)
		drawChart(c, v, 0, y, c.W, ch, s)
		y += ch + px(gapH, s)
		c.HLine(0, c.W-1, y, render.InkBlack)
		y += px(gapH, s)
		drawDays(c, v, 0, y, c.W, c.H-y, s)
	case h >= 330*u:
		s := min(u, h/(headerH+2*gapH+daysH))
		drawHeader(c, v, 0, s)
		y := px(headerH+gapH, s)
		c.HLine(0, c.W-1, y, render.InkBlack)
		y += px(gapH, s)
		drawDays(c, v, 0, y, c.W, c.H-y, s)
	default:
		s := min(u, h/(headerH+6))
		drawHeader(c, v, (c.H-px(headerH, s))/2, s)
	}
}

func px(f, s float64) int { return int(math.Round(f * s)) }

func clamp(v, lo, hi int) int { return max(lo, min(v, hi)) }

func capStyle(c *render.Canvas, font render.FontID, capPx int) render.Style {
	return render.Style{Font: font, Size: c.SizeForCap(font, max(capPx, 4))}
}

// drawHeader draws the tear-off date, the current conditions next to it and a column of
// details on the right.
func drawHeader(c *render.Canvas, v view, y0 int, s float64) {
	u := func(f float64) int { return px(f, s) }
	forecast.DrawDate(c, y0, u, v.Date, v.Lang)

	// Details column, right-aligned block: wind, rain, humidity, UV.
	colX := c.W - u(210)
	small := capStyle(c, render.FontDefault, u(19))
	type row struct {
		glyph, text string
		ink         render.Ink
	}
	rows := []row{
		{forecast.GlyphWind, v.Wind, inkIf(v.WindStrong)},
		{glyphRaindrop, v.Precip, render.InkBlack},
		{glyphHumidity, v.Humidity, render.InkBlack},
	}
	if v.UV != "" {
		rows = append(rows, row{glyphUV, v.UV, inkIf(v.UVHigh)})
	}
	for i, r := range rows {
		base := y0 + u(34+44*float64(i))
		c.Icon(colX, base-u(30), u(40), u(38), r.glyph, render.FontWeather, render.InkBlack, 0.9)
		tx := colX + u(54)
		c.Text(tx, base, c.Fit(r.text, small, c.W-tx), small, r.ink)
	}

	// Current conditions.
	x0 := u(300)
	c.Icon(x0, y0, u(124), u(124), forecast.Glyph(v.Icon), render.FontWeather, render.InkBlack, 0.95)
	xt := x0 + u(146)
	big := capStyle(c, render.FontBold, u(50))
	c.Text(xt, y0+u(62), v.Temp, big, render.InkBlack)
	feels := capStyle(c, render.FontRegular, u(19))
	c.Text(xt, y0+u(104), c.Fit(v.FeelsLike, feels, colX-u(16)-xt), feels, render.InkBlack)

	desc := capStyle(c, render.FontDefault, u(21))
	c.Text(x0, y0+u(178), c.Fit(v.Description, desc, colX-u(16)-x0), desc, render.InkBlack)
	if v.Sunrise != "" {
		sun := capStyle(c, render.FontRegular, u(18))
		base := y0 + u(222)
		x := x0
		for _, p := range [][2]string{{forecast.GlyphSunrise, v.Sunrise}, {forecast.GlyphSunset, v.Sunset}} {
			c.Icon(x, base-u(28), u(36), u(34), p[0], render.FontWeather, render.InkBlack, 0.95)
			x += u(44)
			x += c.Text(x, base, p[1], sun, render.InkBlack) + u(26)
		}
	}
}

// bodyCap is the cap height of the configured body font size: the floor for small
// labels in the chart and day row, so a narrow module stays readable.
func bodyCap(c *render.Canvas) int {
	_, size := c.Font()
	return c.CapHeight(render.Style{Font: render.FontRegular, Size: size})
}

func inkIf(red bool) render.Ink {
	if red {
		return render.InkColour
	}
	return render.InkBlack
}

// drawDays draws one centred column per day: weekday, date, icon, high and low,
// and the day's precipitation when there is some. Today's label is red.
func drawDays(c *render.Canvas, v view, x, y, w, h int, s float64) {
	n := min(len(v.Days), max(1, w/max(1, px(130, s))))
	if n == 0 {
		return
	}
	colW := w / n
	design, dateH := daysH, dateRowH
	if float64(h) < 0.98*daysH*s {
		design, dateH = daysH-dateRowH, 0
	}
	ds := min(float64(h)/design, s*1.3, float64(colW)/150)
	u := func(f float64) int { return px(f, ds) }
	y += max(0, (h-u(design))/2)

	bc := bodyCap(c)
	label := capStyle(c, render.FontDefault, max(u(21), bc))
	date := capStyle(c, render.FontRegular, max(u(15), bc*4/5))
	hiSt := capStyle(c, render.FontBold, u(25))
	loSt := capStyle(c, render.FontRegular, u(21))
	rain := capStyle(c, render.FontRegular, max(u(15), bc*4/5))
	for i, d := range v.Days[:n] {
		cx := x + i*colW + colW/2
		c.TextCenter(cx, y+u(22), c.Fit(d.Label, label, colW-u(8)), label, inkIf(d.Today))
		if dateH > 0 {
			c.TextCenter(cx, y+u(48), c.Fit(d.Date, date, colW-u(8)), date, render.InkBlack)
		}
		y := y - u(dateRowH-dateH)
		c.Icon(cx-u(40), y+u(60), u(80), u(66), forecast.Glyph(d.Icon), render.FontWeather, render.InkBlack, 0.92)
		hw, gap, lw := c.Advance(d.Hi, hiSt), u(12), c.Advance(d.Lo, loSt)
		hx := cx - (hw+gap+lw)/2
		c.Text(hx, y+u(160), d.Hi, hiSt, render.InkBlack)
		c.Text(hx+hw+gap, y+u(160), d.Lo, loSt, render.InkBlack)
		if d.Precip != "" {
			iw := u(22)
			tw := c.Advance(d.Precip, rain)
			rx := cx - (iw+u(4)+tw)/2
			c.Icon(rx, y+u(172), iw, u(22), glyphRaindrop, render.FontWeather, render.InkBlack, 0.9)
			c.Text(rx+iw+u(4), y+u(190), d.Precip, rain, render.InkBlack)
		}
	}
}
