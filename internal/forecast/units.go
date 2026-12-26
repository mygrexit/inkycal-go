package forecast

import (
	"math"
	"strconv"

	"inkycal/internal/timefmt"
)

// Units are how a view writes temperatures and times of the day.
type Units struct {
	Fahrenheit bool
	Hour12     bool
}

// Temp converts °C to the unit shown.
func (u Units) Temp(celsius float64) float64 {
	if u.Fahrenheit {
		return celsius*9.0/5.0 + 32.0
	}
	return celsius
}

// TempText writes a temperature given in °C in the unit shown: "14°".
func (u Units) TempText(celsius float64) string { return Degrees(u.Temp(celsius)) }

// Degrees writes a temperature that is already in the unit shown.
func Degrees(t float64) string { return strconv.Itoa(int(math.Round(t))) + "°" }

// SunTimes writes c's sunrise and sunset, "" when there are none (polar day or night).
func (u Units) SunTimes(c Current) (rise, set string) {
	if c.Sunrise.IsZero() {
		return "", ""
	}
	clock := "H:mm"
	if u.Hour12 {
		clock = "h:mm a"
	}
	return timefmt.Format(c.Sunrise, clock, "en"), timefmt.Format(c.Sunset, clock, "en")
}

// Beaufort converts m/s to the Beaufort scale (thresholds from the Python wrapper).
func Beaufort(mps float64) int {
	thresholds := []float64{0.3, 1.6, 3.4, 5.5, 8.0, 10.8, 13.9, 17.2, 20.8, 24.5, 28.5, 32.7}
	for i, t := range thresholds {
		if mps < t {
			return i
		}
	}
	return 12
}

// WindLevel buckets a mean wind speed: Beaufort ≤3 calm (1), 4–5 breezy (2), ≥6 strong (3).
func WindLevel(mps float64) int {
	switch b := Beaufort(mps); {
	case b >= 6:
		return 3
	case b >= 4:
		return 2
	default:
		return 1
	}
}
