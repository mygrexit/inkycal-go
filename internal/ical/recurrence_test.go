package ical

import (
	"fmt"
	"math"
	"strings"
	"testing"
	"time"

	"inkycal/internal/testkit"
)

// Expected dates come from python-dateutil, which upstream Inkycal uses.
const recurrenceICS = `BEGIN:VCALENDAR
VERSION:2.0
PRODID:test
BEGIN:VEVENT
UID:second-monday
DTSTAMP:20261001T000000Z
DTSTART;TZID=Europe/Berlin:20261012T190000
DTEND;TZID=Europe/Berlin:20261012T200000
RRULE:FREQ=MONTHLY;BYDAY=2MO
SUMMARY:Elternabend
END:VEVENT
BEGIN:VEVENT
UID:last-friday
DTSTAMP:20261001T000000Z
DTSTART;TZID=Europe/Berlin:20261030T190000
DTEND;TZID=Europe/Berlin:20261030T210000
RRULE:FREQ=MONTHLY;BYDAY=-1FR
SUMMARY:Stammtisch
END:VEVENT
BEGIN:VEVENT
UID:fifteenth
DTSTAMP:20261001T000000Z
DTSTART;VALUE=DATE:20261015
RRULE:FREQ=MONTHLY;BYMONTHDAY=15
SUMMARY:Miete
END:VEVENT
BEGIN:VEVENT
UID:last-workday
DTSTAMP:20261001T000000Z
DTSTART;TZID=Europe/Berlin:20261030T080000
DTEND;TZID=Europe/Berlin:20261030T083000
RRULE:FREQ=MONTHLY;BYDAY=MO,TU,WE,TH,FR;BYSETPOS=-1
SUMMARY:Abrechnung
END:VEVENT
BEGIN:VEVENT
UID:count-exdate
DTSTAMP:20261001T000000Z
DTSTART;TZID=Europe/Berlin:20261012T070000
DTEND;TZID=Europe/Berlin:20261012T080000
RRULE:FREQ=WEEKLY;BYDAY=MO;COUNT=3
EXDATE;TZID=Europe/Berlin:20261019T070000
SUMMARY:Kurs
END:VEVENT
BEGIN:VEVENT
UID:rdate
DTSTAMP:20261001T000000Z
DTSTART;TZID=Europe/Berlin:20261014T100000
DTEND;TZID=Europe/Berlin:20261014T110000
RDATE;TZID=Europe/Berlin:20261111T100000,20261209T100000
SUMMARY:Sprechstunde
END:VEVENT
BEGIN:VEVENT
UID:weekly-dst
DTSTAMP:20261001T000000Z
DTSTART;TZID=Europe/Berlin:20261020T180000
DTEND;TZID=Europe/Berlin:20261020T190000
RRULE:FREQ=WEEKLY;UNTIL=20261103T170000Z
SUMMARY:Training
END:VEVENT
BEGIN:VEVENT
UID:weekly-dst
DTSTAMP:20261001T000000Z
RECURRENCE-ID;TZID=Europe/Berlin:20261027T180000
DTSTART;TZID=Europe/Berlin:20261028T180000
DTEND;TZID=Europe/Berlin:20261028T190000
SUMMARY:Training (verschoben)
END:VEVENT
BEGIN:VEVENT
DTSTART;TZID=Europe/Berlin:20261016T120000
SUMMARY:Ohne UID, DTSTAMP und Ende
END:VEVENT
BEGIN:VEVENT
UID:duration
DTSTART;TZID=Europe/Berlin:20261016T140000
DURATION:PT1H30M
SUMMARY:Mit Dauer
BEGIN:VALARM
TRIGGER:-PT15M
DESCRIPTION:not a summary
END:VALARM
END:VEVENT
END:VCALENDAR
`

