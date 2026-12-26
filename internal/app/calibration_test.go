package app

import (
	"cmp"
	"errors"
	"testing"
	"time"

	"inkycal/internal/render"
	"inkycal/internal/state"
)

func TestCalibration(t *testing.T) {
	o, d, _, _ := testOptions(t, "Dot")
	o.Settings.CalibrationHours = []int{10}
	mustCycle(t, o)
	mustCycle(t, o)
	if d.clears != 1 {
		t.Errorf("calibration must run once per hour, ran %d", d.clears)
	}
}

func TestDisableCalibration(t *testing.T) {
	o, d, _, _ := testOptions(t, "Dot")
	o.Settings.CalibrationHours = []int{10}
	o.Settings.DisableCalibration = true
	mustCycle(t, o)
	if d.clears != 0 {
		t.Errorf("disable_calibration must skip calibration, ran %d", d.clears)
	}
}

func TestCalibrateForcesNextRefresh(t *testing.T) {
	o, d, _, _ := testOptions(t, "Dot")
	mustCycle(t, o)
	if err := Calibrate(o); err != nil {
		t.Fatal(err)
	}
	res := mustCycle(t, o)
	if !res.Refreshed || d.shows != 2 || d.clears != 1 {
		t.Errorf("refreshed=%v shows=%d clears=%d", res.Refreshed, d.shows, d.clears)
	}
}

// brokenPanel is a panel that fails after it was cleared, or while it is.
type brokenPanel struct {
	*fakeDisplay
	clearErr error
	blank    bool // what one sees
}

func (d *brokenPanel) Clear(cycles int) error {
	d.blank = true
	return cmp.Or(d.fakeDisplay.Clear(cycles), d.clearErr)
}

func (d *brokenPanel) Show(f render.Frame) error {
	err := d.fakeDisplay.Show(f)
	d.blank = d.blank && err != nil
	return err
}

// A calibration wipes the panel. When it or the refresh after it fails, the next cycle draws
// the page again although its content is the same.
func TestFailedCalibrationIsRepairedByNextCycle(t *testing.T) {
	busy := errors.New("epd: panel stays busy")
	for name, fail := range map[string]func(*brokenPanel){
		"clearing fails": func(d *brokenPanel) { d.clearErr = busy },
		"showing fails":  func(d *brokenPanel) { d.err = busy },
	} {
		t.Run(name, func(t *testing.T) {
			o, _, _, _ := testOptions(t, "Dot")
			d := &brokenPanel{fakeDisplay: &fakeDisplay{}}
			clk := &testClock{t: time.Date(2026, 10, 10, 11, 0, 20, 0, time.UTC)}
			o.Display, o.Now, o.Settings.CalibrationHours = d, clk.now, []int{12}
			cycle := func() error { _, err := RunCycle(t.Context(), o); clk.advance(time.Hour); return err }
			if err := cycle(); err != nil {
				t.Fatal(err)
			}
			fail(d)
			if err := cycle(); !errors.Is(err, busy) {
				t.Fatalf("12:00: %v", err)
			}
			d.err, d.clearErr = nil, nil
			if err := cycle(); err != nil || d.blank {
				t.Errorf("panel blank: %v, err %v", d.blank, err)
			}
			// The same for `inkycal --mode clear`.
			fail(d)
			if err := Calibrate(o); !errors.Is(err, d.clearErr) {
				t.Errorf("--mode clear: %v", err)
			}
			d.err, d.clearErr = nil, nil
			if err := cycle(); err != nil || d.blank {
				t.Errorf("after --mode clear: panel blank: %v, err %v", d.blank, err)
			}
		})
	}
}

// A calibration takes minutes. A power cut during it leaves a white panel, which the state on
// disk must already say.
func TestCalibrationForgetsThePageBeforeClearing(t *testing.T) {
	o, _, _, _ := testOptions(t, "Dot")
	mustCycle(t, o)
	hashDuring := func(calibrate func()) (hash string) {
		o.Display = clearHook{&fakeDisplay{}, func() {
			st, err := state.Load(o.StateDir)
			if err != nil {
				t.Error(err)
			}
			hash = st.LastHash
		}}
		hash = "no calibration"
		calibrate()
		return hash
	}
	o.Settings.CalibrationHours = []int{10}
	if h := hashDuring(func() { mustCycle(t, o) }); h != "" {
		t.Errorf("cycle: state holds the hash %q while the panel is cleared", h)
	}
	mustCycle(t, o)
	mustClear := func() {
		if err := Calibrate(o); err != nil {
			t.Error(err)
		}
	}
	if h := hashDuring(mustClear); h != "" {
		t.Errorf("--mode clear: state holds the hash %q while the panel is cleared", h)
	}
}

type clearHook struct {
	*fakeDisplay
	clearing func()
}

func (d clearHook) Clear(int) error { d.clearing(); return nil }
