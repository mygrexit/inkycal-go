# inkycal (Go)

Go rewrite of Inkycal for Raspberry Pi e-paper dashboards: one static binary. The main target is a Pi Zero 2 W + PiSugar 3 that wakes, draws and powers off again, so **wake time is the metric that matters**.

## Commands

- Locally: `go vet ./...` and the tests of the packages you touched. CI runs the full suite: `make check` plus `go test -race ./...` (the race run matters for builder, fetch and render caches).
- `make lint` is gofmt, `go vet`, staticcheck and golangci-lint (`.golangci.yml`). Fix a finding; do not switch the check off (no `//nolint`, no exclusions).
- `make uitest` uses the builder in a real browser (Playwright, `tools/uitest/`): run it after a change to its page. `make pictures` takes the pictures of the docs again (`tools/pictures/`).
- Also `make setup`, `make format`, and `make dev`: the builder on a copy of `tools/wakebench/settings.json` in `tmp/dev/` (`LISTEN=` sets `--listen`).
- `go run ./cmd/inkycal --mode dry-run --settings tools/wakebench/settings.json` renders `preview.png` without a panel; these settings are offline (local calendar and text, no keys), so every module draws. `--mode builder` serves the web builder (token in `<state-dir>/builder-token`); for the preview use `--listen 0.0.0.0:3000` (default `127.0.0.1:8080`).

Recorded results: `internal/app/testdata/pages.txt` (whole pages), `internal/modules/*/testdata/pictures/` (every tile shape), `internal/builder/ui/tiles/` and `ui/templates/` (the builder's gallery, drawn from `gallery_data_test.go`) and `internal/epd/testdata/session/` (what a panel gets, with its pauses) fail when a picture or a session changes. `INKYCAL_UPDATE_GOLDEN=1 go test ./…` rewrites them, only for a change that is meant; say in the commit which ones changed and why. `testdata/trace/` is not one of them, see the rules.

Docs: a fact stands in one file and the others link to it. `docs/modules.md` and the table in `docs/displays.md` are written from the code by the same switch; `docs_test.go` in `internal/app` also checks the keys and examples in `docs/settings.md` and every link.

Each package's doc comment says what it holds. Test helpers: `internal/testkit` for all packages, `fetchtest` for a web server, `forecasttest` for weather answers, `modulestest` for modules. The builder UI (`internal/builder/ui/`) is plain ES modules; pure logic lives in `arrange/grid/form/paper/style/panels/palette/wizard/tile.js`, tested by `node --test` (part of `make check`).

## Rules

- **Wake time must not get worse.** Check with `make bench` / `make wakebench` before a release (in wakebench ±5 % is noise). Nothing new on the device path unless a setting uses it; no network-online dependency in the unit; panel init and network wait run in parallel.
- **Upstream settings keep working.** `internal/app/testdata/upstream-generator.json` must load and every module must accept its config (`compat_test.go`). New keys are optional with old behaviour as default (e.g. Weather and Fullweather with `api_key` stay on OpenWeatherMap, TextToDisplay with `filepath` unchanged).
- **Display drivers** must match upstream byte for byte: `internal/epd/testdata/trace/*.txt` via `trace_test.go`; regenerate only with the scripts in `tools/epdtrace/` (`regen.sh`, `regen12.sh` for the 12.48" drivers, `trace_5in83b_v2.py`; usage in each header).
- **Red/yellow ink only for meaning** (today, alerts), never decoration. `colour_ink` is preview-only.
- **No secrets** (API keys, tokens, Wi-Fi passwords) in logs, errors or API responses: use `fetch.Redact`; secret fields use `modules.KindSecret`.
- **Builder scope:** upstream's modules done nicer, plus grid, themes/tile styles, assistant + templates, Open-Meteo, typed text, calendar help/test, plain-language hints. No custom "widget" module: it was removed on purpose.

Error classes and what enforces each: `CONTRIBUTING.md`.

## Adding or changing a module

When you add or change a module or an error kind, read `docs/agents/modules.md` first.

## Gotchas

- `deploy/install.sh` embeds the systemd unit; `install_test.go` fails if it drifts from `deploy/inkycal-go.service`.
- Tiles are decoded once, in `(*config.Settings).Tiles()` (cell, look, problem per tile); `app/page.go` places them on the page. Read a tile's settings there, not with another `json.Unmarshal`.
- Device and builder take settings differently (lenient and strict, see `GLOSSARY.md`); check which one a change goes through.
- Builder writes settings atomically and keeps file mode; never loosen permissions of settings or `.bak`.
- The builder's JS takes Go's numbers from the catalog (`tile_padding`, `grid`, `font_rule`), never as literals; new tiles come from `ui/tile.js`. `ui/testdata/autofont.json` is checked by `go test` and `node --test`: change it with the rule.
- `go.mod` pins a patched `toolchain`. Exception to the global rule "ask first before adding a dependency": raising the patched toolchain for govulncheck findings needs no OK, because release binaries ship that stdlib.
- Stop only an instance you started, by its PID (`pgrep -x inkycal` lists them); `pkill -f inkycal` also matches your own shell.

## Exceptions to the repo conventions

- Logs are slog text on stderr, not JSON lines: people read them in journald on the device, and a change would touch the wake path.
- The builder has no health route: it is a local single-user tool started by hand, not a service anything monitors.

## Git and releases

- Topic branch `work/<topic>` off `dev`, pull request into `dev`; `main` is the released line.
- Commit subjects carry a prefix: `type(scope): subject`.
- Merging into `dev` publishes `dev-build`, so only the owner merges.
- Release binaries (stable and `dev-build`) come only from CI, never from a local build. An annotated tag `vX.Y.Z` on `main` publishes the stable release with the tag message as notes.
- Release order: CI green, owner tests `install.sh --dev` on a Pi (wake time, builder), pull request `dev` into `main`, owner merges and tags.
- Exception to the global rule "ask first before changing CI": changes to `.github/workflows/` need the owner's OK, also when they are the task.

## Agent skills

### Issue tracker

Local markdown under `.scratch/`, git-ignored because the repo is public. See `docs/agents/issue-tracker.md`.

### Domain docs

Single-context: `GLOSSARY.md` (words) and `docs/adr/` (decisions, created when settled). See `docs/agents/domain.md`.
