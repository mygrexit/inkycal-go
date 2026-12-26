package app

import (
	"cmp"
	"context"
	"fmt"
	"log/slog"
	"time"

	"inkycal/internal/config"
	"inkycal/internal/epd"
	"inkycal/internal/render"
	"inkycal/internal/schedule"
	"inkycal/internal/state"
)

const (
	networkWait   = 30 * time.Second // then the modules run on their cache
	minSleep      = 90 * time.Second // the RTC alarm must not pass while we shut down
	alarmEveryDay = 127              // PiSugar weekday bitmask
	cacheKept     = 14 * 24 * time.Hour
	clockRetry    = 500 * time.Millisecond // between two questions to a PiSugar that is still starting
)

// cycle is one update on its way from waking up to the power decision.
type cycle struct {
	*Options
	start    time.Time
	now      time.Time // the time the page is drawn for
	saved    state.State
	clockSet bool // by NTP or the RTC
	alarmSet bool // the RTC will wake the device again
	radioOff bool // for the refresh, because the device powers off afterwards
	res      Result
}

// RunCycle renders and shows one update. The returned Result is valid even when err != nil.
//
// Every second awake costs battery, so what can overlap does: the panel initialises while
// the network comes up and the modules fetch, the clock is read from the RTC while the
// network comes up, and the RTC's alarm is set while the panel refreshes.
func RunCycle(ctx context.Context, o *Options) (Result, error) {
	c := &cycle{Options: o, start: time.Now(), saved: o.loadState()}
	c.res.Timings.Boot = o.System.Uptime()
	panel := wake(o.Display)
	waited, clock := make(chan struct{}), make(chan bool, 1)
	go func() { clock <- o.setClock(ctx, waited) }()
	if o.Network != nil {
		waitForNetwork(ctx, o.Network)
	}
	close(waited)
	c.clockSet = <-clock
	c.readClock() // after the wait: the network may have brought the time
	frame, err := c.draw(ctx)
	if ctx.Err() != nil { // stopped: the page only says that the modules were
		panel.release()
		c.setAlarm(context.WithoutCancel(ctx)) // the device may be shutting down
		return c.res, ctx.Err()
	}
	var todo refresh // without a page the panel only goes back to sleep
	if err == nil {
		todo = c.planRefresh(frame)
	}
	shown := make(chan error, 1)
	go func() { shown <- panel.do(todo) }()
	c.setAlarm(ctx)
	c.switchRadioOff(ctx)
	err = cmp.Or(err, <-shown)
	c.res.Timings.Display = time.Since(c.start) - c.res.Timings.Modules - c.res.Timings.Render
	c.renewAlarm(ctx)
	c.remember(todo, err)
	c.decidePower(ctx)
	c.report()
	return c.res, err
}

// setClock sets the clock from the PiSugar's RTC, unless NTP has done it already: a Pi starts
// with the time of its last shutdown. pisugar-server starts together with this program, so
// it is asked again until enough is closed. It reports whether the clock is right.
func (o *Options) setClock(ctx context.Context, enough <-chan struct{}) bool {
	if o.PiSugar == nil {
		return false
	}
	for {
		if o.System.NTPSynced() {
			return true
		}
		err := o.PiSugar.RTCToPi(ctx)
		if err == nil {
			return true
		}
		select {
		case <-enough:
			slog.Warn("rtc → system clock failed", "err", err)
			return false
		case <-time.After(clockRetry):
		}
	}
}

// readClock takes the time for the page and the next update.
func (c *cycle) readClock() {
	c.now = c.Now().In(c.Loc)
	c.res.Wake = nextWake(c.Settings, c.now)
}

func (o *Options) loadState() state.State {
	st, err := state.Load(o.StateDir)
	if err != nil {
		slog.Warn("state unreadable, starting fresh", "err", err)
		return state.State{}
	}
	return st
}

// nextWake uses the fixed update_times when configured, else the update_interval grid.
func nextWake(s *config.Settings, now time.Time) time.Time {
	if times, err := schedule.ParseTimes(s.UpdateTimes); err == nil && len(times) > 0 {
		return schedule.NextWakeAt(now, times, minSleep)
	}
	return schedule.NextWake(now, int(s.UpdateInterval), minSleep)
}

