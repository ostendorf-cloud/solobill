// SPDX-License-Identifier: Elastic-2.0

package invoice

import (
	"errors"
	"testing"

	"github.com/ostendorf-cloud/solobill/internal/problem"
)

func TestFailedCodes(t *testing.T) {
	for reason, want := range map[string]string{
		"does not fit its cell in the typeset document": problem.FieldNotPrintable,
		"a cancellation has no VAT":                     problem.FieldInvalid,
	} {
		var got *problem.Error
		if !errors.As(failed(map[string]string{"totals.vat": reason}), &got) || got.Fields[0].Code != want {
			t.Errorf("%q: %+v, want %s", reason, got, want)
		}
	}
}
