package report

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"strings"
	"text/tabwriter"
	"unicode/utf8"

	"github.com/jmespinosa-slingr/panda-cli/internal/ui"
)

type TableRow struct {
	Cells []string
	Style string
}

type TableOptions struct {
	Width            int
	FlexibleColumn   int
	DropOrder        []string
	TruncateFlexible bool
	Ellipsis         string
}

func RenderTable(out, colorTarget io.Writer, headers []string, rows []TableRow, options TableOptions) error {
	if len(headers) == 0 {
		return errors.New("cannot render a table without headers")
	}
	if options.FlexibleColumn < 0 || options.FlexibleColumn >= len(headers) {
		options.FlexibleColumn = len(headers) - 1
	}
	if options.Width > 0 {
		return writeResponsiveTable(out, colorTarget, headers, rows, options)
	}
	return writeFullTable(out, colorTarget, headers, rows)
}

func writeFullTable(out, colorTarget io.Writer, headers []string, rows []TableRow) error {
	var table bytes.Buffer
	writer := tabwriter.NewWriter(&table, 0, 4, 2, ' ', 0)
	if _, err := fmt.Fprintln(writer, strings.Join(headers, "\t")); err != nil {
		return err
	}
	for _, row := range rows {
		if _, err := fmt.Fprintln(writer, strings.Join(row.Cells, "\t")); err != nil {
			return err
		}
	}
	if err := writer.Flush(); err != nil {
		return err
	}
	lines := strings.Split(strings.TrimSuffix(table.String(), "\n"), "\n")
	for index, line := range lines {
		if index > 0 {
			if style := rows[index-1].Style; style != "" {
				line = ui.ColorText(colorTarget, style, line)
			}
		}
		if _, err := fmt.Fprintln(out, line); err != nil {
			return err
		}
	}
	return nil
}

func writeResponsiveTable(out, colorTarget io.Writer, headers []string, rows []TableRow, options TableOptions) error {
	columns, widths := responsiveTableColumns(headers, rows, options.Width, options.FlexibleColumn, options.DropOrder)
	if len(columns) == 0 {
		return errors.New("could not choose columns for table")
	}
	flexiblePosition := -1
	for position, column := range columns {
		if column == options.FlexibleColumn {
			flexiblePosition = position
			break
		}
	}
	if flexiblePosition == -1 {
		return errors.New("flexible table column was dropped")
	}
	header := renderResponsiveTableLine(headers, columns, widths, options.FlexibleColumn, TruncateCell(headers[options.FlexibleColumn], widths[flexiblePosition]))
	if _, err := fmt.Fprintln(out, header); err != nil {
		return err
	}
	indent := responsiveTableIndent(widths)
	for _, row := range rows {
		value := ""
		if options.FlexibleColumn < len(row.Cells) {
			value = row.Cells[options.FlexibleColumn]
		}
		var lines []string
		if options.TruncateFlexible {
			lines = []string{truncateTableValue(value, widths[flexiblePosition], options.Ellipsis)}
		} else {
			lines = WrapValue(value, widths[flexiblePosition])
			if len(lines) == 0 {
				lines = []string{""}
			}
		}
		lines[0] = renderResponsiveTableLine(row.Cells, columns, widths, options.FlexibleColumn, lines[0])
		for index := 1; index < len(lines); index++ {
			lines[index] = strings.Repeat(" ", indent) + lines[index]
		}
		for _, line := range lines {
			if row.Style != "" {
				line = ui.ColorText(colorTarget, row.Style, line)
			}
			if _, err := fmt.Fprintln(out, line); err != nil {
				return err
			}
		}
	}
	return nil
}

func truncateTableValue(value string, width int, suffix string) string {
	if width < 1 {
		return ""
	}
	runes := []rune(value)
	if len(runes) <= width {
		return value
	}
	suffixRunes := []rune(suffix)
	if len(suffixRunes) >= width {
		return string(runes[:width])
	}
	return string(runes[:width-len(suffixRunes)]) + suffix
}

func responsiveTableColumns(headers []string, rows []TableRow, width, flexibleColumn int, dropOrder []string) ([]int, []int) {
	if len(headers) == 0 {
		return nil, nil
	}
	columnWidths := make([]int, len(headers))
	for column, header := range headers {
		columnWidths[column] = utf8.RuneCountInString(header)
	}
	for _, row := range rows {
		for column, cell := range row.Cells {
			if column >= len(columnWidths) {
				continue
			}
			if valueWidth := utf8.RuneCountInString(cell); valueWidth > columnWidths[column] {
				columnWidths[column] = valueWidth
			}
		}
	}

	columns := make([]int, len(headers))
	for index := range columns {
		columns[index] = index
	}
	headerIndex := make(map[string]int, len(headers))
	for index, header := range headers {
		headerIndex[header] = index
	}
	const padding = 2
	const minimumFlexibleWidth = 12
	for _, drop := range dropOrder {
		if responsiveTableRequiredWidth(columns, columnWidths, flexibleColumn, minimumFlexibleWidth, padding) <= width {
			break
		}
		column, ok := headerIndex[drop]
		if !ok || column == flexibleColumn {
			continue
		}
		for position, current := range columns {
			if current == column {
				columns = append(columns[:position], columns[position+1:]...)
				break
			}
		}
	}
	nonFlexibleWidth := 0
	for _, column := range columns {
		if column != flexibleColumn {
			nonFlexibleWidth += columnWidths[column]
		}
	}
	flexibleWidth := width - nonFlexibleWidth - padding*(len(columns)-1)
	if flexibleWidth < 1 {
		flexibleWidth = 1
	}
	widths := make([]int, len(columns))
	for position, column := range columns {
		if column == flexibleColumn {
			widths[position] = flexibleWidth
		} else {
			widths[position] = columnWidths[column]
		}
	}
	return columns, widths
}

func responsiveTableRequiredWidth(columns, columnWidths []int, flexibleColumn, minimumFlexibleWidth, padding int) int {
	total := padding * (len(columns) - 1)
	for _, column := range columns {
		if column == flexibleColumn {
			total += minimumFlexibleWidth
		} else {
			total += columnWidths[column]
		}
	}
	return total
}

func renderResponsiveTableLine(cells []string, columns, widths []int, flexibleColumn int, flexible string) string {
	var line strings.Builder
	for position, column := range columns {
		value := ""
		if column < len(cells) {
			value = cells[column]
		}
		if column == flexibleColumn {
			value = flexible
		}
		line.WriteString(value)
		if position < len(columns)-1 {
			line.WriteString(strings.Repeat(" ", max(0, widths[position]-utf8.RuneCountInString(value))+2))
		}
	}
	return line.String()
}

func responsiveTableIndent(widths []int) int {
	if len(widths) < 2 {
		return 0
	}
	indent := 2 * (len(widths) - 1)
	for _, width := range widths[:len(widths)-1] {
		indent += width
	}
	return indent
}
