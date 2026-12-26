package agenda

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"inkycal/internal/config"
	"inkycal/internal/fetch"
	"inkycal/internal/ical"
	"inkycal/internal/modules"
	"inkycal/internal/render"
	"inkycal/internal/testkit"
)

const ics = `BEGIN:VCALENDAR
VERSION:2.0
PRODID:test
BEGIN:VEVENT
UID:1
DTSTAMP:20261001T000000Z
DTSTART;TZID=Europe/Berlin:20261010T093000
DTEND;TZID=Europe/Berlin:20261010T100000
SUMMARY:Zahnarzt
END:VEVENT
BEGIN:VEVENT
UID:2
DTSTAMP:20261001T000000Z
DTSTART;VALUE=DATE:20261011
DTEND;VALUE=DATE:20261012
SUMMARY:Geburtstag
END:VEVENT
END:VCALENDAR
`

func TestBuildItemsOrder(t *testing.T) {
	loc := testkit.Berlin(t)
	today := time.Date(2026, 10, 10, 0, 0, 0, 0, loc)
	events := []ical.Event{
		{Title: "Started yesterday", Start: today.Add(-20 * time.Hour), End: today.Add(5 * time.Hour)},
		{Title: "Zahnarzt", Start: today.Add(9*time.Hour + 30*time.Minute)},
		{Title: "Geburtstag", Start: today.AddDate(0, 0, 1), AllDay: true},
	}
	items := buildItems(today, 2, events, "ddd D MMM", "de")
	var got []string
	for _, it := range items {
		got = append(got, it.title)
	}
	want := "Sa 10 Okt|Started yesterday|Zahnarzt|So 11 Okt|Geburtstag"
	if strings.Join(got, "|") != want {
		t.Errorf("got %q want %q", strings.Join(got, "|"), want)
	}
}

func TestLayoutNoOrphanHeaderAndRepeatHeader(t *testing.T) {
	cv := render.NewCanvas(200, 100, render.FontDefault, 14)
	lh := 10
	items := []item{
		{isDate: true, title: "D1"}, {title: "e1"}, {title: "e2"},
		{isDate: true, title: "D2"}, {title: "e3"}, {title: "e4"},
	}
	// column height 40 → 4 lines per column, 2 columns
	rows := layout(items, cv, lh, 40, 2, 1000)
	var got []string
	for _, r := range rows {
		got = append(got, r.title+"@"+string(rune('0'+r.col)))
	}
	// D2 would land on line 4 of column 0 with its event below the edge → moves to column 1
	want := "D1@0|e1@0|e2@0|D2@1|e3@1|e4@1"
	if strings.Join(got, "|") != want {
		t.Errorf("got %s want %s", strings.Join(got, "|"), want)
	}

	items = []item{{isDate: true, title: "D1"}, {title: "e1"}, {title: "e2"}, {title: "e3"}, {title: "e4"}}
	rows = layout(items, cv, lh, 40, 2, 1000)
	got = nil
	for _, r := range rows {
		got = append(got, r.title+"@"+string(rune('0'+r.col)))
	}
	want = "D1@0|e1@0|e2@0|e3@0|D1@1|e4@1" // header repeated at the top of column 1
	if strings.Join(got, "|") != want {
		t.Errorf("got %s want %s", strings.Join(got, "|"), want)
	}
}

func TestLayoutStopsWhenColumnsFull(t *testing.T) {
	cv := render.NewCanvas(200, 100, render.FontDefault, 14)
	items := []item{{isDate: true, title: "D1"}, {title: "a"}, {title: "b"}, {title: "c"}}
	rows := layout(items, cv, 10, 20, 1, 1000)
	if len(rows) != 2 {
		t.Errorf("expected 2 rows in a 2-line column, got %d", len(rows))
	}
}

// A title longer than a column must not end the list, let alone empty the tile.
func TestLayoutClipsTitlesTallerThanAColumn(t *testing.T) {
	cv := render.NewCanvas(200, 100, render.FontDefault, 14)
	width := cv.TextWidth("wort wort …")
	long := strings.TrimSpace(strings.Repeat("wort ", 20))
	items := []item{{isDate: true, title: "D1"}, {title: long}, {isDate: true, title: "D2"}, {title: "e2"}}
	var got []string
	for _, r := range layout(items, cv, 10, 40, 2, width) { // 4 lines per column
		got = append(got, fmt.Sprintf("%s %d lines @%d,%d", r.title[:2], len(r.lines), r.col, r.y))
		if n := len(r.lines); n > 0 && r.title == long && r.lines[n-1] != "wort wort …" {
			t.Errorf("the cut is not marked: %q", r.lines)
		}
	}
	want := []string{"D1 0 lines @0,0", "wo 3 lines @0,10", "D2 0 lines @1,0", "e2 1 lines @1,10"}
	if !slices.Equal(got, want) {
		t.Errorf("got %q\nwant %q", got, want)
	}
	// One line per column: the date alone says more than an empty tile.
	if rows := layout(items, cv, 10, 15, 1, width); len(rows) != 1 || rows[0].title != "D1" {
		t.Errorf("a tile one line high shows %+v, want the date", rows)
	}
}

