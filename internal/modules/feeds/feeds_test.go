package feeds

import (
	"encoding/json"
	"fmt"
	"net/http"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/mmcdole/gofeed"

	"inkycal/internal/fetch/fetchtest"
	"inkycal/internal/modules"
	"inkycal/internal/modules/modulestest"
	"inkycal/internal/problem"
	"inkycal/internal/render"
	"inkycal/internal/testkit"
)

const testRSS = `<?xml version="1.0" encoding="UTF-8"?>
<rss version="2.0"><channel><title>Test</title>
<item><title>Eins</title><description>&lt;p&gt;Erster &amp;amp; bester&lt;/p&gt;</description></item>
<item><title>Zwei</title><description>Zweiter Text
mit Umbruch</description></item>
<item><title>Ohne Beschreibung</title></item>
</channel></rss>`

const testAtom = `<?xml version="1.0" encoding="UTF-8"?>
<feed xmlns="http://www.w3.org/2005/Atom"><title>A</title>
<entry><title>Atom-Titel</title><summary>Kurzfassung</summary><id>1</id><updated>2026-10-10T00:00:00Z</updated></entry>
</feed>`

func TestEntry(t *testing.T) {
	cases := []struct {
		title, desc string
		want        item
	}{
		{"Eins", "<p>Erster &amp; bester</p>", item{"Eins", "Erster & bester", "Feed"}},
		{"Zwei", "Zweiter Text\nmit Umbruch", item{"Zwei", "Zweiter Text mit Umbruch", "Feed"}},
		{" Drei ", "&lt;b&gt; bleibt Text", item{"Drei", "<b> bleibt Text", "Feed"}},
	}
	for _, c := range cases {
		if got := entry(c.title, c.desc, " Feed "); got != c.want {
			t.Errorf("entry(%q, %q) = %+v, want %+v", c.title, c.desc, got, c.want)
		}
	}
}

func TestEntriesFromRSSAndAtom(t *testing.T) {
	p := gofeed.NewParser()
	rss, err := p.ParseString(testRSS)
	if err != nil {
		t.Fatal(err)
	}
	want := []item{{"Eins", "Erster & bester", "Test"}, {"Zwei", "Zweiter Text mit Umbruch", "Test"}}
	if got := entriesFromFeed(rss); !slices.Equal(got, want) {
		t.Errorf("rss entries = %+v, want %+v", got, want)
	}
	atom, err := p.ParseString(testAtom)
	if err != nil {
		t.Fatal(err)
	}
	if got := entriesFromFeed(atom); !slices.Equal(got, []item{{"Atom-Titel", "Kurzfassung", "A"}}) {
		t.Errorf("atom entries = %+v", got)
	}
}

// Many feeds send the full text and no summary (GitHub releases, Reddit).
func TestEntriesWithoutSummaryShowTheirContent(t *testing.T) {
	for name, src := range map[string]string{
		"atom": `<feed xmlns="http://www.w3.org/2005/Atom"><title>A</title>
			<entry><title>v1.27</title><content type="html">&lt;p&gt;Faster maps.&lt;/p&gt;</content></entry></feed>`,
		"rss": `<rss version="2.0" xmlns:content="http://purl.org/rss/1.0/modules/content/"><channel><title>A</title>
			<item><title>v1.27</title><content:encoded><![CDATA[<p>Faster maps.</p>]]></content:encoded></item></channel></rss>`,
	} {
		f, err := gofeed.NewParser().ParseString(src)
		if err != nil {
			t.Fatal(err)
		}
		if got := entriesFromFeed(f); !slices.Equal(got, []item{{"v1.27", "Faster maps.", "A"}}) {
			t.Errorf("%s: %+v", name, got)
		}
	}
}

// gofeed hands on titles in CDATA and HTML titles as HTML.
func TestTitleIsPlainText(t *testing.T) {
	for title, want := range map[string]string{
		`<title><![CDATA[Trump&#8217;s tariffs &amp; trade]]></title>`:               "Trump’s tariffs & trade",
		`<title type="html">AT&amp;amp;T &lt;b class="x"&gt;rises&lt;/b&gt;</title>`: "AT&T rises",
		`<title>Using &lt;canvas&gt;, a &lt; b</title>`:                              "Using <canvas>, a < b",
	} {
		f, err := gofeed.NewParser().ParseString(`<feed xmlns="http://www.w3.org/2005/Atom"><title>R &amp;amp; D</title>
			<entry>` + title + `<summary>s</summary></entry></feed>`)
		if err != nil {
			t.Fatal(err)
		}
		if got := entriesFromFeed(f); !slices.Equal(got, []item{{want, "s", "R & D"}}) {
			t.Errorf("%s: %+v", title, got)
		}
	}
}

