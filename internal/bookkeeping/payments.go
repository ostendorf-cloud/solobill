// SPDX-License-Identifier: Elastic-2.0

package bookkeeping

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"maps"
	"slices"
	"time"

	"github.com/google/uuid"

	"github.com/ostendorf-cloud/solobill/internal/business"
	"github.com/ostendorf-cloud/solobill/internal/category"
	"github.com/ostendorf-cloud/solobill/internal/db"
	"github.com/ostendorf-cloud/solobill/internal/db/sqlcgen"
	"github.com/ostendorf-cloud/solobill/internal/docpayload"
	"github.com/ostendorf-cloud/solobill/internal/invoice"
	"github.com/ostendorf-cloud/solobill/internal/money"
	"github.com/ostendorf-cloud/solobill/internal/problem"
)

// Payment is what a person enters about a payment or a refund of an invoice. The amount is above 0
// for both.
type Payment struct {
	Refund         bool
	AmountCents    int64
	PaymentDate    time.Time
	MoneyAccountID uuid.UUID
	Note           string
	// BankTransactionID, when set, is the transaction the booking is matched with.
	BankTransactionID *uuid.UUID
}

// originalOf returns the original invoice of an issued document of an invoice.
func originalOf(ctx context.Context, q *sqlcgen.Queries, businessID, documentID uuid.UUID) (uuid.UUID, error) {
	doc, err := q.GetDocument(ctx, sqlcgen.GetDocumentParams{
		BusinessID: businessID, ID: documentID, Types: []string{docpayload.TypeInvoice, docpayload.TypeCorrection},
	})
	if db.IsNoRows(err) {
		return uuid.Nil, problem.NotFoundError()
	}
	if err != nil {
		return uuid.Nil, fmt.Errorf("read the document: %w", err)
	}
	if doc.State != invoice.StateIssued {
		return uuid.Nil, conflict(problem.NotIssued, "The invoice is not issued")
	}
	if doc.CorrectsID != nil {
		return *doc.CorrectsID, nil
	}
	return doc.ID, nil
}

// lock takes the original invoice until the transaction ends, so two writes at once cannot both
// read the same balance.
func lock(ctx context.Context, q *sqlcgen.Queries, businessID, original uuid.UUID) error {
	_, err := q.LockDocument(ctx, sqlcgen.LockDocumentParams{BusinessID: businessID, ID: original, Types: []string{docpayload.TypeInvoice}})
	if err != nil {
		return fmt.Errorf("lock the invoice: %w", err)
	}
	return nil
}

// issued is an issued document of an invoice with its checked payload.
type issued struct {
	sqlcgen.ListIssuedOfInvoiceRow
	payload docpayload.FrozenPayloadV3
}

// documents returns the issued documents of an invoice, the one that counts first.
func documents(ctx context.Context, q *sqlcgen.Queries, businessID, original uuid.UUID) ([]issued, error) {
	rows, err := q.ListIssuedOfInvoice(ctx, sqlcgen.ListIssuedOfInvoiceParams{BusinessID: businessID, OriginalID: original})
	if err != nil {
		return nil, fmt.Errorf("list the documents of the invoice: %w", err)
	}
	if len(rows) == 0 {
		return nil, errors.New("an invoice without an issued document")
	}
	out := make([]issued, len(rows))
	for i, r := range rows {
		p, err := invoice.Frozen(r.FrozenPayload, r.FrozenPayloadSha256)
		if err != nil {
			return nil, err
		}
		out[i] = issued{ListIssuedOfInvoiceRow: r, payload: p}
	}
	return out, nil
}

// splitDocument is the document whose VAT totals split a payment of a day: the newest one issued
// on or before the day, or the original when there is none. A cancellation has no amounts, so the
// newest one before it that has some counts. It is false when there is none.
func splitDocument(chain []issued, day time.Time) (issued, bool) {
	from := len(chain) - 1
	for i, d := range chain {
		if d.IssueDate != nil && !d.IssueDate.After(day) {
			from = i
			break
		}
	}
	for _, d := range chain[from:] {
		if d.payload.Totals.GrandTotalCents > 0 {
			return d, true
		}
	}
	return issued{}, false
}

// categoryOf is the category of a payment at a rate.
func categoryOf(regime string, rate money.Permyriad) string {
	switch {
	case regime == docpayload.RegimeKleinunternehmer:
		return category.SmallBusinessIncome
	case rate > 0:
		return category.TaxableIncome
	default:
		return category.TaxFreeIncome
	}
}

