// SPDX-License-Identifier: Elastic-2.0

package dataimport

import (
	"cmp"
	"fmt"
	"slices"
	"time"

	"github.com/google/uuid"

	"github.com/ostendorf-cloud/solobill/internal/asset"
	"github.com/ostendorf-cloud/solobill/internal/bookkeeping"
	"github.com/ostendorf-cloud/solobill/internal/category"
	"github.com/ostendorf-cloud/solobill/internal/customer"
	"github.com/ostendorf-cloud/solobill/internal/db"
	"github.com/ostendorf-cloud/solobill/internal/db/sqlcgen"
	"github.com/ostendorf-cloud/solobill/internal/depreciation"
	"github.com/ostendorf-cloud/solobill/internal/euer"
	"github.com/ostendorf-cloud/solobill/internal/receipt"
	"github.com/ostendorf-cloud/solobill/internal/vault"
)

// The tables that become rows through the rules of other packages.

func neighborYear(paid time.Time) (int, bool) { return euer.NeighborYear(paid) }

func (r *run) customers() error {
	return each(r, Customers, r.batch.customers, func(i *item[customerData]) (*target, error) {
		d := i.data
		// A customer who is there already is used and not created again.
		id, err := r.q.FindCustomerByAddress(r.ctx, sqlcgen.FindCustomerByAddressParams{
			BusinessID: r.businessID, Name: d.Name, Street: d.Street, PostalCode: d.PostalCode, City: d.City,
		})
		if err == nil {
			return &target{id: id}, nil
		}
		if !db.IsNoRows(err) {
			return nil, fmt.Errorf("find the customer: %w", err)
		}
		view, err := customer.CreateIn(r.ctx, r.q, r.businessID, r.user, customer.Fields{
			Name: d.Name, NameLine2: d.NameLine2, Street: d.Street, PostalCode: d.PostalCode, City: d.City,
			CountryCode: d.CountryCode, Email: d.Email, VATID: d.VATID, Language: d.Language,
		})
		if err != nil {
			return nil, r.refuse(i.first(), ValueInvalid, err)
		}
		return &target{id: view.ID}, nil
	})
}

type receiptKey struct {
	date   string
	amount int64
}

func (r *run) payments() error {
	// A second table in this ZIP may also count the same receipt. Its booking
	// has no stable ID until commit, so the owner must remove it or confirm both.
	incoming := map[receiptKey]string{}
	for _, income := range r.batch.incomes {
		if _, known := r.known[OtherIncome][income.ref]; !known && !income.broken() {
			incoming[receiptKey{income.data.Date, income.data.Gross}] = income.ref
		}
	}
	// Under the business lock payments can remove matching income but never create it.
	unmatched := map[receiptKey]bool{}
	ordered := slices.Clone(r.batch.payments)
	refund := func(i *item[paymentData]) int {
		if i.data.Amount < 0 {
			return 1
		}
		return 0
	}
	slices.SortStableFunc(ordered, func(a, b *item[paymentData]) int {
		return cmp.Or(cmp.Compare(a.data.Date, b.data.Date), cmp.Compare(refund(a), refund(b)))
	})
	batch := bookkeeping.PaymentBatch{Proposed: make(map[uuid.UUID][]time.Time)}
	for _, item := range ordered {
		d := item.data
		if item.broken() || d.TaxYear >= firstYear {
			continue
		}
		paid := day(d.Date)
		if paid.Year() >= firstYear {
			continue
		}
		id := r.known[Invoices][d.Invoice].EntityID
		if t := r.targets[Invoices][d.Invoice]; t != nil {
			id = t.id
		}
		batch.Proposed[id] = append(batch.Proposed[id], paid)
	}
	return each(r, Payments, ordered, func(i *item[paymentData]) (*target, error) {
		rec, d := i.first(), i.data
		invoice, ok := r.invoiceByNumber(rec, "invoice", d.Invoice)
		paid := day(d.Date)
		if paid.Year() < firstYear && d.TaxYear < firstYear {
			if d.Replace != "" {
				r.fail(rec, "replace_income", ValueInvalid, "historical payment")
				return nil, nil
			}
			if !ok {
				return nil, nil
			}
			if d.TaxYear != 0 {
				neighbor, valid := neighborYear(paid)
				if !valid || d.TaxYear != paid.Year() && d.TaxYear != neighbor {
					r.fail(rec, "tax_year", ValueInvalid, "invalid assignment for this date")
					return nil, nil
				}
			}
			id, err := batch.RecordHistoricalIn(r.ctx, r.q, r.businessID, invoice, paid, d.Amount)
			if err != nil {
				return nil, r.refuse(rec, RuleRefused, err)
			}
			return &target{id: id}, r.record("payment.imported", "historical_payment", id, map[string]any{"date": d.Date, "amount_cents": d.Amount})
		}
		account, found, err := r.account(rec, d.Account)
		if err != nil {
			return nil, err
		}
		if !ok || !found || !r.countsIn(rec, paid, d.TaxYear) {
			return nil, nil
		}
		if ref, exists := incoming[receiptKey{d.Date, d.Amount}]; exists && d.Replace != "distinct" {
			r.fail(rec, "replace_income", RuleRefused, "matching other_income row "+ref+" in this ZIP: remove it or confirm distinct")
			return nil, nil
		}
		if ok, err := r.checkIncome(i, unmatched); err != nil || !ok {
			return nil, err
		}
		bookingID, err := batch.RecordPaymentIn(r.ctx, r.s.Books, r.q, r.businessID, r.user, invoice, bookkeeping.Payment{
			Refund: d.Amount < 0, AmountCents: max(d.Amount, -d.Amount), PaymentDate: paid, MoneyAccountID: account, Note: d.Note,
		})
		if err != nil {
			return nil, r.refuse(rec, RuleRefused, err)
		}
		if ok, err = r.assign(rec, bookingID, d.TaxYear); !ok {
			return nil, err
		}
		return &target{id: bookingID}, nil
	})
}

