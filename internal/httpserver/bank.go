// SPDX-License-Identifier: Elastic-2.0

package httpserver

import (
	"context"

	"github.com/google/uuid"

	"github.com/ostendorf-cloud/solobill/internal/api/gen"
	"github.com/ostendorf-cloud/solobill/internal/bank"
	"github.com/ostendorf-cloud/solobill/internal/page"
)

// The operations on the files of the bank, their transactions and the matches of the bookings.

// The upload of a file of the bank: its body is larger than maxBodyBytes and takes a while.
const (
	bankUpload       = "POST /v1/businesses/{business_id}/money-accounts/{money_account_id}/bank-imports"
	maxBankBodyBytes = bank.MaxFileSize + 64<<10
)

func bankImportOf(i bank.Import) gen.BankImport {
	return gen.BankImport{
		Id: i.ID, MoneyAccountId: i.MoneyAccountID, Source: gen.BankImportSource(i.Source), FileName: i.Name,
		AccountIdentifier: i.Account, AddedCount: i.Added, KnownCount: i.Known, SkippedCount: i.Skipped,
		ClosingBalanceCents: i.ClosingCents, ClosingDate: dateOf(i.ClosingDate), ComputedBalanceCents: i.ComputedCents,
		DifferenceCents: i.DifferenceCents, CreatedAt: i.CreatedAt.UTC(),
	}
}

func bankTransactionOf(t bank.Row) gen.BankTransaction {
	return gen.BankTransaction{
		Id: t.ID, ImportId: t.ImportID, MoneyAccountId: t.MoneyAccountID, Source: gen.BankTransactionSource(t.Source),
		BookingDate: *dateOf(&t.BookingDate), ValueDate: dateOf(t.ValueDate), AmountCents: t.AmountCents,
		CounterpartyName: t.CounterpartyName, CounterpartyIdentifier: t.CounterpartyIdentifier, Purpose: t.Purpose,
		BankReference: t.BankReference, BankCode: t.BankCode, RestCents: t.RestCents,
		Mark: gen.BankTransactionMark(t.Mark), State: gen.BankTransactionState(t.State),
	}
}

func suggestionOf(s bank.Suggestion) gen.BankSuggestion {
	reasons := make([]gen.BankSuggestionReasons, len(s.Reasons))
	for i, r := range s.Reasons {
		reasons[i] = gen.BankSuggestionReasons(r)
	}
	out := gen.BankSuggestion{Kind: "invoice", Reasons: reasons, AmountCents: s.AmountCents}
	if s.Booking != nil {
		booking := bookingOf(*s.Booking)
		out.Kind, out.Booking = "booking", &booking
	}
	if i := s.Invoice; i != nil {
		out.Invoice = &gen.BankSuggestedInvoice{Id: i.ID, Number: i.Number, CustomerName: i.CustomerName, OpenCents: i.OpenCents}
	}
	return out
}

// ImportBankFile implements gen.StrictServerInterface.
func (a *api) ImportBankFile(ctx context.Context, req gen.ImportBankFileRequestObject) (gen.ImportBankFileResponseObject, error) {
	// Nothing of the body is read for a person who may not import.
	if err := a.bank.Allowed(ctx, req.BusinessId, userFrom(ctx).ID); err != nil {
		return nil, err
	}
	name, content, err := filePart(req.Body, bank.MaxFileSize)
	if err != nil {
		return nil, err
	}
	v, err := a.bank.Import(ctx, req.BusinessId, userFrom(ctx).ID, req.MoneyAccountId, bank.File(name, content))
	if err != nil {
		return nil, err
	}
	return gen.ImportBankFile201JSONResponse(bankImportOf(v)), nil
}

// ListBankImports implements gen.StrictServerInterface.
func (a *api) ListBankImports(ctx context.Context, req gen.ListBankImportsRequestObject) (gen.ListBankImportsResponseObject, error) {
	p, err := pageOf(req.Params.Limit, req.Params.Cursor)
	if err != nil {
		return nil, err
	}
	found, err := a.bank.Imports(ctx, req.BusinessId, userFrom(ctx).ID, newestFirst(p), p.Rows())
	if err != nil {
		return nil, err
	}
	found, next := page.Cut(p, found, func(v bank.Import) uuid.UUID { return v.ID })
	items := make([]gen.BankImport, len(found))
	for i, v := range found {
		items[i] = bankImportOf(v)
	}
	return gen.ListBankImports200JSONResponse{Items: items, NextCursor: next}, nil
}

