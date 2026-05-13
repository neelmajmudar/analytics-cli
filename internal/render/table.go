package render

import (
	"fmt"
	"io"
	"strconv"

	"github.com/olekukonko/tablewriter"
)

// Column describes a single table column.
//
// Fmt is called for each row to produce the cell's string value. Secondary
// columns are dropped in compact mode.
type Column struct {
	Header    string
	Secondary bool
	Fmt       func(row any) string
}

// FmtFloat1 formats a float with one decimal place.
func FmtFloat1(v float64) string {
	return strconv.FormatFloat(v, 'f', 1, 64)
}

// FmtInt formats an integer count.
func FmtInt(v int) string {
	return strconv.Itoa(v)
}

// WriteTable renders rows as an ASCII table using the provided columns.
//
// In compact mode, columns whose Secondary field is true are omitted.
func WriteTable(w io.Writer, columns []Column, rows []any, compact bool) error {
	return WriteTableWithFootnote(w, columns, rows, compact, "")
}

// WriteTableWithFootnote behaves like WriteTable but also emits a footnote
// line after the table when footnote is non-empty.
func WriteTableWithFootnote(w io.Writer, columns []Column, rows []any, compact bool, footnote string) error {
	if w == nil {
		return fmt.Errorf("render: WriteTable: nil writer")
	}

	// Select the active column set up front so headers, body, and Fmt calls
	// stay in sync.
	active := make([]Column, 0, len(columns))
	for _, c := range columns {
		if compact && c.Secondary {
			continue
		}
		active = append(active, c)
	}

	headers := make([]string, len(active))
	for i, c := range active {
		headers[i] = c.Header
	}

	tw := tablewriter.NewWriter(w)
	tw.SetHeader(headers)
	tw.SetAutoWrapText(false)
	tw.SetAutoFormatHeaders(true)
	tw.SetHeaderAlignment(tablewriter.ALIGN_LEFT)
	tw.SetAlignment(tablewriter.ALIGN_LEFT)
	tw.SetBorder(true)

	for _, row := range rows {
		cells := make([]string, len(active))
		for i, c := range active {
			if c.Fmt == nil {
				cells[i] = ""
				continue
			}
			cells[i] = c.Fmt(row)
		}
		tw.Append(cells)
	}

	tw.Render()

	if footnote != "" {
		if _, err := fmt.Fprintln(w, footnote); err != nil {
			return fmt.Errorf("render: write footnote: %w", err)
		}
	}
	return nil
}
