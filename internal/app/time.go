package app

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/url"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/jmespinosa-slingr/panda-cli/internal/config"
	"github.com/jmespinosa-slingr/panda-cli/internal/solutions"
	"github.com/jmespinosa-slingr/panda-cli/internal/timeentry"
)

func timeCommandContext(ctx context.Context, cfg *config.Config, client *solutions.Client, args []string, in io.Reader, out io.Writer) error {
	if len(args) == 0 {
		return timeList(ctx, cfg, client, []string{"--date", "today"}, out)
	}
	subcommand := args[0]
	if strings.HasPrefix(subcommand, "-") {
		return timeList(ctx, cfg, client, args, out)
	}
	switch subcommand {
	case "list":
		return timeList(ctx, cfg, client, args[1:], out)
	case "add":
		return timeAdd(ctx, cfg, client, args[1:], in, out)
	case "edit":
		return timeEdit(ctx, cfg, client, args[1:], in, out)
	case "remove", "delete", "rm":
		return timeRemove(ctx, cfg, client, args[1:], in, out)
	case "summary":
		return timeSummary(ctx, cfg, client, args[1:], out)
	case "leave":
		return timeLeave(cfg, args[1:], out)
	case "holiday", "holidays":
		return timeHoliday(cfg, args[1:], out)
	case "config":
		return timeConfigCommand(ctx, cfg, client, args[1:], out)
	default:
		return suggestionError("time subcommand", subcommand, []string{"add", "list", "edit", "remove", "summary", "leave", "holiday", "config"})
	}
}

func timeNow() time.Time {
	return time.Now()
}

func timeCalendar(settings config.TimeConfig) timeentry.Calendar {
	holidays := make(map[string]string, len(settings.Holidays))
	for _, holiday := range settings.Holidays {
		holidays[holiday.Date] = holiday.Name
	}
	return timeentry.NewCalendar(time.Duration(settings.MaxDailyHours*float64(time.Hour)), settings.LeaveDays, holidays)
}

func timeDefaultProject(cfg *config.Config) (*config.Project, error) {
	settings := cfg.TimeSettings()
	if settings.DefaultProject != nil && settings.DefaultProject.ID != "" {
		return &config.Project{ID: settings.DefaultProject.ID, Name: settings.DefaultProject.Name}, nil
	}
	if cfg.Project != nil && cfg.Project.ID != "" {
		return &config.Project{ID: cfg.Project.ID, Name: cfg.Project.Name}, nil
	}
	return nil, errors.New("no time-tracking project is configured; run `panda time config set project <name>` or `panda config set project <name>` first")
}

func resolveTimeProject(ctx context.Context, client *solutions.Client, cfg *config.Config, selector string) (*config.Project, error) {
	if strings.TrimSpace(selector) == "" {
		return timeDefaultProject(cfg)
	}
	selector = strings.TrimSpace(selector)
	if defaults, err := timeDefaultProject(cfg); err == nil && (defaults.ID == selector || strings.EqualFold(defaults.Name, selector)) {
		return defaults, nil
	}
	if err := requireLogin(cfg); err != nil {
		return nil, err
	}
	projects, err := client.ListProjects(ctx)
	if err != nil {
		return nil, err
	}
	for _, project := range projects {
		id := stringField(project, "id")
		if id != "" && id == selector {
			return &config.Project{ID: id, Name: preferredProjectName(project)}, nil
		}
	}
	var exact []map[string]any
	for _, project := range projects {
		name := preferredProjectName(project)
		if strings.EqualFold(name, selector) {
			exact = append(exact, project)
		}
	}
	if len(exact) == 1 {
		return &config.Project{ID: stringField(exact[0], "id"), Name: preferredProjectName(exact[0])}, nil
	}
	if len(exact) > 1 {
		return nil, fmt.Errorf("project %q is ambiguous; use the project name exactly or its ID", selector)
	}
	query := normalizeMemberSelector(selector)
	var partial []map[string]any
	for _, project := range projects {
		if strings.Contains(normalizeMemberSelector(preferredProjectName(project)), query) {
			partial = append(partial, project)
		}
	}
	if len(partial) == 1 {
		return &config.Project{ID: stringField(partial[0], "id"), Name: preferredProjectName(partial[0])}, nil
	}
	if len(partial) > 1 {
		names := make([]string, 0, len(partial))
		for _, project := range partial {
			names = append(names, preferredProjectName(project))
		}
		return nil, fmt.Errorf("project %q is ambiguous; matches %s", selector, strings.Join(names, ", "))
	}
	return nil, fmt.Errorf("project %q was not found", selector)
}

func preferredProjectName(project map[string]any) string {
	if name := stringField(project, "name"); name != "" {
		return name
	}
	if label := stringField(project, "label"); label != "" {
		return label
	}
	return stringField(project, "id")
}

func currentTimeUser(ctx context.Context, cfg *config.Config, client *solutions.Client) (timeentry.IDName, error) {
	if cfg.Email == "" {
		return timeentry.IDName{}, errors.New("your login email is not saved; run `panda login` to enable time tracking")
	}
	user, err := client.FindUser(ctx, cfg.Email)
	if err != nil {
		return timeentry.IDName{}, err
	}
	return timeentry.IDName{ID: stringField(user, "id"), Name: stringField(user, "label")}, nil
}

type timeEntryOptions struct {
	duration    string
	durationSet bool
	date        string
	dateSet     bool
	project     string
	projectSet  bool
	scope       string
	scopeSet    bool
	task        string
	taskSet     bool
	ticket      string
	ticketSet   bool
	notes       string
	notesSet    bool
	todo        bool
	repeat      string
	repeatSet   bool
	from        string
	fromSet     bool
	to          string
	toSet       bool
	json        bool
	positionals []string
}