// split turns an amount, negative for a refund, into the lines of a booking. At a rate that the
// document charges nothing at, the whole balance is taken back in the categories it is booked in:
// after a change of the VAT regime, the document alone would name another one.
func split(doc docpayload.FrozenPayloadV3, balance []sqlcgen.InvoiceBalanceRow, amount int64) ([]Line, error) {
	charged := map[money.Permyriad]bool{}
	document := make([]money.RateAmount, len(doc.Totals.VAT))
	for i, b := range doc.Totals.VAT {
		document[i] = money.RateAmount{
			RatePermyriad: money.Permyriad(b.RatePermyriad), VATCents: money.Cents(b.VATCents),
			GrossCents: money.Cents(b.NetCents + b.VATCents),
		}
		charged[document[i].RatePermyriad] = document[i].GrossCents != 0
	}
	booked := make([]money.RateAmount, len(balance))
	for i, b := range balance {
		booked[i] = money.RateAmount{
			RatePermyriad: money.Permyriad(b.VatRatePermyriad), VATCents: money.Cents(b.VatCents), GrossCents: money.Cents(b.GrossCents),
		}
	}
	parts, err := money.SplitPayment(document, booked, money.Cents(amount))
	if err != nil {
		return nil, err
	}
	lines := []Line{}
	add := func(category string, rate money.Permyriad, gross, vat money.Cents) {
		lines = append(lines, Line{
			Category: category, VATRatePermyriad: int32(rate),
			NetCents: int64(gross - vat), VATCents: int64(vat), GrossCents: int64(gross),
		})
	}
	for _, p := range parts {
		if charged[p.RatePermyriad] {
			add(categoryOf(doc.VATRegime, p.RatePermyriad), p.RatePermyriad, p.GrossCents, p.VATCents)
		}
	}
	for i, b := range booked {
		if !charged[b.RatePermyriad] && (b.GrossCents != 0 || b.VATCents != 0) {
			add(balance[i].Category, b.RatePermyriad, -b.GrossCents, -b.VATCents)
		}
	}
	slices.SortStableFunc(lines, func(a, b Line) int { return cmp.Compare(a.VATRatePermyriad, b.VATRatePermyriad) })
	return lines, nil
}

func paidOf(balance []sqlcgen.InvoiceBalanceRow) int64 {
	var paid int64
	for _, b := range balance {
		paid += b.GrossCents
	}
	return paid
}

const maxHistoricalPayments = 10000

// PaymentBatch belongs to one locked transaction. Rows arrive in date order,
// with refunds last on each day. Only the current chain retains frozen payloads.
type PaymentBatch struct {
	Proposed              map[uuid.UUID][]time.Time
	invoices              map[uuid.UUID]*paymentState
	current, lastDocument uuid.UUID
	chain                 []issued
}

type paymentState struct {
	booked, prior, balance []sqlcgen.InvoiceBalanceRow
	loaded                 bool
	tail                   map[time.Time]int64
	room                   map[time.Time]int64
	entries, delta         int64
}

func (batch *PaymentBatch) invoice(ctx context.Context, q *sqlcgen.Queries, business, document uuid.UUID) (uuid.UUID, *paymentState, error) {
	if batch.chain != nil && batch.lastDocument == document {
		return batch.current, batch.invoices[batch.current], nil
	}
	original, err := originalOf(ctx, q, business, document)
	if err != nil {
		return uuid.Nil, nil, err
	}
	state := batch.invoices[original]
	if state == nil {
		if err = lock(ctx, q, business, original); err != nil {
			return uuid.Nil, nil, err
		}
		if batch.invoices == nil {
			batch.invoices = make(map[uuid.UUID]*paymentState)
		}
		state = &paymentState{}
		batch.invoices[original] = state
	}
	if batch.current != original {
		chain, err := documents(ctx, q, business, original)
		if err != nil {
			return uuid.Nil, nil, err
		}
		batch.current, batch.chain = original, chain
	}
	batch.lastDocument = document
	return original, state, nil
}

func advance(rows []sqlcgen.InvoiceBalanceRow, lines []Line) []sqlcgen.InvoiceBalanceRow {
	for _, l := range lines {
		rows = addBalance(rows, sqlcgen.InvoiceBalanceRow{Category: l.Category, VatRatePermyriad: l.VATRatePermyriad, VatCents: l.VATCents, GrossCents: l.GrossCents})
	}
	return rows
}

func allocate(chain []issued, prior []sqlcgen.InvoiceBalanceRow, day time.Time, amount int64) ([]sqlcgen.InvoiceBalanceRow, error) {
	doc, ok := splitDocument(chain, day)
	if !ok {
		return nil, conflict(problem.Conflict, "The invoice has nothing to pay")
	}
	lines, err := split(doc.payload, prior, amount)
	if err != nil {
		return nil, fmt.Errorf("allocate historical payment: %w", err)
	}
	return advance(prior, lines), nil
}

