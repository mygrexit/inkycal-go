# settings.json

Everything your frame shows, and when it wakes up, is in this one file: here is every setting it can have.

The [builder](builder.md) writes the file for you. Read on if you want to edit it by hand, or to look up what a
setting does. The settings of a single module, like the address of a calendar, are in [Modules](modules.md).

A `settings.json` from [upstream Inkycal](https://github.com/aceinnolab/Inkycal) or its
[web generator](https://inkycal.aceinnolab.com/ui) works as it is. The last column of the tables says which settings
Inkycal has too and which are new here; all new ones can be left out.

## A complete example

```json
{
  "model": "epd_7_in_5_v2_colour",
  "update_times": ["06:00", "12:00"],
  "info_section": true,
  "grid": {"columns": 12, "rows": 16},
  "modules": [
    {
      "position": 1,
      "name": "Weather",
      "config": {
        "cell": [0, 0, 12, 4], "padding_x": 16, "padding_y": 12, "language": "en",
        "location": "Berlin,DE", "latitude": 52.52, "longitude": 13.405
      }
    },
    {
      "position": 2,
      "name": "Calendar",
      "config": {
        "cell": [0, 4, 12, 9], "padding_x": 16, "padding_y": 12, "fontsize": 16, "language": "en",
        "ical_urls": ["https://example.com/family.ics"]
      }
    },
    {
      "position": 3,
      "name": "TextToDisplay",
      "config": {
        "cell": [0, 13, 12, 3], "padding_x": 16, "padding_y": 12, "fontsize": 18, "language": "en",
        "text": "# Do not forget\n- Water the plants\n- Bins out on Friday"
      }
    }
  ]
}
```

It updates a 7.5″ display twice a day and shows the weather, a calendar and a note below each other. Put in your own
display, town and calendar address, and it runs.

To try it without touching the display, let the program draw the page into a picture:

```bash
inkycal --mode dry-run --settings settings.json
```

You get a file `preview.png`. It lies on its side, because that is how the display takes its pixels.

## Where the file is

The program takes the first of these that exists:

1. the file named with `--settings`; if you name one, no other is tried
2. the file named in the environment variable `INKYCAL_SETTINGS_PATH`
3. `/boot/settings.json`
4. `/boot/firmware/settings.json`, the SD card's `bootfs` drive on a current Raspberry Pi OS

The builder looks in the same places. If there is no file, it starts a new `settings.json` in the current folder.

The file is read when the program starts. In battery mode that is every time the Pi wakes. On a frame that stays on,
restart the program after a change:

```bash
sudo systemctl restart inkycal-go
```

> [!WARNING]
> The file holds your API keys and the secret addresses of your calendars. Do not post it anywhere without taking
> them out.

## Display

| Setting | What it does | Values | Default | In Inkycal |
|---|---|---|---|---|
| `model` | The display you have. | a name from [Displays](displays.md) | **required** | yes |
| `orientation` | `180` turns the page upside down, so the cable leaves on the other side. The page is always upright, never sideways. | `0`, `180` | `0` | yes |
| `vcom` | The voltage printed on the cable of an IT8951 display, see [Displays](displays.md#vcom-only-for-the-it8951-displays). Others ignore it. | a number | 2.0 | yes |
| `colour_ink` | Tells the builder that the colour of your display is yellow. It changes the preview only. | `"red"`, `"yellow"` | red | new |

## Updates

| Setting | What it does | Values | Default | In Inkycal |
|---|---|---|---|---|
| `update_times` | The times of day to update the page. They replace `update_interval`. | a list of `"HH:MM"` | – | new |
| `update_interval` | Minutes between two updates, counted from midnight: `60` is every full hour, `240` is 0:00, 4:00, 8:00 and so on. | a number | `60` | yes |
| `image_hash` | Leaves the display alone if the page has not changed. The [info line](#the-info-line) then shows no time, and the battery only in steps of ten, or every page would be a new one. | `true`, `false` | `false` | yes |
| `calibration_hours` | The hours in which the display is cleaned before the update: it turns black, then red or yellow if it has that ink, then white, several times. That removes shadows of old pictures, but takes minutes. | a list of hours, `0` to `23` | never | yes |
| `calibration_cycles` | How many times it does that. | a number | `3` | new |
| `disable_calibration` | Never cleans the display, whatever `calibration_hours` says. Upstream only notes it in its log. | `true`, `false` | `false` | yes |

All times are those of the clock and time zone of your Pi.

**`update_times` or `update_interval`?** On a battery, take `update_times`: you decide when it is worth waking up.
On a cable, `update_interval` is simpler. Choose a number that divides a day evenly (30, 60, 120, 240 …), because
the count begins again at midnight. An update less than 90 seconds away is skipped and the next one is taken, so the
Pi has time to shut down.

**`calibration_hours` needs an update in that hour.** With `"update_times": ["06:00"]` only `[6]` does anything. The
display is cleaned at most once in an hour. [Battery mode](battery.md#calibration) says what that costs and whether you
need it.

## Battery

| Setting | What it does | Values | Default | In Inkycal |
|---|---|---|---|---|
| `use_pi_sugar` | Uses a PiSugar: its clock, its alarm and its battery level. | `true`, `false` | `false` | new |
| `shutdown_after_run` | Switches the Pi off after every update; the PiSugar wakes it for the next one. Needs `use_pi_sugar`. | `true`, `false` | `false` | new |

Upstream has both, but as options in its start script instead of this file. The installer switches them on when it
finds a PiSugar. [Battery mode](battery.md) explains what happens then, and how to keep the Pi on when you want to
work on it.

## Page

| Setting | What it does | Values | Default | In Inkycal |
|---|---|---|---|---|
| `info_section` | A line at the bottom with the time of the update, the battery and the tiles that have a problem. | `true`, `false` | `false` | yes |
| `info_section_height` | Its height in pixels. The tiles share the rest of the page. | a number | `70` | yes |
| `dividers` | Thin lines between the tiles. | `true`, `false` | `false` | new |
| `border_around_modules` | A thin frame with round corners around every tile. | `true`, `false` | `false` | yes |
| `theme` | The [look](#look) of the page: font, text size and colours. | a look | – | new |
| `grid` | The [grid](#grid) the tiles are placed on. | columns and rows | 12 × 16 | new |
| `modules` | The [tiles](#tiles). | a list | – | yes |

### The info line

```text
13 Oct @ 09:30  im 2: X  im 3: cache  Battery: 80%
```

The time of the update, the tiles with a problem, and the charge if you have a PiSugar. It is always in English.
[What `X` and `cache` mean](troubleshooting.md#the-bottom-line-says-im-2-x-or-im-2-cache)

## Tiles

Every entry of `modules` is a tile. It has three parts:

| Setting | What it does | Values | Default | In Inkycal |
|---|---|---|---|---|
| `position` | The order of the tiles, smallest number first. | a number | – | yes |
| `name` | The module that draws the tile. | a name from [Modules](modules.md) | **required** | yes |
| `config` | The settings of the tile: the ones below and those of its module. | `{…}` | **required** | yes |

These settings go into the `config` of any tile:

| Setting | What it does | Values | Default | In Inkycal |
|---|---|---|---|---|
| `cell` | Its place on the [grid](#grid). | `[column, row, columns wide, rows high]` | – | new |
| `size` | Its size on a page [without a grid](#without-a-grid). | `[width, height]` in pixels | – | yes |
| `padding_x` | Margin left and right, in pixels. | a number | `0` | yes |
| `padding_y` | Margin top and bottom, in pixels. | a number | `0` | yes |
| `fontsize` | Text size in pixels. The weather and the Greek word fill their tile and take little or no notice of it. | a number | `14` | yes |
| `language` | Language of the fixed words, weekdays and months: German with `"de"` or `"de_DE"`, otherwise English. | a language | `"en"` | yes |
| `style` | The tile's own [look](#look), instead of the page's. | a look | – | new |

The builder picks a text size that suits the size of the tile.

## Grid

The grid divides the page above the info line into equal columns and rows, and every tile covers some of its cells.
This is how tiles get side by side:

```json
"grid": {"columns": 12, "rows": 16},
"modules": [
  {"position": 1, "name": "Weather", "config": {
    "cell": [0, 0, 12, 4], "latitude": 52.52, "longitude": 13.405
  }},
  {"position": 2, "name": "Calendar", "config": {"cell": [0, 4, 8, 12]}},
  {"position": 3, "name": "Jokes", "config": {"cell": [8, 4, 4, 12]}}
]
```

Columns and rows are counted from 0. `[8, 4, 4, 12]` begins in the ninth column and the fifth row and is 4 columns
wide and 12 rows high.

| Setting | What it does | Values | Default | In Inkycal |
|---|---|---|---|---|
| `columns` | Columns of the grid. | `1` to `48` | 12 | new |
| `rows` | Rows of the grid. | `1` to `64` | 16 | new |

Leave out `grid` to get 12 × 16; if you write it, give both numbers. On a grid every tile needs a `cell`, and tiles
must not overlap.

### Without a grid

If no tile has a `cell`, the page is laid out like in upstream Inkycal: the tiles follow each other from top to
bottom, each with its `size`. What does not fit on the page is cut off.

```json
"modules": [
  {"position": 1, "name": "Weather", "config": {
    "size": [480, 160], "latitude": 52.52, "longitude": 13.405
  }},
  {"position": 2, "name": "Calendar", "config": {"size": [480, 640]}}
]
```

The page is as wide as the *shorter* side of the display, because it hangs upright: 480 pixels on a display of
800 × 480.

When you open such a file in the builder, it puts the tiles on a grid. It also keeps `size` up to date, so upstream
Inkycal can still read the file; on a grid this program does not use it.

## Look

`theme` is the look of the whole page. `style` in the `config` of a tile changes the look of that tile only; what it
leaves out comes from the theme. Both take the same settings:

```json
"theme": {"font": "serif", "scale": 1.1},
"modules": [
  {"position": 1, "name": "Greek", "config": {
    "cell": [0, 0, 12, 4],
    "style": {"colors": {"paper": "black", "ink": "white"}}
  }}
]
```

| Setting | What it does | Values | Default | In Inkycal |
|---|---|---|---|---|
| `font` | The font. | `"sans"`, `"serif"`, `"mono"`, `"custom"` | sans | new |
| `custom_fonts` | [Your own fonts](#your-own-fonts). | see below | – | new |
| `scale` | Makes the text smaller or bigger: `fontsize` is multiplied by it. | `0.5` to `2` | 1 | new |
| `colors` | The three colours below. | `{…}` | – | new |
| `paper` | In `colors`: the background. | `"white"`, `"black"`, `"colour"` | white | new |
| `ink` | In `colors`: the text. | `"white"`, `"black"`, `"colour"` | black | new |
| `accent` | In `colors`: what is normally red, like today in the calendar. | `"white"`, `"black"`, `"colour"` | colour | new |

`"colour"` is the red or yellow of your display. A black and white display prints it black, an IT8951 display dark
grey.

> [!TIP]
> On a black and white display, a tile with black paper also needs `"accent": "white"`. Otherwise the accents are
> black on black.

### Your own fonts

Put `.ttf` or `.otf` files next to your settings.json, or upload them in the builder, which stores them in the folder
`fonts` there. Then say what each is for:

```json
"theme": {
  "font": "custom",
  "custom_fonts": {
    "text": "fonts/Body.ttf", "strong": "fonts/Body-Medium.ttf", "display": "fonts/Headline.otf"
  }
}
```

- `text` is running text.
- `strong` is what stands out a little, like headlines and event titles.
- `bold` is what stands out a lot, like today's temperature.
- `display` is big ornamental text, like the date of the weather and the Greek word.

A role you leave out keeps the standard font. So does a file that is missing or broken, and every character your font
does not have.

## Text instead of numbers

Inkycal's web generator writes some numbers and switches as text, so both forms are read:

| Kind | You can write |
|---|---|
| Number | `60` or `"60"` |
| Switch | `true`, `"true"` or `"True"`; the same for false |
| List of texts | `["06:00", "18:00"]` or `"06:00, 18:00"` |

An address with a comma in it only works in a real list: `["https://…"]`.

These have to be real numbers, without quotation marks: `cell`, `size`, `calibration_hours`, `scale`, and the columns
and rows of the `grid`.

Settings the program does not know do nothing. The builder keeps them when it saves.

## When something is wrong

The panel draws whatever it can. The builder is strict instead: it does not save a page the panel would have to
repair.

| What is wrong | On the panel | In the builder |
|---|---|---|
| A setting of a tile: missing, wrong, or the tile is too small | The tile says what to do, the others are drawn. | The tile explains it. You can save. |
| The `style` of a tile | The tile says so, the others are drawn. | Refuses to save and says why. |
| The `theme` | The page is drawn in the standard look. | Refuses to save and says why. |
| A font file | The standard font is used. | The same. |
| A `cell`: missing, outside the grid, or on top of an earlier tile | This tile is left out, the others are drawn. | Finds a place for a tile without one. Refuses to save the rest. |
| The number of columns or rows of the `grid` | The old picture stays. | Refuses to save and says why. |
| A display, orientation or update time that does not exist, or a file that is not JSON | The old picture stays. The program ends and tries again every 30 seconds, and the Pi stays on. | Refuses to save and says why. |

What the messages mean and what to do is in [Troubleshooting](troubleshooting.md).
