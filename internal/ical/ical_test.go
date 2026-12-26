package ical

import (
	"strings"
	"testing"
	"time"

	"inkycal/internal/testkit"
)

const testICS = `BEGIN:VCALENDAR
VERSION:2.0
PRODID:test
BEGIN:VEVENT
UID:timed-1
DTSTAMP:20261001T000000Z
DTSTART;TZID=Europe/Berlin:20261012T093000
DTEND;TZID=Europe/Berlin:20261012T100000
SUMMARY: Zahnarzt
END:VEVENT
BEGIN:VEVENT
UID:allday-today
DTSTAMP:20261001T000000Z
DTSTART;VALUE=DATE:20261010
DTEND;VALUE=DATE:20261011
SUMMARY:Geburtstag Oma
END:VEVENT
BEGIN:VEVENT
UID:weekly
DTSTAMP:20261001T000000Z
DTSTART;TZID=Europe/Berlin:20261005T180000
DTEND;TZID=Europe/Berlin:20261005T190000
RRULE:FREQ=WEEKLY;COUNT=5
EXDATE;TZID=Europe/Berlin:20261019T180000
SUMMARY:Training
END:VEVENT
BEGIN:VEVENT
UID:outlook
DTSTAMP:20261001T000000Z
DTSTART;TZID=W. Europe Standard Time:20261013T080000
DTEND;TZID=W. Europe Standard Time:20261013T083000
SUMMARY:Standup
END:VEVENT
BEGIN:VEVENT
UID:past
DTSTAMP:20261001T000000Z
DTSTART:20260101T100000Z
DTEND:20260101T110000Z
SUMMARY:Old
END:VEVENT
BEGIN:VEVENT
UID:broken
SUMMARY:No DTSTART and no DTSTAMP
END:VEVENT
END:VCALENDAR
`

func TestParse(t *testing.T) {
	loc := testkit.Berlin(t)
	from := time.Date(2026, 10, 10, 0, 0, 0, 0, loc)
	to := from.AddDate(0, 0, 14)
	ev, err := Parse(strings.NewReader(testICS), from, to, loc)
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	for _, e := range ev {
		got = append(got, e.Start.Format("01-02 15:04")+" "+e.Title)
	}
	want := []string{
		"10-10 00:00 Geburtstag Oma",
		"10-12 09:30 Zahnarzt",
		"10-12 18:00 Training",
		"10-13 08:00 Standup",
		// 10-19 Training is excluded by EXDATE
	}
	if strings.Join(got, "|") != strings.Join(want, "|") {
		t.Errorf("events:\n got %q\nwant %q", got, want)
	}
	if !ev[0].AllDay || !ev[0].End.Equal(from.AddDate(0, 0, 1)) {
		t.Errorf("all-day event: allDay=%v end=%s", ev[0].AllDay, ev[0].End)
	}
	if ev[1].AllDay {
		t.Error("timed event marked all-day")
	}
}

func TestParseTimedEventStartingExactlyAtFrom(t *testing.T) {
	loc := testkit.Berlin(t)
	from := time.Date(2026, 10, 12, 9, 30, 0, 0, loc)
	ev, err := Parse(strings.NewReader(testICS), from, from.Add(time.Hour), loc)
	if err != nil {
		t.Fatal(err)
	}
	if len(ev) != 1 || ev[0].Title != "Zahnarzt" {
		t.Fatalf("got %+v", ev)
	}
}

func TestParseMultiDayEventStartedTheDayBefore(t *testing.T) {
	loc := testkit.Berlin(t)
	ics := `BEGIN:VCALENDAR
VERSION:2.0
PRODID:test
BEGIN:VEVENT
UID:holiday
DTSTAMP:20261001T000000Z
DTSTART;VALUE=DATE:20261012
DTEND;VALUE=DATE:20261015
SUMMARY:Urlaub
END:VEVENT
END:VCALENDAR
`
	from := time.Date(2026, 10, 13, 0, 0, 0, 0, loc)
	ev, err := Parse(strings.NewReader(ics), from, from.AddDate(0, 0, 7), loc)
	if err != nil {
		t.Fatal(err)
	}
	if len(ev) != 1 || ev[0].Title != "Urlaub" {
		t.Fatalf("day 2 of a 3-day event missing: %+v", ev)
	}
}

// listed parses a calendar of these events and says what it shows from day on: one
// line per event, all-day ones without a time.
func listed(t *testing.T, events string, day time.Time, days int) string {
	t.Helper()
	ics := "BEGIN:VCALENDAR\n" + events + "END:VCALENDAR\n"
	ev, err := Parse(strings.NewReader(ics), day, day.AddDate(0, 0, days), day.Location())
	if err != nil {
		t.Fatal(err)
	}
	var out []string
	for _, e := range ev {
		layout := "2 Jan 15:04"
		if e.AllDay {
			layout = "2 Jan"
		}
		out = append(out, e.Start.Format(layout)+" – "+e.End.Format(layout)+" "+e.Title)
	}
	return strings.Join(out, "\n")
}

