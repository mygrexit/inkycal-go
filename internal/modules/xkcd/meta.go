package xkcd

import "inkycal/internal/modules"

var Meta = modules.Meta{
	Name: "Xkcd", Title: "xkcd", Description: "The latest or a random xkcd comic.", Group: "info",
	MinW: 160, MinH: 80,
	Fields: []modules.Field{
		{Key: "mode", Label: "Comic", Kind: modules.KindSelect, Options: []any{"latest", "random"}, Default: "latest", Labels: map[string]string{"latest": "The latest", "random": "A random one"}},
		{Key: "palette", Label: "Colours", Kind: modules.KindSelect, Options: []any{"bw", "bwr", "bwy"}, Default: "bw",
			Labels: map[string]string{"bw": "Black and white", "bwr": "With red", "bwy": "With yellow"}},
		{Key: "alt", Label: "Show the alt text", Kind: modules.KindSelect, Options: []any{"no", "yes"}, Default: "no"},
		{Key: "filter", Label: "Skip comics that don't fit", Kind: modules.KindSelect, Options: []any{"no", "yes"}, Default: "no", Advanced: true},
	},
}
