// SPDX-License-Identifier: Elastic-2.0

package invoice

import (
	"encoding/json"
	"strings"
	"testing"
)

// The digest of a handover is stored. Input without an introduction keeps the encoding it had
// before the field came, or the retry of an old request would count as other input.
func TestAnEmptyIntroductionIsNotInTheDigest(t *testing.T) {
	t.Parallel()
	const before = `{"PaymentTermID":null,"CashAccountID":null,"PaymentDays":null,"PaymentDate":null,"PaymentTextOverride":false,` +
		`"PaymentDateOverride":false,"Reselect":false,"PaymentTemplate":"","Subject":"S","CustomerID":"00000000-0000-0000-0000-000000000000",` +
		`"Language":"","ServiceDateFrom":null,"ServiceDateTo":null,"DueDate":null,"ValidUntil":null,"PaymentTerms":"","Notes":"N",` +
		`"CustomerReference":"","TaxCase":"","TaxExemptionReason":"","BuyerReference":"","Lines":[],"Discount":{},"DiscountReason":null}`
	got, err := json.Marshal(Draft{Subject: "S", Notes: "N", Lines: []Line{}, KeepIntroduction: true})
	if err != nil || string(got) != before {
		t.Errorf("encoding changed: %v\n%s\n%s", err, got, before)
	}
	got, err = json.Marshal(Draft{Introduction: "Hello"})
	if err != nil || !strings.Contains(string(got), `"Introduction":"Hello"`) {
		t.Errorf("an introduction is not in the digest: %v %s", err, got)
	}
}
