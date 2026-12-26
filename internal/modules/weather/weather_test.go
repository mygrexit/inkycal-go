package weather

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"testing"
	"time"

	"inkycal/internal/fetch/fetchtest"
	"inkycal/internal/forecast"
	"inkycal/internal/forecast/forecasttest"
	"inkycal/internal/modules"
	"inkycal/internal/modules/modulestest"
	"inkycal/internal/render"
	"inkycal/internal/testkit"
)

func TestNewValidation(t *testing.T) {
	common := modulestest.Common(t, `{"size":[984,290],"padding_x":40,"padding_y":20,"fontsize":14,"language":"en"}`)
	if _, err := Def.New(common, json.RawMessage(`{"location":"Berlin,DE"}`)); err == nil {
		t.Error("missing api_key accepted")
	}
	if _, err := Def.New(common, json.RawMessage(`{"api_key":"k"}`)); err == nil {
		t.Error("missing location accepted")
	}
	tiny := modulestest.Common(t, `{"size":[60,30],"padding_x":0,"padding_y":0,"fontsize":14}`)
	if _, err := Def.New(tiny, json.RawMessage(`{"api_key":"k","location":"Berlin"}`)); err == nil {
		t.Error("60x30 accepted, too small for the today band")
	}

	m, err := Def.New(common, json.RawMessage(`{"api_key":"k","location":4893171,"units":"imperial","use_beaufort":"True","hour_format":"12","forecast_interval":"daily","round_windspeed":true}`))
	if err != nil {
		t.Fatal(err)
	}
	mod := m.(*Module)
	want := settings{Units: forecast.Units{Fahrenheit: true, Hour12: true}, Lang: "en"}
	if mod.set != want {
		t.Errorf("settings = %+v, want %+v", mod.set, want)
	}
}

func TestGenerate(t *testing.T) {
	loc := testkit.Berlin(t)
	now := time.Date(2026, 10, 13, 6, 5, 0, 0, loc)
	list := fmt.Sprintf(`{"list":[{"dt":%d,"main":{"temp":3.0},"weather":[{"icon":"03d"}],"wind":{"speed":2}},{"dt":%d,"main":{"temp":4.3},"weather":[{"icon":"10d"}],"wind":{"speed":12}}]}`,
		now.Add(3*time.Hour).Unix(), now.Add(6*time.Hour).Unix())
	fc := forecasttest.OWM(t, forecasttest.OWMCurrent("04d", "7.9", now.Add(2*time.Hour), now.Add(12*time.Hour)), list)

	common := modulestest.Common(t, `{"size":[984,290],"padding_x":40,"padding_y":20,"fontsize":20,"language":"de"}`)
	m, err := Def.New(common, json.RawMessage(`{"api_key":"k","location":4893171,"units":"metric","hour_format":24}`))
	if err != nil {
		t.Fatal(err)
	}
	env := &modules.Env{Now: now, Loc: loc, Fetch: fc}

	c, err := m.Generate(context.Background(), env)
	if err != nil {
		t.Fatal(err)
	}
	if c.W != 904 || c.H != 250 {
		t.Fatalf("canvas = %dx%d, want 904x250", c.W, c.H)
	}
	if _, colour := modulestest.InkIn(c, 0, 0, 280, 125); !colour {
		t.Error("date numeral not drawn in colour")
	}
	if black, _ := modulestest.InkIn(c, 300, 0, 424, 124); !black {
		t.Error("day icon missing")
	}
	// 12 m/s later today is strong wind: the gauge turns red.
	if _, colour := modulestest.InkIn(c, 734, 0, c.W, 45); !colour {
		t.Error("strong-wind gauge not red")
	}
	if env.Stale {
		t.Error("Stale set although nothing came from cache")
	}
}

// Narrow or short bands scale the whole layout instead of overlapping or being rejected.
func TestDrawDayFitsOtherShapes(t *testing.T) {
	loc := testkit.Berlin(t)
	now := time.Date(2026, 10, 13, 6, 5, 0, 0, loc)
	v := buildDay(settings{Lang: "de"}, forecast.Current{Icon: "04d", Temp: 8, Sunrise: now, Sunset: now}, nil, now)

	narrow := render.NewCanvas(400, 200, render.FontDefault, 14) // width-limited: 400*250/904 ≈ 110 px tall
	drawDay(narrow, v, "de")
	if b, c := modulestest.InkIn(narrow, 0, 0, 400, 40); b || c {
		t.Error("narrow band not centred vertically (ink in the top 40 px)")
	}
	if b, c := modulestest.InkIn(narrow, 0, 160, 400, 200); b || c {
		t.Error("narrow band not centred vertically (ink in the bottom 40 px)")
	}

	common := modulestest.Common(t, `{"size":[480,110],"padding_x":10,"padding_y":10,"fontsize":14,"language":"de"}`)
	if _, err := Def.New(common, json.RawMessage(`{"api_key":"k","location":"Berlin"}`)); err != nil {
		t.Errorf("7.5\" sized band rejected: %v", err)
	}
}

// "10:02 pm" is the widest sun time; the "pm" must not run off the tile in any font.
func TestSunTimesWith12HourClockFit(t *testing.T) {
	now := time.Date(2026, 6, 21, 8, 0, 0, 0, testkit.Berlin(t))
	cur := forecast.Current{Icon: "01d", Temp: 20, Sunrise: now.Add(-3 * time.Hour), Sunset: now.Add(14*time.Hour + 2*time.Minute)}
	v := buildDay(settings{Units: forecast.Units{Hour12: true}, Lang: "en"}, cur, nil, now)
	for _, font := range []string{"sans", "serif", "mono"} {
		c := render.NewThemedCanvas(904, 250, render.FontDefault, 14, &render.Theme{Fonts: render.Pair(font)})
		drawDay(c, v, "en")
		if cut, _ := modulestest.InkIn(c, c.W-1, 0, c.W, 125); cut {
			t.Errorf("%s: %q is cut off at the right edge", font, v.Sunset)
		}
	}
}

// Without an API key a new tile gets Open-Meteo and draws its band.
func TestGenerateWithOpenMeteo(t *testing.T) {
	loc := testkit.Berlin(t)
	now := time.Date(2026, 10, 13, 6, 5, 0, 0, loc)
	body := forecasttest.OpenMeteo(now.Truncate(time.Hour), 12)
	fc := fetchtest.Client(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/v1/forecast" {
			t.Errorf("path %s", r.URL.Path)
		}
		io.WriteString(w, body)
	}))
	common := modulestest.Common(t, `{"size":[984,290],"padding_x":40,"padding_y":20,"fontsize":20,"language":"de"}`)
	m, err := Def.New(common, json.RawMessage(`{"latitude":52.52,"longitude":13.41,"location":"Berlin"}`))
	if err != nil {
		t.Fatal(err)
	}
	c, err := m.Generate(context.Background(), &modules.Env{Now: now, Loc: loc, Fetch: fc})
	if err != nil {
		t.Fatal(err)
	}
	if _, colour := modulestest.InkIn(c, 0, 0, 280, 125); !colour {
		t.Error("date numeral missing")
	}
}
