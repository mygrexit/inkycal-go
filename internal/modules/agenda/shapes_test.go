package agenda

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"inkycal/internal/config"
	"inkycal/internal/fetch"
	"inkycal/internal/modules"
	"inkycal/internal/modules/modulestest"
	"inkycal/internal/render"
	"inkycal/internal/testkit"
)

func TestShapes(t *testing.T) {
	loc := testkit.Berlin(t)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.Write([]byte(ics)) }))
	t.Cleanup(srv.Close)
	for name, cfg := range map[string]string{
		"events":      `{"ical_urls":"` + srv.URL + `"}`,
		"two-columns": `{"ical_urls":"` + srv.URL + `","columns":2,"date_format":"dddd, D. MMMM","time_format":"h:mm a"}`,
		"empty":       `{}`,
	} {
		t.Run(name, func(t *testing.T) {
			modulestest.Shapes(t, Meta, func(c config.Common) (*render.Canvas, error) {
				m, err := Def.New(c, json.RawMessage(cfg))
				if err != nil {
					return nil, err
				}
				return m.Generate(context.Background(), &modules.Env{Now: time.Date(2026, 10, 10, 8, 0, 0, 0, loc), Loc: loc, Fetch: fetch.New("")})
			})
		})
	}
}
