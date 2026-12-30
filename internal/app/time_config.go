package app

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"sort"
	"strings"
	"time"

	"github.com/jmespinosa-slingr/panda-cli/internal/config"
	"github.com/jmespinosa-slingr/panda-cli/internal/solutions"
	"github.com/jmespinosa-slingr/panda-cli/internal/timeentry"
)

func ensureTimeConfig(cfg *config.Config) *config.TimeConfig {
	if cfg.Time == nil {
		cfg.Time = &config.TimeConfig{}
	}
	return cfg.Time
}

func timeConfigCommand(ctx context.Context, cfg *config.Config, client *solutions.Client, args []string, out io.Writer) error {
	jsonOutput := false
	filtered := make([]string, 0, len(args))
	for _, arg := range args {
		if arg == "--json" {
			jsonOutput = true
			continue
		}
		filtered = append(filtered, arg)
	}
	args = filtered
	if len(args) == 0 || (len(args) == 1 && (args[0] == "show" || args[0] == "list")) {
		return renderTimeConfig(cfg, jsonOutput, out)
	}
	switch args[0] {
	case "set":
		if len(args) != 3 {
			return errors.New("usage: panda time config set project|scope|max-hours <value>")
		}
		setting, value := args[1], args[2]
		switch setting {
		case "project":
			if err := requireLogin(cfg); err != nil {
				return err
			}
			project, err := resolveTimeProject(ctx, client, cfg, value)
			if err != nil {
				return err
			}
			settings := ensureTimeConfig(cfg)
			settings.DefaultProject = &config.Project{ID: project.ID, Name: project.Name}
			if err := cfg.Save(); err != nil {
				return fmt.Errorf("save configuration: %w", err)
			}
			if jsonOutput {
				return renderTimeConfig(cfg, true, out)
			}
			fmt.Fprintf(out, "Set default time-tracking project to %s (%s).\n", project.Name, project.ID)
			return nil
		case "scope":
			scope, err := timeentry.NormalizeScope(value)
			if err != nil {
				return err
			}
			settings := ensureTimeConfig(cfg)
			settings.DefaultScope = scope.String()
			if err := settings.Normalize(); err != nil {
				return err
			}
			if err := cfg.Save(); err != nil {
				return fmt.Errorf("save configuration: %w", err)
			}
			if jsonOutput {
				return renderTimeConfig(cfg, true, out)
			}
			fmt.Fprintf(out, "Set default time-tracking scope to %s.\n", scope)
			return nil
		case "max-hours", "hours":
			duration, err := timeentry.ParseDuration(value)
			if err != nil {
				return err
			}
			if duration <= 0 || duration > 24*time.Hour {
				return errors.New("max daily hours must be greater than 0 and at most 24")
			}
			settings := ensureTimeConfig(cfg)
			settings.MaxDailyHours = duration.Hours()
			if err := settings.Normalize(); err != nil {
				return err
			}
			if err := cfg.Save(); err != nil {
				return fmt.Errorf("save configuration: %w", err)
			}
			if jsonOutput {
				return renderTimeConfig(cfg, true, out)
			}
			fmt.Fprintf(out, "Set maximum daily time to %s.\n", timeentry.FormatDuration(duration))
			return nil
		default:
			return suggestionError("time config setting", setting, []string{"project", "scope", "max-hours"})
		}
	case "unset", "clear":
		if len(args) != 2 {
			return errors.New("usage: panda time config unset project|scope|max-hours")
		}
		settings := ensureTimeConfig(cfg)
		switch args[1] {
		case "project":
			settings.DefaultProject = nil
		case "scope":
			settings.DefaultScope = ""
		case "max-hours", "hours":
			settings.MaxDailyHours = 0
		default:
			return suggestionError("time config setting", args[1], []string{"project", "scope", "max-hours"})
		}
		if err := settings.Normalize(); err != nil {
			return err
		}
		if err := cfg.Save(); err != nil {
			return fmt.Errorf("save configuration: %w", err)
		}
		if jsonOutput {
			return renderTimeConfig(cfg, true, out)
		}
		fmt.Fprintf(out, "Cleared time-tracking setting %s.\n", args[1])
		return nil
	default:
		return suggestionError("time config subcommand", args[0], []string{"show", "set", "unset"})
	}
}

