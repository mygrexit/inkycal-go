package xkcd

import (
	"encoding/json"
	"testing"
	"time"

	"inkycal/internal/config"
	"inkycal/internal/modules"
	"inkycal/internal/modules/modulestest"
	"inkycal/internal/render"
)

func TestShapes(t *testing.T) {
	srv := serveXkcd(t, 200, 150)
	for name, cfg := range map[string]string{
		"latest": `{"mode":"latest","palette":"bwr","alt":"yes"}`,
		"random": `{"mode":"random","palette":"bw","alt":"no","filter":"yes"}`,
	} {
		t.Run(name, func(t *testing.T) {
			modulestest.Shapes(t, Meta, func(c config.Common) (*render.Canvas, error) {
				m, err := Def.New(c, json.RawMessage(cfg))
				if err != nil {
					return nil, err
				}
				return m.Generate(t.Context(), &modules.Env{Now: time.Date(2026, 10, 13, 6, 0, 0, 0, time.UTC), Loc: time.UTC, Fetch: srv.fetch})
			})
		})
	}
}
