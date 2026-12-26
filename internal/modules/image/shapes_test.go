package image

import (
	"encoding/json"
	"net/http/httptest"
	"path/filepath"
	"testing"

	"inkycal/internal/config"
	"inkycal/internal/modules"
	"inkycal/internal/modules/modulestest"
	"inkycal/internal/render"
	"inkycal/internal/testkit"
)

// The three picture modules at every tile shape: scaling, rotating, dithering and
// palettes decide every pixel here.
func TestShapes(t *testing.T) {
	srv := httptest.NewServer(testkit.Answer(pngFile(t, scene(320, 200))))
	t.Cleanup(srv.Close)
	dir := t.TempDir()
	testkit.WriteFile(t, filepath.Join(dir, "1.png"), pngFile(t, scene(90, 60)))
	testkit.WriteFile(t, filepath.Join(dir, "2.png"), pngFile(t, scene(60, 90)))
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
				return m.Generate(t.Context(), newEnv(t))
			})
		})
	}
}