func parseTimeEntryOptions(args []string) (timeEntryOptions, error) {
	var options timeEntryOptions
	for index := 0; index < len(args); index++ {
		arg := args[index]
		if arg == "--" {
			options.positionals = append(options.positionals, args[index+1:]...)
			break
		}
		name, value, hasValue := splitTimeOption(arg)
		if !strings.HasPrefix(arg, "-") {
			options.positionals = append(options.positionals, arg)
			continue
		}
		takeValue := func() (string, error) {
			if hasValue {
				return value, nil
			}
			if index+1 >= len(args) {
				return "", fmt.Errorf("%s requires a value", name)
			}
			index++
			return args[index], nil
		}
		switch name {
		case "--time", "--duration":
			optionValue, err := takeValue()
			if err != nil {
				return options, err
			}
			options.duration, options.durationSet = optionValue, true
		case "--date":
			optionValue, err := takeValue()
			if err != nil {
				return options, err
			}
			options.date, options.dateSet = optionValue, true
		case "--project":
			optionValue, err := takeValue()
			if err != nil {
				return options, err
			}
			options.project, options.projectSet = optionValue, true
		case "--scope":
			optionValue, err := takeValue()
			if err != nil {
				return options, err
			}
			options.scope, options.scopeSet = optionValue, true
		case "--task":
			optionValue, err := takeValue()
			if err != nil {
				return options, err
			}
			options.task, options.taskSet = optionValue, true
		case "--ticket":
			optionValue, err := takeValue()
			if err != nil {
				return options, err
			}
			options.ticket, options.ticketSet = optionValue, true
		case "--notes", "-m", "--message":
			optionValue, err := takeValue()
			if err != nil {
				return options, err
			}
			options.notes, options.notesSet = optionValue, true
		case "--repeat":
			optionValue, err := takeValue()
			if err != nil {
				return options, err
			}
			options.repeat, options.repeatSet = optionValue, true
		case "--from":
			optionValue, err := takeValue()
			if err != nil {
				return options, err
			}
			options.from, options.fromSet = optionValue, true
		case "--to":
			optionValue, err := takeValue()
			if err != nil {
				return options, err
			}
			options.to, options.toSet = optionValue, true
		case "--todo":
			options.todo = true
		case "--json":
			options.json = true
		default:
			return options, fmt.Errorf("unexpected option %q; run `panda help time add` for usage", arg)
		}
	}
	return options, nil
}

func splitTimeOption(arg string) (string, string, bool) {
	if strings.HasPrefix(arg, "--") {
		if index := strings.Index(arg, "="); index >= 0 {
			return arg[:index], arg[index+1:], true
		}
	}
	return arg, "", false
}

type timeInteractiveUI interface {
	Prompt(message string) (string, error)
	Select(prompt string, options []selectorOption, selected string) (string, error)
}

type terminalTimeUI struct {
	in  io.Reader
	out io.Writer
}

func (ui terminalTimeUI) Prompt(message string) (string, error) {
	return prompt(ui.in, ui.out, message)
}

func (ui terminalTimeUI) Select(prompt string, options []selectorOption, selected string) (string, error) {
	return selectSingleOption(ui.in, ui.out, prompt, options, selected)
}

func timeArgsHaveFlags(args []string) bool {
	for _, arg := range args {
		if strings.HasPrefix(arg, "-") {
			return true
		}
	}
	return false
}

func timeInteractive(in io.Reader, out io.Writer, args []string) bool {
	return isInteractiveTerminal(in, out) && !timeArgsHaveFlags(args)
}

func timeScopeChoices() []selectorOption {
	return []selectorOption{
		{value: timeentry.ScopeGlobal.String(), label: timeScopeLabel(timeentry.ScopeGlobal)},
		{value: timeentry.ScopeTask.String(), label: timeScopeLabel(timeentry.ScopeTask)},
		{value: timeentry.ScopeSupportTicket.String(), label: timeScopeLabel(timeentry.ScopeSupportTicket)},
	}
}

func timeScopeLabel(scope timeentry.Scope) string {
	switch scope {
	case timeentry.ScopeTask:
		return "Task"
	case timeentry.ScopeSupportTicket:
		return "Support Ticket"
	default:
		return "Global"
	}
}

func selectTimeScope(ui timeInteractiveUI, out io.Writer, selected string) (timeentry.Scope, error) {
	current, err := timeentry.NormalizeScope(selected)
	if err != nil {
		return "", err
	}
	value, err := ui.Select(colorText(out, "1", "Scope"), timeScopeChoices(), current.String())
	if err != nil {
		return "", err
	}
	return timeentry.NormalizeScope(value)
}

func selectTimeProject(ctx context.Context, client *solutions.Client, selectedID, selectedName string, ui timeInteractiveUI, out io.Writer) (*config.Project, error) {
	projects, err := client.ListProjects(ctx)
	if err != nil {
		return nil, err
	}
	options := make([]selectorOption, 0, len(projects)+1)
	found := false
	for _, project := range projects {
		id := stringField(project, "id")
		if id == "" {
			continue
		}
		if id == selectedID {
			found = true
		}
		options = append(options, selectorOption{value: id, label: preferredProjectName(project)})
	}
	if selectedID != "" && !found {
		name := selectedName
		if name == "" {
			name = selectedID
		}
		options = append(options, selectorOption{value: selectedID, label: name})
	}
	if len(options) == 0 {
		return nil, errors.New("no projects are available")
	}
	value, err := ui.Select(colorText(out, "1", "Project"), options, selectedID)
	if err != nil {
		return nil, err
	}
	for _, project := range projects {
		if stringField(project, "id") == value {
			return &config.Project{ID: value, Name: preferredProjectName(project)}, nil
		}
	}
	name := selectedName
	if name == "" {
		name = value
	}
	return &config.Project{ID: value, Name: name}, nil
}

func selectTimeTargetChoice(ctx context.Context, client *solutions.Client, projectID string, scope timeentry.Scope, selected string, ui timeInteractiveUI, out io.Writer) (timeentry.IDName, error) {
	if scope == timeentry.ScopeGlobal {
		return timeentry.IDName{}, nil
	}
	var (
		choices []map[string]any
		err     error
		label   string
	)
	if scope == timeentry.ScopeTask {
		label = "Task"
		choices, err = client.ListTaskChoices(ctx, projectID)
	} else {
		label = "Support ticket"
		choices, err = client.ListSupportTickets(ctx, projectID)
	}
	if err != nil {
		return timeentry.IDName{}, err
	}
	options := make([]selectorOption, 0, len(choices))
	for _, choice := range choices {
		id := stringField(choice, "id")
		if id == "" {
			continue
		}
		options = append(options, selectorOption{value: id, label: timeChoiceLabel(choice)})
	}
	if len(options) == 0 {
		return timeentry.IDName{}, fmt.Errorf("no %ss are available in this project", strings.ToLower(label))
	}
	value, err := ui.Select(colorText(out, "1", label), options, selected)
	if err != nil {
		return timeentry.IDName{}, err
	}
	for _, choice := range choices {
		if stringField(choice, "id") == value {
			return timeentry.IDName{ID: value, Name: timeChoiceName(choice)}, nil
		}
	}
	return timeentry.IDName{}, errors.New("selected task or ticket was not found")
}

