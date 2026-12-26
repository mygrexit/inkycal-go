package forecast

import "inkycal/internal/modules"

// The builder's fields for which service Settings uses, the same in every weather view.
var (
	ProviderField = modules.Field{Key: "provider", Label: "Weather service", Kind: modules.KindSelect, Options: []any{OpenMeteo, OpenWeatherMap},
		Labels:  map[string]string{OpenMeteo: "Open-Meteo (free, no account)", OpenWeatherMap: "OpenWeatherMap (needs an API key)"},
		Default: OpenMeteo, Advanced: true}
	APIKeyField = modules.Field{Key: "api_key", Label: "OpenWeatherMap API key", Ask: "Enter the API key", Kind: modules.KindSecret, Required: true,
		ShowIf: &modules.Cond{Key: "provider", Values: []any{OpenWeatherMap}}}
)
