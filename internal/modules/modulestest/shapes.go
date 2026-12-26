package modulestest

import (
	"bytes"
	"fmt"
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"inkycal/internal/config"
	"inkycal/internal/modules"
	"inkycal/internal/render"
	"inkycal/internal/testkit"
)

// Shape is an inner tile size a module must lay out in.
type Shape struct {
	Name string
	W, H int
}

// ShapesFor lists the tile shapes a builder user can make for a module on the 12.48"
// page (984 wide): its minimum, a tall column, a wide band, a square and a small tile.
func ShapesFor(m modules.Meta) []Shape {
	sq := max(m.MinW, m.MinH, 300)
	return []Shape{
		{"min", m.MinW, m.MinH},
		{"tall", max(m.MinW, 200), max(m.MinH, 640)},
		{"wide", 904, max(m.MinH, 130)},
		{"square", sq, sq},
		{"small", max(m.MinW, 160), max(m.MinH, 140)},
	}
}

// Shapes renders a module at every shape (gen builds and runs it for the given common
// keys) and fails on errors, panics, a wrong canvas size or another picture than the
// one recorded (see Pictures).
func Shapes(t *testing.T, m modules.Meta, gen func(c config.Common) (*render.Canvas, error)) {
	t.Helper()
	picture := Pictures(t)
	for _, s := range ShapesFor(m) {
		c := config.Common{Size: [2]int{s.W + 20, s.H + 20}, PaddingX: 10, PaddingY: 10,
			FontSize: config.FlexInt(modules.AutoFont.Size(s.W, s.H)), Language: "de"}
		cv, err := func() (cv *render.Canvas, err error) {
			defer func() {
				if r := recover(); r != nil {
					err = fmt.Errorf("panic: %v", r)
				}
			}()
			return gen(c)
		}()
		if err != nil {
			t.Errorf("%s %s %dx%d: %v", m.Name, s.Name, s.W, s.H, err)
			continue
		}
		if cv.W != s.W || cv.H != s.H {
			t.Errorf("%s %s: canvas %dx%d, want %dx%d", m.Name, s.Name, cv.W, cv.H, s.W, s.H)
		}
		picture(s.Name, cv)
	}
}

// Pictures returns a function that takes the test's drawings. At the end of the test
// they must be the ones recorded in testdata/pictures (testkit.Golden says how to record
// a change that is meant to alter them); what counts is the ink a panel shows. With
// INKYCAL_PREVIEW_DIR set each one is also written there as a PNG to look at.
func Pictures(t *testing.T) func(name string, c *render.Canvas) {
	t.Helper()
	test := strings.ReplaceAll(t.Name(), "/", "-") // a test may draw several settings, one per subtest
	var list strings.Builder
	t.Cleanup(func() { testkit.Golden(t, "pictures/"+test+".txt", list.String()) })
	return func(name string, c *render.Canvas) {
		t.Helper()
		f, err := render.Pack(c, c.W, c.H, 0)
		if err != nil {
			t.Fatal(err)
		}
		fmt.Fprintf(&list, "%s %dx%d %s\n", name, c.W, c.H, f.Hash())
		SavePNG(t, test+"-"+name, c)
	}
}

// SavePNG writes c as the panel shows it into $INKYCAL_PREVIEW_DIR, if that is set.
func SavePNG(t *testing.T, name string, c *render.Canvas) {
	t.Helper()
	dir := os.Getenv("INKYCAL_PREVIEW_DIR")
	if dir == "" {
		return
	}
	pkg, err := os.Getwd() // a test runs in its package's directory
	if err != nil {
		t.Fatal(err)
	}
	var img bytes.Buffer
	if err := png.Encode(&img, c.Preview()); err != nil {
		t.Fatal(err)
	}
	testkit.WriteFile(t, filepath.Join(dir, filepath.Base(pkg)+"-"+name+".png"), img.String())
}