func selectTimeEntry(ctx context.Context, cfg *config.Config, client *solutions.Client, ui timeInteractiveUI, out io.Writer) (timeentry.Entry, error) {
	now := timeNow()
	value, err := ui.Prompt(fmt.Sprintf("%s [today] (YYYY-MM-DD, today, yesterday, tomorrow): ", colorText(out, "1", "Date")))
	if err != nil {
		return timeentry.Entry{}, err
	}
	if strings.TrimSpace(value) == "" {
		value = "today"
	}
	date, err := timeentry.ParseDate(value, now)
	if err != nil {
		return timeentry.Entry{}, err
	}
	user, err := currentTimeUser(ctx, cfg, client)
	if err != nil {
		return timeentry.Entry{}, err
	}
	entries, err := fetchTimeEntries(ctx, client, user.ID, timeentry.DayRange(date))
	if err != nil {
		return timeentry.Entry{}, err
	}
	sortTimeEntries(entries)
	if len(entries) == 0 {
		return timeentry.Entry{}, fmt.Errorf("there are no time entries on %s", timeentry.DateKey(date))
	}
	options := make([]selectorOption, 0, len(entries))
	for index, entry := range entries {
		label := fmt.Sprintf("#%d · %s · %s", index+1, timeentry.FormatDuration(entry.TimeSpent), tableCell(entry.Notes))
		if entry.Project.Name != "" {
			label += " · " + entry.Project.Name
		}
		if target := entry.Target(); target != "" {
			label += " · " + target
		}
		options = append(options, selectorOption{value: entry.ID, label: label})
	}
	selected, err := ui.Select(colorText(out, "1", "Time entry"), options, "")
	if err != nil {
		return timeentry.Entry{}, err
	}
	for _, entry := range entries {
		if entry.ID == selected {
			return entry, nil
		}
	}
	return timeentry.Entry{}, errors.New("selected time entry was not found")
}

func promptTimeAddOptions(ctx context.Context, cfg *config.Config, client *solutions.Client, options timeEntryOptions, ui timeInteractiveUI, out io.Writer) (timeEntryOptions, error) {
	now := timeNow()
	durationDefault := "1h"
	if options.durationSet {
		durationDefault = options.duration
	}
	duration, err := ui.Prompt(fmt.Sprintf("%s [%s] (e.g. 1h30m, 90m, 0 for a to-do): ", colorText(out, "1", "Time"), durationDefault))
	if err != nil {
		return options, err
	}
	if strings.TrimSpace(duration) == "" {
		duration = durationDefault
	}
	if _, err := timeentry.ParseDuration(duration); err != nil {
		return options, err
	}
	options.duration, options.durationSet = duration, true

	dateValue := "today"
	date, err := ui.Prompt(fmt.Sprintf("%s [%s] (YYYY-MM-DD, today, yesterday, tomorrow): ", colorText(out, "1", "Date"), dateValue))
	if err != nil {
		return options, err
	}
	if strings.TrimSpace(date) != "" {
		dateValue = date
	}
	if _, err := timeentry.ParseDate(dateValue, now); err != nil {
		return options, err
	}
	options.date, options.dateSet = dateValue, true

	defaultProject, _ := timeDefaultProject(cfg)
	projectID, projectName := "", ""
	if defaultProject != nil {
		projectID, projectName = defaultProject.ID, defaultProject.Name
	}
	project, err := selectTimeProject(ctx, client, projectID, projectName, ui, out)
	if err != nil {
		return options, err
	}
	options.project, options.projectSet = project.ID, true

	scope, err := selectTimeScope(ui, out, cfg.TimeSettings().DefaultScope)
	if err != nil {
		return options, err
	}
	options.scope, options.scopeSet = scope.String(), true
	if scope != timeentry.ScopeGlobal {
		target, err := selectTimeTargetChoice(ctx, client, project.ID, scope, "", ui, out)
		if err != nil {
			return options, err
		}
		if scope == timeentry.ScopeTask {
			options.task, options.taskSet = target.ID, true
		} else {
			options.ticket, options.ticketSet = target.ID, true
		}
	}

	notes, err := ui.Prompt(fmt.Sprintf("%s: ", colorText(out, "1", "Notes")))
	if err != nil {
		return options, err
	}
	if strings.TrimSpace(notes) == "" {
		return options, errors.New("notes cannot be empty")
	}
	options.notes, options.notesSet = notes, true

	repeat, err := ui.Select(colorText(out, "1", "Repeat"), []selectorOption{
		{value: "none", label: "None"},
		{value: string(timeentry.FrequencyDaily), label: "Daily"},
		{value: string(timeentry.FrequencyWeekly), label: "Weekly"},
		{value: string(timeentry.FrequencyBiweekly), label: "Biweekly"},
	}, "none")
	if err != nil {
		return options, err
	}
	if repeat != "" && repeat != "none" {
		options.repeat, options.repeatSet = repeat, true
		from, err := ui.Prompt(fmt.Sprintf("%s [%s] (YYYY-MM-DD, today, yesterday, tomorrow): ", colorText(out, "1", "From"), dateValue))
		if err != nil {
			return options, err
		}
		if strings.TrimSpace(from) == "" {
			from = dateValue
		}
		if _, err := timeentry.ParseDate(from, now); err != nil {
			return options, err
		}
		options.from, options.fromSet = from, true
		to, err := ui.Prompt(fmt.Sprintf("%s (YYYY-MM-DD, today, yesterday, tomorrow): ", colorText(out, "1", "To")))
		if err != nil {
			return options, err
		}
		if strings.TrimSpace(to) == "" {
			return options, errors.New("a schedule end date is required")
		}
		if _, err := timeentry.ParseDate(to, now); err != nil {
			return options, err
		}
		options.to, options.toSet = to, true
	}
	return options, nil
}

func promptTimeEditOptions(ctx context.Context, cfg *config.Config, client *solutions.Client, entry timeentry.Entry, ui timeInteractiveUI, out io.Writer) (timeEntryOptions, error) {
	now := timeNow()
	var options timeEntryOptions

	durationDefault := timeentry.FormatDuration(entry.TimeSpent)
	duration, err := ui.Prompt(fmt.Sprintf("%s [%s] (e.g. 1h30m, 90m, 0 for a to-do): ", colorText(out, "1", "Time"), durationDefault))
	if err != nil {
		return options, err
	}
	if strings.TrimSpace(duration) == "" {
		duration = durationDefault
	}
	if _, err := timeentry.ParseDuration(duration); err != nil {
		return options, err
	}
	options.duration, options.durationSet = duration, true

	dateDefault := timeentry.DateKey(entry.Date)
	date, err := ui.Prompt(fmt.Sprintf("%s [%s] (YYYY-MM-DD, today, yesterday, tomorrow): ", colorText(out, "1", "Date"), dateDefault))
	if err != nil {
		return options, err
	}
	if strings.TrimSpace(date) == "" {
		date = dateDefault
	}
	if _, err := timeentry.ParseDate(date, now); err != nil {
		return options, err
	}
	options.date, options.dateSet = date, true

	project, err := selectTimeProject(ctx, client, entry.Project.ID, entry.Project.Name, ui, out)
	if err != nil {
		return options, err
	}
	options.project, options.projectSet = project.ID, true
	projectChanged := project.ID != entry.Project.ID

	scope, err := selectTimeScope(ui, out, entry.Scope().String())
	if err != nil {
		return options, err
	}
	options.scope, options.scopeSet = scope.String(), true

	selectedTarget := ""
	if !projectChanged {
		switch scope {
		case timeentry.ScopeTask:
			if entry.Task != nil {
				selectedTarget = entry.Task.ID
			}
		case timeentry.ScopeSupportTicket:
			if entry.Ticket != nil {
				selectedTarget = entry.Ticket.ID
			}
		}
	}
	if scope != timeentry.ScopeGlobal {
		target, err := selectTimeTargetChoice(ctx, client, project.ID, scope, selectedTarget, ui, out)
		if err != nil {
			return options, err
		}
		if scope == timeentry.ScopeTask {
			options.task, options.taskSet = target.ID, true
		} else {
			options.ticket, options.ticketSet = target.ID, true
		}
	}

	notesDefault := entry.Notes
	notes, err := ui.Prompt(fmt.Sprintf("%s [%s]: ", colorText(out, "1", "Notes"), notesDefault))
	if err != nil {
		return options, err
	}
	if strings.TrimSpace(notes) == "" {
		notes = notesDefault
	}
	if strings.TrimSpace(notes) == "" {
		return options, errors.New("notes cannot be empty")
	}
	options.notes, options.notesSet = notes, true
	return options, nil
}

