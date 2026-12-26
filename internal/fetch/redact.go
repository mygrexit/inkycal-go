package fetch

import (
	neturl "net/url"
	"regexp"
	"strings"
)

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