func TestRecurrenceMatchesDateutil(t *testing.T) {
	loc := testkit.Berlin(t)
	from := time.Date(2026, 10, 1, 0, 0, 0, 0, loc)
	to := time.Date(2027, 2, 1, 0, 0, 0, 0, loc)
	ev, err := Parse(strings.NewReader(recurrenceICS), from, to, loc)
	if err != nil {
		t.Fatal(err)
	}
	got := map[string][]string{}
	for _, e := range ev {
		got[e.Title] = append(got[e.Title], e.Start.Format("01-02 15:04"))
	}
	want := map[string]string{
		"Elternabend":                "10-12 19:00 11-09 19:00 12-14 19:00 01-11 19:00",
		"Stammtisch":                 "10-30 19:00 11-27 19:00 12-25 19:00 01-29 19:00",
		"Miete":                      "10-15 00:00 11-15 00:00 12-15 00:00 01-15 00:00",
		"Abrechnung":                 "10-30 08:00 11-30 08:00 12-31 08:00 01-29 08:00",
		"Kurs":                       "10-12 07:00 10-26 07:00",
		"Sprechstunde":               "10-14 10:00 11-11 10:00 12-09 10:00",
		"Training":                   "10-20 18:00 11-03 18:00", // 10-27 moved; wall clock kept across DST (25 Oct)
		"Training (verschoben)":      "10-28 18:00",
		"Ohne UID, DTSTAMP und Ende": "10-16 12:00",
		"Mit Dauer":                  "10-16 14:00",
	}
	for title, w := range want {
		if g := strings.Join(got[title], " "); g != w {
			t.Errorf("%s:\n got %s\nwant %s", title, g, w)
		}
	}
	if len(got) != len(want) {
		t.Errorf("unexpected titles: %v", got)
	}
	for _, e := range ev {
		switch e.Title {
		case "Mit Dauer":
			if e.End.Sub(e.Start) != 90*time.Minute {
				t.Errorf("DURATION end: %s", e.End)
			}
		case "Miete":
			if !e.AllDay || e.End.Sub(e.Start) != 24*time.Hour {
				t.Errorf("all-day without DTEND: allDay=%v %s–%s", e.AllDay, e.Start, e.End)
			}
		case "Ohne UID, DTSTAMP und Ende":
			if !e.End.Equal(e.Start) {
				t.Errorf("timed event without end must be zero-length: %s", e.End)
			}
		}
	}
}

func TestParseLineQuotesAndFolding(t *testing.T) {
	loc := testkit.Berlin(t)
	ics := "BEGIN:VCALENDAR\r\nBEGIN:VEVENT\r\nUID:x\r\nDTSTART;TZID=\"Europe/Berlin\":20261016T090000\r\nSUMMARY:Lange Be\r\n sprechung\\, mit Komma\r\nEND:VEVENT\r\nEND:VCALENDAR\r\n"
	from := time.Date(2026, 10, 16, 0, 0, 0, 0, loc)
	ev, err := Parse(strings.NewReader(ics), from, from.AddDate(0, 0, 1), loc)
	if err != nil || len(ev) != 1 {
		t.Fatalf("%v %+v", err, ev)
	}
	if ev[0].Title != "Lange Besprechung, mit Komma" || ev[0].Start.Hour() != 9 {
		t.Errorf("%q at %s", ev[0].Title, ev[0].Start)
	}
}

// Extra dates may be written as periods; the start of each is the date.
func TestExtraDatesAsPeriods(t *testing.T) {
	events := "BEGIN:VEVENT\nDTSTART;TZID=Europe/Berlin:20261005T180000\nDURATION:PT1H\n" +
		"RDATE;VALUE=PERIOD;TZID=Europe/Berlin:20261012T180000/PT1H,20261013T170000/20261013T180000\nSUMMARY:Training\nEND:VEVENT\n"
	got := listed(t, events, time.Date(2026, 10, 12, 0, 0, 0, 0, testkit.Berlin(t)), 7)
	if want := "12 Oct 18:00 – 12 Oct 19:00 Training\n13 Oct 17:00 – 13 Oct 18:00 Training"; got != want {
		t.Errorf("got\n%s\nwant\n%s", got, want)
	}
}

