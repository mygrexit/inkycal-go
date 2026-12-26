//go:build linux

package epd

import (
	"errors"
	"log/slog"
	"os"
	"runtime"
	"strconv"
	"strings"
	"time"
	"unsafe"

	"github.com/warthog618/go-gpiocdev"
)

// IT8951 HAT wiring (DEV_Config.h): RST 17, HRDY ("BUSY") 24, CS 8 (= CE0) driven by
// hand. bcm2835 uses SPI mode 0, MSB first, clock divider 32 (12.5 MHz at a 400 MHz core).
const (
	itPinRST  = 17
	itPinHRDY = 24
	itPinCS   = 8
	itSpeed   = 12_000_000

	spiNoCS          = 0x40
	spiIocMessage2   = 0x40406b00 // SPI_IOC_MESSAGE(2): _IOW('k', 0, char[2*32])
	itHRDYTimeout    = 10 * time.Second
	itPreambleGap    = 20 // µs between preamble and data when the kernel owns CS
	spidevBufsizPath = "/sys/module/spidev/parameters/bufsiz"
)

// spiIocTransfer is struct spi_ioc_transfer (linux/spi/spidev.h).
type spiIocTransfer struct {
	txBuf, rxBuf   uint64
	len, speedHz   uint32
	delayUsecs     uint16
	bitsPerWord    uint8
	csChange       uint8
	txNbits        uint8
	rxNbits        uint8
	wordDelayUsecs uint8
	pad            uint8
}

type it8951LinuxBus struct {
	rst, hrdy, cs *gpiocdev.Line // cs nil: the kernel drives CE0
	spi           spiPort
	bufsiz        int
}

func newHATIT8951() (it8951Bus, error) {
	var g gpioLines
	b := &it8951LinuxBus{rst: g.output(itPinRST, 0), hrdy: g.input(itPinHRDY), bufsiz: spiChunk}
	if g.err != nil {
		return nil, g.err
	}
	// Upstream holds CS low across preamble, HRDY wait and data. That needs GPIO 8 free
	// (dtoverlay=spi0-0cs); with the standard overlay the kernel owns CE0 and each
	// transaction becomes one SPI message with a short gap after the preamble.
	cs, err := gpiocdev.RequestLine(gpioChip, itPinCS, gpiocdev.AsOutput(1))
	if err != nil {
		slog.Info("epd: IT8951 chip select driven by the kernel (GPIO 8 busy)", "err", err)
	} else {
		b.cs = cs
	}
	if raw, err := os.ReadFile(spidevBufsizPath); err == nil {
		if n, err := strconv.Atoi(strings.TrimSpace(string(raw))); err == nil && n >= 64 {
			b.bufsiz = n
		}
	}
	return b, nil
}

func (b *it8951LinuxBus) Open() error {
	if b.cs != nil {
		return b.spi.open(itSpeed, spiNoCS)
	}
	return b.spi.open(itSpeed, 0)
}

func (b *it8951LinuxBus) Close() error {
	err := b.spi.close()
	if b.cs != nil {
		err = errors.Join(err, b.cs.SetValue(0)) // DEV_Module_Exit
	}
	return errors.Join(err, b.rst.SetValue(0))
}

func (b *it8951LinuxBus) SetReset(high bool) error { return b.rst.SetValue(level(high)) }

// waitHRDY is EPD_IT8951_ReadBusy (HRDY high = ready), with a timeout.
func (b *it8951LinuxBus) waitHRDY() error {
	deadline := time.Now().Add(itHRDYTimeout)
	for {
		v, err := b.hrdy.Value()
		if err != nil {
			return err
		}
		if v == 1 {
			return nil
		}
		if time.Now().After(deadline) {
			return errors.New("epd: IT8951 HRDY stays low, check wiring and power")
		}
	}
}

