package config

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func TestSaveUsesPrivateConfigFile(t *testing.T) {
	setTestConfigHome(t)
	cfg := &Config{APIURL: DefaultAPIURL, Token: "private-token", Project: &Project{ID: "p1", Name: "Alpha"}}
	if err := cfg.Save(); err != nil {
		t.Fatal(err)
	}
	dir, err := Directory()
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(dir, "config.json")
	info, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	if runtime.GOOS != "windows" && info.Mode().Perm() != 0o600 {
		t.Fatalf("config permissions = %o, want 600", info.Mode().Perm())
	}
	dirInfo, err := os.Stat(filepath.Dir(path))
	if err != nil {
		t.Fatal(err)
	}
	if runtime.GOOS != "windows" && dirInfo.Mode().Perm() != 0o700 {
		t.Fatalf("config directory permissions = %o, want 700", dirInfo.Mode().Perm())
	}
	loaded, err := Load()
	if err != nil {
		t.Fatal(err)
	}
	if loaded.Token != cfg.Token || loaded.Project == nil || loaded.Project.ID != "p1" {
		t.Fatalf("config round trip failed: %#v", loaded)
	}
}

func TestLoadIgnoresLegacyProjectViewID(t *testing.T) {
	setTestConfigHome(t)
	dir, err := Directory()
	if err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(dir, "config.json")
	if err := os.WriteFile(path, []byte(`{"project":{"id":"p1","name":"Alpha","view_id":"old-custom-view"}}`), 0o600); err != nil {
		t.Fatal(err)
	}
	loaded, err := Load()
	if err != nil {
		t.Fatal(err)
	}
	if loaded.Project == nil || loaded.Project.ID != "p1" || loaded.Project.Name != "Alpha" {
		t.Fatalf("legacy project config did not load: %#v", loaded.Project)
	}
	if err := loaded.Save(); err != nil {
		t.Fatal(err)
	}
	saved, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(saved), "view_id") {
		t.Fatalf("obsolete per-project view setting was saved: %s", saved)
	}
}

func TestLoadUsesValidatedAPIURLEnvironmentOverride(t *testing.T) {
	setTestConfigHome(t)
	t.Setenv("PANDA_API_URL", "https://solutions.example/runtime/api/")
	cfg, err := Load()
	if err != nil {
		t.Fatal(err)
	}
	if cfg.APIURL != "https://solutions.example/runtime/api" {
		t.Fatalf("API URL = %q", cfg.APIURL)
	}
	t.Setenv("PANDA_API_URL", "file:///etc/passwd")
	if _, err := Load(); err == nil {
		t.Fatal("invalid API URL override was accepted")
	}
}

func setTestConfigHome(t *testing.T) {
	t.Helper()
	base := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", base)
	t.Setenv("HOME", base)
	t.Setenv("AppData", base)
}

func TestTimeSettingsDefaultsAndPersistence(t *testing.T) {
	setTestConfigHome(t)
	cfg := &Config{
		APIURL: DefaultAPIURL,
		Time: &TimeConfig{
			DefaultScope:  TimeScopeTask,
			MaxDailyHours: 6,
			LeaveDays:     []string{"2026-11-20", "2026-11-19", "2026-11-20"},
			Holidays:      []Holiday{{Date: "2026-12-25", Name: "Christmas"}, {Date: "2026-12-25", Name: "Christmas Day"}},
		},
	}
	if err := cfg.Time.Normalize(); err != nil {
		t.Fatal(err)
	}
	if err := cfg.Save(); err != nil {
		t.Fatal(err)
	}
	loaded, err := Load()
	if err != nil {
		t.Fatal(err)
	}
	settings := loaded.TimeSettings()
	if settings.DefaultScope != TimeScopeTask || settings.MaxDailyHours != 6 {
		t.Fatalf("time settings = %#v", settings)
	}
	if len(settings.LeaveDays) != 2 || settings.LeaveDays[0] != "2026-11-19" {
		t.Fatalf("leave days = %#v", settings.LeaveDays)
	}
	if len(settings.Holidays) != 1 || settings.Holidays[0].Name != "Christmas Day" {
		t.Fatalf("holidays = %#v", settings.Holidays)
	}
}

func TestTimeSettingsApplyDefaults(t *testing.T) {
	cfg := &Config{}
	settings := cfg.TimeSettings()
	if settings.DefaultScope != DefaultTimeScope || settings.MaxDailyHours != DefaultMaxDailyHours {
		t.Fatalf("defaults = %#v", settings)
	}
	invalid := &TimeConfig{DefaultScope: "other", MaxDailyHours: 25}
	if err := invalid.Normalize(); err == nil {
		t.Fatal("invalid time settings were accepted")
	}
}
