// SPDX-License-Identifier: Elastic-2.0

package bank

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"net/http"
	"slices"
	"strconv"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/ostendorf-cloud/solobill/internal/audit"
	"github.com/ostendorf-cloud/solobill/internal/bookkeeping"
	"github.com/ostendorf-cloud/solobill/internal/business"
	"github.com/ostendorf-cloud/solobill/internal/db"
	"github.com/ostendorf-cloud/solobill/internal/db/sqlcgen"
	"github.com/ostendorf-cloud/solobill/internal/invoice"
	"github.com/ostendorf-cloud/solobill/internal/problem"
	"github.com/ostendorf-cloud/solobill/internal/vault"
)

// The marks of what of a transaction has no booking.
const (
	MarkNone     = "none"
	MarkTransfer = "transfer"
	MarkPrivate  = "private"
)

// The states of a transaction.
const (
	StateOpen    = "open"
	StateSettled = "settled"
)

// Service works on the bank transactions of the businesses.
type Service struct {
	Pool *pgxpool.Pool
	Now  func() time.Time
}

// Import is a file that was added to a money account.
type Import struct {
	ID, MoneyAccountID    uuid.UUID
	Source, Name, Account string
	Added, Known, Skipped int32
	ClosingCents          *int64
	ClosingDate           *time.Time
	ComputedCents         *int64
	DifferenceCents       *int64
	CreatedAt             time.Time
}

// Row is a stored transaction with what of it is settled.
type Row struct {
	ID, ImportID, MoneyAccountID uuid.UUID
	Source                       string
	Transaction
	// RestCents is the amount minus the matched bookings that are not reversed.
	RestCents   int64
	Mark, State string
}

// Detail is one transaction with its bookings and the suggestions for its rest.
type Detail struct {
	Row
	Bookings    []bookkeeping.Booking
	Suggestions []Suggestion
}

func (s *Service) tx(ctx context.Context, businessID, user uuid.UUID, need business.Role, fn func(q *sqlcgen.Queries) error) error {
	check := business.Allow(businessID, user, need)
	return db.InBusinessTx(ctx, s.Pool, businessID, func(q *sqlcgen.Queries) error {
		if err := check(ctx, q); err != nil {
			return err
		}
		return fn(q)
	})
}

// write is tx for a member, with the business locked, as every write of the bookkeeping does.
func (s *Service) write(ctx context.Context, businessID, user uuid.UUID, fn func(q *sqlcgen.Queries) error) error {
	return s.tx(ctx, businessID, user, business.Member, func(q *sqlcgen.Queries) error {
		if _, err := q.LockBusiness(ctx, businessID); err != nil {
			return fmt.Errorf("lock the business: %w", err)
		}
		return fn(q)
	})
}

// Allowed refuses a person who may not import, before anything of a file is read.
func (s *Service) Allowed(ctx context.Context, businessID, user uuid.UUID) error {
	return s.tx(ctx, businessID, user, business.Member, func(*sqlcgen.Queries) error { return nil })
}

// Import adds the transactions of a source to a money account. A transaction that is stored
// already is not added again.
func (s *Service) Import(ctx context.Context, businessID, user, accountID uuid.UUID, source Source) (Import, error) {
	if err := s.Allowed(ctx, businessID, user); err != nil {
		return Import{}, err
	}
	statement, err := source.Read(ctx)
	if err != nil {
		return Import{}, err
	}
	var out Import
	err = s.write(ctx, businessID, user, func(q *sqlcgen.Queries) error {
		id, err := add(ctx, q, businessID, user, accountID, statement)
		if err != nil {
			return err
		}
		found, err := imports(ctx, q, sqlcgen.ListBankImportsParams{BusinessID: businessID, Before: uuid.Max, OnlyID: &id, MaxRows: 1})
		if err != nil {
			return err
		}
		if len(found) != 1 {
			return fmt.Errorf("the import %s is not there", id)
		}
		out = found[0]
		return nil
	})
	return out, err
}

