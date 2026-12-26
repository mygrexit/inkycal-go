package epd

import (
	"cmp"
	"slices"
	"testing"
)

func TestPanels(t *testing.T) {
	ps := Panels()
	if len(ps) != len(models) {
		t.Fatalf("%d panels for %d models", len(ps), len(models))
	}
	names, codes := map[string]bool{}, map[string]bool{}
	for _, p := range ps {
		if p.Name == "" || p.Inches == 0 || p.Group == "" || p.W == 0 || p.H == 0 {
			t.Errorf("%s: incomplete %+v", p.Model, p)
		}
		if inkWords[p.Inks] == "" {
			t.Errorf("%s: ink set %q", p.Model, p.Inks)
		}
		if names[p.Name] || codes[p.Model] {
			t.Errorf("duplicate %q %q", p.Model, p.Name)
		}
		names[p.Name], codes[p.Model] = true, true
	}
	real := slices.IndexFunc(ps, func(p Panel) bool { return p.Group == noPanel })
	if !slices.IsSortedFunc(ps[:real], func(a, b Panel) int { return cmp.Compare(a.Inches, b.Inches) }) {
		t.Error("panels not sorted by size")
	}
	if slices.ContainsFunc(ps[real:], func(p Panel) bool { return p.Group != noPanel }) {
		t.Error("a panel comes after the entries without a display")
	}
}

func TestFind(t *testing.T) {
	want := Panel{Model: "epd_12_in_48_colour_V2", Name: "Waveshare 12.48″ V2 · black, white, red", Inches: 12.48,
		Inks: "bwr", W: 1304, H: 984, Group: "12–13″", Hint: "The current colour version; a sticker on the back says V2."}
	if got, ok := Find(want.Model); !ok || got != want {
		t.Errorf("got  %+v\nwant %+v", got, want)
	}
	if p, _ := Find("image_file"); p.Name != "No display (PNG, 7.5″ size)" {
		t.Errorf("a file has no inks to name: %q", p.Name)
	}
	if _, ok := Find("epd_1_in_1"); ok {
		t.Error("found an unknown model")
	}
	if _, err := Open("epd_1_in_1", ""); err == nil {
		t.Error("opened an unknown model")
	}
}
