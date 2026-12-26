package app

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"inkycal/internal/config"
	"inkycal/internal/fetch"
	"inkycal/internal/i18n"
	"inkycal/internal/layout"
	"inkycal/internal/modules"
	"inkycal/internal/problem"
	"inkycal/internal/render"
	"inkycal/internal/state"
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

func (p *fakePiSugar) set(change func()) { p.mu.Lock(); defer p.mu.Unlock(); change() }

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

func (s *fakeSystem) set(change func()) { s.mu.Lock(); defer s.mu.Unlock(); change() }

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

func TestRunCycleRefreshesSetsAlarmAndPowersOff(t *testing.T) {
	o, d, p, _ := testOptions(t, "Dot")
	res, err := RunCycle(context.Background(), o)
	if err != nil {
		t.Fatal(err)
	}
	if d.shows != 1 || !res.Refreshed {
		t.Errorf("shows=%d refreshed=%v", d.shows, res.Refreshed)
	}
	want := time.Date(2026, 10, 10, 11, 0, 0, 0, time.UTC)
	if len(p.alarms) != 1 || !p.alarms[0].Equal(want) || !res.Wake.Equal(want) {
		t.Errorf("alarm %v wake %v", p.alarms, res.Wake)
	}
	if !res.PowerOff {
		t.Error("expected power off")
	}
	st, _ := state.Load(o.StateDir)
	if st.LastHash == "" || st.Counter != 1 {
		t.Errorf("state %+v", st)
	}
}

func TestRunCycleSkipsUnchangedImage(t *testing.T) {
	o, d, _, _ := testOptions(t, "Dot")
	RunCycle(context.Background(), o)
	res, _ := RunCycle(context.Background(), o)
	if d.shows != 1 || res.Refreshed {
		t.Errorf("second identical cycle refreshed: shows=%d", d.shows)
	}
	o.Settings.ImageHash = false
	RunCycle(context.Background(), o)
	if d.shows != 2 {
		t.Error("without image_hash every cycle must refresh")
	}
}

func TestRunCycleModuleErrorStillShows(t *testing.T) {
	o, d, _, _ := testOptions(t, "Dot", "Fail", "Missing")
	res, err := RunCycle(context.Background(), o)
	if err != nil {
		t.Fatal(err)
	}
	if len(res.ModuleErrors) != 2 || d.shows != 1 || !res.PowerOff {
		t.Errorf("errors=%v shows=%d poweroff=%v", res.ModuleErrors, d.shows, res.PowerOff)
	}
	st, _ := state.Load(o.StateDir)
	if st.Counter != 0 {
		t.Errorf("counter must reset on errors, got %d", st.Counter)
	}
}

func TestPowerOffGuards(t *testing.T) {
	cases := map[string]func(*Options, *fakePiSugar, *fakeSystem){
		"maintenance": func(o *Options, p *fakePiSugar, s *fakeSystem) { s.maintenance = true },
		"usb power":   func(o *Options, p *fakePiSugar, s *fakeSystem) { p.plugged = true },
		"alarm fails": func(o *Options, p *fakePiSugar, s *fakeSystem) { p.alarmErr = errors.New("i2c") },
		"disabled":    func(o *Options, p *fakePiSugar, s *fakeSystem) { o.Settings.ShutdownAfterRun = false },
		"no pisugar":  func(o *Options, p *fakePiSugar, s *fakeSystem) { o.PiSugar = nil },
	}
	for name, mutate := range cases {
		o, _, p, s := testOptions(t, "Dot")
		mutate(o, p, s)
		res, _ := RunCycle(context.Background(), o)
		if res.PowerOff {
			t.Errorf("%s: must not power off", name)
		}
	}
}

func TestClockSync(t *testing.T) {
	o, _, p, s := testOptions(t, "Dot")
	RunCycle(context.Background(), o)
	if p.rtcToPi != 1 || p.piToRTC != 0 {
		t.Errorf("unsynced: rtcToPi=%d piToRTC=%d", p.rtcToPi, p.piToRTC)
	}
	s.synced = true
	RunCycle(context.Background(), o)
	if p.rtcToPi != 1 || p.piToRTC != 1 {
		t.Errorf("synced: rtcToPi=%d piToRTC=%d", p.rtcToPi, p.piToRTC)
	}
}

