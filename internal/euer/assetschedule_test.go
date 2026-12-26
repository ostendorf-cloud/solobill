// SPDX-License-Identifier: Elastic-2.0

package euer

import (
	"encoding/json"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/google/go-cmp/cmp"

	"github.com/ostendorf-cloud/solobill/internal/asset"
	"github.com/ostendorf-cloud/solobill/internal/category"
)

// Each file holds exactly the lines of the form that solobill fills in, each with its Kennzahl.
func TestAssetMappings(t *testing.T) {
	t.Parallel()
	six := []string{ItemCost, ItemOpening, ItemAdditions, ItemDepreciation, ItemDisposals, ItemClosing}
	four := []string{ItemCost, ItemOpening, ItemDepreciation, ItemClosing}
	want := []string{}
	add := func(section string, age int, items ...string) {
		for _, item := range items {
			want = append(want, fmt.Sprintf("%s %d %s", section, age, item))
		}
	}
	for _, group := range []string{asset.GroupIntangible, asset.GroupVehicle, asset.GroupOfficeEquipment, asset.GroupOtherMovable} {
		add(group, 0, six...)
	}
	add(SectionMovableTotal, 0, ItemDepreciation)
	add(SectionPool, 0, ItemAdditions, ItemDepreciation, ItemClosing)
	for age := 1; age <= 3; age++ {
		add(SectionPool, age, four...)
	}
	add(SectionPool, 4, four[:3]...)
	add(SectionPoolTotal, 0, ItemDepreciation)

	for _, year := range []int{2024, 2025, 2026} {
		m := assetMappings[year]
		if m.TaxYear != year || m.Checked != (year != 2024) || m.CheckedOn == "" || m.Source == "" {
			t.Errorf("%d: %+v", year, m)
		}
		got, lines, codes := []string{}, map[int]bool{}, map[string]bool{}
		for _, r := range m.Rows {
			got = append(got, fmt.Sprintf("%s %d %s", r.Section, r.Age, r.Item))
			if lines[r.Line] || codes[r.Code] || r.Label == "" {
				t.Errorf("%d: %+v", year, r)
			}
			lines[r.Line], codes[r.Code] = true, true
		}
		if diff := cmp.Diff(want, got); diff != "" {
			t.Errorf("rows of %d (-want +got):\n%s", year, diff)
		}
		if !slices.IsSortedFunc(m.Rows, func(a, b assetMappingRow) int { return a.Line - b.Line }) {
			t.Errorf("%d is not in the order of the lines", year)
		}
	}
}

func rowOf(t *testing.T, year int, section string, age int, item string) assetMappingRow {
	t.Helper()
	for _, r := range assetMappings[year].Rows {
		if r.Section == section && r.Age == age && r.Item == item {
			return r
		}
	}
	t.Fatalf("%d has no %s %d %s", year, section, age, item)
	return assetMappingRow{}
}

// The form of 2024 has no line 47, so its later lines are one lower.
func TestLinesOfTheAssetForms(t *testing.T) {
	t.Parallel()
	for _, tt := range []struct {
		section, item string
		age           int
		code          string
		old, line     int
	}{
		{asset.GroupIntangible, ItemCost, 0, "320", 34, 34},
		{asset.GroupVehicle, ItemClosing, 0, "406", 46, 46},
		{asset.GroupOfficeEquipment, ItemCost, 0, "410", 47, 48},
		{asset.GroupOtherMovable, ItemDepreciation, 0, "424", 58, 59},
		{SectionMovableTotal, ItemDepreciation, 0, "490", 62, 63},
		{SectionPool, ItemAdditions, 0, "432", 63, 64},
		{SectionPool, ItemCost, 4, "470", 78, 79},
		{SectionPoolTotal, ItemDepreciation, 0, "499", 81, 82},
	} {
		for year, line := range map[int]int{2024: tt.old, 2025: tt.line, 2026: tt.line} {
			if r := rowOf(t, year, tt.section, tt.age, tt.item); r.Line != line || r.Code != tt.code {
				t.Errorf("%d %s %d %s = line %d, %s", year, tt.section, tt.age, tt.item, r.Line, r.Code)
			}
		}
	}
}

