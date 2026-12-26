package app

import (
	"context"
	"encoding/json"
	"errors"
	"maps"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"testing/synctest"
	"time"

	"inkycal/internal/config"
	"inkycal/internal/layout"
	"inkycal/internal/modules"
	"inkycal/internal/problem"
	"inkycal/internal/render"
	"inkycal/internal/state"
)

func TestRunCycleRefreshesSetsAlarmAndPowersOff(t *testing.T) {
	o, d, p, _ := testOptions(t, "Dot")
	res := mustCycle(t, o)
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
	mustCycle(t, o)
	res := mustCycle(t, o)
	if d.shows != 1 || res.Refreshed {
		t.Errorf("second identical cycle refreshed: shows=%d", d.shows)
	}
	o.Settings.ImageHash = false
	mustCycle(t, o)
	if d.shows != 2 {
		t.Error("without image_hash every cycle must refresh")
	}
}

func TestRunCycleModuleErrorStillShows(t *testing.T) {
	o, d, _, _ := testOptions(t, "Dot", "Fail", "Missing")
	res := mustCycle(t, o)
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
		res := mustCycle(t, o)
		if res.PowerOff {
			t.Errorf("%s: must not power off", name)
		}
	}
}

func TestClockSync(t *testing.T) {
	o, _, p, s := testOptions(t, "Dot")
	mustCycle(t, o)
	if p.rtcToPi != 1 || p.piToRTC != 0 {
		t.Errorf("unsynced: rtcToPi=%d piToRTC=%d", p.rtcToPi, p.piToRTC)
	}
	s.synced = true
	mustCycle(t, o)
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
	res := mustCycle(t, o)
	if want := time.Date(2026, 10, 10, 12, 0, 0, 0, time.UTC); !p.alarms[0].Equal(want) || !res.Wake.Equal(want) {
		t.Errorf("woken at 11:00:20, alarm at %s, planned %s, want 12:00", p.alarms[0], res.Wake)
	}
}

// slowStart is a device whose network and RTC take their time, by the clock of the bubble.
type slowStart struct {
	*fakePiSugar
	network, rtc time.Duration
	refusals     int // the RTC's commands fail this often first
	shownAfter   time.Duration
	start        time.Time
}

func (d *slowStart) Wait(context.Context, time.Duration) bool { time.Sleep(d.network); return true }
func (d *slowStart) RadioOn() error                           { return nil }
func (d *slowStart) RadioOff() error                          { return nil }
func (d *slowStart) Size() (int, int)                         { return 800, 480 }
func (d *slowStart) Clear(int) error                          { return nil }
func (d *slowStart) Show(render.Frame) error                  { d.shownAfter = time.Since(d.start); return nil }

func (d *slowStart) RTCToPi(context.Context) error {
	time.Sleep(d.rtc)
	if d.refusals > 0 {
		d.refusals--
		return errors.New("connection refused")
	}
	return nil
}

// The RTC is read while the network comes up: every second after it costs battery.
func TestReadingTheRTCDoesNotDelayThePage(t *testing.T) {
	for name, d := range map[string]*slowStart{
		"slow answer":            {network: 4 * time.Second, rtc: 3 * time.Second},
		"server starts late":     {network: 4 * time.Second, rtc: 100 * time.Millisecond, refusals: 3},
		"no answer, no waiting":  {network: 4 * time.Second, rtc: 5 * time.Second, refusals: 1},
		"without any network":    {rtc: time.Second},
		"server never starts up": {network: 4 * time.Second, refusals: 1000},
	} {
		t.Run(name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				o, _, p, _ := testOptions(t, "Dot")
				d.fakePiSugar, d.start = p, time.Now()
				o.Now, o.PiSugar, o.Network, o.Display = time.Now, d, d, d
				mustCycle(t, o)
				if limit := max(d.network, d.rtc) + time.Second/2; d.shownAfter > limit {
					t.Errorf("the refresh starts after %v, want %v at most", d.shownAfter, limit)
				}
			})
		})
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
	o.Network = &syncingNetwork{sync: func() { clk.set(right); s.set(func() { s.synced = true }) }}
	res := mustCycle(t, o)
	if got := drawn.all(); len(got) != 1 || !got[0].Equal(right) || !res.Wake.Equal(right.Add(24*time.Hour-5*time.Minute)) {
		t.Errorf("page drawn for %v, next update %s", got, res.Wake)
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
	res := mustCycle(t, o)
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
	res := mustCycle(t, o)
	if res.Timings.Boot != 12*time.Second {
		t.Errorf("boot %v", res.Timings.Boot)
	}
	data, err := os.ReadFile(filepath.Join(o.StateDir, "timings.csv"))
	if err != nil || !strings.HasPrefix(string(data), "2026-10-10T10:07:00Z,12.00,") {
		t.Errorf("timings.csv: %q %v", data, err)
	}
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
	res := mustCycle(t, o)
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
	res := mustCycle(t, o)
	if res.PowerOff {
		t.Error("must not power off when the corrected alarm could not be set")
	}
}

