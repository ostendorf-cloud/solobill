// SPDX-License-Identifier: Elastic-2.0

package euer

import (
	"testing"

	"github.com/google/go-cmp/cmp"
)

func TestCompare(t *testing.T) {
	t.Parallel()
	figures := FiguresV1{
		IncomeTotal: Total{Line: 23, Code: "159"}, ExpenseTotal: Total{Line: 75, Code: "199"},
		IncomeCents: 1900, ExpenseCents: 500,
		Rows: []Row{
			{Key: "withdrawal_vat", Line: 17, Code: "140", Label: "Umsatzsteuer", AmountCents: 190},
			{Key: "vat_received", Line: 17, Code: "140", Label: "Umsatzsteuer", AmountCents: 1710},
			{Key: "meals_non_deductible", Line: 63, Code: "165", Label: "Bewirtung", Sign: 0, AmountCents: 300},
			{Key: "commute_costs", Line: 72, Code: "142", Label: "Wege", Sign: -1, AmountCents: 200},
		},
	}
	cents := func(v int64) *int64 { return &v }
	got := compare(figures, []FiledAmount{{Code: "140", Cents: 1900}, {Code: "142", Cents: 250}, {Code: "999", Cents: 1}, {Code: "159", Cents: 1900}})
	want := []ComparisonRow{
		{Code: "140", Line: 17, Label: "Umsatzsteuer", AmountCents: 1900, FiledCents: cents(1900)},
		{Code: "159", Line: 23, Total: TotalIncome, AmountCents: 1900, FiledCents: cents(1900)},
		// The column "nicht abziehbar" is compared too.
		{Code: "165", Line: 63, Label: "Bewirtung", AmountCents: 300},
		{Code: "142", Line: 72, Label: "Wege", AmountCents: 200, FiledCents: cents(250)},
		{Code: "199", Line: 75, Total: TotalExpense, AmountCents: 500},
		{Code: "999", FiledCents: cents(1)},
	}
	if diff := cmp.Diff(want, got); diff != "" {
		t.Errorf("rows (-want +got):\n%s", diff)
	}
	var differences []int64
	for _, r := range got {
		differences = append(differences, r.Difference())
	}
	if diff := cmp.Diff([]int64{0, 0, -300, 50, -500, 1}, differences); diff != "" {
		t.Errorf("differences (-want +got):\n%s", diff)
	}
}
