package epd

import (
	"errors"
	"log/slog"
	"slices"
	"time"
)

const defaultTemp = 0x14 // 20 °C, used if the sensor can't be read

// epd12in48V2 drives the current black/white/red 12.48" panel (Python:
// epd_12_in_48_colour_V2). It alone can be prepared ahead of the refresh.
type epd12in48V2 struct{ *panel12 }

var _ Preparer = (*epd12in48V2)(nil)

// newEPD12in48V2 creates the driver; sleep is time.Sleep in production and a fake in tests.
func newEPD12in48V2(bus Bus12, sleep func(time.Duration)) Display {
	e := &epd12in48V2{newPanel12(bus, sleep, true)}
	e.initSeq = func() error {
		if err := e.cmds(slices.Concat(panelSetting12(0x0F, 0x03), booster12, resolution12, []op12{
			{All, 0x15, []byte{0x20}},       // DUSPI
			{All, 0x50, []byte{0x11, 0x07}}, // VCOM and data interval
			{All, 0x60, []byte{0x22}},       // TCON
			{All, 0xE3, []byte{0x00}},
		})...); err != nil {
			return err
		}
		if err := e.setTemperature(); err != nil {
			return err
		}
		return e.cmds(luts12...)
	}
	return e
}

// setTemperature reads M1's sensor and hands the value to all four controllers.
func (e *epd12in48V2) setTemperature() error {
	if err := e.cmd(M1, 0x40); err != nil {
		return err
	}
	if err := e.waitBusy(M1); err != nil {
		return err
	}
	e.sleep(300 * time.Millisecond)
	temp, err := e.bus.ReadData(M1)
	if err != nil || temp == 0 || temp > 50 { // °C; anything else is a misread
		slog.Warn("epd: temperature implausible, assuming 20 °C", "raw", temp, "err", err)
		temp = defaultTemp
	} else {
		slog.Debug("epd: temperature", "celsius", temp)
	}
	return e.cmds(op12{All, 0xE0, []byte{0x03}}, op12{All, 0xE5, []byte{temp}})
}

// Prepare wakes and initialises the panel ahead of Show or Clear, so that work
// can overlap the module fetch. Not safe for concurrent use with Show or Clear.
func (e *epd12in48V2) Prepare() error {
	if err := e.init(); err != nil {
		return errors.Join(err, e.bus.Close())
	}
	e.ready = true
	return nil
}

// Release puts a prepared panel back into deep sleep when nothing is shown.
func (e *epd12in48V2) Release() error {
	if !e.ready {
		return nil
	}
	return e.run(func() error { return nil })
}
