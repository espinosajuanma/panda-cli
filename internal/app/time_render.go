package app

import (
	"fmt"
	"io"
	"sort"
	"text/tabwriter"

	"github.com/espinosajuanma/panda-cli/internal/config"
	"github.com/espinosajuanma/panda-cli/internal/timeentry"
)

type timeJSONEntry struct {
	ID          string `json:"id"`
	Date        string `json:"date"`
	TimeSpentMs int64  `json:"timeSpentMs"`
	TimeSpent   string `json:"timeSpent"`
	Scope       string `json:"scope"`
	Project     string `json:"project"`
	ProjectID   string `json:"projectId"`
	Task        string `json:"task,omitempty"`
	TaskID      string `json:"taskId,omitempty"`
	Ticket      string `json:"ticket,omitempty"`
	TicketID    string `json:"ticketId,omitempty"`
	Notes       string `json:"notes"`
	Todo        bool   `json:"todo"`
}

func newTimeJSONEntry(entry timeentry.Entry) timeJSONEntry {
	item := timeJSONEntry{
		ID:          entry.ID,
		Date:        timeentry.DateKey(entry.Date),
		TimeSpentMs: entry.TimeSpent.Milliseconds(),
		TimeSpent:   timeentry.FormatDuration(entry.TimeSpent),
		Scope:       entry.Scope().String(),
		Project:     entry.Project.Name,
		ProjectID:   entry.Project.ID,
		Notes:       entry.Notes,
		Todo:        entry.IsTodo(),
	}
	if entry.Task != nil {
		item.Task = entry.Task.Name
		item.TaskID = entry.Task.ID
	}
	if entry.Ticket != nil {
		item.Ticket = entry.Ticket.Name
		item.TicketID = entry.Ticket.ID
	}
	return item
}

type timeJSONRange struct {
	Kind string `json:"kind"`
	From string `json:"from"`
	To   string `json:"to"`
}

func newTimeJSONRange(dateRange timeentry.DateRange) timeJSONRange {
	return timeJSONRange{Kind: string(dateRange.Kind), From: timeentry.DateKey(dateRange.Start), To: timeentry.DateKey(dateRange.End)}
}

type timeJSONPeriod struct {
	Label       string `json:"label"`
	From        string `json:"from,omitempty"`
	To          string `json:"to,omitempty"`
	ExpectedMs  int64  `json:"expectedMs"`
	LoggedMs    int64  `json:"loggedMs"`
	MissingMs   int64  `json:"missingMs"`
	OverageMs   int64  `json:"overageMs"`
	Expected    string `json:"expected"`
	Logged      string `json:"logged"`
	Missing     string `json:"missing"`
	Overage     string `json:"overage"`
	WorkingDays int    `json:"workingDays"`
	Days        int    `json:"days"`
}

func newTimeJSONPeriod(period timeentry.PeriodSummary) timeJSONPeriod {
	item := timeJSONPeriod{
		Label:       period.Label,
		ExpectedMs:  period.Expected.Milliseconds(),
		LoggedMs:    period.Logged.Milliseconds(),
		MissingMs:   period.Missing.Milliseconds(),
		OverageMs:   period.Overage.Milliseconds(),
		Expected:    timeentry.FormatDuration(period.Expected),
		Logged:      timeentry.FormatDuration(period.Logged),
		Missing:     timeentry.FormatDuration(period.Missing),
		Overage:     timeentry.FormatDuration(period.Overage),
		WorkingDays: period.WorkingDays,
		Days:        period.Days,
	}
	if !period.Start.IsZero() {
		item.From = timeentry.DateKey(period.Start)
	}
	if !period.End.IsZero() {
		item.To = timeentry.DateKey(period.End)
	}
	return item
}

type timeJSONDay struct {
	Date       string          `json:"date"`
	Weekday    string          `json:"weekday"`
	Kind       string          `json:"kind"`
	Holiday    string          `json:"holiday,omitempty"`
	Future     bool            `json:"future"`
	ExpectedMs int64           `json:"expectedMs"`
	LoggedMs   int64           `json:"loggedMs"`
	MissingMs  int64           `json:"missingMs"`
	OverageMs  int64           `json:"overageMs"`
	Expected   string          `json:"expected"`
	Logged     string          `json:"logged"`
	Missing    string          `json:"missing"`
	Overage    string          `json:"overage"`
	Entries    []timeJSONEntry `json:"entries"`
}

