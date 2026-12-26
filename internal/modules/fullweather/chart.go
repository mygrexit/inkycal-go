package fullweather

import (
	"cmp"
	"math"
	"slices"
	"strconv"
	"time"

	"inkycal/internal/forecast"
	"inkycal/internal/render"
	"inkycal/internal/timefmt"
)

// chart is the plot of the coming hours: its place on the canvas and its scales.
type chart struct {
	c       *render.Canvas
	u       func(float64) int // a length of the design at the view's scale
	samples []sample          // the observation, then the forecasts
	tick    render.Style      // degrees, millimetres and hours
	tickCap int

	left, right, top, bottom int     // the area of the curve
	lo, hi, step             float64 // temperature axis and its grid
	rainTop                  float64 // top of the precipitation axis, mm
}

// drawChart plots the temperature (line) and precipitation (light bars) from now
// over the coming hours; the observation is the red dot at the left end.
func drawChart(c *render.Canvas, v view, x, y, w, h int, s float64) {
	u := func(f float64) int { return px(f, s) }
	samples := append([]sample{v.Now}, v.Samples...)
	if len(samples) < 2 || h < u(80) {
		return
	}
	bc := bodyCap(c)
	tick := capStyle(c, render.FontRegular, max(u(15), bc*4/5))
	weekday := capStyle(c, render.FontDefault, max(u(17), bc))
	p := &chart{c: c, u: u, samples: samples, tick: tick, tickCap: c.CapHeight(tick)}

	p.top = y + u(12)
	p.bottom = y + h - (u(12) + p.tickCap + u(14) + c.CapHeight(weekday) + u(4))
	if v.MinMax { // room for the labels above and below the curve
		p.top += p.tickCap + u(10)
		p.bottom -= p.tickCap + u(10)
	}
	if p.bottom-p.top < u(40) { // a big font in a small module leaves no room for a readable chart
		return
	}
	p.setScales(v.Fahrenheit)

	labW := 0
	for t := p.lo; t <= p.hi+p.step/2; t += p.step {
		labW = max(labW, c.Advance(forecast.Degrees(t), tick))
	}
	rain := strconv.Itoa(int(p.rainTop)) + " mm"
	p.left = x + labW + u(12)
	p.right = x + w - c.Advance(rain, tick) - u(12)
	if p.right-p.left < u(100) {
		return
	}

	p.drawGrid()
	c.TextRight(x+w, p.top+p.tickCap/2, rain, tick, render.InkBlack)
	p.drawRain()
	p.drawTimes(v, x+w, weekday)
	p.drawCurve()
	if v.MinMax {
		p.labelExtremes()
	}
}

// setScales fits the axes to the samples; the plot's height is known by then.
func (p *chart) setScales(fahrenheit bool) {
	lo, hi, rain := math.Inf(1), math.Inf(-1), 0.0
	for _, s := range p.samples {
		lo, hi, rain = min(lo, s.Temp), max(hi, s.Temp), max(rain, s.Precip)
	}
	p.step = tempStep(lo, hi, fahrenheit, max(2, (p.bottom-p.top)/p.u(44)))
	p.lo, p.hi = math.Floor(lo/p.step)*p.step, math.Ceil(hi/p.step)*p.step
	if p.hi-p.lo < p.step {
		p.hi += p.step
	}
	p.rainTop = precipScale(rain)
}

// span is the time from the left to the right end.
func (p *chart) span() (from, to time.Time) {
	return p.samples[0].Time, p.samples[len(p.samples)-1].Time
}

func (p *chart) x(t time.Time) int {
	from, to := p.span()
	return p.left + int(float64(p.right-p.left)*float64(t.Sub(from))/float64(to.Sub(from)))
}

func (p *chart) y(temp float64) int {
	return p.bottom - int(float64(p.bottom-p.top)*(temp-p.lo)/(p.hi-p.lo))
}

// drawGrid draws dotted lines with their temperature on the left.
func (p *chart) drawGrid() {
	for t := p.lo; t <= p.hi+p.step/2; t += p.step {
		y := p.y(t)
		p.c.TextRight(p.left-p.u(12), y+p.tickCap/2, forecast.Degrees(t), p.tick, render.InkBlack)
		if t > p.lo {
			dotted(p.c, p.left, p.right, y, max(4, p.u(5)))
		}
	}
}

// drawRain draws light bars over the three hours each amount covers.
func (p *chart) drawRain() {
	for _, s := range p.samples[1:] {
		if s.Precip <= 0 {
			continue
		}
		x0, x1 := p.x(s.Time.Add(-3*time.Hour)), p.x(s.Time)
		inset := max(1, (x1-x0)/8)
		height := int(float64(p.bottom-p.top) * min(s.Precip, p.rainTop) / p.rainTop)
		shade(p.c, max(p.left, x0+inset), p.bottom-max(2, height), x1-inset, p.bottom)
	}
}

