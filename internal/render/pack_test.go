package render

import (
	"image/color"
	"testing"
)

// bitSet reads a pixel of a plane that is one byte (8 px) wide.
func bitSet(plane []byte, x, y int) bool { return plane[y]&(0x80>>x) != 0 }

func TestPackRotatesPortraitCounterClockwise(t *testing.T) {
	c := NewCanvas(4, 8, FontDefault, 14) // portrait for an 8x4 panel
	c.Set(3, 0, InkBlack)                 // top-right of portrait → top-left of panel
	c.Set(0, 0, InkColour)                // top-left of portrait → bottom-left of panel
	f, err := Pack(c, 8, 4, 0)
	if err != nil {
		t.Fatal(err)
	}
	if bitSet(f.Black, 0, 0) {
		t.Error("expected black (bit 0) at panel (0,0)")
	}
	if !bitSet(f.Red, 0, 3) {
		t.Error("expected red at panel (0,3)")
	}
	if !bitSet(f.Black, 7, 3) || bitSet(f.Red, 7, 3) {
		t.Error("untouched pixel must be white")
	}
}

func TestPackOrientation180(t *testing.T) {
	c := NewCanvas(8, 4, FontDefault, 14) // already landscape
	c.Set(0, 0, InkBlack)
	f, err := Pack(c, 8, 4, 180)
	if err != nil {
		t.Fatal(err)
	}
	if bitSet(f.Black, 7, 3) {
		t.Error("expected black at (7,3) after 180° flip")
	}
	if !bitSet(f.Black, 0, 0) {
		t.Error("(0,0) must be white after flip")
	}
}

func TestPackRejectsWrongSize(t *testing.T) {
	if _, err := Pack(NewCanvas(5, 5, FontDefault, 14), 8, 4, 0); err == nil {
		t.Fatal("expected error")
	}
}

func TestHashChangesWithContent(t *testing.T) {
	c := NewCanvas(8, 4, FontDefault, 14)
	a, _ := Pack(c, 8, 4, 0)
	b, _ := Pack(c, 8, 4, 0)
	if a.Hash() != b.Hash() {
		t.Fatal("same content, different hash")
	}
	c.Set(1, 1, InkColour)
	d, _ := Pack(c, 8, 4, 0)
	if a.Hash() == d.Hash() {
		t.Fatal("different content, same hash")
	}
}

func TestPreviewColours(t *testing.T) {
	c := NewCanvas(8, 4, FontDefault, 14)
	c.Set(1, 1, InkBlack)
	c.Set(2, 1, InkColour)
	f, _ := Pack(c, 8, 4, 0)
	p := f.Preview()
	if p.RGBAAt(1, 1) != (color.RGBA{0, 0, 0, 255}) || p.RGBAAt(2, 1) != (color.RGBA{255, 0, 0, 255}) || p.RGBAAt(0, 0) != (color.RGBA{255, 255, 255, 255}) {
		t.Error("preview colours wrong")
	}
}

func BenchmarkPack(b *testing.B) {
	c := NewCanvas(984, 1304, FontDefault, 20)
	c.Text(40, 200, "Benchmark", Style{Font: FontDisplay, Size: 120}, InkColour)
	b.ReportAllocs()
	for b.Loop() {
		if _, err := Pack(c, 1304, 984, 0); err != nil {
			b.Fatal(err)
		}
	}
}
