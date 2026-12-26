// Package ical loads iCalendar feeds/files (RFC 5545) and expands recurring events.
// Parsing is our own (small, tolerant like Python's icalendar); recurrence rules are
// expanded with rrule-go, a port of the dateutil code Python's Inkycal relies on.
package ical

import (
	"bufio"
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"math"
	"os"
	"slices"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/teambition/rrule-go"

	"inkycal/internal/fetch"
	"inkycal/internal/problem"
	"inkycal/internal/timefmt"
)

type Event struct {
	Title      string
	Start, End time.Time // in the requested location; End is exclusive
	AllDay     bool
	Source     int // index of the calendar it came from: URLs first, then files
}

// mapTZID resolves a TZID: quotes are stripped (RFC 5545 allows quoted values), Windows names are
// mapped, IANA names are loaded (also with a "/mozilla.org/…/Europe/Berlin" style prefix), and
// anything else (e.g. Outlook's "Customized Time Zone") is taken as the device's local zone.
func mapTZID(s string) *time.Location {
	s = strings.TrimSpace(strings.Trim(strings.TrimSpace(s), `"`))
	if name, ok := windowsZones[s]; ok {
		s = name
	}
	if loc, err := time.LoadLocation(s); err == nil && s != "" && s != "Local" {
		return loc
	}
	parts := strings.Split(s, "/")
	for i := range len(parts) - 1 { // the longest name first: America/Indiana/Knox
		if loc, err := time.LoadLocation(strings.Join(parts[i:], "/")); err == nil {
			return loc
		}
	}
	return time.Local
}

// prop is one content line: NAME;PARAM=VALUE:value.
type prop struct {
	name   string
	params map[string]string
	value  string
}

// unfold joins RFC 5545 folded lines (continuations start with a space or tab).
func unfold(r io.Reader) ([]string, error) {
	sc := bufio.NewScanner(r)
	sc.Buffer(nil, math.MaxInt) // a line can be a whole attachment; the callers have it in memory anyway
	var text strings.Builder    // joined here, as adding to a string copies it each time
	for sc.Scan() {
		l := bytes.TrimRight(sc.Bytes(), "\r")
		if text.Len() > 0 {
			if len(l) > 0 && (l[0] == ' ' || l[0] == '\t') {
				text.Write(l[1:])
				continue
			}
			text.WriteByte('\n')
		}
		text.Write(l)
	}
	return strings.Split(text.String(), "\n"), sc.Err()
}

// parseLine splits a content line; colons and semicolons inside quoted parameter values are kept.
func parseLine(l string) (prop, bool) {
	inQuote := false
	colon := -1
	for i, r := range l {
		if r == '"' {
			inQuote = !inQuote
		} else if r == ':' && !inQuote {
			colon = i
			break
		}
	}
	if colon < 0 {
		return prop{}, false
	}
	head, value := l[:colon], l[colon+1:]
	var parts []string
	inQuote, last := false, 0
	for i, r := range head {
		if r == '"' {
			inQuote = !inQuote
		} else if r == ';' && !inQuote {
			parts = append(parts, head[last:i])
			last = i + 1
		}
	}
	parts = append(parts, head[last:])
	p := prop{name: strings.ToUpper(parts[0]), params: map[string]string{}, value: value}
	for _, kv := range parts[1:] {
		if k, v, ok := strings.Cut(kv, "="); ok {
			p.params[strings.ToUpper(k)] = strings.Trim(v, `"`)
		}
	}
	return p, true
}