func TestParseDuration(t *testing.T) {
	for in, want := range map[string]duration{
		"PT1H30M": {0, 90 * time.Minute}, "P1D": {1, 0}, "P1W": {7, 0},
		"-PT15M": {0, -15 * time.Minute}, "P1DT2H": {1, 2 * time.Hour}, "-P1DT2H": {-1, -2 * time.Hour},
	} {
		if got, err := parseDuration(in); err != nil || got != want {
			t.Errorf("%s → %v %v", in, got, err)
		}
	}
	if _, err := parseDuration("1H"); err == nil {
		t.Error("garbage accepted")
	}
}

// P1D ends at the same time on the next day, also when the clocks change; PT24H does not.
func TestDurationInDaysAcrossDST(t *testing.T) {
	loc := testkit.Berlin(t)
	for dur, want := range map[string]string{
		"P1D":    "28 Mar 10:00 – 29 Mar 10:00 Dienst",
		"P1DT2H": "28 Mar 10:00 – 29 Mar 12:00 Dienst",
		"PT24H":  "28 Mar 10:00 – 29 Mar 11:00 Dienst",
	} {
		events := "BEGIN:VEVENT\nDTSTART;TZID=Europe/Berlin:20260328T100000\nDURATION:" + dur + "\nSUMMARY:Dienst\nEND:VEVENT\n"
		if got := listed(t, events, time.Date(2026, 3, 28, 0, 0, 0, 0, loc), 1); got != want {
			t.Errorf("%s: got %q, want %q", dur, got, want)
		}
	}
}

// A rule whose interval steps past its BYHOUR, BYMINUTE or BYSECOND for ever has no
// date but DTSTART; looking for the next one must end.
func TestImpossibleRuleEnds(t *testing.T) {
	for _, c := range []struct{ rule, want string }{
		{"FREQ=HOURLY;INTERVAL=24;BYHOUR=9", "12 Oct 08:00"},
		{"FREQ=MINUTELY;INTERVAL=120;BYMINUTE=30", "12 Oct 08:00"},
		{"FREQ=MINUTELY;INTERVAL=1440;BYHOUR=9", "12 Oct 08:00"},
		{"FREQ=SECONDLY;INTERVAL=60;BYSECOND=30", "12 Oct 08:00"},
		{"FREQ=HOURLY;INTERVAL=5;BYHOUR=9", "12 Oct 08:00, 13 Oct 09:00"},
		{"FREQ=HOURLY;INTERVAL=24;BYMINUTE=30", "12 Oct 08:00, 12 Oct 08:30, 13 Oct 08:30"}, // BYMINUTE adds times here
		{"FREQ=MINUTELY;INTERVAL=90;BYHOUR=9,11", "12 Oct 08:00, 12 Oct 09:30, 12 Oct 11:00, 13 Oct 09:30, 13 Oct 11:00"},
	} {
		start := time.Date(2026, 10, 12, 8, 0, 0, 0, testkit.Berlin(t))
		got := make(chan string, 1)
		go func() {
			e := vevent{start: start, rrule: c.rule}
			dates, err := e.occurrences(start, start.AddDate(0, 0, 2))
			var out []string
			for _, d := range dates {
				out = append(out, d.Format("2 Jan 15:04"))
			}
			if err != nil {
				out = append(out, err.Error())
			}
			got <- strings.Join(out, ", ")
		}()
		select {
		case g := <-got:
			if g != c.want {
				t.Errorf("%s: %s, want %s", c.rule, g, c.want)
			}
		case <-time.After(5 * time.Second):
			t.Fatalf("%s: still looking for a date", c.rule)
		}
	}
}