// accepts refuses a money account that takes no statement of this account of the bank.
func accepts(ctx context.Context, q *sqlcgen.Queries, businessID, accountID uuid.UUID, bankAccount string) error {
	account, err := q.GetMoneyAccount(ctx, sqlcgen.GetMoneyAccountParams{BusinessID: businessID, ID: accountID})
	switch {
	case db.IsNoRows(err):
		return problem.NotFoundError()
	case err != nil:
		return fmt.Errorf("read the money account: %w", err)
	case account.ArchivedAt != nil:
		return problem.New(http.StatusConflict, problem.Archived, "The money account is archived")
	case account.Type == "cash":
		return problem.Invalid("money_account_id", "a cash account has no file of a bank")
	}
	if bankAccount == "" {
		return nil
	}
	other, err := q.HasOtherBankAccount(ctx, sqlcgen.HasOtherBankAccountParams{
		BusinessID: businessID, MoneyAccountID: accountID, AccountIdentifier: bankAccount,
	})
	if err != nil {
		return fmt.Errorf("compare the account of the bank: %w", err)
	}
	if other {
		return otherAccount()
	}
	return nil
}

// add stores the statement of a file.
func add(ctx context.Context, q *sqlcgen.Queries, businessID, user, accountID uuid.UUID, st Statement) (uuid.UUID, error) {
	if err := accepts(ctx, q, businessID, accountID, st.AccountIdentifier); err != nil {
		return uuid.Nil, err
	}
	sum := sha256.Sum256(st.Content)
	known, err := q.HasBankImport(ctx, sqlcgen.HasBankImportParams{BusinessID: businessID, MoneyAccountID: accountID, ContentSha256: sum[:]})
	if err != nil {
		return uuid.Nil, fmt.Errorf("look for the file: %w", err)
	}
	if known {
		return uuid.Nil, problem.New(http.StatusConflict, problem.AlreadyImported, "The file is imported already")
	}
	added, keys, err := unknown(ctx, q, businessID, accountID, st)
	if err != nil {
		return uuid.Nil, err
	}
	return record(ctx, q, businessID, user, accountID, st, added, keys)
}

// record stores an import with its new transactions.
func record(ctx context.Context, q *sqlcgen.Queries, businessID, user, accountID uuid.UUID, st Statement, added []Transaction, keys [][]byte) (uuid.UUID, error) {
	id, err := uuid.NewV7()
	if err != nil {
		return uuid.Nil, fmt.Errorf("make an id: %w", err)
	}
	sum := sha256.Sum256(st.Content)
	p := sqlcgen.InsertBankImportParams{
		ID: id, BusinessID: businessID, MoneyAccountID: accountID, Source: st.Source,
		OriginalName: vault.CleanName(st.Name), Content: st.Content, ContentSha256: sum[:],
		AccountIdentifier: st.AccountIdentifier, CreatedBy: user, FirstBookingDate: firstDay(st),
		AddedCount:   int32(len(added)),                        //nolint:gosec // At most MaxTransactions.
		KnownCount:   int32(len(st.Transactions) - len(added)), //nolint:gosec // At most MaxTransactions.
		SkippedCount: int32(st.Skipped),                        //nolint:gosec // At most MaxTransactions.
	}
	if st.Opening != nil {
		p.OpeningBalanceCents = &st.Opening.Cents
	}
	if st.Closing != nil {
		p.ClosingBalanceCents, p.ClosingDate = &st.Closing.Cents, &st.Closing.Date
	}
	if err := q.InsertBankImport(ctx, p); err != nil {
		return uuid.Nil, fmt.Errorf("store the file: %w", err)
	}
	if err := insert(ctx, q, businessID, accountID, id, st.Source, added, keys); err != nil {
		return uuid.Nil, err
	}
	changes := map[string]any{"added_count": p.AddedCount, "known_count": p.KnownCount, "skipped_count": p.SkippedCount}
	if st.Source == SourceEnableBanking {
		changes["source"] = st.Source
	}
	err = audit.Record(ctx, q, audit.Event{
		Business: businessID, Actor: user, Action: "bank_import.added", Entity: "bank_import", EntityID: id, Changes: changes,
	})
	return id, err
}

// firstDay is the first day of a statement, from which its opening balance is added to: the day of
// the earliest transaction, or of the opening balance when that is earlier.
func firstDay(st Statement) *time.Time {
	var out *time.Time
	if st.Opening != nil {
		out = &st.Opening.Date
	}
	for _, t := range st.Transactions {
		if out == nil || t.BookingDate.Before(*out) {
			out = &t.BookingDate
		}
	}
	return out
}