func timeAdd(ctx context.Context, cfg *config.Config, client *solutions.Client, args []string, in io.Reader, out io.Writer) error {
	if err := requireLogin(cfg); err != nil {
		return err
	}
	options, err := parseTimeEntryOptions(args)
	if err != nil {
		return err
	}
	if len(options.positionals) > 1 {
		return fmt.Errorf("unexpected argument %q; usage: panda time add [duration] [options]", options.positionals[1])
	}
	if len(options.positionals) == 1 {
		if options.durationSet {
			return errors.New("provide the duration either as a positional value or with --time, not both")
		}
		options.duration, options.durationSet = options.positionals[0], true
	}
	if timeInteractive(in, out, args) {
		options, err = promptTimeAddOptions(ctx, cfg, client, options, terminalTimeUI{in: in, out: out}, out)
		if err != nil {
			return err
		}
	}
	if options.taskSet && options.ticketSet {
		return errors.New("--task and --ticket cannot be combined")
	}
	if !options.notesSet || strings.TrimSpace(options.notes) == "" {
		return errors.New("notes are required; use --notes/-m with a non-empty value")
	}
	if strings.TrimSpace(options.notes) == "" {
		return errors.New("notes cannot be empty")
	}
	now := timeNow()
	settings := cfg.TimeSettings()
	scope, err := timeentry.NormalizeScope(settings.DefaultScope)
	if err != nil {
		return err
	}
	if options.scopeSet {
		scope, err = timeentry.NormalizeScope(options.scope)
		if err != nil {
			return err
		}
	}
	if options.taskSet && scope != timeentry.ScopeTask {
		return errors.New("--task can only be used with --scope task")
	}
	if options.ticketSet && scope != timeentry.ScopeSupportTicket {
		return errors.New("--ticket can only be used with --scope supportTicket")
	}

	duration := time.Hour
	if options.durationSet {
		duration, err = timeentry.ParseDuration(options.duration)
		if err != nil {
			return err
		}
	}
	if options.todo {
		if options.durationSet && duration != 0 {
			return errors.New("--todo cannot be combined with a non-zero duration")
		}
		duration = 0
	}

	date := now
	if options.dateSet {
		date, err = timeentry.ParseDate(options.date, now)
		if err != nil {
			return err
		}
	}
	var scheduleDates []time.Time
	if options.repeatSet {
		frequency, err := timeentry.ParseFrequency(options.repeat)
		if err != nil {
			return err
		}
		start := date
		if options.fromSet {
			start, err = timeentry.ParseDate(options.from, now)
			if err != nil {
				return err
			}
		}
		if !options.toSet {
			return errors.New("--repeat requires --to <date>")
		}
		end, err := timeentry.ParseDate(options.to, now)
		if err != nil {
			return err
		}
		calendar := timeCalendar(settings)
		scheduleDates = timeentry.ScheduledDates(frequency, start, end, calendar)
		if len(scheduleDates) == 0 {
			return errors.New("the schedule has no eligible business days; check the date range, leave days, and holidays")
		}
	} else {
		if options.fromSet || options.toSet {
			return errors.New("--from and --to require --repeat")
		}
		scheduleDates = []time.Time{date}
	}

	project, err := resolveTimeProject(ctx, client, cfg, options.project)
	if err != nil {
		return err
	}
	user, err := currentTimeUser(ctx, cfg, client)
	if err != nil {
		return err
	}
	target, err := resolveTimeTarget(ctx, client, project.ID, scope, options.task, options.ticket, in, out)
	if err != nil {
		return err
	}

	existingLogged, err := timeLoggedByDate(ctx, client, user.ID, scheduleDates[0], scheduleDates[len(scheduleDates)-1])
	if err != nil || existingLogged == nil {
		existingLogged = make(map[string]time.Duration)
	}
	var created []timeentry.Entry
	var failures []timeCreationFailure
	warnings := make([]string, 0)
	maxDaily := time.Duration(settings.MaxDailyHours * float64(time.Hour))
	for _, entryDate := range scheduleDates {
		payload := map[string]any{
			"project":   project.ID,
			"scope":     scope.String(),
			"task":      nil,
			"ticket":    nil,
			"forMe":     true,
			"date":      timeentry.DateKey(entryDate),
			"timeSpent": duration.Milliseconds(),
			"notes":     options.notes,
		}
		if scope == timeentry.ScopeTask {
			payload["task"] = target.ID
		}
		if scope == timeentry.ScopeSupportTicket {
			payload["ticket"] = target.ID
		}
		createdMap, err := client.LogTime(ctx, payload)
		if err != nil {
			failures = append(failures, timeCreationFailure{Date: timeentry.DateKey(entryDate), Error: err.Error()})
			continue
		}
		fallback := timeentry.Entry{
			Project:   timeentry.IDName{ID: project.ID, Name: project.Name},
			Person:    &timeentry.IDName{ID: user.ID, Name: user.Name},
			Date:      entryDate,
			TimeSpent: duration,
			Notes:     options.notes,
		}
		if scope == timeentry.ScopeTask {
			fallback.Task = &timeentry.IDName{ID: target.ID, Name: target.Name}
		}
		if scope == timeentry.ScopeSupportTicket {
			fallback.Ticket = &timeentry.IDName{ID: target.ID, Name: target.Name}
		}
		entry, err := timeEntryFromResponse(createdMap, fallback)
		if err != nil {
			failures = append(failures, timeCreationFailure{Date: timeentry.DateKey(entryDate), Error: err.Error()})
			continue
		}
		created = append(created, entry)
		key := timeentry.DateKey(entryDate)
		projected := existingLogged[key] + duration
		if duration > 0 && projected > maxDaily {
			warnings = append(warnings, fmt.Sprintf("%s would reach %s logged, above the %s daily target", key, timeentry.FormatDuration(projected), timeentry.FormatDuration(maxDaily)))
		}
		existingLogged[key] += duration
	}
	if options.json {
		if err := renderTimeCreateJSON(out, created, failures, warnings); err != nil {
			return err
		}
	} else {
		for _, entry := range created {
			fmt.Fprintf(out, "Logged %s on %s (%s).\n", timeentry.FormatDuration(entry.TimeSpent), timeentry.DateKey(entry.Date), entry.ID)
		}
		for _, warning := range warnings {
			fmt.Fprintf(out, "Warning: %s.\n", warning)
		}
		for _, failure := range failures {
			fmt.Fprintf(out, "Failed %s: %s\n", failure.Date, failure.Error)
		}
	}
	if len(failures) > 0 {
		return fmt.Errorf("failed to create %d of %d time entries", len(failures), len(scheduleDates))
	}
	return nil
}

