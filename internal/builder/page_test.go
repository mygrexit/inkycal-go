package builder

import (
	"net/http"
	"regexp"
	"testing"
)

// The style sheet sets the page in the panel's own fonts, which come from another package
// than the rest of the page.
func TestPageFilesAreServed(t *testing.T) {
	s, _ := newTestServer(t, gridSettings)
	css := do(t, s, "GET", "/style.css", "", false).Body.String()
	paths := []string{"/app.js", "/icon.svg", "/tiles/Weather.png", "/templates/family.png"}
	for _, m := range regexp.MustCompile(`url\("?([^")]+)"?\)`).FindAllStringSubmatch(css, -1) {
		paths = append(paths, "/"+m[1])
	}
	if len(paths) < 6 {
		t.Fatalf("no fonts found in style.css: %v", paths)
	}
	for _, p := range paths {
		if rec := do(t, s, "GET", p, "", false); rec.Code != http.StatusOK || rec.Body.Len() == 0 {
			t.Errorf("%s: %d", p, rec.Code)
		}
	}
}
