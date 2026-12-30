// SPDX-License-Identifier: Elastic-2.0

package dataimport

import (
	"bytes"
	"cmp"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"net/http"
	"slices"
	"strconv"
	"time"

	"github.com/google/uuid"

	"github.com/ostendorf-cloud/solobill/internal/audit"
	"github.com/ostendorf-cloud/solobill/internal/db"
	"github.com/ostendorf-cloud/solobill/internal/db/sqlcgen"
	"github.com/ostendorf-cloud/solobill/internal/numbering"
	"github.com/ostendorf-cloud/solobill/internal/problem"
)

// firstYear is the first year of the books: a booking counts in it or later.
const firstYear = 2024

// target is what a reference stands for.
type target struct {
	id uuid.UUID
	// broken is set for a row with an error, which a row that needs it depends on.
	broken bool
	// invoice is set for an original invoice.
	invoice *originalInvoice
}

type originalInvoice struct {
	display   string
	number    int64
	year      int32
	issueDate time.Time
	// original is false for a correction and a cancellation.
	original bool
}

// kinds of data_import_rows, by table.
var kinds = map[string]string{
	Customers: "customer", Quotes: "quote", Invoices: "invoice", Payments: "payment", OtherIncome: "other_income", Expenses: "expense",
	Assets: "asset", Disposals: "disposal",
}

// run applies a batch in one transaction. It is one function for the check and the import: the
// check rolls the transaction back.
type run struct {
	ctx              context.Context
	q                *sqlcgen.Queries
	s                *Service
	businessID, user uuid.UUID
	// commit is set for the import. A check stores no PDF, which nothing else needs.
	commit   bool
	importID uuid.UUID
	archive  *archive
	batch    *batch
	report   *Report
	// receipts are the files of the new expenses by their hash.
	receipts map[[sha256.Size]byte]*storedReceipt
	// originals are the bytes of the originals of the new invoices so far.
	originals int64

	now, today time.Time
	business   sqlcgen.Business
	format     numbering.Template
	closed     map[int]bool
	// known are the rows that earlier imports brought in, by kind and reference.
	known map[string]map[string]sqlcgen.ListKnownImportRowsRow
	// targets are the references of this run, by kind.
	targets      map[string]map[string]*target
	added, again int
	tables       map[string]*TableReport
	// sequences are the highest imported sequence of each year of the counter.
	sequences map[int32]int64
}

func (r *run) apply() error {
	if err := r.load(); err != nil {
		return err
	}
	for _, step := range []func() error{
		r.customers, r.invoices, r.counters, r.payments, r.incomes, r.expenses, r.assets, r.disposals,
	} {
		if err := step(); err != nil {
			return err
		}
	}
	return nil
}

func (r *run) load() error {
	var err error
	if r.business, err = r.q.GetBusiness(r.ctx, r.businessID); err != nil {
		return fmt.Errorf("read the business: %w", err)
	}
	if r.format, err = numbering.Parse(r.business.InvoiceNumberFormat); err != nil {
		return fmt.Errorf("read the number format: %w", err)
	}
	years, err := r.q.ListClosedYears(r.ctx, r.businessID)
	if err != nil {
		return fmt.Errorf("list the closed years: %w", err)
	}
	r.closed = map[int]bool{}
	for _, y := range years {
		r.closed[int(y)] = true
	}
	r.targets, r.known = map[string]map[string]*target{}, map[string]map[string]sqlcgen.ListKnownImportRowsRow{}
	r.tables, r.sequences = map[string]*TableReport{}, map[int32]int64{}
	for _, t := range Tables {
		r.tables[t.Name] = &TableReport{Table: t.Name, Rows: len(r.batch.rows[t.Name]), SumCents: r.batch.sums[t.Name]}
		r.targets[t.Name] = map[string]*target{}
	}
	return r.loadKnown()
}

