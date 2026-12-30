package report

import (
	"fmt"
	"io"
	"strconv"

	"github.com/jmespinosa-slingr/panda-cli/internal/jsonutil"
	"github.com/jmespinosa-slingr/panda-cli/internal/task"
	"github.com/jmespinosa-slingr/panda-cli/internal/ui"
)

type ListEntry struct {
	Dir      string
	Metadata map[string]any
}

type ListGroup struct {
	Status  string
	Entries []ListEntry
	Totals  task.Effort
}

type ListReport struct {
	Groups              []ListGroup
	Total               task.Effort
	AssigneeTotals      []AssigneeEffortTotal
	SharedAssigneeTasks int
	LabelNames          map[string]string
	PackageNames        map[string]string
	ShowAssignees       bool
	ShowReviewers       bool
}

func RenderList(doc ListReport, out, colorTarget io.Writer, wide bool) error {
	if len(doc.Groups) == 0 {
		fmt.Fprintln(out, "No tasks match the filters.")
		return nil
	}
	terminal := ui.IsTerminal(colorTarget)
	terminalWidth := 0
	if terminal && !wide {
		terminalWidth, _, _ = ui.TerminalSize(colorTarget)
	}
	width := ListTableWidth(wide, terminal, terminalWidth)
	for index, group := range doc.Groups {
		if index > 0 {
			fmt.Fprintln(out, ui.ColorText(colorTarget, "2", "----------------------------------------"))
		}
		metadata := make([]map[string]any, 0, len(group.Entries))
		for _, entry := range group.Entries {
			metadata = append(metadata, entry.Metadata)
		}
		_, err := PrintTaskGroup(out, colorTarget, group.Status, metadata, doc.LabelNames, doc.PackageNames, doc.ShowAssignees, doc.ShowReviewers, width)
		if err != nil {
			return err
		}
	}
	fmt.Fprintf(out, "TOTAL (visible tasks): %d SP, %d hours\n", doc.Total.StoryPoints, doc.Total.Hours)
	return RenderAssigneeEffortSummary(out, colorTarget, "BY ASSIGNEE", doc.AssigneeTotals, doc.SharedAssigneeTasks)
}

func ListTableWidth(wide, terminal bool, terminalWidth int) int {
	if wide || !terminal {
		return 0
	}
	if terminalWidth < 1 {
		return 80
	}
	return terminalWidth
}

func PrintTaskGroup(out, colorTarget io.Writer, status string, tasks []map[string]any, labelNames, packageNames map[string]string, showAssignees, showReviewers bool, width int) (task.Effort, error) {
	style := "1;32"
	if status == "released" {
		style = "1;36"
	}
	fmt.Fprintln(out, ui.ColorText(colorTarget, style, DisplayStatus(status)))
	showRelease := status == "released"
	headers := []string{"NUMBER", "PRIORITY", "TYPE", "COMPLEXITY", "SP", "HOURS", "PACKAGE"}
	if showRelease {
		headers = append(headers, "RELEASE")
	}
	headers = append(headers, "LABELS")
	if showAssignees {
		headers = append(headers, "ASSIGNEES")
	}
	if showReviewers {
		headers = append(headers, "REVIEWERS")
	}
	headers = append(headers, "TITLE")
	var total task.Effort
	rows := make([]TableRow, 0, len(tasks))
	for _, currentTask := range tasks {
		number := jsonutil.StringField(currentTask, "number")
		if number == "" {
			number = task.Label(currentTask)
		}
		complexity := TableCell(currentTask["complexity"])
		if complexity == "" {
			complexity = "-"
		}
		storyPoints, hours := "-", "-"
		if estimate, ok := task.EffortFromMap(currentTask); ok {
			storyPoints = strconv.Itoa(estimate.StoryPoints)
			hours = strconv.Itoa(estimate.Hours)
			total.StoryPoints += estimate.StoryPoints
			total.Hours += estimate.Hours
		}
		pkg := RelationshipDisplayNameWithCatalog(currentTask["package"], packageNames)
		if pkg == "" {
			pkg = "-"
		}
		labels := LabelsDisplayWithCatalog(currentTask["labels"], labelNames)
		if labels == "" {
			labels = "-"
		}
		row := []string{TableCell(number), TableCell(currentTask["priority"]), TableCell(currentTask["type"]), complexity, storyPoints, hours, pkg}
		if showRelease {
			release := RelationshipDisplayName(currentTask["release"])
			if release == "" {
				release = "-"
			}
			row = append(row, TableCell(release))
		}
		row = append(row, labels)
		if showAssignees {
			assignees := AssigneesDisplay(currentTask["assignees"])
			if assignees == "" {
				assignees = "-"
			}
			row = append(row, TableCell(assignees))
		}
		if showReviewers {
			reviewers := AssigneesDisplay(currentTask["reviewers"])
			if reviewers == "" {
				reviewers = "-"
			}
			row = append(row, TableCell(reviewers))
		}
		row = append(row, TableCell(currentTask["title"]))
		rowStyle := ""
		if jsonutil.StringField(currentTask, "type") == "release" || status == "released" {
			rowStyle = "36"
		}
		rows = append(rows, TableRow{Cells: row, Style: rowStyle})
	}
	dropOrder := []string{"REVIEWERS", "ASSIGNEES", "LABELS", "PACKAGE", "RELEASE", "HOURS", "SP", "TYPE", "COMPLEXITY", "PRIORITY"}
	if err := RenderTable(out, colorTarget, headers, rows, TableOptions{
		Width:          width,
		FlexibleColumn: len(headers) - 1,
		DropOrder:      dropOrder,
	}); err != nil {
		return task.Effort{}, err
	}
	fmt.Fprintf(out, "Subtotal: %d SP, %d hours\n", total.StoryPoints, total.Hours)
	return total, nil
}
