package weather

import (
	"inkycal/internal/forecast"
	"inkycal/internal/modules"
)

var Meta = modules.Meta{
	Name: "Weather", Title: "Weather", Description: "Today: date, conditions, high/low, wind, sun times and a timeline.", Group: "weather",
	MinW: 300, MinH: 60,
	Fields: []modules.Field{
		{Key: "location", Label: "Place", Help: "Type your town and pick it from the list", Ask: "Choose your town", Kind: modules.KindPlace, Required: true},
		forecast.ProviderField,
		forecast.APIKeyField,
		{Key: "latitude", Label: "Latitude", Kind: modules.KindNumber, Required: true, Advanced: true,
			ShowIf: &modules.Cond{Key: "provider", Values: []any{forecast.OpenMeteo}}},
		{Key: "longitude", Label: "Longitude", Kind: modules.KindNumber, Required: true, Advanced: true,
			ShowIf: &modules.Cond{Key: "provider", Values: []any{forecast.OpenMeteo}}},
		{Key: "units", Label: "Units", Kind: modules.KindSelect, Options: []any{"metric", "imperial"}, Default: "metric",
			Labels: map[string]string{"metric": "°C, m/s", "imperial": "°F, mph"}},
		{Key: "hour_format", Label: "Clock", Kind: modules.KindSelect, Options: []any{24, 12}, Default: 24, Labels: map[string]string{"24": "24 hours", "12": "12 hours"}},
	},
}
