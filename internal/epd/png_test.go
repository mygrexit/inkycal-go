package epd

import (
	"errors"
	"image/color"
	"image/png"
	"os"
	"path/filepath"
	"testing"

	"inkycal/internal/render"
)

func TestImageFileWritesPortraitCanvas(t *testing.T) {
	for _, tc := range []struct {
		model string
		w, h  int
	}{{"image_file", 800, 480}, {"image_file_12_in_48", 1304, 984}} {
		t.Run(tc.model, func(t *testing.T) {
			dir := t.TempDir()
			t.Chdir(dir) // it writes into the working directory, like upstream
			d, err := Open(tc.model, "")
			if err != nil {
				t.Fatal(err)
			}
			c := render.NewCanvas(tc.h, tc.w, render.FontDefault, 12) // portrait, as Inkycal renders
			c.Set(10, 20, render.InkBlack)
			c.Set(30, 40, render.InkColour)
			f, err := render.Pack(c, tc.w, tc.h, 0)
			if err != nil {
				t.Fatal(err)
			}
			if err := d.Show(f); err != nil {
				t.Fatal(err)
			}
			for _, name := range []string{"getbuffer_image.png", "display_image.png"} {
				r, err := os.Open(filepath.Join(dir, name))
				if err != nil {
					t.Fatal(err)
				}
				img, err := png.Decode(r)
				r.Close()
				if err != nil {
					t.Fatal(err)
				}
				if b := img.Bounds(); b.Dx() != tc.h || b.Dy() != tc.w {
					t.Fatalf("%s: %v, want portrait %dx%d", name, b, tc.h, tc.w)
				}
				for _, p := range []struct {
					x, y int
					want color.NRGBA
				}{{10, 20, color.NRGBA{0, 0, 0, 255}}, {30, 40, color.NRGBA{255, 0, 0, 255}}, {0, 0, color.NRGBA{255, 255, 255, 255}}} {
					if got := color.NRGBAModel.Convert(img.At(p.x, p.y)).(color.NRGBA); got != p.want {
						t.Errorf("%s (%d,%d) = %v, want %v", name, p.x, p.y, got, p.want)
					}
				}
			}
			if err := d.Show(patternFrame(10, 10)); err == nil {
				t.Error("wrong frame size accepted")
			}
		})
	}
}

func TestImageFileClearEndsWhite(t *testing.T) {
	dir := t.TempDir()
	d := NewImageFile(dir, 800, 480)
	if err := d.Clear(1); err != nil {
		t.Fatal(err)
	}
	r, err := os.Open(filepath.Join(dir, "display_image.png"))
	if err != nil {
		t.Fatal(err)
	}
	defer r.Close()
	img, err := png.Decode(r)
	if err != nil {
		t.Fatal(err)
	}
	if got := color.NRGBAModel.Convert(img.At(5, 5)).(color.NRGBA); got != (color.NRGBA{255, 255, 255, 255}) {
		t.Errorf("after clear: %v", got)
	}
}

func TestPNGDisplay(t *testing.T) {
	path := filepath.Join(t.TempDir(), "preview.png")
	d := NewPNG(path, 800, 480)
	c := render.NewCanvas(480, 800, render.FontDefault, 14)
	f, _ := render.Pack(c, 800, 480, 0)
	if err := d.Show(f); err != nil {
		t.Fatal(err)
	}
	fh, err := os.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer fh.Close()
	img, err := png.Decode(fh)
	if err != nil {
		t.Fatal(err)
	}
	if b := img.Bounds(); b.Dx() != 800 || b.Dy() != 480 {
		t.Errorf("png size %v", b)
	}
}

// The service and the installer run as root; the pictures are for the user to look at.
func TestPicturesAreReadableByOthers(t *testing.T) {
	dir := t.TempDir()
	f := plainFrame(modelOf(t, "epd_7_in_5_v2"), 0xFF, 0)
	err := errors.Join(NewPNG(filepath.Join(dir, "preview.png"), 800, 480).Show(f), NewImageFile(dir, 800, 480).Show(f))
	if err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"preview.png", "getbuffer_image.png", "display_image.png"} {
		info, err := os.Stat(filepath.Join(dir, name))
		if err != nil {
			t.Fatal(err)
		}
		if info.Mode().Perm() != 0o644 {
			t.Errorf("%s has mode %v", name, info.Mode())
		}
	}
}
