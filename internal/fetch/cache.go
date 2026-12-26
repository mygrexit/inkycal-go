package fetch

import (
	"crypto/sha256"
	"encoding/hex"
	"log/slog"
	"net/http"
	"os"
	"path/filepath"
	"time"

	"inkycal/internal/atomicfile"
)

// cacheKey names a request's cached answer. A GET keeps the key it always had, so an
// update finds the cache it left.
func (r request) cacheKey() string {
	s := r.url + "\n" + r.header.Get("Authorization")
	if r.method != http.MethodGet {
		s = r.method + "\n" + s + "\n" + string(r.body)
	}
	sum := sha256.Sum256([]byte(s))
	return hex.EncodeToString(sum[:])
}

func (c *Client) store(key string, body []byte) {
	if c.CacheDir == "" {
		return
	}
	if err := os.MkdirAll(c.CacheDir, 0o700); err != nil {
		slog.Warn("cache dir", "err", err)
		return
	}
	// no fsync: a wake does not wait for a copy that the next one fetches again
	if err := atomicfile.Write(filepath.Join(c.CacheDir, key), body, 0o600, false); err != nil {
		slog.Warn("cache write", "err", err)
	}
}

// Prune deletes cached responses not refreshed within maxAge. Nothing that old is a
// useful fallback, and URLs that change daily (xkcd random) would pile up otherwise.
func (c *Client) Prune(maxAge time.Duration) {
	if c == nil || c.CacheDir == "" {
		return
	}
	entries, err := os.ReadDir(c.CacheDir)
	if err != nil {
		return
	}
	cutoff := time.Now().Add(-maxAge)
	for _, e := range entries {
		if info, err := e.Info(); err == nil && info.Mode().IsRegular() && info.ModTime().Before(cutoff) {
			if err := os.Remove(filepath.Join(c.CacheDir, e.Name())); err != nil {
				slog.Warn("cache cleanup", "err", err)
			}
		}
	}
}

func (c *Client) load(key string) ([]byte, time.Time, bool) {
	if c.CacheDir == "" {
		return nil, time.Time{}, false
	}
	p := filepath.Join(c.CacheDir, key)
	st, err := os.Stat(p)
	if err != nil {
		return nil, time.Time{}, false
	}
	body, err := os.ReadFile(p)
	if err != nil {
		return nil, time.Time{}, false
	}
	return body, st.ModTime(), true
}
