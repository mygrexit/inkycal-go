package app

import (
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"inkycal/internal/modules"
)

func TestCatalogMatchesRegistry(t *testing.T) {
	seen := map[string]bool{}
	for _, m := range Catalog {
		if _, ok := Registry[m.Name]; !ok {
			t.Errorf("Catalog has %q, Registry does not", m.Name)
		}
		seen[m.Name] = true
	}
	for name := range Registry {
		if !seen[name] {
			t.Errorf("Registry has %q without Meta in Catalog", name)
		}
	}
	if !slices.IsSortedFunc(Catalog, func(a, b modules.Meta) int { return strings.Compare(a.Title, b.Title) }) {
		t.Error("Catalog is not sorted by title")
	}
}

// Every key upstream's generator writes is editable in the builder, or listed here as
// read by upstream only.
var upstreamOnlyKeys = map[string]map[string]bool{
	"Weather":     {"forecast_interval": true, "round_temperature": true, "round_windspeed": true, "use_beaufort": true},
	"Fullweather": {"orientation": true, "keep_history": true, "font": true, "chart_title": true, "weekly_title": true, "icon_outline": true},
}

func TestCatalogCoversUpstreamKeys(t *testing.T) {
	data, err := os.ReadFile(filepath.Join("testdata", "upstream-generator.json"))
	if err != nil {
		t.Fatal(err)
	}
	var s struct {
		Modules []struct {
			Name   string         `json:"name"`
			Config map[string]any `json:"config"`
		} `json:"modules"`
	}
	if err := json.Unmarshal(data, &s); err != nil {
		t.Fatal(err)
	}
	fields := map[string]map[string]bool{}
	for _, m := range Catalog {
		fields[m.Name] = map[string]bool{}
		for _, f := range m.Fields {
			fields[m.Name][f.Key] = true
		}
	}
	common := map[string]bool{"size": true, "padding_x": true, "padding_y": true, "fontsize": true, "language": true}
	for _, m := range s.Modules {
		if fields[m.Name] == nil {
			continue // not ported (Webshot)
		}
		for k := range m.Config {
			if !common[k] && !fields[m.Name][k] && !upstreamOnlyKeys[m.Name][k] {
				t.Errorf("%s: upstream key %q is not in Meta", m.Name, k)
			}
		}
	}
}

// The builder groups the gallery; format fields offer options (rendered as examples)
// instead of token strings.
func TestCatalogIsFriendly(t *testing.T) {
	groups := map[string]bool{"weather": true, "calendar": true, "info": true, "pictures": true}
	for _, m := range Catalog {
		if !groups[m.Group] {
			t.Errorf("%s: group %q", m.Name, m.Group)
		}
		for _, f := range m.Fields {
			if (f.Key == "date_format" || f.Key == "time_format") && (f.Kind != modules.KindSelect || len(f.Options) < 3 || !f.Custom) {
				t.Errorf("%s.%s: want a select of formats with a custom option", m.Name, f.Key)
			}
		}
	}
}

// Whatever a new tile cannot work without has the words for its button in the builder. A
// place stands for its coordinates.
func TestCatalogAsksForWhatIsRequired(t *testing.T) {
	for _, m := range Catalog {
		for _, f := range m.Fields {
			required := f.Required && !f.Advanced && f.Default == nil || f.Kind == modules.KindPlace
			if required != (f.Ask != "") {
				t.Errorf("%s: %q needs an answer: %v, but Ask is %q", m.Name, f.Key, required, f.Ask)
			}
		}
	}
}