func TestRunCycleUsesUpdateTimes(t *testing.T) {
	o, _, p, _ := testOptions(t, "Dot") // now = 10:07
	o.Settings.UpdateTimes = config.StringList{"06:00", "12:00"}
	res := mustCycle(t, o)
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
	mustCycle(t, o)
	if strings.Join(d.log, ",") != "prepare,show" {
		t.Errorf("first cycle: %v", d.log)
	}
	// Unchanged image: the prepared panel goes back to sleep.
	d.log = nil
	mustCycle(t, o)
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
	res := mustCycle(t, o)
	if n.waits != 1 || n.off != 1 || n.on != 1 || !res.PowerOff || d.shows != 1 { // on: at the start
		t.Errorf("waits=%d off=%d on=%d poweroff=%v shows=%d", n.waits, n.off, n.on, res.PowerOff, d.shows)
	}
	// No network: the cycle still runs (modules fall back to their cache).
	n2 := &fakeNetwork{}
	o.Network = n2
	o.Settings.ImageHash = false
	if res := mustCycle(t, o); !res.Refreshed {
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
		mustCycle(t, o)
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
	if res := mustCycle(t, o); res.PowerOff || n.off != 1 || n.on != 2 {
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
	res, err := RunCycle(t.Context(), o)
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

// hangingModule does not look at its context, like a parser that comes to no end.
type hangingModule struct{}

func (hangingModule) Generate(context.Context, *modules.Env) (*render.Canvas, error) {
	time.Sleep(24 * time.Hour)
	return nil, errors.New("hanging: too late")
}

// A module that hangs is given up with a hint. The others are shown, and above all the
// device gets its wake alarm and powers off instead of staying awake until it is empty.
func TestHangingModuleDoesNotKeepTheDeviceAwake(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		o, d, p, _ := testOptions(t, "Dot", "Hang", "Dot")
		o.Registry = maps.Clone(testRegistry)
		o.Registry["Hang"] = func(config.Common, json.RawMessage) (modules.Module, error) { return hangingModule{}, nil }
		start := time.Now()
		res := mustCycle(t, o)
		if took := time.Since(start); took > 2*time.Minute {
			t.Errorf("the cycle took %s", took)
		}
		if d.shows != 1 || len(p.alarms) != 1 || !res.PowerOff {
			t.Errorf("shows %d, alarms %v, power off %v", d.shows, p.alarms, res.PowerOff)
		}
		if len(res.ModuleErrors) != 1 || !strings.HasPrefix(res.ModuleErrors[0], "Hang: ") {
			t.Errorf("module errors %q, want one of Hang", res.ModuleErrors)
		}
		time.Sleep(24 * time.Hour) // the module has to end before the test does
	})
}

// Someone who shuts the device down while it fetches stops the service first. Without a new
// alarm the RTC keeps the one that just woke the device and repeats it only the next day.
func TestStoppedCycleStillSetsTheAlarm(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		o, _, p, s := testOptions(t, "Wait")
		o.Now = time.Now
		ctx, cancel := context.WithTimeout(t.Context(), time.Second)
		defer cancel()
		res, err := RunCycle(ctx, o)
		if err == nil || res.PowerOff || s.offs() != 0 {
			t.Errorf("err %v, power off %v, want a stopped cycle that leaves the power alone", err, res.PowerOff)
		}
		if len(p.alarms) != 1 || !p.alarms[0].Equal(res.Wake) {
			t.Errorf("alarms %v, want one at %v", p.alarms, res.Wake)
		}
	})
}