type timeCreationFailure struct {
	Date  string `json:"date"`
	Error string `json:"error"`
}

func timeEntryFromResponse(values map[string]any, fallback timeentry.Entry) (timeentry.Entry, error) {
	merged := make(map[string]any, len(values)+6)
	for key, value := range values {
		merged[key] = value
	}
	if timeResponseValueEmpty(merged["date"]) {
		merged["date"] = timeentry.DateKey(fallback.Date)
	}
	if timeResponseValueEmpty(merged["timeSpent"]) {
		merged["timeSpent"] = fallback.TimeSpent.Milliseconds()
	}
	if timeResponseValueEmpty(merged["notes"]) {
		merged["notes"] = fallback.Notes
	}
	if !timeResponseIDNamePresent(merged["project"]) && fallback.Project.ID != "" {
		merged["project"] = timeResponseIDName(fallback.Project)
	}
	if !timeResponseIDNamePresent(merged["task"]) && fallback.Task != nil {
		merged["task"] = timeResponseIDName(*fallback.Task)
	}
	if !timeResponseIDNamePresent(merged["ticket"]) && fallback.Ticket != nil {
		merged["ticket"] = timeResponseIDName(*fallback.Ticket)
	}
	if !timeResponseIDNamePresent(merged["person"]) && fallback.Person != nil {
		merged["person"] = timeResponseIDName(*fallback.Person)
	}
	entry, err := timeentry.FromMap(merged)
	if err != nil {
		return entry, err
	}
	if entry.ID == "" {
		entry.ID = fallback.ID
	}
	return entry, nil
}

func timeResponseValueEmpty(value any) bool {
	if value == nil {
		return true
	}
	text, ok := value.(string)
	return ok && strings.TrimSpace(text) == ""
}

func timeResponseIDNamePresent(value any) bool {
	values, ok := value.(map[string]any)
	if !ok || len(values) == 0 {
		return false
	}
	return stringField(values, "id") != "" || stringField(values, "label") != "" || stringField(values, "name") != ""
}

func timeResponseIDName(value timeentry.IDName) map[string]any {
	return map[string]any{"id": value.ID, "label": value.Name}
}

func timeEdit(ctx context.Context, cfg *config.Config, client *solutions.Client, args []string, in io.Reader, out io.Writer) error {
	if err := requireLogin(cfg); err != nil {
		return err
	}
	selector := ""
	optionArgs := args
	if len(args) > 0 && !strings.HasPrefix(args[0], "-") {
		selector = args[0]
		optionArgs = args[1:]
	}
	options, err := parseTimeEntryOptions(optionArgs)
	if err != nil {
		return err
	}
	if len(options.positionals) > 0 {
		return fmt.Errorf("unexpected argument %q", options.positionals[0])
	}
	if options.repeatSet || options.fromSet || options.toSet {
		return errors.New("schedules are only available when adding entries")
	}
	interactive := timeInteractive(in, out, optionArgs)
	var entry timeentry.Entry
	switch {
	case selector != "":
		entry, err = findTimeEntry(ctx, client, selector)
	case interactive:
		entry, err = selectTimeEntry(ctx, cfg, client, terminalTimeUI{in: in, out: out}, out)
	default:
		return errors.New("usage: panda time edit <id|date#N> [--time ...] [--notes ...]")
	}
	if err != nil {
		return err
	}
	if interactive {
		options, err = promptTimeEditOptions(ctx, cfg, client, entry, terminalTimeUI{in: in, out: out}, out)
		if err != nil {
			return err
		}
	}
	now := timeNow()

	project := config.Project{ID: entry.Project.ID, Name: entry.Project.Name}
	projectChanged := false
	if options.projectSet {
		resolved, err := resolveTimeProject(ctx, client, cfg, options.project)
		if err != nil {
			return err
		}
		if resolved.ID != project.ID {
			projectChanged = true
		}
		project = *resolved
	}
	if project.ID == "" {
		resolved, err := timeDefaultProject(cfg)
		if err != nil {
			return err
		}
		project = *resolved
	}

	scope := entry.Scope()
	if options.scopeSet {
		scope, err = timeentry.NormalizeScope(options.scope)
		if err != nil {
			return err
		}
	}
	if options.taskSet && scope != timeentry.ScopeTask {
		return errors.New("--task can only be used with --scope task")
	}
	if options.ticketSet && scope != timeentry.ScopeSupportTicket {
		return errors.New("--ticket can only be used with --scope supportTicket")
	}

	date := entry.Date
	if options.dateSet {
		date, err = timeentry.ParseDate(options.date, now)
		if err != nil {
			return err
		}
	}
	duration := entry.TimeSpent
	if options.durationSet {
		duration, err = timeentry.ParseDuration(options.duration)
		if err != nil {
			return err
		}
	}
	if options.todo {
		if options.durationSet && duration != 0 {
			return errors.New("--todo cannot be combined with a non-zero duration")
		}
		duration = 0
	}
	notes := entry.Notes
	if options.notesSet {
		if strings.TrimSpace(options.notes) == "" {
			return errors.New("notes cannot be empty")
		}
		notes = options.notes
	}

	taskSelector, ticketSelector := options.task, options.ticket
	if projectChanged && !options.taskSet && !options.ticketSet {
		taskSelector, ticketSelector = "", ""
	}
	if !options.taskSet && !projectChanged {
		if entry.Task != nil {
			taskSelector = entry.Task.ID
		}
	}
	if !options.ticketSet && !projectChanged {
		if entry.Ticket != nil {
			ticketSelector = entry.Ticket.ID
		}
	}
	target, err := resolveTimeTarget(ctx, client, project.ID, scope, taskSelector, ticketSelector, in, out)
	if err != nil {
		return err
	}
	payload := map[string]any{
		"project":   map[string]any{"id": project.ID, "label": project.Name},
		"task":      nil,
		"ticket":    nil,
		"date":      timeentry.DateKey(date),
		"timeSpent": duration.Milliseconds(),
		"notes":     notes,
	}
	if scope == timeentry.ScopeTask {
		payload["task"] = target.ID
	}
	if scope == timeentry.ScopeSupportTicket {
		payload["ticket"] = target.ID
	}
	updatedMap, err := client.UpdateTimeEntry(ctx, entry.ID, payload)
	if err != nil {
		return err
	}
	fallback := timeentry.Entry{
		ID:        entry.ID,
		Project:   timeentry.IDName{ID: project.ID, Name: project.Name},
		Person:    entry.Person,
		Date:      date,
		TimeSpent: duration,
		Notes:     notes,
	}
	if scope == timeentry.ScopeTask {
		fallback.Task = &timeentry.IDName{ID: target.ID, Name: target.Name}
	}
	if scope == timeentry.ScopeSupportTicket {
		fallback.Ticket = &timeentry.IDName{ID: target.ID, Name: target.Name}
	}
	updated, err := timeEntryFromResponse(updatedMap, fallback)
	if err != nil {
		return err
	}
	if options.json {
		return renderTimeEntryJSON(out, updated)
	}
	fmt.Fprintf(out, "Updated %s on %s (%s).\n", timeentry.FormatDuration(updated.TimeSpent), timeentry.DateKey(updated.Date), updated.ID)
	return nil
}

