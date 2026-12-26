package builder

import (
	"bytes"
	"cmp"
	"encoding/json"
	"errors"
	"image"
	"image/color"
	"image/png"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"inkycal/internal/app"
	"inkycal/internal/config"
	"inkycal/internal/epd"
	"inkycal/internal/fetch"
	"inkycal/internal/fetch/fetchtest"
	"inkycal/internal/layout"
	"inkycal/internal/modules"
	"inkycal/internal/testkit"
)

// The builder shows every module and every template by a picture of itself, in
// ui/tiles/<module>.png and ui/templates/<id>.png. The modules draw them here from the
// sample data in gallery_data_test.go, the way the builder draws its preview.

// galleryInks are the only colours of these pictures, those of the preview for a panel
// with red ink; the "paper" view of the UI turns them into e-paper tones.
var galleryInks = color.Palette{color.RGBA{255, 255, 255, 255}, color.RGBA{0, 0, 0, 255}, colourRed}

func TestGalleryTiles(t *testing.T) {
	g := newGallery(t)
	var names []string
	for _, m := range app.Catalog {
		names = append(names, m.Name)
		t.Run(m.Name, func(t *testing.T) {
			s, ok := gallerySamples[m.Name]
			if !ok {
				t.Fatalf("no sample data: add %q to gallerySamples", m.Name)
			}
			if s.w <= 440 && (s.w*10 < s.h*14 || s.w*10 > s.h*16) {
				t.Errorf("%d×%d: a card of the gallery is 1.5 times as wide as high (a picture wider than 440 has a row of its own)", s.w, s.h)
			}
			whole := []templateModule{{Name: m.Name, Cell: layout.Cell{0, 0, 1, 1}}}
			comparePicture(t, "tiles", m.Name, g.page(t, s.w, s.h, layout.Grid{Columns: 1, Rows: 1}, whole, s.look))
		})
	}
	nothingElse(t, "tiles", names)
	for name := range gallerySamples {
		if !slices.Contains(names, name) {
			t.Errorf("gallerySamples has %q, the catalog does not", name)
		}
	}
}

func TestGalleryTemplates(t *testing.T) {
	g := newGallery(t)
	panel, _ := epd.Find("epd_7_in_5_v2_colour")
	var ids []string
	for _, tpl := range templates {
		ids = append(ids, tpl.ID)
		t.Run(tpl.ID, func(t *testing.T) {
			comparePicture(t, "templates", tpl.ID, g.page(t, panel.H, panel.W, layout.Default, tpl.Modules, tileLook{tilePadX, tilePadY, 0}))
		})
	}
	nothingElse(t, "templates", ids)
}

// gallery is what the modules draw the pictures from.
type gallery struct {
	now    time.Time
	fetch  *fetch.Client
	slides string // the slideshow's folder
	metas  map[string]modules.Meta
}

func newGallery(t *testing.T) gallery {
	t.Helper()
	g := gallery{
		now:    time.Date(2026, 5, 14, 7, 5, 0, 0, testkit.Berlin(t)),
		slides: filepath.ToSlash(t.TempDir()),
		metas:  map[string]modules.Meta{},
	}
	g.fetch = fetchtest.Client(t, galleryServer(g.now))
	testkit.WriteFile(t, filepath.Join(g.slides, "boat.png"), pngBytes(t, sailingBoat(360, 240)))
	for _, m := range app.Catalog {
		g.metas[m.Name] = m
	}
	return g
}

// tileLook is the padding and font size of a tile; font 0 is the automatic size.
type tileLook struct{ padX, padY, font int }

