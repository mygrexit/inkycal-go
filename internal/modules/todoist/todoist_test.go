package todoist

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"path"
	"testing"
	"time"

	"inkycal/internal/fetch"
	"inkycal/internal/fetch/fetchtest"
	"inkycal/internal/modules"
	"inkycal/internal/modules/modulestest"
	"inkycal/internal/testkit"
)

func TestNewRequiresAPIKey(t *testing.T) {
	common := modulestest.Common(t, `{"size":[480,200],"padding_x":10,"padding_y":10,"fontsize":14}`)
	if _, err := Def.New(common, json.RawMessage(`{"project_filter":""}`)); err == nil {
		t.Error("missing api_key accepted")
	}
}

func TestGenerate(t *testing.T) {
	loc := testkit.Berlin(t)
	now := time.Date(2026, 10, 10, 9, 0, 0, 0, loc)
	serveTodoist(t, func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/projects":
			io.WriteString(w, `{"results":[{"id":"p1","name":"Inbox"}],"next_cursor":null}`)
		case "/tasks":
			io.WriteString(w, `{"results":[{"content":"Milch kaufen","project_id":"p1","priority":4,"due":{"date":"2026-10-09"}}],"next_cursor":null}`)
		default:
			http.NotFound(w, r)
		}
	})
	common := modulestest.Common(t, `{"size":[480,200],"padding_x":10,"padding_y":10,"fontsize":14,"language":"en"}`)
	m, err := Def.New(common, json.RawMessage(`{"api_key":"tok","project_filter":"Inbox","show_priority":true}`))
	if err != nil {
		t.Fatal(err)
	}
	env := &modules.Env{Now: now, Loc: loc, Fetch: fetch.New("")}

	c, err := m.Generate(context.Background(), env)
	if err != nil {
		t.Fatal(err)
	}
	if c.W != 460 || c.H != 180 {
		t.Fatalf("canvas = %dx%d", c.W, c.H)
	}
	colour, black := false, false
	for y := 0; y < c.H; y++ {
		for x := 0; x < c.W; x++ {
			b, col := c.InkAt(x, y)
			black, colour = black || b, colour || col
		}
	}
	if !colour || !black {
		t.Errorf("ink black=%v colour=%v, want both (project name red, task black)", black, colour)
	}
}

// Only a filter needs the projects: without one the tasks are shown even if Todoist does
// not answer for the projects.
func TestTasksAreShownWithoutTheProjects(t *testing.T) {
	fc := fetchtest.Client(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if path.Base(r.URL.Path) == "projects" {
			http.Error(w, "down", http.StatusServiceUnavailable)
			return
		}
		io.WriteString(w, `{"results":[{"content":"Milch kaufen","project_id":"p1","due":{"date":"2026-10-09"}}]}`)
	}))
	common := modulestest.Common(t, `{"size":[480,200],"fontsize":14}`)
	for filter, wantErr := range map[string]bool{"": false, "Inbox": true} {
		m, err := Def.New(common, json.RawMessage(`{"api_key":"tok","project_filter":"`+filter+`"}`))
		if err != nil {
			t.Fatal(err)
		}
		now := time.Date(2026, 10, 10, 9, 0, 0, 0, time.UTC)
		c, err := m.Generate(context.Background(), &modules.Env{Now: now, Loc: time.UTC, Fetch: fc})
		if (err != nil) != wantErr {
			t.Errorf("filter %q: error %v", filter, err)
		}
		if err != nil {
			continue
		}
		if _, red := modulestest.InkIn(c, 0, 0, c.W, c.H); !red {
			t.Errorf("filter %q: the overdue task is not shown", filter)
		}
	}
}

// A key pasted with a space or a line break around it still works.
func TestKeyIsSentTrimmed(t *testing.T) {
	fc := fetchtest.Client(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if got := r.Header.Get("Authorization"); got != "Bearer tok" {
			t.Errorf("Authorization = %q", got)
		}
		io.WriteString(w, `{"results":[]}`)
	}))
	m, err := Def.New(modulestest.Common(t, `{"size":[480,200],"fontsize":14}`), json.RawMessage(`{"api_key":" tok\n"}`))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := m.Generate(context.Background(), &modules.Env{Now: time.Now(), Loc: time.UTC, Fetch: fc}); err != nil {
		t.Error(err)
	}
}
