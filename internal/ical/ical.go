// Package ical loads iCalendar feeds/files (RFC 5545) and expands recurring events.
// Parsing is our own (small, tolerant like Python's icalendar); recurrence rules are
// expanded with rrule-go, a port of the dateutil code Python's Inkycal relies on.
package ical

import (
	"io"
	"log/slog"
	"sort"
	"time"

	"inkycal/internal/timefmt"
)

type Event struct {
	Title      string
	Start, End time.Time // in the requested location; End is exclusive
	AllDay     bool
	Source     int // index of the calendar it came from: URLs first, then files
}

// Parse returns events overlapping [from, to), sorted by start.
func Parse(r io.Reader, from, to time.Time, loc *time.Location) ([]Event, error) {
	vevents, err := parseEvents(r, loc)
	if err != nil {
		return nil, err
	}
	// Overrides (RECURRENCE-ID) replace single occurrences of their series.
	type key struct {
		uid string
		at  int64
	}
	overrides := map[key]bool{}
	for _, e := range vevents {
		if !e.recurrenceID.IsZero() && e.uid != "" {
			overrides[key{e.uid, e.recurrenceID.Unix()}] = true
		}
	}
	var out []Event
	add := func(e *vevent, s time.Time) {
		en := e.endFor(s)
		s, en = s.In(loc), en.In(loc)
		allDay := e.allDay
		if !allDay && en.After(s) && startsDay(s) && startsDay(en) {
			allDay = true // same rule as Python's iCalendar.all_day
		}
		overlaps := s.Before(to) && (en.After(from) || (en.Equal(s) && !s.Before(from)))
		if overlaps {
			out = append(out, Event{Title: e.summary, Start: s, End: en, AllDay: allDay})
		}
	}
	for _, e := range vevents {
		if e.cancelled { // as an override it has removed its occurrence from the series above
			continue
		}
		if !e.recurrenceID.IsZero() {
			add(e, e.start) // the moved/changed occurrence itself
			continue
		}
		starts, err := e.occurrences(from, to)
		if err != nil {
			slog.Warn("calendar: skipping event with an unreadable repeat rule", "title", e.summary, "err", err)
			continue
		}
		for _, s := range starts {
			if e.uid != "" && overrides[key{e.uid, s.Unix()}] {
				continue
			}
			add(e, s)
		}
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].Start.Before(out[j].Start) })
	return out, nil
}

// length is the event's duration: DTEND, else DURATION, else one day for a date and
// zero for a date-time (RFC 5545 3.6.1; Python shows such events too).
func (e *vevent) length() time.Duration {
	switch {
	case e.hasEnd:
		return e.end.Sub(e.start)
	case e.dur != duration{}:
		return time.Duration(e.dur.days)*24*time.Hour + e.dur.rest
	case e.allDay:
		return 24 * time.Hour
	}
	return 0
}

// wholeDays is true for dates and for times from midnight to midnight, as some programs
// write all-day events.
func (e *vevent) wholeDays() bool {
	return e.allDay || e.hasEnd && e.end.After(e.start) && startsDay(e.start) && startsDay(e.end)
}

func startsDay(t time.Time) bool { return t.Equal(timefmt.Day(t, 0)) }

// endFor is the exclusive end of an occurrence starting at s; whole days stay whole across DST.
func (e *vevent) endFor(s time.Time) time.Time {
	if e.wholeDays() {
		days := int((e.length() + 12*time.Hour) / (24 * time.Hour))
		return timefmt.Day(s, max(days, 1))
	}
	if e.hasEnd {
		return s.Add(e.length())
	}
	return s.AddDate(0, 0, e.dur.days).Add(e.dur.rest)
}
