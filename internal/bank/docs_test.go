// SPDX-License-Identifier: Elastic-2.0

package bank_test

import (
	"fmt"
	"io/fs"
	"os"
	"strings"
	"testing"

	"golang.org/x/text/language"
	"golang.org/x/text/message"

	"github.com/ostendorf-cloud/solobill/internal/bank"
)

func TestBankImportGuideLimits(t *testing.T) {
	t.Parallel()
	for _, guide := range []struct {
		prefix, unit string
		locale       language.Tag
	}{
		{"", "transactions", language.AmericanEnglish},
		{"de/", "Umsätze", language.German},
	} {
		path := guide.prefix + "02.guides/14.import-bank-transactions.md"
		page, err := fs.ReadFile(os.DirFS("../../docs"), path)
		if err != nil {
			t.Fatal(err)
		}
		count := message.NewPrinter(guide.locale).Sprintf("%d %s", bank.MaxTransactions, guide.unit)
		size := fmt.Sprintf("%g MiB", float64(bank.MaxFileSize)/(1<<20))
		for _, limit := range []string{size, count} {
			if !strings.Contains(string(page), " "+limit) {
				t.Errorf("%s: missing limit %q", path, limit)
			}
		}
	}
}
