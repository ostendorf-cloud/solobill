// SPDX-License-Identifier: Elastic-2.0

package httpserver

import (
	"context"

	"github.com/google/uuid"

	"github.com/ostendorf-cloud/solobill/internal/api/gen"
	"github.com/ostendorf-cloud/solobill/internal/bookkeeping"
	"github.com/ostendorf-cloud/solobill/internal/invoice"
	"github.com/ostendorf-cloud/solobill/internal/page"
)

// The operations on money accounts, payments, other income and write-offs.

func settlementOf(s *invoice.Settlement) *gen.Settlement {
	if s == nil {
		return nil
	}
	out := &gen.Settlement{PaidCents: s.PaidCents, WrittenOffCents: s.WrittenOffCents, OpenCents: s.OpenCents}
	if s.Status != "" {
		out.Status = (*gen.SettlementStatus)(&s.Status)
	}
	return out
}

func accountOf(a bookkeeping.Account) gen.MoneyAccount {
	return gen.MoneyAccount{Id: a.ID, Type: gen.MoneyAccountType(a.Fields.Type), Name: a.Fields.Name, Archived: a.Archived}
}

func accountFields(b gen.MoneyAccountInput) bookkeeping.AccountFields {
	return bookkeeping.AccountFields{Type: string(b.Type), Name: b.Name}
}

func bookingOf(b bookkeeping.Booking) gen.Booking {
	lines := make([]gen.BookingLine, len(b.Lines))
	for i, l := range b.Lines {
		lines[i] = gen.BookingLine{
			Description: l.Description, Position: l.Position, Category: gen.BookingLineCategory(l.Category), VatRatePermyriad: l.VATRatePermyriad,
			NetCents: l.NetCents, VatCents: l.VATCents, GrossCents: l.GrossCents,
		}
	}
	return gen.Booking{
		Id: b.ID, Kind: gen.BookingKind(b.Kind), DocumentId: b.DocumentID, MoneyAccountId: b.MoneyAccountID,
		PaymentDate: *dateOf(&b.PaymentDate), ServiceDateFrom: dateOf(b.ServiceFrom), ServiceDateTo: dateOf(b.ServiceTo),
		GrossCents: b.GrossCents, Payee: b.Payee, Description: b.Description, Lines: lines, ReversesId: b.ReversesID, Reversed: b.Reversed,
		CreatedAt: b.CreatedAt.UTC(), ReceiptId: b.ReceiptID,
	}
}

func bookingList(p page.Request, found []bookkeeping.Booking) gen.BookingList {
	found, next := page.Cut(p, found, func(v bookkeeping.Booking) uuid.UUID { return v.ID })
	items := make([]gen.Booking, len(found))
	for i, v := range found {
		items[i] = bookingOf(v)
	}
	return gen.BookingList{Items: items, NextCursor: next}
}

func writeOffOf(w bookkeeping.WriteOff) gen.WriteOff {
	return gen.WriteOff{
		Id: w.ID, DocumentId: w.DocumentID, AmountCents: w.AmountCents, Reason: w.Reason, ReversesId: w.ReversesID,
		Reversed: w.Reversed, CreatedAt: w.CreatedAt.UTC(),
	}
}

// ListMoneyAccounts implements gen.StrictServerInterface.
func (a *api) ListMoneyAccounts(ctx context.Context, req gen.ListMoneyAccountsRequestObject) (gen.ListMoneyAccountsResponseObject, error) {
	p, err := pageOf(req.Params.Limit, req.Params.Cursor)
	if err != nil {
		return nil, err
	}
	found, err := a.books.Accounts(ctx, req.BusinessId, userFrom(ctx).ID, newestFirst(p), p.Rows())
	if err != nil {
		return nil, err
	}
	found, next := page.Cut(p, found, func(v bookkeeping.Account) uuid.UUID { return v.ID })
	items := make([]gen.MoneyAccount, len(found))
	for i, v := range found {
		items[i] = accountOf(v)
	}
	return gen.ListMoneyAccounts200JSONResponse{Items: items, NextCursor: next}, nil
}

