package epd

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"strings"
	"testing"
	"time"

	"inkycal/internal/render"
)

// rig is a driver on a bus that logs what it sends, in the format of the upstream
// tracers (tools/epdtrace).
type rig struct {
	Display
	log func() []string // what the driver sent since the last call
}

// fault is what goes wrong on a rig's bus; the zero value is a working one.
type fault struct {
	busy    bool // BUSY never clears
	data    bool // sending data fails
	command int  // the n-th command fails
}

var errBroken = errors.New("spi write failed")

// failCommand counts down to the command that fails.
func (f *fault) failCommand() error {
	if f.command == 0 {
		return nil
	}
	if f.command--; f.command == 0 {
		return errBroken
	}
	return nil
}

func noSleep(time.Duration) {}

// newRig puts m's driver on a logging bus. p logs the pauses too; nil logs only what is
// sent and does not wait.
func newRig(m model, p *pauses, f fault) rig {
	sleep := noSleep
	if p != nil {
		sleep = p.sleep
	}
	switch newDriver := m.driver.(type) {
	case onHAT:
		bus := &traceBus{pauses: p, fault: f}
		d := newDriver(bus, sleep)
		bus.busyLevel = d.(*panel).busyLevel
		if f.busy {
			d.(*panel).BusyTimeout = 50 * time.Millisecond
		}
		return rig{d, bus.take}
	case onHAT12:
		bus := &traceBus12{pauses: p, fault: f, temp: 0x17}
		d := newDriver(bus, sleep)
		if f.busy {
			base12(d).BusyTimeout = 50 * time.Millisecond
		}
		return rig{d, bus.take}
	case onIT8951:
		bus := &fakeIT8951{panelW: m.w, panelH: m.h, lut: "M841", pauses: p, fault: f}
		d := newIT8951(bus, sleep, m.w, m.h, newDriver.mirror, "1.48")
		if f.busy {
			d.ReadyTimeout = 50 * time.Millisecond
		}
		return rig{d, bus.take}
	}
	panic(m.code + " has no bus")
}

func base12(d Display) *panel12 {
	if v2, ok := d.(*epd12in48V2); ok {
		return v2.panel12
	}
	return d.(*panel12)
}

// eachPanel runs a test for every model with a panel, that is all but image_file*.
func eachPanel(t *testing.T, test func(t *testing.T, m model)) {
	for _, m := range models {
		if _, files := m.driver.(toFiles); files {
			continue
		}
		t.Run(m.code, func(t *testing.T) {
			t.Parallel()
			test(t, m)
		})
	}
}

// blackOnly: the driver shows red as black. epd5in83b_V2 does so although its panel is
// sold with red, see newEPD5in83bV2.
func blackOnly(m model) bool { return m.inks == bw || m.code == "epd5in83b_V2" }

func modelOf(t *testing.T, code string) model {
	t.Helper()
	m, ok := find(code)
	if !ok {
		t.Fatalf("no model %s", code)
	}
	return m
}

// patternFrame is trace.py's test frame: the same formula, packed like render.Pack.
func patternFrame(w, h int) render.Frame {
	c := render.NewCanvas(w, h, render.FontDefault, 12)
	for y := range h {
		for x := range w {
			switch {
			case (x*7+y*3)%11 < 3:
				c.Set(x, y, render.InkBlack)
			case (x+2*y)%13 == 0:
				c.Set(x, y, render.InkColour)
			}
		}
	}
	f, err := render.Pack(c, w, h, 0)
	if err != nil {
		panic(err)
	}
	return f
}

// pauses adds a driver's sleeps to an op log; nil logs none, like the upstream traces.
// Pauses add up until the next operation that is not a status poll, so the log pins the
// delay between two commands, not how a BUSY loop slices it.
type pauses struct{ since time.Duration }

func (p *pauses) sleep(d time.Duration) { p.since += d }

func (p *pauses) appendTo(ops []string) []string {
	if p == nil || p.since == 0 {
		return ops
	}
	ops = append(ops, "wait "+p.since.String())
	p.since = 0
	return ops
}