func newTimeJSONDay(day timeentry.DaySummary, todosOnly bool) timeJSONDay {
	entries := make([]timeJSONEntry, 0, len(day.Entries))
	for _, entry := range day.Entries {
		if todosOnly && !entry.IsTodo() {
			continue
		}
		entries = append(entries, newTimeJSONEntry(entry))
	}
	return timeJSONDay{
		Date:       timeentry.DateKey(day.Date),
		Weekday:    day.Date.Format("Mon"),
		Kind:       string(day.Kind),
		Holiday:    day.HolidayName,
		Future:     day.IsFuture,
		ExpectedMs: day.Expected.Milliseconds(),
		LoggedMs:   day.Logged.Milliseconds(),
		MissingMs:  day.Missing.Milliseconds(),
		OverageMs:  day.Overage.Milliseconds(),
		Expected:   timeentry.FormatDuration(day.Expected),
		Logged:     timeentry.FormatDuration(day.Logged),
		Missing:    timeentry.FormatDuration(day.Missing),
		Overage:    timeentry.FormatDuration(day.Overage),
		Entries:    entries,
	}
}

func renderTimeCreateJSON(out io.Writer, entries []timeentry.Entry, failures []timeCreationFailure, warnings []string) error {
	items := make([]timeJSONEntry, 0, len(entries))
	for _, entry := range entries {
		items = append(items, newTimeJSONEntry(entry))
	}
	return writeTimeJSON(out, map[string]any{
		"schemaVersion": 1,
		"entries":       items,
		"failures":      failures,
		"warnings":      warnings,
		"created":       len(items),
		"failed":        len(failures),
	})
}

func renderTimeEntryJSON(out io.Writer, entry timeentry.Entry) error {
	return writeTimeJSON(out, map[string]any{"schemaVersion": 1, "entry": newTimeJSONEntry(entry)})
}

func renderTimeRemoveJSON(out io.Writer, entry timeentry.Entry) error {
	return writeTimeJSON(out, map[string]any{"schemaVersion": 1, "removed": newTimeJSONEntry(entry)})
}

func renderTimeListJSON(out io.Writer, dateRange timeentry.DateRange, options timeRangeOptions, scopes map[timeentry.Scope]bool, project *config.Project, days []timeentry.DaySummary, _ []timeentry.Entry) error {
	items := make([]timeJSONDay, 0, len(days))
	for _, day := range days {
		items = append(items, newTimeJSONDay(day, options.todos))
	}
	filters := map[string]any{
		"missing": options.missing,
		"todos":   options.todos,
		"allDays": options.allDays,
	}
	if project != nil {
		filters["project"] = map[string]any{"id": project.ID, "name": project.Name}
	}
	scopeNames := make([]string, 0, len(scopes))
	for scope := range scopes {
		scopeNames = append(scopeNames, scope.String())
	}
	sort.Strings(scopeNames)
	filters["scopes"] = scopeNames
	return writeTimeJSON(out, map[string]any{
		"schemaVersion": 1,
		"range":         newTimeJSONRange(dateRange),
		"filters":       filters,
		"days":          items,
		"totals":        newTimeJSONPeriod(timeentry.Totals(days)),
	})
}

func renderTimeSummaryJSON(out io.Writer, dateRange timeentry.DateRange, grouping timeentry.Grouping, scopes map[timeentry.Scope]bool, project *config.Project, periods []timeentry.PeriodSummary, total timeentry.PeriodSummary) error {
	items := make([]timeJSONPeriod, 0, len(periods))
	for _, period := range periods {
		items = append(items, newTimeJSONPeriod(period))
	}
	filters := map[string]any{"grouping": string(grouping)}
	if project != nil {
		filters["project"] = map[string]any{"id": project.ID, "name": project.Name}
	}
	scopeNames := make([]string, 0, len(scopes))
	for scope := range scopes {
		scopeNames = append(scopeNames, scope.String())
	}
	sort.Strings(scopeNames)
	filters["scopes"] = scopeNames
	return writeTimeJSON(out, map[string]any{
		"schemaVersion": 1,
		"range":         newTimeJSONRange(dateRange),
		"filters":       filters,
		"periods":       items,
		"totals":        newTimeJSONPeriod(total),
	})
}