// page draws a new page with these tiles, each made like newTile and placeTile in
// ui/tile.js make it: the module's defaults, here with sample data, then the preset.
func (g gallery) page(t *testing.T, w, h int, grid layout.Grid, tiles []templateModule, look tileLook) *image.Paletted {
	t.Helper()
	entries := make([]map[string]any, len(tiles))
	for i, m := range tiles {
		r := grid.Rect(m.Cell, w, h)
		inW, inH := r.W-2*look.padX, r.H-2*look.padY
		fill := strings.NewReplacer("{width}", strconv.Itoa(inW), "{height}", strconv.Itoa(inH), "{slides}", g.slides)
		cfg := g.metas[m.Name].Defaults()
		for key, v := range gallerySamples[m.Name].data {
			if text, ok := v.(string); ok {
				v = fill.Replace(text)
			}
			cfg[key] = v
		}
		maps.Copy(cfg, m.Config)
		maps.Copy(cfg, map[string]any{
			"cell": m.Cell, "size": [2]int{r.W, r.H}, "padding_x": look.padX, "padding_y": look.padY,
			"fontsize": cmp.Or(look.font, modules.AutoFont.Size(inW, inH)), "language": "en",
		})
		entries[i] = map[string]any{"position": i + 1, "name": m.Name, "config": cfg}
	}
	var s map[string]any
	if err := json.Unmarshal([]byte(newSettings), &s); err != nil {
		t.Fatal(err)
	}
	s["grid"], s["modules"] = grid, entries
	body, err := json.Marshal(s)
	if err != nil {
		t.Fatal(err)
	}
	st, err := config.Parse(body, "settings")
	if err != nil {
		t.Fatal(err)
	}
	page, err := app.Compose(t.Context(), app.ComposeOptions{
		Settings: st, PanelW: h, PanelH: w, // panels are landscape, pages portrait
		Fetch: g.fetch, Loc: g.now.Location(), Registry: app.Registry,
	}, g.now)
	if err != nil {
		t.Fatal(err)
	}
	for i, m := range page.Modules {
		if m.Err != nil || m.Stale {
			t.Fatalf("%s did not get its sample data (stale: %v): %v", tiles[i].Name, m.Stale, m.Err)
		}
	}
	shown := page.Canvas.PreviewInks("bwr", colourRed)
	out := image.NewPaletted(shown.Rect, galleryInks)
	for y := range h {
		for x := range w {
			out.Set(x, y, shown.At(x, y))
		}
	}
	return out
}

// comparePicture compares got pixel by pixel with ui/<folder>/<name>.png, or writes that
// file when recorded results are updated.
func comparePicture(t *testing.T, folder, name string, got *image.Paletted) {
	t.Helper()
	path := filepath.Join("ui", folder, name+".png")
	if testkit.Update() {
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		testkit.WriteFile(t, path, pngBytes(t, got))
		return
	}
	const redraw = "INKYCAL_UPDATE_GOLDEN=1 go test -run Gallery ./internal/builder draws it; look at it before you commit it"
	data, err := os.ReadFile(path)
	if errors.Is(err, fs.ErrNotExist) {
		t.Fatalf("%s is missing: %s", path, redraw)
	}
	if err != nil {
		t.Fatal(err)
	}
	want, err := png.Decode(bytes.NewReader(data))
	if err != nil {
		t.Fatalf("%s: %v", path, err)
	}
	if want.Bounds() != got.Rect {
		t.Fatalf("%s is outdated, it has %v pixels and not %v: %s", path, want.Bounds().Size(), got.Rect.Size(), redraw)
	}
	differ := 0
	for y := range got.Rect.Dy() {
		for x := range got.Rect.Dx() {
			if color.RGBAModel.Convert(want.At(x, y)) != got.At(x, y) {
				differ++
			}
		}
	}
	if differ > 0 {
		t.Errorf("%s is outdated, %d pixels are drawn differently now: %s", path, differ, redraw)
	}
}

// nothingElse checks that ui/<folder> holds no picture besides those of names, or deletes
// it when recorded results are updated.
func nothingElse(t *testing.T, folder string, names []string) {
	t.Helper()
	files, err := os.ReadDir(filepath.Join("ui", folder))
	if err != nil {
		t.Fatal(err)
	}
	for _, f := range files {
		if name, ok := strings.CutSuffix(f.Name(), ".png"); ok && slices.Contains(names, name) {
			continue
		}
		path := filepath.Join("ui", folder, f.Name())
		if !testkit.Update() {
			t.Errorf("%s belongs to nothing the builder offers: delete it", path)
		} else if err := os.Remove(path); err != nil {
			t.Error(err)
		}
	}
}

// pngBytes is img as the smallest PNG the encoder makes.
func pngBytes(t *testing.T, img image.Image) string {
	t.Helper()
	var buf bytes.Buffer
	if err := (&png.Encoder{CompressionLevel: png.BestCompression}).Encode(&buf, img); err != nil {
		t.Fatal(err)
	}
	return buf.String()
}
