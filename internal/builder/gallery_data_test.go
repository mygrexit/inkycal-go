package builder

import (
	"encoding/json"
	"fmt"
	"image"
	"image/png"
	"net/http"
	"strconv"
	"strings"
	"time"

	"inkycal/internal/testkit"
)

// gallerySample is how a module shows itself in the gallery: the size and the look of its
// tile, and what a user fills in to get the data. {width} and {height} in a text are the
// tile's inner size.
type gallerySample struct {
	w, h int
	look tileLook
	data map[string]any
}

// Everything here is invented: the family, its town and its prices.
var gallerySamples = map[string]gallerySample{
	"Agenda":        {360, 248, tileLook{16, 12, 15}, map[string]any{"ical_urls": "https://calendar.example/family.ics"}},
	"Calendar":      {448, 320, tileLook{16, 12, 15}, map[string]any{"ical_urls": "https://calendar.example/family.ics"}},
	"Feeds":         {360, 240, tileLook{16, 12, 15}, map[string]any{"feed_urls": "https://news.example/town.xml", "shuffle_feeds": false}},
	"Fullweather":   {480, 320, tileLook{8, 8, 14}, map[string]any{"location": "Hillside", "latitude": 50.5, "longitude": 9.5}},
	"Greek":         {360, 240, tileLook{16, 12, 14}, nil},
	"Inkyimage":     {360, 240, tileLook{0, 0, 14}, map[string]any{"path": "https://pictures.example/mountains.png?w={width}&h={height}"}},
	"Inkyserver":    {360, 240, tileLook{0, 0, 14}, map[string]any{"path": "https://pictures.example/cat.png?w={width}&h={height}"}},
	"Jokes":         {360, 240, tileLook{16, 12, 20}, nil},
	"Slideshow":     {360, 240, tileLook{0, 0, 14}, map[string]any{"path": "{slides}"}},
	"Stocks":        {432, 272, tileLook{16, 12, 17}, map[string]any{"tickers": "AAPL, MSFT, TSLA, SAP.DE, ^GDAXI, ^GSPC, GC=F, BTC-EUR"}},
	"TextToDisplay": {360, 240, tileLook{16, 12, 18}, map[string]any{"text": "# Shopping\n- Milk and eggs\n- Bread and butter\n- Apples\n- Coffee\n\n# Do not forget\nThe library books are due on Friday!"}},
	"Todoist":       {360, 240, tileLook{16, 12, 17}, map[string]any{"api_key": "sample"}},
	"Weather":       {480, 176, tileLook{8, 8, 14}, map[string]any{"location": "Hillside", "latitude": 50.5, "longitude": 9.5}},
	"Xkcd":          {360, 240, tileLook{16, 12, 14}, nil},
}

// galleryServer answers for all the services the modules ask.
func galleryServer(now time.Time) http.Handler {
	mux := http.NewServeMux()
	for path, body := range map[string]string{
		"/v1/forecast":     galleryForecast(now),
		"/family.ics":      galleryICS(),
		"/api/v1/projects": `{"results":[{"id":"home","name":"Home"}],"next_cursor":null}`,
		"/api/v1/tasks":    galleryTasks,
		"/town.xml":        galleryNews,
		"/{$}":             `{"joke":"Why is the calendar so popular? It has a lot of dates."}`,
		"/v1/search":       `{"results":[{"name":"Hillside","latitude":50.5,"longitude":9.5,"country":"Germany","country_code":"DE","admin1":"Hesse"}]}`,
		"/info.0.json":     `{"num":9999,"title":"E-paper","img":"https://imgs.xkcd.com/comics/e-paper.png"}`,
	} {
		mux.HandleFunc(path, testkit.Answer(body))
	}
	mux.HandleFunc("/v8/finance/chart/{ticker}", func(w http.ResponseWriter, r *http.Request) {
		testkit.Reply(w, galleryQuote(r.PathValue("ticker")))
	})
	for path, paint := range map[string]func(w, h int) image.Image{
		"/mountains.png":      mountains,
		"/cat.png":            windowCat,
		"/comics/e-paper.png": func(int, int) image.Image { return stickFigures() },
	} {
		mux.HandleFunc(path, func(w http.ResponseWriter, r *http.Request) {
			width, _ := strconv.Atoi(r.FormValue("w"))
			height, _ := strconv.Atoi(r.FormValue("h"))
			if err := png.Encode(w, paint(width, height)); err != nil {
				panic(http.ErrAbortHandler)
			}
		})
	}
	return mux
}