func timeRemove(ctx context.Context, cfg *config.Config, client *solutions.Client, args []string, in io.Reader, out io.Writer) error {
	if err := requireLogin(cfg); err != nil {
		return err
	}
	if len(args) == 0 {
		return errors.New("usage: panda time remove <id|date#N> [--yes] [--json]")
	}
	selector := args[0]
	yes := false
	jsonOutput := false
	for _, arg := range args[1:] {
		switch arg {
		case "--yes", "-y":
			yes = true
		case "--json":
			jsonOutput = true
		default:
			return fmt.Errorf("unexpected option %q", arg)
		}
	}
	entry, err := findTimeEntry(ctx, client, selector)
	if err != nil {
		return err
	}
	if !yes {
		if !isInteractiveTerminal(in, out) {
			return errors.New("confirmation is required; pass --yes to remove a time entry")
		}
		answer, err := prompt(in, out, fmt.Sprintf("Remove %s on %s (%s)? [y/N] ", timeentry.FormatDuration(entry.TimeSpent), timeentry.DateKey(entry.Date), entry.Notes))
		if err != nil {
			return err
		}
		if !strings.EqualFold(strings.TrimSpace(answer), "y") && !strings.EqualFold(strings.TrimSpace(answer), "yes") {
			fmt.Fprintln(out, "Canceled.")
			return nil
		}
	}
	if err := client.DeleteTimeEntry(ctx, entry.ID); err != nil {
		return err
	}
	if jsonOutput {
		return renderTimeRemoveJSON(out, entry)
	}
	fmt.Fprintf(out, "Removed time entry %s.\n", entry.ID)
	return nil
}

func findTimeEntry(ctx context.Context, client *solutions.Client, selector string) (timeentry.Entry, error) {
	selector = strings.TrimSpace(selector)
	if selector == "" {
		return timeentry.Entry{}, errors.New("time entry selector cannot be empty")
	}
	if strings.Contains(selector, "#") {
		parts := strings.SplitN(selector, "#", 2)
		now := timeNow()
		date, err := timeentry.ParseDate(parts[0], now)
		if err != nil {
			return timeentry.Entry{}, err
		}
		index, err := strconv.Atoi(parts[1])
		if err != nil || index < 1 {
			return timeentry.Entry{}, fmt.Errorf("invalid entry index %q; use date#N starting at 1", parts[1])
		}
		user, err := client.FindUser(ctx, client.Email)
		if err != nil {
			return timeentry.Entry{}, err
		}
		entries, err := fetchTimeEntries(ctx, client, stringField(user, "id"), timeentry.DayRange(date))
		if err != nil {
			return timeentry.Entry{}, err
		}
		sortTimeEntries(entries)
		if index > len(entries) {
			return timeentry.Entry{}, fmt.Errorf("there are only %d entries on %s", len(entries), timeentry.DateKey(date))
		}
		return entries[index-1], nil
	}
	entryMap, err := client.GetTimeEntry(ctx, selector)
	if err != nil {
		return timeentry.Entry{}, err
	}
	return timeentry.FromMap(entryMap)
}

type timeRangeOptions struct {
	date     string
	dateSet  bool
	week     string
	weekSet  bool
	month    string
	monthSet bool
	from     string
	fromSet  bool
	to       string
	toSet    bool
	project  string
	scopes   []string
	missing  bool
	todos    bool
	allDays  bool
	json     bool
	wide     bool
	verbose  bool
	grouping string
}

func parseTimeRangeOptions(args []string) (timeRangeOptions, error) {
	var options timeRangeOptions
	for index := 0; index < len(args); index++ {
		arg := args[index]
		name, value, hasValue := splitTimeOption(arg)
		takeValue := func() (string, error) {
			if hasValue {
				return value, nil
			}
			if index+1 >= len(args) {
				return "", fmt.Errorf("%s requires a value", name)
			}
			index++
			return args[index], nil
		}
		switch name {
		case "--date":
			optionValue, err := takeValue()
			if err != nil {
				return options, err
			}
			options.date, options.dateSet = optionValue, true
		case "--week":
			options.weekSet = true
			if hasValue {
				options.week = value
			} else if index+1 < len(args) && isWeekRangeValue(args[index+1]) {
				index++
				options.week = args[index]
			}
		case "--month":
			options.monthSet = true
			if hasValue {
				options.month = value
			} else if index+1 < len(args) && isMonthRangeValue(args[index+1]) {
				index++
				options.month = args[index]
			}
		case "--from":
			optionValue, err := takeValue()
			if err != nil {
				return options, err
			}
			options.from, options.fromSet = optionValue, true
		case "--to":
			optionValue, err := takeValue()
			if err != nil {
				return options, err
			}
			options.to, options.toSet = optionValue, true
		case "--project":
			optionValue, err := takeValue()
			if err != nil {
				return options, err
			}
			options.project = optionValue
		case "--scope":
			optionValue, err := takeValue()
			if err != nil {
				return options, err
			}
			for _, scope := range strings.Split(optionValue, ",") {
				if strings.TrimSpace(scope) != "" {
					options.scopes = append(options.scopes, strings.TrimSpace(scope))
				}
			}
		case "--missing":
			options.missing = true
		case "--todos", "--todo":
			options.todos = true
		case "--all-days":
			options.allDays = true
		case "--json":
			options.json = true
		case "--wide":
			options.wide = true
		case "--verbose", "-v":
			options.verbose = true
		case "--by":
			optionValue, err := takeValue()
			if err != nil {
				return options, err
			}
			options.grouping = optionValue
		default:
			if strings.HasPrefix(arg, "-") {
				return options, fmt.Errorf("unexpected option %q", arg)
			}
			return options, fmt.Errorf("unexpected argument %q", arg)
		}
	}
	return options, nil
}

