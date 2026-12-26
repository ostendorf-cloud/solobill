// SPDX-License-Identifier: Elastic-2.0

package export

import (
	"encoding/hex"
	"fmt"
	"reflect"
	"strconv"
	"strings"
	"time"
	"unicode"

	"github.com/google/uuid"
)

// kind says how a column is written and how index.xml describes it.
type kind int

const (
	text kind = iota
	number
	date
)

// column is one column of a CSV file.
type column struct {
	name, description string
	kind              kind
	// accuracy is the number of decimal places of a number.
	accuracy int
}

// table is one CSV file.
type table struct {
	name, description string
	columns           []column
	rows              [][]string
}

// The layouts of dates and times in the CSV files.
const (
	dateLayout = "02.01.2006"
	timeLayout = "02.01.2006 15:04:05"
)

// snake is the column of a field of a generated row.
func snake(field string) string {
	field = strings.ReplaceAll(field, "ID", "Id")
	var out strings.Builder
	for i, r := range field {
		if unicode.IsUpper(r) {
			if i > 0 {
				out.WriteByte('_')
			}
			r = unicode.ToLower(r)
		}
		out.WriteRune(r)
	}
	return out.String()
}

// describe turns a column of the database into one of a CSV file. Amounts, rates and quantities are
// integers in the database and are written with a decimal comma, so their names say the unit.
func describe(source string, field reflect.Type) column {
	switch {
	case strings.HasSuffix(source, "_cents"):
		return column{name: strings.TrimSuffix(source, "_cents") + "_eur", kind: number, accuracy: 2, description: "EUR"}
	case strings.HasSuffix(source, "_permyriad"):
		return column{name: strings.TrimSuffix(source, "_permyriad") + "_percent", kind: number, accuracy: 2, description: "Percent"}
	case strings.HasSuffix(source, "_thousandths"):
		return column{name: strings.TrimSuffix(source, "_thousandths"), kind: number, accuracy: 3}
	}
	if field.Kind() == reflect.Pointer {
		field = field.Elem()
	}
	switch {
	case field == reflect.TypeFor[time.Time]():
		if strings.HasSuffix(source, "_at") || source == "retain_until" {
			return column{name: source, kind: text, description: "DD.MM.YYYY HH:MM:SS, UTC"}
		}
		return column{name: source, kind: date}
	case field.Kind() == reflect.Int32 || field.Kind() == reflect.Int64:
		return column{name: source, kind: number}
	default:
		return column{name: source, kind: text}
	}
}

// decimal writes an integer of the smallest unit with a decimal comma.
func decimal(n int64, places int) string {
	s := strconv.FormatInt(n, 10)
	if places == 0 {
		return s
	}
	sign := ""
	if n < 0 {
		sign, s = "-", s[1:]
	}
	if len(s) <= places {
		s = strings.Repeat("0", places-len(s)+1) + s
	}
	return sign + s[:len(s)-places] + "," + s[len(s)-places:]
}

// format writes one value. NULL is empty.
func format(c column, source string, v reflect.Value) (string, error) {
	if v.Kind() == reflect.Pointer {
		if v.IsNil() {
			return "", nil
		}
		v = v.Elem()
	}
	switch value := v.Interface().(type) {
	case string:
		return value, nil
	case bool:
		return strconv.FormatBool(value), nil
	case int32:
		return decimal(int64(value), c.accuracy), nil
	case int64:
		return decimal(value, c.accuracy), nil
	case uuid.UUID:
		return value.String(), nil
	case time.Time:
		if c.kind == date {
			return value.Format(dateLayout), nil
		}
		return value.UTC().Format(timeLayout), nil
	case []byte:
		// changes is JSON, every other byte column is a hash.
		if source == "changes" {
			return string(value), nil
		}
		return hex.EncodeToString(value), nil
	default:
		return "", fmt.Errorf("column %s: a value of type %T", source, value)
	}
}

// tableOf makes a table from rows of a generated type. The columns are the fields, so a table
// without rows has them too.
func tableOf[T any](name, description string, rows []T) (table, error) {
	row := reflect.TypeFor[T]()
	out := table{name: name, description: description, columns: make([]column, row.NumField()), rows: make([][]string, len(rows))}
	sources := make([]string, row.NumField())
	for i := range row.NumField() {
		sources[i] = snake(row.Field(i).Name)
		out.columns[i] = describe(sources[i], row.Field(i).Type)
	}
	for i := range rows {
		v := reflect.ValueOf(rows[i])
		out.rows[i] = make([]string, len(out.columns))
		for j, c := range out.columns {
			cell, err := format(c, sources[j], v.Field(j))
			if err != nil {
				return table{}, fmt.Errorf("table %s: %w", name, err)
			}
			out.rows[i][j] = cell
		}
	}
	return out, nil
}

// csv writes the table: semicolons, CRLF, a header row, and text in quotes. Text is not altered,
// also when a spreadsheet would read it as a formula: the data is evidence.
func (t table) csv() []byte {
	var out strings.Builder
	line := func(cells []string, header bool) {
		for i, cell := range cells {
			if i > 0 {
				out.WriteByte(';')
			}
			if header || (t.columns[i].kind == text && cell != "") {
				out.WriteString(`"` + strings.ReplaceAll(cell, `"`, `""`) + `"`)
			} else {
				out.WriteString(cell)
			}
		}
		out.WriteString("\r\n")
	}
	names := make([]string, len(t.columns))
	for i, c := range t.columns {
		names[i] = c.name
	}
	line(names, true)
	for _, r := range t.rows {
		line(r, false)
	}
	return []byte(out.String())
}