func balanceOf(ctx context.Context, q *sqlcgen.Queries, businessID, original uuid.UUID) ([]sqlcgen.InvoiceBalanceRow, error) {
	return new(paymentState).readBalance(ctx, q, businessID, original, nil, time.Time{})
}

func (state *paymentState) readBalance(ctx context.Context, q *sqlcgen.Queries, businessID, original uuid.UUID, chain []issued, paid time.Time) ([]sqlcgen.InvoiceBalanceRow, error) {
	if state.balance != nil {
		return state.balance, nil
	}
	if !state.loaded {
		rows, err := q.InvoiceBalance(ctx, sqlcgen.InvoiceBalanceParams{BusinessID: businessID, OriginalID: original})
		if err != nil {
			return nil, fmt.Errorf("read what is booked: %w", err)
		}
		history, err := q.ListHistoricalPayments(ctx, sqlcgen.ListHistoricalPaymentsParams{BusinessID: businessID, DocumentID: original})
		if err != nil {
			return nil, fmt.Errorf("read historical payments: %w", err)
		}

		if len(history) > maxHistoricalPayments {
			return nil, conflict(problem.Conflict, "Too many historical payments")
		}
		if len(history) > 0 && chain == nil {
			chain, err = documents(ctx, q, businessID, original)
			if err != nil {
				return nil, err
			}
		}
		var prior []sqlcgen.InvoiceBalanceRow
		tail := map[time.Time]int64{}
		for _, h := range history {
			if !paid.IsZero() && !h.PaymentDate.Before(paid) {
				tail[h.PaymentDate] += h.AmountCents
				continue
			}
			prior, err = allocate(chain, prior, h.PaymentDate, h.AmountCents)
			if err != nil {
				return nil, err
			}
		}
		state.booked, state.prior, state.tail, state.loaded = rows, prior, tail, true
	}
	// A December booking assigned to January can precede historical rows.
	// SplitPayment targets cumulative totals, so each remaining day needs
	// just one split against the document effective on that day.
	balance := slices.Clone(state.prior)
	for _, day := range slices.SortedFunc(maps.Keys(state.tail), time.Time.Compare) {
		var err error
		balance, err = allocate(chain, balance, day, state.tail[day])
		if err != nil {
			return nil, err
		}
	}
	for _, row := range state.booked {
		balance = addBalance(balance, row)
	}
	state.balance = balance
	return balance, nil
}

func addBalance(rows []sqlcgen.InvoiceBalanceRow, line sqlcgen.InvoiceBalanceRow) []sqlcgen.InvoiceBalanceRow {
	for i, r := range rows {
		if r.Category == line.Category && r.VatRatePermyriad == line.VatRatePermyriad {
			rows[i].GrossCents += line.GrossCents
			rows[i].VatCents += line.VatCents
			return rows
		}
	}
	return append(rows, line)
}

// RecordHistoricalIn records a settlement before the books began, without a cash movement.
func (batch *PaymentBatch) RecordHistoricalIn(ctx context.Context, q *sqlcgen.Queries, business, document uuid.UUID, paid time.Time, amount int64) (uuid.UUID, error) {
	original, state, err := batch.invoice(ctx, q, business, document)
	if err != nil {
		return uuid.Nil, err
	}
	chain := batch.chain
	index := slices.IndexFunc(chain, func(d issued) bool { return !d.IssueDate.After(paid) })
	if index < 0 || amount <= 0 || paid.Year() >= 2024 {
		return uuid.Nil, conflict(problem.Conflict, "Expected a positive payment from issue until the end of 2023")
	}

	if state.room == nil {
		params := sqlcgen.HistoricalHeadroomParams{BusinessID: business, DocumentID: original, Proposed: []time.Time{paid}}
		for _, doc := range chain {
			params.IssueDates = append(params.IssueDates, *doc.IssueDate)
			params.Totals = append(params.Totals, doc.payload.Totals.GrandTotalCents)
			params.Proposed = append(params.Proposed, batch.Proposed[doc.ID]...)
		}
		rows, err := q.HistoricalHeadroom(ctx, params)
		if err != nil {
			return uuid.Nil, fmt.Errorf("read prior settlements: %w", err)
		}
		state.room = make(map[time.Time]int64, len(rows))
		for _, row := range rows {
			state.room[row.ProposedDay] = row.Remaining
			state.entries = row.Entries
		}
	}
	if state.entries >= maxHistoricalPayments {
		return uuid.Nil, conflict(problem.Conflict, "Too many historical payments")
	}
	remaining, ok := state.room[paid]
	if !ok {
		return uuid.Nil, errors.New("missing historical payment date")
	}
	if amount > remaining-state.delta {
		return uuid.Nil, conflict(problem.Conflict, "Historical payment exceeds the invoice balance")
	}
	id, err := uuid.NewV7()
	if err != nil {
		return uuid.Nil, fmt.Errorf("make payment id: %w", err)
	}
	if err = q.InsertHistoricalPayment(ctx, sqlcgen.InsertHistoricalPaymentParams{ID: id, BusinessID: business, DocumentID: original, PaymentDate: paid, AmountCents: amount}); err != nil {
		return uuid.Nil, fmt.Errorf("store historical payment: %w", err)
	}
	state.entries++
	state.delta += amount
	if state.loaded {
		state.tail[paid] += amount
		state.balance = nil
	}
	return id, nil
}

