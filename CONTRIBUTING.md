# Contributing

The rules themselves are in [AGENTS.md](AGENTS.md); module rules in [docs/agents/modules.md](docs/agents/modules.md).
This file lists the error classes the repo has met and what keeps each one from coming back.

## Error classes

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