func waitForNetwork(ctx context.Context, n Network) {
	// A cycle that died after switching the radio off (crash, failed power-off)
	// must not leave the device unreachable: make sure it is on.
	if err := n.RadioOn(); err != nil {
		slog.Debug("switching the radio on failed", "err", err)
	}
	t0 := time.Now()
	up := n.Wait(ctx, networkWait)
	waited := time.Since(t0).Round(time.Millisecond)
	if up {
		slog.Info("network up", "waited", waited)
	} else {
		slog.Warn("no network, modules use their cache", "waited", waited)
	}
}

// draw runs the modules and packs their page for the panel.
func (c *cycle) draw(ctx context.Context) (render.Frame, error) {
	page, err := Compose(ctx, c.composeOptions(), c.now)
	if err := cmp.Or(err, ctx.Err()); err != nil {
		return render.Frame{}, err
	}
	for i, m := range page.Modules {
		if m.Err != nil {
			c.res.ModuleErrors = append(c.res.ModuleErrors, m.Err.Error())
			slog.Error("module failed", "position", i+1, "err", m.Err)
		}
	}
	c.res.Timings.Modules = time.Since(c.start) // from the cycle's start, waiting included
	c.Fetch.Prune(cacheKept)
	w, h := c.Display.Size()
	frame, err := render.Pack(page.Canvas, w, h, int(c.Settings.Orientation))
	c.res.Timings.Render = time.Since(c.start) - c.res.Timings.Modules
	return frame, err
}

// refresh is what a cycle does with the panel; the zero value leaves the picture as it is.
type refresh struct {
	show  bool
	frame render.Frame
	clean int // calibration cycles before it
}

// planRefresh decides whether the panel needs the frame, and a calibration first.
func (c *cycle) planRefresh(frame render.Frame) refresh {
	s, r := c.Settings, refresh{frame: frame}
	if !bool(s.DisableCalibration) && schedule.CalibrationDue(c.now, s.CalibrationHours, c.saved.LastCalibration) {
		r.clean = int(s.CalibrationCycles)
	}
	r.show = r.clean > 0 || c.Redraw || !bool(s.ImageHash) || frame.Hash() != c.saved.LastHash
	c.res.Refreshed = r.show
	if !r.show {
		slog.Info("image unchanged, skipping refresh")
	}
	if r.clean > 0 {
		// Clearing takes minutes and leaves a white panel if the power goes meanwhile.
		c.saved.LastHash = ""
		c.saveState()
	}
	return r
}

// setAlarm programs the RTC for the next update.
func (c *cycle) setAlarm(ctx context.Context) {
	if c.PiSugar == nil {
		return
	}
	if !c.clockSet { // pisugar-server may be up by now, and the alarm needs the right time
		once := make(chan struct{})
		close(once)
		c.clockSet = c.setClock(ctx, once)
		c.readClock()
	}
	if c.System.NTPSynced() {
		if err := c.PiSugar.PiToRTC(ctx); err != nil {
			slog.Warn("system clock → rtc failed", "err", err)
		}
	}
	err := c.PiSugar.SetAlarm(ctx, c.res.Wake, alarmEveryDay)
	if err != nil {
		slog.Error("setting wake-up alarm failed, staying on", "err", err)
	}
	c.alarmSet = err == nil
}

// renewAlarm moves an alarm that passed or nearly passed during the cycle: modules,
// calibration or a cold panel can take longer than minSleep, and an alarm in the past
// (alarmEveryDay) would only wake the device the next day.
func (c *cycle) renewAlarm(ctx context.Context) {
	if !c.alarmSet || c.res.Wake.Sub(c.Now()) >= minSleep {
		return
	}
	c.res.Wake = nextWake(c.Settings, c.Now().In(c.Loc))
	if err := c.PiSugar.SetAlarm(ctx, c.res.Wake, alarmEveryDay); err != nil {
		slog.Error("re-setting wake-up alarm failed, staying on", "err", err)
		c.alarmSet = false
	}
}

// staysOn reports what keeps the device on between two updates: no battery mode, the
// maintenance file or USB power. An error means that USB power is unknown.
func (o *Options) staysOn(ctx context.Context) (bool, error) {
	if o.PiSugar == nil || !bool(o.Settings.ShutdownAfterRun) || o.System.Maintenance() {
		return true, nil
	}
	return o.PiSugar.PowerPlugged(ctx)
}