// drawTimes draws the time axis: a tick every three hours with a label every six, dotted
// separators at midnight and the weekdays centred in their span. Labels end before maxX.
func (p *chart) drawTimes(v view, maxX int, weekday render.Style) {
	c, u := p.c, p.u
	from, to := p.span()
	rowHour := p.bottom + u(12) + p.tickCap
	rowDay := rowHour + u(14) + c.CapHeight(weekday)
	hourFmt := "H"
	if v.Hour12 {
		hourFmt = "h a"
	}
	labelEnd := math.MinInt // of the last hour written
	// Start at a local full hour: Truncate works on absolute time and would put
	// ticks at :30 in zones like Asia/Kolkata.
	year, month, day := from.Date()
	first := time.Date(year, month, day, from.Hour(), 0, 0, 0, from.Location()).Add(time.Hour)
	for t := first; !t.After(to); t = t.Add(time.Hour) {
		if t.Hour()%3 != 0 {
			continue
		}
		x := p.x(t)
		if t.Hour() == 0 {
			dottedV(c, x, p.top, rowDay, max(4, u(5)))
			continue
		}
		c.VLine(x, p.bottom, p.bottom+u(5), render.InkBlack)
		if t.Hour()%6 != 0 {
			continue
		}
		label := timefmt.Format(t, hourFmt, "en")
		half := c.Advance(label, p.tick) / 2
		if x-half > labelEnd+u(8) && x+half <= maxX {
			c.TextCenter(x, rowHour, label, p.tick, render.InkBlack)
			labelEnd = x + half
		}
	}
	for d := timefmt.Day(from, 0); d.Before(to); d = timefmt.Day(d, 1) {
		x0, x1 := max(p.left, p.x(d)), min(p.right, p.x(timefmt.Day(d, 1)))
		label := timefmt.Format(d, "dddd", v.Lang)
		if c.Advance(label, weekday)+u(16) > x1-x0 {
			label = timefmt.Format(d, "ddd", v.Lang)
		}
		if c.Advance(label, weekday)+u(8) <= x1-x0 {
			c.TextCenter((x0+x1)/2, rowDay, label, weekday, render.InkBlack)
		}
	}
	c.HLine(p.left, p.right, p.bottom, render.InkBlack)
}

// drawCurve draws the temperature line, then the observation on top.
func (p *chart) drawCurve() {
	width := 2*max(1, p.u(1.6)) + 1
	for i, b := range p.samples[1:] {
		a := p.samples[i]
		p.c.Line(p.x(a.Time), p.y(a.Temp), p.x(b.Time), p.y(b.Temp), width, render.InkBlack)
	}
	now := p.samples[0]
	p.c.FillCircle(p.x(now.Time), p.y(now.Temp), p.u(9), render.InkWhite)
	p.c.FillCircle(p.x(now.Time), p.y(now.Temp), p.u(6.5), render.InkColour)
}

// labelExtremes writes the highest temperature above the curve and the lowest below it.
func (p *chart) labelExtremes() {
	label := func(s sample, dy int) {
		text := forecast.Degrees(s.Temp)
		half := p.c.Advance(text, p.tick) / 2
		p.c.TextCenter(clamp(p.x(s.Time), p.left+half, p.right-half), p.y(s.Temp)+dy, text, p.tick, render.InkBlack)
	}
	byTemp := func(a, b sample) int { return cmp.Compare(a.Temp, b.Temp) }
	warmest, coldest := slices.MaxFunc(p.samples, byTemp), slices.MinFunc(p.samples, byTemp)
	label(warmest, -p.u(12))
	if coldest.Temp < warmest.Temp {
		label(coldest, p.u(12)+p.tickCap)
	}
}

// tempStep picks the grid step: upstream's 3° (5 °F), coarser if the lines would
// crowd, finer if there would be fewer than three intervals.
func tempStep(lo, hi float64, fahrenheit bool, maxTicks int) float64 {
	steps := []float64{1, 2, 3, 5, 10, 20, 50}
	i := 2
	if fahrenheit {
		i = 3
	}
	n := func(st float64) int { return int(math.Ceil(hi/st) - math.Floor(lo/st)) }
	for i < len(steps)-1 && n(steps[i]) > maxTicks {
		i++
	}
	for i > 0 && n(steps[i]) < 3 && n(steps[i-1]) <= maxTicks {
		i--
	}
	return steps[i]
}

// precipScale is the top of the precipitation axis in mm per 3 hours: at least
// 5 mm, so a drizzle stays a low bar.
func precipScale(maxMM float64) float64 {
	for _, s := range []float64{5, 10, 20, 50, 100} {
		if maxMM <= s {
			return s
		}
	}
	return math.Ceil(maxMM/100) * 100
}

func dotted(c *render.Canvas, x0, x1, y, step int) {
	for x := x0; x <= x1; x += step {
		c.Set(x, y, render.InkBlack)
	}
}

func dottedV(c *render.Canvas, x, y0, y1, step int) {
	for y := y0; y <= y1; y += step {
		c.Set(x, y, render.InkBlack)
	}
}

// shade fills a box with a sparse dot pattern (a light grey on e-paper) and a
// solid top edge so the amount stays readable.
func shade(c *render.Canvas, x0, y0, x1, y1 int) {
	if x1 <= x0 {
		return
	}
	for y := y0; y < y1; y++ {
		for x := x0; x < x1; x++ {
			if (x+y)%2 == 0 && y%2 == 0 {
				c.Set(x, y, render.InkBlack)
			}
		}
	}
	c.HLine(x0, x1-1, y0, render.InkBlack)
	c.HLine(x0, x1-1, y0+1, render.InkBlack)
}