func TestParseLeavesOutCancelledEvents(t *testing.T) {
	const events = `BEGIN:VEVENT
UID:single
DTSTART;TZID=Europe/Berlin:20261012T093000
DTEND;TZID=Europe/Berlin:20261012T100000
STATUS:CANCELLED
SUMMARY:Zahnarzt
END:VEVENT
BEGIN:VEVENT
UID:weekly
DTSTART;TZID=Europe/Berlin:20261005T180000
DTEND;TZID=Europe/Berlin:20261005T190000
RRULE:FREQ=WEEKLY
STATUS:CONFIRMED
SUMMARY:Training
END:VEVENT
BEGIN:VEVENT
UID:weekly
RECURRENCE-ID;TZID=Europe/Berlin:20261012T180000
DTSTART;TZID=Europe/Berlin:20261012T180000
DTEND;TZID=Europe/Berlin:20261012T190000
STATUS:cancelled
SUMMARY:Training
END:VEVENT
`
	monday := time.Date(2026, 10, 12, 0, 0, 0, 0, testkit.Berlin(t))
	if got := listed(t, events, monday, 1); got != "" {
		t.Errorf("on the day of the cancelled events:\n%s", got)
	}
	if got, want := listed(t, events, monday, 8), "19 Oct 18:00 – 19 Oct 19:00 Training"; got != want {
		t.Errorf("the series goes on: got %q, want %q", got, want)
	}
}

// Some programs write an all-day event as midnight to midnight. It stays one when the day
// has 23 or 25 hours, alone and as part of a series.
func TestParseMidnightToMidnightAcrossDST(t *testing.T) {
	const single = `BEGIN:VEVENT
DTSTART;TZID=W. Europe Standard Time:20260329T000000
DTEND;TZID=W. Europe Standard Time:20260330T000000
SUMMARY:Umzug
END:VEVENT
`
	const sundays = `BEGIN:VEVENT
DTSTART;TZID=W. Europe Standard Time:20260322T000000
DTEND;TZID=W. Europe Standard Time:20260323T000000
RRULE:FREQ=WEEKLY
SUMMARY:Papa-Tag
END:VEVENT
`
	loc := testkit.Berlin(t)
	for _, c := range []struct {
		name, events string
		day          time.Time
		want         string
	}{
		{"23 hours", single, time.Date(2026, 3, 29, 0, 0, 0, 0, loc), "29 Mar – 30 Mar Umzug"},
		{"series, 23 hours", sundays, time.Date(2026, 3, 29, 0, 0, 0, 0, loc), "29 Mar – 30 Mar Papa-Tag"},
		{"series, the day after", sundays, time.Date(2026, 3, 30, 0, 0, 0, 0, loc), ""},
		{"series, 25 hours", sundays, time.Date(2026, 10, 25, 0, 0, 0, 0, loc), "25 Oct – 26 Oct Papa-Tag"},
	} {
		if got := listed(t, c.events, c.day, 1); got != c.want {
			t.Errorf("%s: %q, want %q", c.name, got, c.want)
		}
	}
}

// In Chile the clocks skip midnight on 6 September 2026: that day begins at 01:00.
func TestParseDayWithoutMidnight(t *testing.T) {
	loc, err := time.LoadLocation("America/Santiago")
	if err != nil {
		t.Fatal(err)
	}
	const daily = "BEGIN:VEVENT\nDTSTART;VALUE=DATE:20260904\nRRULE:FREQ=DAILY;UNTIL=20260907\nEXDATE;VALUE=DATE:20260905\nSUMMARY:Feria\nEND:VEVENT\n"
	const single = "BEGIN:VEVENT\nDTSTART;VALUE=DATE:20260906\nDTEND;VALUE=DATE:20260907\nSUMMARY:Feriado\nEND:VEVENT\n"
	const from6 = "BEGIN:VEVENT\nDTSTART;VALUE=DATE:20260906\nRRULE:FREQ=DAILY;UNTIL=20260908\nEXDATE;VALUE=DATE:20260907\nSUMMARY:Feria\nEND:VEVENT\n"
	const until6 = "BEGIN:VEVENT\nDTSTART;VALUE=DATE:20260905\nRRULE:FREQ=DAILY;UNTIL=20260906\nSUMMARY:Feria\nEND:VEVENT\n"
	const timed = "BEGIN:VEVENT\nDTSTART:20260905T200000\nDTEND:20260905T210000\nRRULE:FREQ=DAILY;COUNT=3\nSUMMARY:Curso\nEND:VEVENT\n"
	for name, c := range map[string]struct{ events, want string }{
		"daily":            {daily, "4 Sep – 5 Sep Feria\n6 Sep – 7 Sep Feria\n7 Sep – 8 Sep Feria"},
		"one day":          {single, "6 Sep – 7 Sep Feriado"},
		"daily from then":  {from6, "6 Sep – 7 Sep Feria\n8 Sep – 9 Sep Feria"},
		"daily until then": {until6, "5 Sep – 6 Sep Feria\n6 Sep – 7 Sep Feria"},
		"timed": {timed, "5 Sep 20:00 – 5 Sep 21:00 Curso\n6 Sep 20:00 – 6 Sep 21:00 Curso\n" +
			"7 Sep 20:00 – 7 Sep 21:00 Curso"},
	} {
		if got := listed(t, c.events, time.Date(2026, 9, 1, 0, 0, 0, 0, loc), 14); got != c.want {
			t.Errorf("%s: got\n%s\nwant\n%s", name, got, c.want)
		}
	}
}
