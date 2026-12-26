package fullweather

import (
	"inkycal/internal/forecast"
	"inkycal/internal/modules"
)

var Meta = modules.Meta{
	Name: "Fullweather", Title: "Weather (full)", Description: "Current conditions, a temperature and rain chart and a 5-day forecast.", Group: "weather",
	MinW: 400, MinH: 80,
	Fields: []modules.Field{
		{Key: "location", Label: "Place", Help: "Type your town and pick it from the list", Ask: "Choose your town", Kind: modules.KindPlace},
		forecast.ProviderField,
		forecast.APIKeyField,
		{Key: "latitude", Label: "Latitude", Kind: modules.KindNumber, Required: true, Advanced: true},
		{Key: "longitude", Label: "Longitude", Kind: modules.KindNumber, Required: true, Advanced: true},
		{Key: "api_version", Label: "OpenWeatherMap version", Help: "3.0 adds the UV index and needs a One Call subscription", Kind: modules.KindSelect, Options: []any{"2.5", "3.0"}, Default: "2.5", Advanced: true,
			ShowIf: &modules.Cond{Key: "provider", Values: []any{forecast.OpenWeatherMap}}},
		{Key: "temp_unit", Label: "Temperature", Kind: modules.KindSelect, Options: []any{"celsius", "fahrenheit"}, Default: "celsius",
			Labels: map[string]string{"celsius": "°C", "fahrenheit": "°F"}},
		{Key: "wind_unit", Label: "Wind", Kind: modules.KindSelect, Options: []any{"meters_sec", "km_hour", "miles_hour", "knots", "beaufort"}, Default: "meters_sec",
			Labels: map[string]string{"meters_sec": "Metres per second", "km_hour": "Kilometres per hour", "miles_hour": "Miles per hour", "knots": "Knots", "beaufort": "Beaufort"}},
		{Key: "wind_gusts", Label: "Show gusts", Kind: modules.KindBool, Default: true, Advanced: true},
		{Key: "min_max_annotations", Label: "Label highs and lows", Kind: modules.KindBool, Default: false, Advanced: true},
		{Key: "hour_format", Label: "Clock", Kind: modules.KindSelect, Options: []any{24, 12}, Default: 24, Labels: map[string]string{"24": "24 hours", "12": "12 hours"}},
		{Key: "locale", Label: "Locale", Help: "e.g. de_DE.UTF-8, wins over the language", Kind: modules.KindText, Advanced: true},
	},
}
