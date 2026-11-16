package solutions

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"testing"
)

func TestTimeTrackingClientEndpoints(t *testing.T) {
	requests := make([]string, 0)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requests = append(requests, r.Method+" "+r.URL.Path)
		w.Header().Set("Content-Type", "application/json")
		switch {
		case r.Method == http.MethodGet && r.URL.Path == "/data/timeTracking":
			if r.URL.Query().Get("person") != "user-1" || r.URL.Query().Get("date") != "2026-11-16" {
				t.Fatalf("unexpected query: %v", r.URL.Query())
			}
			if r.URL.Query().Get("_size") != "1000" || r.URL.Query().Get("_fields") == "" {
				t.Fatalf("missing list defaults: %v", r.URL.Query())
			}
			_, _ = w.Write([]byte(`{"total":1,"items":[{"id":"entry-1","date":"2026-11-16","timeSpent":3600000,"notes":"Work"}]}`))
		case r.Method == http.MethodGet && r.URL.Path == "/data/timeTracking/entry-1":
			_, _ = w.Write([]byte(`{"id":"entry-1","date":"2026-11-16","timeSpent":3600000,"notes":"Work"}`))
		case r.Method == http.MethodPut && r.URL.Path == "/data/timeTracking/logTime":
			var payload map[string]any
			if err := json.NewDecoder(r.Body).Decode(&payload); err != nil {
				t.Fatal(err)
			}
			if payload["project"] != "project-1" || payload["scope"] != "task" || payload["task"] != "task-1" || payload["timeSpent"] != float64(3600000) {
				t.Fatalf("unexpected logTime payload: %#v", payload)
			}
			_, _ = w.Write([]byte(`{"id":"entry-2","date":"2026-11-16","timeSpent":3600000,"notes":"Work"}`))
		case r.Method == http.MethodPut && r.URL.Path == "/data/timeTracking/entry-2":
			_, _ = w.Write([]byte(`{"id":"entry-2","date":"2026-11-17","timeSpent":1800000,"notes":"Updated"}`))
		case r.Method == http.MethodDelete && r.URL.Path == "/data/timeTracking/entry-2":
			_, _ = w.Write([]byte(`{"id":"entry-2"}`))
		default:
			t.Fatalf("unexpected request %s %s", r.Method, r.URL.Path)
		}
	}))
	defer server.Close()

	client := NewClient(server.URL, "token")
	entries, err := client.ListTimeEntries(context.Background(), url.Values{"person": []string{"user-1"}, "date": []string{"2026-11-16"}})
	if err != nil || len(entries) != 1 || entries[0]["id"] != "entry-1" {
		t.Fatalf("entries = %#v, err = %v", entries, err)
	}
	if _, err := client.GetTimeEntry(context.Background(), "entry-1"); err != nil {
		t.Fatal(err)
	}
	if _, err := client.LogTime(context.Background(), map[string]any{
		"project": "project-1", "scope": "task", "task": "task-1", "timeSpent": 3600000, "date": "2026-11-16", "notes": "Work",
	}); err != nil {
		t.Fatal(err)
	}
	if _, err := client.UpdateTimeEntry(context.Background(), "entry-2", map[string]any{"timeSpent": 1800000}); err != nil {
		t.Fatal(err)
	}
	if err := client.DeleteTimeEntry(context.Background(), "entry-2"); err != nil {
		t.Fatal(err)
	}
	if len(requests) != 5 {
		t.Fatalf("requests = %v", requests)
	}
}

func TestTimeChoiceListsUseProjectFilters(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case "/data/projects":
			if r.URL.Query().Get("_sortField") != "name" {
				t.Fatalf("projects were not sorted: %v", r.URL.Query())
			}
			_, _ = w.Write([]byte(`{"total":1,"items":[{"id":"project-1","name":"Alpha"}]}`))
		case "/data/dev.tasks":
			if r.URL.Query().Get("project.id") != "project-1" {
				t.Fatalf("task project filter missing: %v", r.URL.Query())
			}
			_, _ = w.Write([]byte(`{"total":1,"items":[{"id":"task-1","label":"Task"}]}`))
		case "/data/support.tickets":
			if r.URL.Query().Get("project") != "project-1" {
				t.Fatalf("ticket project filter missing: %v", r.URL.Query())
			}
			_, _ = w.Write([]byte(`{"total":1,"items":[{"id":"ticket-1","label":"Ticket"}]}`))
		default:
			t.Fatalf("unexpected path %s", r.URL.Path)
		}
	}))
	defer server.Close()

	client := NewClient(server.URL, "token")
	projects, err := client.ListProjects(context.Background())
	if err != nil || len(projects) != 1 || projects[0]["name"] != "Alpha" {
		t.Fatalf("projects = %#v, err = %v", projects, err)
	}
	tasks, err := client.ListTaskChoices(context.Background(), "project-1")
	if err != nil || len(tasks) != 1 {
		t.Fatalf("tasks = %#v, err = %v", tasks, err)
	}
	tickets, err := client.ListSupportTickets(context.Background(), "project-1")
	if err != nil || len(tickets) != 1 {
		t.Fatalf("tickets = %#v, err = %v", tickets, err)
	}
}