// lateServer is a pisugar-server that is still starting: its first commands fail. Then the RTC
// sets the clock.
type lateServer struct {
	*fakePiSugar
	failing int
	clock   *testClock
	rtc     time.Time
}

func (p *lateServer) RTCToPi(context.Context) error {
	if p.failing > 0 {
		p.failing--
		return errors.New("connection refused")
	}
	p.clock.set(p.rtc)
	return nil
}

// Without NTP the system clock starts with the time of the last shutdown. An alarm planned
// with it may have passed in RTC time: the PiSugar would sleep until the next day.
func TestAlarmWaitsForTheClockFromTheRTC(t *testing.T) {
	o, _, p, _ := testOptions(t, "Dot")
	clk := &testClock{t: time.Date(2026, 10, 10, 10, 1, 30, 0, time.UTC)}
	o.Now = clk.now
	o.PiSugar = &lateServer{fakePiSugar: p, failing: 1, clock: clk, rtc: time.Date(2026, 10, 10, 11, 0, 20, 0, time.UTC)}
	res, err := RunCycle(t.Context(), o)
	if err != nil {
		t.Fatal(err)
	}
	if want := time.Date(2026, 10, 10, 12, 0, 0, 0, time.UTC); !p.alarms[0].Equal(want) || !res.Wake.Equal(want) {
		t.Errorf("woken at 11:00:20, alarm at %s, planned %s, want 12:00", p.alarms[0], res.Wake)
	}
}

// syncingNetwork brings the time with the network, as timesyncd does.
type syncingNetwork struct {
	fakeNetwork
	sync func()
}

func (n *syncingNetwork) Wait(context.Context, time.Duration) bool { n.sync(); return true }

// The RTC restarts in 2000 after an empty battery. NTP corrects the clock while the cycle waits
// for the network: the page and the next update follow the right time.
func TestPageFollowsNTPDuringNetworkWait(t *testing.T) {
	o, _, _, s := testOptions(t, "Dot")
	drawn := &drawTimes{}
	right := time.Date(2026, 10, 10, 6, 5, 0, 0, time.UTC)
	clk := &testClock{t: time.Date(2000, 1, 1, 0, 0, 30, 0, time.UTC)}
	o.Now, o.Registry, o.Settings.UpdateTimes = clk.now, drawn.registry(), config.StringList{"06:00"}
	o.Network = &syncingNetwork{sync: func() { clk.set(right); s.synced = true }}
	res, err := RunCycle(t.Context(), o)
	if err != nil {
		t.Fatal(err)
	}
	if got := drawn.all(); len(got) != 1 || !got[0].Equal(right) || !res.Wake.Equal(right.Add(24*time.Hour-5*time.Minute)) {
		t.Errorf("page drawn for %v, next update %s", got, res.Wake)
	}
}

func TestCalibration(t *testing.T) {
	o, d, _, _ := testOptions(t, "Dot")
	o.Settings.CalibrationHours = []int{10}
	RunCycle(context.Background(), o)
	RunCycle(context.Background(), o)
	if d.clears != 1 {
		t.Errorf("calibration must run once per hour, ran %d", d.clears)
	}
}

func TestNoModulesShowsAHint(t *testing.T) {
	o, d, _, _ := testOptions(t, "Dot")
	o.Settings.Modules = nil
	o.Settings.InfoSection = false // only the hint may ink the panel
	RunCycle(context.Background(), o)
	inked := false
	for _, b := range d.last.Black {
		inked = inked || b != 0xFF
	}
	if d.shows != 1 || !inked {
		t.Errorf("shows=%d inked=%v: an empty settings.json must not leave a blank panel", d.shows, inked)
	}
}

