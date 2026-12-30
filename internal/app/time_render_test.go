package app

import (
	"strings"
	"testing"
	"time"
	"unicode/utf8"

	"github.com/jmespinosa-slingr/panda-cli/internal/timeentry"
)

func testTimeRenderEntry(id, date, projectID, projectName string, duration time.Duration, notes string) timeentry.Entry {
	parsed, err := time.Parse("2006-01-02", date)
	if err != nil {
		panic(err)
	}
	return timeentry.Entry{
		ID:        id,
		Date:      parsed,
		Project:   timeentry.IDName{ID: projectID, Name: projectName},
		TimeSpent: duration,
		Notes:     notes,
	}
}

func testTimeRenderDay(date string, entries ...timeentry.Entry) timeentry.DaySummary {
	parsed, err := time.Parse("2006-01-02", date)
	if err != nil {
		panic(err)
	}
	var logged time.Duration
	for _, entry := range entries {
		logged += entry.TimeSpent
	}
	expected := 8 * time.Hour
	missing := time.Duration(0)
	if logged < expected {
		missing = expected - logged
	}
	return timeentry.DaySummary{
		Date:     parsed,
		Kind:     timeentry.DayBusiness,
		Expected: expected,
		Logged:   logged,
		Missing:  missing,
		Entries:  entries,
	}
}

func TestRenderTimeListGroupsByDayAndProject(t *testing.T) {
	dateRange := timeentry.DayRange(mustParseTimeDate(t, "2026-11-16"))
	entries := []timeentry.Entry{
		testTimeRenderEntry("entry-1", "2026-11-16", "project-b", "Beta", time.Hour, "Beta work"),
		testTimeRenderEntry("entry-2", "2026-11-16", "project-a", "Alpha", 2*time.Hour, "Alpha work"),
		testTimeRenderEntry("entry-3", "2026-11-16", "project-a", "Alpha", 30*time.Minute, "More alpha work"),
	}
	days := []timeentry.DaySummary{testTimeRenderDay("2026-11-16", entries...)}

	var output strings.Builder
	if err := renderTimeListWithWidth(&output, &output, dateRange, timeRangeOptions{}, days, 0); err != nil {
		t.Fatal(err)
	}
	text := output.String()
	if !strings.Contains(text, "2026-11-16: 3h30m logged / 8h target · 4h30m missing") {
		t.Errorf("day heading missing from output:\n%s", text)
	}
	if strings.Count(text, "\nAlpha\n") != 1 || strings.Count(text, "\nBeta\n") != 1 {
		t.Errorf("entries were not grouped once per project:\n%s", text)
	}
	if strings.Index(text, "\nAlpha\n") > strings.Index(text, "\nBeta\n") {
		t.Errorf("project groups are not sorted by name:\n%s", text)
	}
	tables := 0
	for _, line := range strings.Split(text, "\n") {
		if strings.HasPrefix(line, "TIME") {
			tables++
			if got := strings.Join(strings.Fields(line), " "); got != "TIME SCOPE TASK/TICKET NOTES" {
				t.Errorf("unexpected table header %q", line)
			}
		}
	}
	if tables != 2 {
		t.Errorf("expected one table per project:\n%s", text)
	}
	for _, unexpected := range []string{"DATE", "entry-1", "entry-2", "entry-3"} {
		if strings.Contains(text, unexpected) {
			t.Errorf("default output should not contain %q:\n%s", unexpected, text)
		}
	}
}

func TestRenderTimeListVerboseShowsIDLast(t *testing.T) {
	dateRange := timeentry.DayRange(mustParseTimeDate(t, "2026-11-16"))
	entries := []timeentry.Entry{testTimeRenderEntry("entry-1", "2026-11-16", "project-a", "Alpha", time.Hour, "Work")}
	days := []timeentry.DaySummary{testTimeRenderDay("2026-11-16", entries...)}

	var output strings.Builder
	if err := renderTimeListWithWidth(&output, &output, dateRange, timeRangeOptions{verbose: true}, days, 0); err != nil {
		t.Fatal(err)
	}
	text := output.String()
	header := ""
	for _, line := range strings.Split(text, "\n") {
		if strings.HasPrefix(line, "TIME") {
			header = line
			break
		}
	}
	if got := strings.Join(strings.Fields(header), " "); got != "TIME SCOPE TASK/TICKET NOTES ID" {
		t.Errorf("verbose header = %q, want ID last:\n%s", got, text)
	}
	if !strings.Contains(text, "entry-1") {
		t.Errorf("verbose output should include the entry ID:\n%s", text)
	}
}

