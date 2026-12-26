package epd

import (
	"fmt"
	"strings"
	"time"

	"inkycal/internal/render"
)

// Part selects sub-panels of the 12.48" panel; each one has its own controller.
type Part uint8

const (
	M1  Part = 1 << iota // bottom left
	S1                   // bottom right
	M2                   // top right
	S2                   // top left
	All = M1 | S1 | M2 | S2
)

func (p Part) String() string {
	if p == All {
		return "ALL"
	}
	var names []string
	for _, n := range []struct {
		p    Part
		name string
	}{{M1, "M1"}, {S1, "S1"}, {M2, "M2"}, {S2, "S2"}} {
		if p&n.p != 0 {
			names = append(names, n.name)
		}
	}
	return strings.Join(names, "+")
}

// Bus12 is the hardware interface of the 12.48" panel: one SPI bus, a chip select per part,
// shared DC/RST lines per pair (M1S1, M2S2) and a BUSY pin per part.
type Bus12 interface {
	Open() error
	Close() error
	SetReset(high bool) error        // both RST lines
	Command(p Part, c byte) error    // DC low, write one byte to the selected parts
	Data(p Part, data ...byte) error // DC high, write bytes to the selected parts
	BusyLevel(p Part) (int, error)   // raw BUSY level of one part
	ReadData(p Part) (byte, error)   // DC high, read one byte from one part (3-wire SPI)
}

const (
	w12, h12 = 1304, 984
	stride12 = w12 / 8 // 163 bytes per row
	split12X = 81      // bytes: left parts are 648 px wide, right parts 656 px
	split12Y = 492     // rows: top parts, then bottom parts
)

// panel12 is the shared skeleton of the 12.48" drivers (b/w, colour V1, colour V2): one
// HAT with four controllers, each showing a quarter of the picture. It is to them what
// panel is to the single-controller drivers.
type panel12 struct {
	bus         Bus12
	sleep       func(time.Duration)
	BusyTimeout time.Duration // give up waiting for a part after this long

	colour      bool         // takes black + red planes; otherwise red is merged into black
	initSeq     func() error // everything after reset() in upstream init()
	asksM2Twice bool         // upstream sends M2 one more status query before polling it

	ready bool // init ran already: the next session starts with its body
}

func newPanel12(bus Bus12, sleep func(time.Duration), colour bool) *panel12 {
	return &panel12{bus: bus, sleep: sleep, BusyTimeout: 120 * time.Second, colour: colour}
}

func (e *panel12) Size() (int, int) { return w12, h12 }

func (e *panel12) cmd(p Part, c byte, data ...byte) error {
	if err := e.bus.Command(p, c); err != nil {
		return err
	}
	if len(data) == 0 {
		return nil
	}
	return e.bus.Data(p, data...)
}

// op12 is one command with its data, to one or more parts.
type op12 struct {
	p    Part
	c    byte
	data []byte
}

func (e *panel12) cmds(seq ...op12) error {
	for _, s := range seq {
		if err := e.cmd(s.p, s.c, s.data...); err != nil {
			return err
		}
	}
	return nil
}

// Steps all three drivers send in their init().
var (
	booster12 = []op12{
		{M1, 0x06, []byte{0x17, 0x17, 0x39, 0x17}},
		{M2, 0x06, []byte{0x17, 0x17, 0x39, 0x17}},
	}
	resolution12 = []op12{
		{M1, 0x61, []byte{0x02, 0x88, 0x01, 0xEC}}, // 648x492
		{S1, 0x61, []byte{0x02, 0x90, 0x01, 0xEC}}, // 656x492
		{M2, 0x61, []byte{0x02, 0x90, 0x01, 0xEC}},
		{S2, 0x61, []byte{0x02, 0x88, 0x01, 0xEC}},
	}
)

// panelSetting12 is the panel setting (0x00) of the bottom and the top parts.
func panelSetting12(bottom, top byte) []op12 {
	return []op12{{M1, 0x00, []byte{bottom}}, {S1, 0x00, []byte{bottom}}, {M2, 0x00, []byte{top}}, {S2, 0x00, []byte{top}}}
}

var (
	lutVcom12 = []byte{
		0x00, 0x10, 0x10, 0x01, 0x08, 0x01, 0x00, 0x06, 0x01, 0x06, 0x01, 0x05,
		0x00, 0x08, 0x01, 0x08, 0x01, 0x06, 0x00, 0x06, 0x01, 0x06, 0x01, 0x05,
		0x00, 0x05, 0x01, 0x1E, 0x0F, 0x06, 0x00, 0x05, 0x01, 0x1E, 0x0F, 0x01,
		0x00, 0x04, 0x05, 0x08, 0x08, 0x01, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0,
	}
	lutWW12 = []byte{
		0x91, 0x10, 0x10, 0x01, 0x08, 0x01, 0x04, 0x06, 0x01, 0x06, 0x01, 0x05,
		0x84, 0x08, 0x01, 0x08, 0x01, 0x06, 0x80, 0x06, 0x01, 0x06, 0x01, 0x05,
		0x00, 0x05, 0x01, 0x1E, 0x0F, 0x06, 0x00, 0x05, 0x01, 0x1E, 0x0F, 0x01,
		0x08, 0x04, 0x05, 0x08, 0x08, 0x01, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0,
	}
	lutBW12 = []byte{
		0xA8, 0x10, 0x10, 0x01, 0x08, 0x01, 0x84, 0x06, 0x01, 0x06, 0x01, 0x05,
		0x84, 0x08, 0x01, 0x08, 0x01, 0x06, 0x86, 0x06, 0x01, 0x06, 0x01, 0x05,
		0x8C, 0x05, 0x01, 0x1E, 0x0F, 0x06, 0x8C, 0x05, 0x01, 0x1E, 0x0F, 0x01,
		0xF0, 0x04, 0x05, 0x08, 0x08, 0x01, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0,
	}
	lutWB12 = lutWW12 // identical tables in the Waveshare driver
	lutBB12 = []byte{
		0x92, 0x10, 0x10, 0x01, 0x08, 0x01, 0x80, 0x06, 0x01, 0x06, 0x01, 0x05,
		0x84, 0x08, 0x01, 0x08, 0x01, 0x06, 0x04, 0x06, 0x01, 0x06, 0x01, 0x05,
		0x00, 0x05, 0x01, 0x1E, 0x0F, 0x06, 0x00, 0x05, 0x01, 0x1E, 0x0F, 0x01,
		0x01, 0x04, 0x05, 0x08, 0x08, 0x01, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0,
	}
)

