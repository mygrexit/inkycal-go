package builder

import (
	"context"
	"encoding/json"
	"net/http"
	"strings"
	"testing"
	"time"

	"inkycal/internal/fetch/fetchtest"
	"inkycal/internal/testkit"
)

func TestGeocode(t *testing.T) {
	var gotQuery string
	s, _ := newTestServer(t, gridSettings)
	s.cached = fetchtest.Client(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotQuery = r.URL.RawQuery
		testkit.Reply(w, `{"results":[{"name":"Berlin","latitude":52.52,"longitude":13.41,"country":"Deutschland","country_code":"DE","admin1":"Berlin"},
			{"name":"Berlin","latitude":44.47,"longitude":-71.18,"country":"United States","country_code":"US","admin1":"New Hampshire"}]}`)
	}))
	rec := do(t, s, "GET", "/api/geocode?q=Berlin&lang=de", "", true)
	var places []struct {
		Name     string  `json:"name"`
		Label    string  `json:"label"`
		Location string  `json:"location"`
		Lat      float64 `json:"latitude"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &places); err != nil || len(places) != 2 {
		t.Fatalf("%v %s", err, rec.Body)
	}
	if places[0].Label != "Berlin, Berlin, Deutschland" || places[0].Location != "Berlin,DE" || places[0].Lat != 52.52 {
		t.Errorf("place %+v", places[0])
	}
	if !strings.Contains(gotQuery, "name=Berlin") || !strings.Contains(gotQuery, "language=de") {
		t.Errorf("query %s", gotQuery)
	}
	if rec := do(t, s, "GET", "/api/geocode?q=", "", true); rec.Code != http.StatusBadRequest {
		t.Errorf("empty query: %d", rec.Code)
	}
}

type roundTrip func(*http.Request) (*http.Response, error)

func (f roundTrip) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

// A place search that gets no answer ends after lookupTimeout, retries included.
func TestGeocodeGivesUp(t *testing.T) {
	s, _ := newTestServer(t, gridSettings)
	s.cached.Attempts = 1
	s.cached.HTTP.Transport = roundTrip(func(r *http.Request) (*http.Response, error) {
		if at, ok := r.Context().Deadline(); !ok || time.Until(at) > lookupTimeout {
			t.Errorf("deadline in %v, want at most %v", time.Until(at), lookupTimeout)
		}
		return nil, context.DeadlineExceeded
	})
	if rec := do(t, s, "GET", "/api/geocode?q=Berlin", "", true); rec.Code != http.StatusBadGateway || strings.Contains(rec.Body.String(), "http") {
		t.Errorf("%d %s", rec.Code, rec.Body)
	}
}