func isWeekRangeValue(value string) bool {
	value = strings.ToLower(strings.TrimSpace(value))
	if value == "this" || value == "last" {
		return true
	}
	parts := strings.Split(value, "-w")
	if len(parts) != 2 {
		return false
	}
	if _, err := strconv.Atoi(parts[0]); err != nil {
		return false
	}
	week, err := strconv.Atoi(parts[1])
	return err == nil && week >= 1 && week <= 53
}

func isMonthRangeValue(value string) bool {
	value = strings.ToLower(strings.TrimSpace(value))
	if value == "this" || value == "last" {
		return true
	}
	_, err := time.Parse("2006-01", value)
	return err == nil
}

func resolveTimeRange(options timeRangeOptions, now time.Time) (timeentry.DateRange, error) {
	rangeForms := 0
	if options.dateSet {
		rangeForms++
	}
	if options.weekSet {
		rangeForms++
	}
	if options.monthSet {
		rangeForms++
	}
	if options.fromSet || options.toSet {
		rangeForms++
	}
	if rangeForms > 1 {
		return timeentry.DateRange{}, errors.New("choose only one range: --date, --week, --month, or --from/--to")
	}
	if options.fromSet || options.toSet {
		if !options.fromSet || !options.toSet {
			return timeentry.DateRange{}, errors.New("--from and --to must be used together")
		}
		from, err := timeentry.ParseDate(options.from, now)
		if err != nil {
			return timeentry.DateRange{}, err
		}
		to, err := timeentry.ParseDate(options.to, now)
		if err != nil {
			return timeentry.DateRange{}, err
		}
		return timeentry.CustomRange(from, to)
	}
	if options.weekSet {
		return timeentry.WeekRangeFromValue(options.week, now)
	}
	if options.monthSet {
		return timeentry.MonthRangeFromValue(options.month, now)
	}
	date, err := timeentry.ParseDate(options.date, now)
	if err != nil {
		return timeentry.DateRange{}, err
	}
	return timeentry.DayRange(date), nil
}

func parseTimeScopes(values []string) (map[timeentry.Scope]bool, error) {
	if len(values) == 0 {
		return nil, nil
	}
	scopes := make(map[timeentry.Scope]bool, len(values))
	for _, value := range values {
		scope, err := timeentry.NormalizeScope(value)
		if err != nil {
			return nil, err
		}
		scopes[scope] = true
	}
	return scopes, nil
}

func timeList(ctx context.Context, cfg *config.Config, client *solutions.Client, args []string, out io.Writer) error {
	if err := requireLogin(cfg); err != nil {
		return err
	}
	options, err := parseTimeRangeOptions(args)
	if err != nil {
		return err
	}
	now := timeNow()
	dateRange, err := resolveTimeRange(options, now)
	if err != nil {
		return err
	}
	entries, days, scopes, projectFilter, err := collectTimeReport(ctx, cfg, client, options, dateRange, now)
	if err != nil {
		return err
	}
	displayDays := filterTimeDays(days, options)
	if options.json {
		return renderTimeListJSON(out, dateRange, options, scopes, projectFilter, displayDays, entries)
	}
	return renderTimeList(out, out, dateRange, options, displayDays, entries)
}

func timeSummary(ctx context.Context, cfg *config.Config, client *solutions.Client, args []string, out io.Writer) error {
	if err := requireLogin(cfg); err != nil {
		return err
	}
	options, err := parseTimeRangeOptions(args)
	if err != nil {
		return err
	}
	if options.missing || options.todos || options.allDays || options.wide {
		return errors.New("summary supports range, --project, --scope, --by, and --json")
	}
	if options.verbose {
		return errors.New("summary does not support --verbose")
	}
	now := timeNow()
	dateRange, err := resolveTimeRange(options, now)
	if err != nil {
		return err
	}
	grouping := timeentry.GroupDay
	if options.grouping != "" {
		grouping, err = timeentry.ParseGrouping(options.grouping)
		if err != nil {
			return err
		}
	}
	_, days, scopes, projectFilter, err := collectTimeReport(ctx, cfg, client, options, dateRange, now)
	if err != nil {
		return err
	}
	periods := timeentry.GroupSummaries(days, grouping)
	total := timeentry.Totals(days)
	if options.json {
		return renderTimeSummaryJSON(out, dateRange, grouping, scopes, projectFilter, periods, total)
	}
	return renderTimeSummary(out, dateRange, grouping, periods, total)
}

func collectTimeReport(ctx context.Context, cfg *config.Config, client *solutions.Client, options timeRangeOptions, dateRange timeentry.DateRange, now time.Time) ([]timeentry.Entry, []timeentry.DaySummary, map[timeentry.Scope]bool, *config.Project, error) {
	user, err := currentTimeUser(ctx, cfg, client)
	if err != nil {
		return nil, nil, nil, nil, err
	}
	var projectFilter *config.Project
	if strings.TrimSpace(options.project) != "" {
		projectFilter, err = resolveTimeProject(ctx, client, cfg, options.project)
		if err != nil {
			return nil, nil, nil, nil, err
		}
	}
	scopes, err := parseTimeScopes(options.scopes)
	if err != nil {
		return nil, nil, nil, nil, err
	}
	entries, err := fetchTimeEntries(ctx, client, user.ID, dateRange)
	if err != nil {
		return nil, nil, nil, nil, err
	}
	filtered := entries[:0]
	for _, entry := range entries {
		if projectFilter != nil && entry.Project.ID != projectFilter.ID {
			continue
		}
		if scopes != nil && !scopes[entry.Scope()] {
			continue
		}
		filtered = append(filtered, entry)
	}
	entries = filtered
	sortTimeEntries(entries)
	settings := cfg.TimeSettings()
	days := timeentry.Summarize(entries, dateRange, timeCalendar(settings), now)
	return entries, days, scopes, projectFilter, nil
}

func filterTimeDays(days []timeentry.DaySummary, options timeRangeOptions) []timeentry.DaySummary {
	filtered := make([]timeentry.DaySummary, 0, len(days))
	for _, day := range days {
		if options.missing && day.Missing <= 0 {
			continue
		}
		if options.todos {
			hasTodo := false
			for _, entry := range day.Entries {
				if entry.IsTodo() {
					hasTodo = true
					break
				}
			}
			if !hasTodo {
				continue
			}
		}
		if !options.allDays && !options.missing && !options.todos {
			if len(day.Entries) == 0 && day.Missing <= 0 {
				continue
			}
		}
		filtered = append(filtered, day)
	}
	return filtered
}