// luts12 loads the waveforms, the same for both colour versions.
var luts12 = []op12{
	{All, 0x20, lutVcom12}, {All, 0x21, lutWW12}, {All, 0x22, lutBW12},
	{All, 0x23, lutWB12}, {All, 0x24, lutBB12}, {All, 0x25, lutWW12},
}

// waitBusy polls one part's status (BUSY low = busy) every 10 ms.
func (e *panel12) waitBusy(p Part) error {
	const step = 10 * time.Millisecond
	for waited := time.Duration(0); ; waited += step {
		if err := e.bus.Command(p, 0x71); err != nil {
			return err
		}
		level, err := e.bus.BusyLevel(p)
		if err != nil {
			return err
		}
		if waited == 0 && p == M2 && e.asksM2Twice {
			if err := e.bus.Command(p, 0x71); err != nil {
				return err
			}
		}
		if level == 1 {
			break
		}
		if waited >= e.BusyTimeout {
			return fmt.Errorf("epd: part %v stays busy, check wiring and power", p)
		}
		e.sleep(step)
	}
	e.sleep(200 * time.Millisecond)
	return nil
}

func (e *panel12) init() error {
	if e.ready {
		e.ready = false
		return nil
	}
	if err := e.bus.Open(); err != nil {
		return err
	}
	if err := reset(e.bus, e.sleep, 200*time.Millisecond, 10*time.Millisecond); err != nil {
		return err
	}
	return e.initSeq()
}

// quadrant is where a part's piece of the picture lies.
type quadrant struct {
	p         Part
	top, left bool
}

// The order in which upstream fills the parts.
var (
	quadrants12       = []quadrant{{M1, false, true}, {S1, false, false}, {M2, true, false}, {S2, true, true}}
	quadrants12Colour = []quadrant{{S2, true, true}, {M2, true, false}, {M1, false, true}, {S1, false, false}}
)

// of copies the quadrant out of a full-panel bit plane.
func (q quadrant) of(plane []byte) []byte {
	y0, x0, x1 := 0, 0, split12X
	if !q.top {
		y0 = split12Y
	}
	if !q.left {
		x0, x1 = split12X, stride12
	}
	out := make([]byte, 0, (x1-x0)*split12Y)
	for y := y0; y < y0+split12Y; y++ {
		out = append(out, plane[y*stride12+x0:y*stride12+x1]...)
	}
	return out
}

func (e *panel12) transfer(black, red []byte) error {
	if !e.colour {
		for _, q := range quadrants12 {
			if err := e.cmd(q.p, 0x13, q.of(black)...); err != nil {
				return err
			}
		}
		return nil
	}
	for _, q := range quadrants12Colour {
		if err := e.cmds(op12{q.p, 0x10, q.of(black)}, op12{q.p, 0x13, q.of(red)}); err != nil {
			return err
		}
	}
	return nil
}

func (e *panel12) refresh(black, red []byte) error {
	if err := e.transfer(black, red); err != nil {
		return err
	}
	if err := e.cmd(M1|M2, 0x04); err != nil { // power on
		return err
	}
	e.sleep(300 * time.Millisecond)
	if err := e.cmd(All, 0x12); err != nil { // refresh
		return err
	}
	for _, p := range []Part{M1, S1, M2, S2} {
		if err := e.waitBusy(p); err != nil {
			return err
		}
	}
	return nil
}

func (e *panel12) deepSleep() error {
	if err := e.cmd(All, 0x02); err != nil { // power off
		return err
	}
	e.sleep(300 * time.Millisecond)
	if err := e.cmd(All, 0x07, 0xA5); err != nil { // deep sleep
		return err
	}
	e.sleep(300 * time.Millisecond)
	return e.bus.Close()
}

func (e *panel12) run(body func() error) error {
	return session(e.bus.Close, e.init, body, e.deepSleep)
}

// Show transfers the frame and refreshes the panel.
func (e *panel12) Show(f render.Frame) error {
	if err := checkFrame(f, w12, h12); err != nil {
		return err
	}
	black := f.Black
	if !e.colour {
		black = mergedBlack(f)
	}
	return e.run(func() error { return e.refresh(black, f.Red) })
}

// Clear runs upstream calibrate() in one session ending in deep sleep.
func (e *panel12) Clear(cycles int) error {
	return e.run(calibrate(stride12*h12, e.colour, cycles, e.refresh))
}
