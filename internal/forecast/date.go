package forecast

import (
	"time"

	"inkycal/internal/render"
	"inkycal/internal/timefmt"
)

// DrawDate draws the date at the left of a weather view like a tear-off calendar leaf, from
// y0 down: the day's number in red, below it the weekday and the month. The design is 222 px
// high; px scales its lengths to the view.
func DrawDate(c *render.Canvas, y0 int, px func(float64) int, date time.Time, lang string) {
	number := render.Style{Font: render.FontDisplay, Size: c.SizeForCap(render.FontDisplay, px(118))}
	c.Text(-px(4), y0+px(118), timefmt.Format(date, "D", lang), number, render.InkColour)
	weekday := render.Style{Font: render.FontDisplay, Size: px(38)}
	c.Text(0, y0+px(178), timefmt.Format(date, "dddd", lang), weekday, render.InkBlack)
	month := render.Style{Font: render.FontRegular, Size: px(27)}
	c.Text(0, y0+px(222), timefmt.Format(date, "MMMM YYYY", lang), month, render.InkBlack)
}
