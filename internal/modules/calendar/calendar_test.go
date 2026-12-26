package calendar

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"inkycal/internal/fetch"
	"inkycal/internal/ical"
	"inkycal/internal/modules"
	"inkycal/internal/modules/modulestest"
	"inkycal/internal/render"
	"inkycal/internal/testkit"
)

var testICS = strings.Join([]string{
	"BEGIN:VCALENDAR",
	"VERSION:2.0",
	"PRODID:-//inkycal//test//EN",
	"BEGIN:VEVENT",
	"UID:1@test",
	"DTSTAMP:20261001T000000Z",
	"DTSTART:20261010T080000Z",
	"DTEND:20261010T090000Z",
	"SUMMARY:Zahnarzt",
	"END:VEVENT",
	"BEGIN:VEVENT",
	"UID:2@test",
	"DTSTAMP:20261001T000000Z",
	"DTSTART;VALUE=DATE:20261012",
	"DTEND;VALUE=DATE:20261013",
	"SUMMARY:Urlaub",
	"END:VEVENT",
	"END:VCALENDAR",
	"",
}, "\r\n")

func serveICS(t *testing.T) (url string, hits *atomic.Int32) {
	t.Helper()
	hits = &atomic.Int32{}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits.Add(1)
		io.WriteString(w, testICS)
	}))
	t.Cleanup(srv.Close)
	return srv.URL + "/cal.ics", hits
}

// cellRect returns the grid cell of a day as used by Generate.
func cellRect(t *testing.T, w, h, fontSize int, now time.Time, showEvents bool, day int) (x0, y0, x1, y1 int) {
	t.Helper()
	weeks := monthGrid(now.Year(), now.Month(), time.Monday)
	lh := render.NewCanvas(w, h, render.FontDefault, fontSize).LineHeight()
	l := computeLayout(w, h, lh, showEvents, len(weeks))
	for wi, week := range weeks {
		for col, d := range week {
			if d == day {
				x, y := l.cell(wi, col)
				return x, y, x + l.CellW, y + l.CellH
			}
		}
	}
	t.Fatalf("day %d not in grid", day)
	return
}

// cellInk reports ink inside the grid cell of a day (canvas size taken from c, font size 14).
func cellInk(t *testing.T, c *render.Canvas, now time.Time, showEvents bool, day int) (black, colour bool) {
	t.Helper()
	x0, y0, x1, y1 := cellRect(t, c.W, c.H, 14, now, showEvents, day)
	return modulestest.InkIn(c, x0, y0, x1, y1)
}

func TestNewRejectsTinySize(t *testing.T) {
	tiny := modulestest.Common(t, `{"size":[60,60],"padding_x":0,"padding_y":0,"fontsize":14}`)
	if _, err := Def.New(tiny, json.RawMessage(`{}`)); err == nil {
		t.Error("60x60 accepted")
	}
}

func TestGenerateWithEvents(t *testing.T) {
	loc := testkit.Berlin(t)
	now := time.Date(2026, 10, 10, 9, 0, 0, 0, loc)
	icsURL, hits := serveICS(t)
	common := modulestest.Common(t, `{"size":[480,400],"padding_x":10,"padding_y":10,"fontsize":14,"language":"en"}`)
	m, err := Def.New(common, json.RawMessage(fmt.Sprintf(
		`{"week_starts_on":"Monday","show_events":true,"ical_urls":%q,"ical_files":null,"date_format":"D MMM","time_format":"HH:mm"}`, icsURL)))
	if err != nil {
		t.Fatal(err)
	}
	env := &modules.Env{Now: now, Loc: loc, Fetch: fetch.New("")}

	c, err := m.Generate(context.Background(), env)
	if err != nil {
		t.Fatal(err)
	}
	if c.W != 460 || c.H != 380 {
		t.Fatalf("canvas = %dx%d", c.W, c.H)
	}
	if hits.Load() == 0 {
		t.Error("iCal URL was never fetched")
	}
	if _, colour := cellInk(t, c, now, true, 10); !colour {
		t.Error("today (10th) has no red circle")
	}
	if _, colour := cellInk(t, c, now, true, 12); !colour {
		t.Error("event day (12th) has no red border")
	}
	if _, colour := cellInk(t, c, now, true, 20); colour {
		t.Error("day without events (20th) has red ink")
	}
	weeks := monthGrid(2026, time.October, time.Monday)
	l := computeLayout(460, 380, render.NewCanvas(460, 380, render.FontDefault, 14).LineHeight(), true, len(weeks))
	// +2 skips the bottom edge of the last grid row.
	if black, _ := modulestest.InkIn(c, 0, c.H-l.EventsH+2, c.W, c.H); !black {
		t.Error("events list area is empty")
	}
}

