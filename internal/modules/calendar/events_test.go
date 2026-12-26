package calendar

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"
	"time"

	"inkycal/internal/ical"
	"inkycal/internal/testkit"
	"inkycal/internal/timefmt"
)

func TestEventDays(t *testing.T) {
	loc := testkit.Berlin(t)
	d := func(month time.Month, day, hour int) time.Time {
		return time.Date(2026, month, day, hour, 0, 0, 0, loc)
	}
	events := []ical.Event{
		{Title: "all-day 5th", Start: d(10, 5, 0), End: d(10, 6, 0), AllDay: true},
		{Title: "timed 7th", Start: d(10, 7, 10), End: d(10, 7, 11)},
		{Title: "from september", Start: d(9, 29, 0), End: d(10, 3, 0), AllDay: true},
		{Title: "november", Start: d(11, 3, 10), End: d(11, 3, 11)},
		{Title: "over midnight", Start: d(10, 20, 22), End: d(10, 21, 2)},
	}
	got := slices.Sorted(maps.Keys(eventDays(events, 2026, time.October, loc)))
	want := []int{1, 2, 5, 7, 20, 21}
	if !slices.Equal(got, want) {
		t.Errorf("eventDays = %v, want %v", got, want)
	}
}

func TestBuildEventRows(t *testing.T) {
	loc := testkit.Berlin(t)
	now := time.Date(2026, 10, 10, 9, 0, 0, 0, loc)
	at := func(month time.Month, day, hour int) time.Time {
		return time.Date(2026, month, day, hour, 0, 0, 0, loc)
	}
	events := []ical.Event{
		{Title: "Zahnarzt", Start: at(10, 10, 10), End: at(10, 10, 11)},
		{Title: "Vergangen", Start: at(10, 9, 10), End: at(10, 9, 11)},
		{Title: "Urlaub", Start: at(10, 12, 0), End: at(10, 15, 0), AllDay: true},
		{Title: "Läuft", Start: at(10, 9, 8), End: at(10, 10, 12)},
		{Title: "Fern", Start: at(11, 20, 10), End: at(11, 20, 11)},
		{Title: "Messe", Start: at(10, 16, 10), End: at(10, 18, 18)},
		{Title: "Party", Start: at(10, 17, 20), End: at(10, 18, 0)},
	}

	rows := buildEventRows(mergeSources(events, nil, false, "en"), now, "D MMM", "HH:mm", "en")
	if len(rows) != 5 {
		t.Fatalf("rows = %+v, want 5 rows", rows)
	}
	// Timed multi-day events name the other day in the time column instead of counting days:
	// Läuft started yesterday and is listed under today, Messe ends two days after its start.
	if rows[0].Title != "Läuft" || rows[0].Time != "Fri 08:00–12:00" || rows[1].Title != "Zahnarzt" {
		t.Errorf("order = %q, %q", rows[0].Title, rows[1].Title)
	}
	if rows[1].Date != "10 Oct" || rows[1].Time != "10:00–11:00" || rows[1].AllDay {
		t.Errorf("Zahnarzt row = %+v", rows[1])
	}
	if rows[2].Title != "Urlaub (3 days)" || !rows[2].AllDay {
		t.Errorf("Urlaub row = %+v", rows[2])
	}
	if rows[3].Title != "Messe" || rows[3].Time != "10:00–Sun 18:00" || rows[3].Date != "16 Oct" {
		t.Errorf("Messe row = %+v", rows[3])
	}
	if rows[4].Time != "20:00–00:00" {
		t.Errorf("event ending at midnight: %q", rows[4].Time)
	}
	if !rows[0].Today || !rows[1].Today || rows[2].Today {
		t.Errorf("today flags: %v %v %v", rows[0].Today, rows[1].Today, rows[2].Today)
	}
}

// "+ n more" counts the rows, so a full month must not be cut short.
func TestEveryUpcomingEventIsCounted(t *testing.T) {
	now := time.Date(2026, 10, 10, 9, 0, 0, 0, time.UTC)
	evs := make([]labeledEvent, 300)
	for i := range evs {
		start := now.Add(time.Duration(i+1) * time.Hour)
		evs[i].Event = ical.Event{Title: "Termin", Start: start, End: start.Add(time.Hour)}
	}
	if rows := buildEventRows(evs, now, "D MMM", "HH:mm", "en"); len(rows) != len(evs) {
		t.Errorf("%d rows for %d events", len(rows), len(evs))
	}
}

