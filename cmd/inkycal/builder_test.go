package main

import (
	"bufio"
	"context"
	"errors"
	"io"
	"net"
	"net/http"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"inkycal/internal/config"
	"inkycal/internal/testkit"
)

// Without flags the builder edits the panel's settings.json when there is one, else
// ./settings.json, and keeps its state in the user cache directory.
func TestBuilderPaths(t *testing.T) {
	dir := t.TempDir()
	t.Chdir(dir)
	saved := config.SearchPaths
	t.Cleanup(func() { config.SearchPaths = saved })
	config.SearchPaths = []string{filepath.Join(dir, "boot", "settings.json")}
	t.Setenv("INKYCAL_SETTINGS_PATH", "")
	t.Setenv("XDG_CACHE_HOME", filepath.Join(dir, "cache"))

	sp, state := builderPaths("", "")
	if want := filepath.Join(dir, "settings.json"); sp != want {
		t.Errorf("no settings anywhere: %s, want %s", sp, want)
	}
	if want := filepath.Join(dir, "cache", "inkycal-builder"); state != want {
		t.Errorf("state dir %s, want %s", state, want)
	}

	panel := filepath.Join(dir, "panel.json")
	testkit.WriteFile(t, panel, "{}")
	t.Setenv("INKYCAL_SETTINGS_PATH", panel)
	if sp, _ := builderPaths("", ""); sp != panel {
		t.Errorf("panel settings: %s, want %s", sp, panel)
	}

	sp, state = builderPaths("rel.json", "/var/tmp/x")
	if sp != filepath.Join(dir, "rel.json") || state != "/var/tmp/x" {
		t.Errorf("explicit: %s %s", sp, state)
	}
}

// The builder prints a working address with its token, rejects requests without the
// token and stops cleanly when the context ends.
func TestServeBuilder(t *testing.T) {
	dir := t.TempDir()
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	pr, pw := io.Pipe()
	done := make(chan error, 1)
	go func() {
		err := serveBuilder(ctx, filepath.Join(dir, "settings.json"), filepath.Join(dir, "state"), "127.0.0.1:0", pw)
		done <- errors.Join(err, pw.Close())
	}()

	var addr, token string
	sc := bufio.NewScanner(pr)
	for sc.Scan() {
		line := strings.TrimSpace(sc.Text())
		if u, ok := strings.CutPrefix(line, "open http://"); ok {
			hostPort, frag, _ := strings.Cut(u, "/#token=")
			addr, token = hostPort, frag
		}
		if strings.HasPrefix(line, "Ctrl+C") {
			break
		}
	}
	if addr == "" || token == "" {
		t.Fatalf("no address with token printed (addr %q)", addr)
	}
	if _, _, err := net.SplitHostPort(addr); err != nil {
		t.Fatalf("printed address %q: %v", addr, err)
	}

	get := func(tok string) int {
		req, err := http.NewRequestWithContext(t.Context(), "GET", "http://"+addr+"/api/catalog", nil)
		if err != nil {
			t.Fatal(err)
		}
		if tok != "" {
			req.Header.Set("X-Inkycal-Token", tok)
		}
		res, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		if err := res.Body.Close(); err != nil {
			t.Error(err)
		}
		return res.StatusCode
	}
	if code := get(token); code != http.StatusOK {
		t.Errorf("with token: %d", code)
	}
	if code := get(""); code != http.StatusUnauthorized {
		t.Errorf("without token: %d, want 401", code)
	}

	cancel()
	select {
	case err := <-done:
		if err != nil {
			t.Errorf("stop: %v", err)
		}
	case <-time.After(10 * time.Second):
		t.Fatal("builder did not stop")
	}
}

func TestHosts(t *testing.T) {
	if got := hosts(&net.TCPAddr{IP: net.ParseIP("127.0.0.1"), Port: 8080}); len(got) != 1 || got[0] != "127.0.0.1" {
		t.Errorf("bound address: %v", got)
	}
	if got := hosts(&net.TCPAddr{IP: net.IPv4zero, Port: 8080}); len(got) == 0 {
		t.Error("all interfaces: no address to print")
	}
}

// interruptedServe runs serve with h and ends it while h answers a request. It returns
// when serve does; what the client got follows in the channel.
func interruptedServe(t *testing.T, h http.HandlerFunc) (client <-chan error, err error) {
	t.Helper()
	var lc net.ListenConfig
	ln, err := lc.Listen(t.Context(), "tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	req, err := http.NewRequestWithContext(t.Context(), "GET", "http://"+ln.Addr().String(), nil)
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	hs := &http.Server{Handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		cancel()
		h(w, r)
	})}
	served, answered := make(chan error, 1), make(chan error, 1)
	go func() { served <- serve(ctx, hs, ln) }()
	go func() {
		res, err := http.DefaultClient.Do(req)
		if err == nil {
			err = res.Body.Close()
		}
		answered <- err
	}()
	select {
	case err := <-served:
		return answered, err
	case <-time.After(5 * time.Second):
		t.Fatal("serve did not return")
		return nil, nil
	}
}

// Ctrl+C during a save must let the save finish: serve returns only after Shutdown.
func TestServeWaitsForRunningRequests(t *testing.T) {
	var finished atomic.Bool
	answered, err := interruptedServe(t, func(http.ResponseWriter, *http.Request) {
		time.Sleep(300 * time.Millisecond)
		finished.Store(true)
	})
	if !finished.Load() {
		t.Error("serve returned while a request was still running")
	}
	if err != nil {
		t.Errorf("serve: %v", err)
	}
	if err := <-answered; err != nil {
		t.Errorf("client: %v", err)
	}
}

// A request that outlasts the grace period is cut off; Ctrl+C still ends cleanly.
func TestServeStopsCleanlyAfterGracePeriod(t *testing.T) {
	saved := shutdownGrace
	shutdownGrace = 50 * time.Millisecond
	t.Cleanup(func() { shutdownGrace = saved })
	answered, err := interruptedServe(t, func(_ http.ResponseWriter, r *http.Request) { <-r.Context().Done() })
	if err != nil {
		t.Errorf("serve: %v, want a clean stop", err)
	}
	if <-answered == nil {
		t.Error("the endless request got an answer")
	}
}
