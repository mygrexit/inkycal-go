package picture

import (
	"bytes"
	"context"
	"image"
	"image/color"
	"image/png"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"inkycal/internal/fetch"
	"inkycal/internal/fetch/fetchtest"
	"inkycal/internal/problem"
	"inkycal/internal/render"
)

func solid(w, h int, c color.Color) *image.RGBA {
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	for y := range h {
		for x := range w {
			img.Set(x, y, c)
		}
	}
	return img
}

func count(c *render.Canvas) (black, colour int) {
	for y := 0; y < c.H; y++ {
		for x := 0; x < c.W; x++ {
			b, col := c.InkAt(x, y)
			if b {
				black++
			}
			if col {
				colour++
			}
		}
	}
	return
}

func TestDrawMapsToPalette(t *testing.T) {
	for _, tc := range []struct {
		name          string
		img           color.Color
		pal           Palette
		black, colour int
	}{
		{"white is paper", color.White, BWR, 0, 0},
		{"black", color.Black, BWR, 100, 0},
		{"red on bwr", color.RGBA{230, 20, 20, 255}, BWR, 0, 100},
		{"red on bw becomes ink or paper only", color.RGBA{230, 20, 20, 255}, BW, -1, 0},
		{"yellow on bwy", color.RGBA{250, 240, 10, 255}, BWY, 0, 100},
	} {
		c := render.NewCanvas(10, 10, render.FontDefault, 12)
		Draw(c, solid(10, 10, tc.img), 0, 0, tc.pal, false)
		b, col := count(c)
		if (tc.black >= 0 && b != tc.black) || col != tc.colour {
			t.Errorf("%s: black=%d colour=%d", tc.name, b, col)
		}
	}
}

func TestDitherKeepsMidGreyAtHalfInk(t *testing.T) {
	c := render.NewCanvas(40, 40, render.FontDefault, 12)
	Draw(c, solid(40, 40, color.Gray{Y: 128}), 0, 0, BW, true)
	b, _ := count(c)
	if b < 700 || b > 900 { // ~50 % of 1600
		t.Errorf("mid grey dithered to %d of 1600 black pixels", b)
	}
	c = render.NewCanvas(40, 40, render.FontDefault, 12)
	Draw(c, solid(40, 40, color.Gray{Y: 128}), 0, 0, BW, false)
	if b, _ := count(c); b != 1600 && b != 0 {
		t.Errorf("without dither a flat grey must map to one colour, got %d", b)
	}
}

func TestFitKeepsAspect(t *testing.T) {
	for _, tc := range []struct{ w, h, mw, mh, ww, wh int }{
		{400, 200, 100, 100, 100, 50},
		{200, 400, 100, 100, 50, 100},
		{10, 10, 300, 200, 200, 200}, // upscales like Python
	} {
		got := Fit(solid(tc.w, tc.h, color.Black), tc.mw, tc.mh).Bounds()
		if got.Dx() != tc.ww || got.Dy() != tc.wh {
			t.Errorf("%dx%d in %dx%d → %v", tc.w, tc.h, tc.mw, tc.mh, got)
		}
	}
}

func TestNeedsFlip(t *testing.T) {
	for _, tc := range []struct {
		w, h        int
		orientation string
		want        bool
	}{
		{10, 20, "horizontal", true}, {20, 10, "horizontal", false},
		{10, 20, "vertical", false}, {20, 10, "vertical", true},
		{10, 10, "horizontal", false}, {10, 10, "vertical", false}, {10, 20, "", false},
	} {
		if got := NeedsFlip(tc.w, tc.h, tc.orientation); got != tc.want {
			t.Errorf("%dx%d towards %q: %v, want %v", tc.w, tc.h, tc.orientation, got, tc.want)
		}
	}
}

func TestRotate90(t *testing.T) {
	tall := solid(10, 20, color.Black)
	tall.Set(0, 0, color.White) // top-left marker
	r := Rotate90(tall)
	if b := r.Bounds(); b.Dx() != 20 || b.Dy() != 10 {
		t.Errorf("a 10x20 image turned is %v", b)
	}
	// Counter-clockwise: top-left goes to bottom-left.
	if r.At(0, 9) != (color.RGBA{255, 255, 255, 255}) {
		t.Errorf("marker not at bottom-left after rotation")
	}
}

func TestParsePalette(t *testing.T) {
	for in, want := range map[string]Palette{"": BW, "bw": BW, "16gray": BW, " BWR ": BWR, "bwy": BWY} {
		if got, err := ParsePalette(in); err != nil || got != want {
			t.Errorf("%q: %q, %v, want %q", in, got, err, want)
		}
	}
	if _, err := ParsePalette("Rainbow"); err == nil || err.Error() != `palette "rainbow": want bw, bwr, bwy or 16gray` {
		t.Errorf("unknown palette: %v", err)
	}
}

func TestFlattenMakesTransparencyWhite(t *testing.T) {
	img := image.NewNRGBA(image.Rect(0, 0, 2, 1))
	img.Set(1, 0, color.NRGBA{0, 0, 0, 255})
	f := Flatten(img)
	if r, g, b, _ := f.At(0, 0).RGBA(); r>>8 != 255 || g>>8 != 255 || b>>8 != 255 {
		t.Errorf("transparent pixel is not white")
	}
}

func TestLoadFromURLAndFile(t *testing.T) {
	var buf bytes.Buffer
	png.Encode(&buf, solid(3, 2, color.Black))
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.Write(buf.Bytes()) }))
	defer srv.Close()
	for _, url := range []string{srv.URL, strings.Replace(srv.URL, "http:", "Http:", 1)} {
		img, _, err := Load(context.Background(), fetch.New(""), url+"/x.png")
		if err != nil || img.Bounds().Dx() != 3 {
			t.Fatalf("%s: %v %v", url, img, err)
		}
	}
	if _, _, err := Load(context.Background(), fetch.New(""), "/does/not/exist.png"); err == nil {
		t.Error("missing file must fail")
	}
	if _, err := Decode([]byte("nope")); err == nil {
		t.Error("garbage must fail")
	}
}

// The login page of a public Wi-Fi must not take the place of the last good copy, which
// is shown when the next update finds the service down.
func TestLoginPageDoesNotReplaceThePicture(t *testing.T) {
	var buf bytes.Buffer
	if err := png.Encode(&buf, solid(4, 2, color.Black)); err != nil {
		t.Fatal(err)
	}
	fc := fetchtest.Client(t, fetchtest.Answers(buf.String(), "<html>Please log in</html>"))
	load := func() (image.Image, bool, error) { return Load(t.Context(), fc, "https://example.com/a.png") }
	if img, stale, err := load(); err != nil || stale || img.Bounds().Dx() != 4 {
		t.Fatalf("%v, stale %v, %v", img, stale, err)
	}
	if _, _, err := load(); problem.Classify(err) != problem.BadResponse {
		t.Errorf("login page: %v", err)
	}
	if img, stale, err := load(); err != nil || !stale || img.Bounds().Dx() != 4 {
		t.Errorf("service down: stale %v, %v; want the last good copy", stale, err)
	}
}
