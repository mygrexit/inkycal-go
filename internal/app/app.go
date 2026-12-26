// Package app runs one dashboard cycle: modules → image → display → RTC alarm → power decision.
package app

import (
	"context"
	"log/slog"
	"time"

	"inkycal/internal/config"
	"inkycal/internal/epd"
	"inkycal/internal/fetch"
	"inkycal/internal/modules"
	"inkycal/internal/state"
)

type PiSugar interface {
	Battery(ctx context.Context) (float64, error)
	PowerPlugged(ctx context.Context) (bool, error)
	RTCToPi(ctx context.Context) error
	PiToRTC(ctx context.Context) error
	SetAlarm(ctx context.Context, t time.Time, repeat int) error
}

type System interface {
	NTPSynced() bool
	Uptime() time.Duration
	PowerOff() error
	Maintenance() bool
}

// Network is the radio side of a cycle. The service no longer waits for
// network-online.target: the cycle waits itself, after starting the panel, and
// switches the radio off for the refresh when the device will power off.
type Network interface {
	Wait(ctx context.Context, timeout time.Duration) bool
	RadioOff() error
	RadioOn() error
}

type Options struct {
	Settings *config.Settings
	StateDir string
	Display  epd.Display
	PiSugar  PiSugar // nil = disabled
	System   System
	Network  Network // nil = no waiting, radio untouched
	Fetch    *fetch.Client
	Loc      *time.Location
	Now      func() time.Time
	Registry map[string]modules.Factory
	Redraw   bool // show the page even if it did not change (dry-run)
}

type Timings struct {
	Boot, Modules, Render, Display, Total time.Duration
}

type Result struct {
	Refreshed    bool
	ModuleErrors []string
	Wake         time.Time
	PowerOff     bool
	Timings      Timings
}

// Loop runs cycles until the device powers off or ctx is cancelled.
func Loop(ctx context.Context, o *Options) error {
	for {
		res, err := RunCycle(ctx, o)
		if err != nil && ctx.Err() == nil {
			slog.Error("cycle failed", "err", err)
		}
		powerOff := res.PowerOff
		if !powerOff {
			if powerOff, err = o.sleep(ctx, res.Wake); err != nil {
				return err
			}
		}
		if powerOff {
			slog.Info("powering off")
			return o.System.PowerOff()
		}
	}
}

// sleep waits for the update at wake and reports whether the device can power off instead.
//
// It looks around every minute: what keeps a battery device on (USB power, the maintenance
// file, a failed alarm) may be gone, and NTP may have corrected the clock wake was computed
// with. Until the next update that would cost up to a day of battery, or the update itself.
func (o *Options) sleep(ctx context.Context, wake time.Time) (powerOff bool, err error) {
	slog.Info("sleeping until next update", "wake", wake.Format(time.RFC3339))
	for {
		now := o.Now().In(o.Loc)
		if next := nextWake(o.Settings, now); next.Before(wake) { // the clock was ahead
			wake = next
		}
		if !now.Before(wake) {
			return false, nil
		}
		select {
		case <-ctx.Done():
			return false, ctx.Err()
		case <-time.After(min(wake.Sub(now), time.Minute)):
		}
		if wake.Sub(o.Now()) < minSleep {
			continue
		}
		// One failed answer in a day of asking must not cut the power under someone's hands.
		if on, err := o.staysOn(ctx); on || err != nil {
			continue
		}
		if err := o.PiSugar.SetAlarm(ctx, wake, alarmEveryDay); err != nil {
			slog.Debug("still no wake-up alarm, staying on", "err", err)
			continue
		}
		slog.Info("nothing keeps the device on any more", "wake", wake.Format(time.RFC3339))
		return true, nil
	}
}

// Calibrate runs the panel's clean cycles. It forgets the last frame hash first, so the next
// cycle redraws the page even if its content did not change and the cleaning failed half-way.
func Calibrate(o *Options) error {
	st := o.loadState()
	st.LastHash = ""
	if err := state.Save(o.StateDir, st); err != nil {
		slog.Warn("saving state failed", "err", err)
	}
	if err := o.Display.Clear(int(o.Settings.CalibrationCycles)); err != nil {
		return err
	}
	st.LastCalibration = o.Now()
	return state.Save(o.StateDir, st)
}
