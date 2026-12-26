package app

import (
	"context"
	"encoding/json"
	"errors"
	"slices"
	"sync"
	"testing"
	"testing/synctest"
	"time"

	"inkycal/internal/config"
	"inkycal/internal/modules"
	"inkycal/internal/render"
)

// startLoop runs Loop inside a synctest bubble and returns what ends it.
func startLoop(t *testing.T, o *Options) (stop func()) {
	ctx, cancel := context.WithCancel(t.Context())
	done := make(chan error, 1)
	go func() { done <- Loop(ctx, o) }()
	return func() {
		cancel()
		if err := <-done; err != nil && !errors.Is(err, context.Canceled) {
			t.Error(err)
		}
	}
}

// drawTimes collects the times pages were drawn for.
type drawTimes struct {
	mu    sync.Mutex
	times []time.Time
}

func (d *drawTimes) all() []time.Time { d.mu.Lock(); defer d.mu.Unlock(); return slices.Clone(d.times) }

// registry is a "Dot" module that notes when it draws.
func (d *drawTimes) registry() map[string]modules.Factory {
	return map[string]modules.Factory{"Dot": func(c config.Common, _ json.RawMessage) (modules.Module, error) {
		return notingModule{dotModule{c}, d}, nil
	}}
}

type notingModule struct {
	dotModule
	drawn *drawTimes
}

func (m notingModule) Generate(ctx context.Context, env *modules.Env) (*render.Canvas, error) {
	m.drawn.mu.Lock()
	m.drawn.times = append(m.drawn.times, env.Now)
	m.drawn.mu.Unlock()
	return m.dotModule.Generate(ctx, env)
}

func TestLoopPowersOff(t *testing.T) {
	o, _, _, s := testOptions(t, "Dot")
	if err := Loop(t.Context(), o); err != nil {
		t.Fatal(err)
	}
	if s.offs() != 1 {
		t.Error("PowerOff not called")
	}
}

func TestLoopStopsOnCancel(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		o, _, _, _ := testOptions(t, "Dot")
		o.Settings.ShutdownAfterRun = false
		ctx, cancel := context.WithTimeout(t.Context(), time.Second)
		defer cancel()
		if err := Loop(ctx, o); !errors.Is(err, context.DeadlineExceeded) {
			t.Errorf("got %v", err)
		}
	})
}

// A device that stayed on for a reason powers off soon after the reason is gone. With one
// update time a day it would otherwise run on battery for up to 24 hours.
func TestLoopPowersOffOnceNothingKeepsItOn(t *testing.T) {
	for name, tc := range map[string]struct {
		before, after func(*fakePiSugar, *fakeSystem)
	}{
		"USB unplugged after charging": {
			func(p *fakePiSugar, _ *fakeSystem) { p.plugged = true },
			func(p *fakePiSugar, _ *fakeSystem) { p.set(func() { p.plugged = false }) },
		},
		"maintenance file removed": {
			func(_ *fakePiSugar, s *fakeSystem) { s.maintenance = true },
			func(_ *fakePiSugar, s *fakeSystem) { s.set(func() { s.maintenance = false }) },
		},
		"one alarm command timed out": {
			func(p *fakePiSugar, _ *fakeSystem) { p.alarmErr = errors.New("i2c timeout") },
			func(p *fakePiSugar, _ *fakeSystem) { p.set(func() { p.alarmErr = nil }) },
		},
	} {
		t.Run(name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) { // starts at 2000-01-01 00:00 UTC
				o, d, p, s := testOptions(t, "Dot")
				o.Now, o.Settings.UpdateTimes = time.Now, config.StringList{"23:00"}
				tc.before(p, s)
				stop := startLoop(t, o)
				time.Sleep(10*time.Minute + 30*time.Second)
				if s.offs() != 0 {
					t.Fatal("powered off while it had to stay on")
				}
				tc.after(p, s)
				time.Sleep(90 * time.Second)
				stop()
				if s.offs() != 1 || d.shows != 1 {
					t.Errorf("%d power-offs, %d refreshes, want one of each", s.offs(), d.shows)
				}
				want := time.Date(2000, 1, 1, 23, 0, 0, 0, time.UTC)
				if last := p.alarms[len(p.alarms)-1]; !last.Equal(want) {
					t.Errorf("wakes at %s, want %s", last, want)
				}
			})
		})
	}
}

