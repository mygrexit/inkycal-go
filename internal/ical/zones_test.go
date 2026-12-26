package ical

import (
	"strings"
	"testing"
	"time"

	"inkycal/internal/testkit"
)

func TestParseQuotedAndCustomTZIDUseLocalTime(t *testing.T) {
	loc := testkit.Berlin(t)
	old := time.Local
	time.Local = loc // Outlook's custom zones are assumed to be the device's zone
	defer func() { time.Local = old }()
	ics := `BEGIN:VCALENDAR
VERSION:2.0
PRODID:test
BEGIN:VEVENT
UID:quoted
DTSTAMP:20261001T000000Z
DTSTART;TZID="W. Europe Standard Time":20261013T080000
DTEND;TZID="W. Europe Standard Time":20261013T083000
SUMMARY:Quoted
END:VEVENT
BEGIN:VEVENT
UID:custom
DTSTAMP:20261001T000000Z
DTSTART;TZID=Customized Time Zone:20261013T090000
DTEND;TZID=Customized Time Zone:20261013T093000
SUMMARY:Custom
END:VEVENT
END:VCALENDAR
`
	from := time.Date(2026, 10, 13, 0, 0, 0, 0, loc)
	ev, err := Parse(strings.NewReader(ics), from, from.AddDate(0, 0, 1), loc)
	if err != nil {
		t.Fatal(err)
	}
	got := map[string]int{}
	for _, e := range ev {
		got[e.Title] = e.Start.Hour()
	}
	if got["Quoted"] != 8 || got["Custom"] != 9 {
		t.Errorf("local hours: %v (want Quoted 8, Custom 9)", got)
	}
}

// Some programs put their own name before the zone's; that name can have three parts.
func TestMapTZIDWithPrefix(t *testing.T) {
	for id, want := range map[string]string{
		"/mozilla.org/20050126_1/Europe/Berlin":                           "Europe/Berlin",
		"/mozilla.org/20050126_1/America/Indiana/Knox":                    "America/Indiana/Knox",
		"/freeassociation.sourceforge.net/America/Argentina/Buenos_Aires": "America/Argentina/Buenos_Aires",
		"My/Zone/": time.Local.String(),
	} {
		if got := mapTZID(id).String(); got != want {
			t.Errorf("%s is taken as %s, want %s", id, got, want)
		}
	}
}

// Outlook writes the organiser's Windows zone; the invitation shows in the zone of the panel.
func TestParseWindowsZones(t *testing.T) {
	loc := testkit.Berlin(t)
	for zone, want := range map[string]string{
		"India Standard Time":       "06:00",
		"Turkey Standard Time":      "08:30",
		"GTB Standard Time":         "08:30",
		"GMT Standard Time":         "10:30",
		"Greenwich Standard Time":   "11:30",
		"US Mountain Standard Time": "18:30",
		"UTC":                       "11:30",
	} {
		events := "BEGIN:VEVENT\nDTSTART;TZID=" + zone + ":20261012T093000\nSUMMARY:Call\nEND:VEVENT\n"
		day := time.Date(2026, 10, 12, 0, 0, 0, 0, loc)
		if got := listed(t, events, day, 1); !strings.HasPrefix(got, "12 Oct "+want) {
			t.Errorf("09:30 %s: %q, want %s", zone, got, want)
		}
	}
	for zone, name := range windowsZones {
		if _, err := time.LoadLocation(name); err != nil {
			t.Errorf("%s: %v", zone, err)
		}
	}
}
