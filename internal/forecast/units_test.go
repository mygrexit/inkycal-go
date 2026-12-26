package forecast

import (
	"testing"
	"time"

	"inkycal/internal/testkit"
)

func TestBeaufort(t *testing.T) {
	cases := []struct {
		mps  float64
		want int
	}{{0, 0}, {0.29, 0}, {0.3, 1}, {1.5, 1}, {5.5, 4}, {7.9, 4}, {32.6, 11}, {40, 12}}
	for _, c := range cases {
		if got := Beaufort(c.mps); got != c.want {
			t.Errorf("Beaufort(%v) = %d, want %d", c.mps, got, c.want)
		}
	}
}

func TestTempText(t *testing.T) {
	f := Units{Fahrenheit: true}
	if f.Temp(0) != 32 || f.Temp(100) != 212 {
		t.Errorf("Fahrenheit wrong: %v %v", f.Temp(0), f.Temp(100))
	}
	for celsius, want := range map[float64][2]string{7.4: {"7°", "45°"}, -1.6: {"-2°", "29°"}, -0.4: {"0°", "31°"}} {
		if c, f := (Units{}).TempText(celsius), f.TempText(celsius); c != want[0] || f != want[1] {
			t.Errorf("%v °C is written %s and %s, want %s and %s", celsius, c, f, want[0], want[1])
		}
	}
}

func TestSunTimes(t *testing.T) {
	loc := testkit.Berlin(t)
	c := Current{Sunrise: time.Date(2026, 10, 13, 7, 4, 0, 0, loc), Sunset: time.Date(2026, 10, 13, 18, 48, 0, 0, loc)}
	if rise, set := (Units{}).SunTimes(c); rise != "7:04" || set != "18:48" {
		t.Errorf("24 h: %s, %s", rise, set)
	}
	if rise, set := (Units{Hour12: true}).SunTimes(c); rise != "7:04 am" || set != "6:48 pm" {
		t.Errorf("12 h: %s, %s", rise, set)
	}
	if rise, set := (Units{}).SunTimes(Current{}); rise != "" || set != "" {
		t.Errorf("polar night: %q, %q, want none", rise, set)
	}
}

func TestWindLevel(t *testing.T) {
	for _, c := range []struct {
		mps  float64
		want int
	}{{0, 1}, {5.4, 1}, {5.5, 2}, {10.7, 2}, {10.8, 3}, {25, 3}} {
		if got := WindLevel(c.mps); got != c.want {
			t.Errorf("WindLevel(%v) = %d, want %d", c.mps, got, c.want)
		}
	}
}
