// Package weather shows today's weather: date, conditions, high and low, wind, sun times and
// a timeline until the evening, from OpenWeatherMap or Open-Meteo (internal/forecast). The
// settings are those of inkycal_weather.py.
package weather

import (
	"context"
	"strings"

	"inkycal/internal/config"
	"inkycal/internal/forecast"
	"inkycal/internal/modules"
	"inkycal/internal/render"
)

type Module struct {
	common config.Common
	src    forecast.Source
	set    settings
}

type rawConfig struct {
	forecast.Settings
	Units      string         `json:"units"`
	HourFormat config.FlexInt `json:"hour_format"`
}

var Def = modules.Define(Meta, func(c config.Common, rc rawConfig) (modules.Module, error) {
	src, err := rc.Source(c.Language, forecast.Want{})
	if err != nil {
		return nil, err
	}
	units := forecast.Units{Fahrenheit: strings.EqualFold(rc.Units, "imperial"), Hour12: rc.HourFormat == 12}
	return &Module{common: c, src: src, set: settings{Units: units, Lang: c.Language}}, nil
})

func (m *Module) Generate(ctx context.Context, env *modules.Env) (*render.Canvas, error) {
	r, err := m.src.Fetch(ctx, env.Fetch, env.Loc)
	if err != nil {
		return nil, err
	}
	env.Stale = env.Stale || r.Stale

	w, h := m.common.InnerSize()
	c := env.Canvas(w, h, render.FontDefault, int(m.common.FontSize))
	drawDay(c, buildDay(m.set, r.Now, r.Points, env.Now), m.set.Lang)
	return c, nil
}
