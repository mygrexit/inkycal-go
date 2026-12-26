package builder

import (
	"net/http/httptest"
	"os"
	"os/signal"
	"testing"
	"time"

	"inkycal/internal/app"
)

// TestDemo serves the builder on the gallery's sample data and its day, until it is
// interrupted: the pictures in docs/images are taken of it (make pictures). It needs
// INKYCAL_DEMO, the settings file to edit.
func TestDemo(t *testing.T) {
	path := os.Getenv("INKYCAL_DEMO")
	if path == "" {
		t.Skip("INKYCAL_DEMO is not set")
	}
	g := newGallery(t)
	s, err := New(Config{SettingsPath: path, StateDir: t.TempDir(), Registry: app.Registry, Catalog: app.Catalog})
	if err != nil {
		t.Fatal(err)
	}
	s.cached, s.live, s.now = g.fetch, g.fetch, func() time.Time { return g.now }
	srv := httptest.NewServer(s.Handler())
	defer srv.Close()
	t.Logf("open %s/#token=%s", srv.URL, s.Token())
	stop := make(chan os.Signal, 1)
	signal.Notify(stop, os.Interrupt)
	<-stop
}