func TestMergeSourcesLabelsAndDedupes(t *testing.T) {
	loc := time.UTC
	at := func(h int) time.Time { return time.Date(2026, 10, 13, h, 0, 0, 0, loc) }
	events := []ical.Event{
		{Title: "Kinderarzt", Start: at(11), End: at(12), Source: 0},
		{Title: "Kinderarzt ", Start: at(11), End: at(12), Source: 1}, // same event, other calendar
		{Title: "Barber", Start: at(10), End: at(11), Source: 0},
		{Title: "Babyschwimmen", Start: at(16), End: at(17), Source: 1},
		{Title: "Kinderarzt", Start: at(15), End: at(16), Source: 1}, // same title, other time
	}
	got := mergeSources(events, []string{"Alex", "Sam"}, true, "de")
	want := map[string]string{"Kinderarzt@11": "beide", "Barber@10": "Alex", "Babyschwimmen@16": "Sam", "Kinderarzt@15": "Sam"}
	if len(got) != len(want) {
		t.Fatalf("got %d events: %+v", len(got), got)
	}
	for _, e := range got {
		k := fmt.Sprintf("%s@%d", strings.TrimSpace(e.Title), e.Start.Hour())
		if want[k] != e.Label {
			t.Errorf("%s: label %q, want %q", k, e.Label, want[k])
		}
	}
}

func TestMergeSourcesWithoutDedupeOrLabels(t *testing.T) {
	at := time.Date(2026, 10, 13, 11, 0, 0, 0, time.UTC)
	events := []ical.Event{{Title: "A", Start: at, End: at, Source: 0}, {Title: "A", Start: at, End: at, Source: 1}}
	if got := mergeSources(events, []string{"Alex", "Sam"}, false, "de"); len(got) != 2 || got[0].Label != "Alex" || got[1].Label != "Sam" {
		t.Errorf("no dedupe: %+v", got)
	}
	if got := mergeSources(events, nil, true, "de"); len(got) != 1 || got[0].Label != "" {
		t.Errorf("dedupe without labels: %+v", got)
	}
	if got := mergeSources(events, []string{"Alex", "Sam"}, true, "en"); got[0].Label != "both" {
		t.Errorf("english: %+v", got)
	}
}

func TestBuildEventRowsCarriesLabel(t *testing.T) {
	now := time.Date(2026, 10, 13, 8, 0, 0, 0, time.UTC)
	ev := []labeledEvent{{Event: ical.Event{Title: "Barber", Start: now.Add(time.Hour), End: now.Add(2 * time.Hour)}, Label: "Alex"}}
	rows := buildEventRows(ev, now, "D MMM", "HH:mm", "de")
	if len(rows) != 1 || rows[0].Label != "Alex" || rows[0].Title != "Barber" {
		t.Fatalf("rows: %+v", rows)
	}
}

func TestBuildEventRowsGermanDayCountAndWeekdayPrefix(t *testing.T) {
	loc := testkit.Berlin(t)
	now := time.Date(2026, 10, 13, 8, 0, 0, 0, loc)
	ev := []labeledEvent{{Event: ical.Event{Title: "Urlaub", Start: time.Date(2026, 10, 24, 0, 0, 0, 0, loc), End: time.Date(2026, 10, 27, 0, 0, 0, 0, loc), AllDay: true}}}
	rows := buildEventRows(ev, now, dateFormat("DD. MMM", true), "HH:mm", "de")
	if rows[0].Title != "Urlaub (3 Tage)" || rows[0].Date != "Sa, 24. Okt" {
		t.Fatalf("row: %+v", rows[0])
	}
	if dateFormat("D MMM", false) != "D MMM" {
		t.Error("prefix added although disabled")
	}
}