func renderTimeConfig(cfg *config.Config, jsonOutput bool, out io.Writer) error {
	settings := cfg.TimeSettings()
	if jsonOutput {
		document := map[string]any{
			"schemaVersion":  1,
			"defaultProject": settings.DefaultProject,
			"defaultScope":   settings.DefaultScope,
			"maxDailyHours":  settings.MaxDailyHours,
			"maxDailyTime":   timeentry.FormatHours(settings.MaxDailyHours),
			"leaveDays":      settings.LeaveDays,
			"holidays":       settings.Holidays,
		}
		return writeTimeJSON(out, document)
	}
	project := "not set"
	if settings.DefaultProject != nil {
		project = fmt.Sprintf("%s (%s)", settings.DefaultProject.Name, settings.DefaultProject.ID)
	}
	if settings.DefaultProject == nil && cfg.Project != nil {
		project = fmt.Sprintf("%s (%s) [active project fallback]", cfg.Project.Name, cfg.Project.ID)
	}
	fmt.Fprintf(out, "Default project: %s\n", project)
	fmt.Fprintf(out, "Default scope:   %s\n", settings.DefaultScope)
	fmt.Fprintf(out, "Max daily time:  %s (%.2fh)\n", timeentry.FormatHours(settings.MaxDailyHours), settings.MaxDailyHours)
	fmt.Fprintf(out, "Leave days:      %d\n", len(settings.LeaveDays))
	if len(settings.LeaveDays) > 0 {
		fmt.Fprintf(out, "  %s\n", strings.Join(settings.LeaveDays, ", "))
	}
	fmt.Fprintf(out, "Holidays:        %d\n", len(settings.Holidays))
	for _, holiday := range settings.Holidays {
		if holiday.Name != "" {
			fmt.Fprintf(out, "  %s  %s\n", holiday.Date, holiday.Name)
		} else {
			fmt.Fprintf(out, "  %s\n", holiday.Date)
		}
	}
	return nil
}

func timeLeave(cfg *config.Config, args []string, out io.Writer) error {
	if len(args) == 0 {
		return errors.New("usage: panda time leave add|remove|list [dates...] [--json]")
	}
	action := args[0]
	jsonOutput := false
	var values []string
	for _, arg := range args[1:] {
		if arg == "--json" {
			jsonOutput = true
			continue
		}
		values = append(values, arg)
	}
	settings := ensureTimeConfig(cfg)
	settings.LeaveDays = append([]string(nil), cfg.TimeSettings().LeaveDays...)
	switch action {
	case "list":
		if len(values) != 0 {
			return errors.New("usage: panda time leave list [--json]")
		}
		if jsonOutput {
			return writeTimeJSON(out, map[string]any{"schemaVersion": 1, "leaveDays": settings.LeaveDays})
		}
		for _, day := range settings.LeaveDays {
			fmt.Fprintln(out, day)
		}
		if len(settings.LeaveDays) == 0 {
			fmt.Fprintln(out, "No leave days marked.")
		}
		return nil
	case "add", "remove":
		if len(values) == 0 {
			return fmt.Errorf("usage: panda time leave %s <date...> [--json]", action)
		}
		dates, err := parseTimeDates(values)
		if err != nil {
			return err
		}
		if action == "add" {
			settings.LeaveDays = append(settings.LeaveDays, dates...)
		} else {
			remove := make(map[string]bool, len(dates))
			for _, date := range dates {
				remove[date] = true
			}
			kept := settings.LeaveDays[:0]
			for _, day := range settings.LeaveDays {
				if !remove[day] {
					kept = append(kept, day)
				}
			}
			settings.LeaveDays = kept
		}
		if err := settings.Normalize(); err != nil {
			return err
		}
		if err := cfg.Save(); err != nil {
			return fmt.Errorf("save configuration: %w", err)
		}
		if jsonOutput {
			return writeTimeJSON(out, map[string]any{"schemaVersion": 1, "action": action, "leaveDays": settings.LeaveDays})
		}
		if action == "add" {
			fmt.Fprintf(out, "Marked leave: %s.\n", strings.Join(dates, ", "))
		} else {
			fmt.Fprintf(out, "Removed leave: %s.\n", strings.Join(dates, ", "))
		}
		return nil
	default:
		return suggestionError("time leave action", action, []string{"add", "remove", "list"})
	}
}

