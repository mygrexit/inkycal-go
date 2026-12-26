package ical

import (
	"strings"
	"testing"
	"time"

	"inkycal/internal/testkit"
)

// Slightly wrong dates, as some programs write them, must not lose the event.
func TestParseSloppyDates(t *testing.T) {
	loc := testkit.Berlin(t)
	for start, want := range map[string]string{
		"DTSTART;VALUE=DATE:20261012T000000":          "12 Oct – 13 Oct x",
		"DTSTART;VALUE=DATE:20261012T000000Z":         "12 Oct – 13 Oct x",
		"DTSTART:20261012T0930":                       "12 Oct 09:30 – 12 Oct 09:30 x",
		"DTSTART:20261012T0930Z":                      "12 Oct 11:30 – 12 Oct 11:30 x",
		"DTSTART;TZID=America/New_York:20261012T0930": "12 Oct 15:30 – 12 Oct 15:30 x",
	} {
		got := listed(t, "BEGIN:VEVENT\n"+start+"\nSUMMARY:x\nEND:VEVENT\n", time.Date(2026, 10, 12, 0, 0, 0, 0, loc), 1)
		if got != want {
			t.Errorf("%s: got %q, want %q", start, got, want)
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
