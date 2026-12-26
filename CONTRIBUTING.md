# Contributing

How the code is built, tested and released. The rules themselves are in [AGENTS.md](AGENTS.md); they hold for people and
for coding agents alike.

> [!NOTE]
> This is a personal project without support ([status](README.md#status)). Pull requests may stay unanswered.
> Improvements that make sense in the original are better placed at
> [aceinnolab/Inkycal](https://github.com/aceinnolab/Inkycal).

## Set up

You need [Go](https://go.dev/dl/) and, for the tests of the builder's page, Node.js 22. The page itself has no build
step. Make sure everything works:

```bash
make check
```

Work on the builder with sample settings; your changes stay in `tmp/dev`:

```bash
make dev
```

Draw a page without a panel, as `preview.png`:

```bash
go run ./cmd/inkycal --mode dry-run --settings tools/wakebench/settings.json
```

## How it works

```mermaid
flowchart LR
  settings["settings.json"] --> cycle
  subgraph cycle ["one update (internal/app)"]
    direction LR
    load["load every tile<br/>in parallel"] --> page["draw the page<br/>internal/render"]
    page --> panel["send it to the panel<br/>internal/epd"] --> off["power off"]
    page --> alarm["set the next alarm<br/>internal/pisugar"] --> off
  end
  web[("weather, calendars, …")] --> load
  settings <--> builder["builder<br/>internal/builder"]
  builder -. same code .-> page
```

| Part | Holds |
|---|---|
| `cmd/inkycal` | the program: flags, signals |
| `internal/app` | one update from settings to power-off, and which modules exist (`registry.go`) |
| `internal/modules/*` | one package per module |
| `internal/render`, `picture`, `i18n`, `timefmt` | drawing in the panel's inks, photos, fixed words, dates |
| `internal/fetch`, `forecast`, `ical` | web access with cache, weather, calendars |
| `internal/epd` | the display drivers and the table of displays (`models.go`) |
| `internal/builder` | the builder's server; its page is in `ui/` |
| `internal/config`, `layout`, `schedule`, `state` | settings, grid, wake times, what survives a power-off |
| `internal/problem` | the kinds of errors people can hit, and one advice for each |
| `deploy` | installer, systemd unit, image, boot tuning |

Every package says at its top what it is for (`go doc ./internal/render`). The words used are in the
[glossary](GLOSSARY.md).

**Adding a module** is a small package and a line in the registry: [how to](docs/agents/modules.md).
**Adding a display** starts with a trace of the original driver: [tools/epdtrace](tools/epdtrace).

## Commands

| Command | What it does |
|---|---|
| `make check` | formatting, linters, tests, known vulnerabilities, tests of the page |
| `make lint`, `make format` | only the linters; format the code |
| `make uitest` | use the builder in a real browser (needs [Playwright](https://playwright.dev/)) |
| `make pictures` | take the pictures in `docs/images` again (needs Playwright and ffmpeg) |
| `make bench` | benchmarks of an update; compare two runs with `benchstat` |
| `make wakebench` | start of this version against the last release |
| `make build-arm64` | the program for a Raspberry Pi; also `build-armv7`, `build-armv6` |
| `make deploy PI=pi@frame.local` | build and copy it to a Pi |

Recorded results (pictures, panel sessions, generated parts of the docs) are rewritten with
`INKYCAL_UPDATE_GOLDEN=1 go test ./...`. Do that only for a change that is meant, and look at the difference.

## Documentation

A fact stands in one place. What the code knows is written or checked by it, so it cannot go stale:

| Page | Kept true by |
|---|---|
| [docs/modules.md](docs/modules.md), the table in [docs/displays.md](docs/displays.md) | generated from the code |
| [docs/settings.md](docs/settings.md) | a test compares its keys with the code and loads its examples |
| the hints in [docs/troubleshooting.md](docs/troubleshooting.md) | a test looks for every text the panel can show |
| links between all pages | a test |
| pictures in `docs/images` | `make pictures`, by hand |

## Branches and releases

Work happens on `work/<topic>` branches off `dev`, with subjects like `fix(ical): …`. A merge into `dev` publishes the
development build, a tag on `main` the release; both are built by GitHub Actions only.

## Error classes

Mistakes this project has met, and what keeps each one from coming back.

| Class | What goes wrong | What prevents it | Enforced by |
|---|---|---|---|
| Secret leak | An API key or token shows up in a log, an error or a builder response | URLs and messages pass `fetch.Redact` / `fetch.RedactText`; secret fields are `modules.KindSecret` | `TestRedactHidesAPIKey`, `TestRedactHidesPathTokens` (fetch), `TestPreviewRendersPageAndReportsErrors` (builder) |
| Settings made readable | Saving in the builder loosens the mode of `settings.json` or its `.bak` | Atomic write that keeps the file mode | `TestSaveKeepsSettingsPrivate` |
| Driver drift | A display driver sends other bytes than upstream and the panel misbehaves | Recorded upstream traces in `internal/epd/testdata/trace/`, regenerated only by `tools/epdtrace/` | `trace_test.go` |
| Panel session changes unnoticed | A driver waits less, clears differently or leaves the panel awake; the upstream traces hold neither pauses nor `Clear` | Recorded sessions in `internal/epd/testdata/session/` | `session_test.go` |
| Picture changes unnoticed | A cleanup moves a line or a tile | Hashes of whole pages and of every module at every tile shape | `TestPages` (app), `TestShapes` and `TestPictures` (modules) |
| Gallery out of date | The builder shows a module or template by a picture that it no longer draws, or by none | Pictures drawn by the modules from sample data | `TestGalleryTiles`, `TestGalleryTemplates` (builder) |
| Lost error | A failed write or close goes unnoticed | Return it, `errors.Join` it, or `_ =` with the reason | `errcheck` in golangci-lint |
| Device stays awake or never wakes | A panic, an endless wait or a failed step ends the cycle before the wake alarm is set | Every wait has a context, a tile fails on its own, the alarm is set whatever failed before | `internal/app` tests (`cycle_test.go`, `loop_test.go`) |
| Upstream settings break | A `settings.json` from upstream Inkycal no longer loads | New keys are optional with the old behaviour as default | `compat_test.go` |
| Unit drift | `install.sh` installs another systemd unit than `deploy/inkycal-go.service` | A test compares the copy in `install.sh` with the unit file | `deploy/install_test.go` |
| Module decodes or checks by hand | A tile skips its required-field or size checks | `modules.Define` decodes and checks; `build` only validates settings | `modulestest.CheckMeta` |
| Error matched by text | A hint breaks when an error message changes wording | Errors carry a `problem` kind set where they arise | `internal/problem` tests (every kind has a name, producers tested) |
| Builder JS and Go disagree | The UI uses another padding, grid or font rule than the renderer | The UI reads these numbers from the catalog; shared cases in `ui/testdata/autofont.json` | `go test` and `node --test` on the same file |
| Wake time regression | An update takes longer on the device | Nothing new on the device path unless a setting uses it | `make bench`, `make wakebench` before a release (manual) |
| Docs say something else than the code | A setting, a display or a link in the docs does not exist | Tables written from the code, keys and links compared with it | `docs_test.go` (app) |
| The page breaks in the browser | Dragging, saving or the assistant stops working although the logic is right | The builder used in a real browser | `make uitest` (manual) |