func TestDisableCalibration(t *testing.T) {
	o, d, _, _ := testOptions(t, "Dot")
	o.Settings.CalibrationHours = []int{10}
	o.Settings.DisableCalibration = true
	RunCycle(context.Background(), o)
	if d.clears != 0 {
		t.Errorf("disable_calibration must skip calibration, ran %d", d.clears)
	}
}

func TestInfoText(t *testing.T) {
	now := time.Date(2026, 10, 10, 9, 5, 0, 0, time.UTC)
	oc := []ModuleStatus{{}, {Err: errors.New("x")}, {Stale: true}}
	got := infoText(now, false, oc, 15, true)
	if got != "10 Oct @ 09:05  im 2: X  im 3: cache  Low battery! (15%)" {
		t.Errorf("%q", got)
	}
	if got := infoText(now, true, nil, 80, true); got != "Battery: 80%" {
		t.Errorf("%q", got)
	}
}

// blockingNetwork waits for a network that does not come until the cycle is stopped.
type blockingNetwork struct {
	fakeNetwork
	waiting chan struct{}
}

func (n *blockingNetwork) Wait(ctx context.Context, _ time.Duration) bool {
	close(n.waiting)
	<-ctx.Done()
	return false
}

// `systemctl stop inkycal-go` or a reboot during a cycle: the cancelled modules must not
// replace the good page with error hints, and the Pi must not power off under an SSH session.
func TestStoppedCycleLeavesPanelAndPowerAlone(t *testing.T) {
	o, d, _, s := testOptions(t, "Wait")
	o.Settings.CalibrationHours = []int{10}
	n := &blockingNetwork{waiting: make(chan struct{})}
	o.Network = n
	ctx, cancel := context.WithCancel(t.Context())
	done := make(chan error)
	go func() { done <- Loop(ctx, o) }()
	<-n.waiting
	cancel()
	if err := <-done; !errors.Is(err, context.Canceled) {
		t.Errorf("loop returned %v", err)
	}
	if s.powerOffs != 0 || d.shows != 0 || d.clears != 0 {
		t.Errorf("%d power-offs, %d refreshes, %d calibrations", s.powerOffs, d.shows, d.clears)
	}
}

// eventDuringShow is a panel during whose refresh something happens.
type eventDuringShow struct {
	*fakeDisplay
	radioOff <-chan struct{}
	event    func()
}

func (d eventDuringShow) Show(f render.Frame) error {
	<-d.radioOff
	d.event()
	return d.fakeDisplay.Show(f)
}

// Plugging in USB power is the way back in, also while the panel refreshes, which is when one
// sees that the Pi is awake (51 s on the 12.48").
func TestUSBPluggedInDuringRefreshKeepsDeviceOn(t *testing.T) {
	o, d, p, _ := testOptions(t, "Dot")
	n := &fakeNetwork{up: true, offCh: make(chan struct{})} // radio off: the cycle means to power off
	o.Network = n
	o.Display = eventDuringShow{d, n.offCh, func() { p.set(func() { p.plugged = true }) }}
	res, err := RunCycle(t.Context(), o)
	if err != nil {
		t.Fatal(err)
	}
	if res.PowerOff || n.on != 2 {
		t.Errorf("power off %v, radio switched on %d times, want 2 (start, staying on)", res.PowerOff, n.on)
	}
}

// Stopped after the radio went off for the refresh: it comes back on, or the Pi would run on
// without a way to reach it.
func TestStopDuringRefreshSwitchesRadioBackOn(t *testing.T) {
	o, d, _, s := testOptions(t, "Dot")
	n := &fakeNetwork{up: true, offCh: make(chan struct{})}
	ctx, cancel := context.WithCancel(t.Context())
	o.Network, o.Display = n, eventDuringShow{d, n.offCh, cancel}
	if err := Loop(ctx, o); !errors.Is(err, context.Canceled) {
		t.Errorf("loop returned %v", err)
	}
	if s.powerOffs != 0 || d.shows != 1 || n.off != 1 || n.on != 2 { // on: at the start and after the refresh
		t.Errorf("power-offs %d, shows %d, radio off %d, on %d", s.powerOffs, d.shows, n.off, n.on)
	}
}

