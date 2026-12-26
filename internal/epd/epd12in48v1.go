package epd

import (
	"slices"
	"time"
)

func init() {
	Models["epd_12_in_48"] = [2]int{w12, h12}
	Models["epd_12_in_48_colour"] = [2]int{w12, h12}
}

// NewEPD12in48 creates the black/white 12.48" driver (Python: epd_12_in_48); sleep is
// time.Sleep in production.
func NewEPD12in48(bus Bus12, sleep func(time.Duration)) Display {
	e := newPanel12(bus, sleep, false)
	e.initSeq = func() error {
		if err := e.cmds(slices.Concat(panelSetting12(0x1F, 0x13), booster12, resolution12, []op12{
			{All, 0x15, []byte{0x20}},       // DUSPI
			{All, 0x50, []byte{0x21, 0x07}}, // border KW
			{All, 0x60, []byte{0x22}},       // TCON
			{All, 0xE3, []byte{0x00}},
		})...); err != nil {
			return err
		}
		// Upstream starts a temperature measurement but never reads it (the read is
		// commented out) and forces 25 °C instead.
		if err := e.cmd(M1, 0x40); err != nil {
			return err
		}
		if err := e.waitBusy(M1); err != nil {
			return err
		}
		e.sleep(310 * time.Millisecond)
		return e.cmds(op12{All, 0xE0, []byte{0x03}}, op12{All, 0xE5, []byte{25}}) // cascade, force temperature
	}
	return e
}

// NewEPD12in48Colour creates the first black/white/red 12.48" driver (Python:
// epd_12_in_48_colour); its panel is sold as V1.
func NewEPD12in48Colour(bus Bus12, sleep func(time.Duration)) Display {
	e := newPanel12(bus, sleep, true)
	e.asksM2Twice = true
	e.initSeq = func() error {
		return e.cmds(slices.Concat(panelSetting12(0x2F, 0x23), []op12{
			{M1, 0x01, []byte{0x07, 0x17, 0x3F, 0x3F, 0x0D}}, // power setting
			{M2, 0x01, []byte{0x07, 0x17, 0x3F, 0x3F, 0x0D}},
		}, booster12, resolution12, []op12{
			{All, 0x15, []byte{0x20}}, // DUSPI
			{All, 0x30, []byte{0x08}}, // PLL
			{All, 0x50, []byte{0x31, 0x07}},
			{All, 0x60, []byte{0x22}}, // TCON
			{M1, 0xE0, []byte{0x01}},  // power setting
			{M2, 0xE0, []byte{0x01}},
			{All, 0xE3, []byte{0x00}},
			{M1, 0x82, []byte{0x1C}}, // VCOM DC
			{M2, 0x82, []byte{0x1C}},
		}, luts12)...)
	}
	return e
}
