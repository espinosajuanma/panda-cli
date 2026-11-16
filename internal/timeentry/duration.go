package timeentry

import (
	"errors"
	"fmt"
	"regexp"
	"strconv"
	"strings"
	"time"
)

var durationPart = regexp.MustCompile(`(\d+(?:\.\d+)?)\s*([hm])`)

func ParseDuration(value string) (time.Duration, error) {
	value = strings.ToLower(strings.TrimSpace(value))
	if value == "" {
		return 0, errors.New("time spent cannot be empty")
	}
	if strings.Contains(value, ":") {
		parts := strings.Split(value, ":")
		if len(parts) != 2 {
			return 0, fmt.Errorf("invalid duration %q; use values like 1h, 1h30m, 90m, or 1.5h", value)
		}
		hours, err := strconv.ParseFloat(strings.TrimSpace(parts[0]), 64)
		if err != nil {
			return 0, fmt.Errorf("invalid duration %q", value)
		}
		minutes, err := strconv.Atoi(strings.TrimSpace(parts[1]))
		if err != nil || minutes < 0 || minutes >= 60 {
			return 0, fmt.Errorf("invalid duration %q; minutes must be between 0 and 59", value)
		}
		if hours < 0 {
			return 0, errors.New("time spent cannot be negative")
		}
		return time.Duration(hours*float64(time.Hour)) + time.Duration(minutes)*time.Minute, nil
	}

	matches := durationPart.FindAllStringSubmatch(value, -1)
	if len(matches) > 0 {
		remainder := durationPart.ReplaceAllString(value, "")
		if strings.TrimSpace(remainder) != "" {
			return 0, fmt.Errorf("invalid duration %q; use values like 1h, 1h30m, 90m, or 1.5h", value)
		}
		var total time.Duration
		for _, match := range matches {
			amount, err := strconv.ParseFloat(match[1], 64)
			if err != nil {
				return 0, fmt.Errorf("invalid duration %q", value)
			}
			if match[2] == "h" {
				total += time.Duration(amount * float64(time.Hour))
			} else {
				total += time.Duration(amount * float64(time.Minute))
			}
		}
		if total < 0 {
			return 0, errors.New("time spent cannot be negative")
		}
		return total, nil
	}

	hours, err := strconv.ParseFloat(value, 64)
	if err != nil {
		return 0, fmt.Errorf("invalid duration %q; use values like 1h, 1h30m, 90m, or 1.5h", value)
	}
	if hours < 0 {
		return 0, errors.New("time spent cannot be negative")
	}
	return time.Duration(hours * float64(time.Hour)), nil
}

func FormatDuration(value time.Duration) string {
	if value <= 0 {
		return "0m"
	}
	value = value.Round(time.Minute)
	hours := int(value / time.Hour)
	minutes := int((value % time.Hour) / time.Minute)
	switch {
	case hours > 0 && minutes > 0:
		return fmt.Sprintf("%dh%dm", hours, minutes)
	case hours > 0:
		return fmt.Sprintf("%dh", hours)
	default:
		return fmt.Sprintf("%dm", minutes)
	}
}

func FormatHours(hours float64) string {
	return FormatDuration(time.Duration(hours * float64(time.Hour)))
}
