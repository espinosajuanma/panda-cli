package timeentry

import (
	"encoding/json"
	"fmt"
	"strconv"
	"strings"
	"time"
)

type Scope string

const (
	ScopeGlobal        Scope = "global"
	ScopeTask          Scope = "task"
	ScopeSupportTicket Scope = "supportTicket"
)

func NormalizeScope(value string) (Scope, error) {
	switch strings.ToLower(strings.TrimSpace(value)) {
	case "", "global":
		return ScopeGlobal, nil
	case "task":
		return ScopeTask, nil
	case "support", "supportticket", "ticket":
		return ScopeSupportTicket, nil
	default:
		return "", fmt.Errorf("invalid scope %q; choose global, task, or supportTicket", value)
	}
}

func (s Scope) String() string {
	return string(s)
}

type IDName struct {
	ID   string
	Name string
}

func (r IDName) Label() string {
	if r.Name != "" {
		return r.Name
	}
	return r.ID
}

type Entry struct {
	ID        string
	Project   IDName
	Task      *IDName
	Ticket    *IDName
	Person    *IDName
	Date      time.Time
	DateText  string
	TimeSpent time.Duration
	Notes     string
	Role      string
	Raw       map[string]any
}

func FromMaps(values []map[string]any) ([]Entry, error) {
	entries := make([]Entry, 0, len(values))
	for _, value := range values {
		entry, err := FromMap(value)
		if err != nil {
			return nil, err
		}
		entries = append(entries, entry)
	}
	return entries, nil
}

func FromMap(values map[string]any) (Entry, error) {
	date, dateText, err := ParseAPIDate(values["date"], time.Local)
	if err != nil {
		return Entry{}, err
	}
	timeSpent, err := durationMillis(values["timeSpent"])
	if err != nil {
		return Entry{}, fmt.Errorf("entry time spent: %w", err)
	}
	return Entry{
		ID:        stringValue(values["id"]),
		Project:   dereference(idName(values["project"])),
		Task:      idName(values["task"]),
		Ticket:    idName(values["ticket"]),
		Person:    idName(values["person"]),
		Date:      date,
		DateText:  dateText,
		TimeSpent: timeSpent,
		Notes:     stringValue(values["notes"]),
		Role:      stringValue(values["role"]),
		Raw:       values,
	}, nil
}

func (e Entry) Scope() Scope {
	if e.Task != nil && e.Task.ID != "" {
		return ScopeTask
	}
	if e.Ticket != nil && e.Ticket.ID != "" {
		return ScopeSupportTicket
	}
	return ScopeGlobal
}

func (e Entry) IsTodo() bool {
	return e.TimeSpent == 0
}

func (e Entry) Target() string {
	switch e.Scope() {
	case ScopeTask:
		if e.Task != nil {
			return e.Task.Label()
		}
	case ScopeSupportTicket:
		if e.Ticket != nil {
			return e.Ticket.Label()
		}
	}
	return ""
}

func (e Entry) TargetNumber() string {
	switch e.Scope() {
	case ScopeTask:
		if e.Task != nil {
			return shortTarget(e.Task.Label())
		}
	case ScopeSupportTicket:
		if e.Ticket != nil {
			return shortTarget(e.Ticket.Label())
		}
	}
	return ""
}

func shortTarget(label string) string {
	label = strings.TrimSpace(label)
	if !strings.HasPrefix(label, "#") {
		return label
	}
	end := 1
	for end < len(label) && label[end] >= '0' && label[end] <= '9' {
		end++
	}
	if end == 1 {
		return label
	}
	return label[:end]
}

func idName(value any) *IDName {
	values, ok := value.(map[string]any)
	if !ok || len(values) == 0 {
		return nil
	}
	id := stringValue(values["id"])
	name := stringValue(values["label"])
	if name == "" {
		name = stringValue(values["name"])
	}
	if id == "" && name == "" {
		return nil
	}
	return &IDName{ID: id, Name: name}
}

func dereference(value *IDName) IDName {
	if value == nil {
		return IDName{}
	}
	return *value
}

func stringValue(value any) string {
	switch typed := value.(type) {
	case string:
		return typed
	case json.Number:
		return typed.String()
	case float64:
		return strconv.FormatFloat(typed, 'f', -1, 64)
	case int:
		return strconv.Itoa(typed)
	case int64:
		return strconv.FormatInt(typed, 10)
	default:
		return ""
	}
}

func durationMillis(value any) (time.Duration, error) {
	switch typed := value.(type) {
	case nil:
		return 0, nil
	case float64:
		return time.Duration(typed) * time.Millisecond, nil
	case int:
		return time.Duration(typed) * time.Millisecond, nil
	case int64:
		return time.Duration(typed) * time.Millisecond, nil
	case json.Number:
		millis, err := typed.Int64()
		if err != nil {
			return 0, err
		}
		return time.Duration(millis) * time.Millisecond, nil
	case string:
		if typed == "" {
			return 0, nil
		}
		millis, err := strconv.ParseInt(typed, 10, 64)
		if err != nil {
			return 0, fmt.Errorf("invalid milliseconds %q", typed)
		}
		return time.Duration(millis) * time.Millisecond, nil
	default:
		return 0, fmt.Errorf("unsupported value %v", value)
	}
}
