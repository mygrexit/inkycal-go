// Package fetch is the shared HTTP client: timeouts, retries and a disk cache used as fallback
// when the network fails, so the display shows slightly old data instead of an error.
package fetch

import (
	"bytes"
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	neturl "net/url"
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

// IsURL tells a web address from the path of a file. Phone keyboards write "Https://".
func IsURL(s string) bool {
	scheme, _, ok := strings.Cut(s, "://")
	return ok && (strings.EqualFold(scheme, "https") || strings.EqualFold(scheme, "http"))
}

type Result struct {
	Body  []byte
	Stale bool // served from cache because the request failed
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

// BadResponseError is a response that cannot be used: too large, or not the JSON the
// caller expects.
type BadResponseError struct{ Err error }

func (e *BadResponseError) Error() string { return e.Err.Error() }
func (e *BadResponseError) Unwrap() error { return e.Err }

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

func (r request) read(body []byte) error {
	if r.parse == nil {
		return nil
	}
	return r.parse(body)
}

// wrap names the request in one of its errors, without the secrets of its address. A
// url.Error quotes the whole address: only what it wraps is kept.
func (r request) wrap(err error) error {
	if ue, ok := errors.AsType[*neturl.Error](err); ok {
		err = ue.Err
	}
	return fmt.Errorf("%s %s: %w", r.method, Redact(r.url), err)
}

// Get fetches url. On network errors, 5xx or 429 it retries and finally falls back to the cache.
// 4xx errors (wrong key, wrong URL) and answers over maxBody are returned directly so
// misconfiguration stays visible.
func (c *Client) Get(ctx context.Context, url string, header http.Header) (Result, error) {
	return c.do(ctx, request{method: http.MethodGet, url: url, header: header})
}

// GetParsed is Get for an answer that has to make sense to parse. One that does not (the
// login page of a hotel Wi-Fi, also sent with status 200) is an error, as parse returns
// it, and never cached: the last good copy stays for the next outage. parse may be called
// for a cached copy first and then for the answer.
func (c *Client) GetParsed(ctx context.Context, url string, header http.Header, parse func(body []byte) error) (stale bool, err error) {
	res, err := c.do(ctx, request{method: http.MethodGet, url: url, header: header, parse: parse})
	return res.Stale, err
}

// GetJSON is GetParsed with the answer decoded into v.
func (c *Client) GetJSON(ctx context.Context, url string, header http.Header, v any) (stale bool, err error) {
	return c.GetParsed(ctx, url, header, func(body []byte) error {
		if err := json.Unmarshal(body, v); err != nil {
			return fmt.Errorf("GET %s: %w", Redact(url), &BadResponseError{Err: fmt.Errorf("invalid JSON: %w", err)})
		}
		return nil
	})
}

// Post sends body to url and is otherwise like GetParsed; the cache keeps one answer
// per body. Only for requests that change nothing on the server (Inkyserver renders an image).
func (c *Client) Post(ctx context.Context, url string, header http.Header, body []byte, parse func(answer []byte) error) (stale bool, err error) {
	res, err := c.do(ctx, request{method: http.MethodPost, url: url, header: header, body: body, parse: parse})
	return res.Stale, err
}

func (c *Client) do(ctx context.Context, r request) (Result, error) {
	key := r.cacheKey()
	if c.FreshFor > 0 {
		if cached, at, ok := c.load(key); ok && time.Since(at) < c.FreshFor && r.read(cached) == nil {
			return Result{Body: cached}, nil
		}
	}
	body, err := c.fetch(ctx, r)
	if err == nil {
		if err := r.read(body); err != nil {
			return Result{}, err
		}
		c.store(key, body)
		return Result{Body: body}, nil
	}
	if c.NoStale || final(err) {
		return Result{}, err
	}
	if cached, at, ok := c.load(key); ok && r.read(cached) == nil {
		slog.Warn("using cached response", "url", Redact(r.url), "cached_at", at, "err", err)
		return Result{Body: cached, Stale: true}, nil
	}
	return Result{}, err
}

func (c *Client) fetch(ctx context.Context, r request) ([]byte, error) {
	wait := c.Backoff
	for try := 1; ; try++ {
		body, err := c.once(ctx, r)
		if err == nil || final(err) || try >= c.Attempts || ctx.Err() != nil {
			return body, err
		}
		select {
		case <-ctx.Done():
			return nil, ctx.Err()
		case <-time.After(wait):
		}
		wait *= 2
	}
}

func (c *Client) once(ctx context.Context, r request) ([]byte, error) {
	var payload io.Reader
	if r.body != nil {
		payload = bytes.NewReader(r.body)
	}
	req, err := http.NewRequestWithContext(ctx, r.method, r.url, payload)
	if err != nil {
		return nil, r.wrap(err)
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
		return nil, r.wrap(err)
	}
	defer func() { _ = resp.Body.Close() }() // the answer is read, or lost already
	body, err := io.ReadAll(io.LimitReader(resp.Body, maxBody+1))
	if err != nil {
		return nil, err
	}
	if len(body) > maxBody {
		return nil, r.wrap(&BadResponseError{Err: fmt.Errorf("answer larger than %d MiB", maxBody>>20)})
	}
	if resp.StatusCode < 200 || resp.StatusCode > 299 {
		snippet := r.hideSecrets(string(body))
		snippet = snippet[:min(len(snippet), 200)]
		return nil, &StatusError{Method: r.method, URL: Redact(r.url), Code: resp.StatusCode, Body: snippet}
	}
	return body, nil
}