func timeHoliday(cfg *config.Config, args []string, out io.Writer) error {
	if len(args) == 0 {
		return errors.New("usage: panda time holiday add|remove|list [dates...] [--name <name>] [--json]")
	}
	action := args[0]
	jsonOutput := false
	name := ""
	var values []string
	for index := 1; index < len(args); index++ {
		arg := args[index]
		switch {
		case arg == "--json":
			jsonOutput = true
		case arg == "--name" || arg == "-n":
			if index+1 >= len(args) {
				return errors.New("--name requires a value")
			}
			index++
			name = args[index]
		case strings.HasPrefix(arg, "--name="):
			name = strings.TrimPrefix(arg, "--name=")
		default:
			values = append(values, arg)
		}
	}
	settings := ensureTimeConfig(cfg)
	settings.Holidays = append([]config.Holiday(nil), cfg.TimeSettings().Holidays...)
	switch action {
	case "list":
		if len(values) != 0 {
			return errors.New("usage: panda time holiday list [--json]")
		}
		if jsonOutput {
			return writeTimeJSON(out, map[string]any{"schemaVersion": 1, "holidays": settings.Holidays})
		}
		for _, holiday := range settings.Holidays {
			if holiday.Name != "" {
				fmt.Fprintf(out, "%s  %s\n", holiday.Date, holiday.Name)
			} else {
				fmt.Fprintln(out, holiday.Date)
			}
		}
		if len(settings.Holidays) == 0 {
			fmt.Fprintln(out, "No holidays marked.")
		}
		return nil
	case "add", "remove":
		if len(values) == 0 {
			return fmt.Errorf("usage: panda time holiday %s <date...> [--name <name>] [--json]", action)
		}
		dates, err := parseTimeDates(values)
		if err != nil {
			return err
		}
		if action == "add" {
			for _, date := range dates {
				updated := false
				for index := range settings.Holidays {
					if settings.Holidays[index].Date == date {
						settings.Holidays[index].Name = name
						updated = true
						break
					}
				}
				if !updated {
					settings.Holidays = append(settings.Holidays, config.Holiday{Date: date, Name: name})
				}
			}
		} else {
			remove := make(map[string]bool, len(dates))
			for _, date := range dates {
				remove[date] = true
			}
			kept := settings.Holidays[:0]
			for _, holiday := range settings.Holidays {
				if !remove[holiday.Date] {
					kept = append(kept, holiday)
				}
			}
			settings.Holidays = kept
		}
		if err := settings.Normalize(); err != nil {
			return err
		}
		if err := cfg.Save(); err != nil {
			return fmt.Errorf("save configuration: %w", err)
		}
		if jsonOutput {
			return writeTimeJSON(out, map[string]any{"schemaVersion": 1, "action": action, "holidays": settings.Holidays})
		}
		if action == "add" {
			fmt.Fprintf(out, "Marked holiday: %s.\n", strings.Join(dates, ", "))
		} else {
			fmt.Fprintf(out, "Removed holiday: %s.\n", strings.Join(dates, ", "))
		}
		return nil
	default:
		return suggestionError("time holiday action", action, []string{"add", "remove", "list"})
	}
}

func parseTimeDates(values []string) ([]string, error) {
	now := timeNow()
	dates := make([]string, 0, len(values))
	for _, value := range values {
		date, err := timeentry.ParseDate(value, now)
		if err != nil {
			return nil, err
		}
		dates = append(dates, timeentry.DateKey(date))
	}
	sort.Strings(dates)
	return dates, nil
}

func writeTimeJSON(out io.Writer, value any) error {
	data, err := json.MarshalIndent(value, "", "  ")
	if err != nil {
		return err
	}
	_, err = fmt.Fprintf(out, "%s\n", data)
	return err
}
