package timefmt

import "time"

// Day is the start of the day n days after t's, in t's location. That is not always 00:00:
// in some zones the clocks skip the hour after midnight, and west of Greenwich time.Date
// then answers 23:00 of the day before.
func Day(t time.Time, n int) time.Time {
	y, m, d := t.Date()
	day := time.Date(y, m, d+n, 0, 0, 0, 0, t.Location())
	if day.Hour() == 23 {
		day = day.Add(time.Hour)
	}
	return day
}
