package app

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/espinosajuanma/panda-cli/internal/config"
	"github.com/espinosajuanma/panda-cli/internal/solutions"
)

func testTimeConfig() *config.Config {
	return &config.Config{
		Token: "token",
		Email: "dev@example.com",
		Time: &config.TimeConfig{
			DefaultProject: &config.Project{ID: "project-1", Name: "Alpha"},
			DefaultScope:   "global",
			MaxDailyHours:  8,
		},
	}
}

func timeUserHandler(w http.ResponseWriter, r *http.Request) bool {
	if r.URL.Path != "/data/sys.users" {
		return false
	}
	w.Header().Set("Content-Type", "application/json")
	_, _ = w.Write([]byte(`{"total":1,"items":[{"id":"user-1","label":"Developer","email":"dev@example.com"}]}`))
	return true
}

func TestTimeAddCreatesEntryAndSchedule(t *testing.T) {
	requests := 0
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if timeUserHandler(w, r) {
			return
		}
		w.Header().Set("Content-Type", "application/json")
		switch {
		case r.Method == http.MethodGet && r.URL.Path == "/data/timeTracking":
			_, _ = w.Write([]byte(`{"total":0,"items":[]}`))
		case r.Method == http.MethodPut && r.URL.Path == "/data/timeTracking/logTime":
			requests++
			var payload map[string]any
			if err := json.NewDecoder(r.Body).Decode(&payload); err != nil {
				t.Fatal(err)
			}
			if payload["project"] != "project-1" || payload["scope"] != "global" || payload["notes"] != "Work" {
				t.Fatalf("unexpected payload: %#v", payload)
			}
			date := payload["date"].(string)
			_, _ = fmt.Fprintf(w, `{"id":"entry-%d","date":%q,"timeSpent":3600000,"notes":"Work","project":{"id":"project-1","label":"Alpha"}}`, requests, date)
		default:
			t.Fatalf("unexpected request %s %s", r.Method, r.URL.Path)
		}
	}))
	defer server.Close()

	cfg := testTimeConfig()
	client := solutions.NewClient(server.URL, cfg.Token)
	var output bytes.Buffer
	if err := timeAdd(context.Background(), cfg, client, []string{"1h", "--notes", "Work", "--repeat", "daily", "--from", "2026-11-16", "--to", "2026-11-18", "--json"}, strings.NewReader(""), &output); err != nil {
		t.Fatal(err)
	}
	if requests != 3 {
		t.Fatalf("logTime requests = %d, want 3", requests)
	}
	var document map[string]any
	if err := json.Unmarshal(output.Bytes(), &document); err != nil {
		t.Fatal(err)
	}
	if document["created"] != float64(3) || document["failed"] != float64(0) {
		t.Fatalf("unexpected document: %s", output.String())
	}
}

func TestTimeAddTaskScopeSelectsTarget(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if timeUserHandler(w, r) {
			return
		}
		w.Header().Set("Content-Type", "application/json")
		switch {
		case r.Method == http.MethodGet && r.URL.Path == "/data/dev.tasks":
			if r.URL.Query().Get("project.id") != "project-1" {
				t.Fatalf("missing project filter: %v", r.URL.Query())
			}
			_, _ = w.Write([]byte(`{"total":1,"items":[{"id":"task-1","number":42,"label":"Improve search","status":"inProgress"}]}`))
		case r.Method == http.MethodGet && r.URL.Path == "/data/timeTracking":
			_, _ = w.Write([]byte(`{"total":0,"items":[]}`))
		case r.Method == http.MethodPut && r.URL.Path == "/data/timeTracking/logTime":
			var payload map[string]any
			if err := json.NewDecoder(r.Body).Decode(&payload); err != nil {
				t.Fatal(err)
			}
			if payload["scope"] != "task" || payload["task"] != "task-1" {
				t.Fatalf("unexpected payload: %#v", payload)
			}
			_, _ = w.Write([]byte(`{"id":"entry-1","date":"2026-11-16","timeSpent":3600000,"notes":"Review","project":{"id":"project-1","label":"Alpha"},"task":{"id":"task-1","label":"Improve search"}}`))
		default:
			t.Fatalf("unexpected request %s %s", r.Method, r.URL.Path)
		}
	}))
	defer server.Close()

	cfg := testTimeConfig()
	client := solutions.NewClient(server.URL, cfg.Token)
	var output bytes.Buffer
	err := timeAdd(context.Background(), cfg, client, []string{"1h", "--scope", "task", "--task", "42", "--notes", "Review", "--json"}, strings.NewReader(""), &output)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(output.String(), `"scope": "task"`) {
		t.Fatalf("unexpected output: %s", output.String())
	}
}

