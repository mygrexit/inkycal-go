// Package agenda lists upcoming iCalendar events grouped by day (port of inkycal_agenda.py).
package agenda

import (
	"cmp"
	"context"
	"slices"
	"time"

	"inkycal/internal/config"
	"inkycal/internal/ical"
	"inkycal/internal/modules"
	"inkycal/internal/render"
	"inkycal/internal/timefmt"
)

type settings struct {
	ICalURLs   config.StringList `json:"ical_urls"`
	ICalFiles  config.StringList `json:"ical_files"`
	DateFormat string            `json:"date_format"`
	TimeFormat string            `json:"time_format"`
	Columns    config.FlexInt    `json:"columns"`
}

type Agenda struct {
	common config.Common
	s      settings
}

// Def builds Agenda; defaults match the Python module.
var Def = modules.Define(Meta, func(c config.Common, s settings) (modules.Module, error) {
	s.DateFormat = cmp.Or(s.DateFormat, "ddd D MMM")
	s.TimeFormat = cmp.Or(s.TimeFormat, "HH:mm")
	s.Columns = cmp.Or(s.Columns, 1)
	if s.Columns < 1 || s.Columns > 2 {
		return nil, modules.Bad("columns must be 1 or 2, got %d", s.Columns)
	}
	return &Agenda{common: c, s: s}, nil
})

type item struct {
	isDate bool
	title  string
	start  time.Time
	allDay bool
}

// buildItems merges one header per day with the events; events that started before today
// sort under today's header, headers come before events of the same time.
func buildItems(today time.Time, days int, events []ical.Event, dateFmt, lang string) []item {
	var items []item
	for i := range days {
		d := timefmt.Day(today, i)
		items = append(items, item{isDate: true, title: timefmt.Format(d, dateFmt, lang), start: d})
	}
	for _, e := range events {
		items = append(items, item{title: e.Title, start: e.Start, allDay: e.AllDay})
	}
	key := func(it item) time.Time {
		if it.start.Before(today) {
			return today
		}
		return it.start
	}
	// Stable, so a header stays in front of the events of its time.
	slices.SortStableFunc(items, func(a, b item) int { return key(a).Compare(key(b)) })
	return items
}

type row struct {
	item
	lines []string // an event's title, wrapped
	col   int
	y, h  int
}

// layout places items into columns: a date header is never left alone at the bottom of a
// column, and a column that starts with an event repeats the current date header.
func layout(items []item, cv *render.Canvas, lh, colH, cols, titleWidth int) []row {
	var st render.Style
	st.Font, st.Size = cv.Font()
	// A title may fill a column below its date but not more: a longer one would fit
	// nowhere and end the list.
	most := max(1, colH/lh-1)
	wrap := func(it item) []string {
		if it.isDate {
			return nil
		}
		return cv.Clip(cv.Wrap(it.title, titleWidth), most, st, titleWidth)
	}
	height := func(lines []string) int { return max(1, len(lines)) * lh }
	var rows []row
	col, y := 0, 0
	lastDate := ""
	for i, it := range items {
		lines := wrap(it)
		h := height(lines)
		force := it.isDate && y > 0 && i+1 < len(items) && !items[i+1].isDate && y+h+height(wrap(items[i+1])) > colH
		if force || y+h > colH {
			col++
			y = 0
			if col >= cols {
				break
			}
			if !it.isDate && lastDate != "" {
				rows = append(rows, row{item: item{isDate: true, title: lastDate}, col: col, h: lh})
				y = lh
			}
		}
		if it.isDate {
			lastDate = it.title
		}
		rows = append(rows, row{item: it, lines: lines, col: col, y: y, h: h})
		y += h
	}
	return rows
}

func (a *Agenda) Generate(ctx context.Context, env *modules.Env) (*render.Canvas, error) {
	w, h := a.common.InnerSize()
	lang := a.common.Language
	cv := env.Canvas(w, h, render.FontDefault, int(a.common.FontSize))
	lh := cv.LineHeight() + 1
	cols := int(a.s.Columns)
	gutter := 0
	if cols > 1 {
		gutter = 10
	}
	colW := (w - (cols-1)*gutter) / cols
	days := (h / lh) * cols

	today := timefmt.Day(env.Now, 0)
	events, stale, err := ical.Load(ctx, env.Fetch, a.s.ICalURLs, a.s.ICalFiles, today, timefmt.Day(today, days), env.Loc)
	if err != nil {
		return nil, err
	}
	env.Stale = stale

	items := buildItems(today, days, events, a.s.DateFormat, lang)
	dateWidth := 0
	for _, it := range items {
		if it.isDate {
			dateWidth = max(dateWidth, cv.TextWidth(it.title))
		}
	}
	dateWidth = min(dateWidth, colW)
	timeWidth := 0
	for _, e := range events {
		timeWidth = max(timeWidth, cv.TextWidth(timefmt.Format(e.Start, a.s.TimeFormat, lang)))
	}
	timeWidth += 10
	xTime := dateWidth / 3
	xEvent := xTime + timeWidth
	const bullet = " • "
	bulletWidth := cv.TextWidth(bullet)
	titleWidth := colW - xEvent - bulletWidth

	left := render.TextOpts{Align: render.AlignLeft}
	for _, r := range layout(items, cv, lh, h, cols, titleWidth) {
		x0 := r.col * (colW + gutter)
		if r.isDate {
			cv.HLine(x0, x0+colW-1, r.y, render.InkColour)
			cv.Write(x0, r.y, dateWidth, r.h, r.title, left)
			continue
		}
		if r.allDay {
			cv.Icon(x0+xTime+timeWidth-lh, r.y, lh, lh, "", render.FontMaterial, render.InkBlack, 0.8)
		} else {
			cv.Write(x0+xTime, r.y, timeWidth, lh, timefmt.Format(r.start, a.s.TimeFormat, lang), render.TextOpts{Align: render.AlignRight})
		}
		cv.Write(x0+xEvent, r.y, bulletWidth, lh, bullet, left)
		// Line by line: Write spaces the lines of one text wider than the lh the row reserves.
		for i, line := range r.lines {
			cv.Write(x0+xEvent+bulletWidth, r.y+i*lh, titleWidth, lh, line, left)
		}
	}
	return cv, nil
}
