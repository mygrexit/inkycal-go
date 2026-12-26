package builder

import (
	"net/http"
	"time"

	"inkycal/internal/epd"
	"inkycal/internal/layout"
	"inkycal/internal/modules"
	"inkycal/internal/timefmt"
)

// catalog sends what the page builds its forms from: displays, modules, templates, and
// the numbers the renderer works with.
func (s *Server) catalog(http.ResponseWriter, *http.Request) ([]byte, error) {
	list := epd.Panels()
	panels := make(map[string]epd.Panel, len(list))
	for _, p := range list {
		panels[p.Model] = p
	}
	return toJSON(map[string]any{
		"examples":     s.formatExamples(),
		"guides":       guides,
		"templates":    templates,
		"tile_padding": [2]int{tilePadX, tilePadY},
		"panels":       panels,
		"panel_list":   list,
		"modules":      catalogModules(s.cfg.Catalog),
		"grid":         layout.Default,
		"font_rule":    modules.AutoFont,
	})
}

// catalogModules sends every module's fields as a list (JSON [] rather than null).
func catalogModules(ms []modules.Meta) []modules.Meta {
	out := make([]modules.Meta, len(ms))
	for i, m := range ms {
		if m.Fields == nil {
			m.Fields = []modules.Field{}
		}
		out[i] = m
	}
	return out
}

// formatExamples renders every date/time format option on a fixed day, so the builder can
// offer "Tue, 13 Oct" instead of "ddd, D MMM".
func (s *Server) formatExamples() map[string]map[string]string {
	at := time.Date(2026, 10, 13, 9, 30, 0, 0, time.UTC)
	out := map[string]map[string]string{"en": {}, "de": {}}
	for _, m := range s.cfg.Catalog {
		for _, f := range m.Fields {
			if f.Key != "date_format" && f.Key != "time_format" {
				continue
			}
			for _, o := range f.Options {
				if format, ok := o.(string); ok {
					for lang := range out {
						out[lang][format] = timefmt.Format(at, format, lang)
					}
				}
			}
		}
	}
	return out
}