// CreateMoneyAccount implements gen.StrictServerInterface.
func (a *api) CreateMoneyAccount(ctx context.Context, req gen.CreateMoneyAccountRequestObject) (gen.CreateMoneyAccountResponseObject, error) {
	b, err := body(req.Body)
	if err != nil {
		return nil, err
	}
	v, err := a.books.CreateAccount(ctx, req.BusinessId, userFrom(ctx).ID, accountFields(b))
	if err != nil {
		return nil, err
	}
	return gen.CreateMoneyAccount201JSONResponse(accountOf(v)), nil
}

// UpdateMoneyAccount implements gen.StrictServerInterface.
func (a *api) UpdateMoneyAccount(ctx context.Context, req gen.UpdateMoneyAccountRequestObject) (gen.UpdateMoneyAccountResponseObject, error) {
	b, err := body(req.Body)
	if err != nil {
		return nil, err
	}
	v, err := a.books.UpdateAccount(ctx, req.BusinessId, userFrom(ctx).ID, req.MoneyAccountId, accountFields(b))
	if err != nil {
		return nil, err
	}
	return gen.UpdateMoneyAccount200JSONResponse(accountOf(v)), nil
}

// ArchiveMoneyAccount implements gen.StrictServerInterface.
func (a *api) ArchiveMoneyAccount(ctx context.Context, req gen.ArchiveMoneyAccountRequestObject) (gen.ArchiveMoneyAccountResponseObject, error) {
	v, err := a.books.SetAccountArchived(ctx, req.BusinessId, userFrom(ctx).ID, req.MoneyAccountId, true)
	if err != nil {
		return nil, err
	}
	return gen.ArchiveMoneyAccount200JSONResponse(accountOf(v)), nil
}

// UnarchiveMoneyAccount implements gen.StrictServerInterface.
func (a *api) UnarchiveMoneyAccount(ctx context.Context, req gen.UnarchiveMoneyAccountRequestObject) (gen.UnarchiveMoneyAccountResponseObject, error) {
	v, err := a.books.SetAccountArchived(ctx, req.BusinessId, userFrom(ctx).ID, req.MoneyAccountId, false)
	if err != nil {
		return nil, err
	}
	return gen.UnarchiveMoneyAccount200JSONResponse(accountOf(v)), nil
}

// ListPayments implements gen.StrictServerInterface.
func (a *api) ListPayments(ctx context.Context, req gen.ListPaymentsRequestObject) (gen.ListPaymentsResponseObject, error) {
	p, err := pageOf(req.Params.Limit, req.Params.Cursor)
	if err != nil {
		return nil, err
	}
	found, err := a.books.Payments(ctx, req.BusinessId, userFrom(ctx).ID, req.InvoiceId, newestFirst(p), p.Rows())
	if err != nil {
		return nil, err
	}
	return gen.ListPayments200JSONResponse(bookingList(p, found)), nil
}

// RecordPayment implements gen.StrictServerInterface.
func (a *api) RecordPayment(ctx context.Context, req gen.RecordPaymentRequestObject) (gen.RecordPaymentResponseObject, error) {
	b, err := body(req.Body)
	if err != nil {
		return nil, err
	}
	v, err := a.books.RecordPayment(ctx, req.BusinessId, userFrom(ctx).ID, req.InvoiceId, bookkeeping.Payment{
		Refund: b.Refund != nil && *b.Refund, AmountCents: b.AmountCents, PaymentDate: b.PaymentDate.Time,
		MoneyAccountID: b.MoneyAccountId, Note: value(b.Note), BankTransactionID: b.BankTransactionId,
	})
	if err != nil {
		return nil, err
	}
	return gen.RecordPayment201JSONResponse(bookingOf(v)), nil
}

// ReverseBooking implements gen.StrictServerInterface.
func (a *api) ReverseBooking(ctx context.Context, req gen.ReverseBookingRequestObject) (gen.ReverseBookingResponseObject, error) {
	v, err := a.books.ReverseBooking(ctx, req.BusinessId, userFrom(ctx).ID, req.BookingId)
	if err != nil {
		return nil, err
	}
	return gen.ReverseBooking201JSONResponse(bookingOf(v)), nil
}

// ListOtherIncome implements gen.StrictServerInterface.
func (a *api) ListOtherIncome(ctx context.Context, req gen.ListOtherIncomeRequestObject) (gen.ListOtherIncomeResponseObject, error) {
	p, err := pageOf(req.Params.Limit, req.Params.Cursor)
	if err != nil {
		return nil, err
	}
	found, err := a.books.OtherIncome(ctx, req.BusinessId, userFrom(ctx).ID, newestFirst(p), p.Rows())
	if err != nil {
		return nil, err
	}
	return gen.ListOtherIncome200JSONResponse(bookingList(p, found)), nil
}

