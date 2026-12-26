package ical

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"sort"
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
	var wg sync.WaitGroup
	for i, u := range urls {
		wg.Add(1)
		go func(i int, u string) {
			defer wg.Done()
			if scheme, rest, _ := strings.Cut(u, "://"); strings.EqualFold(scheme, "webcal") {
				u = "https://" + rest
			}
			res, err := fc.Get(ctx, u, nil)
			if err != nil {
				results[i].err = fmt.Errorf("calendar %d: %w", i+1, err)
				return
			}
			if err := checkCalendar(res.Body); err != nil {
				results[i].err = fmt.Errorf("calendar %d: %w", i+1, err)
				return
			}
			ev, err := Parse(bytes.NewReader(res.Body), from, to, loc)
			if err != nil {
				results[i].err = fmt.Errorf("calendar %d: %w", i+1, err)
				return
			}
			for j := range ev {
				ev[j].Source = i
			}
			results[i] = result{events: ev, stale: res.Stale}
		}(i, u)
	}
	wg.Wait()
	for i, path := range files {
		r := &results[len(urls)+i]
		body, err := os.ReadFile(path)
		if err != nil {
			r.err = err
			continue
		}
		if err := checkCalendar(body); err != nil {
			r.err = fmt.Errorf("%s: %w", path, err)
			continue
		}
		r.events, err = Parse(bytes.NewReader(body), from, to, loc)
		if err != nil {
			r.err = fmt.Errorf("%s: %w", path, err)
			continue
		}
		for j := range r.events {
			r.events[j].Source = len(urls) + i
		}
	}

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
	sort.SliceStable(all, func(i, j int) bool { return all[i].Start.Before(all[j].Start) })
	return all, stale, nil
}
