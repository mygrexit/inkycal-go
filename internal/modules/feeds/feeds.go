// Package feeds ports inkycal_feeds.py: headlines and summaries from RSS/Atom feeds.
package feeds

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"html"
	"log/slog"
	"math/rand/v2"
	"regexp"
	"strings"
	"sync"

	"github.com/mmcdole/gofeed"

	"inkycal/internal/config"
	"inkycal/internal/fetch"
	"inkycal/internal/modules"
	"inkycal/internal/problem"
	"inkycal/internal/render"
)

type Module struct {
	common  config.Common
	urls    []string
	shuffle bool
}

type rawConfig struct {
	FeedURLs     config.StringList `json:"feed_urls"`
	ShuffleFeeds *config.FlexBool  `json:"shuffle_feeds"`
}

var (
	// Block tags separate words, inline tags (<b>, <sub>) sit inside them.
	blockTagRe = regexp.MustCompile(`(?i)</?(p|br|div|li|ul|ol|h[1-6]|tr|td|th|table|blockquote|hr)\b[^<]*?>`)
	tagRe      = regexp.MustCompile(`<[^<]+?>`)
	// Formatting in a headline; anything else in <> there is text ("Using <canvas>").
	formatRe = regexp.MustCompile(`(?i)</?(a|b|i|u|em|strong|span|sub|sup|small)\b[^<>]*>`)
)

var Def = modules.Define(Meta, func(c config.Common, rc rawConfig) (modules.Module, error) {
	if len(rc.FeedURLs) == 0 {
		return nil, modules.Missing("feed_urls")
	}
	return &Module{common: c, urls: rc.FeedURLs, shuffle: rc.ShuffleFeeds.Or(true)}, nil
})

// item is one feed entry as drawn: headline, summary and the feed it came from.
type item struct {
	Title, Summary, Source string
}

// entry cleans one feed item: tags stripped before entities are decoded
// (escaped markup stays text), whitespace and line breaks folded.
func entry(title, description, source string) item {
	clean := func(s string) string { return strings.Join(strings.Fields(html.UnescapeString(s)), " ") }
	return item{
		Title:   clean(formatRe.ReplaceAllString(title, "")),
		Summary: clean(tagRe.ReplaceAllString(blockTagRe.ReplaceAllString(description, " "), "")),
		Source:  clean(source),
	}
}

// entriesFromFeed keeps only items with a summary, like Python's `"summary" in posts`.
// Without one the full text counts, as in feedparser: many Atom feeds (GitHub releases,
// Reddit) send nothing else.
func entriesFromFeed(f *gofeed.Feed) []item {
	var out []item
	for _, it := range f.Items {
		text := it.Description
		if strings.TrimSpace(text) == "" {
			text = it.Content
		}
		if strings.TrimSpace(text) == "" {
			continue
		}
		out = append(out, entry(it.Title, text, f.Title))
	}
	return out
}

// fetchEntries loads all feeds; broken feeds are logged and skipped,
// an error is returned only if none could be loaded.
func fetchEntries(ctx context.Context, fc *fetch.Client, urls []string) ([]item, bool, error) {
	parser := gofeed.NewParser()
	var (
		out   []item
		stale bool
		errs  []error
	)
	// Fetch in parallel (a wake waits for the slowest feed, not the sum), parse in order.
	type answer struct {
		body  []byte
		stale bool
		err   error
	}
	answers := make([]answer, len(urls))
	var wg sync.WaitGroup
	for i, u := range urls {
		wg.Go(func() {
			a := &answers[i]
			a.stale, a.err = fc.GetParsed(ctx, u, nil, func(body []byte) error {
				a.body = body
				if gofeed.DetectFeedType(bytes.NewReader(body)) == gofeed.FeedTypeUnknown {
					return unreadable(u, gofeed.ErrFeedTypeNotDetected)
				}
				return nil
			})
		})
	}
	wg.Wait()
	for i, u := range urls {
		a := answers[i]
		if a.err != nil {
			errs = append(errs, a.err)
			continue
		}
		feed, err := parser.Parse(bytes.NewReader(a.body))
		if err != nil {
			errs = append(errs, unreadable(u, err))
			continue
		}
		stale = stale || a.stale
		out = append(out, entriesFromFeed(feed)...)
	}
	if len(errs) == len(urls) {
		return nil, false, fmt.Errorf("no feed could be loaded: %w", errors.Join(errs...))
	}
	for _, err := range errs {
		slog.Warn("feeds: skipping feed", "err", err)
	}
	return out, stale, nil
}

// unreadable is the error for an answer that is no feed.
func unreadable(url string, err error) error {
	return problem.Mark(problem.BadResponse, fmt.Errorf("parse %s: %w", fetch.Redact(url), err))
}

// arrange shuffles the entries when shuffle_feeds is on.
func (m *Module) arrange(entries []item) {
	if m.shuffle {
		rand.Shuffle(len(entries), func(i, j int) { entries[i], entries[j] = entries[j], entries[i] })
	}
}

func (m *Module) Generate(ctx context.Context, env *modules.Env) (*render.Canvas, error) {
	entries, stale, err := fetchEntries(ctx, env.Fetch, m.urls)
	if err != nil {
		return nil, err
	}
	env.Stale = env.Stale || stale
	m.arrange(entries)

	w, h := m.common.InnerSize()
	c := env.Canvas(w, h, render.FontDefault, int(m.common.FontSize))
	if len(entries) == 0 {
		slog.Info("feeds: no entries with a summary")
	}
	draw(c, entries, int(m.common.FontSize), m.common.Language)
	return c, nil
}
