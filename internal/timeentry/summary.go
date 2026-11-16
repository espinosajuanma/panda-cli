package timeentry

import (
	"fmt"
	"sort"
	"time"
)

type DayKind string

const (
	DayBusiness DayKind = "business"
	DayWeekend  DayKind = "weekend"
	DayLeave    DayKind = "leave"
	DayHoliday  DayKind = "holiday"
)

type Calendar struct {
	MaxDaily  time.Duration
	LeaveDays map[string]bool
	Holidays  map[string]string
}

func NewCalendar(maxDaily time.Duration, leaveDays []string, holidays map[string]string) Calendar {
	calendar := Calendar{
		MaxDaily:  maxDaily,
		LeaveDays: make(map[string]bool, len(leaveDays)),
		Holidays:  make(map[string]string, len(holidays)),
	}
	for _, day := range leaveDays {
		calendar.LeaveDays[day] = true
	}
	for day, name := range holidays {
		calendar.Holidays[day] = name
	}
	return calendar
}

func (c Calendar) Kind(date time.Time) (DayKind, string) {
	key := DateKey(date)
	if name, ok := c.Holidays[key]; ok {
		return DayHoliday, name
	}
	if c.LeaveDays[key] {
		return DayLeave, ""
	}
	if date.Weekday() == time.Saturday || date.Weekday() == time.Sunday {
		return DayWeekend, ""
	}
	return DayBusiness, ""
}

type DaySummary struct {
	Date        time.Time
	Kind        DayKind
	HolidayName string
	Expected    time.Duration
	Logged      time.Duration
	Missing     time.Duration
	Overage     time.Duration
	Entries     []Entry
	IsFuture    bool
	IsWorkday   bool
}

type Grouping string

const (
	GroupDay   Grouping = "day"
	GroupWeek  Grouping = "week"
	GroupMonth Grouping = "month"
)

func ParseGrouping(value string) (Grouping, error) {
	switch value {
	case "", "day", "daily":
		return GroupDay, nil
	case "week", "weekly":
		return GroupWeek, nil
	case "month", "monthly":
		return GroupMonth, nil
	default:
		return "", fmt.Errorf("invalid grouping %q; choose day, week, or month", value)
	}
}

type PeriodSummary struct {
	Start       time.Time
	End         time.Time
	Label       string
	Expected    time.Duration
	Logged      time.Duration
	Missing     time.Duration
	Overage     time.Duration
	WorkingDays int
	Days        int
}

func Summarize(entries []Entry, dateRange DateRange, calendar Calendar, today time.Time) []DaySummary {
	today = dateOnly(today)
	byDate := make(map[string][]Entry)
	for _, entry := range entries {
		key := DateKey(entry.Date)
		byDate[key] = append(byDate[key], entry)
	}
	days := make([]DaySummary, 0, len(EachDate(dateRange)))
	for _, date := range EachDate(dateRange) {
		key := DateKey(date)
		kind, holidayName := calendar.Kind(date)
		isFuture := date.After(today)
		isWorkday := kind == DayBusiness && !isFuture
		expected := time.Duration(0)
		if isWorkday {
			expected = calendar.MaxDaily
		}
		var logged time.Duration
		for _, entry := range byDate[key] {
			logged += entry.TimeSpent
		}
		missing := time.Duration(0)
		overage := time.Duration(0)
		if isWorkday {
			if logged < expected {
				missing = expected - logged
			} else {
				overage = logged - expected
			}
		}
		days = append(days, DaySummary{
			Date:        date,
			Kind:        kind,
			HolidayName: holidayName,
			Expected:    expected,
			Logged:      logged,
			Missing:     missing,
			Overage:     overage,
			Entries:     byDate[key],
			IsFuture:    isFuture,
			IsWorkday:   isWorkday,
		})
	}
	return days
}

func MissingDays(days []DaySummary) []DaySummary {
	missing := make([]DaySummary, 0)
	for _, day := range days {
		if day.Missing > 0 {
			missing = append(missing, day)
		}
	}
	return missing
}

func GroupSummaries(days []DaySummary, grouping Grouping) []PeriodSummary {
	periods := make(map[string]*PeriodSummary)
	for _, day := range days {
		start, end, label := periodFor(day.Date, grouping)
		key := label
		period, ok := periods[key]
		if !ok {
			period = &PeriodSummary{Start: start, End: end, Label: label}
			periods[key] = period
		}
		period.Expected += day.Expected
		period.Logged += day.Logged
		period.Missing += day.Missing
		period.Overage += day.Overage
		period.Days++
		if day.Kind == DayBusiness {
			period.WorkingDays++
		}
	}
	keys := make([]string, 0, len(periods))
	for key := range periods {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	result := make([]PeriodSummary, 0, len(keys))
	for _, key := range keys {
		result = append(result, *periods[key])
	}
	return result
}

func periodFor(date time.Time, grouping Grouping) (time.Time, time.Time, string) {
	switch grouping {
	case GroupWeek:
		week := WeekRange(date)
		year, number := week.Start.ISOWeek()
		return week.Start, week.End, fmt.Sprintf("%d-W%02d", year, number)
	case GroupMonth:
		month := MonthRange(date)
		return month.Start, month.End, month.Start.Format("2006-01")
	default:
		return date, date, DateKey(date)
	}
}

func Totals(days []DaySummary) PeriodSummary {
	total := PeriodSummary{Label: "total"}
	for _, day := range days {
		total.Expected += day.Expected
		total.Logged += day.Logged
		total.Missing += day.Missing
		total.Overage += day.Overage
		total.Days++
		if day.Kind == DayBusiness {
			total.WorkingDays++
		}
	}
	if len(days) > 0 {
		total.Start = days[0].Date
		total.End = days[len(days)-1].Date
	}
	return total
}