func refundTooHigh() error {
	return conflict(problem.RefundTooHigh, "Less than nothing would be paid")
}

// RecordPayment books a payment or a refund for the original of an invoice.
func (s *Service) RecordPayment(ctx context.Context, businessID, user, documentID uuid.UUID, p Payment) (Booking, error) {
	if err := s.checkPayment(p); err != nil {
		return Booking{}, err
	}
	var out Booking
	err := s.write(ctx, businessID, user, func(q *sqlcgen.Queries) error {
		var err error
		out, err = recordPayment(ctx, q, businessID, user, documentID, p)
		return err
	})
	return out, err
}

// Payments returns up to limit payments, refunds and reversals of an invoice older than before,
// the newest first.
func (s *Service) Payments(ctx context.Context, businessID, user, documentID, before uuid.UUID, limit int32) ([]Booking, error) {
	var out []Booking
	err := s.tx(ctx, businessID, user, business.ReadOnly, func(q *sqlcgen.Queries) error {
		original, err := originalOf(ctx, q, businessID, documentID)
		if err != nil {
			return err
		}
		rows, err := q.ListPayments(ctx, sqlcgen.ListPaymentsParams{BusinessID: businessID, OriginalID: original, Before: before, MaxRows: limit})
		if err != nil {
			return fmt.Errorf("list the payments: %w", err)
		}
		out = make([]Booking, len(rows))
		for i, r := range rows {
			out[i] = booking(sqlcgen.GetBookingRow(r))
		}
		return withLines(ctx, q, businessID, out)
	})
	return out, err
}

// ReverseBooking undoes a payment, a refund or other income by a booking that negates it, with the
// same payment date, service period and money account. An archived account still takes it.
func (s *Service) ReverseBooking(ctx context.Context, businessID, user, id uuid.UUID) (Booking, error) {
	var out Booking
	err := s.write(ctx, businessID, user, func(q *sqlcgen.Queries) error {
		return reverseIn(ctx, q, businessID, user, id, &out)
	})
	return out, err
}

// ReverseIn applies a reversal inside an authorized transaction holding the business lock.
func ReverseIn(ctx context.Context, q *sqlcgen.Queries, businessID, user, id uuid.UUID) error {
	return reverseIn(ctx, q, businessID, user, id, new(Booking))
}

func reverseIn(ctx context.Context, q *sqlcgen.Queries, businessID, user, id uuid.UUID, out *Booking) error {
	b, err := getBooking(ctx, q, businessID, id)
	if err != nil {
		return err
	}
	if b.ReversesID != nil {
		return conflict(problem.Conflict, "A reversal cannot be reversed")
	}
	if b.DocumentID != nil {
		if err := lock(ctx, q, businessID, *b.DocumentID); err != nil {
			return err
		}
		balance, err := balanceOf(ctx, q, businessID, *b.DocumentID)
		if err != nil {
			return err
		}
		// Read again: a reversal may have ended while this one waited for the lock.
		if b, err = getBooking(ctx, q, businessID, id); err != nil {
			return err
		}
		if !b.Reversed && paidOf(balance)-b.GrossCents < 0 {
			return refundTooHigh()
		}
	}
	if slices.ContainsFunc(b.Lines, func(l Line) bool { return l.Category == category.AssetPurchase }) {
		if err = withoutAssets(ctx, q, businessID, id); err != nil {
			return err
		}
	}
	if b.Reversed {
		return alreadyReversed()
	}
	*out, err = insert(ctx, q, businessID, user, "booking.reversed", reversal(b))
	if errors.Is(err, errReversed) {
		return alreadyReversed()
	}
	return err
}

