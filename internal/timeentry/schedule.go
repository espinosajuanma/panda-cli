package timeentry

import (
	"fmt"
	"strings"
	"time"
)

const MaxScheduleEntries = 50

type Frequency string

const (
	FrequencyDaily    Frequency = "daily"
	FrequencyWeekly   Frequency = "weekly"
	FrequencyBiweekly Frequency = "biweekly"
)

func ParseFrequency(value string) (Frequency, error) {
	switch strings.ToLower(strings.TrimSpace(value)) {
	case "", "daily", "businessdaily", "business-daily":
		return FrequencyDaily, nil
	case "weekly":
		return FrequencyWeekly, nil
	case "biweekly", "fortnightly":
		return FrequencyBiweekly, nil
	default:
		return "", fmt.Errorf("invalid schedule frequency %q; choose daily, weekly, or biweekly", value)
	}
}

func ScheduledDates(frequency Frequency, start, end time.Time, calendar Calendar) []time.Time {
	start, end = dateOnly(start), dateOnly(end)
	if end.Before(start) {
		return nil
	}
	isBusiness := func(date time.Time) bool {
		kind, _ := calendar.Kind(date)
		return kind == DayBusiness
	}
	dates := make([]time.Time, 0)
	if frequency == FrequencyDaily {
		for date := start; !date.After(end) && len(dates) < MaxScheduleEntries; date = date.AddDate(0, 0, 1) {
			if isBusiness(date) {
				dates = append(dates, date)
			}
		}
		return dates
	}
	cadence := 7
	if frequency == FrequencyBiweekly {
		cadence = 14
	}
	date := start
	for !date.After(end) && !isBusiness(date) {
		date = date.AddDate(0, 0, 1)
	}
	for !date.After(end) && len(dates) < MaxScheduleEntries {
		if isBusiness(date) {
			dates = append(dates, date)
		}
		date = date.AddDate(0, 0, cadence)
	}
	return dates
}