// sourceKeys gives each row what makes it the same as a row of another file of the source: the
// reference of the bank with day and amount, or every field that says which payment it is. A
// counter keeps equal rows of one file apart, so two equal payments both stay.
func sourceKeys(rows []Transaction) ([][]byte, error) {
	seen := map[string]int{}
	out := make([][]byte, len(rows))
	for i, t := range rows {
		parts := append([]string{"row"}, t.identity...)
		if t.BankReference != "" {
			parts = []string{"reference", t.BankReference, t.BookingDate.Format(time.DateOnly), strconv.FormatInt(t.AmountCents, 10)}
		}
		base, err := json.Marshal(parts)
		if err != nil {
			return nil, fmt.Errorf("encode a row: %w", err)
		}
		seen[string(base)]++
		whole, err := json.Marshal(append(parts, strconv.Itoa(seen[string(base)])))
		if err != nil {
			return nil, fmt.Errorf("encode a row: %w", err)
		}
		sum := sha256.Sum256(whole)
		out[i] = sum[:]
	}
	return out, nil
}

type dayAmount struct {
	day   string
	cents int64
}

// unknown returns the rows of a statement that are not stored for the account yet, with their
// keys. A row is known by its key within its source, and by day and amount between sources, which
// share no reference and write their texts differently.
func unknown(ctx context.Context, q *sqlcgen.Queries, businessID, accountID uuid.UUID, st Statement) ([]Transaction, [][]byte, error) {
	keys, err := sourceKeys(st.Transactions)
	if err != nil {
		return nil, nil, err
	}
	stored, err := q.ListStoredSourceKeys(ctx, sqlcgen.ListStoredSourceKeysParams{
		BusinessID: businessID, MoneyAccountID: accountID, Source: st.Source, SourceKeys: keys,
	})
	if err != nil {
		return nil, nil, fmt.Errorf("look for the rows: %w", err)
	}
	have := map[string]bool{}
	for _, k := range stored {
		have[string(k)] = true
	}
	others := map[dayAmount]int64{}
	if len(st.Transactions) > 0 {
		byDay := func(a, b Transaction) int { return a.BookingDate.Compare(b.BookingDate) }
		rows, err := q.CountOtherSourceTransactions(ctx, sqlcgen.CountOtherSourceTransactionsParams{
			BusinessID: businessID, MoneyAccountID: accountID, Source: st.Source,
			FirstDay: slices.MinFunc(st.Transactions, byDay).BookingDate, LastDay: slices.MaxFunc(st.Transactions, byDay).BookingDate,
		})
		if err != nil {
			return nil, nil, fmt.Errorf("count the transactions of other sources: %w", err)
		}
		for _, r := range rows {
			others[dayAmount{r.BookingDate.Format(time.DateOnly), r.AmountCents}] = r.Transactions
		}
	}
	added, addedKeys := []Transaction{}, [][]byte{}
	for i, t := range st.Transactions {
		if have[string(keys[i])] {
			continue
		}
		if at := (dayAmount{t.BookingDate.Format(time.DateOnly), t.AmountCents}); others[at] > 0 {
			others[at]--
			continue
		}
		added, addedKeys = append(added, t), append(addedKeys, keys[i])
	}
	return added, addedKeys, nil
}