// dataText is how the tracers write sent bytes: in full, or as length and hash.
func dataText(p []byte) string {
	if len(p) <= 32 {
		return hex.EncodeToString(p)
	}
	sum := sha256.Sum256(p)
	return fmt.Sprintf("%d sha256:%s", len(p), hex.EncodeToString(sum[:])[:16])
}

// traceBus logs what a driver sends in the format of tools/epdtrace/trace.py:
// consecutive data writes are merged, BUSY reads alternate 1, 0, 1, 0 …
type traceBus struct {
	ops       []string
	data      []byte
	busy      int
	pauses    *pauses
	fault     fault
	busyLevel int // the level that means busy, for fault.busy
}

func (b *traceBus) take() []string {
	b.flush()
	ops := b.pauses.appendTo(b.ops)
	b.ops, b.busy = nil, 0
	return ops
}

func (b *traceBus) flush() {
	if b.data != nil {
		b.ops = append(b.ops, "data "+dataText(b.data))
	}
	b.data = nil
}

func (b *traceBus) add(op string) error {
	b.flush()
	if op != "cmd 71" {
		b.ops = b.pauses.appendTo(b.ops)
	}
	b.ops = append(b.ops, op)
	return nil
}

func (b *traceBus) Open() error              { return b.add("open") }
func (b *traceBus) Close() error             { return b.add("close") }
func (b *traceBus) SetReset(high bool) error { return b.add("rst " + hexLevel(high)) }
func (b *traceBus) Command(c byte) error {
	return errors.Join(b.add(fmt.Sprintf("cmd %02x", c)), b.fault.failCommand())
}
func (b *traceBus) Data(p ...byte) error {
	if b.fault.data {
		return errBroken
	}
	if b.data == nil {
		b.data = []byte{}
	}
	b.data = append(b.data, p...)
	return nil
}
func (b *traceBus) BusyLevel() (int, error) {
	if b.fault.busy {
		return b.busyLevel, nil
	}
	b.busy ^= 1
	return b.busy, nil
}

func hexLevel(high bool) string {
	if high {
		return "01"
	}
	return "00"
}

// traceBus12 logs what a 12.48" driver sends in the format of tools/epdtrace/trace12.py:
// every byte with the parts it is selected for, consecutive data to the same parts
// merged, BUSY reads alternating 1, 0, 1, 0 … across all parts.
type traceBus12 struct {
	ops       []string
	data      []byte
	dataParts Part
	busy      int
	pauses    *pauses
	fault     fault
	temp      byte // what the sensor answers
}

func (b *traceBus12) take() []string {
	b.flush()
	ops := b.pauses.appendTo(b.ops)
	b.ops, b.busy = nil, 0
	return ops
}

func (b *traceBus12) flush() {
	if b.data != nil {
		b.ops = append(b.ops, fmt.Sprintf("data %v %s", b.dataParts, dataText(b.data)))
	}
	b.data = nil
}

func (b *traceBus12) add(op string) error {
	b.flush()
	if !strings.HasPrefix(op, "cmd ") || !strings.HasSuffix(op, " 71") {
		b.ops = b.pauses.appendTo(b.ops)
	}
	b.ops = append(b.ops, op)
	return nil
}

func (b *traceBus12) Open() error  { return b.add("open") }
func (b *traceBus12) Close() error { return b.add("close") }
func (b *traceBus12) SetReset(high bool) error {
	return errors.Join(b.add("rst M1S1 "+hexLevel(high)), b.add("rst M2S2 "+hexLevel(high)))
}
func (b *traceBus12) Command(p Part, c byte) error {
	return errors.Join(b.add(fmt.Sprintf("cmd %v %02x", p, c)), b.fault.failCommand())
}
func (b *traceBus12) Data(p Part, d ...byte) error {
	if b.fault.data {
		return errBroken
	}
	if b.data != nil && b.dataParts != p {
		b.flush()
	}
	if b.data == nil {
		b.data, b.dataParts = []byte{}, p
	}
	b.data = append(b.data, d...)
	return nil
}
func (b *traceBus12) BusyLevel(Part) (int, error) {
	if b.fault.busy {
		return 0, nil
	}
	b.busy ^= 1
	return b.busy, nil
}
func (b *traceBus12) ReadData(p Part) (byte, error) {
	return b.temp, b.add(fmt.Sprintf("read %v dc=1", p))
}