func TestTimeListAndSummaryJSON(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if timeUserHandler(w, r) {
			return
		}
		w.Header().Set("Content-Type", "application/json")
		if r.Method == http.MethodGet && r.URL.Path == "/data/timeTracking" {
			_, _ = w.Write([]byte(`{"total":2,"items":[{"id":"entry-1","date":"2026-11-16","timeSpent":7200000,"notes":"Work","project":{"id":"project-1","label":"Alpha"}},{"id":"entry-2","date":"2026-11-16","timeSpent":0,"notes":"Todo","project":{"id":"project-1","label":"Alpha"}}]}`))
			return
		}
		t.Fatalf("unexpected request %s %s", r.Method, r.URL.Path)
	}))
	defer server.Close()

	cfg := testTimeConfig()
	client := solutions.NewClient(server.URL, cfg.Token)
	var output bytes.Buffer
	if err := timeList(context.Background(), cfg, client, []string{"--date", "2026-11-16", "--json"}, &output); err != nil {
		t.Fatal(err)
	}
	var document map[string]any
	if err := json.Unmarshal(output.Bytes(), &document); err != nil {
		t.Fatal(err)
	}
	if document["schemaVersion"] != float64(1) {
		t.Fatalf("unexpected document: %s", output.String())
	}
	totals := document["totals"].(map[string]any)
	if totals["loggedMs"] != float64(7200000) || totals["missingMs"] != float64(21600000) {
		t.Fatalf("unexpected totals: %#v", totals)
	}

	output.Reset()
	if err := timeSummary(context.Background(), cfg, client, []string{"--date", "2026-11-16", "--json"}, &output); err != nil {
		t.Fatal(err)
	}
	var summary map[string]any
	if err := json.Unmarshal(output.Bytes(), &summary); err != nil {
		t.Fatal(err)
	}
	periods := summary["periods"].([]any)
	if len(periods) != 1 {
		t.Fatalf("periods = %#v", periods)
	}
	period := periods[0].(map[string]any)
	if period["label"] != "2026-11-16" || period["missingMs"] != float64(21600000) {
		t.Fatalf("unexpected period: %#v", period)
	}
}

func TestTimeEditAndRemove(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch {
		case r.Method == http.MethodGet && r.URL.Path == "/data/timeTracking/entry-1":
			_, _ = w.Write([]byte(`{"id":"entry-1","date":"2026-11-16","timeSpent":3600000,"notes":"Original","project":{"id":"project-1","label":"Alpha"}}`))
		case r.Method == http.MethodPut && r.URL.Path == "/data/timeTracking/entry-1":
			var payload map[string]any
			if err := json.NewDecoder(r.Body).Decode(&payload); err != nil {
				t.Fatal(err)
			}
			if payload["timeSpent"] != float64(1800000) || payload["notes"] != "Updated" || payload["date"] != "2026-11-17" {
				t.Fatalf("unexpected payload: %#v", payload)
			}
			_, _ = w.Write([]byte(`{"id":"entry-1","date":"2026-11-17","timeSpent":1800000,"notes":"Updated","project":{"id":"project-1","label":"Alpha"}}`))
		case r.Method == http.MethodDelete && r.URL.Path == "/data/timeTracking/entry-1":
			_, _ = w.Write([]byte(`{"id":"entry-1"}`))
		default:
			t.Fatalf("unexpected request %s %s", r.Method, r.URL.Path)
		}
	}))
	defer server.Close()

	cfg := testTimeConfig()
	client := solutions.NewClient(server.URL, cfg.Token)
	var output bytes.Buffer
	if err := timeEdit(context.Background(), cfg, client, []string{"entry-1", "--time", "30m", "--notes", "Updated", "--date", "2026-11-17", "--json"}, strings.NewReader(""), &output); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(output.String(), `"timeSpentMs": 1800000`) {
		t.Fatalf("unexpected edit output: %s", output.String())
	}
	output.Reset()
	if err := timeRemove(context.Background(), cfg, client, []string{"entry-1", "--yes", "--json"}, strings.NewReader(""), &output); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(output.String(), `"removed"`) {
		t.Fatalf("unexpected remove output: %s", output.String())
	}
}