func renderTimeList(out io.Writer, dateRange timeentry.DateRange, options timeRangeOptions, days []timeentry.DaySummary, _ []timeentry.Entry) error {
	fmt.Fprintf(out, "Time entries %s to %s\n\n", timeentry.DateKey(dateRange.Start), timeentry.DateKey(dateRange.End))
	if len(days) == 0 {
		fmt.Fprintln(out, "No matching time entries or missing-hour days.")
		return nil
	}
	writer := tabwriter.NewWriter(out, 0, 4, 2, ' ', 0)
	fmt.Fprintln(writer, "DATE\tTIME\tSCOPE\tPROJECT\tTASK/TICKET\tNOTES\tID")
	for _, day := range days {
		entries := day.Entries
		if options.todos {
			entries = entries[:0:0]
			for _, entry := range day.Entries {
				if entry.IsTodo() {
					entries = append(entries, entry)
				}
			}
		}
		if len(entries) > 0 {
			for _, entry := range entries {
				notes := entry.Notes
				if !options.wide {
					notes = truncateRunes(notes, 60)
				}
				target := entry.Target()
				if target == "" {
					target = "-"
				}
				duration := timeentry.FormatDuration(entry.TimeSpent)
				if entry.IsTodo() {
					duration = "TODO"
				}
				fmt.Fprintf(writer, "%s\t%s\t%s\t%s\t%s\t%s\t%s\n",
					timeentry.DateKey(entry.Date), duration, entry.Scope(), entry.Project.Name, target, notes, entry.ID)
			}
		}
		if err := writer.Flush(); err != nil {
			return err
		}
		status := ""
		switch day.Kind {
		case timeentry.DayWeekend:
			status = " · weekend"
		case timeentry.DayLeave:
			status = " · leave"
		case timeentry.DayHoliday:
			status = " · holiday"
			if day.HolidayName != "" {
				status += " (" + day.HolidayName + ")"
			}
		}
		if day.IsFuture {
			status += " · future"
		}
		if len(entries) == 0 {
			if day.Missing > 0 {
				fmt.Fprintf(out, "%s%s: no entries · %s missing\n", timeentry.DateKey(day.Date), status, timeentry.FormatDuration(day.Missing))
			}
			continue
		}
		line := fmt.Sprintf("%s%s: %s logged", timeentry.DateKey(day.Date), status, timeentry.FormatDuration(day.Logged))
		if day.Expected > 0 {
			line += fmt.Sprintf(" / %s target · %s missing", timeentry.FormatDuration(day.Expected), timeentry.FormatDuration(day.Missing))
			if day.Overage > 0 {
				line += fmt.Sprintf(" · %s over", timeentry.FormatDuration(day.Overage))
			}
		}
		fmt.Fprintln(out, line)
	}
	total := timeentry.Totals(days)
	fmt.Fprintf(out, "\nTotal: %s logged · %s expected · %s missing · %s over\n",
		timeentry.FormatDuration(total.Logged), timeentry.FormatDuration(total.Expected),
		timeentry.FormatDuration(total.Missing), timeentry.FormatDuration(total.Overage))
	return nil
}

func renderTimeSummary(out io.Writer, dateRange timeentry.DateRange, grouping timeentry.Grouping, periods []timeentry.PeriodSummary, total timeentry.PeriodSummary) error {
	fmt.Fprintf(out, "Time summary %s to %s (%s)\n\n", timeentry.DateKey(dateRange.Start), timeentry.DateKey(dateRange.End), grouping)
	writer := tabwriter.NewWriter(out, 0, 4, 2, ' ', 0)
	fmt.Fprintln(writer, "PERIOD\tEXPECTED\tLOGGED\tMISSING\tOVERAGE\tWORKDAYS")
	for _, period := range periods {
		fmt.Fprintf(writer, "%s\t%s\t%s\t%s\t%s\t%d\n",
			period.Label, timeentry.FormatDuration(period.Expected), timeentry.FormatDuration(period.Logged),
			timeentry.FormatDuration(period.Missing), timeentry.FormatDuration(period.Overage), period.WorkingDays)
	}
	if err := writer.Flush(); err != nil {
		return err
	}
	fmt.Fprintf(out, "\nTotal: %s expected · %s logged · %s missing · %s over · %d workdays\n",
		timeentry.FormatDuration(total.Expected), timeentry.FormatDuration(total.Logged),
		timeentry.FormatDuration(total.Missing), timeentry.FormatDuration(total.Overage), total.WorkingDays)
	return nil
}

func truncateRunes(value string, limit int) string {
	runes := []rune(value)
	if len(runes) <= limit {
		return value
	}
	return string(runes[:limit]) + "…"
}