func (r *run) checkIncome(i *item[paymentData], unmatched map[receiptKey]bool) (bool, error) {
	d := i.data
	key := receiptKey{d.Date, d.Amount}
	if (d.Amount < 0 || unmatched[key]) && d.Replace == "" {
		return true, nil
	}
	rows, err := r.q.MatchingIncome(r.ctx, sqlcgen.MatchingIncomeParams{BusinessID: r.businessID, PaymentDate: day(d.Date), GrossCents: d.Amount})
	if err != nil {
		return false, fmt.Errorf("read matching income: %w", err)
	}
	if len(rows) == 0 {
		unmatched[key] = true
	}
	if len(rows)+len(r.report.Matches) > MaxProblems {
		r.fail(i.first(), "replace_income", RuleRefused, "too many matches, split the import")
		return false, nil
	}
	var chosen uuid.UUID
	for _, m := range rows {
		eligible := !m.Reconciled && !r.closed[int(m.TaxYear)]
		r.report.Matches = append(r.report.Matches, IncomeMatch{Payment: i.ref, BookingID: m.ID.String(), Description: m.Description, Eligible: eligible})
		if eligible && d.Replace == m.ID.String() {
			chosen = m.ID
		}
	}
	if d.Replace == "distinct" || len(rows) == 0 && d.Replace == "" {
		return true, nil
	}
	if chosen == uuid.Nil {
		r.fail(i.first(), "replace_income", RuleRefused, "choose an eligible income booking or confirm distinct")
		return false, nil
	}
	if err = bookkeeping.ReverseIn(r.ctx, r.q, r.businessID, r.user, chosen); err != nil {
		return false, r.refuse(i.first(), RuleRefused, err)
	}
	return true, nil
}

func (r *run) incomes() error {
	return each(r, OtherIncome, r.batch.incomes, func(i *item[incomeData]) (*target, error) {
		rec, d := i.first(), i.data
		account, found, err := r.account(rec, d.Account)
		if err != nil {
			return nil, err
		}
		paid := day(d.Date)
		if !found || !r.countsIn(rec, paid, d.TaxYear) {
			return nil, nil
		}
		var receiptID *uuid.UUID
		if i.file != nil {
			file, ok, err := r.receipt(rec, i.file)
			if !ok {
				return nil, err
			}
			receiptID = &file
		}
		booked, err := r.s.Books.RecordIncomeIn(r.ctx, r.q, r.businessID, r.user, bookkeeping.Income{
			ReceiptID:   receiptID,
			Description: d.Description, Category: d.Category, VATRatePermyriad: d.VATRate, GrossCents: d.Gross,
			PaymentDate: paid, MoneyAccountID: account, ServiceFrom: optionalDay(d.ServiceFrom), ServiceTo: optionalDay(d.ServiceTo),
		})
		if err != nil {
			return nil, r.refuse(rec, RuleRefused, err)
		}
		ok, err := r.assign(rec, booked.ID, d.TaxYear)
		if !ok {
			return nil, err
		}
		return &target{id: booked.ID}, nil
	})
}

// storedReceipt is the file of the receipt of new expenses. Several expenses may name the same
// file, which is stored once.
type storedReceipt struct {
	file  vault.File
	entry *entry
	// inserted says that this run has written its row.
	inserted bool
}

// receipt returns the ID of the row of a receipt, which it writes at the first use.
func (r *run) receipt(rec *record, e *entry) (uuid.UUID, bool, error) {
	found := r.receipts[e.sum]
	if found == nil {
		if r.commit {
			return uuid.Nil, false, fmt.Errorf("the receipt of row %d was not uploaded", rec.line)
		}
		if e.size > receipt.MaxSize {
			r.fail(rec, "file", FileTooLarge, "at most 10 MiB")
			return uuid.Nil, false, nil
		}
		contentType, err := e.detect()
		if err != nil {
			return uuid.Nil, false, err
		}
		if contentType == "" {
			r.fail(rec, "file", FileType, "PDF, JPEG, PNG or XML")
			return uuid.Nil, false, nil
		}
		content, err := e.read(receipt.MaxSize)
		if err != nil {
			return uuid.Nil, false, err
		}
		file, err := r.s.Vault.Describe(r.businessID, vault.Upload{
			Purpose: vault.PurposeReceipt, Name: e.name, ContentType: contentType, Content: content,
		})
		if err != nil {
			return uuid.Nil, false, err
		}
		found = &storedReceipt{file: file, entry: e}
		r.receipts[e.sum] = found
	}
	if !found.inserted {
		f, err := vault.Insert(r.ctx, r.q, r.businessID, r.user, found.file)
		if err != nil {
			return uuid.Nil, false, err
		}
		found.inserted = true
		err = r.record("receipt.uploaded", "receipt", f.ID, map[string]any{
			"size_bytes": f.Size, "content_type": f.ContentType, "lock": f.Lock,
		})
		if err != nil {
			return uuid.Nil, false, err
		}
	}
	return found.file.ID, true, nil
}