func TestTimingsWritten(t *testing.T) {
	o, _, _, _ := testOptions(t, "Dot")
	res, _ := RunCycle(context.Background(), o)
	if res.Timings.Boot != 12*time.Second {
		t.Errorf("boot %v", res.Timings.Boot)
	}
	data, err := os.ReadFile(filepath.Join(o.StateDir, "timings.csv"))
	if err != nil || !strings.HasPrefix(string(data), "2026-10-10T10:07:00Z,12.00,") {
		t.Errorf("timings.csv: %q %v", data, err)
	}
}

func TestRunCycleBadModuleSizeDoesNotPanic(t *testing.T) {
	o, d, _, _ := testOptions(t, "Dot", "Dot")
	o.Settings.Modules[1].Config = json.RawMessage(`{"size":[480,10],"padding_x":10,"padding_y":10}`)
	o.Settings.Modules = append(o.Settings.Modules, config.ModuleEntry{Position: 3, Name: "Dot", Config: json.RawMessage(`{"padding_x":10}`)})
	res, err := RunCycle(context.Background(), o)
	if err != nil {
		t.Fatal(err)
	}
	if len(res.ModuleErrors) != 2 || d.shows != 1 || !res.PowerOff {
		t.Errorf("errors=%v shows=%d poweroff=%v", res.ModuleErrors, d.shows, res.PowerOff)
	}
}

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

// slowDisplay advances the clock while "refreshing", like a calibration run.
type slowDisplay struct {
	*fakeDisplay
	clock *testClock
	took  time.Duration
}

func (d *slowDisplay) Show(f render.Frame) error {
	d.clock.advance(d.took)
	return d.fakeDisplay.Show(f)
}

func TestAlarmStillInFutureAfterSlowDisplay(t *testing.T) {
	o, _, p, _ := testOptions(t, "Dot")
	clk := &testClock{t: time.Date(2026, 10, 10, 12, 58, 0, 0, time.UTC)}
	o.Now = clk.now
	o.Display = &slowDisplay{fakeDisplay: &fakeDisplay{}, clock: clk, took: 3 * time.Minute}
	res, err := RunCycle(context.Background(), o)
	if err != nil {
		t.Fatal(err)
	}
	last := p.alarms[len(p.alarms)-1]
	if last.Sub(clk.now()) < minSleep {
		t.Errorf("alarm %s is not %s after the cycle end %s", last, minSleep, clk.now())
	}
	if !res.Wake.Equal(last) || !res.PowerOff {
		t.Errorf("wake=%s alarm=%s poweroff=%v", res.Wake, last, res.PowerOff)
	}
}

func TestAlarmResetFailureKeepsDeviceOn(t *testing.T) {
	o, _, p, _ := testOptions(t, "Dot")
	clk := &testClock{t: time.Date(2026, 10, 10, 12, 58, 0, 0, time.UTC)}
	o.Now = clk.now
	o.Display = &slowDisplay{fakeDisplay: &fakeDisplay{}, clock: clk, took: 3 * time.Minute}
	p.failAfter = 1 // first alarm succeeds, the corrected one fails
	res, _ := RunCycle(context.Background(), o)
	if res.PowerOff {
		t.Error("must not power off when the corrected alarm could not be set")
	}
}

func TestCalibrateForcesNextRefresh(t *testing.T) {
	o, d, _, _ := testOptions(t, "Dot")
	RunCycle(context.Background(), o)
	if err := Calibrate(o); err != nil {
		t.Fatal(err)
	}
	res, _ := RunCycle(context.Background(), o)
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
	d.fakeDisplay.Clear(cycles)
	return d.clearErr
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
			Calibrate(o)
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
	RunCycle(t.Context(), o)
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
	if h := hashDuring(func() { RunCycle(t.Context(), o) }); h != "" {
		t.Errorf("cycle: state holds the hash %q while the panel is cleared", h)
	}
	RunCycle(t.Context(), o)
	if h := hashDuring(func() { Calibrate(o) }); h != "" {
		t.Errorf("--mode clear: state holds the hash %q while the panel is cleared", h)
	}
}