// galleryForecast is an Open-Meteo answer from now's midnight: a sunny morning, clouds at
// noon and a rainy evening, then four days that get better.
func galleryForecast(now time.Time) string {
	slots := []struct { // every three hours, for the hours up to it
		code       int     // WMO weather code
		temp, rain float64 // °C, mm
	}{
		{0, 12, 0}, {0, 11, 0}, {0, 11, 0}, {1, 16, 0}, {1, 20, 0}, {2, 21, 0}, {61, 17, 1.8}, {61, 14, 3.4},
		{61, 12, 1.2}, {3, 11, 0}, {3, 11, 0}, {2, 14, 0}, {2, 17, 0}, {2, 18, 0}, {1, 16, 0}, {0, 13, 0},
		{0, 11, 0}, {0, 10, 0}, {0, 11, 0}, {0, 16, 0}, {0, 21, 0}, {0, 23, 0}, {0, 21, 0}, {0, 17, 0},
		{0, 14, 0}, {0, 12, 0}, {0, 13, 0}, {1, 19, 0}, {1, 24, 0}, {1, 25, 0}, {1, 23, 0}, {0, 18, 0},
		{0, 15, 0}, {1, 13, 0}, {2, 14, 0}, {2, 18, 0}, {2, 21, 0}, {80, 20, 0.6}, {2, 18, 0}, {2, 15, 0},
	}
	midnight := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, now.Location())
	var hourly struct {
		Time   []int64   `json:"time"`
		Temp   []float64 `json:"temperature_2m"`
		Code   []int     `json:"weather_code"`
		Precip []float64 `json:"precipitation"`
		Wind   []float64 `json:"wind_speed_10m"`
		Gust   []float64 `json:"wind_gusts_10m"`
		IsDay  []int     `json:"is_day"`
	}
	for h := range 3*len(slots) - 2 {
		s, at, day := slots[(h+2)/3], midnight.Add(time.Duration(h)*time.Hour), 0
		if h%24 >= 5 && h%24 < 21 {
			day = 1
		}
		hourly.Time, hourly.IsDay = append(hourly.Time, at.Unix()), append(hourly.IsDay, day)
		hourly.Code, hourly.Temp, hourly.Precip = append(hourly.Code, s.code), append(hourly.Temp, s.temp), append(hourly.Precip, s.rain/3)
		hourly.Wind, hourly.Gust = append(hourly.Wind, 3), append(hourly.Gust, 7)
	}
	return galleryJSON(map[string]any{
		"current": map[string]any{"temperature_2m": 12.4, "relative_humidity_2m": 64, "apparent_temperature": 11.2, "is_day": 1,
			"weather_code": 0, "wind_speed_10m": 2.8, "wind_gusts_10m": 5.1, "uv_index": 4.2},
		"hourly": hourly,
		"daily": map[string]any{
			"sunrise": []int64{midnight.Add(5*time.Hour + 12*time.Minute).Unix()},
			"sunset":  []int64{midnight.Add(20*time.Hour + 56*time.Minute).Unix()},
		},
	})
}

// galleryICS is the family's calendar around Thursday, 14 May 2026. The past days only
// get their dot in the month.
func galleryICS() string {
	var b strings.Builder
	b.WriteString("BEGIN:VCALENDAR\r\nVERSION:2.0\r\nPRODID:-//inkycal//gallery//EN\r\n")
	for i, e := range []struct{ start, end, title string }{
		{"20260505T190000", "20260505T203000", "Choir"},
		{"20260509T100000", "20260509T120000", "Flea market"},
		{"20260514T160000", "20260514T170000", "Swimming lesson"},
		{"20260514T190000", "20260514T210000", "Dinner with the neighbours"},
		{"20260515T081500", "20260515T130000", "School trip to the zoo"},
		{"20260516", "20260517", "Grandma's birthday"},
		{"20260516T150000", "20260516T170000", "Coffee and cake"},
		{"20260517T110000", "20260517T140000", "Bike ride"},
		{"20260518T170000", "20260518T183000", "Football practice"},
		{"20260520T093000", "20260520T100000", "Dentist"},
		{"20260521T193000", "20260521T210000", "Parents' evening"},
		{"20260523", "20260526", "Camping at the lake"},
		{"20260528T180000", "20260528T193000", "School concert"},
		{"20260531T103000", "20260531T130000", "Brunch with friends"},
	} {
		kind := ";TZID=Europe/Berlin"
		if !strings.Contains(e.start, "T") {
			kind = ";VALUE=DATE"
		}
		fmt.Fprintf(&b, "BEGIN:VEVENT\r\nUID:%d@gallery\r\nDTSTAMP:20260501T000000Z\r\nDTSTART%s:%s\r\nDTEND%s:%s\r\nSUMMARY:%s\r\nEND:VEVENT\r\n",
			i, kind, e.start, kind, e.end, e.title)
	}
	b.WriteString("END:VCALENDAR\r\n")
	return b.String()
}

