package fetch

import (
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"inkycal/internal/testkit"
)

// A POST goes the same way as a GET: retried on 5xx, and when the server stays down
// the last answer to the same body comes from the cache.
func TestPostRetriesAndFallsBackToCache(t *testing.T) {
	var down bool
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, err := io.ReadAll(r.Body)
		if err != nil {
			t.Error(err)
		}
		if r.Method != http.MethodPost || r.Header.Get("Content-Type") != "application/json" {
			t.Errorf("%s %q", r.Method, r.Header.Get("Content-Type"))
		}
		if down {
			w.WriteHeader(http.StatusBadGateway)
			return
		}
		testkit.Reply(w, "echo "+string(body))
	}))
	defer srv.Close()
	c := New(t.TempDir())
	c.Backoff = time.Millisecond
	h := http.Header{"Content-Type": {"application/json"}}
	post := func(body string) (answer string, stale bool, err error) {
		stale, err = c.Post(t.Context(), srv.URL, h, []byte(body), func(b []byte) error {
			answer = string(b)
			return nil
		})
		return answer, stale, err
	}
	if answer, _, err := post(`["a"]`); err != nil || answer != `echo ["a"]` {
		t.Fatalf("%q %v", answer, err)
	}
	down = true
	if answer, stale, err := post(`["a"]`); err != nil || !stale || answer != `echo ["a"]` {
		t.Errorf("down: %q stale=%v %v, want the cached answer", answer, stale, err)
	}
	// another body is another request: nothing cached for it
	if _, _, err := post(`["b"]`); err == nil {
		t.Error("a different body was served from the cache")
	} else if se, ok := errors.AsType[*StatusError](err); !ok || !strings.HasPrefix(se.Error(), "POST ") {
		t.Errorf("err %v, want a POST status error", err)
	}
}
