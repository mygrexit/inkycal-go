# Adding or changing a module

- Write it as `var Def = modules.Define(Meta, build)` and add `Def` to `Defs` in `internal/app/registry.go`. Give it a `modules.Meta` (Group, Icon, MinW/MinH, Fields with Help).
- `Define` decodes the config, then `build` checks settings (`modules.Missing`, `modules.Bad`), then the minimum size. Never check size or decode by hand, and never put the module's name in an error (the caller adds the tile's).
- Test with `modulestest.CheckMeta(t, Def)` (it also checks every Required field is enforced) and draw at every size with `modulestest.Shapes`.
- Load data with `env.Fetch.GetJSON`, or `GetParsed` for other formats: it reads the answer before it is cached, so a login page (status 200) never replaces the last good copy. Test with `fetchtest.Client`.
- Errors users can hit get a kind: mark them where they arise with `problem.Mark(problem.<Kind>, err)` (network, HTTP status, missing files and JSON types are recognised by type). Never match error text.
- A new kind goes into `internal/problem`, with advice in `builder/explain.go`, a hint key in `app/hint.go` + `i18n` (en and de), and a test that takes the error from its real producer (`problem_test.go`, or the producer's own package when it is internal, e.g. `app`). `Placement` gets no hint key: an unplaced tile has nowhere to show one.
