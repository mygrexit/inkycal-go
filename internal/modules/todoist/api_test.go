package todoist

import (
	"net/http"
	"testing"

	"inkycal/internal/fetch/fetchtest"
	"inkycal/internal/testkit"
)

func TestFetchAllFollowsCursor(t *testing.T) {
	fc := fetchtest.Client(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if got := r.Header.Get("Authorization"); got != "Bearer tok" {
			t.Errorf("Authorization = %q", got)
		}
		if r.URL.Path != "/api/v1/tasks" || r.URL.Query().Get("limit") != "200" {
			t.Errorf("request = %s", r.URL)
		}
		switch r.URL.Query().Get("cursor") {
		case "":
			testkit.Reply(w, `{"results":[{"content":"A","project_id":"p1","priority":4,"due":{"date":"2026-10-10"}}],"next_cursor":"c2"}`)
		case "c2":
			testkit.Reply(w, `{"results":[{"content":"B","project_id":"p1","priority":1,"due":null}],"next_cursor":null}`)
		default:
			http.Error(w, "bad cursor", http.StatusBadRequest)
		}
	}))

	tasks, stale, err := fetchAll[task](t.Context(), fc, "tasks", "tok")
	if err != nil {
		t.Fatal(err)
	}
	if stale {
		t.Error("fresh answers reported as stale")
	}
	if len(tasks) != 2 || tasks[0].Content != "A" || tasks[1].Content != "B" {
		t.Fatalf("tasks = %+v", tasks)
	}
	if tasks[0].Due == nil || tasks[0].Due.Date != "2026-10-10" || tasks[0].Priority != 4 || tasks[1].Due != nil {
		t.Errorf("fields = %+v / %+v", tasks[0], tasks[1])
	}
}

func TestFetchAllReportsHTTPError(t *testing.T) {
	fc := fetchtest.Client(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, "unauthorized", http.StatusUnauthorized)
	}))
	if _, _, err := fetchAll[project](t.Context(), fc, "projects", "bad"); err == nil {
		t.Error("401 not reported")
	}
}
