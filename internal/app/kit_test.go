package app

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"path/filepath"
	"sync"
	"testing"
	"time"

	"inkycal/internal/config"
	"inkycal/internal/fetch"
	"inkycal/internal/modules"
	"inkycal/internal/modules/modulestest"
	"inkycal/internal/render"
	"inkycal/internal/testkit"
)

type fakeDisplay struct {
	shows, clears int
	err           error
	last          render.Frame
}

func (d *fakeDisplay) Size() (int, int)          { return 800, 480 }
func (d *fakeDisplay) Show(f render.Frame) error { d.shows++; d.last = f; return d.err }
func (d *fakeDisplay) Clear(cycles int) error    { d.clears += cycles; return nil }

// fakePiSugar and fakeSystem can be changed with set while a loop runs.
type fakePiSugar struct {
	mu               sync.Mutex
	alarms           []time.Time
	alarmErr         error
	failAfter        int // SetAlarm fails once more than failAfter alarms were set (0 = never)
	plugged          bool
	rtcToPi, piToRTC int
}

func (p *fakePiSugar) set(change func())                        { p.mu.Lock(); defer p.mu.Unlock(); change() }
func (p *fakePiSugar) Battery(context.Context) (float64, error) { return 81, nil }

func (p *fakePiSugar) PowerPlugged(context.Context) (plugged bool, err error) {
	p.set(func() { plugged = p.plugged })
	return plugged, nil
}

func (p *fakePiSugar) RTCToPi(context.Context) error { p.set(func() { p.rtcToPi++ }); return nil }
func (p *fakePiSugar) PiToRTC(context.Context) error { p.set(func() { p.piToRTC++ }); return nil }

func (p *fakePiSugar) SetAlarm(_ context.Context, t time.Time, _ int) error {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.alarms = append(p.alarms, t)
	if p.failAfter > 0 && len(p.alarms) > p.failAfter {
		return errors.New("i2c timeout")
	}
	return p.alarmErr
}

type fakeSystem struct {
	mu                  sync.Mutex
	synced, maintenance bool
	powerOffs           int
}

func (s *fakeSystem) set(change func())        { s.mu.Lock(); defer s.mu.Unlock(); change() }
func (s *fakeSystem) offs() (n int)            { s.set(func() { n = s.powerOffs }); return n }
func (s *fakeSystem) NTPSynced() (synced bool) { s.set(func() { synced = s.synced }); return synced }
func (s *fakeSystem) Uptime() time.Duration    { return 12 * time.Second }
func (s *fakeSystem) PowerOff() error          { s.set(func() { s.powerOffs++ }); return nil }

func (s *fakeSystem) Maintenance() (exists bool) {
	s.set(func() { exists = s.maintenance })
	return exists
}

// dotModule draws a dot; failModule always fails.
type dotModule struct{ c config.Common }

func (m dotModule) Generate(ctx context.Context, env *modules.Env) (*render.Canvas, error) {
	w, h := m.c.InnerSize()
	cv := render.NewCanvas(w, h, render.FontDefault, 14)
	cv.FillCircle(w/2, h/2, 5, render.InkColour)
	return cv, nil
}

type failModule struct{}

func (failModule) Generate(context.Context, *modules.Env) (*render.Canvas, error) {
	return nil, errors.New("boom")
}

var testRegistry = map[string]modules.Factory{
	"Dot":   func(c config.Common, _ json.RawMessage) (modules.Module, error) { return dotModule{c}, nil },
	"Fail":  func(config.Common, json.RawMessage) (modules.Module, error) { return failModule{}, nil },
	"Panic": func(config.Common, json.RawMessage) (modules.Module, error) { panic("broken module") },
	"Wait":  func(config.Common, json.RawMessage) (modules.Module, error) { return waitModule{}, nil },
}

// waitModule waits for its data until the cycle gives up, like a fetch that never answers.
type waitModule struct{}

func (waitModule) Generate(ctx context.Context, _ *modules.Env) (*render.Canvas, error) {
	<-ctx.Done()
	return nil, fmt.Errorf("wait: GET https://slow.example: %w", ctx.Err())
}

func testOptions(t *testing.T, names ...string) (*Options, *fakeDisplay, *fakePiSugar, *fakeSystem) {
	t.Helper()
	s := &config.Settings{
		Model: "epd_7_in_5_v2_colour", UpdateInterval: 60, InfoSection: true, InfoSectionHeight: 40,
		CalibrationCycles: 1, ImageHash: true, UsePiSugar: true, ShutdownAfterRun: true,
	}
	for i, n := range names {
		s.Modules = append(s.Modules, config.ModuleEntry{Position: config.FlexInt(i + 1), Name: n,
			Config: json.RawMessage(`{"size":[480,200],"padding_x":10,"padding_y":10}`)})
	}
	d, p, sys := &fakeDisplay{}, &fakePiSugar{}, &fakeSystem{}
	now := time.Date(2026, 10, 10, 10, 7, 0, 0, time.UTC)
	return &Options{
		Settings: s, StateDir: t.TempDir(), Display: d, PiSugar: p, System: sys,
		Fetch: fetch.New(""), Loc: time.UTC, Now: func() time.Time { return now }, Registry: testRegistry,
	}, d, p, sys
}

// mustCycle runs a cycle that has to succeed.
func mustCycle(t *testing.T, o *Options) Result {
	t.Helper()
	res, err := RunCycle(t.Context(), o)
	if err != nil {
		t.Fatal(err)
	}
	return res
}

// loadSettings reads body the way the device reads settings.json.
func loadSettings(t testing.TB, body string) *config.Settings {
	t.Helper()
	path := filepath.Join(t.TempDir(), "settings.json")
	testkit.WriteFile(t, path, body)
	s, err := config.Load(path)
	if err != nil {
		t.Fatal(err)
	}
	return s
}

func inkOn(c *render.Canvas) (black, colour bool) { return modulestest.InkIn(c, 0, 0, c.W, c.H) }

// testClock is a goroutine-safe fake clock (the display runs in its own goroutine).
type testClock struct {
	mu sync.Mutex
	t  time.Time
}

func (c *testClock) now() time.Time {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.t
}

func (c *testClock) set(t time.Time) { c.mu.Lock(); c.t = t; c.mu.Unlock() }

func (c *testClock) advance(d time.Duration) {
	c.mu.Lock()
	c.t = c.t.Add(d)
	c.mu.Unlock()
}
