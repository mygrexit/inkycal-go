<div align="center">

# inkycal-go

**[Inkycal](https://github.com/aceinnolab/Inkycal), the e-paper dashboard for your wall, rewritten in Go:<br>
one small program, a page you arrange by drag and drop, and as little time awake as possible on battery.**

[![ci](https://github.com/mygrexit/inkycal-go/actions/workflows/ci.yml/badge.svg?branch=dev)](https://github.com/mygrexit/inkycal-go/actions/workflows/ci.yml)
[![Go](https://img.shields.io/github/go-mod/go-version/mygrexit/inkycal-go)](go.mod)
[![License: GPL-3.0](https://img.shields.io/github/license/mygrexit/inkycal-go)](LICENSE)
[![Based on Inkycal](https://img.shields.io/badge/based_on-aceinnolab%2FInkycal-a3262a)](https://github.com/aceinnolab/Inkycal)

[Get started](#get-started) · [Builder](docs/builder.md) · [Modules](docs/modules.md) · [Displays](docs/displays.md) · [Battery](docs/battery.md) · [All docs](#documentation)

<picture>
  <source media="(prefers-color-scheme: dark)" srcset="docs/images/builder-dark.webp">
  <img src="docs/images/builder.webp" width="920" alt="The builder: a gallery of modules on the left, the framed e-paper page in the middle, the settings of the selected calendar on the right">
</picture>

</div>

> [!IMPORTANT]
> **Inkycal is the work of [aceisace](https://github.com/aceisace) and the
> [aceinnolab contributors](https://github.com/aceinnolab/Inkycal/graphs/contributors).** The idea, the
> modules, the settings format and years of work on e-paper drivers all come from there. This is a personal,
> unofficial port of it. If you like what you see, please
> **[sponsor the original project](https://github.com/sponsors/aceisace)**, which is actively maintained.

## Highlights

- **Arrange it like magnets on a fridge.** Drag a module from the gallery onto the page; the others make
  room. What you see is drawn by the same code that draws the panel.
- **Made for batteries.** The Pi wakes at the times you choose, loads everything in parallel, draws and
  switches itself off. The author's frame was awake for about 70 seconds, 51 of them for the panel to draw.
  [What was measured, and how it compares](docs/battery.md#measurements)
- **Keeps your settings.** A `settings.json` from Inkycal or its
  [web generator](https://inkycal.aceinnolab.com/ui) works as it is.
- **Weather and calendars without an account.** Search your town, paste a calendar address, done.
- **One file to install.** No Python, no packages to keep up to date.
- **Says what is wrong in plain words,** on the panel and in the builder, and shows the last good data
  while a service is down.

<div align="center">
<img src="docs/images/drag.webp" width="920" alt="A module is dragged from the gallery onto the page, the other tiles make room; then a tile is moved to the top and gets another look">
</div>

## Get started

### Try it on your computer

No Raspberry Pi and no display needed, only [Go](https://go.dev/dl/):

```bash
git clone https://github.com/mygrexit/inkycal-go && cd inkycal-go
```

```bash
go run ./cmd/inkycal --mode builder --settings settings.json
```

Open the address it prints. An assistant asks for your display, offers a few pages to start from and fills
them with your town and your calendars. **Save** writes `settings.json`.

### Put it on the wall

You need a Raspberry Pi with one of the [supported displays](docs/displays.md), and a PiSugar for a frame
without a cable. Copy your `settings.json` to the SD card and run on the Pi:

```bash
curl -fsSL https://raw.githubusercontent.com/mygrexit/inkycal-go/main/deploy/install.sh | sudo sh
```

**[The installation guide](docs/install.md)** goes through all of it, from an empty SD card to a frame that wakes
up by itself, with the command for a PiSugar and the development build in case there is no stable release yet.

## The builder

Everything can be moved, pulled and tried out, and every step can be undone.
[The guide](docs/builder.md) shows all of it.

<table>
<tr>
<td width="50%"><img src="docs/images/assistant-2-template.webp" alt="The assistant offers pages to start from"><br><b>Start from a finished page</b><br>The assistant asks for what is missing, and for nothing twice.</td>
<td width="50%"><img src="docs/images/assistant-3-things.webp" alt="Searching for a town while the page fills up beside it"><br><b>Watch it fill up</b><br>Type your town, paste your calendar: the page beside it is the real one.</td>
</tr>
<tr>
<td><img src="docs/images/looks.webp" alt="The same page with a red weather tile, a black tile and serif type"><br><b>Give it a look</b><br>Paper, ink and type for the whole page or a single tile, in the inks your panel has.</td>
<td align="center"><img src="docs/images/phone-tile.webp" width="260" alt="The builder on a phone"><br><b>Works on the phone</b><br>Fix a typo from the sofa: start the builder on the Pi and open it from any device at home.</td>
</tr>
</table>

## Modules

<table>
<tr>
<td align="center" width="33%"><a href="docs/modules.md#weather"><img src="internal/builder/ui/tiles/Weather.png" width="260" alt="Weather"><br>Weather</a></td>
<td align="center" width="33%"><a href="docs/modules.md#weather-full"><img src="internal/builder/ui/tiles/Fullweather.png" width="260" alt="Weather (full)"><br>Weather (full)</a></td>
<td align="center" width="33%"><a href="docs/modules.md#calendar"><img src="internal/builder/ui/tiles/Calendar.png" width="260" alt="Calendar"><br>Calendar</a></td>
</tr>
<tr>
<td align="center"><a href="docs/modules.md#agenda"><img src="internal/builder/ui/tiles/Agenda.png" width="260" alt="Agenda"><br>Agenda</a></td>
<td align="center"><a href="docs/modules.md#todoist"><img src="internal/builder/ui/tiles/Todoist.png" width="260" alt="Todoist"><br>Todoist</a></td>
<td align="center"><a href="docs/modules.md#news-feeds"><img src="internal/builder/ui/tiles/Feeds.png" width="260" alt="News feeds"><br>News feeds</a></td>
</tr>
</table>

Also: text and notes, stocks, jokes, xkcd, a Greek word of the day, single pictures, slideshows and pictures
from a server. [All modules with every setting](docs/modules.md).

## Documentation

| Page | What it is for |
|---|---|
| **[Use the builder](docs/builder.md)** | Arrange, fill and style your page |
| **[Install it on a Raspberry Pi](docs/install.md)** | From an empty SD card to a running frame, updates, removal |
| **[Run it on battery](docs/battery.md)** | What happens in a wake-up, how to get back in, how long it lasts, measurements |
| **[When something is wrong](docs/troubleshooting.md)** | What the hints mean and what to do |
| **[Come from Inkycal](docs/from-inkycal.md)** | What stays, what looks different, what is missing |
| [Modules](docs/modules.md) · [Displays](docs/displays.md) · [settings.json](docs/settings.md) | Reference |
| [Contributing](CONTRIBUTING.md) | How the code is built, tested and released |

## Status

A personal proof of concept, built to find out how far the wake time of a battery-powered frame can drop, and
written almost entirely with an AI coding agent. It runs on one frame: a Raspberry Pi Zero 2 W with a
PiSugar 3 and a Waveshare 12.48″ B/W/R V2. The drivers of most other displays send the same bytes as the
original ones, but nobody has tried them on hardware yet.

There is no support, no roadmap and no promise that it runs on yours. For something that is looked after, use
[Inkycal](https://github.com/aceinnolab/Inkycal). Fork this one, or take ideas back to the original.

## Credits

| Who | What for |
|---|---|
| [Inkycal](https://github.com/aceinnolab/Inkycal) by [aceisace](https://github.com/aceisace) and contributors | The original: idea, modules, settings format, display drivers. Its history is part of this repository. |
| [Waveshare](https://github.com/waveshareteam/e-Paper) | Reference drivers of the displays |
| [PiSugar](https://github.com/PiSugar/pisugar-power-manager-rs) | Battery, alarm clock and power-off |
| [Open-Meteo](https://open-meteo.com/) | Weather data without an account ([CC BY 4.0](https://open-meteo.com/en/licence)) and the search for places |
| [Noto](https://fonts.google.com/noto), [Weather Icons](https://erikflowers.github.io/weather-icons/) by Erik Flowers, [Material Icons](https://fonts.google.com/icons) | Type and pictograms, [licences](internal/render/fonts/README.md) |

## License

[GPL-3.0](LICENSE), like the original.