type clearHook struct {
	*fakeDisplay
	clearing func()
}

func (d clearHook) Clear(int) error { d.clearing(); return nil }

func TestInfoTextRoundsBatteryWithImageHash(t *testing.T) {
	now := time.Date(2026, 10, 10, 9, 5, 0, 0, time.UTC)
	if got := infoText(now, true, nil, 87.4, true); got != "Battery: 80%" {
		t.Errorf("image_hash on: %q", got)
	}
	if got := infoText(now, false, nil, 87.4, true); got != "10 Oct @ 09:05  Battery: 87%" {
		t.Errorf("image_hash off: %q", got)
	}
}

func TestErrorHint(t *testing.T) {
	for _, c := range []struct {
		name       string
		err        error
		lang, want string
	}{
		{"Todoist", &fetch.StatusError{URL: "https://api.todoist.com/…", Code: 401, Body: `{"error":"Unauthorized"}`}, "de", "Todoist: Zugang abgelehnt – API-Schlüssel in settings.json prüfen"},
		{"Weather", fmt.Errorf("weather: current: %w", &net.DNSError{Err: "no such host", Name: "api.openweathermap.org", IsNotFound: true}), "de", "Wetter: keine Verbindung"},
		{"Weather", fmt.Errorf("weather: %w", context.DeadlineExceeded), "de", "Wetter: Dienst antwortet nicht – nächster Versuch beim nächsten Aufwachen"},
		{"Calendar", errors.New("calendar: calendar 2: boom"), "de", "Kalender: Fehler – Details mit journalctl -u inkycal-go"},
		{"Calendar", errors.New("boom"), "en", "Calendar: error – see journalctl -u inkycal-go"},
		{"Fullweather", problem.Mark(problem.Missing, errors.New("fullweather: latitude and longitude are required")), "en", "Fullweather: not set up yet – fill it in with the builder"},
		{"Widget", problem.Mark(problem.UnknownModule, errors.New(`unknown module "Widget"`)), "de", "Widget: dieses Modul gibt es nicht mehr – Kachel entfernen"},
		{"Weather", problem.Mark(problem.Padding, errors.New("module size [40 40] too small for padding 30/30")), "de", "Wetter: Innenabstand größer als die Kachel – im Builder verkleinern"},
	} {
		if got := errorHint(c.name, c.err, c.lang); got != c.want {
			t.Errorf("%s %q:\n got %q\nwant %q", c.name, c.err, got, c.want)
		}
	}
}

// Every kind with a panel hint has its text; a missing key would print the key itself.
func TestHintKeysHaveTexts(t *testing.T) {
	for kind, key := range hintKeys {
		if i18n.T("en", key, "X") == key { // German: TestGermanCoversHints in i18n
			t.Errorf("%v: %s has no text", kind, key)
		}
	}
}

func TestFailedModuleShowsHint(t *testing.T) {
	o, _, _, _ := testOptions(t, "Dot", "Fail", "Missing", "Panic")
	out := runModules(context.Background(), o.composeOptions(), o.Now(), pageTiles(t, o))
	for i := 1; i < len(out); i++ {
		img := out[i].part.Img
		inked := false
		for y := 0; y < img.H && !inked; y++ {
			for x := 0; x < img.W; x++ {
				if b, _ := img.InkAt(x, y); b {
					inked = true
					break
				}
			}
		}
		if out[i].err == nil || !inked {
			t.Errorf("module %d: err=%v, hint drawn=%v", i, out[i].err, inked)
		}
	}
}

func TestRunCycleUsesUpdateTimes(t *testing.T) {
	o, _, p, _ := testOptions(t, "Dot") // now = 10:07
	o.Settings.UpdateTimes = config.StringList{"06:00", "12:00"}
	res, err := RunCycle(context.Background(), o)
	if err != nil {
		t.Fatal(err)
	}
	want := time.Date(2026, 10, 10, 12, 0, 0, 0, time.UTC)
	if !res.Wake.Equal(want) || len(p.alarms) != 1 || !p.alarms[0].Equal(want) {
		t.Errorf("wake %v alarms %v, want %v", res.Wake, p.alarms, want)
	}
}