// ListBankTransactions implements gen.StrictServerInterface.
func (a *api) ListBankTransactions(ctx context.Context, req gen.ListBankTransactionsRequestObject) (gen.ListBankTransactionsResponseObject, error) {
	p, err := pageOf(req.Params.Limit, req.Params.Cursor)
	if err != nil {
		return nil, err
	}
	state := ""
	if req.Params.State != nil {
		state = string(*req.Params.State)
	}
	found, err := a.bank.Transactions(ctx, req.BusinessId, userFrom(ctx).ID, state, newestFirst(p), p.Rows())
	if err != nil {
		return nil, err
	}
	found, next := page.Cut(p, found, func(v bank.Row) uuid.UUID { return v.ID })
	items := make([]gen.BankTransaction, len(found))
	for i, v := range found {
		items[i] = bankTransactionOf(v)
	}
	return gen.ListBankTransactions200JSONResponse{Items: items, NextCursor: next}, nil
}

// GetBankTransaction implements gen.StrictServerInterface.
func (a *api) GetBankTransaction(ctx context.Context, req gen.GetBankTransactionRequestObject) (gen.GetBankTransactionResponseObject, error) {
	v, err := a.bank.Transaction(ctx, req.BusinessId, userFrom(ctx).ID, req.BankTransactionId)
	if err != nil {
		return nil, err
	}
	out := gen.GetBankTransaction200JSONResponse{
		Transaction: bankTransactionOf(v.Row), Bookings: make([]gen.Booking, len(v.Bookings)),
		Suggestions: make([]gen.BankSuggestion, len(v.Suggestions)),
	}
	for i, b := range v.Bookings {
		out.Bookings[i] = bookingOf(b)
	}
	for i, s := range v.Suggestions {
		out.Suggestions[i] = suggestionOf(s)
	}
	return out, nil
}

// MarkBankTransaction implements gen.StrictServerInterface.
func (a *api) MarkBankTransaction(ctx context.Context, req gen.MarkBankTransactionRequestObject) (gen.MarkBankTransactionResponseObject, error) {
	b, err := body(req.Body)
	if err != nil {
		return nil, err
	}
	v, err := a.bank.Mark(ctx, req.BusinessId, userFrom(ctx).ID, req.BankTransactionId, string(b.Mark))
	if err != nil {
		return nil, err
	}
	return gen.MarkBankTransaction200JSONResponse(bankTransactionOf(v)), nil
}

// MatchBooking implements gen.StrictServerInterface.
func (a *api) MatchBooking(ctx context.Context, req gen.MatchBookingRequestObject) (gen.MatchBookingResponseObject, error) {
	b, err := body(req.Body)
	if err != nil {
		return nil, err
	}
	if err := a.books.Match(ctx, req.BusinessId, userFrom(ctx).ID, req.BookingId, b.BankTransactionId); err != nil {
		return nil, err
	}
	v, err := a.bank.Get(ctx, req.BusinessId, userFrom(ctx).ID, b.BankTransactionId)
	if err != nil {
		return nil, err
	}
	return gen.MatchBooking200JSONResponse(bankTransactionOf(v)), nil
}

// UnmatchBooking implements gen.StrictServerInterface.
func (a *api) UnmatchBooking(ctx context.Context, req gen.UnmatchBookingRequestObject) (gen.UnmatchBookingResponseObject, error) {
	transaction, err := a.books.Unmatch(ctx, req.BusinessId, userFrom(ctx).ID, req.BookingId)
	if err != nil {
		return nil, err
	}
	v, err := a.bank.Get(ctx, req.BusinessId, userFrom(ctx).ID, transaction)
	if err != nil {
		return nil, err
	}
	return gen.UnmatchBooking200JSONResponse(bankTransactionOf(v)), nil
}