func TestFetchEntriesSkipsBrokenFeed(t *testing.T) {
	fc := fetchtest.Client(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/ok.xml":
			testkit.Reply(w, testRSS)
		case "/garbage.xml":
			testkit.Reply(w, "this is not xml")
		default:
			http.NotFound(w, r)
		}
	}))
	entries, stale, err := fetchEntries(t.Context(), fc, []string{"https://example.com/missing.xml", "https://example.com/garbage.xml", "https://example.com/ok.xml"})
	if err != nil {
		t.Fatal(err)
	}
	if stale || len(entries) != 2 {
		t.Errorf("entries = %+v, stale = %v", entries, stale)
	}
	if _, _, err := fetchEntries(t.Context(), fc, []string{"https://example.com/missing.xml"}); err == nil {
		t.Error("all feeds failing not reported")
	}
}

func TestLayout(t *testing.T) {
	c := render.NewCanvas(460, 100, render.FontDefault, 14)
	m := newMetrics(c, 14)
	short := []item{{"A", "a", "X"}, {"B", "b", "X"}, {"C", "c", "X"}, {"D", "d", "X"}}
	blocks, used := layout(c, short, m, c.H)
	if used != len(blocks) || used == 0 || used == len(short) {
		t.Errorf("blocks %d, used %d", len(blocks), used)
	}
	for _, b := range blocks {
		if b.Source != "" {
			t.Errorf("source shown for a single feed: %+v", b)
		}
		if bottom := b.Y + (len(b.Head)+len(b.Summary)-1)*m.step + m.desc; bottom > c.H {
			t.Errorf("block %+v below the canvas", b)
		}
	}
	long := strings.Repeat("wort ", 200)
	blocks, _ = layout(c, []item{{long, long, "X"}, {"B", "b", "Y"}}, m, c.H)
	if len(blocks) == 0 || len(blocks[0].Head) > 2 || len(blocks[0].Summary) > m.maxSummary {
		t.Fatalf("long item not clipped: %+v", blocks)
	}
	if !strings.HasSuffix(blocks[0].Head[1], "…") || blocks[0].Source == "" {
		t.Errorf("clip marker or source missing: %+v", blocks[0])
	}
	for _, l := range blocks[0].Head {
		if c.Advance(l, m.head) > c.W {
			t.Errorf("headline overflows: %q", l)
		}
	}
	for _, l := range blocks[0].Summary {
		if c.Advance(l, m.sum) > c.W {
			t.Errorf("line overflows: %q", l)
		}
	}
}

// On a tile with room for one headline, the headline says more than "+ 5 more".
func TestSmallTileShowsAHeadline(t *testing.T) {
	picture := func(h int, title string) string {
		c := render.NewCanvas(300, h, render.FontDefault, 14)
		draw(c, slices.Insert(slices.Repeat([]item{{Title: "B", Summary: "b"}}, 5), 0, item{Title: title, Summary: "Kurz"}), 14, "en")
		return string(c.Black.Pix)
	}
	for _, h := range []int{40, 50, 60} {
		long := "Bahnstreik ab Donnerstag: Was Pendler jetzt wissen "
		if picture(h, long+"müssen") == picture(h, long+"sollten") {
			t.Errorf("300x%d: the headline is not shown", h)
		}
	}
}

func TestArrange(t *testing.T) {
	common := modulestest.Common(t, `{"size":[480,120],"padding_x":10,"padding_y":10,"fontsize":14}`)
	in := []item{{Title: "1"}, {Title: "2"}, {Title: "3"}, {Title: "4"}, {Title: "5"}, {Title: "6"}}
	for cfg, shuffle := range map[string]bool{
		`{"feed_urls":"http://x/feed","shuffle_feeds":false}`: false,
		`{"feed_urls":"http://x/feed"}`:                       true, // the default
	} {
		m, err := Def.New(common, json.RawMessage(cfg))
		if err != nil {
			t.Fatal(err)
		}
		moved := false
		for range 20 { // one shuffle in 720 keeps the order
			got := slices.Clone(in)
			m.(*Module).arrange(got)
			moved = moved || !slices.Equal(got, in)
			slices.SortFunc(got, func(a, b item) int { return strings.Compare(a.Title, b.Title) })
			if !slices.Equal(got, in) {
				t.Errorf("%s: entries lost or doubled: %+v", cfg, got)
			}
		}
		if moved != shuffle {
			t.Errorf("%s: order changed: %v, want %v", cfg, moved, shuffle)
		}
	}
}

func TestGenerate(t *testing.T) {
	fc := fetchtest.Client(t, testkit.Answer(testRSS))
	common := modulestest.Common(t, `{"size":[480,120],"padding_x":10,"padding_y":10,"fontsize":14,"language":"en"}`)
	m, err := Def.New(common, json.RawMessage(`{"feed_urls":"https://example.com/a.xml, https://example.com/b.xml","shuffle_feeds":false}`))
	if err != nil {
		t.Fatal(err)
	}
	env := &modules.Env{Now: time.Now(), Loc: time.UTC, Fetch: fc}
	c, err := m.Generate(t.Context(), env)
	if err != nil {
		t.Fatal(err)
	}
	if c.W != 460 || c.H != 100 {
		t.Fatalf("canvas = %dx%d", c.W, c.H)
	}
	if black, _ := modulestest.InkIn(c, 0, 0, c.W, c.H); !black {
		t.Error("no feed text drawn")
	}
}

