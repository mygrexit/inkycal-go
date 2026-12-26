package image

import "inkycal/internal/modules"

// lookFields are the picture keys the three modules share (rawLook).
func lookFields(ditherDefault bool) []modules.Field {
	return []modules.Field{
		{Key: "palette", Label: "Colours", Kind: modules.KindSelect, Options: []any{"bw", "bwr", "bwy"}, Default: "bwr",
			Labels: map[string]string{"bw": "Black and white", "bwr": "With red", "bwy": "With yellow"}},
		{Key: "dither", Label: "Dots for shades of grey", Kind: modules.KindBool, Default: ditherDefault, Advanced: true},
		{Key: "autoflip", Label: "Rotate to fit", Kind: modules.KindBool, Default: false, Advanced: true},
		{Key: "orientation", Label: "Rotate towards", Kind: modules.KindSelect, Options: []any{"vertical", "horizontal"}, Advanced: true,
			Labels: map[string]string{"vertical": "Upright", "horizontal": "Sideways"}},
		{Key: "max_width_percent", Label: "Largest width (%)", Kind: modules.KindNumber, Default: 100, Advanced: true},
		{Key: "max_height_percent", Label: "Largest height (%)", Kind: modules.KindNumber, Default: 100, Advanced: true},
	}
}

var ImageMeta = modules.Meta{
	Name: "Inkyimage", Title: "Picture", Description: "One picture from a file or URL.", Group: "pictures",
	MinW: 40, MinH: 40,
	Fields: append([]modules.Field{
		{Key: "path", Label: "File or URL", Help: "e.g. /home/pi/pictures/cat.jpg", Ask: "Which picture?", Kind: modules.KindText, Required: true},
	}, lookFields(true)...),
}

var SlideshowMeta = modules.Meta{
	Name: "Slideshow", Title: "Slideshow", Description: "Pictures from a folder, a new one per interval.", Group: "pictures",
	MinW: 40, MinH: 40,
	Fields: append([]modules.Field{
		{Key: "path", Label: "Folder", Help: "e.g. /home/pi/pictures", Ask: "Which folder?", Kind: modules.KindText, Required: true},
		{Key: "interval", Label: "Minutes per picture", Kind: modules.KindNumber, Default: 1440},
	}, lookFields(true)...),
}

var ServerMeta = modules.Meta{
	Name: "Inkyserver", Title: "Picture from a server", Description: "A picture rendered by a web service; {width} and {height} are filled in.", Group: "pictures",
	MinW: 40, MinH: 40,
	Fields: append([]modules.Field{
		{Key: "path", Label: "URL", Help: "e.g. http://192.168.0.10:3000/{width}x{height}.png", Ask: "Enter its address", Kind: modules.KindURL, Required: true},
		{Key: "path_body", Label: "POST body", Help: "Empty sends a GET request", Kind: modules.KindTextList, Advanced: true},
	}, lookFields(false)...),
}
