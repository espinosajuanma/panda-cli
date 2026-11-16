package timeentry

import (
	"encoding/json"
	"fmt"
	"strconv"
	"strings"
	"time"
)

const dateLayout = "2006-01-02"

type RangeKind string

const (
	RangeDay    RangeKind = "day"
	RangeWeek   RangeKind = "week"
	RangeMonth  RangeKind = "month"
	RangeCustom RangeKind = "custom"
)

type DateRange struct {
	Start time.Time
	End   time.Time
	Kind  RangeKind
}

func ParseDate(value string, now time.Time) (time.Time, error) {
	value = strings.ToLower(strings.TrimSpace(value))
	switch value {
	case "", "today":
		return dateOnly(now), nil
	case "yesterday":
		return dateOnly(now.AddDate(0, 0, -1)), nil
	case "tomorrow":
		return dateOnly(now.AddDate(0, 0, 1)), nil
	}
	parsed, err := time.ParseInLocation(dateLayout, value, now.Location())
	if err != nil {
		return time.Time{}, fmt.Errorf("invalid date %q; use YYYY-MM-DD, today, yesterday, or tomorrow", value)
	}
	return parsed, nil
}

func dateOnly(value time.Time) time.Time {
	return time.Date(value.Year(), value.Month(), value.Day(), 0, 0, 0, 0, value.Location())
}

func DateKey(value time.Time) string {
	return value.Format(dateLayout)
}

func DayRange(date time.Time) DateRange {
	date = dateOnly(date)
	return DateRange{Start: date, End: date, Kind: RangeDay}
}

func WeekRange(anchor time.Time) DateRange {
	anchor = dateOnly(anchor)
	offset := (int(anchor.Weekday()) + 6) % 7
	start := anchor.AddDate(0, 0, -offset)
	return DateRange{Start: start, End: start.AddDate(0, 0, 6), Kind: RangeWeek}
}

func MonthRange(anchor time.Time) DateRange {
	anchor = dateOnly(anchor)
	start := time.Date(anchor.Year(), anchor.Month(), 1, 0, 0, 0, 0, anchor.Location())
	return DateRange{Start: start, End: start.AddDate(0, 1, -1), Kind: RangeMonth}
}

func CustomRange(from, to time.Time) (DateRange, error) {
	from, to = dateOnly(from), dateOnly(to)
	if to.Before(from) {
		return DateRange{}, fmt.Errorf("end date %s is before start date %s", DateKey(to), DateKey(from))
	}
	return DateRange{Start: from, End: to, Kind: RangeCustom}, nil
}

func WeekRangeFromValue(value string, now time.Time) (DateRange, error) {
	value = strings.ToLower(strings.TrimSpace(value))
	switch value {
	case "", "this":
		return WeekRange(now), nil
	case "last":
		return WeekRange(now.AddDate(0, 0, -7)), nil
	}
	parts := strings.Split(value, "-w")
	if len(parts) != 2 {
		return DateRange{}, fmt.Errorf("invalid week %q; use this, last, or YYYY-Www", value)
	}
	year, err := strconv.Atoi(parts[0])
	if err != nil {
		return DateRange{}, fmt.Errorf("invalid week %q; use this, last, or YYYY-Www", value)
	}
	week, err := strconv.Atoi(parts[1])
	if err != nil || week < 1 || week > 53 {
		return DateRange{}, fmt.Errorf("invalid week %q; week must be between 1 and 53", value)
	}
	jan4 := time.Date(year, time.January, 4, 0, 0, 0, 0, now.Location())
	offset := (int(jan4.Weekday()) + 6) % 7
	firstMonday := jan4.AddDate(0, 0, -offset)
	start := firstMonday.AddDate(0, 0, (week-1)*7)
	return DateRange{Start: start, End: start.AddDate(0, 0, 6), Kind: RangeWeek}, nil
}

func MonthRangeFromValue(value string, now time.Time) (DateRange, error) {
	value = strings.ToLower(strings.TrimSpace(value))
	switch value {
	case "", "this":
		return MonthRange(now), nil
	case "last":
		return MonthRange(now.AddDate(0, -1, 0)), nil
	}
	parsed, err := time.ParseInLocation("2006-01", value, now.Location())
	if err != nil {
		return DateRange{}, fmt.Errorf("invalid month %q; use this, last, or YYYY-MM", value)
	}
	return MonthRange(parsed), nil
}

func EachDate(dateRange DateRange) []time.Time {
	var dates []time.Time
	for date := dateOnly(dateRange.Start); !date.After(dateRange.End); date = date.AddDate(0, 0, 1) {
		dates = append(dates, date)
	}
	return dates
}

func ParseAPIDate(value any, location *time.Location) (time.Time, string, error) {
	if location == nil {
		location = time.Local
	}
	switch typed := value.(type) {
	case string:
		text := strings.TrimSpace(typed)
		if text == "" {
			return time.Time{}, "", fmt.Errorf("entry date is empty")
		}
		parsed, err := time.ParseInLocation(dateLayout, text[:min(len(text), 10)], location)
		if err == nil {
			return parsed, text, nil
		}
		parsed, err = time.Parse(time.RFC3339, text)
		if err != nil {
			parsed, err = time.Parse("2006-01-02 15:04:05", text)
		}
		if err != nil {
			return time.Time{}, "", fmt.Errorf("invalid entry date %q", text)
		}
		parsed = parsed.In(location)
		return dateOnly(parsed), text, nil
	case float64:
		return dateOnly(time.UnixMilli(int64(typed)).In(location)), strconv.FormatInt(int64(typed), 10), nil
	case int64:
		return dateOnly(time.UnixMilli(typed).In(location)), strconv.FormatInt(typed, 10), nil
	case int:
		return dateOnly(time.UnixMilli(int64(typed)).In(location)), strconv.Itoa(typed), nil
	case json.Number:
		millis, err := typed.Int64()
		if err != nil {
			return time.Time{}, "", err
		}
		return dateOnly(time.UnixMilli(millis).In(location)), typed.String(), nil
	default:
		return time.Time{}, "", fmt.Errorf("unsupported entry date value %v", value)
	}
}