var textUnescape = strings.NewReplacer(`\n`, " ", `\N`, " ", `\,`, ",", `\;`, ";", `\\`, `\`)

// parseTime reads a DATE or DATE-TIME value: UTC ("Z"), with TZID, or floating (taken in loc).
func parseTime(v string, params map[string]string, loc *time.Location) (t time.Time, date bool, err error) {
	v = strings.TrimSpace(v)
	if params["VALUE"] == "DATE" || len(v) == 8 {
		v, _, _ = strings.Cut(v, "T")                              // some programs add a time
		t, err = time.ParseInLocation("20060102 15", v+" 12", loc) // noon, as midnight can be missing
		return timefmt.Day(t, 0), true, err
	}
	layout := "20060102T150405"
	if len(strings.TrimSuffix(v, "Z")) == len("20060102T1504") { // some leave out the seconds
		layout = "20060102T1504"
	}
	if strings.HasSuffix(v, "Z") {
		t, err = time.Parse(layout+"Z", v)
		return t, false, err
	}
	in := loc
	if tz, ok := params["TZID"]; ok {
		in = mapTZID(tz)
	}
	t, err = time.ParseInLocation(layout, v, in)
	return t, false, err
}

// duration has its days apart: they end at the same time of day, also across DST.
type duration struct {
	days int
	rest time.Duration
}

// parseDuration reads an RFC 5545 duration such as P1D, PT1H30M, P2W or -PT15M.
func parseDuration(v string) (duration, error) {
	v = strings.TrimSpace(v)
	sign := 1
	if strings.HasPrefix(v, "-") {
		sign, v = -1, v[1:]
	}
	v = strings.TrimPrefix(v, "+")
	if !strings.HasPrefix(v, "P") {
		return duration{}, fmt.Errorf("duration %q", v)
	}
	var d duration
	inTime := false
	num := ""
	for _, r := range v[1:] {
		switch {
		case r == 'T':
			inTime = true
		case r >= '0' && r <= '9':
			num += string(r)
		default:
			n, err := strconv.Atoi(num)
			days := map[rune]int{'W': 7, 'D': 1}[r]
			unit := map[rune]time.Duration{'H': time.Hour, 'M': time.Minute, 'S': time.Second}[r]
			switch {
			case err == nil && !inTime && days > 0:
				d.days += sign * n * days
			case err == nil && inTime && unit > 0:
				d.rest += time.Duration(sign*n) * unit
			default:
				return duration{}, fmt.Errorf("duration %q", v)
			}
			num = ""
		}
	}
	return d, nil
}

// vevent is one parsed VEVENT before expansion.
type vevent struct {
	uid, summary string
	start, end   time.Time
	allDay       bool
	hasEnd       bool
	dur          duration
	rrule        string
	rdates       []time.Time
	exdates      []time.Time
	recurrenceID time.Time
	cancelled    bool
}

func parseEvents(r io.Reader, loc *time.Location) ([]*vevent, error) {
	lines, err := unfold(r)
	if err != nil {
		return nil, err
	}
	var out []*vevent
	var cur *vevent
	depth := 0 // nesting inside the VEVENT (VALARM etc.)
	for _, l := range lines {
		p, ok := parseLine(l)
		if !ok {
			continue
		}
		switch {
		case p.name == "BEGIN" && strings.EqualFold(p.value, "VEVENT") && cur == nil:
			cur, depth = &vevent{}, 0
			continue
		case p.name == "BEGIN" && cur != nil:
			depth++
			continue
		case p.name == "END" && cur != nil && depth > 0:
			depth--
			continue
		case p.name == "END" && strings.EqualFold(p.value, "VEVENT") && cur != nil:
			if !cur.start.IsZero() { // without DTSTART there is nothing to show
				out = append(out, cur)
			}
			cur = nil
			continue
		}
		if cur == nil || depth > 0 {
			continue
		}
		// A broken property drops only itself, never the event or the calendar.
		switch p.name {
		case "UID":
			cur.uid = strings.TrimSpace(p.value)
		case "SUMMARY":
			cur.summary = strings.TrimSpace(textUnescape.Replace(p.value))
		case "DTSTART":
			if t, date, err := parseTime(p.value, p.params, loc); err == nil {
				cur.start, cur.allDay = t, date
			}
		case "DTEND":
			if t, _, err := parseTime(p.value, p.params, loc); err == nil {
				cur.end, cur.hasEnd = t, true
			}
		case "DURATION":
			if d, err := parseDuration(p.value); err == nil {
				cur.dur = d
			}
		case "RRULE":
			cur.rrule = p.value
		case "RDATE", "EXDATE":
			for v := range strings.SplitSeq(p.value, ",") {
				start, _, _ := strings.Cut(v, "/") // a period
				t, _, err := parseTime(start, p.params, loc)
				if err != nil {
					continue
				}
				if p.name == "RDATE" {
					cur.rdates = append(cur.rdates, t)
				} else {
					cur.exdates = append(cur.exdates, t)
				}
			}
		case "RECURRENCE-ID":
			if t, _, err := parseTime(p.value, p.params, loc); err == nil {
				cur.recurrenceID = t
			}
		case "STATUS":
			cur.cancelled = strings.EqualFold(strings.TrimSpace(p.value), "CANCELLED")
		}
	}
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

// checkCalendar refuses bodies that are not iCalendar, typically a login page a wrong
// (non-secret) calendar address leads to; parsing those would just show no events.
func checkCalendar(body []byte) error {
	if len(bytes.TrimSpace(body)) == 0 {
		return nil // some exports answer nothing when there are no events
	}
	head := body[:min(len(body), 4096)]
	if bytes.Contains(body, []byte("BEGIN:VCALENDAR")) || bytes.Contains(bytes.ToUpper(head), []byte("BEGIN:VCALENDAR")) {
		return nil
	}
	if lower := bytes.ToLower(head); bytes.Contains(lower, []byte("<html")) || bytes.Contains(lower, []byte("<!doctype html")) {
		return problem.Mark(problem.NotCalendar, errors.New("not an iCalendar file (got HTML)"))
	}
	return problem.Mark(problem.BadResponse, errors.New("not an iCalendar file"))
}

// Load fetches all URLs in parallel (webcal:// is treated as https://), reads all files,
// and returns the merged, sorted events. stale is true if any URL came from the cache or
// some calendars are missing.
func Load(ctx context.Context, fc *fetch.Client, urls, files []string, from, to time.Time, loc *time.Location) ([]Event, bool, error) {
	type result struct {
		events []Event
		stale  bool
		err    error
	}
	results := make([]result, len(urls)+len(files))
	var wg sync.WaitGroup
	for i, u := range urls {
		wg.Add(1)
		go func(i int, u string) {
			defer wg.Done()
			if scheme, rest, _ := strings.Cut(u, "://"); strings.EqualFold(scheme, "webcal") {
				u = "https://" + rest
			}
			res, err := fc.Get(ctx, u, nil)
			if err != nil {
				results[i].err = fmt.Errorf("calendar %d: %w", i+1, err)
				return
			}
			if err := checkCalendar(res.Body); err != nil {
				results[i].err = fmt.Errorf("calendar %d: %w", i+1, err)
				return
			}
			ev, err := Parse(bytes.NewReader(res.Body), from, to, loc)
			if err != nil {
				results[i].err = fmt.Errorf("calendar %d: %w", i+1, err)
				return
			}
			for j := range ev {
				ev[j].Source = i
			}
			results[i] = result{events: ev, stale: res.Stale}
		}(i, u)
	}
	wg.Wait()
	for i, path := range files {
		r := &results[len(urls)+i]
		body, err := os.ReadFile(path)
		if err != nil {
			r.err = err
			continue
		}
		if err := checkCalendar(body); err != nil {
			r.err = fmt.Errorf("%s: %w", path, err)
			continue
		}
		r.events, err = Parse(bytes.NewReader(body), from, to, loc)
		if err != nil {
			r.err = fmt.Errorf("%s: %w", path, err)
			continue
		}
		for j := range r.events {
			r.events[j].Source = len(urls) + i
		}
	}

	// A dead calendar must not hide the others: keep what loaded, fail only if nothing did.
	var all []Event
	var errs []error
	stale := false
	for _, r := range results {
		if r.err != nil {
			errs = append(errs, r.err)
			continue
		}
		all = append(all, r.events...)
		stale = stale || r.stale
	}
	if len(errs) > 0 {
		if len(errs) == len(results) {
			return nil, false, errors.Join(errs...)
		}
		slog.Warn("calendar: some sources failed, showing the others", "err", errors.Join(errs...))
		stale = true
	}
	sort.SliceStable(all, func(i, j int) bool { return all[i].Start.Before(all[j].Start) })
	return all, stale, nil
}
