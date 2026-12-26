package timefmt

import (
	"testing"
	"time"
)

func TestFormat(t *testing.T) {
	ts := time.Date(2026, time.March, 5, 14, 7, 9, 0, time.UTC) // Thursday
	cases := []struct{ layout, lang, want string }{
		{"ddd D MMM", "en", "Thu 5 Mar"},
		{"ddd D MMM", "de", "Do 5 Mär"},
		{"dddd, D. MMMM YYYY", "de_DE", "Donnerstag, 5. März 2026"},
		{"HH:mm", "en", "14:07"},
		{"h:mm a", "en", "2:07 pm"},
		{"h A", "en", "2 PM"},
		{"D-MMM-YY", "en", "5-Mar-26"},
		{"DD.MM.YYYY HH:mm:ss", "de", "05.03.2026 14:07:09"},
		{"[Week] d", "en", "Week 4"},
		{"MMMM", "xx", "March"},
	}
	for _, c := range cases {
		if got := Format(ts, c.layout, c.lang); got != c.want {
			t.Errorf("Format(%q,%q) = %q, want %q", c.layout, c.lang, got, c.want)
		}
	}
}

// The rest of Arrow's tokens, which date_format in upstream settings may use; the wanted
// texts are what arrow 1.x prints.
func TestFormatDayAndZoneTokens(t *testing.T) {
	kolkata, err := time.LoadLocation("Asia/Kolkata")
	if err != nil {
		t.Fatal(err)
	}
	at := func(month time.Month, day int) time.Time { return time.Date(2026, month, day, 14, 7, 0, 0, kolkata) }
	for _, c := range []struct {
		t                  time.Time
		layout, lang, want string
	}{
		{at(3, 1), "ddd, MMM Do", "en", "Sun, Mar 1st"},
		{at(3, 2), "Do", "en", "2nd"}, {at(3, 3), "Do", "en", "3rd"}, {at(3, 4), "Do", "en", "4th"},
		{at(3, 11), "Do", "en", "11th"}, {at(3, 12), "Do", "en", "12th"}, {at(3, 13), "Do", "en", "13th"},
		{at(3, 21), "Do", "en", "21st"}, {at(3, 22), "Do", "en", "22nd"}, {at(3, 30), "Do", "en", "30th"},
		{at(3, 5), "dddd, Do MMMM", "de", "Donnerstag, 5. März"},
		{at(3, 5), "DDDD DDD", "en", "064 64"},
		{at(3, 5), "W", "en", "2026-W10-4"},
		{at(12, 31), "W", "en", "2026-W53-4"},
		{at(3, 5), "HH:mm ZZ", "en", "14:07 +05:30"},
		{at(3, 5), "HH:mmZ", "en", "14:07+0530"},
		{at(3, 5), "ZZZ", "en", "IST"},
	} {
		if got := Format(c.t, c.layout, c.lang); got != c.want {
			t.Errorf("Format(%s, %q, %q) = %q, want %q", c.t.Format(time.DateOnly), c.layout, c.lang, got, c.want)
		}
	}
}

func TestFormatMidnightAndNoon12h(t *testing.T) {
	if got := Format(time.Date(2026, 1, 1, 0, 5, 0, 0, time.UTC), "h:mm a", "en"); got != "12:05 am" {
		t.Errorf("midnight: %q", got)
	}
	if got := Format(time.Date(2026, 1, 1, 12, 0, 0, 0, time.UTC), "h a", "en"); got != "12 pm" {
		t.Errorf("noon: %q", got)
	}
}

func TestHumanizeDays(t *testing.T) {
	cases := []struct {
		days       int
		lang, want string
	}{
		{1, "en", "a day"}, {3, "en", "3 days"}, {7, "en", "a week"}, {15, "en", "2 weeks"},
		{1, "de", "ein Tag"}, {3, "de", "3 Tage"}, {8, "de", "eine Woche"}, {21, "de", "3 Wochen"},
	}
	for _, c := range cases {
		if got := HumanizeDays(c.days, c.lang); got != c.want {
			t.Errorf("HumanizeDays(%d,%q) = %q, want %q", c.days, c.lang, got, c.want)
		}
	}
}
