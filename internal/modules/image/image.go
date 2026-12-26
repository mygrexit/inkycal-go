// Package image holds the three picture modules: Inkyimage (one image from a file or
// URL), Slideshow (a local folder, one image per slot) and Inkyserver (an image
// rendered by an Inkycal server for the module's size). All three share the
// internal/picture pipeline and the same placement: the picture is scaled to fit
// the module and centred, without frame, title or ornament.
package image

import (
	"context"
	"encoding/json"
	goimage "image"
	"strconv"
	"strings"

	"inkycal/internal/config"
	"inkycal/internal/modules"
	"inkycal/internal/picture"
	"inkycal/internal/render"
)

// look is how an image is turned into ink and placed; shared by all three modules.
type look struct {
	palette     picture.Palette
	dither      bool
	autoflip    bool
	orientation string // "horizontal", "vertical" or "" (= the module's own shape)
	maxW, maxH  int    // percent of the module, 1–100
}

// rawLook holds the upstream keys behind look. Python reads palette, autoflip,
// orientation, max_width_percent, max_height_percent and dither.
type rawLook struct {
	Palette     string          `json:"palette"`
	Autoflip    config.FlexBool `json:"autoflip"`
	Orientation *string         `json:"orientation"`
	MaxW        json.RawMessage `json:"max_width_percent"`
	MaxH        json.RawMessage `json:"max_height_percent"`
	Dither      json.RawMessage `json:"dither"`
}

func (r rawLook) parse(ditherDefault bool) (look, error) {
	l := look{autoflip: bool(r.Autoflip)}
	var err error
	if l.palette, err = picture.ParsePalette(r.Palette); err != nil {
		return l, modules.Bad("%w", err)
	}
	if r.Orientation != nil {
		switch o := strings.ToLower(strings.TrimSpace(*r.Orientation)); o {
		case "", "horizontal", "vertical":
			l.orientation = o
		default:
			return l, modules.Bad("orientation %q: want horizontal or vertical", *r.Orientation)
		}
	}
	if l.maxW, err = parsePercent(r.MaxW, "max_width_percent"); err != nil {
		return l, err
	}
	if l.maxH, err = parsePercent(r.MaxH, "max_height_percent"); err != nil {
		return l, err
	}
	l.dither = ditherDefault
	// null and "" keep the default, like Python's `"dither" in config and config["dither"] == False`.
	if s := unquote(r.Dither); s != "" && s != "null" {
		var d config.FlexBool
		if err := json.Unmarshal(r.Dither, &d); err != nil {
			return l, modules.Bad("dither: %w", err)
		}
		l.dither = bool(d)
	}
	return l, nil
}

// unquote is a JSON scalar as text, "" when the key is not set.
func unquote(raw json.RawMessage) string { return strings.Trim(string(raw), `"`) }

// parsePercent mirrors Python's int(float(value)) with a 1–100 range; missing means 100.
func parsePercent(raw json.RawMessage, field string) (int, error) {
	s := strings.TrimSpace(unquote(raw))
	if s == "" || s == "null" {
		return 100, nil
	}
	f, err := strconv.ParseFloat(s, 64)
	if err != nil {
		return 0, modules.Bad("%s must be a number between 1 and 100", field)
	}
	if n := int(f); n >= 1 && n <= 100 {
		return n, nil
	}
	return 0, modules.Bad("%s must be between 1 and 100", field)
}

// place maps img onto a w×h canvas: flatten, optionally turn, fit inside the
// allowed share of the module and centre it. Only the palette decides whether
// red ink appears, so a bw module never gets colour.
func (l look) place(img goimage.Image, w, h int, fontSize int) *render.Canvas {
	c := render.NewCanvas(w, h, render.FontDefault, fontSize) // pictures carry no text: no theme needed
	flip := false
	if l.autoflip {
		o := l.orientation
		if o == "" {
			o = "vertical"
			if w >= h {
				o = "horizontal"
			}
		}
		flip = picture.NeedsFlip(img.Bounds().Dx(), img.Bounds().Dy(), o)
	}
	// Scale first: rotating and flattening a camera-sized photo would cost
	// seconds and ~100 MB on a Pi Zero; at module size it is nothing.
	bw, bh := box(w, h, l.maxW, l.maxH)
	var fit *goimage.RGBA
	if flip {
		fit = picture.Rotate90(picture.Fit(img, bh, bw))
	} else {
		fit = picture.Fit(img, bw, bh)
	}
	fit = picture.Flatten(fit)
	fw, fh := fit.Bounds().Dx(), fit.Bounds().Dy()
	picture.Draw(c, fit, (w-fw)/2, (h-fh)/2, l.palette, l.dither)
	return c
}

// box is the largest area the picture may use (Python: int(size * percent / 100), at least 1).
func box(w, h, pw, ph int) (int, int) {
	return max(1, w*pw/100), max(1, h*ph/100)
}

// Image is upstream's Inkyimage: one picture from a local path or an http(s) URL.
type Image struct {
	common config.Common
	path   string
	look   look
}

type imageConfig struct {
	Path string `json:"path"`
	rawLook
}

// ImageDef is the module registered as "Inkyimage".
var ImageDef = modules.Define(ImageMeta, func(c config.Common, cfg imageConfig) (modules.Module, error) {
	if cfg.Path = strings.TrimSpace(cfg.Path); cfg.Path == "" {
		return nil, modules.Missing("path")
	}
	l, err := cfg.parse(true)
	if err != nil {
		return nil, err
	}
	return &Image{common: c, path: cfg.Path, look: l}, nil
})

func (m *Image) Generate(ctx context.Context, env *modules.Env) (*render.Canvas, error) {
	img, stale, err := picture.Load(ctx, env.Fetch, m.path)
	if err != nil {
		return nil, err
	}
	env.Stale = env.Stale || stale
	w, h := m.common.InnerSize()
	return m.look.place(img, w, h, int(m.common.FontSize)), nil
}
