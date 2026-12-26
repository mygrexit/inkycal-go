package calendar

import (
	"slices"
	"strings"
	"time"

	"inkycal/internal/i18n"
	"inkycal/internal/ical"
	"inkycal/internal/modules"
	"inkycal/internal/timefmt"
)

type eventRow struct {
	Day    time.Time // start date (local midnight)
	Date   string
	Time   string
	Title  string
	Label  string // calendar name(s), drawn in colour after the title
	AllDay bool
	Today  bool // runs on today's date: framed together with the other ones
}

// labeledEvent is an event with the name of the calendar(s) it came from.
type labeledEvent struct {
	ical.Event
	Label string
}

// mergeSources names each event's calendar(s), see calendarNames. With dedupe, identical
// events from several calendars (same title, start and end) appear once.
func mergeSources(events []ical.Event, labels []string, dedupe bool, lang string) []labeledEvent {
	type key struct {
		title      string
		start, end int64
		allDay     bool
	}
	out := make([]labeledEvent, 0, len(events))
	sources := map[key][]int{}
	index := map[key]int{}
	for _, e := range events {
		k := key{strings.ToLower(strings.TrimSpace(e.Title)), e.Start.UnixNano(), e.End.UnixNano(), e.AllDay}
		if i, ok := index[k]; ok && dedupe {
			sources[k] = append(sources[k], e.Source)
			out[i].Label = calendarNames(sources[k], labels, lang)
			continue
		}
		index[k] = len(out)
		sources[k] = []int{e.Source}
		out = append(out, labeledEvent{Event: e, Label: calendarNames(sources[k], labels, lang)})
	}
	return out
}

// calendarNames joins the names of the calendars srcs (labels[i] is the name of calendar i)
// with "+"; when only two have a name and both are meant, that is "beide"/"both".
func calendarNames(srcs []int, labels []string, lang string) string {
	var names []string
	for i, label := range labels {
		if slices.Contains(srcs, i) {
			names = append(names, label)
		}
	}
	if len(labels) == 2 && len(names) == 2 {
		return i18n.T(lang, "both")
	}
	return strings.Join(names, "+")
}

// eventDays returns the days of (year, month) touched by an event.
// End is exclusive (an all-day event ending at the next midnight marks one day)
// and only days of the shown month count — Python marked both wrongly.
func eventDays(events []ical.Event, year int, month time.Month, loc *time.Location) map[int]bool {
	days := map[int]bool{}
	for _, e := range events {
		start := e.Start.In(loc)
		last := start
		if e.End.After(e.Start) {
			last = e.End.In(loc).Add(-time.Nanosecond)
		}
		for d := timefmt.Day(start, 0); !d.After(last); d = timefmt.Day(d, 1) {
			if d.Year() == year && d.Month() == month {
				days[d.Day()] = true
			}
		}
	}
	return days
}

// dateFormat prepends the weekday ("Sa, 24. Okt") when weekday_prefix is on.
func dateFormat(base string, weekdayPrefix bool) string {
	if weekdayPrefix {
		return "ddd, " + base
	}
	return base
}

// clockRange is "10:00–11:00"; a timed event reaching beyond the day it is listed
// under names the other day: "Fri 08:00–12:00" (still running), "10:00–Sun 18:00".
func clockRange(e ical.Event, shown time.Time, timeFmt, lang string) string {
	loc := shown.Location()
	at := func(t time.Time) string {
		s := timefmt.Format(t, timeFmt, lang)
		switch days := modules.DayNumber(t) - modules.DayNumber(shown); {
		case days == 0:
			return s
		case -7 < days && days < 7:
			return timefmt.Format(t, "ddd", lang) + " " + s
		case i18n.German(lang):
			return timefmt.Format(t, "D. MMM", lang) + " " + s
		}
		return timefmt.Format(t, "D MMM", lang) + " " + s
	}
	start := e.Start.In(loc)
	if !e.End.After(e.Start) {
		return at(start)
	}
	end := e.End.In(loc)
	if modules.DayNumber(end.Add(-time.Nanosecond)) == modules.DayNumber(shown) { // ends at midnight after the listed day
		return at(start) + "–" + timefmt.Format(end, timeFmt, lang)
	}
	return at(start) + "–" + at(end)
}

// buildEventRows lists events that have not ended and start within four weeks,
// sorted by start. Today marks events running on today's date.
func buildEventRows(events []labeledEvent, now time.Time, dateFmt, timeFmt, lang string) []eventRow {
	loc := now.Location()
	horizon := now.AddDate(0, 0, 28)
	todayStart := timefmt.Day(now, 0)
	tomorrow := timefmt.Day(now, 1)
	var upcoming []labeledEvent
	for _, e := range events {
		if e.End.After(now) && e.Start.Before(horizon) {
			upcoming = append(upcoming, e)
		}
	}
	slices.SortStableFunc(upcoming, func(a, b labeledEvent) int { return a.Start.Compare(b.Start) })
	rows := make([]eventRow, 0, len(upcoming))
	for _, e := range upcoming {
		start := e.Start.In(loc)
		title := e.Title
		if days := modules.DayNumber(e.End.In(loc)) - modules.DayNumber(start); e.AllDay && days > 1 {
			title += " " + i18n.T(lang, "span_days", days)
		}
		// An event that started on an earlier day and is still running belongs to today.
		shown := start
		if start.Before(todayStart) {
			shown = todayStart
		}
		rows = append(rows, eventRow{
			Day:    timefmt.Day(shown, 0),
			Date:   timefmt.Format(shown, dateFmt, lang),
			Time:   clockRange(e.Event, shown, timeFmt, lang),
			Title:  title,
			Label:  e.Label,
			AllDay: e.AllDay,
			Today:  e.Start.Before(tomorrow) && e.End.After(todayStart),
		})
	}
	return rows
}