func TestGenerateWithoutEventsSkipsFetch(t *testing.T) {
	loc := testkit.Berlin(t)
	now := time.Date(2026, 10, 10, 9, 0, 0, 0, loc)
	icsURL, hits := serveICS(t)
	common := modulestest.Common(t, `{"size":[480,400],"padding_x":10,"padding_y":10,"fontsize":14,"language":"de"}`)
	m, err := Def.New(common, json.RawMessage(fmt.Sprintf(`{"show_events":"False","ical_urls":%q}`, icsURL)))
	if err != nil {
		t.Fatal(err)
	}
	c, err := m.Generate(context.Background(), &modules.Env{Now: now, Loc: loc, Fetch: fetch.New("")})
	if err != nil {
		t.Fatal(err)
	}
	if hits.Load() != 0 {
		t.Error("show_events=false still fetched the calendar")
	}
	if _, colour := cellInk(t, c, now, false, 10); !colour {
		t.Error("today circle missing")
	}
}

// The sentence for an empty list is longer than a narrow tile is wide.
func TestNoEventsTextStaysOnTheTile(t *testing.T) {
	loc := testkit.Berlin(t)
	for w := Meta.MinW; w <= 240; w += 10 {
		common := modulestest.Common(t, fmt.Sprintf(`{"size":[%d,300],"fontsize":12,"language":"de"}`, w))
		m, err := Def.New(common, json.RawMessage(`{}`))
		if err != nil {
			t.Fatal(err)
		}
		c, err := m.Generate(context.Background(), &modules.Env{Now: time.Date(2026, 10, 10, 9, 0, 0, 0, loc), Loc: loc})
		if err != nil {
			t.Fatal(err)
		}
		l := computeLayout(w, 300, 12, true, 5)
		if cut, _ := modulestest.InkIn(c, w-1, l.EventsY, w, c.H); cut {
			t.Errorf("%d px wide: the text runs off the right edge", w)
		}
	}
}

// A date_format without the day of the month words two Mondays alike; they stay two groups.
func TestDaysWithTheSameTextStayApart(t *testing.T) {
	loc := testkit.Berlin(t)
	at := func(day int) ical.Event {
		start := time.Date(2026, 10, day, 10, 0, 0, 0, loc)
		return ical.Event{Title: "Chor", Start: start, End: start.Add(time.Hour)}
	}
	common := modulestest.Common(t, `{"size":[460,380],"fontsize":14,"language":"en"}`)
	mod, err := Def.New(common, json.RawMessage(`{"date_format":"ddd"}`))
	if err != nil {
		t.Fatal(err)
	}
	c := render.NewCanvas(460, 380, render.FontDefault, 14)
	l := computeLayout(c.W, c.H, c.LineHeight(), true, 5)
	mod.(*Module).drawEvents(c, l, time.Date(2026, 10, 10, 9, 0, 0, 0, loc), []ical.Event{at(12), at(19)})
	second := l.EventsY + l.Body*3/2 + l.Body/2 // below the first row
	if named, _ := modulestest.InkIn(c, 0, second, 2*l.Body, c.H); !named {
		t.Error("the second Monday is listed without its day")
	}
}

// On a tile with room for one event, the event says more than "+ 2 more".
func TestSmallTileShowsAnEvent(t *testing.T) {
	now := time.Date(2026, 10, 10, 9, 0, 0, 0, time.UTC)
	picture := func(h, fontSize int, title string) string {
		common := modulestest.Common(t, fmt.Sprintf(`{"size":[1200,%d],"fontsize":%d,"language":"en"}`, h, fontSize))
		mod, err := Def.New(common, json.RawMessage(`{}`))
		if err != nil {
			t.Fatal(err)
		}
		c := render.NewCanvas(1200, h, render.FontDefault, fontSize)
		events := []ical.Event{{Title: title}, {Title: "Chor"}}
		for i := range events {
			events[i].Start = now.Add(time.Hour)
			events[i].End = now.Add(2 * time.Hour)
		}
		mod.(*Module).drawEvents(c, computeLayout(c.W, c.H, fontSize, true, 5), now, events)
		return string(c.Black.Pix)
	}
	for _, fontSize := range []int{34, 40, 60} {
		if picture(Meta.MinH, fontSize, "A") == picture(Meta.MinH, fontSize, "B") {
			t.Errorf("%d px: the first event is not shown", fontSize)
		}
	}
}