// canPowerOff reports, at the end of a cycle, that nothing keeps the device on. Old
// PiSugar models cannot tell about USB power: they count as unplugged.
func (c *cycle) canPowerOff(ctx context.Context) bool {
	if !c.alarmSet {
		return false
	}
	on, _ := c.staysOn(ctx)
	return !on
}

// switchRadioOff saves the radio's power during the refresh (~50 s on the 12.48") when the
// device powers off afterwards: nothing needs the network any more.
func (c *cycle) switchRadioOff(ctx context.Context) {
	if c.Network == nil || !c.canPowerOff(ctx) {
		return
	}
	c.radioOff = true
	if err := c.Network.RadioOff(); err != nil {
		slog.Warn("switching the radio off failed", "err", err)
		return
	}
	slog.Info("radio off for the refresh, powering off afterwards")
}

// decidePower settles whether the device powers off. It looks again at what keeps it on,
// which may have changed during the refresh, and stays on when the service was stopped:
// someone works on it.
func (c *cycle) decidePower(ctx context.Context) {
	c.res.PowerOff = c.canPowerOff(ctx) && ctx.Err() == nil
	if c.radioOff && !c.res.PowerOff { // staying on after all: keep the device reachable
		if err := c.Network.RadioOn(); err != nil {
			slog.Error("switching the radio back on failed", "err", err)
		}
	}
}

// remember keeps what is on the panel now; err is why the page is not.
func (c *cycle) remember(r refresh, err error) {
	switch {
	case err != nil:
		c.saved.LastHash = "" // whatever the panel shows, the next page is drawn
	case r.show:
		c.saved.LastHash = r.frame.Hash()
		if r.clean > 0 {
			c.saved.LastCalibration = c.now
		}
	}
	if err == nil && len(c.res.ModuleErrors) == 0 {
		c.saved.Counter++
	} else {
		c.saved.Counter = 0
	}
	c.saveState()
}

func (c *cycle) saveState() {
	if err := state.Save(c.StateDir, c.saved); err != nil {
		slog.Warn("saving state failed", "err", err)
	}
}

// report logs the cycle and appends its timings to timings.csv.
func (c *cycle) report() {
	c.res.Timings.Total = time.Since(c.start)
	t := c.res.Timings
	slog.Info("cycle done", "boot", t.Boot, "modules", t.Modules, "render", t.Render, "display", t.Display,
		"total", t.Total, "refreshed", c.res.Refreshed, "wake", c.res.Wake.Format(time.RFC3339), "power_off", c.res.PowerOff)
	line := fmt.Sprintf("%s,%.2f,%.2f,%.2f,%.2f,%.2f,%v", c.now.Format(time.RFC3339),
		t.Boot.Seconds(), t.Modules.Seconds(), t.Render.Seconds(), t.Display.Seconds(), t.Total.Seconds(), c.res.Refreshed)
	if err := state.AppendTiming(c.StateDir, line); err != nil {
		slog.Warn("writing timings failed", "err", err)
	}
}

// wakingPanel is a display that initialises on its own time, if it can (epd.Preparer),
// so that a cold panel is ready when the page is.
type wakingPanel struct {
	epd.Display
	ready chan struct{} // closed when Prepare is over
}

func wake(d epd.Display) wakingPanel {
	p := wakingPanel{d, make(chan struct{})}
	go func() {
		defer close(p.ready)
		if prep, ok := d.(epd.Preparer); ok {
			if err := prep.Prepare(); err != nil {
				slog.Warn("panel init ahead of the refresh failed, retrying at refresh", "err", err)
			}
		}
	}()
	return p
}

// do carries out the refresh, or puts the panel back to sleep when there is none.
func (p wakingPanel) do(r refresh) error {
	if !r.show {
		p.release()
		return nil
	}
	<-p.ready
	if r.clean > 0 {
		if err := p.Clear(r.clean); err != nil {
			return fmt.Errorf("calibration: %w", err)
		}
	}
	return p.Show(r.frame)
}

// release puts a panel woken ahead of time back to sleep when nothing is shown.
func (p wakingPanel) release() {
	<-p.ready
	if prep, ok := p.Display.(epd.Preparer); ok {
		if err := prep.Release(); err != nil {
			slog.Warn("putting the prepared panel to sleep failed", "err", err)
		}
	}
}