func sortTimeEntries(entries []timeentry.Entry) {
	sort.SliceStable(entries, func(i, j int) bool {
		if entries[i].Date.Equal(entries[j].Date) {
			return entries[i].ID < entries[j].ID
		}
		return entries[i].Date.Before(entries[j].Date)
	})
}

func fetchTimeEntries(ctx context.Context, client *solutions.Client, userID string, dateRange timeentry.DateRange) ([]timeentry.Entry, error) {
	query := timeEntryQuery(userID, dateRange)
	values, err := client.ListTimeEntries(ctx, query)
	if err != nil {
		return nil, err
	}
	entries, err := timeentry.FromMaps(values)
	if err != nil {
		return nil, err
	}
	filtered := make([]timeentry.Entry, 0, len(entries))
	for _, entry := range entries {
		if entry.Date.Before(dateRange.Start) || entry.Date.After(dateRange.End) {
			continue
		}
		filtered = append(filtered, entry)
	}
	return filtered, nil
}

func timeEntryQuery(userID string, dateRange timeentry.DateRange) url.Values {
	query := url.Values{
		"person":     []string{userID},
		"_sortField": []string{"date"},
		"_sortType":  []string{"asc"},
	}
	if dateRange.Kind == timeentry.RangeDay && dateRange.Start.Equal(dateRange.End) {
		query.Set("date", timeentry.DateKey(dateRange.Start))
		return query
	}
	start := dateRange.Start
	end := time.Date(dateRange.End.Year(), dateRange.End.Month(), dateRange.End.Day(), 23, 59, 59, int(999*time.Millisecond), dateRange.End.Location())
	query.Set("date", fmt.Sprintf("between(%d,%d)", start.UnixMilli(), end.UnixMilli()))
	return query
}

func timeLoggedByDate(ctx context.Context, client *solutions.Client, userID string, start, end time.Time) (map[string]time.Duration, error) {
	dateRange, err := timeentry.CustomRange(start, end)
	if err != nil {
		return nil, err
	}
	entries, err := fetchTimeEntries(ctx, client, userID, dateRange)
	if err != nil {
		return nil, err
	}
	logged := make(map[string]time.Duration)
	for _, entry := range entries {
		logged[timeentry.DateKey(entry.Date)] += entry.TimeSpent
	}
	return logged, nil
}

func resolveTimeTarget(ctx context.Context, client *solutions.Client, projectID string, scope timeentry.Scope, taskSelector, ticketSelector string, in io.Reader, out io.Writer) (timeentry.IDName, error) {
	if scope == timeentry.ScopeGlobal {
		return timeentry.IDName{}, nil
	}
	var (
		choices []map[string]any
		err     error
		label   string
	)
	if scope == timeentry.ScopeTask {
		label = "Task"
		choices, err = client.ListTaskChoices(ctx, projectID)
	} else {
		label = "Support ticket"
		choices, err = client.ListSupportTickets(ctx, projectID)
	}
	if err != nil {
		return timeentry.IDName{}, err
	}
	selector := taskSelector
	if scope == timeentry.ScopeSupportTicket {
		selector = ticketSelector
	}
	if selector != "" {
		return matchTimeChoice(choices, selector)
	}
	if !isInteractiveTerminal(in, out) {
		flagName := "--task"
		if scope == timeentry.ScopeSupportTicket {
			flagName = "--ticket"
		}
		return timeentry.IDName{}, fmt.Errorf("%s is required when --scope %s is used outside an interactive terminal", flagName, scope)
	}
	options := make([]selectorOption, 0, len(choices))
	for _, choice := range choices {
		id := stringField(choice, "id")
		if id == "" {
			continue
		}
		options = append(options, selectorOption{value: id, label: timeChoiceLabel(choice)})
	}
	if len(options) == 0 {
		return timeentry.IDName{}, fmt.Errorf("no %ss are available in this project", strings.ToLower(label))
	}
	selected, err := selectSingleOption(in, out, label, options, "")
	if err != nil {
		return timeentry.IDName{}, err
	}
	for _, choice := range choices {
		if stringField(choice, "id") == selected {
			return timeentry.IDName{ID: selected, Name: timeChoiceName(choice)}, nil
		}
	}
	return timeentry.IDName{}, errors.New("selected task was not found")
}

func matchTimeChoice(choices []map[string]any, selector string) (timeentry.IDName, error) {
	for _, choice := range choices {
		if stringField(choice, "id") == selector || stringField(choice, "number") == selector {
			return timeentry.IDName{ID: stringField(choice, "id"), Name: timeChoiceName(choice)}, nil
		}
	}
	var exact []map[string]any
	for _, choice := range choices {
		for _, candidate := range timeChoiceCandidates(choice) {
			if strings.EqualFold(candidate, selector) {
				exact = append(exact, choice)
				break
			}
		}
	}
	if len(exact) == 1 {
		return timeentry.IDName{ID: stringField(exact[0], "id"), Name: timeChoiceName(exact[0])}, nil
	}
	if len(exact) > 1 {
		return timeentry.IDName{}, fmt.Errorf("task/ticket %q is ambiguous; use its ID or number", selector)
	}
	query := normalizeMemberSelector(selector)
	var partial []map[string]any
	for _, choice := range choices {
		for _, candidate := range timeChoiceCandidates(choice) {
			if strings.Contains(normalizeMemberSelector(candidate), query) {
				partial = append(partial, choice)
				break
			}
		}
	}
	if len(partial) == 1 {
		return timeentry.IDName{ID: stringField(partial[0], "id"), Name: timeChoiceName(partial[0])}, nil
	}
	if len(partial) > 1 {
		labels := make([]string, 0, len(partial))
		for _, choice := range partial {
			labels = append(labels, timeChoiceLabel(choice))
		}
		return timeentry.IDName{}, fmt.Errorf("%q is ambiguous; matches %s", selector, strings.Join(labels, ", "))
	}
	return timeentry.IDName{}, fmt.Errorf("%q was not found in this project", selector)
}

func timeChoiceName(choice map[string]any) string {
	for _, field := range []string{"label", "title", "name"} {
		if value := stringField(choice, field); value != "" {
			return value
		}
	}
	return stringField(choice, "id")
}

func timeChoiceCandidates(choice map[string]any) []string {
	values := make([]string, 0, 4)
	for _, field := range []string{"label", "title", "name", "number"} {
		if value := stringField(choice, field); value != "" {
			values = append(values, value)
		}
	}
	return values
}

func timeChoiceLabel(choice map[string]any) string {
	number := stringField(choice, "number")
	label := timeChoiceName(choice)
	status := stringField(choice, "status")
	if number != "" {
		label = "#" + number + " " + label
	}
	if status != "" {
		label += " [" + status + "]"
	}
	return label
}
