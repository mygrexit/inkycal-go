package fullweather

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"sync/atomic"
	"testing"
	"time"

	"inkycal/internal/config"
	"inkycal/internal/fetch"
	"inkycal/internal/fetch/fetchtest"
	"inkycal/internal/forecast/forecasttest"
	"inkycal/internal/modules"
	"inkycal/internal/modules/modulestest"
	"inkycal/internal/render"
	"inkycal/internal/testkit"
)

func TestShapes(t *testing.T) {
	loc := testkit.Berlin(t)
	now := time.Date(2026, 10, 13, 6, 5, 0, 0, loc)
	var hits atomic.Int32
	fc := serveOWM(t, now, &hits)
	meteo := fetchtest.Client(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		io.WriteString(w, forecasttest.OpenMeteo(time.Date(2026, 10, 13, 0, 0, 0, 0, loc), 5*24))
	}))
	for _, tc := range []struct {
		name, config string
		fc           *fetch.Client
	}{
		{"defaults", `{"api_key":"k","latitude":52.52,"longitude":13.41}`, fc},
		{"fahrenheit", `{"api_key":"k","latitude":52.52,"longitude":13.41,"api_version":"3.0","temp_unit":"fahrenheit",
			"wind_unit":"miles_hour","wind_gusts":false,"min_max_annotations":true,"hour_format":12,"locale":"en_US.UTF-8"}`, fc},
		{"beaufort", `{"api_key":"k","latitude":52.52,"longitude":13.41,"wind_unit":"beaufort"}`, fc},
		{"open-meteo", `{"latitude":52.52,"longitude":13.41,"wind_unit":"km_hour"}`, meteo},
	} {
		t.Run(tc.name, func(t *testing.T) {
			modulestest.Shapes(t, Meta, func(c config.Common) (*render.Canvas, error) {
				m, err := Def.New(c, json.RawMessage(tc.config))
				if err != nil {
					return nil, err
				}
				return m.Generate(context.Background(), &modules.Env{Now: now, Loc: loc, Fetch: tc.fc})
			})
		})
	}
}