// The line of Anlage EÜR that a label of a transfer names is the line of that key in the same year.
func TestTransfersToTheStatement(t *testing.T) {
	t.Parallel()
	for _, year := range []int{2024, 2025, 2026} {
		statement, _ := MappingOf(year)
		for _, tt := range []struct{ section, item, key string }{
			{asset.GroupIntangible, ItemDepreciation, category.IntangibleDepreciation},
			{SectionMovableTotal, ItemDepreciation, category.MovableDepreciation},
			{SectionPoolTotal, ItemDepreciation, category.PoolRelease},
			{asset.GroupIntangible, ItemDisposals, category.AssetRemainingValue},
			{asset.GroupVehicle, ItemDisposals, category.AssetRemainingValue},
			{asset.GroupOfficeEquipment, ItemDisposals, category.AssetRemainingValue},
			{asset.GroupOtherMovable, ItemDisposals, category.AssetRemainingValue},
		} {
			label := rowOf(t, year, tt.section, 0, tt.item).Label
			want := "Zeile " + strconv.Itoa(statement.Keys[tt.key].Line) + " der Anlage EÜR"
			if !strings.Contains(label, want) {
				t.Errorf("%d %s %s: %q does not name %q", year, tt.section, tt.item, label, want)
			}
		}
	}
}

func showSchedule(s AssetScheduleV1) []string {
	out := []string{}
	for _, r := range s.Rows {
		if r.AmountCents != 0 {
			out = append(out, fmt.Sprintf("%d %s %d %s %d", r.Line, r.Section, r.PoolYear, r.Item, r.AmountCents))
		}
	}
	return out
}

func TestComposeAssetSchedule(t *testing.T) {
	t.Parallel()
	movements := func(year int) asset.Movements {
		return asset.Movements{
			Year: year,
			Groups: map[string]asset.Movement{
				asset.GroupIntangible:   {DepreciationCents: 1},
				asset.GroupVehicle:      {DepreciationCents: 20},
				asset.GroupOtherMovable: {DepreciationCents: 300, ClosingCents: 5},
			},
			Pools: map[int]asset.Movement{year - 1: {DepreciationCents: 4000}, year - 4: {DepreciationCents: 50000}},
		}
	}
	for name, tt := range map[string]struct {
		year    int
		checked bool
		rows    int
		want    []string
	}{
		"a year with a form has every line": {
			year: 2025, checked: true, rows: 44,
			want: []string{
				"37 intangible 0 depreciation 1", "44 vehicle 0 depreciation 20", "59 other_movable 0 depreciation 300",
				"61 other_movable 0 closing 5", "63 movable_total 0 depreciation 320", "69 pool 2024 depreciation 4000",
				"81 pool 2021 depreciation 50000", "82 pool_total 0 depreciation 54000",
			},
		},
		"a year without a form has the lines with an amount": {
			year: 2027, rows: 8,
			want: []string{
				"0 intangible 0 depreciation 1", "0 vehicle 0 depreciation 20", "0 other_movable 0 depreciation 300",
				"0 other_movable 0 closing 5", "0 movable_total 0 depreciation 320", "0 pool 2026 depreciation 4000",
				"0 pool 2023 depreciation 50000", "0 pool_total 0 depreciation 54000",
			},
		},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			got := composeAssetSchedule(movements(tt.year))
			if got.Version != 1 || got.Year != tt.year || got.Checked != tt.checked || (got.Source != "") != tt.checked || len(got.Rows) != tt.rows {
				t.Errorf("schedule = %d %d %v %q with %d rows", got.Version, got.Year, got.Checked, got.Source, len(got.Rows))
			}
			if diff := cmp.Diff(tt.want, showSchedule(got)); diff != "" {
				t.Errorf("rows (-want +got):\n%s", diff)
			}
			for _, r := range got.Rows {
				if !tt.checked && (r.Code != "" || r.Label != "") {
					t.Errorf("a row of an unmapped year: %+v", r)
				}
			}
		})
	}
}

// Stored asset schedules never change shape: this is what a close of version 1 holds.
func TestAssetScheduleV1KeepsItsShape(t *testing.T) {
	t.Parallel()
	const stored = `{"version":1,"year":2025,"source":"s","checked":true,"rows":[{"section":"pool","pool_year":2025,` +
		`"item":"additions","line":64,"code":"432","label":"l","amount_cents":100}]}`
	s, err := DecodeAssetSchedule([]byte(stored))
	if err != nil {
		t.Fatal(err)
	}
	again, err := json.Marshal(s)
	if err != nil {
		t.Fatal(err)
	}
	if diff := cmp.Diff(stored, string(again)); diff != "" {
		t.Errorf("(-stored +written):\n%s", diff)
	}
	if _, err := DecodeAssetSchedule([]byte(`{"version":2}`)); err == nil {
		t.Error("read a schedule of another version")
	}
}
