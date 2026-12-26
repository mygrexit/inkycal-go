// Package fetch is the shared HTTP client: timeouts, retries and a disk cache used as fallback
// when the network fails, so the display shows slightly old data instead of an error.
package fetch

import (
	"bytes"
	"cmp"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	neturl "net/url"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"
)

const maxBody = 20 << 20 // 20 MiB, big calendars included

type Client struct {
	HTTP     *http.Client
	CacheDir string        // "" disables the cache
	Attempts int           // tries per request
	Backoff  time.Duration // wait before the 2nd try, doubled each time
	FreshFor time.Duration // > 0: a cached copy younger than this is served without a request (builder)
	NoStale  bool          // a failed request is an error even with a cached copy (builder's address test)
}

type Result struct {
	Body      []byte
	Stale     bool // served from cache because the request failed
	FetchedAt time.Time
}

// StatusError is returned for non-2xx responses.
type StatusError struct {
	Method string // "" is GET
	URL    string
	Code   int
	Body   string
}

func (e *StatusError) Error() string {
	return fmt.Sprintf("%s %s: HTTP %d: %s", cmp.Or(e.Method, http.MethodGet), e.URL, e.Code, e.Body)
}

// final reports whether err stays the same however often one asks: a wrong key or address.
// Such an error is neither retried nor covered up with the cache.
func final(err error) bool {
	if se, ok := errors.AsType[*StatusError](err); ok {
		return se.Code < 500 && se.Code != http.StatusTooManyRequests
	}
	_, bad := errors.AsType[*BadResponseError](err)
	return bad
}

func New(cacheDir string) *Client {
	tr := http.DefaultTransport.(*http.Transport).Clone()
	tr.TLSHandshakeTimeout = 10 * time.Second
	tr.ResponseHeaderTimeout = 15 * time.Second
	return &Client{
		HTTP:     &http.Client{Timeout: 30 * time.Second, Transport: tr},
		CacheDir: cacheDir,
		Attempts: 3,
		Backoff:  500 * time.Millisecond,
	}
}

// request is one HTTP request as the client sends, retries and caches it.
type request struct {
	method, url string
	header      http.Header
	body        []byte             // POST only
	parse       func([]byte) error // reads the answer; nil takes any
}

// read parses an answer. One that cannot be read is an error and never cached.
func (r request) read(body []byte) error {
	if r.parse == nil {
		return nil
	}
	if err := r.parse(body); err != nil {
		return fmt.Errorf("%s %s: %w", r.method, redact(r.url), &BadResponseError{Err: err})
	}
	return nil
}

// Get fetches url. On network errors, 5xx or 429 it retries and finally falls back to the cache.
// 4xx errors (wrong key, wrong URL) and answers over maxBody are returned directly so
// misconfiguration stays visible.
func (c *Client) Get(ctx context.Context, url string, header http.Header) (Result, error) {
	return c.do(ctx, request{method: http.MethodGet, url: url, header: header})
}

// Post sends body to url and is retried and cached like Get; the cache keeps one answer
// per body. Only for requests that change nothing on the server (Inkyserver renders an image).
func (c *Client) Post(ctx context.Context, url string, header http.Header, body []byte) (Result, error) {
	return c.do(ctx, request{method: http.MethodPost, url: url, header: header, body: body})
}

func (c *Client) do(ctx context.Context, r request) (Result, error) {
	key := r.cacheKey()
	if c.FreshFor > 0 {
		if cached, at, ok := c.load(key); ok && time.Since(at) < c.FreshFor && r.read(cached) == nil {
			return Result{Body: cached, FetchedAt: at}, nil
		}
	}
	body, err := c.fetch(ctx, r)
	if err == nil {
		err = r.read(body)
	}
	if err == nil {
		c.store(key, body)
		return Result{Body: body, FetchedAt: time.Now()}, nil
	}
	if c.NoStale || final(err) {
		return Result{}, err
	}
	if cached, at, ok := c.load(key); ok && r.read(cached) == nil {
		slog.Warn("using cached response", "url", redact(r.url), "cached_at", at, "err", err)
		return Result{Body: cached, Stale: true, FetchedAt: at}, nil
	}
	return Result{}, err
}

// GetJSON is Get with the answer decoded into v.
func (c *Client) GetJSON(ctx context.Context, url string, header http.Header, v any) (stale bool, err error) {
	res, err := c.do(ctx, request{method: http.MethodGet, url: url, header: header, parse: func(body []byte) error {
		if err := json.Unmarshal(body, v); err != nil {
			return fmt.Errorf("invalid JSON: %w", err)
		}
		return nil
	}})
	return res.Stale, err
}

// BadResponseError is a response that cannot be used: too large, or not the JSON the
// caller expects.
type BadResponseError struct{ Err error }

func (e *BadResponseError) Error() string { return e.Err.Error() }
func (e *BadResponseError) Unwrap() error { return e.Err }

func (c *Client) fetch(ctx context.Context, r request) ([]byte, error) {
	attempts := max(c.Attempts, 1)
	wait := c.Backoff
	var lastErr error
	for i := range attempts {
		if i > 0 {
			select {
			case <-ctx.Done():
				return nil, ctx.Err()
			case <-time.After(wait):
			}
			wait *= 2
		}
		body, err := c.once(ctx, r)
		if err == nil {
			return body, nil
		}
		lastErr = err
		if final(err) || ctx.Err() != nil {
			return nil, err
		}
	}
	return nil, lastErr
}