// insert stores the rows, the oldest day first, so that their ids follow the days.
func insert(ctx context.Context, q *sqlcgen.Queries, businessID, accountID, importID uuid.UUID, source string, rows []Transaction, keys [][]byte) error {
	if len(rows) == 0 {
		return nil
	}
	order := make([]int, len(rows))
	for i := range order {
		order[i] = i
	}
	slices.SortStableFunc(order, func(a, b int) int { return rows[a].BookingDate.Compare(rows[b].BookingDate) })
	params := make([]sqlcgen.InsertBankTransactionsParams, len(rows))
	for i, at := range order {
		t := rows[at]
		id, err := uuid.NewV7()
		if err != nil {
			return fmt.Errorf("make an id: %w", err)
		}
		params[i] = sqlcgen.InsertBankTransactionsParams{
			ID: id, BusinessID: businessID, ImportID: importID, MoneyAccountID: accountID, Source: source, SourceKey: keys[at],
			BookingDate: t.BookingDate, ValueDate: t.ValueDate, AmountCents: t.AmountCents,
			CounterpartyName: cut(t.CounterpartyName), CounterpartyIdentifier: cut(t.CounterpartyIdentifier),
			Purpose: cut(t.Purpose), BankReference: cut(t.BankReference), BankCode: cut(t.BankCode),
		}
	}
	var failed error
	q.InsertBankTransactions(ctx, params).Exec(func(_ int, err error) {
		if err != nil && failed == nil {
			failed = err
		}
	})
	if failed != nil {
		return fmt.Errorf("store the transactions: %w", failed)
	}
	return nil
}

func imports(ctx context.Context, q *sqlcgen.Queries, p sqlcgen.ListBankImportsParams) ([]Import, error) {
	rows, err := q.ListBankImports(ctx, p)
	if err != nil {
		return nil, fmt.Errorf("list the imports: %w", err)
	}
	out := make([]Import, len(rows))
	for i, r := range rows {
		out[i] = Import{
			ID: r.ID, MoneyAccountID: r.MoneyAccountID, Source: r.Source, Name: r.OriginalName, Account: r.AccountIdentifier,
			Added: r.AddedCount, Known: r.KnownCount, Skipped: r.SkippedCount, ClosingCents: r.ClosingBalanceCents,
			ClosingDate: r.ClosingDate, CreatedAt: r.CreatedAt,
		}
		// Without an opening balance of any file of the account there is nothing to start from.
		if r.ClosingBalanceCents != nil && r.OpeningBalanceCents != nil {
			computed := *r.OpeningBalanceCents + r.MovedCents
			difference := *r.ClosingBalanceCents - computed
			out[i].ComputedCents, out[i].DifferenceCents = &computed, &difference
		}
	}
	return out, nil
}

// Imports returns up to limit imports older than before, the newest first.
func (s *Service) Imports(ctx context.Context, businessID, user, before uuid.UUID, limit int32) ([]Import, error) {
	var out []Import
	err := s.tx(ctx, businessID, user, business.ReadOnly, func(q *sqlcgen.Queries) error {
		var err error
		out, err = imports(ctx, q, sqlcgen.ListBankImportsParams{BusinessID: businessID, Before: before, MaxRows: limit})
		return err
	})
	return out, err
}

func row(r sqlcgen.GetBankTransactionRow) Row {
	out := Row{
		ID: r.ID, ImportID: r.ImportID, MoneyAccountID: r.MoneyAccountID, Source: r.Source,
		Transaction: Transaction{
			BookingDate: r.BookingDate, ValueDate: r.ValueDate, AmountCents: r.AmountCents, CounterpartyName: r.CounterpartyName,
			CounterpartyIdentifier: r.CounterpartyIdentifier, Purpose: r.Purpose, BankReference: r.BankReference, BankCode: r.BankCode,
		},
		RestCents: r.AmountCents - r.MatchedCents, Mark: r.Mark, State: StateOpen,
	}
	if out.RestCents == 0 || out.Mark != MarkNone {
		out.State = StateSettled
	}
	return out
}

func get(ctx context.Context, q *sqlcgen.Queries, businessID, id uuid.UUID) (Row, error) {
	r, err := q.GetBankTransaction(ctx, sqlcgen.GetBankTransactionParams{BusinessID: businessID, ID: id})
	if db.IsNoRows(err) {
		return Row{}, problem.NotFoundError()
	}
	if err != nil {
		return Row{}, fmt.Errorf("read the bank transaction: %w", err)
	}
	return row(r), nil
}

// Get returns one transaction.
func (s *Service) Get(ctx context.Context, businessID, user, id uuid.UUID) (Row, error) {
	var out Row
	err := s.tx(ctx, businessID, user, business.ReadOnly, func(q *sqlcgen.Queries) error {
		var err error
		out, err = get(ctx, q, businessID, id)
		return err
	})
	return out, err
}

