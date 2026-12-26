package ical

import (
	"slices"
	"time"

	"github.com/teambition/rrule-go"

	"inkycal/internal/timefmt"
)

// occurrences lists the starts of e in [from-length, to), honouring RRULE, RDATE and EXDATE.
// DTSTART is always the first occurrence (RFC 5545), even if the rule would skip it.
func (e *vevent) occurrences(from, to time.Time) ([]time.Time, error) {
	if e.rrule == "" && len(e.rdates) == 0 {
		return []time.Time{e.start}, nil
	}
	// rrule-go loses the days that have no midnight because the clocks change then. So it
	// gets what the series' clock shows as if it were UTC, which has all days.
	loc, whole := e.start.Location(), e.wholeDays()
	clock := func(t time.Time) time.Time {
		t = t.In(loc)
		if whole {
			return time.Date(t.Year(), t.Month(), t.Day(), 0, 0, 0, 0, time.UTC)
		}
		return time.Date(t.Year(), t.Month(), t.Day(), t.Hour(), t.Minute(), t.Second(), 0, time.UTC)
	}
	set := rrule.Set{}
	if e.rrule != "" {
		zone := loc
		if e.allDay {
			zone = time.UTC // UNTIL then has the date as written
		}
		opt, err := rrule.StrToROptionInLocation(e.rrule, zone)
		if err != nil {
			return nil, err
		}
		opt.Dtstart = clock(e.start)
		opt.Interval = min(opt.Interval, 100_000_000) // rrule-go overflows on more and panics or never ends
		switch until := opt.Until; {
		case until.IsZero():
			opt.Until = clock(to) // rrule-go's own end is 292 years after DTSTART: too early for birthdays in 1604
		case !e.allDay || until.Equal(timefmt.Day(until.In(loc), 0)): // Exchange writes midnight here in UTC
			opt.Until = clock(until)
		}
		r, err := rrule.NewRRule(*opt)
		if err != nil {
			return nil, err
		}
		if canRepeat(opt) {
			set.RRule(r)
		}
	}
	set.RDate(clock(e.start))
	for _, t := range e.rdates {
		set.RDate(clock(t))
	}
	for _, t := range e.exdates {
		set.ExDate(clock(t))
	}
	from = from.Add(-e.length() - 2*time.Hour) // the clocks may have changed since the event began
	starts := set.Between(clock(from), clock(to), true)
	for i, s := range starts {
		if whole {
			starts[i] = timefmt.Day(time.Date(s.Year(), s.Month(), s.Day(), 12, 0, 0, 0, loc), 0)
		} else {
			starts[i] = time.Date(s.Year(), s.Month(), s.Day(), s.Hour(), s.Minute(), s.Second(), 0, loc)
		}
	}
	return slices.CompactFunc(starts, time.Time.Equal), nil // 2:00 and 3:00 are one time when the clocks skip an hour
}

// canRepeat is false for an hourly, minutely or secondly rule whose interval never meets its
// BYHOUR, BYMINUTE or BYSECOND, e.g. every 24 hours from 08:00 with BYHOUR=9: rrule-go would
// look for the next date for ever.
func canRepeat(o *rrule.ROption) bool {
	var unit int // seconds
	switch o.Freq {
	case rrule.HOURLY:
		unit = 60 * 60
	case rrule.MINUTELY:
		unit = 60
	case rrule.SECONDLY:
		unit = 1
	default:
		return true
	}
	const day = 24 * 60 * 60
	allows := func(by []int, v int) bool { return len(by) == 0 || slices.Contains(by, v) }
	h, m, s := o.Dtstart.Clock()
	at, step := h*60*60+m*60+s, max(o.Interval, 1)%day*unit
	for range day / unit { // after that many steps the times of day repeat
		if allows(o.Byhour, at/3600) &&
			(o.Freq < rrule.MINUTELY || allows(o.Byminute, at/60%60)) && // for coarser rules they add times
			(o.Freq < rrule.SECONDLY || allows(o.Bysecond, at%60)) {
			return true
		}
		at = (at + step) % day
	}
	return false
}