func (c *Client) once(ctx context.Context, r request) ([]byte, error) {
	var payload io.Reader
	if r.body != nil {
		payload = bytes.NewReader(r.body)
	}
	req, err := http.NewRequestWithContext(ctx, r.method, r.url, payload)
	if err != nil {
		if ue, ok := errors.AsType[*neturl.Error](err); ok {
			err = fmt.Errorf("%s %s: %w", r.method, redact(r.url), ue.Err) // url.Error quotes the whole URL
		}
		return nil, err
	}
	for k, vs := range r.header {
		for _, v := range vs {
			req.Header.Add(k, v)
		}
	}
	if req.Header.Get("User-Agent") == "" {
		req.Header.Set("User-Agent", "inkycal-go")
	}
	resp, err := c.HTTP.Do(req)
	if err != nil {
		if ue, ok := errors.AsType[*neturl.Error](err); ok {
			err = fmt.Errorf("%s %s: %w", r.method, redact(r.url), ue.Err) // url.Error would log the API key
		}
		return nil, err
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(io.LimitReader(resp.Body, maxBody+1))
	if err != nil {
		return nil, err
	}
	if len(body) > maxBody {
		return nil, fmt.Errorf("%s %s: %w", r.method, redact(r.url), &BadResponseError{Err: fmt.Errorf("answer larger than %d MiB", maxBody>>20)})
	}
	if resp.StatusCode < 200 || resp.StatusCode > 299 {
		snippet := r.hideSecrets(string(body))
		snippet = snippet[:min(len(snippet), 200)]
		method := r.method
		if method == http.MethodGet {
			method = "" // the zero value reads as GET
		}
		return nil, &StatusError{Method: method, URL: redact(r.url), Code: resp.StatusCode, Body: snippet}
	}
	return body, nil
}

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
	tmp, err := os.CreateTemp(c.CacheDir, ".tmp-*")
	if err != nil {
		slog.Warn("cache write", "err", err)
		return
	}
	_, werr := tmp.Write(body)
	cerr := tmp.Close()
	if werr != nil || cerr != nil {
		os.Remove(tmp.Name())
		return
	}
	if err := os.Rename(tmp.Name(), filepath.Join(c.CacheDir, key)); err != nil {
		os.Remove(tmp.Name())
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
			os.Remove(filepath.Join(c.CacheDir, e.Name()))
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

// Redact hides the secrets of a URL before it reaches a log or an error: a name and
// password before the host, the query string (API keys) and path segments that are
// tokens, as in the private calendar addresses of Google (private-…), iCloud, Outlook and
// Nextcloud (public-calendars/…).
func Redact(url string) string { return redact(url) }

// urlInText and queryInText find what RedactText rewrites: URLs, and query strings
// of anything else that looks like a path.
var (
	urlInText   = regexp.MustCompile(`(?i)[a-z][a-z0-9+.-]*://[^\s"'<>]+`)
	queryInText = regexp.MustCompile(`\?[^\s"'<>]+`)
)

// RedactText redacts every URL in a message, e.g. an error shown in the builder.
func RedactText(msg string) string {
	return queryInText.ReplaceAllString(urlInText.ReplaceAllStringFunc(msg, redact), "?…")
}

func redact(url string) string {
	if i := strings.IndexByte(url, '?'); i >= 0 {
		url = url[:i] + "?…"
	}
	scheme, rest, ok := strings.Cut(url, "://")
	if !ok {
		return url
	}
	segs := strings.Split(rest, "/")
	if i := strings.LastIndexByte(segs[0], '@'); i >= 0 { // segs[0] is the host
		segs[0] = "…" + segs[0][i:]
	}
	prev := segs[0]
	for i, seg := range segs[1:] {
		if tok := secretIn(prev, seg); tok != "" {
			segs[i+1] = "…" + seg[len(tok):]
			if strings.HasPrefix(tok, "private-") {
				segs[i+1] = "private-" + segs[i+1]
			}
		}
		prev = seg
	}
	return scheme + "://" + strings.Join(segs, "/")
}

// secretIn returns the token a path segment starts with, "" for an ordinary segment.
// After it may come an extension (".ics") or the text after the URL (":").
func secretIn(prev, seg string) string {
	tok := seg
	if i := strings.IndexFunc(seg, func(r rune) bool { return !isTokenRune(r) }); i >= 0 {
		tok = seg[:i]
	}
	if len(tok) > len("private-") && strings.HasPrefix(tok, "private-") || prev == "public-calendars" || len(tok) >= 16 && isToken(tok) {
		return tok
	}
	return ""
}

// hideSecrets blanks what Redact hides of the request's address, and its key, in an
// answer: many error pages repeat the address they were asked for.
func (r request) hideSecrets(answer string) string {
	u, err := neturl.Parse(r.url)
	if err != nil {
		return answer // no answer comes from such an address
	}
	secrets := []string{strings.TrimPrefix(r.header.Get("Authorization"), "Bearer ")}
	if password, ok := u.User.Password(); ok {
		secrets = append(secrets, password)
	}
	for _, values := range u.Query() {
		for _, v := range values {
			secrets = append(secrets, v, neturl.QueryEscape(v))
		}
	}
	prev := ""
	for seg := range strings.SplitSeq(u.Path, "/") {
		secrets = append(secrets, secretIn(prev, seg))
		prev = seg
	}
	for _, secret := range secrets {
		if len(secret) >= 6 { // shorter ones ("de") are no keys, and would garble the text
			answer = strings.ReplaceAll(answer, secret, "…")
		}
	}
	return answer
}

func isTokenRune(r rune) bool {
	return r >= '0' && r <= '9' || r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r == '-' || r == '_'
}

// isToken: letters, digits, - and _ only, with both letters and digits.
func isToken(s string) bool {
	letter, digit := false, false
	for _, r := range s {
		switch {
		case !isTokenRune(r):
			return false
		case r >= '0' && r <= '9':
			digit = true
		case r != '-' && r != '_':
			letter = true
		}
	}
	return letter && digit
}
