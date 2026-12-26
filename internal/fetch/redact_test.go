package fetch

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"inkycal/internal/testkit"
)

func TestRedactHidesAPIKey(t *testing.T) {
	if got := Redact("https://api.x/weather?appid=SECRET"); strings.Contains(got, "SECRET") {
		t.Errorf("key leaked: %s", got)
	}
}

func TestNetworkErrorDoesNotLeakKey(t *testing.T) {
	srv := httptest.NewServer(http.NotFoundHandler())
	srv.Close()
	c := New("")
	c.Attempts = 1
	_, err := c.Get(t.Context(), srv.URL+"/w?appid=SECRET", nil)
	if err == nil || strings.Contains(err.Error(), "SECRET") {
		t.Fatalf("error leaks key or is nil: %v", err)
	}
}

// Private calendar addresses carry their secret in the path, not the query.
func TestRedactHidesPathTokens(t *testing.T) {
	cases := map[string]string{
		"https://calendar.google.com/calendar/ical/me%40gmail.com/private-0a1b2c3d4e5f6a7b8c9d/basic.ics":   "https://calendar.google.com/calendar/ical/me%40gmail.com/private-…/basic.ics",
		"webcal://p52-caldav.icloud.com/published/2/MTIzNDU2Nzg5MDEyMzQ1Njc4OTBhYmNkZWZn":                   "webcal://p52-caldav.icloud.com/published/2/…",
		"https://outlook.office365.com/owa/calendar/abc@x.de/8f2e9c71d4a54b6f9e3a1c0d2b7e8f90/calendar.ics": "https://outlook.office365.com/owa/calendar/abc@x.de/…/calendar.ics",
		"https://api.x/weather?appid=SECRET":                             "https://api.x/weather?…",
		"https://api.open-meteo.com/v1/forecast":                         "https://api.open-meteo.com/v1/forecast",
		"https://example.com/family/calendar.ics":                        "https://example.com/family/calendar.ics",
		"https://cal.example/feeds/8f2e9c71d4a54b6f9e3a1c0d2b7e8f90.ics": "https://cal.example/feeds/….ics",
		"https://anna:PASSWORD@cloud.example/family.ics":                 "https://…@cloud.example/family.ics",
		"https://anna:P@SS@cloud.example":                                "https://…@cloud.example",

		// Nextcloud: 16 characters, not always with a digit among them
		"https://cloud.example/remote.php/dav/public-calendars/LQZyByYkFAqeBcpN?export": "https://cloud.example/remote.php/dav/public-calendars/…?…",
		"https://cloud.example/feed/LQZy2yYk7AqeBcpN.ics":                               "https://cloud.example/feed/….ics",
	}
	for in, want := range cases {
		if got := Redact(in); got != want {
			t.Errorf("Redact(%s)\n got %s\nwant %s", in, got, want)
		}
	}
	msg := `calendar 1: GET https://calendar.google.com/calendar/ical/x/private-0a1b2c3d4e5f/basic.ics: HTTP 404; also "https://a.b/c?key=SECRET"`
	if got := RedactText(msg); strings.Contains(got, "0a1b2c3d4e5f") || strings.Contains(got, "SECRET") || !strings.Contains(got, "HTTP 404") {
		t.Errorf("RedactText: %s", got)
	}
	for _, msg := range []string{
		"GET webcal://p52-caldav.icloud.com/published/2/MTIzNDU2Nzg5MDEyMzQ1Njc4OTBhYmNkZWZn: HTTP 404", // token before ':'
		"GET HTTPS://api.x/w?appid=SECRET: HTTP 401",                                                    // upper-case scheme
		"bad path /data/2.5/weather?appid=SECRET",                                                       // no scheme at all
		"GET https://anna:SECRET@cloud.example/family.ics: HTTP 404",
	} {
		if got := RedactText(msg); strings.Contains(got, "SECRET") || strings.Contains(got, "MTIzNDU2") {
			t.Errorf("RedactText(%q) = %q", msg, got)
		}
	}
}

// A URL that does not even parse must not reach the log with its key.
func TestBadURLDoesNotLeakKey(t *testing.T) {
	c := New("")
	c.Attempts = 1
	_, err := c.Get(t.Context(), "https://api.x/w?appid=SECRET\n", nil)
	if err == nil || strings.Contains(err.Error(), "SECRET") {
		t.Fatalf("error leaks key or is nil: %v", err)
	}
}

// Many servers repeat the address they were asked for on their error page, and with it the
// secret of a private calendar or the API key.
func TestErrorPageDoesNotShowTheSecrets(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusNotFound)
		testkit.Reply(w, fmt.Sprintf("<h1>Not Found</h1>%s with %s was not found", r.URL, r.Header.Get("Authorization")))
	}))
	defer srv.Close()
	header := http.Header{"Authorization": {"Bearer secret-4"}}
	_, err := newTestClient(t).Get(t.Context(), srv.URL+"/ical/private-secret1/public-calendars/secret2.ics?lang=de&key=secret%2F3", header)
	if err == nil {
		t.Fatal("no error")
	}
	for _, msg := range []string{err.Error(), RedactText(err.Error())} {
		if strings.Contains(msg, "secret") {
			t.Errorf("a secret in the error: %s", msg)
		}
	}
	if msg := RedactText(err.Error()); strings.Contains(msg, "……") {
		t.Errorf("hidden twice: %s", msg)
	}
	if !strings.Contains(err.Error(), "Not Found") || !strings.Contains(err.Error(), "lang=de") {
		t.Errorf("the page is not in the error: %v", err)
	}
}