const galleryTasks = `{"results":[
	{"content":"Buy milk","project_id":"home","priority":4,"due":{"date":"2026-05-14"}},
	{"content":"Water the plants","project_id":"home","priority":1,"due":{"date":"2026-05-14"}},
	{"content":"Wrap the birthday present","project_id":"home","priority":3,"due":{"date":"2026-05-15"}},
	{"content":"Return the library books","project_id":"home","priority":1,"due":{"date":"2026-05-16"}},
	{"content":"Book the campsite","project_id":"home","priority":1,"due":{"date":"2026-05-19"}},
	{"content":"Call the plumber","project_id":"home","priority":1,"due":{"date":"2026-05-20"}},
	{"content":"Fix the bicycle","project_id":"home","priority":1},
	{"content":"Sort the holiday photos","project_id":"home","priority":1}
],"next_cursor":null}`

const galleryNews = `<?xml version="1.0"?><rss version="2.0"><channel><title>The Hillside Post</title>
<item><title>Owls move into the clock tower</title><description>The town stops the bells at night until the chicks can fly.</description></item>
<item><title>Night train to the coast is back</title><description>From June it leaves every Friday at ten and arrives in time for breakfast.</description></item>
<item><title>Library opens a reading garden</title><description>Volunteers planted two hundred shrubs and built the benches from old shelves.</description></item>
</channel></rss>`

// galleryQuote is Yahoo's answer for a ticker: some closes of the last month.
func galleryQuote(ticker string) string {
	q := map[string]struct {
		name, kind, currency string
		digits               int
		change               float64 // today, in percent
		closes               []float64
	}{
		"AAPL":    {"Apple", "EQUITY", "USD", 2, 1.24, []float64{241, 239, 243, 246, 244, 249, 252, 250, 255, 258, 256, 261, 264.18}},
		"MSFT":    {"Microsoft", "EQUITY", "USD", 2, 0.37, []float64{502, 508, 505, 498, 495, 501, 509, 514, 511, 516, 521, 519, 522.4}},
		"^GDAXI":  {"DAX", "INDEX", "EUR", 2, -0.68, []float64{23950, 24110, 24380, 24290, 24460, 24610, 24580, 24720, 24690, 24530, 24610, 24480, 24312.55}},
		"TSLA":    {"Tesla", "EQUITY", "USD", 2, -1.46, []float64{318, 326, 339, 331, 345, 352, 338, 329, 334, 341, 328, 322, 317.3}},
		"SAP.DE":  {"SAP", "EQUITY", "EUR", 2, 0.85, []float64{238, 235, 231, 236, 242, 240, 246, 251, 248, 253, 257, 254, 256.15}},
		"^GSPC":   {"S&P 500", "INDEX", "USD", 2, 0.42, []float64{6420, 6455, 6410, 6380, 6435, 6490, 6520, 6505, 6560, 6590, 6570, 6615, 6642.8}},
		"GC=F":    {"Gold", "FUTURE", "USD", 2, 0.31, []float64{3310, 3342, 3325, 3368, 3390, 3377, 3405, 3421, 3398, 3432, 3440, 3428, 3438.6}},
		"BTC-EUR": {"Bitcoin", "CRYPTOCURRENCY", "EUR", 0, -2.05, []float64{88200, 90100, 92700, 91400, 94800, 96500, 95100, 93800, 95900, 97200, 96100, 94400, 92465}},
	}[ticker]
	return galleryJSON(map[string]any{"chart": map[string]any{"result": []any{map[string]any{
		"meta":       map[string]any{"shortName": q.name, "instrumentType": q.kind, "currency": q.currency, "priceHint": q.digits, "regularMarketChangePercent": q.change},
		"indicators": map[string]any{"quote": []any{map[string]any{"close": q.closes}}},
	}}}})
}

func galleryJSON(v any) string {
	body, err := json.Marshal(v)
	if err != nil {
		panic(err)
	}
	return string(body)
}
