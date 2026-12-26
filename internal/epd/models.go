package epd

import (
	"cmp"
	"fmt"
	"slices"
	"time"
)

// model is one supported display: what a buyer sees and how it is driven.
type model struct {
	code   string // "model" in settings.json, upstream's name
	name   string // what is printed on the box, without the inks
	inches float64
	inks   string
	w, h   int // native size, landscape
	hint   string
	driver driver
}

// The inks a model shows. The colour layer is red or, on some "(C)" panels, yellow; the
// IT8951 panels show it as dark grey.
const (
	bw     = "bw"
	bwr    = "bwr"
	gray16 = "gray16"
)

const (
	hint5in83V1 = "V1 has 600 × 448 pixels; newer panels are V2."
	hint5in83V2 = "V2 has 648 × 480 pixels (sticker on the back)."
	hint7in5V2  = "800 × 480 pixels, the most common 7.5″ panel."
	hint7in5HD  = "880 × 528 pixels, sold as HD or V3."
	hintIT8951  = "16 grey levels, driven by the IT8951 board."
	hintFile    = "Writes the picture to a file — for trying things out."
)

// models are all supported displays. epd5in83b_V2 takes a colour picture but drives its
// panel in black and white, see newEPD5in83bV2.
var models = []model{
	{"epd_4_in_2", "Waveshare 4.2″", 4.2, bw, 400, 300, "", onHAT(newEPD4in2)},
	{"epd_4_in_2_colour", "Waveshare 4.2″ (B/C)", 4.2, bwr, 400, 300, "Colour models print red (B) or yellow (C): choose yours under Page.", onHAT(newEPD4in2Colour)},
	{"epd_5_in_83", "Waveshare 5.83″ V1", 5.83, bw, 600, 448, hint5in83V1, onHAT(newEPD5in83)},
	{"epd_5_in_83_colour", "Waveshare 5.83″ V1 (B/C)", 5.83, bwr, 600, 448, hint5in83V1, onHAT(newEPD5in83Colour)},
	{"epd_5_in_83_V2", "Waveshare 5.83″ V2", 5.83, bw, 648, 480, hint5in83V2, onHAT(newEPD5in83V2)},
	{"epd5in83b_V2", "Waveshare 5.83″ V2 (B)", 5.83, bwr, 648, 480, hint5in83V2, onHAT(newEPD5in83bV2)},
	{"epd_7_in_5", "Waveshare 7.5″ V1", 7.5, bw, 640, 384, "The first 7.5″ panel: 640 × 384 pixels.", onHAT(newEPD7in5)},
	{"epd_7_in_5_colour", "Waveshare 7.5″ V1 (B/C)", 7.5, bwr, 640, 384, "The first 7.5″ panel: 640 × 384 pixels. Red (B) or yellow (C).", onHAT(newEPD7in5Colour)},
	{"epd_7_in_5_v2", "Waveshare 7.5″ V2", 7.5, bw, 800, 480, hint7in5V2, onHAT(newEPD7in5V2)},
	{"epd_7_in_5_v2_colour", "Waveshare 7.5″ V2 (B)", 7.5, bwr, 800, 480, hint7in5V2, onHAT(newEPD7in5V2Colour)},
	{"epd_7_in_5_v3", "Waveshare 7.5″ HD", 7.5, bw, 880, 528, hint7in5HD, onHAT(newEPD7in5V3)},
	{"epd_7_in_5_v3_colour", "Waveshare 7.5″ HD (B)", 7.5, bwr, 880, 528, hint7in5HD, onHAT(newEPD7in5V3Colour)},
	{"epd_12_in_48", "Waveshare 12.48″", 12.48, bw, w12, h12, "", onHAT12(newEPD12in48)},
	{"epd_12_in_48_colour", "Waveshare 12.48″ V1 (B)", 12.48, bwr, w12, h12, "Older colour version; the current one is V2.", onHAT12(newEPD12in48Colour)},
	{"epd_12_in_48_colour_V2", "Waveshare 12.48″ V2", 12.48, bwr, w12, h12, "Current colour version (sticker on the back says V2).", onHAT12(newEPD12in48V2)},
	{"epd_13_in_3", "Waveshare 13.3″ (K)", 13.3, bw, 960, 680, "", onHAT(newEPD13in3)},
	{"epd_13_in_3_colour", "Waveshare 13.3″ (B)", 13.3, bwr, 960, 680, "", onHAT(newEPD13in3Colour)},
	{"7_in_8", "Waveshare 7.8″ IT8951 HAT", 7.8, gray16, 1872, 1404, hintIT8951, onIT8951{}},
	{"9_in_7", "Waveshare 9.7″ IT8951 HAT", 9.7, gray16, 1200, 825, hintIT8951, onIT8951{}},
	{"10_in_3", "Waveshare 10.3″ IT8951 HAT", 10.3, gray16, 1872, 1404, hintIT8951, onIT8951{mirror: true}},
	{"image_file", "No display (PNG, 7.5″ size)", 7.5, bwr, 800, 480, hintFile, toFiles{}},
	{"image_file_12_in_48", "No display (PNG, 12.48″ size)", 12.48, bwr, w12, h12, hintFile, toFiles{}},
}