func TestNewRequiresURLs(t *testing.T) {
	common := modulestest.Common(t, `{"size":[480,120],"padding_x":10,"padding_y":10,"fontsize":14}`)
	if _, err := Def.New(common, json.RawMessage(`{"feed_urls":""}`)); err == nil {
		t.Error("empty feed_urls accepted")
	}
}

func TestPictures(t *testing.T) {
	picture := modulestest.Pictures(t)
	items := []item{
		{"Bahnstreik ab Donnerstag: Was Pendler jetzt wissen müssen", "Die GDL hat einen 48-stündigen Streik im Personen- und Güterverkehr angekündigt. Die Bahn will einen Notfahrplan anbieten, rechnet aber mit massiven Ausfällen im Fern- und Regionalverkehr.", "tagesschau.de"},
		{"Herbstferien: Stau-Prognose für das Wochenende", "Der ADAC erwartet volle Autobahnen vor allem in Richtung Süden.", "ADAC"},
		{"Neue Kita in der Südstadt eröffnet", "Nach zwei Jahren Bauzeit bietet die Einrichtung Platz für 90 Kinder in sechs Gruppen.", "Stadtanzeiger"},
		{"Wetter: Erster Nachtfrost in den Höhenlagen", "In der Nacht zum Freitag kann es in den Mittelgebirgen bis minus zwei Grad kalt werden.", "tagesschau.de"},
		{"Fußball: Heimsieg im Derby", "Mit 2:1 setzte sich die Heimmannschaft vor ausverkauftem Haus durch.", "Stadtanzeiger"},
		{"Bibliothek verlängert Öffnungszeiten", "Ab November ist die Stadtbibliothek auch samstags bis 18 Uhr geöffnet.", "Stadtanzeiger"},
	}
	for _, size := range [][2]int{{904, 140}, {904, 600}} {
		c := render.NewCanvas(size[0], size[1], render.FontDefault, 22)
		draw(c, slices.Clone(items), 22, "de")
		picture(fmt.Sprintf("%dx%d", size[0], size[1]), c)
	}
	c := render.NewCanvas(440, 300, render.FontDefault, 20)
	draw(c, items[:3], 20, "en")
	picture("440x300", c)
}

func TestEntryTagSpacing(t *testing.T) {
	for in, want := range map[string]string{
		"<p>Erster Satz.</p><p>Zweiter Satz.</p>": "Erster Satz. Zweiter Satz.",
		"Zeile1<br/>Zeile2":                       "Zeile1 Zeile2",
		"Die <b>B</b>undesregierung":              "Die Bundesregierung",
		"CO<sub>2</sub>-Preis":                    "CO2-Preis",
	} {
		if got := entry("t", in, "").Summary; got != want {
			t.Errorf("%q → %q, want %q", in, got, want)
		}
	}
}

// A feed's address can carry a token; an answer that is no feed must not put it in the log.
func TestUnreadableFeedKeepsItsAddressSecret(t *testing.T) {
	fc := fetchtest.Client(t, testkit.Answer("<html><body>Please log in</body></html>"))
	_, _, err := fetchEntries(t.Context(), fc, []string{"https://example.com/rss?token=SECRET"})
	if err == nil || strings.Contains(err.Error(), "SECRET") {
		t.Errorf("err = %v, want one without the token", err)
	}
}

// A web page in place of the feed (a login page, the address of the site itself) gets advice
// on the panel and in the builder.
func TestAnswerThatIsNoFeedIsABadResponse(t *testing.T) {
	fc := fetchtest.Client(t, testkit.Answer("<html><body>Please log in</body></html>"))
	_, _, err := fetchEntries(t.Context(), fc, []string{"https://example.com/rss"})
	if got := problem.Classify(err); got != problem.BadResponse {
		t.Errorf("%v is %v, want %v", err, got, problem.BadResponse)
	}
}

// The login page of a public Wi-Fi must not take the place of the last good copy, which
// is shown when the next update finds the service down.
func TestLoginPageDoesNotReplaceTheFeed(t *testing.T) {
	const feed = `<rss version="2.0"><channel><title>N</title><item><title>A</title><description>b</description></item></channel></rss>`
	fc := fetchtest.Client(t, fetchtest.Answers(feed, "<html>Please log in</html>"))
	load := func() (int, bool, error) {
		items, stale, err := fetchEntries(t.Context(), fc, []string{"https://example.com/rss"})
		return len(items), stale, err
	}
	if n, stale, err := load(); n != 1 || stale || err != nil {
		t.Fatalf("%d entries, stale %v, %v", n, stale, err)
	}
	if _, _, err := load(); problem.Classify(err) != problem.BadResponse {
		t.Errorf("login page: %v", err)
	}
	if n, stale, err := load(); n != 1 || !stale || err != nil {
		t.Errorf("service down: %d entries, stale %v, %v; want the last good copy", n, stale, err)
	}
}
