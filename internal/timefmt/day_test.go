package timefmt

import (
	"testing"
	"time"
)

// The clocks skip midnight on 6 September 2026 in Chile and on 24 April 2026 in Egypt.
func TestDayWithoutMidnight(t *testing.T) {
	for _, c := range []struct {
		zone string
		t    time.Time // on the zone's clock
		n    int
		want string
	}{
		{"America/Santiago", time.Date(2026, 9, 6, 9, 0, 0, 0, time.UTC), 0, "2026-09-06 01:00"},
		{"America/Santiago", time.Date(2026, 9, 5, 0, 0, 0, 0, time.UTC), 1, "2026-09-06 01:00"},
		{"America/Santiago", time.Date(2026, 9, 6, 1, 0, 0, 0, time.UTC), 1, "2026-09-07 00:00"},
		{"Africa/Cairo", time.Date(2026, 4, 24, 9, 0, 0, 0, time.UTC), 0, "2026-04-24 01:00"},
		{"Europe/Berlin", time.Date(2026, 3, 29, 9, 0, 0, 0, time.UTC), 1, "2026-03-30 00:00"},
		{"Europe/Berlin", time.Date(2026, 10, 31, 23, 0, 0, 0, time.UTC), 1, "2026-11-01 00:00"},
	} {
		loc, err := time.LoadLocation(c.zone)
		if err != nil {
			t.Fatal(err)
		}
		at := time.Date(c.t.Year(), c.t.Month(), c.t.Day(), c.t.Hour(), 0, 0, 0, loc)
		if got := Day(at, c.n).Format("2006-01-02 15:04"); got != c.want {
			t.Errorf("%s: %d days after %s: %s, want %s", c.zone, c.n, at.Format(time.RFC3339), got, c.want)
		}
	}
}