// loadKnown reads what earlier imports brought in under the references of the batch, its own and
// those it refers to.
func (r *run) loadKnown() error {
	refs := map[string]map[string]bool{}
	want := func(table, ref string) {
		if refs[table] == nil {
			refs[table] = map[string]bool{}
		}
		if ref != "" {
			refs[table][ref] = true
		}
	}
	b := r.batch
	for _, i := range b.customers {
		want(Customers, i.ref)
	}
	for _, i := range b.quotes {
		want(Quotes, i.ref)
		want(Customers, i.data.Customer)
	}
	for _, i := range b.invoices {
		want(Invoices, i.ref)
		want(Invoices, i.data.Corrects)
		want(Customers, i.data.Customer)
	}
	for _, i := range b.payments {
		want(Payments, i.ref)
		want(Invoices, i.data.Invoice)
	}
	for _, i := range b.incomes {
		want(OtherIncome, i.ref)
	}
	for _, i := range b.expenses {
		want(Expenses, i.ref)
	}
	for _, i := range b.assets {
		want(Assets, i.ref)
		want(Expenses, i.data.Expense)
	}
	for _, i := range b.disposals {
		want(Disposals, i.ref)
		want(Assets, i.ref)
	}
	for table, set := range refs {
		r.known[table] = map[string]sqlcgen.ListKnownImportRowsRow{}
		for part := range slices.Chunk(slices.Sorted(maps.Keys(set)), MaxTableRows) {
			rows, err := r.q.ListKnownImportRows(r.ctx, sqlcgen.ListKnownImportRowsParams{BusinessID: r.businessID, Kind: kinds[table], Refs: part})
			if err != nil {
				return fmt.Errorf("read what was imported: %w", err)
			}
			for _, row := range rows {
				r.known[table][row.Reference] = row
			}
		}
	}
	return nil
}

func (r *run) fail(rec *record, column, code, detail string) {
	cells{rec, r.report}.fail(column, code, detail)
}

func (r *run) warn(rec *record, column, code, detail string) {
	r.report.add(Problem{Severity: SeverityWarning, Table: rec.table, Row: rec.line, Column: column, Code: code, Detail: detail})
}

// refuse reports what a rule of the service refused. The rules check before they write, so the
// transaction goes on. Any other error ends the run.
func (r *run) refuse(rec *record, code string, err error) error {
	var refused *problem.Error
	if !errors.As(err, &refused) || refused.Status >= http.StatusInternalServerError {
		return err
	}
	column := ""
	if len(refused.Fields) > 0 {
		if c := refused.Fields[0].Field; slices.ContainsFunc(Tables, func(t Table) bool { return t.Name == rec.table && slices.Contains(t.Columns, c) }) {
			column = c
		}
	}
	if refused.Code == problem.VatRegimeMissing {
		code = VATPeriodMissing
	}
	r.fail(rec, column, code, cmp.Or(refused.Detail, refused.Title))
	return nil
}

// resolve returns what a reference of a table stands for, and reports on rec why it stands for
// nothing.
func (r *run) resolve(rec *record, column, table, ref string) (*target, bool) {
	t := r.targets[table][ref]
	if table == Customers && r.archive.selectedCustomers[ref] {
		if _, known := r.known[table][ref]; known || t != nil {
			r.fail(rec, column, ReferenceDuplicate, ref)
			return nil, false
		}
	}
	if t == nil {
		if known, ok := r.known[table][ref]; ok {
			return &target{id: known.EntityID}, true
		}
		if table == Customers {
			if id, err := uuid.Parse(ref); err == nil {
				return &target{id: id}, true
			}
		}
	}
	switch {
	case t != nil && !t.broken:
		return t, true
	case t != nil || r.batch.unread[table]:
		r.fail(rec, column, DependsOnError, ref)
	default:
		r.fail(rec, column, ReferenceUnknown, ref)
	}
	return nil, false
}

