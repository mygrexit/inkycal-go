package builder

import (
	"encoding/json"
	"os"
	"strings"
	"testing"

	"inkycal/internal/epd"
	"inkycal/internal/modules"
)

func TestCatalog(t *testing.T) {
	s, _ := newTestServer(t, gridSettings)
	rec := do(t, s, "GET", "/api/catalog", "", true)
	var got struct {
		Panels      map[string]epd.Panel `json:"panels"`
		Modules     []modules.Meta       `json:"modules"`
		Grid        struct{ Columns, Rows int }
		TilePadding [2]int           `json:"tile_padding"`
		FontRule    modules.FontRule `json:"font_rule"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil {
		t.Fatal(err)
	}
	if got.Panels["epd_12_in_48_colour_V2"].W != 1304 || len(got.Modules) != 2 || got.Grid.Columns != 12 {
		t.Errorf("catalog %+v", got)
	}
	// what tile.js makes new tiles with
	if got.TilePadding != [2]int{tilePadX, tilePadY} || got.FontRule != modules.AutoFont {
		t.Errorf("tile_padding %v font_rule %+v", got.TilePadding, got.FontRule)
	}
}

func TestCatalogFormatExamples(t *testing.T) {
	s, _ := newTestServer(t, gridSettings)
	s.cfg.Catalog = []modules.Meta{{Name: "Dot", Title: "Dot", Fields: []modules.Field{
		{Key: "date_format", Kind: modules.KindSelect, Options: []any{"D MMM", "ddd, D. MMM"}, Custom: true},
	}}}
	rec := do(t, s, "GET", "/api/catalog", "", true)
	var got struct {
		Examples map[string]map[string]string `json:"examples"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil {
		t.Fatal(err)
	}
	if got.Examples["de"]["ddd, D. MMM"] != "Di, 13. Okt" || got.Examples["en"]["D MMM"] != "13 Oct" {
		t.Errorf("examples %v", got.Examples)
	}
}

// Modules without settings (Greek, Jokes) send "fields": [], never null.
func TestCatalogFieldsAreLists(t *testing.T) {
	s, _ := newTestServer(t, gridSettings)
	s.cfg.Catalog = []modules.Meta{{Name: "Dot", Title: "Dot"}}
	if rec := do(t, s, "GET", "/api/catalog", "", true); strings.Contains(rec.Body.String(), `"fields":null`) {
		t.Errorf("%.200s", rec.Body)
	}
}

// The builder sizes text in JS with the rule the catalog sends; both sides check the
// same table, so a change on one side fails the other's tests.
func TestAutoFontFixture(t *testing.T) {
	data, err := os.ReadFile("ui/testdata/autofont.json")
	if err != nil {
		t.Fatal(err)
	}
	var fx struct {
		Rule  modules.FontRule `json:"rule"`
		Cases [][3]int         `json:"cases"`
	}
	if err := json.Unmarshal(data, &fx); err != nil {
		t.Fatal(err)
	}
	if fx.Rule != modules.AutoFont {
		t.Errorf("fixture rule %+v, Go has %+v: update ui/testdata/autofont.json (and autoFont in ui/grid.js if the formula changed)", fx.Rule, modules.AutoFont)
	}
	for _, c := range fx.Cases {
		if got := modules.AutoFont.Size(c[0], c[1]); got != c[2] {
			t.Errorf("AutoFont.Size(%d, %d) = %d, fixture says %d", c[0], c[1], got, c[2])
		}
	}
}
