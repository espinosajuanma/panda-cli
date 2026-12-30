package config

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/jmespinosa-slingr/panda-cli/internal/fsutil"
)

const DefaultAPIURL = "https://solutions.slingrs.io/prod/runtime/api"

const (
	DefaultTimeScope       = "global"
	DefaultMaxDailyHours   = 8.0
	TimeScopeGlobal        = "global"
	TimeScopeTask          = "task"
	TimeScopeSupportTicket = "supportTicket"
)

type Project struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

type TimeConfig struct {
	DefaultProject *Project  `json:"default_project,omitempty"`
	DefaultScope   string    `json:"default_scope,omitempty"`
	MaxDailyHours  float64   `json:"max_daily_hours,omitempty"`
	LeaveDays      []string  `json:"leave_days,omitempty"`
	Holidays       []Holiday `json:"holidays,omitempty"`
}

type Holiday struct {
	Date string `json:"date"`
	Name string `json:"name,omitempty"`
}

type Config struct {
	APIURL  string      `json:"api_url,omitempty"`
	Token   string      `json:"token,omitempty"`
	Email   string      `json:"email,omitempty"`
	Project *Project    `json:"project,omitempty"`
	Time    *TimeConfig `json:"time,omitempty"`
}

func Directory() (string, error) {
	base, err := os.UserConfigDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(base, "panda-dashboard"), nil
}

func WorkspaceDirectory() (string, error) {
	dir, err := Directory()
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, "workspaces"), nil
}

func Load() (*Config, error) {
	dir, err := Directory()
	if err != nil {
		return nil, err
	}
	cfg := &Config{APIURL: DefaultAPIURL}
	data, err := os.ReadFile(filepath.Join(dir, "config.json"))
	if errors.Is(err, os.ErrNotExist) {
		return applyAPIURLEnv(cfg)
	}
	if err != nil {
		return nil, err
	}
	if err := json.Unmarshal(data, cfg); err != nil {
		return nil, err
	}
	if cfg.APIURL == "" {
		cfg.APIURL = DefaultAPIURL
	}
	return applyAPIURLEnv(cfg)
}

func applyAPIURLEnv(cfg *Config) (*Config, error) {
	if value := strings.TrimSpace(os.Getenv("PANDA_API_URL")); value != "" {
		validated, err := ValidateAPIURL(value)
		if err != nil {
			return nil, fmt.Errorf("PANDA_API_URL: %w", err)
		}
		cfg.APIURL = validated
	} else {
		validated, err := ValidateAPIURL(cfg.APIURL)
		if err != nil {
			return nil, fmt.Errorf("configured API URL: %w", err)
		}
		cfg.APIURL = validated
	}
	return cfg, nil
}

func ValidateAPIURL(value string) (string, error) {
	value = strings.TrimRight(strings.TrimSpace(value), "/")
	parsed, err := url.Parse(value)
	if err != nil || parsed.Host == "" || (parsed.Scheme != "http" && parsed.Scheme != "https") || parsed.User != nil || parsed.RawQuery != "" || parsed.Fragment != "" {
		return "", fmt.Errorf("API URL must be an absolute http(s) URL without credentials, query, or fragment")
	}
	return value, nil
}

func IsTimeScope(value string) bool {
	return value == TimeScopeGlobal || value == TimeScopeTask || value == TimeScopeSupportTicket
}

func (c *Config) TimeSettings() TimeConfig {
	settings := TimeConfig{}
	if c.Time != nil {
		settings = *c.Time
		settings.LeaveDays = append([]string(nil), c.Time.LeaveDays...)
		settings.Holidays = append([]Holiday(nil), c.Time.Holidays...)
	}
	if settings.DefaultScope == "" {
		settings.DefaultScope = DefaultTimeScope
	}
	if settings.MaxDailyHours <= 0 {
		settings.MaxDailyHours = DefaultMaxDailyHours
	}
	return settings
}

func (t *TimeConfig) Normalize() error {
	if t.DefaultScope == "" {
		t.DefaultScope = DefaultTimeScope
	}
	if !IsTimeScope(t.DefaultScope) {
		return fmt.Errorf("default scope must be one of %s, %s, or %s", TimeScopeGlobal, TimeScopeTask, TimeScopeSupportTicket)
	}
	if t.MaxDailyHours == 0 {
		t.MaxDailyHours = DefaultMaxDailyHours
	}
	if t.MaxDailyHours < 0 || t.MaxDailyHours > 24 {
		return errors.New("max daily hours must be greater than 0 and at most 24")
	}
	leave, err := normalizeDates(t.LeaveDays)
	if err != nil {
		return fmt.Errorf("leave day: %w", err)
	}
	t.LeaveDays = leave
	holidays, err := normalizeHolidays(t.Holidays)
	if err != nil {
		return fmt.Errorf("holiday: %w", err)
	}
	t.Holidays = holidays
	return nil
}

func normalizeDates(values []string) ([]string, error) {
	seen := make(map[string]bool, len(values))
	dates := make([]string, 0, len(values))
	for _, value := range values {
		value = strings.TrimSpace(value)
		if value == "" {
			continue
		}
		if _, err := time.Parse("2006-01-02", value); err != nil {
			return nil, fmt.Errorf("%q is not a valid date (use YYYY-MM-DD)", value)
		}
		if seen[value] {
			continue
		}
		seen[value] = true
		dates = append(dates, value)
	}
	sort.Strings(dates)
	return dates, nil
}

func normalizeHolidays(values []Holiday) ([]Holiday, error) {
	byDate := make(map[string]Holiday, len(values))
	for _, holiday := range values {
		holiday.Date = strings.TrimSpace(holiday.Date)
		holiday.Name = strings.TrimSpace(holiday.Name)
		if holiday.Date == "" {
			continue
		}
		if _, err := time.Parse("2006-01-02", holiday.Date); err != nil {
			return nil, fmt.Errorf("%q is not a valid date (use YYYY-MM-DD)", holiday.Date)
		}
		byDate[holiday.Date] = holiday
	}
	holidays := make([]Holiday, 0, len(byDate))
	for _, holiday := range byDate {
		holidays = append(holidays, holiday)
	}
	sort.Slice(holidays, func(i, j int) bool { return holidays[i].Date < holidays[j].Date })
	return holidays, nil
}

func (c *Config) Save() error {
	dir, err := Directory()
	if err != nil {
		return err
	}
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return err
	}
	if err := os.Chmod(dir, 0o700); err != nil {
		return err
	}
	data, err := json.MarshalIndent(c, "", "  ")
	if err != nil {
		return err
	}
	path := filepath.Join(dir, "config.json")
	return fsutil.WriteAtomic(path, data, 0o600)
}
