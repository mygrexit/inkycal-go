package ical

import (
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"inkycal/internal/fetch"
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

func TestLoadURLsAndFiles(t *testing.T) {
	loc := testkit.Berlin(t)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Write([]byte(testICS))
	}))
	defer srv.Close()
	file := filepath.Join(t.TempDir(), "local.ics")
	os.WriteFile(file, []byte(strings.ReplaceAll(testICS, "Zahnarzt", "Lokal")), 0o644)
	fc := fetch.New(t.TempDir())
	from := time.Date(2026, 10, 12, 0, 0, 0, 0, loc)
	ev, stale, err := Load(context.Background(), fc, []string{srv.URL}, []string{file}, from, from.AddDate(0, 0, 1), loc)
	if err != nil || stale {
		t.Fatalf("err=%v stale=%v", err, stale)
	}
	titles := map[string]bool{}
	for _, e := range ev {
		titles[e.Title] = true
		if (e.Title == "Zahnarzt" && e.Source != 0) || (e.Title == "Lokal" && e.Source != 1) {
			t.Errorf("%s: source %d", e.Title, e.Source)
		}
	}
	if !titles["Zahnarzt"] || !titles["Lokal"] || !titles["Training"] {
		t.Errorf("titles: %v", titles)
	}
}

// Calendar apps give out webcal:// links; a phone's keyboard may capitalise the first letter.
func TestLoadWebcalLinks(t *testing.T) {
	srv := httptest.NewTLSServer(testkit.Answer(testICS))
	defer srv.Close()
	fc := fetch.New("")
	fc.HTTP = srv.Client()
	host := strings.TrimPrefix(srv.URL, "https")
	from := time.Date(2026, 10, 12, 0, 0, 0, 0, testkit.Berlin(t))
	for _, scheme := range []string{"webcal", "Webcal", "WEBCAL", "https", "Https"} {
		ev, _, err := Load(t.Context(), fc, []string{scheme + host}, nil, from, from.AddDate(0, 0, 1), from.Location())
		if err != nil || len(ev) == 0 {
			t.Errorf("%s: %d events, %v", scheme, len(ev), err)
		}
	}
}

// A calendar file that is gone or broken must not hide the other calendars either.
func TestLoadKeepsWorkingCalendarsWhenAFileFails(t *testing.T) {
	dir := t.TempDir()
	good, page, gone := filepath.Join(dir, "good.ics"), filepath.Join(dir, "page.ics"), filepath.Join(dir, "gone.ics")
	testkit.WriteFile(t, good, testICS)
	testkit.WriteFile(t, page, "<!DOCTYPE html><html><body>Sign in</body></html>")
	srv := httptest.NewServer(testkit.Answer(testICS))
	defer srv.Close()
	from := time.Date(2026, 10, 12, 0, 0, 0, 0, testkit.Berlin(t))
	for _, c := range []struct {
		urls, files []string
		sources     []int // of the events; none when nothing could be read
	}{
		{nil, []string{gone, page, good}, []int{2, 2}},
		{[]string{srv.URL}, []string{gone}, []int{0, 0}},
		{nil, []string{gone, page}, nil},
	} {
		ev, stale, err := Load(context.Background(), fetch.New(""), c.urls, c.files, from, from.AddDate(0, 0, 1), from.Location())
		var got []int
		for _, e := range ev {
			got = append(got, e.Source)
		}
		if !slices.Equal(got, c.sources) || (err != nil) != (c.sources == nil) || stale != (c.sources != nil) {
			t.Errorf("%d URLs, files %v: events from %v, stale %v, err %v", len(c.urls), c.files, got, stale, err)
		}
	}
}

func TestLoadFailsWithoutCache(t *testing.T) {
	srv := httptest.NewServer(http.NotFoundHandler())
	srv.Close()
	fc := fetch.New("")
	fc.Attempts = 1
	now := time.Now()
	if _, _, err := Load(context.Background(), fc, []string{srv.URL}, nil, now, now.Add(time.Hour), time.UTC); err == nil {
		t.Fatal("expected error")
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

func TestLoadKeepsWorkingCalendarsWhenOneFails(t *testing.T) {
	loc := testkit.Berlin(t)
	good := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.Write([]byte(testICS)) }))
	defer good.Close()
	bad := httptest.NewServer(http.NotFoundHandler())
	bad.Close()
	fc := fetch.New("")
	fc.Attempts = 1
	from := time.Date(2026, 10, 12, 0, 0, 0, 0, loc)
	ev, stale, err := Load(context.Background(), fc, []string{bad.URL, good.URL}, nil, from, from.AddDate(0, 0, 1), loc)
	if err != nil || len(ev) == 0 {
		t.Fatalf("one dead calendar broke the others: err=%v events=%d", err, len(ev))
	}
	if !stale {
		t.Error("partial result must be marked stale")
	}
	for _, e := range ev {
		if e.Source != 1 {
			t.Errorf("%s: source %d, want 1 (index kept for labels)", e.Title, e.Source)
		}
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