func TestTimeSettingsLeaveAndHolidayCommands(t *testing.T) {
	setTestConfigHome(t)
	cfg := &config.Config{}
	var output bytes.Buffer
	if err := timeConfigCommand(context.Background(), cfg, nil, []string{"set", "scope", "task"}, &output); err != nil {
		t.Fatal(err)
	}
	if err := timeConfigCommand(context.Background(), cfg, nil, []string{"set", "max-hours", "6h"}, &output); err != nil {
		t.Fatal(err)
	}
	if cfg.TimeSettings().DefaultScope != "task" || cfg.TimeSettings().MaxDailyHours != 6 {
		t.Fatalf("settings = %#v", cfg.TimeSettings())
	}
	if err := timeLeave(cfg, []string{"add", "2026-11-20", "2026-11-19"}, &output); err != nil {
		t.Fatal(err)
	}
	if len(cfg.TimeSettings().LeaveDays) != 2 || cfg.TimeSettings().LeaveDays[0] != "2026-11-19" {
		t.Fatalf("leave days = %#v", cfg.TimeSettings().LeaveDays)
	}
	if err := timeHoliday(cfg, []string{"add", "2026-12-25", "--name", "Christmas"}, &output); err != nil {
		t.Fatal(err)
	}
	if len(cfg.TimeSettings().Holidays) != 1 || cfg.TimeSettings().Holidays[0].Name != "Christmas" {
		t.Fatalf("holidays = %#v", cfg.TimeSettings().Holidays)
	}
	if err := timeLeave(cfg, []string{"remove", "2026-11-19"}, &output); err != nil {
		t.Fatal(err)
	}
	if len(cfg.TimeSettings().LeaveDays) != 1 || cfg.TimeSettings().LeaveDays[0] != "2026-11-20" {
		t.Fatalf("leave days after remove = %#v", cfg.TimeSettings().LeaveDays)
	}
}

func TestTimeConfigSetProject(t *testing.T) {
	setTestConfigHome(t)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/data/projects" {
			t.Fatalf("unexpected request %s", r.URL.Path)
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"total":1,"items":[{"id":"project-9","name":"Beta"}]}`))
	}))
	defer server.Close()

	cfg := &config.Config{Token: "token", Email: "dev@example.com"}
	client := solutions.NewClient(server.URL, cfg.Token)
	var output bytes.Buffer
	if err := timeConfigCommand(context.Background(), cfg, client, []string{"set", "project", "Beta"}, &output); err != nil {
		t.Fatal(err)
	}
	if cfg.TimeSettings().DefaultProject == nil || cfg.TimeSettings().DefaultProject.ID != "project-9" {
		t.Fatalf("default project = %#v", cfg.TimeSettings().DefaultProject)
	}
}

func TestTimeFindEntryByDateIndex(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if timeUserHandler(w, r) {
			return
		}
		w.Header().Set("Content-Type", "application/json")
		if r.Method == http.MethodGet && r.URL.Path == "/data/timeTracking" {
			_, _ = w.Write([]byte(`{"total":2,"items":[{"id":"entry-a","date":"2026-11-16","timeSpent":3600000,"notes":"A","project":{"id":"p","label":"P"}},{"id":"entry-b","date":"2026-11-16","timeSpent":1800000,"notes":"B","project":{"id":"p","label":"P"}}]}`))
			return
		}
		t.Fatalf("unexpected request %s %s", r.Method, r.URL.Path)
	}))
	defer server.Close()
	client := solutions.NewClient(server.URL, "token")
	client.Email = "dev@example.com"
	entry, err := findTimeEntry(context.Background(), client, "2026-11-16#2")
	if err != nil {
		t.Fatal(err)
	}
	if entry.ID != "entry-b" {
		t.Fatalf("entry = %#v", entry)
	}
}

func TestTimeConfigShowJSON(t *testing.T) {
	cfg := testTimeConfig()
	var output bytes.Buffer
	if err := timeConfigCommand(context.Background(), cfg, nil, []string{"--json"}, &output); err != nil {
		t.Fatal(err)
	}
	var document map[string]any
	if err := json.Unmarshal(output.Bytes(), &document); err != nil {
		t.Fatal(err)
	}
	if document["schemaVersion"] != float64(1) || document["defaultScope"] != "global" {
		t.Fatalf("unexpected document: %s", output.String())
	}
}
