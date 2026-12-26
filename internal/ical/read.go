package ical

import (
	"bufio"
	"bytes"
	"fmt"
	"io"
	"math"
	"strconv"
	"strings"
	"time"

	"inkycal/internal/timefmt"
)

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