// preparingDisplay records the order of driver calls.
type preparingDisplay struct {
	*fakeDisplay
	mu  sync.Mutex
	log []string
}

func (d *preparingDisplay) add(s string) { d.mu.Lock(); d.log = append(d.log, s); d.mu.Unlock() }
func (d *preparingDisplay) Prepare() error {
	d.add("prepare")
	return nil
}
func (d *preparingDisplay) Release() error { d.add("release"); return nil }
func (d *preparingDisplay) Show(f render.Frame) error {
	d.add("show")
	return d.fakeDisplay.Show(f)
}

func TestRunCyclePreparesPanelDuringFetch(t *testing.T) {
	o, _, _, _ := testOptions(t, "Dot")
	d := &preparingDisplay{fakeDisplay: &fakeDisplay{}}
	o.Display = d
	RunCycle(context.Background(), o)
	if strings.Join(d.log, ",") != "prepare,show" {
		t.Errorf("first cycle: %v", d.log)
	}
	// Unchanged image: the prepared panel goes back to sleep.
	d.log = nil
	RunCycle(context.Background(), o)
	if strings.Join(d.log, ",") != "prepare,release" {
		t.Errorf("unchanged cycle: %v", d.log)
	}
}

type fakeNetwork struct {
	up             bool
	waits, off, on int
	offErr         error
	offCh          chan struct{} // closed by RadioOff, if set
}

func (n *fakeNetwork) Wait(context.Context, time.Duration) bool { n.waits++; return n.up }
func (n *fakeNetwork) RadioOff() error {
	n.off++
	if n.offCh != nil {
		close(n.offCh)
	}
	return n.offErr
}
func (n *fakeNetwork) RadioOn() error { n.on++; return nil }

func TestRunCycleWaitsForNetworkAndSwitchesRadioOffBeforePowerOff(t *testing.T) {
	o, d, _, _ := testOptions(t, "Dot")
	n := &fakeNetwork{up: true}
	o.Network = n
	res, _ := RunCycle(context.Background(), o)
	if n.waits != 1 || n.off != 1 || n.on != 1 || !res.PowerOff || d.shows != 1 { // on: at the start
		t.Errorf("waits=%d off=%d on=%d poweroff=%v shows=%d", n.waits, n.off, n.on, res.PowerOff, d.shows)
	}
	// No network: the cycle still runs (modules fall back to their cache).
	n2 := &fakeNetwork{}
	o.Network = n2
	o.Settings.ImageHash = false
	if res, _ := RunCycle(context.Background(), o); !res.Refreshed {
		t.Error("cycle without network did not refresh")
	}
}

func TestRadioStaysOnWhenDeviceStaysOn(t *testing.T) {
	cases := map[string]func(*Options, *fakePiSugar, *fakeSystem){
		"maintenance": func(o *Options, p *fakePiSugar, s *fakeSystem) { s.maintenance = true },
		"usb power":   func(o *Options, p *fakePiSugar, s *fakeSystem) { p.plugged = true },
		"alarm fails": func(o *Options, p *fakePiSugar, s *fakeSystem) { p.alarmErr = errors.New("i2c") },
		"disabled":    func(o *Options, p *fakePiSugar, s *fakeSystem) { o.Settings.ShutdownAfterRun = false },
		"no pisugar":  func(o *Options, p *fakePiSugar, s *fakeSystem) { o.PiSugar = nil },
	}
	for name, mutate := range cases {
		o, _, p, s := testOptions(t, "Dot")
		n := &fakeNetwork{up: true}
		o.Network = n
		mutate(o, p, s)
		RunCycle(context.Background(), o)
		if n.off != 0 {
			t.Errorf("%s: radio switched off", name)
		}
	}
	// Decided off during the refresh, then the corrected alarm fails: radio back on.
	o, _, p, _ := testOptions(t, "Dot")
	n := &fakeNetwork{up: true}
	o.Network = n
	clk := &testClock{t: time.Date(2026, 10, 10, 12, 58, 0, 0, time.UTC)}
	o.Now = clk.now
	o.Display = &slowDisplay{fakeDisplay: &fakeDisplay{}, clock: clk, took: 3 * time.Minute}
	p.failAfter = 1
	if res, _ := RunCycle(context.Background(), o); res.PowerOff || n.off != 1 || n.on != 2 {
		t.Errorf("poweroff=%v off=%d on=%d", res.PowerOff, n.off, n.on)
	}
}

