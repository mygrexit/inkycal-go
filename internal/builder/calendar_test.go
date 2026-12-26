package builder

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"inkycal/internal/testkit"
)

func TestCalendarTest(t *testing.T) {
	ics := "BEGIN:VCALENDAR\r\nBEGIN:VEVENT\r\nUID:1\r\nDTSTART:" + time.Now().Add(48*time.Hour).UTC().Format("20060102T150405Z") +
		"\r\nDTEND:" + time.Now().Add(49*time.Hour).UTC().Format("20060102T150405Z") + "\r\nSUMMARY:Elternabend\r\nEND:VEVENT\r\nEND:VCALENDAR\r\n"
	down := false
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if down {
			http.Error(w, "down", http.StatusServiceUnavailable)
			return
		}
		switch r.URL.Path {
		case "/good.ics":
			testkit.Reply(w, ics)
		case "/login":
			testkit.Reply(w, "<html><body>Please sign in</body></html>")
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()
	s, _ := newTestServer(t, gridSettings)
	check := func(path string) (res struct {
		OK     bool `json:"ok"`
		Events int  `json:"events"`
		Next   []struct{ Date, Title string }
		Error  string `json:"error"`
		Hint   string `json:"hint"`
	}, body string) {
		rec := do(t, s, "POST", "/api/test-calendar", `{"url":"`+srv.URL+path+`"}`, true)
		if err := json.Unmarshal(rec.Body.Bytes(), &res); err != nil {
			t.Fatalf("%v: %s", err, rec.Body)
		}
		return res, rec.Body.String()
	}
	if r, b := check("/good.ics?token=SECRET"); !r.OK || r.Events != 1 || len(r.Next) != 1 || r.Next[0].Title != "Elternabend" {
		t.Errorf("good: %s", b)
	}
	if r, b := check("/login?token=SECRET"); r.OK || !strings.Contains(r.Hint, "login page") || strings.Contains(b, "SECRET") {
		t.Errorf("login page: %s", b)
	}
	if r, b := check("/gone.ics"); r.OK || !strings.Contains(r.Hint, "not found") {
		t.Errorf("404: %s", b)
	}
	// it worked before, now the server is down: the cached copy must not count
	down = true
	s.live.Backoff = time.Millisecond
	if r, b := check("/good.ics?token=SECRET"); r.OK || !strings.Contains(r.Error, "503") {
		t.Errorf("server down: %s", b)
	}
	rec := do(t, s, "GET", "/api/catalog", "", true)
	if !strings.Contains(rec.Body.String(), `"guides"`) || !strings.Contains(rec.Body.String(), "Google") {
		t.Error("catalog has no calendar guides")
	}
}
