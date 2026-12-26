package fetch

import (
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"inkycal/internal/testkit"
)

func newTestClient(t *testing.T) *Client {
	c := New(t.TempDir())
	c.Backoff = time.Millisecond
	return c
}

func TestGetSuccessAndCacheFallback(t *testing.T) {
	srv := httptest.NewServer(testkit.Answer("hello"))
	c := newTestClient(t)
	res, err := c.Get(t.Context(), srv.URL+"/x", nil)
	if err != nil || string(res.Body) != "hello" || res.Stale {
		t.Fatalf("first get: %q %v %v", res.Body, res.Stale, err)
	}
	srv.Close() // network gone
	res, err = c.Get(t.Context(), srv.URL+"/x", nil)
	if err != nil || string(res.Body) != "hello" || !res.Stale {
		t.Fatalf("fallback: %q stale=%v err=%v", res.Body, res.Stale, err)
	}
}

func TestGetNoCacheReturnsError(t *testing.T) {
	srv := httptest.NewServer(http.NotFoundHandler())
	srv.Close()
	c := newTestClient(t)
	if _, err := c.Get(t.Context(), srv.URL, nil); err == nil {
		t.Fatal("expected error")
	}
}

func TestGet4xxIsNotRetriedAndIgnoresCache(t *testing.T) {
	var calls atomic.Int32
	status := http.StatusOK
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		w.WriteHeader(status)
		testkit.Reply(w, "body")
	}))
	defer srv.Close()
	c := newTestClient(t)
	if _, err := c.Get(t.Context(), srv.URL, nil); err != nil {
		t.Fatal(err)
	}
	status = http.StatusUnauthorized
	calls.Store(0)
	_, err := c.Get(t.Context(), srv.URL, nil)
	if se, ok := errors.AsType[*StatusError](err); !ok || se.Code != 401 {
		t.Fatalf("expected 401 StatusError, got %v", err)
	}
	if calls.Load() != 1 {
		t.Errorf("4xx retried: %d calls", calls.Load())
	}
}

func TestGetRetries5xx(t *testing.T) {
	var calls atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if calls.Add(1) < 3 {
			w.WriteHeader(http.StatusServiceUnavailable)
			return
		}
		testkit.Reply(w, "ok")
	}))
	defer srv.Close()
	c := newTestClient(t)
	res, err := c.Get(t.Context(), srv.URL, nil)
	if err != nil || string(res.Body) != "ok" || calls.Load() != 3 {
		t.Fatalf("got %q err=%v calls=%d", res.Body, err, calls.Load())
	}
}

func TestHeadersSentAndCacheKeyedByAuth(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		testkit.Reply(w, r.Header.Get("Authorization"))
	}))
	c := newTestClient(t)
	a := http.Header{"Authorization": {"Bearer A"}}
	b := http.Header{"Authorization": {"Bearer B"}}
	for _, header := range []http.Header{a, b} {
		if _, err := c.Get(t.Context(), srv.URL, header); err != nil {
			t.Fatal(err)
		}
	}
	srv.Close()
	if res, err := c.Get(t.Context(), srv.URL, a); err != nil || string(res.Body) != "Bearer A" {
		t.Errorf("cache mixed up tokens: %q %v", res.Body, err)
	}
}

func TestGetJSON(t *testing.T) {
	srv := httptest.NewServer(testkit.Answer(`{"temp": 21.5}`))
	defer srv.Close()
	var v struct {
		Temp float64 `json:"temp"`
	}
	stale, err := newTestClient(t).GetJSON(t.Context(), srv.URL, nil, &v)
	if err != nil || stale || v.Temp != 21.5 {
		t.Fatalf("%v %v %v", v, stale, err)
	}
}

// One answer with status 200 that is no JSON (maintenance page, Wi-Fi login) must not replace
// the good copy: it is what the panel shows at the next outage.
func TestUnreadableAnswerKeepsTheCachedOne(t *testing.T) {
	answer := `{"temp": 21.5}`
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { testkit.Reply(w, answer) }))
	defer srv.Close()
	c := newTestClient(t)
	get := func() (temp float64, stale bool, err error) {
		var v struct{ Temp float64 }
		stale, err = c.GetJSON(t.Context(), srv.URL, nil, &v)
		return v.Temp, stale, err
	}
	if temp, stale, err := get(); err != nil || stale || temp != 21.5 {
		t.Fatal(temp, stale, err)
	}
	for _, answer = range []string{"<html>We are down for maintenance</html>", `{"temp": "unknown"}`} {
		if _, _, err := get(); err == nil {
			t.Errorf("%s: no error", answer)
		}
	}
	srv.Close()
	if temp, stale, err := get(); err != nil || !stale || temp != 21.5 {
		t.Errorf("offline: temp %v, stale %v, err %v, want the last good answer", temp, stale, err)
	}
}

