//go:build linux

package epd

import (
	"errors"
	"fmt"
	"unsafe"

	"github.com/warthog618/go-gpiocdev"
)

// Wiring of the Waveshare 12.48" HAT (BCM numbering, Python: epdconfig_12_in_48.py).
// SCK/MOSI (11/10) run on hardware SPI; the chip selects are plain GPIOs, so
// config.txt needs "dtoverlay=spi0-0cs" to stop the SPI driver claiming GPIO 7 and 8.
var (
	pins12CS   = map[Part]int{M1: 8, S1: 7, M2: 17, S2: 18}
	pins12Busy = map[Part]int{M1: 5, S1: 19, M2: 27, S2: 24}
)

const (
	pin12DCM1S1  = 13
	pin12DCM2S2  = 22
	pin12RSTM1S1 = 6
	pin12RSTM2S2 = 23
	spi12Speed   = 4_000_000
	spiMode3Wire = 0x10 // SPI_3WIRE: read on the MOSI line
)

type linuxBus12 struct {
	cs, busy         map[Part]*gpiocdev.Line
	dcM1S1, dcM2S2   *gpiocdev.Line
	rstM1S1, rstM2S2 *gpiocdev.Line
	spi              spiPort
}

func newHAT12() (Bus12, error) {
	var g gpioLines
	b := &linuxBus12{cs: map[Part]*gpiocdev.Line{}, busy: map[Part]*gpiocdev.Line{}}
	for _, p := range parts12 {
		b.cs[p] = g.output(pins12CS[p], 1)
		b.busy[p] = g.input(pins12Busy[p], gpiocdev.WithPullDown)
	}
	b.dcM1S1, b.dcM2S2 = g.output(pin12DCM1S1, 0), g.output(pin12DCM2S2, 0)
	b.rstM1S1, b.rstM2S2 = g.output(pin12RSTM1S1, 0), g.output(pin12RSTM2S2, 0)
	if g.err != nil {
		return nil, fmt.Errorf("%w (is dtoverlay=spi0-0cs set?)", g.err)
	}
	return b, nil
}

func (b *linuxBus12) Open() error { return b.spi.open(spi12Speed, 0) }

func (b *linuxBus12) Close() error {
	return errors.Join(b.spi.close(), b.deselect(), b.dcM1S1.SetValue(0), b.dcM2S2.SetValue(0), b.SetReset(false))
}

func (b *linuxBus12) SetReset(high bool) error {
	return errors.Join(b.rstM1S1.SetValue(level(high)), b.rstM2S2.SetValue(level(high)))
}

// selectParts sets DC on the pairs involved and pulls the chip selects of p low.
func (b *linuxBus12) selectParts(p Part, dc int) error {
	if p&(M1|S1) != 0 {
		if err := b.dcM1S1.SetValue(dc); err != nil {
			return err
		}
	}
	if p&(M2|S2) != 0 {
		if err := b.dcM2S2.SetValue(dc); err != nil {
			return err
		}
	}
	for _, q := range parts12 {
		if p&q != 0 {
			if err := b.cs[q].SetValue(0); err != nil {
				return err
			}
		}
	}
	return nil
}

func (b *linuxBus12) deselect() error {
	var err error
	for _, q := range parts12 {
		err = errors.Join(err, b.cs[q].SetValue(1))
	}
	return err
}

func (b *linuxBus12) write(p Part, dc int, data []byte) error {
	if err := b.selectParts(p, dc); err != nil {
		return err
	}
	err := b.spi.write(data)
	return errors.Join(err, b.deselect())
}

func (b *linuxBus12) Command(p Part, c byte) error { return b.write(p, 0, []byte{c}) }

func (b *linuxBus12) Data(p Part, data ...byte) error { return b.write(p, 1, data) }

func (b *linuxBus12) BusyLevel(p Part) (int, error) { return b.busy[p].Value() }

// ReadData clocks one byte in over the MOSI line (the panel's SPI is 3-wire).
func (b *linuxBus12) ReadData(p Part) (v byte, err error) {
	setMode := func(m uint8) error { return b.spi.ioctl(spiIocWrMode, unsafe.Pointer(&m)) }
	if err := setMode(spiMode3Wire); err != nil {
		return 0, fmt.Errorf("spi 3-wire mode: %w", err)
	}
	defer func() { err = errors.Join(err, b.deselect(), setMode(0)) }()
	if err := b.selectParts(p, 1); err != nil {
		return 0, err
	}
	var buf [1]byte
	err = b.spi.read(buf[:])
	return buf[0], err
}