func TestNewValidatesColumns(t *testing.T) {
	c := config.Common{Size: [2]int{400, 300}, FontSize: 14, Language: "en"}
	if _, err := Def.New(c, json.RawMessage(`{"ical_urls":"x","columns":3}`)); err == nil {
		t.Fatal("expected error for columns=3")
	}
}

func TestGenerate(t *testing.T) {
	loc := testkit.Berlin(t)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Write([]byte(ics))
	}))
	defer srv.Close()
	c := config.Common{Size: [2]int{480, 300}, PaddingX: 10, PaddingY: 10, FontSize: 14, Language: "de"}
	m, err := Def.New(c, json.RawMessage(`{"ical_urls":"`+srv.URL+`"}`))
	if err != nil {
		t.Fatal(err)
	}
	env := &modules.Env{Now: time.Date(2026, 10, 10, 8, 0, 0, 0, loc), Loc: loc, Fetch: fetch.New(t.TempDir())}
	cv, err := m.Generate(context.Background(), env)
	if err != nil {
		t.Fatal(err)
	}
	if cv.W != 460 || cv.H != 280 {
		t.Fatalf("canvas %dx%d", cv.W, cv.H)
	}
	if _, col := cv.InkAt(100, 0); !col {
		t.Error("expected red date separator line at the top")
	}
	if env.Stale {
		t.Error("fresh data reported as stale")
	}
}

// drawAgenda draws a one-column agenda on 10 October 2026, 8:00. Each event is an iCalendar
// start in October and a title: "10T093000 Zahnarzt".
func drawAgenda(t *testing.T, w, h, fontSize int, events ...string) *render.Canvas {
	t.Helper()
	cal := "BEGIN:VCALENDAR\n"
	for _, e := range events {
		start, title, _ := strings.Cut(e, " ")
		cal += "BEGIN:VEVENT\nDTSTART:202610" + start + "\nSUMMARY:" + title + "\nEND:VEVENT\n"
	}
	file := filepath.Join(t.TempDir(), "events.ics")
	testkit.WriteFile(t, file, cal+"END:VCALENDAR\n")
	loc := testkit.Berlin(t)
	c := config.Common{Size: [2]int{w, h}, FontSize: config.FlexInt(fontSize), Language: "en"}
	m, err := Def.New(c, json.RawMessage(`{"ical_files":"`+file+`"}`))
	if err != nil {
		t.Fatal(err)
	}
	cv, err := m.Generate(context.Background(), &modules.Env{Now: time.Date(2026, 10, 10, 8, 0, 0, 0, loc), Loc: loc})
	if err != nil {
		t.Fatal(err)
	}
	return cv
}

// samePicture reports whether two agendas put the same ink on the panel.
func samePicture(a, b *render.Canvas) bool {
	return bytes.Equal(a.Black.Pix, b.Black.Pix) && bytes.Equal(a.Colour.Pix, b.Colour.Pix)
}

func TestWrappedTitleIsDrawnToItsLastLine(t *testing.T) {
	for _, size := range []int{12, 14, 16, 20, 24} {
		draw := func(last string) *render.Canvas {
			return drawAgenda(t, size*13, size*10, size, "10T190000 Elternabend Schulkonzert "+last)
		}
		if samePicture(draw("Weber"), draw("Zimmer")) {
			t.Errorf("%d px: the third line of a title is missing", size)
		}
	}
}

// Nobody may read the last date on the tile as a free day when it is not.
func TestLastListedDayHasItsEvents(t *testing.T) {
	// 63 px are three lines of 14 px text: the 10th, 11th and 12th when nothing is on.
	if samePicture(drawAgenda(t, 400, 63, 14), drawAgenda(t, 400, 63, 14, "12T090000 Zahnarzt")) {
		t.Error("an event on the third day changes nothing")
	}
}

// In Chile the clocks skip midnight on Sunday, 6 September 2026.
func TestDatesAcrossADayWithoutMidnight(t *testing.T) {
	loc, err := time.LoadLocation("America/Santiago")
	if err != nil {
		t.Fatal(err)
	}
	items := buildItems(time.Date(2026, 9, 5, 0, 0, 0, 0, loc), 3, nil, "ddd D", "en")
	if items[0].title != "Sat 5" || items[1].title != "Sun 6" || items[2].title != "Mon 7" {
		t.Errorf("dates %q %q %q, want Sat 5, Sun 6, Mon 7", items[0].title, items[1].title, items[2].title)
	}
}
