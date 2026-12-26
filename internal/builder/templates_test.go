package builder

import (
	"testing"

	"inkycal/internal/app"
	"inkycal/internal/epd"
	"inkycal/internal/layout"
	"inkycal/internal/modules"
)

// Every template is a valid grid that gives each module at least its minimum size on
// the common displays.
func TestTemplatesFit(t *testing.T) {
	metas := map[string]modules.Meta{}
	for _, m := range app.Catalog {
		metas[m.Name] = m
	}
	for _, tpl := range templates {
		for _, model := range []string{"epd_7_in_5_v2_colour", "epd_12_in_48_colour_V2"} {
			panel, _ := epd.Find(model)
			pageW, areaH := panel.H, panel.W
			var cells []layout.Cell
			for _, m := range tpl.Modules {
				meta, ok := metas[m.Name]
				if !ok {
					t.Fatalf("%s: unknown module %s", tpl.ID, m.Name)
				}
				r := layout.Default.Rect(m.Cell, pageW, areaH)
				if r.W-2*tilePadX < meta.MinW || r.H-2*tilePadY < meta.MinH {
					t.Errorf("%s on %s: %s gets %dx%d, needs %dx%d", tpl.ID, model, m.Name, r.W-2*tilePadX, r.H-2*tilePadY, meta.MinW, meta.MinH)
				}
				cells = append(cells, m.Cell)
			}
			if err := layout.Default.Validate(cells); err != nil {
				t.Errorf("%s: %v", tpl.ID, err)
			}
		}
	}
}