// message sends one SPI message (CS asserted throughout): preamble, optional gap, then
// tx; rx (if not nil) receives what was clocked in during tx.
func (b *it8951LinuxBus) message(preamble uint16, tx, rx []byte) error {
	return spiMessage(preamble, tx, rx, func(m *[2]spiIocTransfer) error {
		return b.spi.ioctl(spiIocMessage2, unsafe.Pointer(m))
	})
}

// spiMessage hands send the two transfers of a message. The transfers hold the addresses
// of the buffers as numbers, so the buffers are pinned until the message is out.
func spiMessage(preamble uint16, tx, rx []byte, send func(*[2]spiIocTransfer) error) error {
	pre := []byte{byte(preamble >> 8), byte(preamble)}
	var pin runtime.Pinner
	defer pin.Unpin()
	pin.Pin(&pre[0])
	pin.Pin(&tx[0])
	m := [2]spiIocTransfer{
		{txBuf: uint64(uintptr(unsafe.Pointer(&pre[0]))), len: 2, speedHz: itSpeed, delayUsecs: itPreambleGap, bitsPerWord: 8},
		{txBuf: uint64(uintptr(unsafe.Pointer(&tx[0]))), len: uint32(len(tx)), speedHz: itSpeed, bitsPerWord: 8},
	}
	if rx != nil {
		pin.Pin(&rx[0])
		m[1].rxBuf = uint64(uintptr(unsafe.Pointer(&rx[0])))
	}
	return send(&m)
}

// manual is one transaction with CS on GPIO 8, exactly like the C code.
func (b *it8951LinuxBus) manual(preamble uint16, body func() error) error {
	if err := b.waitHRDY(); err != nil {
		return err
	}
	if err := b.cs.SetValue(0); err != nil {
		return err
	}
	err := func() error {
		if err := b.spi.write([]byte{byte(preamble >> 8), byte(preamble)}); err != nil {
			return err
		}
		if err := b.waitHRDY(); err != nil {
			return err
		}
		return body()
	}()
	return errors.Join(err, b.cs.SetValue(1))
}

func (b *it8951LinuxBus) Command(c uint16) error {
	word := []byte{byte(c >> 8), byte(c)}
	if b.cs != nil {
		return b.manual(0x6000, func() error { return b.spi.write(word) })
	}
	if err := b.waitHRDY(); err != nil {
		return err
	}
	return b.message(0x6000, word, nil)
}

func (b *it8951LinuxBus) Write(p []byte) error {
	if b.cs != nil {
		return b.manual(0x0000, func() error { return b.spi.write(p) })
	}
	// spidev limits one message to bufsiz bytes, so long data runs become several write
	// transactions; the IT8951 consumes them in order (upstream itself sends one word per
	// transaction).
	limit := (b.bufsiz - 2) &^ 1
	for len(p) > 0 {
		n := min(len(p), limit)
		if err := b.waitHRDY(); err != nil {
			return err
		}
		if err := b.message(0x0000, p[:n], nil); err != nil {
			return err
		}
		p = p[n:]
	}
	return nil
}

func (b *it8951LinuxBus) Read(n int) ([]uint16, error) {
	buf := make([]byte, 2+2*n) // dummy word, then data
	if b.cs != nil {
		err := b.manual(0x1000, func() error {
			if err := b.spi.read(buf[:2]); err != nil {
				return err
			}
			if err := b.waitHRDY(); err != nil {
				return err
			}
			return b.spi.read(buf[2:])
		})
		if err != nil {
			return nil, err
		}
	} else {
		if err := b.waitHRDY(); err != nil {
			return nil, err
		}
		tx := make([]byte, len(buf))
		if err := b.message(0x1000, tx, buf); err != nil {
			return nil, err
		}
	}
	out := make([]uint16, n)
	for i := range out {
		out[i] = uint16(buf[2+2*i])<<8 | uint16(buf[3+2*i])
	}
	return out, nil
}

// spi_ioc_transfer must be exactly 32 bytes.
var (
	_ [32 - unsafe.Sizeof(spiIocTransfer{})]byte
	_ [unsafe.Sizeof(spiIocTransfer{}) - 32]byte
)