// A page that cannot be laid out must not cost the battery: the panel woken ahead of time goes
// back to sleep (its bus would stay open until the next wake), the alarm is set and the device
// powers off as usual.
func TestUnusableGridStillSleeps(t *testing.T) {
	o, _, p, _ := testOptions(t, "Dot", "Dot")
	o.Settings.Grid = &layout.Grid{Columns: 0, Rows: 2} // a grid that holds no cell fails the page
	o.Settings.Modules[0].Config = json.RawMessage(`{"cell":[0,0,1,1]}`)
	d := &preparingDisplay{fakeDisplay: &fakeDisplay{}}
	o.Display = d
	res, err := RunCycle(context.Background(), o)
	if problem.Classify(err) != problem.Placement {
		t.Fatalf("got %v, want a grid error", err)
	}
	if got := strings.Join(d.log, ","); got != "prepare,release" {
		t.Errorf("driver calls %q, want prepare,release", got)
	}
	if want := time.Date(2026, 10, 10, 11, 0, 0, 0, time.UTC); !res.PowerOff || len(p.alarms) != 1 || !p.alarms[0].Equal(want) {
		t.Errorf("power off %v, alarms %v, want %s", res.PowerOff, p.alarms, want)
	}
	if st, _ := state.Load(o.StateDir); st.Counter != 0 || st.LastHash != "" {
		t.Errorf("state %+v of a cycle without a page", st)
	}
}

// A tile Load could not use fails on its own: the rest of the page is still shown.
func TestBrokenTileDoesNotStopThePanel(t *testing.T) {
	dir := t.TempDir()
	p := filepath.Join(dir, "settings.json")
	os.WriteFile(p, []byte(`{"model":"epd_7_in_5_v2_colour","modules":[
		{"position":1,"name":"Dot","config":{"cell":[0,0,12,4],"padding_x":10,"padding_y":10}},
		{"position":2,"name":"Dot","config":{"cell":[0,4,12,4],"padding_x":10,"padding_y":10,"style":{"scale":3}}},
		{"position":3,"name":"Dot","config":{"cell":[0,2,12,4],"padding_x":10,"padding_y":10}}]}`), 0o600)
	s, err := config.Load(p)
	if err != nil {
		t.Fatal(err)
	}
	o, d, _, _ := testOptions(t)
	o.Settings = s
	res, err := RunCycle(context.Background(), o)
	if err != nil {
		t.Fatalf("cycle failed: %v", err)
	}
	if d.shows != 1 || len(res.ModuleErrors) != 2 {
		t.Fatalf("shows %d, module errors %q", d.shows, res.ModuleErrors)
	}
	if !strings.Contains(res.ModuleErrors[0], "style") || !strings.Contains(res.ModuleErrors[1], "overlaps") {
		t.Errorf("module errors %q", res.ModuleErrors)
	}
}

// Nothing placeable: the panel says so instead of going blank.
func TestNoPlaceableTileShowsHint(t *testing.T) {
	dir := t.TempDir()
	p := filepath.Join(dir, "settings.json")
	os.WriteFile(p, []byte(`{"model":"epd_7_in_5_v2_colour","modules":[
		{"position":1,"name":"Dot","config":{"cell":[0,0,99,4]}}]}`), 0o600)
	s, err := config.Load(p)
	if err != nil {
		t.Fatal(err)
	}
	o, _, _, _ := testOptions(t)
	o.Settings = s
	c, err := Compose(context.Background(), o.composeOptions(), o.Now())
	if err != nil {
		t.Fatal(err)
	}
	if b, _ := modulestestInk(c.Canvas); !b {
		t.Error("blank page: want a hint")
	}
}

