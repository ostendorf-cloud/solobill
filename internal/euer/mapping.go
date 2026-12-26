// SPDX-License-Identifier: Elastic-2.0

// Package euer computes the figures of the form Anlage EÜR of a year, records the amounts a person
// enters for it and closes years. A closed year is locked in the database: the triggers of the
// migration refuse whatever would change its figures.
package euer

import (
	"bytes"
	"embed"
	"encoding/json"
	"fmt"
	"strconv"
)

// The sides of a line.
const (
	SideIncome  = "income"
	SideExpense = "expense"
)

//go:embed mapping
var mappingFiles embed.FS

// Key is where the amount of a category goes on the form.
type Key struct {
	Line int `json:"line"`
	// Code is the Kennzahl of the form.
	Code string `json:"code"`
	Side string `json:"side"`
	// Sign is 1 or -1 in the sum of the side, or 0 for the column "nicht abziehbar", which is
	// shown and not summed.
	Sign  int    `json:"sign"`
	Label string `json:"label"`
}

// Total is a line that sums a side.
type Total struct {
	Line int    `json:"line"`
	Code string `json:"code"`
}

// Mapping is the form of one tax year.
type Mapping struct {
	TaxYear int `json:"tax_year"`
	// Checked says that the file was compared with the form line by line.
	Checked      bool           `json:"checked"`
	CheckedOn    string         `json:"checked_on"`
	Source       string         `json:"source"`
	IncomeTotal  Total          `json:"income_total"`
	ExpenseTotal Total          `json:"expense_total"`
	Keys         map[string]Key `json:"keys"`
}

// The years with a mapping.
const (
	firstMapped = 2024
	lastMapped  = 2026
)

var (
	mappings      = load[Mapping]("")
	assetMappings = load[assetMapping]("assets-")
)

// load reads the embedded files of one form. A broken one is a fault of the build, which every test
// finds.
func load[T any](prefix string) map[int]T {
	out := map[int]T{}
	for year := firstMapped; year <= lastMapped; year++ {
		data, err := mappingFiles.ReadFile("mapping/" + prefix + strconv.Itoa(year) + ".json")
		if err == nil {
			var m T
			decoder := json.NewDecoder(bytes.NewReader(data))
			decoder.DisallowUnknownFields()
			if err = decoder.Decode(&m); err == nil {
				out[year] = m
				continue
			}
		}
		panic(fmt.Sprintf("the mapping %s%d: %v", prefix, year, err))
	}
	return out
}

// MappingOf returns the form of a year.
func MappingOf(year int) (Mapping, bool) {
	m, ok := mappings[year]
	return m, ok
}