func (r *run) expenses() error {
	return each(r, Expenses, r.batch.expenses, func(i *item[expenseData]) (*target, error) {
		rec, d := i.first(), i.data
		account, found, err := r.account(rec, d.Account)
		if err != nil {
			return nil, err
		}
		paid := day(d.Date)
		if !found || !r.countsIn(rec, paid, d.TaxYear) {
			return nil, nil
		}
		file, ok, err := r.receipt(rec, i.file)
		if !ok {
			return nil, err
		}
		lines := make([]bookkeeping.ExpenseLine, len(d.Lines))
		for n, l := range d.Lines {
			lines[n] = bookkeeping.ExpenseLine{Category: l.Category, VATRatePermyriad: l.VATRate, GrossCents: l.Gross, VATCents: l.VAT}
		}
		booked, err := r.s.Books.RecordExpenseIn(r.ctx, r.q, r.businessID, r.user, bookkeeping.Expense{
			Description: d.Description, PaymentDate: paid, MoneyAccountID: account, ReceiptID: file,
			ServiceFrom: optionalDay(d.ServiceFrom), ServiceTo: optionalDay(d.ServiceTo), Lines: lines,
		})
		if err != nil {
			return nil, r.refuse(rec, RuleRefused, err)
		}
		if ok, err = r.assign(rec, booked.ID, d.TaxYear); !ok {
			return nil, err
		}
		return &target{id: booked.ID}, nil
	})
}

// purchase finds the one line of an expense that bought an asset.
func (r *run) purchase(rec *record, ref string) (*asset.Purchase, error) {
	expense, ok := r.resolve(rec, "expense", Expenses, ref)
	if !ok {
		return nil, nil
	}
	lines, err := r.q.ListLinesOfBookings(r.ctx, sqlcgen.ListLinesOfBookingsParams{BusinessID: r.businessID, BookingIds: []uuid.UUID{expense.id}})
	if err != nil {
		return nil, fmt.Errorf("read the expense: %w", err)
	}
	var found []asset.Purchase
	for _, l := range lines {
		if l.Category == category.AssetPurchase {
			found = append(found, asset.Purchase{BookingID: expense.id, Position: l.Position})
		}
	}
	if len(found) != 1 {
		r.fail(rec, "expense", RuleRefused, "the expense does not have exactly one line asset_purchase")
		return nil, nil
	}
	return &found[0], nil
}

func (r *run) assets() error {
	return each(r, Assets, r.batch.assets, func(i *item[assetData]) (*target, error) {
		rec, d := i.first(), i.data
		in := asset.Input{
			Name: d.Name, Group: d.Group, Method: depreciation.Method(d.Method), AcquiredOn: day(d.AcquiredOn), LifeMonths: d.LifeMonths,
		}
		start := in.AcquiredOn.Year()
		if d.Expense != "" {
			p, err := r.purchase(rec, d.Expense)
			if p == nil {
				return nil, err
			}
			p.GrossCents, p.VATCents = d.Price, d.VAT
			in.Purchase = p
		} else {
			if d.OpeningYear < firstYear {
				r.fail(rec, "opening_year", YearTooEarly, "")
				return nil, nil
			}
			start = d.OpeningYear
			in.Opening = &asset.Opening{Year: int32(d.OpeningYear), CostCents: d.Price, ValueCents: *d.OpeningValue} //nolint:gosec // A year.
		}
		if !r.openFrom(rec, "acquired_on", start) {
			return nil, nil
		}
		entry, err := r.s.Assets.RecordIn(r.ctx, r.q, r.businessID, r.user, in)
		if err != nil {
			return nil, r.refuse(rec, RuleRefused, err)
		}
		return &target{id: entry.Entry.ID}, nil
	})
}

func (r *run) disposals() error {
	return each(r, Disposals, r.batch.disposals, func(i *item[disposalData]) (*target, error) {
		rec, d := i.first(), i.data
		entry, ok := r.resolve(rec, "asset", Assets, i.ref)
		on := day(d.Date)
		if !ok || !r.openFrom(rec, "date", on.Year()) {
			return nil, nil
		}
		err := r.s.Assets.DisposeIn(r.ctx, r.q, r.businessID, r.user, entry.id, asset.Disposal{Kind: d.Kind, Date: on, ValueCents: d.Value})
		if err != nil {
			return nil, r.refuse(rec, RuleRefused, err)
		}
		return &target{id: entry.id}, nil
	})
}