func TestRenderTimeListWideKeepsFullNotes(t *testing.T) {
	dateRange := timeentry.DayRange(mustParseTimeDate(t, "2026-11-16"))
	notes := "This note is deliberately long so it would previously have been truncated by the old sixty character limit"
	entries := []timeentry.Entry{testTimeRenderEntry("entry-1", "2026-11-16", "project-a", "Alpha", time.Hour, notes)}
	days := []timeentry.DaySummary{testTimeRenderDay("2026-11-16", entries...)}

	var output strings.Builder
	if err := renderTimeListWithWidth(&output, &output, dateRange, timeRangeOptions{wide: true}, days, 0); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(output.String(), notes) {
		t.Errorf("wide output should keep the full note:\n%s", output.String())
	}
}

func TestRenderTimeProjectTableDropsColumnsAndTruncatesNotes(t *testing.T) {
	entries := []timeentry.Entry{testTimeRenderEntry("entry-1", "2026-11-16", "project-a", "Alpha", time.Hour, "This note is long enough to wrap across several narrow table lines")}
	var output strings.Builder
	if err := renderTimeProjectTable(&output, &output, entries, 30, false); err != nil {
		t.Fatal(err)
	}
	text := output.String()
	for _, hidden := range []string{"SCOPE", "TASK/TICKET", "ID"} {
		if strings.Contains(text, hidden) {
			t.Errorf("narrow table retained %q:\n%s", hidden, text)
		}
	}
	for _, shown := range []string{"TIME", "NOTES", "This", "..."} {
		if !strings.Contains(text, shown) {
			t.Errorf("narrow table is missing %q:\n%s", shown, text)
		}
	}
	if strings.Contains(text, "lines") {
		t.Errorf("narrow table should truncate instead of wrapping the full note:\n%s", text)
	}
	lines := strings.Split(strings.TrimSuffix(text, "\n"), "\n")
	if len(lines) != 2 {
		t.Errorf("truncated note should stay on one line, got %d lines:\n%s", len(lines), text)
	}
	for _, line := range lines {
		if width := utf8.RuneCountInString(line); width > 30 {
			t.Errorf("responsive output line has %d columns, want at most 30: %q", width, line)
		}
	}
}

func TestRenderTimeProjectTableShowsTargetNumbers(t *testing.T) {
	taskEntry := testTimeRenderEntry("entry-1", "2026-11-16", "project-a", "Alpha", time.Hour, "Task work")
	taskEntry.Task = &timeentry.IDName{ID: "task-1", Name: "#13446. Release 3"}
	ticketEntry := testTimeRenderEntry("entry-2", "2026-11-16", "project-a", "Alpha", time.Hour, "Ticket work")
	ticketEntry.Ticket = &timeentry.IDName{ID: "ticket-1", Name: "#836. Error while executing \"modify\" action"}
	fallbackEntry := testTimeRenderEntry("entry-3", "2026-11-16", "project-a", "Alpha", time.Hour, "Fallback work")
	fallbackEntry.Task = &timeentry.IDName{ID: "task-2", Name: "Label without a number"}

	var output strings.Builder
	if err := renderTimeProjectTable(&output, &output, []timeentry.Entry{taskEntry, ticketEntry, fallbackEntry}, 0, false); err != nil {
		t.Fatal(err)
	}
	text := output.String()
	for _, expected := range []string{"#13446", "#836", "Label without a number"} {
		if !strings.Contains(text, expected) {
			t.Errorf("output is missing %q:\n%s", expected, text)
		}
	}
	for _, unexpected := range []string{"Release 3", "modify"} {
		if strings.Contains(text, unexpected) {
			t.Errorf("output should not include full target label %q:\n%s", unexpected, text)
		}
	}
}

func TestParseTimeRangeOptionsVerbose(t *testing.T) {
	for _, args := range [][]string{{"--verbose"}, {"-v"}} {
		options, err := parseTimeRangeOptions(args)
		if err != nil || !options.verbose {
			t.Fatalf("parseTimeRangeOptions(%#v) = %#v, %v; want verbose", args, options, err)
		}
	}
}

func mustParseTimeDate(t *testing.T, value string) time.Time {
	t.Helper()
	parsed, err := time.Parse("2006-01-02", value)
	if err != nil {
		t.Fatal(err)
	}
	return parsed
}
