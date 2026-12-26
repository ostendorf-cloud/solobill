// SPDX-License-Identifier: Elastic-2.0

package dataimport

import (
	"bytes"
	"encoding/csv"
	"errors"
	"fmt"
	"io"
	"slices"
	"strings"
	"unicode/utf8"
)

// record is one row of a table with its cells by column.
type record struct {
	table string
	line  int
	cells map[string]string
	// broken is set by the first error of the row.
	broken bool
}

// readTable reads the rows of a table. A header that lacks a column or has an unknown one is an
// error, and no row of such a table is read: ok is false then.
func readTable(t Table, content []byte, report *Report) (rows []*record, ok bool, err error) {
	fail := func(line int, column, code, detail string) {
		report.add(Problem{Severity: SeverityError, Table: t.Name, Row: line, Column: column, Code: code, Detail: detail})
	}
	content = bytes.TrimPrefix(content, []byte("\xef\xbb\xbf"))
	if !utf8.Valid(content) || bytes.ContainsRune(content, 0) {
		fail(0, "", ValueInvalid, "the file is not UTF-8")
		return nil, false, nil
	}
	r := csv.NewReader(bytes.NewReader(content))
	r.Comma = ';'
	r.FieldsPerRecord = -1
	header, err := r.Read()
	if errors.Is(err, io.EOF) {
		fail(1, "", ColumnMissing, "the file has no header")
		return nil, false, nil
	}
	if err != nil {
		fail(1, "", ValueInvalid, "not a CSV file")
		return nil, false, nil
	}
	ok = true
	seen := map[string]bool{}
	for i, column := range header {
		column = strings.TrimSpace(column)
		header[i] = column
		if !slices.Contains(t.Columns, column) || seen[column] {
			fail(1, column, ColumnUnknown, "")
			ok = false
		}
		seen[column] = true
	}
	for _, column := range t.Columns {
		if !seen[column] {
			fail(1, column, ColumnMissing, "")
			ok = false
		}
	}
	if !ok {
		return nil, false, nil
	}
	for {
		fields, err := r.Read()
		if errors.Is(err, io.EOF) {
			return rows, true, nil
		}
		var parse *csv.ParseError
		if errors.As(err, &parse) {
			// The rest of the file cannot be trusted after a broken quote.
			fail(parse.StartLine, "", ValueInvalid, "not a row of a CSV file")
			return rows, false, nil
		}
		if err != nil {
			return nil, false, fmt.Errorf("read the table %s: %w", t.Name, err)
		}
		line, _ := r.FieldPos(0)
		cells := make(map[string]string, len(header))
		empty := true
		for i, f := range fields {
			f = strings.TrimSpace(f)
			empty = empty && f == ""
			if i < len(header) {
				cells[header[i]] = f
			}
		}
		// A spreadsheet often saves empty rows.
		if empty {
			continue
		}
		if len(rows) == MaxTableRows {
			return nil, false, unreadable(fmt.Sprintf("the table %s has more than %d rows", t.Name, MaxTableRows))
		}
		row := &record{table: t.Name, line: line, cells: cells}
		if len(fields) != len(header) {
			fail(line, "", ValueInvalid, "not as many cells as the header has columns")
			row.broken = true
		}
		rows = append(rows, row)
	}
}
