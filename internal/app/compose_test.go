package app

import (
	"context"
	"encoding/json"
	"errors"
	"testing"
	"time"

	"inkycal/internal/config"
	"inkycal/internal/problem"
)

func TestComposeWithoutCycle(t *testing.T) {
	o, d, p, _ := testOptions(t, "Dot", "Fail")
	got, err := Compose(t.Context(), o.composeOptions(), o.Now())
	if err != nil {
		t.Fatal(err)
	}
	if w, h := d.Size(); got.Canvas.W != h || got.Canvas.H != w {
		t.Errorf("canvas %dx%d for panel %dx%d", got.Canvas.W, got.Canvas.H, w, h)
	}
	if len(got.Modules) != 2 || got.Modules[0].Err != nil || got.Modules[1].Err == nil {
		t.Errorf("statuses %+v", got.Modules)
	}
	// Compose must not touch the display, the alarm or the state.
	if d.shows != 0 || len(p.alarms) != 0 {
		t.Errorf("side effects: shows=%d alarms=%v", d.shows, p.alarms)
	}
	if got.Took <= 0 || got.Took > time.Minute {
		t.Errorf("took %v", got.Took)
	}
}

// Compose takes settings leniently whoever built them: a broken style in settings made
// in memory fails its tile, not the page.
func TestComposeIsLenientForSettingsInMemory(t *testing.T) {
	o, _, _, _ := testOptions(t, "Dot", "Dot")
	o.Settings.Modules[1].Config = json.RawMessage(`{"size":[480,200],"padding_x":10,"padding_y":10,"style":{"scale":3}}`)
	got, err := Compose(t.Context(), o.composeOptions(), o.Now())
	if err != nil {
		t.Fatal(err)
	}
	if got.Modules[0].Err != nil || problem.Classify(got.Modules[1].Err) != problem.Style {
		t.Errorf("statuses %+v", got.Modules)
	}
}

// Without an info line nobody needs the battery level, and asking the PiSugar takes time.
func TestBatteryIsReadForTheInfoLineOnly(t *testing.T) {
	for _, info := range []config.FlexBool{true, false} {
		o, _, _, _ := testOptions(t, "Dot")
		o.Settings.InfoSection = info
		asked := false
		c := o.composeOptions()
		c.Battery = func(context.Context) (float64, error) { asked = true; return 50, nil }
		if _, err := Compose(t.Context(), c, o.Now()); err != nil {
			t.Fatal(err)
		}
		if asked != bool(info) {
			t.Errorf("info line %v: battery read %v", info, asked)
		}
	}
}

func TestInfoText(t *testing.T) {
	now := time.Date(2026, 10, 10, 9, 5, 0, 0, time.UTC)
	oc := []ModuleStatus{{}, {Err: errors.New("x")}, {Stale: true}}
	got := infoText(now, false, oc, new(15.0))
	if got != "10 Oct @ 09:05  im 2: X  im 3: cache  Low battery! (15%)" {
		t.Errorf("%q", got)
	}
	if got := infoText(now, true, nil, new(80.0)); got != "Battery: 80%" {
		t.Errorf("%q", got)
	}
}

func TestInfoTextRoundsBatteryWithImageHash(t *testing.T) {
	now := time.Date(2026, 10, 10, 9, 5, 0, 0, time.UTC)
	if got := infoText(now, true, nil, new(87.4)); got != "Battery: 80%" {
		t.Errorf("image_hash on: %q", got)
	}
	if got := infoText(now, false, nil, new(87.4)); got != "10 Oct @ 09:05  Battery: 87%" {
		t.Errorf("image_hash off: %q", got)
	}
}
