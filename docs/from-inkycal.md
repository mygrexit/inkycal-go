# Coming from Inkycal

What happens to your settings and your page when you move from [Inkycal](https://github.com/aceinnolab/Inkycal)
to this port, and what you will miss.

## Your settings.json

It works as it is, whether you wrote it by hand or made it with the
[web generator](https://inkycal.aceinnolab.com/ui): same names of displays and modules, same keys. A test loads a
generator file with every module. New keys are optional, and without them everything behaves as you know it.

The installer stops the old Inkycal service and leaves its folder alone, so you can go back.

> [!NOTE]
> Keep a copy of your old file if you want to be able to go back. Inkycal does not know the grid: it stacks the
> modules of a page made in the builder below each other again.

## What is missing

| Module | Why |
|---|---|
| Webshot | needs a complete browser on the Pi |
| Tindie | left out |
| your own modules in Python | this program cannot load them |

A page that uses one of them is still drawn; the tile says that the module does not exist.

## What is new

- Modules can stand **side by side** on a [grid](settings.md) instead of only below each other.
- The page and single tiles have a **look**: type, text size and colours.
- **Fixed wake times** instead of an interval, for a frame on battery.
- **Weather without an account**, from Open-Meteo. If your file has an OpenWeatherMap key, it stays with
  OpenWeatherMap.
- Several **calendars in one list**, with a label for each and without the events that are in two of them.
- **Text typed directly** into the settings, one line per day if you like.
- A **Greek word of the day**.

## What looks different

<img src="screenshot.png" width="360" align="right" alt="A German page: weather, a month with two people's appointments, tasks and a Greek word">

The modules were drawn anew. The most visible changes:

- *Weather* shows today only, with a timeline until the evening. *Weather (full)* has the coming days.
- The calendar groups events by day and frames today.
- Todoist is a checklist sorted by what is due first.
- Red or yellow is only used where it means something: today, something urgent, a loss.
- The fixed words are English or German, from the `language` of each module. Other languages get English.

<br clear="right">

## Changes that went back to Inkycal

[Improved events over several days (#282)](https://github.com/aceinnolab/Inkycal/pull/282),
[optional calibration (#296)](https://github.com/aceinnolab/Inkycal/pull/296) and
[#287](https://github.com/aceinnolab/Inkycal/pull/287).
