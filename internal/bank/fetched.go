// SPDX-License-Identifier: Elastic-2.0

package bank

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/ostendorf-cloud/solobill/internal/bank/enablebanking"
	"github.com/ostendorf-cloud/solobill/internal/db/sqlcgen"
)

const (
	// maxFetched is the most entries of one account that one read takes.
	maxFetched = 50000
	// partSize is from how many entries a read is split into several statements.
	partSize = 5000
)

// ErrFetched says that what the bank sent cannot be stored. It holds nothing of an entry.
var ErrFetched = errors.New("the data of the bank cannot be stored")

// Fetch is what the bank connection read of one account.
type Fetch struct {
	IBAN, BankName string
	// From is the start day that was asked, YYYY-MM-DD, or empty for the longest history.
	From string
	// At is when the bank was read.
	At      time.Time
	Entries []enablebanking.Transaction
}

// fetchedContent is what an import of the connection keeps. The time and the part make the content
// of every import its own.
type fetchedContent struct {
	FetchedAt time.Time         `json:"fetched_at"`
	IBAN      string            `json:"iban"`
	From      string            `json:"from"`
	Part      int               `json:"part"`
	Entries   []json.RawMessage `json:"entries"`
}

// Statements turns the booked entries of a read into statements. A read of many entries becomes
// several, split between two days only, so that the counter of equal rows stays right.
func (f Fetch) Statements() ([]Statement, error) {
	if len(f.Entries) > maxFetched {
		return nil, fmt.Errorf("more than %d entries: %w", maxFetched, ErrFetched)
	}
	entries := slices.Clone(f.Entries)
	slices.SortStableFunc(entries, func(a, b enablebanking.Transaction) int { return strings.Compare(a.BookingDate, b.BookingDate) })
	var out []Statement
	for start := 0; start < len(entries); {
		end := min(start+partSize, len(entries))
		for end < len(entries) && entries[end].BookingDate == entries[end-1].BookingDate {
			end++
		}
		if end-start > MaxTransactions {
			return nil, fmt.Errorf("more than %d entries on one day: %w", MaxTransactions, ErrFetched)
		}
		st, err := f.statement(len(out)+1, entries[start:end])
		if err != nil {
			return nil, err
		}
		out = append(out, st)
		start = end
	}
	return out, nil
}

func (f Fetch) statement(part int, entries []enablebanking.Transaction) (Statement, error) {
	st := Statement{
		Source: SourceEnableBanking, AccountIdentifier: identifier(f.IBAN),
		// A name with a slash would be taken for a path.
		Name: strings.NewReplacer("/", " ", `\`, " ").Replace(f.BankName),
	}
	content := fetchedContent{FetchedAt: f.At.UTC(), IBAN: f.IBAN, From: f.From, Part: part}
	for _, e := range entries {
		content.Entries = append(content.Entries, e.Raw)
		if e.Currency != "EUR" {
			return Statement{}, fmt.Errorf("an entry in another currency: %w", ErrFetched)
		}
		amount, negative := strings.CutPrefix(e.Amount, "-")
		cents, ok := centsOf(amount)
		if !ok {
			return Statement{}, fmt.Errorf("an amount is no amount in euro: %w", ErrFetched)
		}
		if cents == 0 {
			st.Skipped++
			continue
		}
		if negative {
			cents = -cents
		}
		booking, err := time.Parse(time.DateOnly, e.BookingDate)
		if err != nil {
			return Statement{}, fmt.Errorf("a day is no day: %w", ErrFetched)
		}
		var value *time.Time
		if day, err := time.Parse(time.DateOnly, e.ValueDate); err == nil {
			value = &day
		}
		counterparty, purpose := clean(e.CounterpartyName), clean(e.Purpose)
		st.Transactions = append(st.Transactions, Transaction{
			BookingDate: booking, ValueDate: value, AmountCents: cents, CounterpartyName: counterparty,
			CounterpartyIdentifier: identifier(clean(e.CounterpartyIBAN)), Purpose: purpose,
			BankReference: clean(e.Reference), BankCode: clean(e.BankCode),
			identity: []string{e.BookingDate, strconv.FormatInt(cents, 10), counterparty, purpose},
		})
	}
	var encoded bytes.Buffer
	encoder := json.NewEncoder(&encoded)
	encoder.SetEscapeHTML(false)
	if err := encoder.Encode(content); err != nil {
		return Statement{}, fmt.Errorf("encode the entries: %w", ErrFetched)
	}
	st.Content = encoded.Bytes()
	return st, nil
}

// clean removes the zero byte, which PostgreSQL does not store in text.
func clean(s string) string { return strings.ReplaceAll(s, "\x00", "") }

// AddFetched stores the statements of one account within the transaction of the caller, in the name
// of the person who gave the consent. A statement that adds nothing stores no import, because an
// import is never deleted. It returns how many transactions were added.
func AddFetched(ctx context.Context, q *sqlcgen.Queries, businessID, by, accountID uuid.UUID, statements []Statement) (int, error) {
	total := 0
	for _, st := range statements {
		if err := accepts(ctx, q, businessID, accountID, st.AccountIdentifier); err != nil {
			return 0, err
		}
		added, keys, err := unknown(ctx, q, businessID, accountID, st)
		if err != nil {
			return 0, err
		}
		if len(added) == 0 {
			continue
		}
		if _, err := record(ctx, q, businessID, by, accountID, st, added, keys); err != nil {
			return 0, err
		}
		total += len(added)
	}
	return total, nil
}
