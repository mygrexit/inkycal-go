package ical

import (
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"inkycal/internal/fetch"
	"inkycal/internal/fetch/fetchtest"
	"inkycal/internal/problem"
	"inkycal/internal/testkit"
)

func TestLoadURLsAndFiles(t *testing.T) {
	loc := testkit.Berlin(t)
	srv := httptest.NewServer(testkit.Answer(testICS))
	defer srv.Close()
	file := filepath.Join(t.TempDir(), "local.ics")
	testkit.WriteFile(t, file, strings.ReplaceAll(testICS, "Zahnarzt", "Lokal"))
	fc := fetch.New(t.TempDir())
	from := time.Date(2026, 10, 12, 0, 0, 0, 0, loc)
	ev, stale, err := Load(t.Context(), fc, []string{srv.URL}, []string{file}, from, from.AddDate(0, 0, 1), loc)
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
		ev, stale, err := Load(t.Context(), fetch.New(""), c.urls, c.files, from, from.AddDate(0, 0, 1), from.Location())
		var got []int
		for _, e := range ev {
			got = append(got, e.Source)
		}
		if !slices.Equal(got, c.sources) || (err != nil) != (c.sources == nil) || stale != (c.sources != nil) {
			t.Errorf("%d URLs, files %v: events from %v, stale %v, err %v", len(c.urls), c.files, got, stale, err)
		}
	}
}

// rrule-go panics on a weekly event in the year 0. That must not end the program, which
// has yet to set the wake alarm, nor hide the other calendars.
func TestLoadSurvivesAPanic(t *testing.T) {
	const year0 = "BEGIN:VCALENDAR\nBEGIN:VEVENT\nDTSTART:00000101\nRRULE:FREQ=WEEKLY\nSUMMARY:x\nEND:VEVENT\nEND:VCALENDAR\n"
	bad, good := httptest.NewServer(testkit.Answer(year0)), httptest.NewServer(testkit.Answer(testICS))
	defer bad.Close()
	defer good.Close()
	file := filepath.Join(t.TempDir(), "bad.ics")
	testkit.WriteFile(t, file, year0)
	from := time.Date(2026, 10, 12, 0, 0, 0, 0, testkit.Berlin(t))
	load := func(urls, files []string) ([]Event, bool, error) {
		return Load(t.Context(), fetch.New(""), urls, files, from, from.AddDate(0, 0, 1), from.Location())
	}

	ev, stale, err := load([]string{bad.URL, good.URL}, []string{file})
	if err != nil || len(ev) != 2 || !stale {
		t.Errorf("next to a good calendar: %d events, stale %v, err %v; want 2, true, none", len(ev), stale, err)
	}
	_, _, err = load([]string{bad.URL}, []string{file})
	for _, want := range []string{"calendar 1 panicked: ", file + " panicked: "} {
		if err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("on its own: err %v, want %q", err, want)
		}
	}
}

func TestLoadFailsWithoutCache(t *testing.T) {
	srv := httptest.NewServer(http.NotFoundHandler())
	srv.Close()
	fc := fetch.New("")
	fc.Attempts = 1
	now := time.Now()
	if _, _, err := Load(t.Context(), fc, []string{srv.URL}, nil, now, now.Add(time.Hour), time.UTC); err == nil {
		t.Fatal("expected error")
	}
}

func TestLoadKeepsWorkingCalendarsWhenOneFails(t *testing.T) {
	loc := testkit.Berlin(t)
	good := httptest.NewServer(testkit.Answer(testICS))
	defer good.Close()
	bad := httptest.NewServer(http.NotFoundHandler())
	bad.Close()
	fc := fetch.New("")
	fc.Attempts = 1
	from := time.Date(2026, 10, 12, 0, 0, 0, 0, loc)
	ev, stale, err := Load(t.Context(), fc, []string{bad.URL, good.URL}, nil, from, from.AddDate(0, 0, 1), loc)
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

// A web page (often a login page) instead of a calendar is reported, not shown as "no events".
func TestLoadRejectsWebPages(t *testing.T) {
	for body, want := range map[string]string{
		"<!DOCTYPE html><html><body>Sign in</body></html>": "not an iCalendar file (got HTML)",
		"hello": "not an iCalendar file",
	} {
		srv := httptest.NewServer(testkit.Answer(body))
		now := time.Now()
		_, _, err := Load(t.Context(), fetch.New(""), []string{srv.URL}, nil, now, now.AddDate(0, 1, 0), time.UTC)
		srv.Close()
		if err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("%q: err %v, want %q", body, err, want)
		}
	}
}

// Some waste and CalDAV exports answer an empty body when there are no events.
func TestLoadAcceptsEmptyCalendar(t *testing.T) {
	srv := httptest.NewServer(testkit.Answer(""))
	defer srv.Close()
	now := time.Now()
	ev, _, err := Load(t.Context(), fetch.New(""), []string{srv.URL}, nil, now, now.AddDate(0, 1, 0), time.UTC)
	if err != nil || len(ev) != 0 {
		t.Errorf("empty body: %v %v", ev, err)
	}
}

// A local file gets the same check: a saved web page is reported, not shown as "no events".
func TestLoadRejectsLocalWebPage(t *testing.T) {
	p := filepath.Join(t.TempDir(), "family.ics")
	testkit.WriteFile(t, p, "<!DOCTYPE html><html><body>Sign in</body></html>")
	now := time.Now()
	_, _, err := Load(t.Context(), fetch.New(""), nil, []string{p}, now, now.AddDate(0, 1, 0), time.UTC)
	if problem.Classify(err) != problem.NotCalendar || !strings.Contains(err.Error(), p) {
		t.Errorf("err %v, want a not-a-calendar error naming the file", err)
	}
}

// The login page of a public Wi-Fi must not take the place of the last good copy, which
// is shown when the next update finds the service down.
func TestLoginPageDoesNotReplaceTheCalendar(t *testing.T) {
	fc := fetchtest.Client(t, fetchtest.Answers(testICS, "<html>Please log in</html>"))
	from := time.Date(2026, 10, 12, 0, 0, 0, 0, testkit.Berlin(t))
	load := func() (int, bool, error) {
		ev, stale, err := Load(t.Context(), fc, []string{"https://example.com/a.ics"}, nil, from, from.AddDate(0, 0, 1), from.Location())
		return len(ev), stale, err
	}
	if n, stale, err := load(); n != 2 || stale || err != nil {
		t.Fatalf("%d events, stale %v, %v", n, stale, err)
	}
	if _, _, err := load(); problem.Classify(err) != problem.NotCalendar {
		t.Errorf("login page: %v", err)
	}
	if n, stale, err := load(); n != 2 || !stale || err != nil {
		t.Errorf("service down: %d events, stale %v, %v; want the 2 of the last good copy", n, stale, err)
	}
}
