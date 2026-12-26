package epd

import (
	"bytes"
	"slices"
	"strings"
	"testing"

	"inkycal/internal/render"
)

// What holds for every driver, whatever its panel.

func plainFrame(m model, black, red byte) render.Frame {
	n := (m.w + 7) / 8 * m.h
	return render.Frame{W: m.w, H: m.h, Black: filled(n, black), Red: filled(n, red)}
}

func TestDriversMatchTheModelTable(t *testing.T) {
	eachPanel(t, func(t *testing.T, m model) {
		if w, h := newRig(m, nil, fault{}).Size(); w != m.w || h != m.h {
			t.Errorf("driver is %dx%d, table says %dx%d", w, h, m.w, m.h)
		}
	})
}

func TestDriversRejectWrongFrames(t *testing.T) {
	eachPanel(t, func(t *testing.T, m model) {
		d := newRig(m, nil, fault{})
		noRed := plainFrame(m, 0xFF, 0)
		noRed.Red = nil
		for name, f := range map[string]render.Frame{
			"wrong size": {W: 10, H: 10}, "no planes": {W: m.w, H: m.h}, "no red plane": noRed,
		} {
			if err := d.Show(f); err == nil {
				t.Errorf("%s: accepted", name)
			}
		}
		if ops := d.log(); len(ops) != 0 {
			t.Errorf("bus touched for a rejected frame: %v", ops)
		}
	})
}

// After any failure the bus is closed, so the panel is without power.
func TestDriversCloseTheBusOnErrors(t *testing.T) {
	eachPanel(t, func(t *testing.T, m model) {
		works := newRig(m, nil, fault{})
		if err := works.Show(plainFrame(m, 0xFF, 0)); err != nil {
			t.Fatal(err)
		}
		commands := 0
		for _, op := range works.log() {
			if strings.HasPrefix(op, "cmd ") {
				commands++
			}
		}
		for name, f := range map[string]fault{
			"stays busy": {busy: true}, "broken data": {data: true},
			"first command fails": {command: 1}, "last command (deep sleep) fails": {command: commands},
		} {
			d := newRig(m, nil, f)
			if err := d.Show(plainFrame(m, 0xFF, 0)); err == nil {
				t.Errorf("%s: no error", name)
			}
			ops := d.log()
			if n := len(ops); n == 0 || ops[n-1] != "close" || slices.Index(ops, "close") != n-1 {
				t.Errorf("%s: bus not closed once, at the end", name)
			}
		}
	})
}

// testdata/session pins one calibration cycle; more cycles repeat it. A panel does them
// in one session, the IT8951 in one per picture, as upstream's program does.
func TestDriversRepeatCalibrationCycles(t *testing.T) {
	eachPanel(t, func(t *testing.T, m model) {
		d := newRig(m, nil, fault{})
		sent := func(cycles int) (planes, sessions int) {
			if err := d.Clear(cycles); err != nil {
				t.Fatal(err)
			}
			for _, op := range d.log() {
				if op == "open" {
					sessions++
				}
				if strings.Contains(op, "sha256:") {
					planes++
				}
			}
			return planes, sessions
		}
		one, _ := sent(1)
		two, sessions := sent(2)
		three, _ := sent(3)
		if two <= one || three-two != two-one {
			t.Errorf("1, 2, 3 cycles send %d, %d, %d planes", one, two, three)
		}
		want := 1
		if m.inks == gray16 {
			want = 4 // black and white, twice
		}
		if sessions != want {
			t.Errorf("2 cycles ran in %d sessions, want %d", sessions, want)
		}
	})
}

// Black/white panels show red content as black (upstream main.py's _merge_bands).
func TestBlackWhiteDriversShowRedAsBlack(t *testing.T) {
	eachPanel(t, func(t *testing.T, m model) {
		if !blackOnly(m) {
			t.Skip("shows colour")
		}
		sent := func(f render.Frame) []string {
			d := newRig(m, nil, fault{})
			if err := d.Show(f); err != nil {
				t.Fatal(err)
			}
			return d.log()
		}
		red := plainFrame(m, 0xFF, 0xFF)
		if !slices.Equal(sent(red), sent(plainFrame(m, 0x00, 0x00))) {
			t.Error("an all-red picture differs from an all-black one")
		}
		if bytes.Contains(red.Black, []byte{0x00}) {
			t.Error("the caller's frame was changed")
		}
	})
}

func TestPixels4bpp(t *testing.T) {
	for _, tc := range []struct {
		black, red byte
		want       []byte
	}{
		// black, white, red (over black), white, white, black, red, white
		{0b01011011, 0b00100010, []byte{0x03, 0x43, 0x30, 0x43}},
		// white, black, red, red (over black), then 4 white
		{0b10101111, 0b00110000, []byte{0x30, 0x44, 0x33, 0x33}},
	} {
		if got := pixels4bpp([]byte{tc.black}, []byte{tc.red}); !bytes.Equal(got, tc.want) {
			t.Errorf("%08b/%08b: % x, want % x", tc.black, tc.red, got, tc.want)
		}
	}
	if got := pixels4bpp([]byte{0b01011011}, nil); !bytes.Equal(got, []byte{0x03, 0x03, 0x30, 0x33}) {
		t.Errorf("b/w: % x", got)
	}
}
