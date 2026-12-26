package fetch

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
	"time"

	"inkycal/internal/testkit"
)

// With FreshFor a young cached copy is served without a request (the builder's
// live preview must not hammer calendars and weather APIs while you drag).
func TestFreshForServesYoungCacheWithoutRequest(t *testing.T) {
	var hits atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits.Add(1)
		testkit.Reply(w, "body")
	}))
	defer srv.Close()
	c := New(t.TempDir())
	c.FreshFor = time.Hour
	for i := range 3 {
		res, err := c.Get(t.Context(), srv.URL, nil)
		if err != nil || string(res.Body) != "body" || res.Stale {
			t.Fatalf("get %d: %q stale=%v err=%v", i, res.Body, res.Stale, err)
		}
	}
	if n := hits.Load(); n != 1 {
		t.Errorf("%d requests, want 1", n)
	}
	// A copy that cannot be read is no answer.
	refuse := errors.New("unreadable")
	if _, err := c.GetParsed(t.Context(), srv.URL, nil, func([]byte) error { return refuse }); !errors.Is(err, refuse) {
		t.Error(err)
	}
	if n := hits.Swap(1); n != 2 {
		t.Errorf("unreadable copy: %d requests, want 2", n)
	}
	// Without FreshFor every Get goes out, as on the device.
	c.FreshFor = 0
	if _, err := c.Get(t.Context(), srv.URL, nil); err != nil {
		t.Fatal(err)
	}
	if n := hits.Load(); n != 2 {
		t.Errorf("FreshFor 0: %d requests, want 2", n)
	}
}
