package timeentry

import (
	"testing"
	"time"
)

func TestParseAndFormatDuration(t *testing.T) {
	for _, test := range []struct {
		input string
		want  time.Duration
	}{
		{"1h", time.Hour},
		{"1h30m", 90 * time.Minute},
		{"90m", 90 * time.Minute},
		{"1.5h", 90 * time.Minute},
		{"1", time.Hour},
		{"0", 0},
		{"1:30", 90 * time.Minute},
	} {
		got, err := ParseDuration(test.input)
		if err != nil {
			t.Fatalf("ParseDuration(%q): %v", test.input, err)
		}
		if got != test.want {
			t.Errorf("ParseDuration(%q) = %v, want %v", test.input, got, test.want)
		}
	}
	for _, input := range []string{"", "-1h", "abc", "1h30"} {
		if _, err := ParseDuration(input); err == nil {
			t.Errorf("ParseDuration(%q) unexpectedly succeeded", input)
		}
	}
	if got := FormatDuration(90 * time.Minute); got != "1h30m" {
		t.Errorf("FormatDuration(90m) = %q", got)
	}
	if got := FormatDuration(0); got != "0m" {
		t.Errorf("FormatDuration(0) = %q", got)
	}
}

func TestNormalizeScope(t *testing.T) {
	for input, want := range map[string]Scope{
		"":              ScopeGlobal,
		"global":        ScopeGlobal,
		"task":          ScopeTask,
		"support":       ScopeSupportTicket,
		"ticket":        ScopeSupportTicket,
		"supportTicket": ScopeSupportTicket,
	} {
		got, err := NormalizeScope(input)
		if err != nil {
			t.Fatalf("NormalizeScope(%q): %v", input, err)
		}
		if got != want {
			t.Errorf("NormalizeScope(%q) = %q, want %q", input, got, want)
		}
	}
	if _, err := NormalizeScope("other"); err == nil {
		t.Fatal("invalid scope was accepted")
	}
}

func TestDateRanges(t *testing.T) {
	now := time.Date(2026, 11, 18, 10, 0, 0, 0, time.UTC)
	day, err := ParseDate("today", now)
	if err != nil || DateKey(day) != "2026-11-18" {
		t.Fatalf("today = %v, %v", day, err)
	}
	week, err := WeekRangeFromValue("this", now)
	if err != nil || DateKey(week.Start) != "2026-11-16" || DateKey(week.End) != "2026-11-22" {
		t.Fatalf("week = %#v, %v", week, err)
	}
	month, err := MonthRangeFromValue("2026-02", now)
	if err != nil || DateKey(month.Start) != "2026-02-01" || DateKey(month.End) != "2026-02-28" {
		t.Fatalf("month = %#v, %v", month, err)
	}
	custom, err := CustomRange(time.Date(2026, 11, 1, 0, 0, 0, 0, time.UTC), time.Date(2026, 11, 5, 0, 0, 0, 0, time.UTC))
	if err != nil || len(EachDate(custom)) != 5 {
		t.Fatalf("custom = %#v, %v", custom, err)
	}
	if _, err := CustomRange(time.Date(2026, 11, 5, 0, 0, 0, 0, time.UTC), time.Date(2026, 11, 1, 0, 0, 0, 0, time.UTC)); err == nil {
		t.Fatal("reversed range was accepted")
	}
}

func TestSummaryExcludesLeaveHolidaysWeekendsAndFuture(t *testing.T) {
	now := time.Date(2026, 11, 20, 10, 0, 0, 0, time.UTC)
	dateRange, _ := CustomRange(time.Date(2026, 11, 16, 0, 0, 0, 0, time.UTC), time.Date(2026, 11, 22, 0, 0, 0, 0, time.UTC))
	calendar := NewCalendar(8*time.Hour, []string{"2026-11-17"}, map[string]string{"2026-11-19": "Holiday"})
	entries := []Entry{
		{ID: "one", Date: time.Date(2026, 11, 16, 0, 0, 0, 0, time.UTC), TimeSpent: 4 * time.Hour, Project: IDName{ID: "p", Name: "Project"}},
		{ID: "todo", Date: time.Date(2026, 11, 18, 0, 0, 0, 0, time.UTC), TimeSpent: 0, Project: IDName{ID: "p", Name: "Project"}},
	}
	days := Summarize(entries, dateRange, calendar, now)
	if len(days) != 7 {
		t.Fatalf("days = %d", len(days))
	}
	total := Totals(days)
	if total.Expected != 24*time.Hour || total.Logged != 4*time.Hour || total.Missing != 20*time.Hour {
		t.Fatalf("totals = %#v", total)
	}
	if days[1].Kind != DayLeave || days[3].Kind != DayHoliday || days[5].Kind != DayWeekend {
		t.Fatalf("unexpected day kinds: %#v", days)
	}
	if got := MissingDays(days); len(got) != 3 {
		t.Fatalf("missing days = %d, want 3", len(got))
	}
	weeks := GroupSummaries(days, GroupWeek)
	if len(weeks) != 1 || weeks[0].Label != "2026-W47" || weeks[0].Missing != 20*time.Hour {
		t.Fatalf("weeks = %#v", weeks)
	}
}

func TestScheduledDatesSkipNonBusinessDays(t *testing.T) {
	start := time.Date(2026, 11, 16, 0, 0, 0, 0, time.UTC)
	end := time.Date(2026, 11, 20, 0, 0, 0, 0, time.UTC)
	calendar := NewCalendar(8*time.Hour, []string{"2026-11-17"}, map[string]string{"2026-11-19": "Holiday"})
	dates := ScheduledDates(FrequencyDaily, start, end, calendar)
	want := []string{"2026-11-16", "2026-11-18", "2026-11-20"}
	if len(dates) != len(want) {
		t.Fatalf("dates = %#v", dates)
	}
	for index, date := range dates {
		if DateKey(date) != want[index] {
			t.Fatalf("dates = %#v, want %v", dates, want)
		}
	}
}

func TestTargetNumberUsesLeadingHashNumber(t *testing.T) {
	entry := Entry{Task: &IDName{ID: "task-1", Name: "#13446. Release 3"}}
	if got := entry.TargetNumber(); got != "#13446" {
		t.Fatalf("TargetNumber = %q, want #13446", got)
	}
	entry = Entry{Ticket: &IDName{ID: "ticket-1", Name: "#836. Error while executing action"}}
	if got := entry.TargetNumber(); got != "#836" {
		t.Fatalf("TargetNumber = %q, want #836", got)
	}
	entry = Entry{Task: &IDName{ID: "task-2", Name: "Label without a number"}}
	if got := entry.TargetNumber(); got != "Label without a number" {
		t.Fatalf("TargetNumber fallback = %q", got)
	}
}
