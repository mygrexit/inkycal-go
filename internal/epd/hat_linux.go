//go:build linux

package epd

import (
	"errors"
	"fmt"
	"os"
	"time"
	"unsafe"

	"github.com/warthog618/go-gpiocdev"
	"golang.org/x/sys/unix"
)

const (
	gpioChip = "gpiochip0"
	spiDev   = "/dev/spidev0.0"
	spiChunk = 4096 // spidev default bufsiz

	spiIocWrMode        = 0x40016b01
	spiIocWrBitsPerWord = 0x40016b03
	spiIocWrMaxSpeedHz  = 0x40046b04
)

// Waveshare HAT wiring (BCM numbering) and SPI speed, as in Python's epdconfig.py.
const (
	pinRST   = 17
	pinDC    = 25
	pinPWR   = 18
	pinBusy  = 24
	spiSpeed = 4_000_000
)

type linuxBus struct {
	rst, dc, pwr, busy *gpiocdev.Line
	spi                spiPort
}

func newHAT() (Bus, error) {
	var g gpioLines
	b := &linuxBus{rst: g.output(pinRST, 0), dc: g.output(pinDC, 0), pwr: g.output(pinPWR, 0), busy: g.input(pinBusy, gpiocdev.WithPullDown)}
	if g.err != nil {
		return nil, g.err
	}
	return b, nil
}

func (b *linuxBus) Open() error {
	if err := b.pwr.SetValue(1); err != nil {
		return err
	}
	time.Sleep(10 * time.Millisecond) // let the HAT's supply settle
	return b.spi.open(spiSpeed, 0)
}

func (b *linuxBus) Close() error {
	return errors.Join(b.spi.close(), b.rst.SetValue(0), b.dc.SetValue(0), b.pwr.SetValue(0))
}

func (b *linuxBus) SetReset(high bool) error { return b.rst.SetValue(level(high)) }

func (b *linuxBus) write(dc int, p []byte) error {
	if err := b.dc.SetValue(dc); err != nil {
		return err
	}
	return b.spi.write(p)
}

func (b *linuxBus) Command(c byte) error { return b.write(0, []byte{c}) }

func (b *linuxBus) Data(p ...byte) error { return b.write(1, p) }

func (b *linuxBus) BusyLevel() (int, error) { return b.busy.Value() }

// --- GPIO and SPI for all three HATs ---

// level is a pin's value.
func level(high bool) int {
	if high {
		return 1
	}
	return 0
}

// gpioLines requests the lines of a HAT. After the first failure it gives back the lines
// it got and requests no more; err then says which one it was.
type gpioLines struct {
	lines []*gpiocdev.Line
	err   error
}

func (g *gpioLines) output(pin, initial int) *gpiocdev.Line {
	return g.request(pin, gpiocdev.AsOutput(initial))
}

func (g *gpioLines) input(pin int, options ...gpiocdev.LineReqOption) *gpiocdev.Line {
	return g.request(pin, append(options, gpiocdev.AsInput)...)
}

func (g *gpioLines) request(pin int, options ...gpiocdev.LineReqOption) *gpiocdev.Line {
	if g.err != nil {
		return nil
	}
	l, err := gpiocdev.RequestLine(gpioChip, pin, options...)
	if err != nil {
		g.err = fmt.Errorf("gpio %d: %w", pin, err)
		for _, open := range g.lines {
			g.err = errors.Join(g.err, open.Close())
		}
		return nil
	}
	g.lines = append(g.lines, l)
	return l
}

// spiPort is spidev0.0, open during a session only.
type spiPort struct{ f *os.File }

// open opens the port with 8 bits per word; mode is 0 but for the odd flag.
func (s *spiPort) open(speed uint32, mode uint8) error {
	f, err := os.OpenFile(spiDev, os.O_RDWR, 0)
	if err != nil {
		return fmt.Errorf("open %s (is SPI enabled?): %w", spiDev, err)
	}
	s.f = f
	bits := uint8(8)
	for _, set := range []struct {
		req uintptr
		val unsafe.Pointer
	}{{spiIocWrMode, unsafe.Pointer(&mode)}, {spiIocWrBitsPerWord, unsafe.Pointer(&bits)}, {spiIocWrMaxSpeedHz, unsafe.Pointer(&speed)}} {
		if err := s.ioctl(set.req, set.val); err != nil {
			return errors.Join(fmt.Errorf("spi ioctl %#x: %w", set.req, err), s.close())
		}
	}
	return nil
}

func (s *spiPort) close() error {
	if s.f == nil {
		return nil
	}
	err := s.f.Close()
	s.f = nil
	return err
}

func (s *spiPort) ioctl(req uintptr, val unsafe.Pointer) error {
	if _, _, errno := unix.Syscall(unix.SYS_IOCTL, s.f.Fd(), req, uintptr(val)); errno != 0 {
		return errno
	}
	return nil
}

// write sends p in spidev-sized chunks.
func (s *spiPort) write(p []byte) error {
	for len(p) > 0 {
		n := min(len(p), spiChunk)
		if _, err := s.f.Write(p[:n]); err != nil {
			return err
		}
		p = p[n:]
	}
	return nil
}

// read fills p.
func (s *spiPort) read(p []byte) error {
	_, err := s.f.Read(p)
	return err
}
