// Package epd drives e-paper panels (and a PNG stand-in for dry runs).
package epd

import (
	"inkycal/internal/render"
)

// Display shows frames on a panel.
type Display interface {
	Size() (w, h int)          // native panel size (landscape)
	Show(f render.Frame) error // init, transfer, refresh, deep sleep
	Clear(cycles int) error    // calibration: black, colour, white per cycle
}

// Preparer is a Display that can wake and initialise the panel ahead of Show or Clear,
// overlapping the module fetch. Release puts a prepared panel back to sleep when
// nothing is shown. Calls must not overlap.
type Preparer interface {
	Prepare() error
	Release() error
}

// Bus is the hardware interface a driver needs (SPI + 4 GPIOs).
type Bus interface {
	Open() error              // power the panel, open SPI
	Close() error             // close SPI, pull RST/DC/PWR low (panel draws no power)
	SetReset(high bool) error // RST pin
	Command(c byte) error     // DC low, write one byte
	Data(p ...byte) error     // DC high, write bytes
	BusyLevel() (int, error)  // raw level of the BUSY pin
}
