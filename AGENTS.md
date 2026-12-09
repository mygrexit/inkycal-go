# inkycal (Go)

Go rewrite of Inkycal for Raspberry Pi e-paper dashboards: one static binary. The main target is a Pi Zero 2 W + PiSugar 3 that wakes, draws and powers off again, so **wake time is the metric that matters**.

## Commands

- `make test` before each commit. `make check` (what CI runs) plus `go test -race ./...` for changes to builder, fetch or render caches is the done check for a pull request.
- `make bench` (in-process wake path; compare runs with benchstat) and `make wakebench [BASE=vX.Y.Z]` (cold start vs. a release, offline fixtures; ±5 % is noise).
- `go run ./cmd/inkycal --mode dry-run --settings s.json` renders `preview.png` without a panel. `--mode builder` serves the web builder; its token is in `<state-dir>/builder-token`.

Each package's doc comment says what it holds. The builder UI (`internal/builder/ui/`) is plain ES modules; pure logic lives in `grid/form/paper/style/panels/palette/wizard/tile.js`, tested by `node --test` (part of `make check`).

## Rules

- **Wake time must not get worse.** Check with `make bench` / `make wakebench` before a release. Nothing new on the device path unless a setting uses it; no network-online dependency in the unit; panel init and network wait run in parallel.
- **Upstream settings keep working.** `internal/app/testdata/upstream-generator.json` must load and every module must accept its config (`compat_test.go`). New keys are optional with old behaviour as default (e.g. Weather and Fullweather with `api_key` stay on OpenWeatherMap, TextToDisplay with `filepath` unchanged).
- **Display drivers** must match upstream byte for byte: `internal/epd/testdata/trace/*.txt` via `trace_test.go`; regenerate only with `tools/epdtrace/regen.sh`.
- **Red/yellow ink only for meaning** (today, alerts), never decoration. `colour_ink` is preview-only.
- **No secrets** (API keys, tokens, Wi-Fi passwords) in logs, errors or API responses: use `fetch.Redact`; secret fields use `modules.KindSecret`.
- **Builder scope:** upstream's modules done nicer, plus grid, themes/tile styles, assistant + templates, Open-Meteo, typed text, calendar help/test, plain-language hints. No custom "widget" module: it was removed on purpose.

## Adding or changing a module

- Write it as `var Def = modules.Define(Meta, build)` and add `Def` to `Defs` in `internal/app/registry.go`. Give it a `modules.Meta` (Group, Icon, MinW/MinH, Fields with Help).
- `Define` decodes the config, then `build` checks settings (`modules.Missing`, `modules.Bad`), then the minimum size. Never check size or decode by hand, and never put the module's name in an error (the caller adds the tile's).
- Test with `modulestest.CheckMeta(t, Def)` (it also checks every Required field is enforced) and draw at every size with `modulestest.Shapes`.
- Errors users can hit get a kind: mark them where they arise with `problem.Mark(problem.<Kind>, err)` (network, HTTP status, missing files and JSON types are recognised by type). Never match error text.
- A new kind goes into `internal/problem`, with advice in `builder/explain.go`, a hint key in `app/hint.go` + `i18n` (en and de), and a test that takes the error from its real producer (`problem_test.go`, or the producer's own package when it is internal, e.g. `app`). `Placement` gets no hint key: an unplaced tile has nowhere to show one.

## Gotchas

- `deploy/install.sh` embeds the systemd unit; `install_test.go` fails if it drifts from `deploy/inkycal-go.service`.
- Tiles are decoded once, in `(*config.Settings).Tiles()` (cell, look, problem per tile); `app/page.go` places them on the page. Read a tile's settings there, not with another `json.Unmarshal`.
- Grid cells: a page has cells on all tiles or none; a tile without one on a grid page is unplaced.
- Device and builder take settings differently: `config.Load` and `Compose` are lenient (a broken tile fails on its own, a bad theme falls back to the default); `config.Parse` (builder) rejects a broken theme, cell or style, so the builder never saves one.
- Builder writes settings atomically and keeps file mode; never loosen permissions of settings or `.bak`.
- The builder's JS takes Go's numbers from the catalog (`tile_padding`, `grid`, `font_rule`), never as literals; new tiles come from `ui/tile.js`. `ui/testdata/autofont.json` is checked by `go test` and `node --test`: change it with the rule.
- `go.mod` pins a patched `toolchain`. Exception to the global rule "ask first before adding a dependency": raising the patched toolchain for govulncheck findings needs no OK, because release binaries ship that stdlib.
- `kill $(pgrep -x inkycal)` stops a running instance (`pkill -f` matches your own shell).

## Git and releases

- Topic branch `work/<topic>` off `dev`, pull request into `dev`; `main` is the released line.
- Commit subjects: `type(scope): subject`, English, lower case, imperative, no dashes.
- Merging into `dev` publishes `dev-build`: only the owner merges. The pre-release's tag is `dev-build`, so `git push origin dev` stays unambiguous.
- Binaries come only from CI, never from a local build. An annotated tag `vX.Y.Z` on `main` publishes the stable release with the tag message as notes.
- Release order: CI green, owner tests `install.sh --dev` on a Pi (wake time, builder), pull request `dev` into `main`, owner merges and tags.
- Exception to the global rule "ask first before changing CI": only the owner edits `.github/workflows/`, because the agent's git access cannot push workflow files.

## Agent skills

### Issue tracker

Local markdown under `.scratch/<feature>/`, committed and therefore public: the global rule for public repos applies. GitHub Issues are off. See `docs/agents/issue-tracker.md`.

### Triage labels

A `Status:` line in each issue file. See `docs/agents/triage-labels.md`.

### Domain docs

Single-context: `GLOSSARY.md` (words) and `docs/adr/` (decisions, created when settled). See `docs/agents/domain.md`.