// A broken style is not applied to the error tile: its colours could paint the tile red.
func TestBrokenStyleIsNotApplied(t *testing.T) {
	dir := t.TempDir()
	p := filepath.Join(dir, "settings.json")
	os.WriteFile(p, []byte(`{"model":"epd_7_in_5_v2_colour","modules":[
		{"position":1,"name":"Dot","config":{"cell":[0,0,12,8],"padding_x":10,"padding_y":10,"style":{"font":"comic","colors":{"paper":"colour"}}}}]}`), 0o600)
	s, err := config.Load(p)
	if err != nil {
		t.Fatal(err)
	}
	o, _, _, _ := testOptions(t)
	o.Settings = s
	c, err := Compose(context.Background(), o.composeOptions(), o.Now())
	if err != nil {
		t.Fatal(err)
	}
	if _, colour := modulestestInk(c.Canvas); colour {
		t.Error("the broken style's colour paper was applied")
	}
}

// pageTiles resolves o's tiles on the test panel's page (480×760 below the info line).
func pageTiles(t *testing.T, o *Options) []tile {
	t.Helper()
	tiles, _, err := resolveTiles(o.Settings, 480, 760)
	if err != nil {
		t.Fatal(err)
	}
	return tiles
}

func modulestestInk(c *render.Canvas) (black, colour bool) {
	for y := 0; y < c.H; y++ {
		for x := 0; x < c.W; x++ {
			b, col := c.InkAt(x, y)
			black, colour = black || b, colour || col
		}
	}
	return black, colour
}

// In the stacked layout a tile whose settings are broken shows its hint too, as on a grid.
func TestStackedBrokenTileShowsHint(t *testing.T) {
	dir := t.TempDir()
	p := filepath.Join(dir, "settings.json")
	os.WriteFile(p, []byte(`{"model":"epd_7_in_5_v2_colour","modules":[
		{"position":1,"name":"Dot","config":{"size":[480,200],"padding_x":10,"padding_y":10,"style":{"scale":3}}}]}`), 0o600)
	s, err := config.Load(p)
	if err != nil {
		t.Fatal(err)
	}
	o, _, _, _ := testOptions(t)
	o.Settings = s
	out := runModules(context.Background(), o.composeOptions(), o.Now(), pageTiles(t, o))
	if out[0].err == nil {
		t.Fatal("want the style error")
	}
	if b, _ := modulestestInk(out[0].part.Img); !b {
		t.Error("blank tile: want the hint")
	}
}

// The kinds runModules itself produces, from the real code path.
func TestRunModulesErrorKinds(t *testing.T) {
	o, _, _, _ := testOptions(t, "Widget", "Wait")
	ctx, cancel := context.WithTimeout(context.Background(), 50*time.Millisecond) // stands in for the 60 s module limit
	defer cancel()
	out := runModules(ctx, o.composeOptions(), o.Now(), pageTiles(t, o))
	if got := problem.Classify(out[0].err); got != problem.UnknownModule {
		t.Errorf("unknown module: %v (%v)", got, out[0].err)
	}
	if got := problem.Classify(out[1].err); got != problem.Timeout {
		t.Errorf("module limit: %v (%v)", got, out[1].err)
	}
}

// Padding larger than the tile leaves no inner area: the hint uses the whole section.
func TestStackedPaddingErrorShowsHint(t *testing.T) {
	o, _, _, _ := testOptions(t)
	o.Settings.Modules = []config.ModuleEntry{{Position: 1, Name: "Dot", Config: json.RawMessage(`{"size":[480,60],"padding_x":250,"padding_y":40}`)}}
	out := runModules(context.Background(), o.composeOptions(), o.Now(), pageTiles(t, o))
	if problem.Classify(out[0].err) != problem.Padding {
		t.Fatalf("err %v", out[0].err)
	}
	if b, _ := modulestestInk(out[0].part.Img); !b {
		t.Error("blank section: want the padding hint")
	}
}