// Calendars with attachments in them (Apple, Outlook) have megabytes in one property,
// folded into short lines or not at all. Joining them must take time in proportion.
func TestUnfoldLongProperty(t *testing.T) {
	const size = 6 << 20
	folded := "ATTACH:" + strings.Repeat("\r\n "+strings.Repeat("A", 74), size/74)
	for name, attachment := range map[string]string{"folded": folded, "one line": "ATTACH:" + strings.Repeat("A", size)} {
		start := time.Now()
		lines, err := unfold(strings.NewReader("UID:x\r\n" + attachment + "\r\nSUMMARY:Mit Anhang\r\n"))
		if err != nil || len(lines) != 3 || len(lines[1]) < size-74 || lines[2] != "SUMMARY:Mit Anhang" {
			t.Errorf("%s: %d lines, err %v", name, len(lines), err)
		}
		if took := time.Since(start); took > 5*time.Second { // a few ms; adding each line to the last took half a minute
			t.Errorf("%s: %s for %d MiB", name, took, size>>20)
		}
	}
}

// Apple dates the birthday of a contact without a year of birth to 1604; rrule-go ends a
// rule without UNTIL 292 years after its start.
func TestBirthdayWithoutYear(t *testing.T) {
	const events = "BEGIN:VEVENT\nDTSTART;VALUE=DATE:16041012\nDTEND;VALUE=DATE:16041013\nRRULE:FREQ=YEARLY\nSUMMARY:Geburtstag\nEND:VEVENT\n"
	day := time.Date(2026, 10, 12, 0, 0, 0, 0, testkit.Berlin(t))
	if got, want := listed(t, events, day, 1), "12 Oct – 13 Oct Geburtstag"; got != want {
		t.Errorf("got %q, want %q", got, want)
	}
}

// A typo in a rule must not end the program: it would leave the panel without a wake alarm.
func TestAbsurdInterval(t *testing.T) {
	day := time.Date(2026, 10, 2, 0, 0, 0, 0, testkit.Berlin(t))
	for _, freq := range []string{"YEARLY", "MONTHLY", "WEEKLY", "DAILY", "HOURLY", "MINUTELY", "SECONDLY"} {
		events := fmt.Sprintf("BEGIN:VEVENT\nDTSTART:20261002T080000\nRRULE:FREQ=%s;INTERVAL=%d\nSUMMARY:x\nEND:VEVENT\n", freq, math.MaxInt)
		if got, want := listed(t, events, day, 7), "2 Oct 08:00 – 2 Oct 08:00 x"; got != want {
			t.Errorf("%s: got %q, want %q", freq, got, want)
		}
	}
}

// The end of an all-day series should be a date. Programs that write a time mean the day
// it names, or midnight on the panel's clock put into UTC (Exchange).
func TestAllDaySeriesEndsOnItsLastDay(t *testing.T) {
	for _, c := range []struct{ zone, until string }{
		{"Europe/Berlin", "20261005"}, {"Europe/Berlin", "20261005T000000"},
		{"Europe/Berlin", "20261005T000000Z"}, {"Europe/Berlin", "20261005T235959Z"},
		{"Europe/Berlin", "20261004T220000Z"},
		{"America/New_York", "20261005"}, {"America/New_York", "20261005T000000"},
		{"America/New_York", "20261005T000000Z"}, {"America/New_York", "20261005T235959Z"},
		{"America/New_York", "20261005T040000Z"},
	} {
		loc, err := time.LoadLocation(c.zone)
		if err != nil {
			t.Fatal(err)
		}
		events := "BEGIN:VEVENT\nDTSTART;VALUE=DATE:20261001\nRRULE:FREQ=DAILY;UNTIL=" + c.until + "\nSUMMARY:Messe\nEND:VEVENT\n"
		got := listed(t, events, time.Date(2026, 10, 4, 0, 0, 0, 0, loc), 7)
		if want := "4 Oct – 5 Oct Messe\n5 Oct – 6 Oct Messe"; got != want {
			t.Errorf("%s until %s: got\n%s\nwant\n%s", c.zone, c.until, got, want)
		}
	}
}
