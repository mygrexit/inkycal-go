package builder

import (
	"bytes"
	"crypto/rand"
	"crypto/subtle"
	"encoding/hex"
	"net/http"
	"os"
	"path/filepath"
	"strings"
)

// loadToken reuses the token of an earlier run, so the address printed at start stays
// the same; the first run creates it (owner-only, it guards settings with API keys).
func loadToken(path string) (string, error) {
	if data, err := os.ReadFile(path); err == nil {
		if tok := string(bytes.TrimSpace(data)); len(tok) == 32 {
			return tok, nil
		}
	}
	b := make([]byte, 16)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	tok := hex.EncodeToString(b)
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return "", err
	}
	return tok, os.WriteFile(path, []byte(tok+"\n"), 0o600)
}

// Token must accompany every API request (header X-Inkycal-Token).
func (s *Server) Token() string { return s.token }

// auth guards /api/: a header (not a cookie), so other sites cannot send it for you.
func (s *Server) auth(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		token := []byte(r.Header.Get("X-Inkycal-Token"))
		if strings.HasPrefix(r.URL.Path, "/api/") && subtle.ConstantTimeCompare(token, []byte(s.token)) != 1 {
			http.Error(w, "missing or wrong token: open the address the builder printed", http.StatusUnauthorized)
			return
		}
		next.ServeHTTP(w, r)
	})
}
