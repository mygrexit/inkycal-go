// Package fetchtest points a fetch.Client at a local test server.
package fetchtest

import (
	"net/http"
	"net/http/httptest"
	"net/url"
	"sync/atomic"
	"testing"
	"time"

	"inkycal/internal/fetch"
	"inkycal/internal/testkit"
)

// Rewrite sends every request (api.openweathermap.org, api.todoist.com, …) to Target,
// keeping its path and query, so tests serve the real paths.
type Rewrite struct{ Target *url.URL }

func (t Rewrite) RoundTrip(r *http.Request) (*http.Response, error) {
	r2 := r.Clone(r.Context())
	r2.URL.Scheme = t.Target.Scheme
	r2.URL.Host = t.Target.Host
	r2.Host = t.Target.Host
	return http.DefaultTransport.RoundTrip(r2)
}

// Answers sends one body after the other, each once, and then says that the service is down.
func Answers(bodies ...string) http.HandlerFunc {
	var next atomic.Int32
	return func(w http.ResponseWriter, _ *http.Request) {
		i := int(next.Add(1)) - 1
		if i >= len(bodies) {
			http.Error(w, "down", http.StatusServiceUnavailable)
			return
		}
		testkit.Reply(w, bodies[i])
	}
}

// Client is a fetch.Client whose requests all go to a test server serving h: one
// attempt each, its cache in a temporary directory.
func Client(t testing.TB, h http.Handler) *fetch.Client {
	t.Helper()
	srv := httptest.NewServer(h)
	t.Cleanup(srv.Close)
	target, err := url.Parse(srv.URL)
	if err != nil {
		t.Fatal(err)
	}
	fc := fetch.New(t.TempDir())
	fc.HTTP = &http.Client{Transport: Rewrite{Target: target}, Timeout: 10 * time.Second}
	fc.Attempts = 1
	return fc
}
