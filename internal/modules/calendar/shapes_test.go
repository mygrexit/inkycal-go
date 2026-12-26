package calendar

import (
	"context"
	"encoding/json"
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
	url, _ := serveICS(t)
	for name, cfg := range map[string]string{
		"events":  `{"show_events":true,"weekday_prefix":true,"date_format":"D. MMM","ical_urls":"` + url + `"}`,
		"merged":  `{"ical_urls":["` + url + `","` + url + `"],"dedupe_events":true,"calendar_labels":"Alex,Sam","week_starts_on":"Sunday","time_format":"h:mm a"}`,
		"no-list": `{"show_events":false,"ical_urls":"` + url + `"}`,
	} {
		t.Run(name, func(t *testing.T) {
			modulestest.Shapes(t, Meta, func(c config.Common) (*render.Canvas, error) {
				m, err := Def.New(c, json.RawMessage(cfg))
				if err != nil {
					return nil, err
				}
				return m.Generate(context.Background(), &modules.Env{Now: time.Date(2026, 10, 10, 9, 0, 0, 0, loc), Loc: loc, Fetch: fetch.New("")})
			})
		})
	}
}