func TestReviewFixes(t *testing.T) {
	loc := testkit.Berlin(t)
	now := time.Date(2026, 10, 13, 6, 0, 0, 0, loc)
	at := func(day, hour int) time.Time { return time.Date(2026, 10, day, hour, 0, 0, 0, loc) }
	evs := []labeledEvent{
		{Event: ical.Event{Title: "Party", Start: at(14, 20), End: at(15, 0)}},     // ends at midnight
		{Event: ical.Event{Title: "Messe", Start: at(11, 9), End: at(15, 18)}},     // started before today
		{Event: ical.Event{Title: "Erinnerung", Start: at(13, 9), End: at(13, 9)}}, // no DTEND
	}
	rows := buildEventRows(evs, now, "D MMM", "HH:mm", "de")
	byTitle := map[string]eventRow{}
	for _, r := range rows {
		byTitle[strings.Fields(r.Title)[0]] = r
	}
	if r := byTitle["Party"]; r.Title != "Party" {
		t.Errorf("event ending at midnight: %q, want no day count", r.Title)
	}
	if r := byTitle["Messe"]; !r.Day.Equal(timefmt.Day(now, 0)) || !r.Today {
		t.Errorf("running event grouped under %v (today=%v), want today", r.Day, r.Today)
	}
	if r := byTitle["Erinnerung"]; r.Time != "09:00" {
		t.Errorf("event without end shows %q", r.Time)
	}
}

// With three family calendars a shared event names the calendars it is in, in their
// order; "both" is only for two.
func TestMergeSourcesThreeCalendars(t *testing.T) {
	at := func(h int) time.Time { return time.Date(2026, 10, 13, h, 0, 0, 0, time.UTC) }
	events := []ical.Event{
		{Title: "Elternabend", Start: at(19), End: at(20), Source: 2},
		{Title: "Elternabend", Start: at(19), End: at(20), Source: 0},
		{Title: "Laternenumzug", Start: at(17), End: at(18), Source: 0},
		{Title: "Laternenumzug", Start: at(17), End: at(18), Source: 1},
		{Title: "Laternenumzug", Start: at(17), End: at(18), Source: 2},
		{Title: "Turnen", Start: at(15), End: at(16), Source: 1},
	}
	got := mergeSources(events, []string{"Alex", "Sam", "Kita"}, true, "de")
	want := map[string]string{"Elternabend": "Alex+Kita", "Laternenumzug": "Alex+Sam+Kita", "Turnen": "Sam"}
	if len(got) != len(want) {
		t.Fatalf("got %d events: %+v", len(got), got)
	}
	for _, e := range got {
		if want[e.Title] != e.Label {
			t.Errorf("%s: label %q, want %q", e.Title, e.Label, want[e.Title])
		}
	}
}

// "both" means the two calendars that have a name, not one of them and a nameless third.
func TestBothIsForTheTwoNamedCalendars(t *testing.T) {
	at := time.Date(2026, 10, 13, 11, 0, 0, 0, time.UTC)
	events := []ical.Event{{Title: "A", Start: at, End: at, Source: 0}, {Title: "A", Start: at, End: at, Source: 2}}
	if got := mergeSources(events, []string{"Alex", "Sam"}, true, "en"); len(got) != 1 || got[0].Label != "Alex" {
		t.Errorf("in Alex's and a nameless calendar: %+v, want the label Alex", got)
	}
}

// In Chile the clocks skip midnight on Sunday, 6 September 2026.
func TestDaysAcrossADayWithoutMidnight(t *testing.T) {
	loc, err := time.LoadLocation("America/Santiago")
	if err != nil {
		t.Fatal(err)
	}
	at := func(day, hour int) time.Time { return time.Date(2026, 9, day, hour, 0, 0, 0, loc) }
	days := eventDays([]ical.Event{{Start: at(4, 10), End: at(8, 12)}}, 2026, time.September, loc)
	if got := slices.Sorted(maps.Keys(days)); !slices.Equal(got, []int{4, 5, 6, 7, 8}) {
		t.Errorf("an event from the 4th to the 8th marks %v", got)
	}
	if got := weekStartDate(at(9, 9), time.Sunday); got.Day() != 6 {
		t.Errorf("the week begins on %v, want the 6th", got)
	}
	if got := dayName(at(6, 9), at(5, 9), "", "en"); got != "Tomorrow" {
		t.Errorf("the 6th is %q on the 5th", got)
	}
}