// Close to the next update the device waits for it instead of switching off and on again.
func TestLoopStaysOnForAnUpdateThatIsDue(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		o, _, p, s := testOptions(t, "Dot")
		drawn := &drawTimes{}
		o.Now, o.Registry, o.Settings.UpdateTimes = time.Now, drawn.registry(), config.StringList{"00:10", "23:00"}
		p.plugged = true
		stop := startLoop(t, o)
		time.Sleep(9*time.Minute + 30*time.Second)
		p.set(func() { p.plugged = false })
		time.Sleep(25 * time.Second)
		if s.offs() != 0 {
			t.Error("powered off seconds before the update")
		}
		time.Sleep(time.Minute)
		stop()
		if s.offs() != 1 || len(drawn.all()) != 2 {
			t.Errorf("%d power-offs, pages drawn at %v", s.offs(), drawn.all())
		}
	})
}

// A Pi without RTC starts with the time of its last shutdown. NTP corrects the clock some
// time after the first page: the next update follows the corrected clock, in either direction.
// An update that the clock jumps over is made up for at once.
func TestLoopFollowsACorrectedClock(t *testing.T) {
	right := time.Date(2026, 10, 10, 5, 50, 0, 0, time.UTC)
	for name, tc := range map[string]struct {
		boot time.Time
		want []string
	}{
		"clock was behind": {right.AddDate(0, 0, -2), []string{"8 05:50", "10 05:53", "10 06:00"}},
		"clock was ahead":  {right.AddDate(0, 0, 2), []string{"12 05:50", "10 06:00"}},
	} {
		t.Run(name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				o, _, _, _ := testOptions(t, "Dot")
				drawn := &drawTimes{}
				start, corrected := time.Now(), &testClock{t: tc.boot}
				o.PiSugar, o.Registry, o.Settings.UpdateTimes = nil, drawn.registry(), config.StringList{"06:00"}
				o.Now = func() time.Time { return corrected.now().Add(time.Since(start)) }
				stop := startLoop(t, o)
				time.Sleep(150 * time.Second)
				corrected.advance(right.Sub(tc.boot))
				time.Sleep(time.Hour)
				stop()
				var got []string
				for _, at := range drawn.all() {
					got = append(got, at.Format("2 15:04"))
				}
				if !slices.Equal(got, tc.want) {
					t.Errorf("pages drawn at %q, want %q", got, tc.want)
				}
			})
		})
	}
}

// flakyPlug is a device on USB power whose PiSugar fails to answer the n-th question for it.
type flakyPlug struct {
	*fakePiSugar
	fails, asked int
}

func (p *flakyPlug) PowerPlugged(context.Context) (bool, error) {
	if p.asked++; p.asked == p.fails {
		return false, errors.New("i2c timeout")
	}
	return true, nil
}

// While the device waits on USB power it asks every minute, up to 1440 times a day. One
// failed answer must not power it off, perhaps under the hands of someone working on it.
func TestLoopStaysOnWhenAUSBQueryFails(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		o, _, p, s := testOptions(t, "Dot")
		o.Now, o.Settings.UpdateTimes = time.Now, config.StringList{"23:00"}
		plug := &flakyPlug{fakePiSugar: p, fails: 40}
		o.PiSugar = plug
		stop := startLoop(t, o)
		time.Sleep(3 * time.Hour)
		stop()
		if plug.asked < plug.fails || s.offs() != 0 {
			t.Errorf("%d power-offs after %d questions, want none after more than %d", s.offs(), plug.asked, plug.fails)
		}
	})
}