// RecordOtherIncome implements gen.StrictServerInterface.
func (a *api) RecordOtherIncome(ctx context.Context, req gen.RecordOtherIncomeRequestObject) (gen.RecordOtherIncomeResponseObject, error) {
	b, err := body(req.Body)
	if err != nil {
		return nil, err
	}
	v, err := a.books.RecordIncome(ctx, req.BusinessId, userFrom(ctx).ID, bookkeeping.Income{
		ReceiptID:   b.ReceiptId,
		Description: b.Description, Category: string(b.Category), VATRatePermyriad: b.VatRatePermyriad,
		GrossCents: b.GrossCents, PaymentDate: b.PaymentDate.Time, MoneyAccountID: b.MoneyAccountId,
		ServiceFrom: day(b.ServiceDateFrom), ServiceTo: day(b.ServiceDateTo), BankTransactionID: b.BankTransactionId,
	})
	if err != nil {
		return nil, err
	}
	return gen.RecordOtherIncome201JSONResponse(bookingOf(v)), nil
}

// ListWriteOffs implements gen.StrictServerInterface.
func (a *api) ListWriteOffs(ctx context.Context, req gen.ListWriteOffsRequestObject) (gen.ListWriteOffsResponseObject, error) {
	p, err := pageOf(req.Params.Limit, req.Params.Cursor)
	if err != nil {
		return nil, err
	}
	found, err := a.books.WriteOffs(ctx, req.BusinessId, userFrom(ctx).ID, req.InvoiceId, newestFirst(p), p.Rows())
	if err != nil {
		return nil, err
	}
	found, next := page.Cut(p, found, func(v bookkeeping.WriteOff) uuid.UUID { return v.ID })
	items := make([]gen.WriteOff, len(found))
	for i, v := range found {
		items[i] = writeOffOf(v)
	}
	return gen.ListWriteOffs200JSONResponse{Items: items, NextCursor: next}, nil
}

// WriteOffInvoice implements gen.StrictServerInterface.
func (a *api) WriteOffInvoice(ctx context.Context, req gen.WriteOffInvoiceRequestObject) (gen.WriteOffInvoiceResponseObject, error) {
	b, err := body(req.Body)
	if err != nil {
		return nil, err
	}
	v, err := a.books.WriteOffInvoice(ctx, req.BusinessId, userFrom(ctx).ID, req.InvoiceId, b.AmountCents, b.Reason)
	if err != nil {
		return nil, err
	}
	return gen.WriteOffInvoice201JSONResponse(writeOffOf(v)), nil
}

// ReverseWriteOff implements gen.StrictServerInterface.
func (a *api) ReverseWriteOff(ctx context.Context, req gen.ReverseWriteOffRequestObject) (gen.ReverseWriteOffResponseObject, error) {
	v, err := a.books.ReverseWriteOff(ctx, req.BusinessId, userFrom(ctx).ID, req.WriteOffId)
	if err != nil {
		return nil, err
	}
	return gen.ReverseWriteOff201JSONResponse(writeOffOf(v)), nil
}

// GetBooking implements gen.StrictServerInterface.
func (a *api) GetBooking(ctx context.Context, req gen.GetBookingRequestObject) (gen.GetBookingResponseObject, error) {
	b, err := a.books.Booking(ctx, req.BusinessId, userFrom(ctx).ID, req.BookingId)
	if err != nil {
		return nil, err
	}
	return gen.GetBooking200JSONResponse(bookingOf(b)), nil
}

// SetBookingReceipt implements gen.StrictServerInterface.
func (a *api) SetBookingReceipt(ctx context.Context, req gen.SetBookingReceiptRequestObject) (gen.SetBookingReceiptResponseObject, error) {
	in, err := body(req.Body)
	if err != nil {
		return nil, err
	}
	b, err := a.books.SetReceipt(ctx, req.BusinessId, userFrom(ctx).ID, req.BookingId, in.ReceiptId)
	if err != nil {
		return nil, err
	}
	return gen.SetBookingReceipt200JSONResponse(bookingOf(b)), nil
}
