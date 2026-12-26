# Modules

What each module shows, every setting it has, and an example you can copy.

In the [builder](builder.md) you fill all of this in with a form. This page is for looking things up, and for editing
[settings.json](settings.md) by hand.

Every example is one tile. Put it into the list `modules` of your settings.json, and change the `cell` so that it fits
your page. Place, margins, text size, language and look work the same for all modules; they are explained in
[Tiles](settings.md#tiles).

## Weather & time

Both weather modules ask **Open-Meteo**, which is free and needs no account. It wants to know where you are as
`latitude` and `longitude`. The builder writes them when you pick your town. By hand, look up the coordinates on a map,
for example with a right click on [OpenStreetMap](https://www.openstreetmap.org/).

**OpenWeatherMap** is what upstream Inkycal uses. It needs an account and its key. A settings.json from there has an
`api_key` and stays with OpenWeatherMap.

<!-- generated: Weather -->
### Weather

<img src="../internal/builder/ui/tiles/Weather.png" width="480" alt="Weather">

Today: date, conditions, high/low, wind, sun times and a timeline.

Name in settings.json: `Weather`. Smallest size inside the margins: 300 × 60 px.

| Setting | What it is | Values | Default |
|---|---|---|---|
| `location` | Place | a place name | **required** for `"openweathermap"`, or coordinates |
| `api_key` | OpenWeatherMap API key | your key | **required** for `"openweathermap"` |
| `units` | Units | `"metric"`: °C, m/s<br>`"imperial"`: °F, mph | `"metric"` |
| `hour_format` | Clock | `24`: 24 hours<br>`12`: 12 hours | `24` |

Under **More options** in the builder:

| Setting | What it is | Values | Default |
|---|---|---|---|
| `provider` | Weather service | `"open-meteo"`: Open-Meteo (free, no account)<br>`"openweathermap"`: OpenWeatherMap (needs an API key) | `"openweathermap"` if there is an `api_key`, else `"open-meteo"` |
| `latitude` | Latitude | a number | **required** for `"open-meteo"` |
| `longitude` | Longitude | a number | **required** for `"open-meteo"` |

Upstream's `forecast_interval`, `round_temperature`, `round_windspeed`, `use_beaufort` may stay in the file; they do nothing here.

<!-- end -->

```json
{"name": "Weather", "config": {
  "cell": [0, 0, 12, 4], "language": "en",
  "location": "Berlin,DE", "latitude": 52.52, "longitude": 13.405
}}
```

With OpenWeatherMap the name of the town is enough:

```json
{"name": "Weather", "config": {
  "cell": [0, 0, 12, 4], "language": "en",
  "provider": "openweathermap", "api_key": "your key", "location": "Berlin,DE"
}}
```

<!-- generated: Fullweather -->
### Weather (full)

<img src="../internal/builder/ui/tiles/Fullweather.png" width="480" alt="Weather (full)">

Current conditions, a temperature and rain chart and a 5-day forecast.

Name in settings.json: `Fullweather`. Smallest size inside the margins: 400 × 80 px.

| Setting | What it is | Values | Default |
|---|---|---|---|
| `location` | Place | a place name | – |
| `api_key` | OpenWeatherMap API key | your key | **required** for `"openweathermap"` |
| `temp_unit` | Temperature | `"celsius"`: °C<br>`"fahrenheit"`: °F | `"celsius"` |
| `wind_unit` | Wind | `"meters_sec"`: Metres per second<br>`"km_hour"`: Kilometres per hour<br>`"miles_hour"`: Miles per hour<br>`"knots"`: Knots<br>`"beaufort"`: Beaufort | `"meters_sec"` |
| `hour_format` | Clock | `24`: 24 hours<br>`12`: 12 hours | `24` |

Under **More options** in the builder:

| Setting | What it is | Values | Default |
|---|---|---|---|
| `provider` | Weather service | `"open-meteo"`: Open-Meteo (free, no account)<br>`"openweathermap"`: OpenWeatherMap (needs an API key) | `"openweathermap"` if there is an `api_key`, else `"open-meteo"` |
| `latitude` | Latitude | a number | **required** |
| `longitude` | Longitude | a number | **required** |
| `api_version` | OpenWeatherMap version. 3.0 adds the UV index and needs a One Call subscription | `"2.5"`, `"3.0"` | `"2.5"` for `"openweathermap"` |
| `wind_gusts` | Show gusts | `true`, `false` | `true` |
| `min_max_annotations` | Label highs and lows | `true`, `false` | `false` |
| `locale` | Locale, e.g. de_DE.UTF-8, wins over the language | a text | – |

Upstream's `chart_title`, `font`, `icon_outline`, `keep_history`, `orientation`, `weekly_title` may stay in the file; they do nothing here.

<!-- end -->

```json
{"name": "Fullweather", "config": {
  "cell": [0, 0, 12, 7], "language": "en",
  "location": "Berlin,DE", "latitude": 52.52, "longitude": 13.405, "wind_unit": "km_hour"
}}
```

The UV index comes with Open-Meteo by itself. With OpenWeatherMap you need `"api_version": "3.0"` for it.

## Calendar & tasks

A calendar is read from its secret address, which ends in `.ics`. The builder says
[where to find it](builder.md#fill-the-tiles) for Google, Apple, Outlook, Nextcloud and waste collection dates, and
tells you at once whether it works. Addresses that begin with `webcal://` work too.

If one of several calendars cannot be loaded, the events of the others are shown.

<!-- generated: Agenda -->
### Agenda

<img src="../internal/builder/ui/tiles/Agenda.png" width="360" alt="Agenda">

The coming days as a list of events under date headers.

Name in settings.json: `Agenda`. Smallest size inside the margins: 100 × 40 px.

| Setting | What it is | Values | Default |
|---|---|---|---|
| `ical_urls` | Calendar addresses | a list of addresses | – |
| `date_format` | Date | a [format](#dates-and-times) | `"ddd D MMM"` |
| `time_format` | Time | a [format](#dates-and-times) | `"HH:mm"` |
| `columns` | Columns | `1`, `2` | `1` |

Under **More options** in the builder:

| Setting | What it is | Values | Default |
|---|---|---|---|
| `ical_files` | Calendar files. Full paths of .ics files on the Pi | a list of texts | – |

<!-- end -->

```json
{"name": "Agenda", "config": {
  "cell": [0, 0, 6, 8], "language": "en",
  "ical_urls": ["https://example.com/family.ics", "https://example.com/bins.ics"]
}}
```

<!-- generated: Calendar -->
### Calendar

<img src="../internal/builder/ui/tiles/Calendar.png" width="448" alt="Calendar">

Month grid with event dots and the coming events grouped by day.

Name in settings.json: `Calendar`. Smallest size inside the margins: 150 × 100 px.

| Setting | What it is | Values | Default |
|---|---|---|---|
| `ical_urls` | Calendar addresses | a list of addresses | – |
| `show_events` | List the coming events | `true`, `false` | `true` |
| `date_format` | Date | a [format](#dates-and-times) | `"D MMM"` |
| `time_format` | Time | a [format](#dates-and-times) | `"HH:mm"` |

Under **More options** in the builder:

| Setting | What it is | Values | Default |
|---|---|---|---|
| `ical_files` | Calendar files. Full paths of .ics files on the Pi | a list of texts | – |
| `calendar_labels` | Calendar labels. One short name per calendar, first the addresses, then the files. Shown in red after the title | a list of texts | – |
| `dedupe_events` | Merge identical events | `true`, `false` | `false` |
| `week_starts_on` | Week starts on | `"Monday"`, `"Sunday"` | `"Monday"` |
| `weekday_prefix` | Weekday before the date | `true`, `false` | `false` |

<!-- end -->

```json
{"name": "Calendar", "config": {
  "cell": [0, 0, 12, 10], "language": "en",
  "ical_urls": ["https://example.com/mum.ics", "https://example.com/dad.ics"],
  "calendar_labels": ["Mum", "Dad"], "dedupe_events": true
}}
```

- The list goes four weeks ahead. In a flat tile it takes the place of the month.
- `calendar_labels` has one name per calendar in the same order: first the addresses, then the files.
- `dedupe_events` shows an event once if two calendars have it with the same title and the same time. With labels it
  then says "both".

<!-- generated: Todoist -->
### Todoist

<img src="../internal/builder/ui/tiles/Todoist.png" width="360" alt="Todoist">

Open tasks as a two-column checklist, most urgent first.

Name in settings.json: `Todoist`. Smallest size inside the margins: 120 × 48 px.

| Setting | What it is | Values | Default |
|---|---|---|---|
| `api_key` | Todoist API token | your key | **required** |
| `project_filter` | Only these projects. Empty shows all projects | a list of texts | – |

Under **More options** in the builder:

| Setting | What it is | Values | Default |
|---|---|---|---|
| `show_priority` | Mark priority 1 in red | `true`, `false` | `true` |

<!-- end -->

```json
{"name": "Todoist", "config": {
  "cell": [0, 0, 6, 8], "language": "en",
  "api_key": "your token", "project_filter": ["Home", "Garden"]
}}
```

You find the token in Todoist under *Settings → Integrations → Developer*. Write the projects exactly as they are
called there.

## News, notes & fun

<!-- generated: Feeds -->
### News feeds

<img src="../internal/builder/ui/tiles/Feeds.png" width="360" alt="News feeds">

Headlines and summaries from RSS or Atom feeds.

Name in settings.json: `Feeds`. Smallest size inside the margins: 120 × 40 px.

| Setting | What it is | Values | Default |
|---|---|---|---|
| `feed_urls` | Feed addresses. News pages often link them as RSS | a list of addresses | **required** |
| `shuffle_feeds` | Shuffle | `true`, `false` | `true` |

<!-- end -->

```json
{"name": "Feeds", "config": {
  "cell": [0, 0, 6, 8],
  "feed_urls": ["https://www.tagesschau.de/index~rss2.xml", "https://feeds.bbci.co.uk/news/rss.xml"]
}}
```

Entries that are only a headline without any text are left out.

<!-- generated: Greek -->
### Greek word of the day

<img src="../internal/builder/ui/tiles/Greek.png" width="360" alt="Greek word of the day">

A Greek word for kids with transliteration, translation and a pictogram.

Name in settings.json: `Greek`. Smallest size inside the margins: 300 × 60 px.

It has no settings of its own.

<!-- end -->

```json
{"name": "Greek", "config": {"cell": [0, 0, 12, 4], "language": "en"}}
```

The word is translated into German with `"language": "de"`, otherwise into English. It needs no internet.

<!-- generated: Jokes -->
### Jokes

<img src="../internal/builder/ui/tiles/Jokes.png" width="360" alt="Jokes">

A dad joke from icanhazdadjoke.com.

Name in settings.json: `Jokes`. Smallest size inside the margins: 100 × 30 px.

It has no settings of its own.

<!-- end -->

```json
{"name": "Jokes", "config": {"cell": [0, 0, 6, 4], "fontsize": 18}}
```

There is a new joke with every update. All of them are in English.

<!-- generated: Stocks -->
### Stocks

<img src="../internal/builder/ui/tiles/Stocks.png" width="432" alt="Stocks">

Prices, day change and a one-month sparkline from Yahoo Finance.

Name in settings.json: `Stocks`. Smallest size inside the margins: 150 × 20 px.

| Setting | What it is | Values | Default |
|---|---|---|---|
| `tickers` | Tickers, e.g. AAPL, ^GSPC, BTC-EUR | a list of texts | **required** |

<!-- end -->

```json
{"name": "Stocks", "config": {"cell": [0, 0, 6, 4], "tickers": ["AAPL", "^GSPC", "BTC-EUR"]}}
```

A ticker is the short name of a share, an index or a currency on [Yahoo Finance](https://finance.yahoo.com/). Yahoo
does not promise that programs may ask for prices, so this module can stop working one day.

<!-- generated: TextToDisplay -->
### Text & notes

<img src="../internal/builder/ui/tiles/TextToDisplay.png" width="360" alt="Text & notes">

Your own text, a web address or a file — or one line per day.

Name in settings.json: `TextToDisplay`. Smallest size inside the margins: 100 × 40 px.

| Setting | What it is | Values | Default |
|---|---|---|---|
| `source` | Where does the text come from? | `"text"`: I write it here<br>`"url"`: A web address<br>`"file"`: A file on the Pi | `"text"` if there is a `text`, else the `filepath` |
| `text` | Your text. # for a heading, - for a list | a text | **required** for `"text"` |
| `filepath` | Address or file | a text | **required** for `"url"`, `"file"` |
| `one_per_day` | Show one line per day (quote of the day) | `true`, `false` | `false` |

<!-- end -->

```json
{"name": "TextToDisplay", "config": {
  "cell": [0, 0, 12, 3], "fontsize": 18,
  "text": "# Do not forget\n- Water the plants\n- Bins out on Friday"
}}
```

In the file, `\n` begins a new line. A quote of the day is a text with one quote per line. It can also come from a file
or from the web:

```json
{"name": "TextToDisplay", "config": {
  "cell": [0, 0, 12, 3],
  "source": "file", "filepath": "/home/pi/quotes.txt", "one_per_day": true
}}
```

<!-- generated: Xkcd -->
### xkcd

<img src="../internal/builder/ui/tiles/Xkcd.png" width="360" alt="xkcd">

The latest or a random xkcd comic.

Name in settings.json: `Xkcd`. Smallest size inside the margins: 160 × 80 px.

| Setting | What it is | Values | Default |
|---|---|---|---|
| `mode` | Comic | `"latest"`: The latest<br>`"random"`: A random one | `"latest"` |
| `palette` | Colours | `"bw"`: Black and white<br>`"bwr"`: With red<br>`"bwy"`: With yellow | `"bw"` |
| `alt` | Show the alt text | `"no"`, `"yes"` | `"no"` |

Under **More options** in the builder:

| Setting | What it is | Values | Default |
|---|---|---|---|
| `filter` | Skip comics that don't fit | `"no"`, `"yes"` | `"no"` |

<!-- end -->

```json
{"name": "Xkcd", "config": {"cell": [0, 0, 12, 8], "mode": "random", "alt": "yes"}}
```

A random comic stays for the whole day. The alt text is the extra joke you see on [xkcd.com](https://xkcd.com/) when
you rest the mouse on the picture.

## Pictures

Pictures can be png, jpg, gif, bmp or webp. They are made smaller to fit the tile and drawn in the inks you choose
under `palette`. Write files and folders with their full path, like `/home/pi/pictures`: the program does not run in
your home folder.

<!-- generated: Inkyimage -->
### Picture

<img src="../internal/builder/ui/tiles/Inkyimage.png" width="360" alt="Picture">

One picture from a file or URL.

Name in settings.json: `Inkyimage`. Smallest size inside the margins: 40 × 40 px.

| Setting | What it is | Values | Default |
|---|---|---|---|
| `path` | File or URL, e.g. /home/pi/pictures/cat.jpg | a text | **required** |
| `palette` | Colours | `"bw"`: Black and white<br>`"bwr"`: With red<br>`"bwy"`: With yellow | `"bw"`; the builder starts with `"bwr"` |

Under **More options** in the builder:

| Setting | What it is | Values | Default |
|---|---|---|---|
| `dither` | Dots for shades of grey | `true`, `false` | `true` |
| `autoflip` | Rotate to fit | `true`, `false` | `false` |
| `orientation` | Rotate towards | `"vertical"`: Upright<br>`"horizontal"`: Sideways | the shape of the tile |
| `max_width_percent` | Largest width (%) | a number | `100` |
| `max_height_percent` | Largest height (%) | a number | `100` |

<!-- end -->

```json
{"name": "Inkyimage", "config": {
  "cell": [0, 0, 6, 6],
  "path": "/home/pi/pictures/family.jpg", "palette": "bw"
}}
```

<!-- generated: Slideshow -->
### Slideshow

<img src="../internal/builder/ui/tiles/Slideshow.png" width="360" alt="Slideshow">

Pictures from a folder, a new one per interval.

Name in settings.json: `Slideshow`. Smallest size inside the margins: 40 × 40 px.

| Setting | What it is | Values | Default |
|---|---|---|---|
| `path` | Folder, e.g. /home/pi/pictures | a text | **required** |
| `interval` | Minutes per picture | a number | `1440` |
| `palette` | Colours | `"bw"`: Black and white<br>`"bwr"`: With red<br>`"bwy"`: With yellow | `"bw"`; the builder starts with `"bwr"` |

Under **More options** in the builder:

| Setting | What it is | Values | Default |
|---|---|---|---|
| `dither` | Dots for shades of grey | `true`, `false` | `true` |
| `autoflip` | Rotate to fit | `true`, `false` | `false` |
| `orientation` | Rotate towards | `"vertical"`: Upright<br>`"horizontal"`: Sideways | the shape of the tile |
| `max_width_percent` | Largest width (%) | a number | `100` |
| `max_height_percent` | Largest height (%) | a number | `100` |

<!-- end -->

```json
{"name": "Slideshow", "config": {
  "cell": [0, 0, 6, 6],
  "path": "/home/pi/pictures", "interval": 1440, "palette": "bw"
}}
```

The pictures follow each other by name; folders inside the folder are not looked at. 1440 minutes is a new picture
every day. The page still has to be [updated](settings.md#updates) for the picture to change.

<!-- generated: Inkyserver -->
### Picture from a server

<img src="../internal/builder/ui/tiles/Inkyserver.png" width="360" alt="Picture from a server">

A picture rendered by a web service; {width} and {height} are filled in.

Name in settings.json: `Inkyserver`. Smallest size inside the margins: 40 × 40 px.

| Setting | What it is | Values | Default |
|---|---|---|---|
| `path` | URL, e.g. http://192.168.0.10:3000/{width}x{height}.png | an address | **required** |
| `palette` | Colours | `"bw"`: Black and white<br>`"bwr"`: With red<br>`"bwy"`: With yellow | `"bw"`; the builder starts with `"bwr"` |

Under **More options** in the builder:

| Setting | What it is | Values | Default |
|---|---|---|---|
| `path_body` | POST body. Empty sends a GET request | a list of texts | – |
| `dither` | Dots for shades of grey | `true`, `false` | `false` |
| `autoflip` | Rotate to fit | `true`, `false` | `false` |
| `orientation` | Rotate towards | `"vertical"`: Upright<br>`"horizontal"`: Sideways | the shape of the tile |
| `max_width_percent` | Largest width (%) | a number | `100` |
| `max_height_percent` | Largest height (%) | a number | `100` |

<!-- end -->

```json
{"name": "Inkyserver", "config": {
  "cell": [0, 0, 12, 8],
  "path": "https://example.com/panel?width={width}&height={height}", "palette": "bwr"
}}
```

`{width}` and `{height}` become the size of the tile in pixels. If there is a `path_body`, it is sent to the server as
a JSON list.

## Dates and times

`date_format` and `time_format` say how a date and a time are written. The builder offers these:

<!-- generated: formats -->
| Format | English | German |
|---|---|---|
| `D MMM` | 3 Oct | 3 Okt |
| `D. MMM` | 3. Oct | 3. Okt |
| `DD.MM.` | 03.10. | 03.10. |
| `H:mm` | 9:05 | 9:05 |
| `HH:mm` | 09:05 | 09:05 |
| `MMM D` | Oct 3 | Okt 3 |
| `ddd D MMM` | Sat 3 Oct | Sa 3 Okt |
| `ddd, D. MMM` | Sat, 3. Oct | Sa, 3. Okt |
| `dddd, D. MMMM` | Saturday, 3. October | Samstag, 3. Oktober |
| `h:mm a` | 9:05 am | 9:05 am |
<!-- end -->

You can also build your own from the same letters. Text in square brackets is printed as it is, and `Do` is the day
with its ending: `dddd [the] Do` becomes "Saturday the 3rd".

## Modules of Inkycal that are not here

A page may contain Webshot or Tindie from upstream Inkycal, or a module somebody wrote for it. The tile then says that
the module does not exist, and all others are drawn. The builder keeps its settings until you remove the tile.
[Why they are missing](from-inkycal.md#what-is-missing)