// driver opens a model's display. Those for a panel get their bus from the wiring they
// are made for (hat_linux.go); tests give them a fake one instead.
type driver interface {
	open(m model, vcom string) (Display, error)
}

type (
	onHAT    func(Bus, func(time.Duration)) Display   // Waveshare's e-Paper HAT
	onHAT12  func(Bus12, func(time.Duration)) Display // the 12.48" HAT with its four controllers
	onIT8951 struct{ mirror bool }                    // the IT8951 HAT; mirror: see IT8951
	toFiles  struct{}                                 // no panel: PNGs in the working directory
)

func (newDriver onHAT) open(model, string) (Display, error) {
	bus, err := newHAT()
	if err != nil {
		return nil, err
	}
	return newDriver(bus, time.Sleep), nil
}

func (newDriver onHAT12) open(model, string) (Display, error) {
	bus, err := newHAT12()
	if err != nil {
		return nil, err
	}
	return newDriver(bus, time.Sleep), nil
}

func (d onIT8951) open(m model, vcom string) (Display, error) {
	bus, err := newHATIT8951()
	if err != nil {
		return nil, err
	}
	return newIT8951(bus, time.Sleep, m.w, m.h, d.mirror, vcom), nil
}

func (toFiles) open(m model, _ string) (Display, error) { return newImageFile("", m.w, m.h), nil }

func find(code string) (model, bool) {
	i := slices.IndexFunc(models, func(m model) bool { return m.code == code })
	if i < 0 {
		return model{}, false
	}
	return models[i], true
}

// Open returns the display for a "model" of settings.json. vcom is the voltage printed on
// an IT8951 panel's cable, "" for upstream's default; the other models have no use for it.
func Open(code, vcom string) (Display, error) {
	m, ok := find(code)
	if !ok {
		return nil, fmt.Errorf("display model %q not supported", code)
	}
	return m.driver.open(m, vcom)
}

// Panel describes a model in words a buyer recognises from the box.
type Panel struct {
	Model  string  `json:"model"`
	Name   string  `json:"name"`
	Inches float64 `json:"inches"` // diagonal, for true-size previews
	Inks   string  `json:"inks"`   // "bw", "bwr" or "gray16"
	W      int     `json:"w"`
	H      int     `json:"h"`
	Group  string  `json:"group"` // size group for the picker
	Hint   string  `json:"hint,omitempty"`
}

var inkWords = map[string]string{bw: "black, white", bwr: "black, white, red", gray16: "16 greys"}

func (m model) panel() Panel {
	p := Panel{Model: m.code, Name: m.name, Inches: m.inches, Inks: m.inks, W: m.w, H: m.h, Hint: m.hint}
	if _, noPanel := m.driver.(toFiles); !noPanel {
		p.Name += " · " + inkWords[m.inks]
	}
	switch {
	case m.inches < 5:
		p.Group = "4″"
	case m.inches < 7:
		p.Group = "5–6″"
	case m.inches < 9:
		p.Group = "7–8″"
	case m.inches < 12:
		p.Group = "9–10″"
	default:
		p.Group = "12–13″"
	}
	return p
}

// Find describes the model with this code.
func Find(code string) (Panel, bool) {
	m, ok := find(code)
	if !ok {
		return Panel{}, false
	}
	return m.panel(), true
}

// Panels lists every supported model, smallest first.
func Panels() []Panel {
	out := make([]Panel, len(models))
	for i, m := range models {
		out[i] = m.panel()
	}
	slices.SortFunc(out, func(a, b Panel) int {
		return cmp.Or(cmp.Compare(a.Inches, b.Inches), cmp.Compare(a.Name, b.Name))
	})
	return out
}