// withoutAssets refuses a booking that the register of assets still has an entry of. The business
// is locked, as for every write of the register.
func withoutAssets(ctx context.Context, q *sqlcgen.Queries, businessID, id uuid.UUID) error {
	n, err := q.CountAssetsOfBooking(ctx, sqlcgen.CountAssetsOfBookingParams{BusinessID: businessID, BookingID: id})
	if err != nil {
		return fmt.Errorf("count the assets of the booking: %w", err)
	}
	if n > 0 {
		return conflict(problem.AssetExists, "The register of assets has an entry of this purchase. Reverse it first")
	}
	return nil
}

func (s *Service) checkPayment(p Payment) error {
	if err := checkAmount("amount_cents", p.AmountCents); err != nil {
		return err
	}
	if err := problem.Text("note", p.Note, maxText); err != nil {
		return err
	}
	return s.checkDate(p.PaymentDate)
}

// RecordPaymentIn is RecordPayment inside a transaction of the caller, which has checked the role
// and locked the business.
func (s *Service) RecordPaymentIn(ctx context.Context, q *sqlcgen.Queries, businessID, user, documentID uuid.UUID, p Payment) (Booking, error) {
	if err := s.checkPayment(p); err != nil {
		return Booking{}, err
	}
	return recordPayment(ctx, q, businessID, user, documentID, p)
}

func recordPayment(ctx context.Context, q *sqlcgen.Queries, businessID, user, documentID uuid.UUID, p Payment) (Booking, error) {
	id, err := new(PaymentBatch).recordPayment(ctx, q, businessID, user, documentID, p)
	if err != nil {
		return Booking{}, err
	}
	out, err := getBooking(ctx, q, businessID, id)
	if err != nil {
		return Booking{}, err
	}
	return out, matchNew(ctx, q, businessID, user, out, p.BankTransactionID)
}

// RecordPaymentIn books against the balances of earlier accepted rows in this transaction.
func (batch *PaymentBatch) RecordPaymentIn(ctx context.Context, s *Service, q *sqlcgen.Queries, businessID, user, documentID uuid.UUID, p Payment) (uuid.UUID, error) {
	if err := s.checkPayment(p); err != nil {
		return uuid.Nil, err
	}
	if p.BankTransactionID != nil {
		return uuid.Nil, errors.New("imported payment cannot match a bank transaction")
	}
	return batch.recordPayment(ctx, q, businessID, user, documentID, p)
}

func (batch *PaymentBatch) recordPayment(ctx context.Context, q *sqlcgen.Queries, businessID, user, documentID uuid.UUID, p Payment) (uuid.UUID, error) {
	original, state, err := batch.invoice(ctx, q, businessID, documentID)
	if err != nil {
		return uuid.Nil, err
	}
	if err := usableAccount(ctx, q, businessID, p.MoneyAccountID); err != nil {
		return uuid.Nil, err
	}
	balance, err := state.readBalance(ctx, q, businessID, original, batch.chain, p.PaymentDate)
	if err != nil {
		return uuid.Nil, err
	}
	amount, action := p.AmountCents, "payment.recorded"
	if p.Refund {
		amount, action = -amount, "refund.recorded"
		if paidOf(balance)+amount < 0 {
			return uuid.Nil, refundTooHigh()
		}
	}
	doc, ok := splitDocument(batch.chain, p.PaymentDate)
	if !ok {
		return uuid.Nil, conflict(problem.Conflict, "The invoice has nothing to pay")
	}
	lines, err := split(doc.payload, balance, amount)
	if err != nil {
		return uuid.Nil, fmt.Errorf("split the payment: %w", err)
	}
	b := Booking{
		Kind: KindPayment, DocumentID: &original, MoneyAccountID: p.MoneyAccountID, PaymentDate: p.PaymentDate,
		GrossCents: amount, Description: p.Note, Lines: lines,
	}
	if period := doc.payload.ServicePeriod; period != nil {
		from, errFrom := time.Parse(docpayload.DateLayout, period.From)
		to, errTo := time.Parse(docpayload.DateLayout, period.To)
		if err := errors.Join(errFrom, errTo); err != nil {
			return uuid.Nil, fmt.Errorf("read the service period: %w", err)
		}
		b.ServiceFrom, b.ServiceTo = &from, &to
	}
	id, err := insertBooking(ctx, q, businessID, user, action, b)
	if err != nil {
		return uuid.Nil, err
	}

	state.booked = advance(state.booked, lines)
	state.balance = advance(balance, lines)
	if state.room != nil {
		state.delta += amount
	}
	return id, nil
}
