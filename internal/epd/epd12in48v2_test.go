package epd

import (
	"errors"
	"slices"
	"testing"

	"inkycal/internal/render"
)

// testFrame12 marks every byte with its row and column so slicing errors show up.
func testFrame12() render.Frame {
	f := render.Frame{W: 1304, H: 984, Black: make([]byte, 163*984), Red: make([]byte, 163*984)}
	for y := 0; y < 984; y++ {
		for x := 0; x < 163; x++ {
			f.Black[y*163+x] = byte(y*7 + x)
			f.Red[y*163+x] = byte(y*3 + x*5)
		}
	}
	return f
}

func region(plane []byte, y0, y1, x0, x1 int) []byte {
	var out []byte
	for y := y0; y < y1; y++ {
		out = append(out, plane[y*163+x0:y*163+x1]...)
	}
	return out
}

// Each part gets its own quarter of both planes.
func TestEPD12in48SplitsFrameIntoFourParts(t *testing.T) {
	f := testFrame12()
	d := newRig(modelOf(t, "epd_12_in_48_colour_V2"), nil, fault{})
	if err := d.Show(f); err != nil {
		t.Fatal(err)
	}
	ops := d.log()
	for _, q := range []struct {
		part           string
		y0, y1, x0, x1 int
	}{
		{"S2", 0, 492, 0, 81}, {"M2", 0, 492, 81, 163},
		{"M1", 492, 984, 0, 81}, {"S1", 492, 984, 81, 163},
	} {
		for cmd, plane := range map[string][]byte{"10": f.Black, "13": f.Red} {
			i := slices.Index(ops, "cmd "+q.part+" "+cmd)
			want := "data " + q.part + " " + dataText(region(plane, q.y0, q.y1, q.x0, q.x1))
			if i < 0 || ops[i+1] != want {
				t.Errorf("%s: plane %s wrong", q.part, cmd)
			}
		}
	}
}

func TestEPD12in48RejectsImplausibleTemperature(t *testing.T) {
	for raw, want := range map[byte]string{0x7F: "14", 0x37: "14", 0x17: "17", 0x00: "14"} {
		bus := &traceBus12{temp: raw}
		if err := newEPD12in48V2(bus, noSleep).Show(testFrame12()); err != nil {
			t.Fatal(err)
		}
		ops := bus.take()
		if i := slices.Index(ops, "cmd ALL e5"); ops[i+1] != "data ALL "+want {
			t.Errorf("sensor says %#x: sent %q, want %s", raw, ops[i+1], want)
		}
	}
}

// Prepare + Show must send exactly what Show alone sends, just split in time.
func TestEPD12in48PrepareThenShowMatchesShow(t *testing.T) {
	m := modelOf(t, "epd_12_in_48_colour_V2")
	plain := newRig(m, &pauses{}, fault{})
	if err := plain.Show(testFrame12()); err != nil {
		t.Fatal(err)
	}
	split := newRig(m, &pauses{}, fault{})
	if err := split.Display.(Preparer).Prepare(); err != nil {
		t.Fatal(err)
	}
	if err := split.Show(testFrame12()); err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(plain.log(), split.log()) {
		t.Error("prepared show differs")
	}
}

// A prepared panel that shows nothing goes back to deep sleep; an unprepared one is left alone.
func TestEPD12in48ReleaseSleepsPreparedPanel(t *testing.T) {
	d := newRig(modelOf(t, "epd_12_in_48_colour_V2"), nil, fault{})
	p := d.Display.(Preparer)
	if err := p.Release(); err != nil {
		t.Fatal(err)
	}
	if ops := d.log(); len(ops) != 0 {
		t.Fatalf("release without prepare: %v", ops)
	}
	if err := errors.Join(p.Prepare(), p.Release()); err != nil {
		t.Fatal(err)
	}
	ops := d.log()
	if got := ops[len(ops)-3:]; !slices.Equal(got, []string{"cmd ALL 07", "data ALL a5", "close"}) {
		t.Errorf("released panel not in deep sleep, or bus open: %v", got)
	}
	// The next Show initialises again.
	if err := d.Show(testFrame12()); err != nil {
		t.Fatal(err)
	}
	if ops := d.log(); ops[0] != "open" {
		t.Errorf("show after release did not start over: %q", ops[0])
	}
}

// A panel that fails to prepare is closed, and Show starts from scratch.
func TestEPD12in48FailedPrepareClosesTheBus(t *testing.T) {
	d := newRig(modelOf(t, "epd_12_in_48_colour_V2"), nil, fault{command: 3})
	if err := d.Display.(Preparer).Prepare(); err == nil {
		t.Fatal("no error")
	}
	if ops := d.log(); ops[len(ops)-1] != "close" {
		t.Error("bus left open")
	}
	if err := d.Show(testFrame12()); err != nil {
		t.Fatal(err)
	}
	if ops := d.log(); ops[0] != "open" {
		t.Errorf("show starts with %q", ops[0])
	}
}