// each applies the items of a table: it skips the known ones and records the new ones. apply
// returns the target of a new item, or nil when it reported why there is none.
func each[T any](r *run, table string, items []*item[T], apply func(i *item[T]) (*target, error)) error {
	for _, i := range items {
		broken := func() {
			if i.ref != "" {
				r.targets[table][i.ref] = &target{broken: true}
			}
		}
		if i.broken() {
			broken()
			continue
		}
		content, err := json.Marshal(i.data)
		if err != nil {
			return fmt.Errorf("encode a row: %w", err)
		}
		var sum []byte
		if i.file != nil {
			sum = i.file.sum[:]
		}
		if known, ok := r.known[table][i.ref]; ok {
			if known.Content != string(content) || !bytes.Equal(known.FileSha256, sum) {
				r.fail(i.first(), "", ContentChanged, "")
				broken()
				continue
			}
			r.tables[table].Known += len(i.rows)
			r.again++
			continue
		}
		t, err := apply(i)
		if err != nil {
			return fmt.Errorf("row %d of %s: %w", i.first().line, table, err)
		}
		if t == nil || i.broken() {
			broken()
			continue
		}
		r.targets[table][i.ref] = t
		id, err := uuid.NewV7()
		if err != nil {
			return fmt.Errorf("make an id: %w", err)
		}
		err = r.q.InsertDataImportRow(r.ctx, sqlcgen.InsertDataImportRowParams{
			ID: id, BusinessID: r.businessID, DataImportID: r.importID, Kind: kinds[table], Reference: i.ref,
			Content: string(content), FileSha256: sum, EntityID: t.id,
		})
		if err != nil {
			return fmt.Errorf("record the row: %w", err)
		}
		r.tables[table].New += len(i.rows)
		r.added++
	}
	return nil
}

func day(s string) time.Time {
	// Parsed and normalized already.
	t, _ := time.Parse(time.DateOnly, s)
	return t
}

func optionalDay(s string) *time.Time {
	if s == "" {
		return nil
	}
	t := day(s)
	return &t
}

// account finds the money account of a booking by its name.
func (r *run) account(rec *record, name string) (uuid.UUID, bool, error) {
	id, err := r.q.FindMoneyAccountByName(r.ctx, sqlcgen.FindMoneyAccountByNameParams{BusinessID: r.businessID, Name: name})
	if db.IsNoRows(err) {
		r.fail(rec, "account", AccountUnknown, name)
		return uuid.Nil, false, nil
	}
	if err != nil {
		return uuid.Nil, false, fmt.Errorf("find the money account: %w", err)
	}
	return id, true, nil
}

// countsIn checks the year a booking counts in, before it is written: a trigger of the database
// refuses a closed year, and a failed statement would end the transaction.
func (r *run) countsIn(rec *record, paid time.Time, taxYear int) bool {
	year := paid.Year()
	if taxYear != 0 {
		neighbor, inWindow := neighborYear(paid)
		if !inWindow || (taxYear != year && taxYear != neighbor) {
			r.fail(rec, "tax_year", ValueInvalid, "only for 22 December to 10 January, with one of the two years")
			return false
		}
		year = taxYear
	}
	if year < firstYear {
		r.fail(rec, "date", YearTooEarly, strconv.Itoa(year))
		return false
	}
	for _, y := range []int{paid.Year(), year} {
		if r.closed[y] {
			r.fail(rec, "date", YearClosed, strconv.Itoa(y))
			return false
		}
	}
	return true
}

// openFrom checks that no year from the given one on is closed, which a write of the register of
// assets needs.
func (r *run) openFrom(rec *record, column string, year int) bool {
	for _, y := range slices.Sorted(maps.Keys(r.closed)) {
		if y >= year {
			r.fail(rec, column, YearClosed, strconv.Itoa(y))
			return false
		}
	}
	return true
}

func (r *run) assign(rec *record, booking uuid.UUID, taxYear int) (bool, error) {
	if taxYear == 0 {
		return true, nil
	}
	if _, err := r.s.Years.AssignIn(r.ctx, r.q, r.businessID, r.user, booking, taxYear); err != nil {
		return false, r.refuse(rec, RuleRefused, err)
	}
	return true, nil
}

func (r *run) record(action, entity string, id uuid.UUID, changes map[string]any) error {
	return audit.Record(r.ctx, r.q, audit.Event{Business: r.businessID, Actor: r.user, Action: action, Entity: entity, EntityID: id, Changes: changes})
}

func hexOf(sum [sha256.Size]byte) string { return hex.EncodeToString(sum[:]) }
