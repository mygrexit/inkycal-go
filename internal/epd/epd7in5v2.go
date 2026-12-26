package epd

import "time"

// The 7.5" V2 panels, 800x480 (UC8179): epd_7_in_5_v2 (b/w) and epd_7_in_5_v2_colour
// (b/w/red). One controller, but upstream drives them with different sequences.

func init() { Models["epd_7_in_5_v2"] = [2]int{800, 480} }

// NewEPD7in5V2 creates the epd_7_in_5_v2 driver; sleep is time.Sleep in production.
// It has a booster soft start, and only the new-data RAM (0x13) is written.
func NewEPD7in5V2(bus Bus, sleep func(time.Duration)) Display {
	e := newPanel(bus, sleep, 800, 480)
	e.resetHigh, e.resetLow, e.sleepWait = 20*time.Millisecond, 2*time.Millisecond, 2*time.Second
	// status query 0x71 before every BUSY read (BUSY low = busy), 20 ms tail
	e.poll71, e.pollStep, e.busyTail = true, 10*time.Millisecond, 20*time.Millisecond
	e.initSeq = initUC8179(e, []byte{0x17, 0x17, 0x28, 0x17}, 0x1F, 0x10)
	// refresh writes the black plane inverted (panel: 1 = black), as upstream getbuffer() does.
	e.refresh = func(black, _ []byte) error {
		if err := e.cmds(op{0x13, inverted(black)}, op{0x12, nil}); err != nil {
			return err
		}
		e.sleep(100 * time.Millisecond)
		return e.waitBusy()
	}
	return e
}

// NewEPD7in5V2Colour creates the epd_7_in_5_v2_colour driver.
func NewEPD7in5V2Colour(bus Bus, sleep func(time.Duration)) Display {
	e := newPanel(bus, sleep, 800, 480)
	e.colour, e.resetLow, e.sleepWait = true, 4*time.Millisecond, 2*time.Second
	e.poll71, e.pollStep, e.busyTail = true, 10*time.Millisecond, 200*time.Millisecond
	common := initUC8179(e, nil, 0x0F, 0x11)
	e.initSeq = func() error {
		if err := common(); err != nil {
			return err
		}
		return e.cmd(0x65, 0x00, 0x00, 0x00, 0x00) // gate/source start
	}
	e.refresh = func(black, red []byte) error {
		if err := e.cmds(op{0x10, black}, op{0x13, red}, op{0x12, nil}); err != nil {
			return err
		}
		e.sleep(100 * time.Millisecond)
		return e.waitBusy()
	}
	return e
}
