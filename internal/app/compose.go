package app

import (
	"context"
	"fmt"
	"log/slog"
	"math"
	"strings"
	"time"

	"inkycal/internal/config"
	"inkycal/internal/fetch"
	"inkycal/internal/modules"
	"inkycal/internal/problem"
	"inkycal/internal/render"
	"inkycal/internal/timefmt"
)

const (
	moduleTimeout = 60 * time.Second // to fetch; for all modules together, they run at once
	drawTime      = 15 * time.Second // after that, to draw what the cache has
)

// ModuleStatus is how one module of settings.json fared, in settings order.
type ModuleStatus struct {
	Err   error
	Stale bool // rendered from cached data
}

// Composed is the laid-out page before it is packed for the panel.
type Composed struct {
	Canvas  *render.Canvas // portrait: panel height × width
	Modules []ModuleStatus
	Took    time.Duration // modules only
}

// ComposeOptions is what Compose draws a page from; the device takes it from Options
// (composeOptions), the builder fills it in for a preview.
type ComposeOptions struct {
	Settings       *config.Settings
	PanelW, PanelH int // the panel's pixels, landscape like epd.Display.Size
	Fetch          *fetch.Client
	Loc            *time.Location
	Registry       map[string]modules.Factory
	Battery        func(context.Context) (float64, error) // for the info line; nil shows none
}

// composeOptions returns o as Compose needs it.
func (o *Options) composeOptions() ComposeOptions {
	w, h := o.Display.Size()
	c := ComposeOptions{Settings: o.Settings, PanelW: w, PanelH: h, Fetch: o.Fetch, Loc: o.Loc, Registry: o.Registry}
	if o.PiSugar != nil {
		c.Battery = o.PiSugar.Battery
	}
	return c
}

// Compose runs the modules and lays out the page, including the info line.
func Compose(ctx context.Context, o ComposeOptions, now time.Time) (Composed, error) {
	s := o.Settings
	w, h := o.PanelH, o.PanelW
	infoHeight := 0
	if s.InfoSection {
		infoHeight = int(s.InfoSectionHeight)
	}
	tiles, err := resolveTiles(s, w, h-infoHeight)
	if err != nil {
		return Composed{}, err
	}
	start := time.Now()
	outcomes := runModules(ctx, o, now, tiles)
	page := Composed{Took: time.Since(start), Modules: make([]ModuleStatus, len(tiles))}
	parts := make([]render.Part, 0, max(len(tiles), 1))
	for i, oc := range outcomes {
		page.Modules[i] = ModuleStatus{Err: oc.err, Stale: oc.stale}
		if t := tiles[i]; t.placed {
			parts = append(parts, render.Part{Img: oc.img, X: t.rect.X, Y: t.rect.Y, W: t.rect.W, H: t.rect.H, Inks: t.inks})
		}
	}
	if len(parts) == 0 { // upstream shows a message instead of a blank panel
		hint := "settings.json has no modules"
		if len(tiles) > 0 {
			hint = "settings.json: no tile fits the grid – fix it with the builder"
		}
		c := render.NewCanvas(w-80, 120, render.FontDefault, 22)
		drawHint(c, hint)
		parts = append(parts, render.Part{Img: c, W: w, H: 120})
	}
	look := render.Layout{Border: bool(s.BorderAroundModules), Dividers: bool(s.Dividers), InfoHeight: infoHeight}
	if s.InfoSection {
		look.Info = infoText(now, bool(s.ImageHash), page.Modules, o.battery(ctx))
	}
	page.Canvas = render.Assemble(w, h, parts, look)
	return page, nil
}

// battery is the charge level for the info line in percent, nil when there is none.
func (o ComposeOptions) battery(ctx context.Context) *float64 {
	if o.Battery == nil {
		return nil
	}
	level, err := o.Battery(ctx)
	if err != nil {
		slog.Warn("battery level unavailable", "err", err)
		return nil
	}
	return &level
}

type moduleOutcome struct {
	img   *render.Canvas
	err   error
	stale bool
}

// runModules runs the tiles' modules concurrently; a tile that cannot run shows its hint,
// and so does one that is not done in time: the wake alarm is not set yet.
func runModules(ctx context.Context, o ComposeOptions, now time.Time, tiles []tile) []moduleOutcome {
	late := time.After(moduleTimeout + drawTime)
	ctx, cancel := context.WithTimeout(ctx, moduleTimeout)
	defer cancel()
	type finished struct {
		tile int
		moduleOutcome
	}
	results := make(chan finished, len(tiles)) // has room for one that nobody waits for any more
	for i, t := range tiles {
		go func() { results <- finished{i, t.run(ctx, o, now)} }()
	}
	out := make([]moduleOutcome, len(tiles))
collect:
	for range tiles {
		select {
		case r := <-results:
			out[r.tile] = r.moduleOutcome
		case <-late:
			break collect
		}
	}
	for i, t := range tiles {
		if out[i].img == nil {
			out[i] = t.fail(fmt.Errorf("%s: hangs, given up: %w", t.name, context.DeadlineExceeded))
		}
		// Own colours are applied to the finished image, so modules need not know them.
		if t.inks != nil {
			out[i].img.Recolor(*t.inks)
		}
	}
	return out
}

// run draws the tile with its module.
func (t tile) run(ctx context.Context, o ComposeOptions, now time.Time) (oc moduleOutcome) {
	if !t.placed {
		return moduleOutcome{img: t.canvas(), err: t.err} // no section: nothing to draw, only the error to report
	}
	if t.err != nil {
		return t.fail(t.err)
	}
	factory, ok := o.Registry[t.name]
	if !ok {
		return t.fail(problem.Mark(problem.UnknownModule, fmt.Errorf("unknown module %q", t.name)))
	}
	defer func() {
		if r := recover(); r != nil {
			oc = t.fail(fmt.Errorf("%s panicked: %v", t.name, r))
		}
	}()
	m, err := factory(t.common, t.config)
	if err != nil {
		return t.fail(fmt.Errorf("%s: %w", t.name, err))
	}
	env := &modules.Env{Now: now, Loc: o.Loc, Fetch: o.Fetch, Theme: t.theme}
	img, err := m.Generate(ctx, env)
	if err != nil {
		return t.fail(fmt.Errorf("%s: %w", t.name, err))
	}
	return moduleOutcome{img: img, stale: env.Stale}
}

// fail is the outcome of a tile without a picture: a hint that says why.
func (t tile) fail(err error) moduleOutcome {
	img := t.canvas()
	drawHint(img, errorHint(t.name, err, t.common.Language))
	return moduleOutcome{img: img, err: err}
}

// infoText reproduces Python's info line (timestamp only without image_hash, which would defeat the hash).
func infoText(now time.Time, imageHash bool, mods []ModuleStatus, battery *float64) string {
	var parts []string
	if !imageHash {
		parts = append(parts, timefmt.Format(now, "D MMM @ HH:mm", "en"))
	}
	for i, m := range mods {
		switch {
		case m.Err != nil:
			parts = append(parts, fmt.Sprintf("im %d: X", i+1))
		case m.Stale:
			parts = append(parts, fmt.Sprintf("im %d: cache", i+1))
		}
	}
	if battery != nil {
		level := *battery
		if imageHash {
			level = math.Floor(level/10) * 10 // every 1 % would change the hash and force a refresh
		}
		if level < 20 {
			parts = append(parts, fmt.Sprintf("Low battery! (%.0f%%)", level))
		} else {
			parts = append(parts, fmt.Sprintf("Battery: %.0f%%", level))
		}
	}
	return strings.Join(parts, "  ")
}
