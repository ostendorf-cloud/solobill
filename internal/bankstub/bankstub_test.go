// SPDX-License-Identifier: Elastic-2.0

package bankstub_test

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/ostendorf-cloud/solobill/internal/bankstub"
)

func TestRejectsMalformedToken(t *testing.T) {
	t.Parallel()

	stub := bankstub.New(bankstub.Options{})
	for name, header := range map[string]string{
		"none":      "",
		"not a JWT": "Bearer abc",
		// {"alg":"none","kid":"a"} . {} . x
		"not RS256": "Bearer eyJhbGciOiJub25lIiwia2lkIjoiYSJ9.e30.eA",
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			r := httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/aspsps", nil)
			r.Header.Set("Authorization", header)
			w := httptest.NewRecorder()
			stub.ServeHTTP(w, r)

			if w.Code != http.StatusUnauthorized {
				t.Fatalf("status %d", w.Code)
			}
		})
	}
}

func TestAddTransactionRejectsBadInput(t *testing.T) {
	t.Parallel()

	stub := bankstub.New(bankstub.Options{})
	if stub.AddTransaction(2, bankstub.Entry{Amount: "1.00"}) == nil {
		t.Error("unknown account passed")
	}
	if stub.AddTransaction(0, bankstub.Entry{Amount: "1,00"}) == nil {
		t.Error("bad amount passed")
	}
}
