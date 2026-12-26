package app

import (
	"cmp"
	"encoding/json"
	"fmt"
	"image/png"
	"io/fs"
	"maps"
	"os"
	"path"
	"path/filepath"
	"reflect"
	"regexp"
	"slices"
	"strings"
	"testing"
	"time"
	"unicode"

	"inkycal/internal/config"
	"inkycal/internal/epd"
	"inkycal/internal/i18n"
	"inkycal/internal/layout"
	"inkycal/internal/modules"
	"inkycal/internal/testkit"
	"inkycal/internal/timefmt"
)

// The documentation says what the code does, and these tests hold it to that: tables that
// repeat a list of the code are written from it, and the keys, defaults, examples and links
// people wrote are tried out. Pages are named by their path in the repository.

func readDoc(t *testing.T, page string) string {
	t.Helper()
	data, err := os.ReadFile(filepath.Join("..", "..", filepath.FromSlash(page)))
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

// ---------- parts written from the code ----------

var generatedRE = regexp.MustCompile(`(?s)(<!-- generated: (\S+) -->\n).*?(<!-- end -->)`)

// checkGenerated compares the parts of a page between "<!-- generated: name -->" and
// "<!-- end -->" with what the code says now. INKYCAL_UPDATE_GOLDEN=1 rewrites them; the
// text around them is written by people.
func checkGenerated(t *testing.T, page string, parts map[string]string) {
	t.Helper()
	found := map[string]bool{}
	got := generatedRE.ReplaceAllStringFunc(readDoc(t, page), func(old string) string {
		m := generatedRE.FindStringSubmatch(old)
		found[m[2]] = true
		if _, ok := parts[m[2]]; !ok {
			t.Errorf("%s: the code has no %q any more, remove its part", page, m[2])
		}
		return m[1] + parts[m[2]] + m[3]
	})
	for name := range parts {
		if !found[name] {
			t.Errorf(`%s: add the lines "<!-- generated: %s -->" and "<!-- end -->" where it belongs`, page, name)
		}
	}
	testkit.Golden(t, "../../../"+page, got)
}

func TestDocsModules(t *testing.T) {
	examples := map[string]bool{}
	for _, e := range docExamples(t, "docs/modules.md") {
		examples[e.tile] = true
	}
	parts := map[string]string{"formats": formatTable()}
	for _, m := range Catalog {
		parts[m.Name] = moduleDoc(t, m)
		if !examples[m.Name] {
			t.Errorf("docs/modules.md has no example of %s", m.Name)
		}
	}
	checkGenerated(t, "docs/modules.md", parts)
}

// moduleDoc is a module's picture and settings.
func moduleDoc(t *testing.T, m modules.Meta) string {
	t.Helper()
	file := "internal/builder/ui/tiles/" + m.Name + ".png"
	picture, err := png.DecodeConfig(strings.NewReader(readDoc(t, file)))
	if err != nil {
		t.Fatalf("%s: %v", file, err)
	}
	var b strings.Builder
	fmt.Fprintf(&b, "### %s\n\n<img src=\"../%s\" width=\"%d\" alt=\"%s\">\n\n", m.Title, file, picture.Width, m.Title)
	fmt.Fprintf(&b, "%s\n\nName in settings.json: `%s`. Smallest size inside the margins: %d × %d px.\n\n", m.Description, m.Name, m.MinW, m.MinH)
	basic, advanced := []modules.Field{}, []modules.Field{}
	for _, f := range m.Fields {
		if f.Advanced {
			advanced = append(advanced, f)
		} else {
			basic = append(basic, f)
		}
	}
	if len(m.Fields) == 0 {
		b.WriteString("It has no settings of its own.\n\n")
	}
	fieldTable(&b, m.Name, basic)
	if len(advanced) > 0 {
		b.WriteString("Under **More options** in the builder:\n\n")
		fieldTable(&b, m.Name, advanced)
	}
	var ignored []string
	for key := range upstreamOnlyKeys[m.Name] {
		ignored = append(ignored, code(key))
	}
	if slices.Sort(ignored); len(ignored) > 0 {
		fmt.Fprintf(&b, "Upstream's %s may stay in the file; they do nothing here.\n\n", strings.Join(ignored, ", "))
	}
	return b.String()
}

// unset is what the panel does without a setting where that is not the catalog's default:
// what the builder gives a new tile.
var unset = map[string]string{
	"Weather.location":      "**required** for `\"openweathermap\"`, or coordinates",
	"Weather.provider":      "`\"openweathermap\"` if there is an `api_key`, else `\"open-meteo\"`",
	"Fullweather.provider":  "`\"openweathermap\"` if there is an `api_key`, else `\"open-meteo\"`",
	"TextToDisplay.source":  "`\"text\"` if there is a `text`, else the `filepath`",
	"Inkyimage.palette":     "`\"bw\"`; the builder starts with `\"bwr\"`",
	"Inkyserver.palette":    "`\"bw\"`; the builder starts with `\"bwr\"`",
	"Slideshow.palette":     "`\"bw\"`; the builder starts with `\"bwr\"`",
	"Inkyimage.orientation": "the shape of the tile", "Inkyserver.orientation": "the shape of the tile", "Slideshow.orientation": "the shape of the tile",
}

func fieldTable(b *strings.Builder, module string, fields []modules.Field) {
	if len(fields) == 0 {
		return
	}
	b.WriteString("| Setting | What it is | Values | Default |\n|---|---|---|---|\n")
	for _, f := range fields {
		what, def := f.Label, "–"
		if f.Help != "" && f.Kind != modules.KindPlace { // that one is about the form
			end := ". "
			if strings.HasPrefix(f.Help, "e.g.") {
				end = ", "
			}
			what = strings.TrimRight(what, ".?") + end + f.Help
		}
		only := ""
		if f.ShowIf != nil {
			only = " for " + jsonList(f.ShowIf.Values, nil, ", ")
		}
		switch {
		case unset[module+"."+f.Key] != "":
			def = unset[module+"."+f.Key]
		case f.Required:
			def = "**required**" + only
		case f.Default != nil:
			def = jsonCode(f.Default) + only
		}
		fmt.Fprintf(b, "| %s | %s | %s | %s |\n", code(f.Key), what, fieldValues(f), def)
	}
	b.WriteString("\n")
}

func fieldValues(f modules.Field) string {
	switch f.Kind {
	case modules.KindSelect:
		if f.Custom {
			return "a [format](#dates-and-times)"
		}
		if f.Labels == nil {
			return jsonList(f.Options, nil, ", ")
		}
		return jsonList(f.Options, f.Labels, "<br>")
	case modules.KindBool:
		return "`true`, `false`"
	case modules.KindURLList:
		return "a list of addresses"
	case modules.KindTextList:
		return "a list of texts"
	case modules.KindURL:
		return "an address"
	case modules.KindNumber:
		return "a number"
	case modules.KindPlace:
		return "a place name"
	case modules.KindSecret:
		return "your key"
	}
	return "a text"
}

func code(s string) string { return "`" + s + "`" }

// jsonCode is a value as it stands in settings.json.
func jsonCode(v any) string {
	s, _ := json.Marshal(v) // plain values of the catalog
	return code(string(s))
}

func jsonList(values []any, labels map[string]string, sep string) string {
	out := make([]string, len(values))
	for i, v := range values {
		out[i] = jsonCode(v)
		if label := labels[fmt.Sprint(v)]; label != "" {
			out[i] += ": " + label
		}
	}
	return strings.Join(out, sep)
}

// formatTable shows the date and time formats the builder offers, on an example day.
func formatTable() string {
	day := time.Date(2026, 10, 3, 9, 5, 0, 0, time.UTC)
	var formats []string
	for _, m := range Catalog {
		for _, f := range m.Fields {
			if f.Kind == modules.KindSelect && f.Custom {
				for _, o := range f.Options {
					formats = append(formats, fmt.Sprint(o))
				}
			}
		}
	}
	slices.Sort(formats)
	var b strings.Builder
	b.WriteString("| Format | English | German |\n|---|---|---|\n")
	for _, f := range slices.Compact(formats) {
		fmt.Fprintf(&b, "| %s | %s | %s |\n", code(f), timefmt.Format(day, f, "en"), timefmt.Format(day, f, "de"))
	}
	return b.String()
}

func TestDocsDisplays(t *testing.T) {
	var b strings.Builder
	b.WriteString("| Display | Pixels | Inks | `model` | Checked |\n|---|---|---|---|---|\n")
	for _, p := range epd.Panels() {
		name, inks, isPanel := strings.Cut(strings.TrimPrefix(p.Name, "Waveshare "), " · ")
		name = "**" + name + "**"
		if p.Hint != "" {
			name += "<br>" + p.Hint
		}
		_, err := os.Stat(filepath.Join("..", "epd", "testdata", "trace", p.Model+".txt"))
		checked := "against the source only"
		switch {
		case !isPanel:
			checked, inks = "–", "a file"
		case p.Model == "epd_12_in_48_colour_V2":
			checked = "✅ on a real panel, and byte by byte"
		case err == nil:
			checked = "byte by byte"
		}
		if p.Model == "epd5in83b_V2" {
			inks = "black, white (red is printed black)" // see newEPD5in83bV2
		}
		fmt.Fprintf(&b, "| %s | %d\u00a0×\u00a0%d | %s | %s | %s |\n", name, p.W, p.H, inks, code(p.Model), checked)
	}
	checkGenerated(t, "docs/displays.md", map[string]string{"displays": b.String()})
}

// ---------- parts written by people ----------

// Every hint a tile can show on the panel is explained, in both languages.
func TestDocsHints(t *testing.T) {
	page := readDoc(t, "docs/troubleshooting.md")
	for _, key := range append(slices.Collect(maps.Values(hintKeys)), "hint.error") {
		for _, lang := range []string{"en", "de"} {
			if hint := strings.TrimPrefix(i18n.T(lang, key, ""), ": "); !strings.Contains(page, hint) {
				t.Errorf("docs/troubleshooting.md does not explain %q", hint)
			}
		}
	}
}

// keysOf are the JSON keys of a struct.
func keysOf(v any) map[string]bool {
	keys := map[string]bool{}
	for f := range reflect.TypeOf(v).Fields() {
		if key := f.Tag.Get("json"); key != "" && key != "-" {
			keys[key] = true
		}
	}
	return keys
}

var settingRE = regexp.MustCompile("(?m)^\\| `(\\w+)` \\|.*\\|$")

// docs/settings.md has a table row for every key there is, and for no other. A default in
// backticks is JSON that means the same as leaving the key out.
func TestDocsSettings(t *testing.T) {
	documented := map[string]string{} // key → default, the fourth column
	for _, m := range settingRE.FindAllStringSubmatch(readDoc(t, "docs/settings.md"), -1) {
		documented[m[1]] = strings.TrimSpace(strings.Split(m[0], "|")[4])
	}
	page := func(more string) (any, error) { return config.Parse([]byte(`{"model": "x"`+more+`}`), "page") }
	tile := func(more string) (any, error) {
		return config.ParseCommon(json.RawMessage(`{"size": [200, 200]` + more + `}`))
	}
	known := map[string]bool{}
	for _, s := range []struct {
		keys map[string]bool
		read func(more string) (any, error) // nil: no defaults to try
	}{
		{keysOf(config.Settings{}), page},
		{keysOf(config.Common{}), tile},
		{keysOf(config.ModuleEntry{}), nil},
		{keysOf(layout.Grid{}), nil},
		{keysOf(config.Style{}), nil},
		{keysOf(config.Colors{}), nil},
	} {
		for key := range s.keys {
			known[key] = true
			def, ok := documented[key]
			if !ok {
				t.Errorf("docs/settings.md does not describe %q", key)
			}
			value, isJSON := strings.CutPrefix(strings.TrimSuffix(def, "`"), "`")
			if !isJSON || s.read == nil {
				continue
			}
			base := ""
			if key == "info_section_height" { // has a default only when there is an info line
				base = `, "info_section": true`
			}
			without, err := s.read(base)
			if err != nil {
				t.Fatal(err)
			}
			if with, err := s.read(fmt.Sprintf(`%s, %q: %s`, base, key, value)); err != nil || !reflect.DeepEqual(with, without) {
				t.Errorf("docs/settings.md: %s is not the default of %q (%v)", value, key, err)
			}
		}
	}
	for key := range documented {
		if !known[key] {
			t.Errorf("docs/settings.md describes %q, which does not exist", key)
		}
	}
}

// example is a JSON block of a page, made into a whole settings file.
type example struct {
	where    string // page:line
	settings string
	tile     string // module name of a block that is one tile
}

var exampleRE = regexp.MustCompile("(?s)\n```json\n(.*?)\n```")

// docExamples are the JSON blocks of a page. A block is a settings file, one tile ({"name":
// …}) or, without the braces around them, some keys of a settings file. One that is none of
// them, or cannot work as it stands, begins with "```json fragment" and is not tried out.
func docExamples(t *testing.T, page string) []example {
	t.Helper()
	text := readDoc(t, page)
	var out []example
	for _, m := range exampleRE.FindAllStringSubmatchIndex(text, -1) {
		e := example{where: fmt.Sprintf("%s:%d", page, strings.Count(text[:m[2]], "\n")+1)}
		block := text[m[2]:m[3]]
		if !strings.HasPrefix(block, "{") {
			block = "{" + block + "}"
		}
		var keys map[string]any
		if err := json.Unmarshal([]byte(block), &keys); err != nil {
			t.Errorf("%s: %v (a block that is no JSON begins with \"```json fragment\")", e.where, err)
			continue
		}
		if name, ok := keys["name"].(string); ok {
			e.tile = name
			keys = map[string]any{"modules": []any{keys}}
		}
		keys["model"] = cmp.Or(keys["model"], any("epd_7_in_5_v2_colour"))
		whole, err := json.Marshal(keys)
		if err != nil {
			t.Fatal(err)
		}
		e.settings = string(whole)
		out = append(out, e)
	}
	return out
}

// The builder saves every example of the docs, the panel can run every tile of it, and no
// key in it is misspelt.
func TestDocsExamples(t *testing.T) {
	pageKeys := keysOf(config.Settings{})
	for _, page := range docPages(t, "docs/") {
		for _, e := range docExamples(t, page) {
			s, err := config.Parse([]byte(e.settings), e.where)
			if err != nil {
				t.Error(err)
				continue
			}
			var keys map[string]any
			if err := json.Unmarshal([]byte(e.settings), &keys); err != nil {
				t.Fatal(err)
			}
			for key := range keys {
				if !pageKeys[key] {
					t.Errorf("%s: there is no setting %q", e.where, key)
				}
			}
			panel, ok := epd.Find(s.Model)
			if !ok {
				t.Errorf("%s: there is no display %q", e.where, s.Model)
			}
			tiles, err := resolveTiles(s, panel.H, panel.W-int(s.InfoSectionHeight))
			if err != nil {
				t.Errorf("%s: %v", e.where, err)
			}
			for _, tile := range tiles {
				checkExampleTile(t, e.where, tile)
			}
		}
	}
}

func checkExampleTile(t *testing.T, where string, tile tile) {
	t.Helper()
	i := slices.IndexFunc(Defs, func(d modules.Def) bool { return d.Meta.Name == tile.name })
	if i < 0 {
		t.Errorf("%s: there is no module %q", where, tile.name)
		return
	}
	def := Defs[i]
	if tile.err != nil {
		t.Errorf("%s: %v", where, tile.err)
	}
	module, err := def.New(tile.common, tile.config)
	if err != nil {
		t.Errorf("%s: %s: %v", where, tile.name, err)
	}
	known := keysOf(config.Common{})
	for _, f := range def.Meta.Fields {
		known[f.Key] = true
	}
	var cfg map[string]any
	if err := json.Unmarshal(tile.config, &cfg); err != nil {
		t.Fatal(err)
	}
	for key := range cfg {
		if !known[key] {
			t.Errorf("%s: %s has no setting %q", where, tile.name, key)
		}
	}
	// The table of the module says what a setting left out means: try that, too.
	for _, f := range def.Meta.Fields {
		if _, set := cfg[f.Key]; set || f.Default == nil || unset[tile.name+"."+f.Key] != "" {
			continue
		}
		cfg[f.Key] = f.Default
		raw, err := json.Marshal(cfg)
		if err != nil {
			t.Fatal(err)
		}
		if with, err := def.New(tile.common, raw); err != nil || !reflect.DeepEqual(with, module) {
			t.Errorf("%s: without %q %s does not do what its default %v does (%v): say so in unset", where, f.Key, tile.name, f.Default, err)
		}
		delete(cfg, f.Key)
	}
}

// docPages are the repository's Markdown files whose path begins with prefix.
func docPages(t *testing.T, prefix string) []string {
	t.Helper()
	root := os.DirFS(filepath.Join("..", ".."))
	pages, err := fs.Glob(root, "*.md")
	if err != nil {
		t.Fatal(err)
	}
	for _, dir := range []string{"docs", "deploy"} {
		err := fs.WalkDir(root, dir, func(file string, _ fs.DirEntry, err error) error {
			if path.Ext(file) == ".md" {
				pages = append(pages, file)
			}
			return err
		})
		if err != nil {
			t.Fatal(err)
		}
	}
	return slices.DeleteFunc(pages, func(p string) bool { return !strings.HasPrefix(p, prefix) })
}

var (
	codeRE    = regexp.MustCompile("(?s)\n[ \t]*```.*?\n[ \t]*```|`[^`\n]+`")
	linkRE    = regexp.MustCompile(`\]\(<?([^)\s>]+)>?[^)]*\)|(?m:^\[[^\]]+\]:\s*(\S+))|(?:src|href|srcset)="([^"\s]+)`)
	headingRE = regexp.MustCompile(`(?m)^#{1,6} +(.+?) *#*$`)
	anchorRE  = regexp.MustCompile(`<[a-z]+ [^>]*(?:id|name)="([^"]+)"`)
)

// Every link and picture of the documentation leads to a file that exists, and its #anchor
// to a heading in it. Links to the web are not checked.
func TestDocsLinks(t *testing.T) {
	for _, page := range docPages(t, "") {
		text := codeRE.ReplaceAllString(readDoc(t, page), "")
		for _, m := range linkRE.FindAllStringSubmatch(text, -1) {
			link := cmp.Or(m[1], m[2], m[3])
			if strings.Contains(link, ":") { // https://, mailto:
				continue
			}
			file, anchor, _ := strings.Cut(link, "#")
			target := page
			if file != "" {
				target = path.Join(path.Dir(page), file)
			}
			if _, err := os.Stat(filepath.Join("..", "..", filepath.FromSlash(target))); err != nil {
				t.Errorf("%s: %s: there is no %s", page, link, target)
			} else if anchor != "" && path.Ext(target) == ".md" && !anchorsOf(readDoc(t, target))[anchor] {
				t.Errorf("%s: %s: %s has no such heading", page, link, target)
			}
		}
	}
}

// anchorsOf are the names GitHub gives the headings of a page, and the anchors set by hand.
func anchorsOf(text string) map[string]bool {
	anchors := map[string]bool{}
	for _, m := range anchorRE.FindAllStringSubmatch(text, -1) {
		anchors[m[1]] = true
	}
	fences := regexp.MustCompile("(?s)\n[ \t]*```.*?\n[ \t]*```")
	seen := map[string]int{}
	for _, m := range headingRE.FindAllStringSubmatch(fences.ReplaceAllString(text, ""), -1) {
		title := regexp.MustCompile(`\]\([^)]*\)|<[^>]+>`).ReplaceAllString(m[1], "")
		name := strings.Map(func(r rune) rune {
			switch {
			case unicode.IsLetter(r), unicode.IsDigit(r), r == '-', r == '_':
				return unicode.ToLower(r)
			case r == ' ':
				return '-'
			}
			return -1
		}, title)
		if n := seen[name]; n > 0 {
			anchors[fmt.Sprintf("%s-%d", name, n)] = true
		} else {
			anchors[name] = true
		}
		seen[name]++
	}
	return anchors
}

// GitHub writes a heading in lower case, drops punctuation, turns spaces into hyphens and
// numbers the ones that come twice.
func TestAnchorsOf(t *testing.T) {
	got := anchorsOf("# Text & notes\n## Text & notes\n### The `12.48″` panel, [really](x.md)\n```\n# no heading\n```\n<a id=\"own\"></a>\n")
	want := map[string]bool{"text--notes": true, "text--notes-1": true, "the-1248-panel-really": true, "own": true}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("%v", got)
	}
}