func TestUserAgentDefaultAndOverride(t *testing.T) {
	var got []string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		got = append(got, r.UserAgent())
	}))
	defer srv.Close()
	c := New("")
	for _, header := range []http.Header{nil, {"User-Agent": {"custom"}}} {
		if _, err := c.Get(t.Context(), srv.URL, header); err != nil {
			t.Fatal(err)
		}
	}
	if len(got) != 2 || got[0] != "inkycal-go" || got[1] != "custom" {
		t.Errorf("user agents %q", got)
	}
}

func TestPruneDropsOldEntriesOnly(t *testing.T) {
	dir := t.TempDir()
	c := New(dir)
	c.store("old", []byte("x"))
	c.store("new", []byte("y"))
	past := time.Now().Add(-30 * 24 * time.Hour)
	if err := os.Chtimes(filepath.Join(dir, "old"), past, past); err != nil {
		t.Fatal(err)
	}
	c.Prune(14 * 24 * time.Hour)
	if _, _, ok := c.load("old"); ok {
		t.Error("old entry kept")
	}
	if _, _, ok := c.load("new"); !ok {
		t.Error("fresh entry pruned")
	}
	New("").Prune(time.Hour) // no cache: no-op
}

// Half an answer is worse than none: a calendar cut at the limit would lose events
// without a word.
func TestTooLargeAnswerIsAnError(t *testing.T) {
	hits := 0
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits++
		_, _ = io.Copy(w, io.LimitReader(zeros{}, maxBody+1)) // the client may hang up first
	}))
	defer srv.Close()
	c := newTestClient(t)
	res, err := c.Get(t.Context(), srv.URL, nil)
	if err == nil {
		t.Fatalf("got %d bytes and no error", len(res.Body))
	}
	if hits != 1 {
		t.Errorf("downloaded %d times", hits)
	}
}

// The caller's own error comes back, so it can say what is wrong with the answer.
func TestGetParsed(t *testing.T) {
	answer := "good"
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { testkit.Reply(w, answer) }))
	defer srv.Close()
	c := newTestClient(t)
	errLogin := errors.New("a login page")
	get := func(path string) (got string, stale bool, err error) {
		stale, err = c.GetParsed(t.Context(), srv.URL+path, nil, func(body []byte) error {
			if strings.HasPrefix(string(body), "<html") {
				return errLogin
			}
			got = string(body)
			return nil
		})
		return got, stale, err
	}
	if got, stale, err := get("/"); got != "good" || stale || err != nil {
		t.Fatalf("%q stale=%v %v", got, stale, err)
	}
	answer = "<html>Welcome to the hotel"
	if got, _, err := get("/"); got != "" || !errors.Is(err, errLogin) {
		t.Errorf("login page: %q %v, want %v", got, err, errLogin)
	}
	if _, err := c.Get(t.Context(), srv.URL+"/x", nil); err != nil { // cached without a look at it
		t.Fatal(err)
	}
	srv.Close()
	if got, stale, err := get("/"); got != "good" || !stale || err != nil {
		t.Errorf("offline: %q stale=%v %v, want the last good answer", got, stale, err)
	}
	if got, _, err := get("/x"); got != "" || err == nil || errors.Is(err, errLogin) {
		t.Errorf("offline with an unreadable copy: %q %v, want the network's error", got, err)
	}
}

type zeros struct{}

func (zeros) Read(p []byte) (int, error) { clear(p); return len(p), nil }

func TestIsURL(t *testing.T) {
	for s, want := range map[string]bool{
		"https://a.org/x": true, "http://192.168.1.5/x": true, "Https://a.org": true, "HTTP://a.org": true,
		"/home/pi/a.txt": false, "a.txt": false, "": false, "ftp://a.org": false, "https:/a.org": false, "/x/http://a": false,
	} {
		if got := IsURL(s); got != want {
			t.Errorf("IsURL(%q) = %v", s, got)
		}
	}
}
