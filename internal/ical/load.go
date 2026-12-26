package ical

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"slices"
	"strings"
	"sync"
	"time"

	"inkycal/internal/fetch"
	"inkycal/internal/problem"
)

// checkCalendar refuses bodies that are not iCalendar, typically a login page a wrong
// (non-secret) calendar address leads to; parsing those would just show no events.
func checkCalendar(body []byte) error {
	if len(bytes.TrimSpace(body)) == 0 {
		return nil // some exports answer nothing when there are no events
	}
	head := body[:min(len(body), 4096)]
	if bytes.Contains(body, []byte("BEGIN:VCALENDAR")) || bytes.Contains(bytes.ToUpper(head), []byte("BEGIN:VCALENDAR")) {
		return nil
	}
	if lower := bytes.ToLower(head); bytes.Contains(lower, []byte("<html")) || bytes.Contains(lower, []byte("<!doctype html")) {
		return problem.Mark(problem.NotCalendar, errors.New("not an iCalendar file (got HTML)"))
	}
	return problem.Mark(problem.BadResponse, errors.New("not an iCalendar file"))
}

// Load fetches all URLs in parallel (webcal:// is treated as https://), reads all files,
// and returns the merged, sorted events. stale is true if any URL came from the cache or
// some calendars are missing.
func Load(ctx context.Context, fc *fetch.Client, urls, files []string, from, to time.Time, loc *time.Location) ([]Event, bool, error) {
	type result struct {
		events []Event
		stale  bool
		err    error
	}
	results := make([]result, len(urls)+len(files))
	read := func(source int, name string, body []byte) {
		r := &results[source]
		defer func() { // nobody above can recover in this goroutine: the program would end without a wake alarm
			if p := recover(); p != nil {
				r.err = fmt.Errorf("%s panicked: %v", name, p)
			}
		}()
		r.events = parse(body, from, to, loc)
		for i := range r.events {
			r.events[i].Source = source
		}
	}
	var wg sync.WaitGroup
	for i, u := range urls {
		wg.Go(func() {
			if scheme, rest, _ := strings.Cut(u, "://"); strings.EqualFold(scheme, "webcal") {
				u = "https://" + rest
			}
			name := fmt.Sprintf("calendar %d", i+1) // the address is a secret
			var body []byte
			stale, err := fc.GetParsed(ctx, u, nil, func(b []byte) error {
				body = b
				return checkCalendar(b)
			})
			if err != nil {
				results[i].err = fmt.Errorf("%s: %w", name, err)
				return
			}
			results[i].stale = stale
			read(i, name, body)
		})
	}
	for i, path := range files {
		body, err := os.ReadFile(path)
		if err != nil {
			results[len(urls)+i].err = err // names the file already
			continue
		}
		if err := checkCalendar(body); err != nil {
			results[len(urls)+i].err = fmt.Errorf("%s: %w", path, err)
			continue
		}
		read(len(urls)+i, path, body)
	}
	wg.Wait()

	// A dead calendar must not hide the others: keep what loaded, fail only if nothing did.
	var all []Event
	var errs []error
	stale := false
	for _, r := range results {
		if r.err != nil {
			errs = append(errs, r.err)
			continue
		}
		all = append(all, r.events...)
		stale = stale || r.stale
	}
	if len(errs) > 0 {
		if len(errs) == len(results) {
			return nil, false, errors.Join(errs...)
		}
		slog.Warn("calendar: some sources failed, showing the others", "err", errors.Join(errs...))
		stale = true
	}
	slices.SortStableFunc(all, byStart)
	return all, stale, nil
}
