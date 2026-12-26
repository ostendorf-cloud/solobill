// SPDX-License-Identifier: Elastic-2.0

// Package bank holds the transactions of the bank: where they come from, how one is recognized
// again, what of it is settled and which bookings it may stand for. A transaction is stored as
// received and never changed.
package bank

import (
	"bytes"
	"context"
	"fmt"
	"net/http"
	"strings"
	"time"

	"github.com/ostendorf-cloud/solobill/internal/problem"
)

// The sources of transactions.
const (
	SourceN26     = "n26_csv"
	SourceCAMT053 = "camt053"
	// SourceEnableBanking is what the bank connection fetched.
	SourceEnableBanking = "enable_banking"
)

// The limits of a file.
const (
	MaxFileSize     = 5 << 20
	MaxTransactions = 10000
	// maxText is what a row keeps of a text. The stored file has the whole one.
	maxText = 1000
)

// Source gives the transactions of one money account.
type Source interface {
	Read(ctx context.Context) (Statement, error)
}

// Statement is what a source gave, with its content as received.
type Statement struct {
	Source, AccountIdentifier string
	// Name is the name of the uploaded file.
	Name         string
	Content      []byte
	Transactions []Transaction
	// Skipped counts the entries that are no transaction: not booked, or of 0.00.
	Skipped          int
	Opening, Closing *Balance // nil when the source names none
}

// Balance is a balance of the account. The date of an opening balance is the first day whose
// transactions it does not hold, the date of a closing balance the last day whose it holds.
type Balance struct {
	Cents int64
	Date  time.Time
}

// Transaction is one line of the bank with its texts in full.
type Transaction struct {
	BookingDate            time.Time
	ValueDate              *time.Time
	AmountCents            int64
	CounterpartyName       string
	CounterpartyIdentifier string
	Purpose                string
	BankReference          string
	BankCode               string
	// identity is what makes a row without a bank reference the same as another one.
	identity []string
}

var byteOrderMark = []byte("\xef\xbb\xbf")

// parsing bounds how many files the process reads at once: a decoded file takes many times its
// size in memory.
var parsing = make(chan struct{}, 2)

type file struct {
	name    string
	content []byte
}

// File is the source of an uploaded file: content that starts with a "<" is CAMT.053, anything else
// the CSV of N26.
func File(name string, content []byte) Source { return file{name, content} }

// Read implements Source.
func (f file) Read(ctx context.Context) (Statement, error) {
	if len(f.content) > MaxFileSize {
		return Statement{}, TooLarge()
	}
	if len(f.content) == 0 || bytes.IndexByte(f.content, 0) >= 0 {
		return Statement{}, unreadable()
	}
	select {
	case parsing <- struct{}{}:
		defer func() { <-parsing }()
	case <-ctx.Done():
		return Statement{}, fmt.Errorf("wait to read the file: %w", ctx.Err())
	}
	parse := parseN26
	if bytes.HasPrefix(bytes.TrimLeft(bytes.TrimPrefix(f.content, byteOrderMark), " \t\r\n"), []byte("<")) {
		parse = parseCAMT
	}
	out, err := parse(f.content)
	if err != nil {
		return Statement{}, err
	}
	out.Name, out.Content = f.name, f.content
	return out, nil
}

// TooLarge is the answer for a file above a limit.
func TooLarge() error {
	return problem.New(http.StatusRequestEntityTooLarge, problem.TooLarge, "The request is too large")
}

func unreadable() error {
	return problem.New(http.StatusBadRequest, problem.BankFileUnreadable, "The file cannot be read")
}

func otherCurrency() error {
	return problem.New(http.StatusBadRequest, problem.BankFileCurrency, "Only files in euro can be read")
}

func otherAccount() error {
	return problem.New(http.StatusConflict, problem.BankFileAccount, "The file belongs to another account of the bank")
}

// identifier writes an IBAN without spaces and in capitals.
func identifier(s string) string { return strings.ToUpper(strings.Join(strings.Fields(s), "")) }

// cut shortens a text to what a row keeps.
func cut(s string) string {
	n := 0
	for i := range s {
		if n == maxText {
			return s[:i]
		}
		n++
	}
	return s
}
