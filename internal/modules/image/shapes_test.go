package image

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"testing"
	"time"

	"inkycal/internal/config"
	"inkycal/internal/modules"
	"inkycal/internal/modules/modulestest"
	"inkycal/internal/render"
)

// The three picture modules at every tile shape: scaling, rotating, dithering and
// palettes decide every pixel here.
func TestShapes(t *testing.T) {
	data := pngBytes(t, scene(320, 200))
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.ServeContent(w, r, "p.png", time.Time{}, bytes.NewReader(data))
	}))
	t.Cleanup(srv.Close)
	dir := t.TempDir()
	writePNG(t, filepath.Join(dir, "1.png"), scene(90, 60))
	writePNG(t, filepath.Join(dir, "2.png"), scene(60, 90))
	for _, tc := range []struct {
		name, config string
		def          modules.Def
	}{
		{"image-bwr", `{"path":"` + srv.URL + `","palette":"bwr"}`, ImageDef},
		{"image-turned", `{"path":"` + srv.URL + `","palette":"bw","autoflip":true,"orientation":"vertical","max_width_percent":80,"max_height_percent":"60"}`, ImageDef},
		{"server", `{"path":"` + srv.URL + `/?w={width}&h={height}","palette":"bwy","path_body":"a,b"}`, ServerDef},
		{"slideshow", `{"path":"` + dir + `","palette":"16gray","dither":false}`, SlideshowDef},
	} {
		t.Run(tc.name, func(t *testing.T) {
			modulestest.Shapes(t, tc.def.Meta, func(c config.Common) (*render.Canvas, error) {
				m, err := tc.def.New(c, json.RawMessage(tc.config))
				if err != nil {
					return nil, err
				}
				return m.Generate(context.Background(), newEnv(t))
			})
		})
	}
}