// Transactions returns up to limit transactions older than before, the newest first. An empty
// state is every state.
func (s *Service) Transactions(ctx context.Context, businessID, user uuid.UUID, state string, before uuid.UUID, limit int32) ([]Row, error) {
	if state != "" && state != StateOpen && state != StateSettled {
		return nil, problem.Invalid("state", "open or settled")
	}
	var out []Row
	err := s.tx(ctx, businessID, user, business.ReadOnly, func(q *sqlcgen.Queries) error {
		rows, err := q.ListBankTransactions(ctx, sqlcgen.ListBankTransactionsParams{BusinessID: businessID, State: state, Before: before, MaxRows: limit})
		if err != nil {
			return fmt.Errorf("list the bank transactions: %w", err)
		}
		out = make([]Row, len(rows))
		for i, r := range rows {
			out[i] = row(sqlcgen.GetBankTransactionRow(r))
		}
		return nil
	})
	return out, err
}

// Transaction returns one transaction with its bookings and suggestions.
func (s *Service) Transaction(ctx context.Context, businessID, user, id uuid.UUID) (Detail, error) {
	var out Detail
	var open []invoice.OpenInvoice
	var bookings []bookkeeping.Booking
	err := s.tx(ctx, businessID, user, business.ReadOnly, func(q *sqlcgen.Queries) error {
		var err error
		if out.Row, err = get(ctx, q, businessID, id); err != nil {
			return err
		}
		if out.Bookings, err = bookkeeping.OfTransaction(ctx, q, businessID, id); err != nil {
			return err
		}
		if out.State != StateOpen {
			return nil
		}
		if concernsInvoices(out.Row) {
			if open, err = invoice.Open(ctx, q, businessID, invoice.Today(s.Now())); err != nil {
				return err
			}
		}
		found, err := bookkeeping.Unmatched(ctx, q, businessID, []uuid.UUID{id}, maxDays)
		if err != nil {
			return err
		}
		bookings = found[id]
		return bookkeeping.WithLines(ctx, q, businessID, bookings)
	})
	if err != nil {
		return Detail{}, err
	}
	out.Suggestions = []Suggestion{}
	if out.State == StateOpen {
		for _, r := range prepare(open).rank(out.Row, bookings, maxSuggestions) {
			out.Suggestions = append(out.Suggestions, r.Suggestion)
		}
	}
	return out, nil
}

// Mark says what the part of a transaction without a booking is. It creates no booking.
func (s *Service) Mark(ctx context.Context, businessID, user, id uuid.UUID, mark string) (Row, error) {
	if mark != MarkNone && mark != MarkTransfer && mark != MarkPrivate {
		return Row{}, problem.Invalid("mark", "none, transfer or private")
	}
	var out Row
	err := s.write(ctx, businessID, user, func(q *sqlcgen.Queries) error {
		before, err := get(ctx, q, businessID, id)
		if err != nil {
			return err
		}
		if mark != MarkNone && before.RestCents == 0 {
			return problem.New(http.StatusConflict, problem.Conflict, "The bookings cover the transaction, so nothing is left to mark")
		}
		if mark == before.Mark {
			out = before
			return nil
		}
		newest, err := q.NewestBankMark(ctx, sqlcgen.NewestBankMarkParams{BusinessID: businessID, TransactionID: id})
		if err != nil && !db.IsNoRows(err) {
			return fmt.Errorf("read the mark: %w", err)
		}
		markID, err := uuid.NewV7()
		if err != nil {
			return fmt.Errorf("make an id: %w", err)
		}
		err = q.InsertBankMark(ctx, sqlcgen.InsertBankMarkParams{
			ID: markID, BusinessID: businessID, TransactionID: id, Revision: newest.Revision + 1, Mark: mark, CreatedBy: user,
		})
		if err != nil {
			return fmt.Errorf("store the mark: %w", err)
		}
		err = audit.Record(ctx, q, audit.Event{
			Business: businessID, Actor: user, Action: "bank_transaction.marked", Entity: "bank_transaction", EntityID: id,
			Changes: map[string]any{"mark": mark},
		})
		if err != nil {
			return err
		}
		out, err = get(ctx, q, businessID, id)
		return err
	})
	return out, err
}
