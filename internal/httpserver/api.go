// SPDX-License-Identifier: Elastic-2.0

package httpserver

import (
	"bytes"
	"context"
	"fmt"
	"mime"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/google/uuid"
	openapi_types "github.com/oapi-codegen/runtime/types"

	"github.com/ostendorf-cloud/solobill/internal/api/gen"
	"github.com/ostendorf-cloud/solobill/internal/auth"
	"github.com/ostendorf-cloud/solobill/internal/business"
	"github.com/ostendorf-cloud/solobill/internal/customer"
	"github.com/ostendorf-cloud/solobill/internal/db/sqlcgen"
	"github.com/ostendorf-cloud/solobill/internal/docpayload"
	"github.com/ostendorf-cloud/solobill/internal/invoice"
	"github.com/ostendorf-cloud/solobill/internal/page"
	"github.com/ostendorf-cloud/solobill/internal/problem"
)

// api answers the operations of the contract. A rule that refuses is returned as an error, which
// responseError writes.
type api struct{ *server }

var _ gen.StrictServerInterface = (*api)(nil)

// run binds a check to a context, for a transaction of db.
func (s *server) run(ctx context.Context, check business.Check) func(*sqlcgen.Queries) error {
	return func(q *sqlcgen.Queries) error { return check(ctx, q) }
}

func optional(s string) *string {
	if s == "" {
		return nil
	}
	return &s
}

func value(s *string) string {
	if s == nil {
		return ""
	}
	return *s
}

const badPage = "The limit needs to be 1 to 200, and the cursor the one of the page before"

func intOf(v *int32) *int {
	if v == nil {
		return nil
	}
	n := int(*v)
	return &n
}

func pageOf(limit *gen.Limit, cursor *gen.Cursor) (page.Request, error) {
	p, err := page.Parse(intOf(limit), cursor)
	if err != nil {
		return p, problem.New(http.StatusBadRequest, problem.InvalidRequest, badPage)
	}
	return p, nil
}

// newestFirst is the cursor of a list that goes from the newest to the oldest.
func newestFirst(p page.Request) uuid.UUID {
	if p.Cursor == uuid.Nil {
		return uuid.Max
	}
	return p.Cursor
}

func body[T any](b *T) (T, error) {
	if b == nil {
		var zero T
		return zero, problem.New(http.StatusBadRequest, problem.InvalidRequest, "The request has no body")
	}
	return *b, nil
}

// may is the check that the signed-in person has the role need.
func may(ctx context.Context, businessID uuid.UUID, need business.Role) business.Check {
	return business.Allow(businessID, userFrom(ctx).ID, need)
}

// GetMe implements gen.StrictServerInterface.
func (a *api) GetMe(ctx context.Context, _ gen.GetMeRequestObject) (gen.GetMeResponseObject, error) {
	u := userFrom(ctx)
	needs, err := a.Auth.DeletionNeedsConfirmedEmail(ctx, u.ID)
	if err != nil {
		return nil, err
	}
	return gen.GetMe200JSONResponse{DeletionNeedsConfirmedEmail: needs, Id: u.ID, Email: u.Email, Name: u.Name, CanCreateBusinesses: a.Auth.Allowed(u.Email)}, nil
}

func (a *api) GetDeletionImpact(ctx context.Context, _ gen.GetDeletionImpactRequestObject) (gen.GetDeletionImpactResponseObject, error) {
	rows, err := auth.DeletionImpact(ctx, sqlcgen.New(a.Pool), userFrom(ctx).ID)
	if err != nil {
		return nil, fmt.Errorf("read the deletion impact: %w", err)
	}
	items := make([]gen.DeletionBusiness, len(rows))
	for i, b := range rows {
		items[i] = gen.DeletionBusiness{Id: b.BusinessID, Name: b.Name, Effect: gen.DeletionBusinessEffect(b.Effect)}
	}
	return gen.GetDeletionImpact200JSONResponse{Businesses: items}, nil
}

func businessOf(v business.View) gen.Business {
	f := v.Fields
	return gen.Business{
		Id: v.ID, Role: gen.BusinessRole(v.Role), CurrentVatRegime: gen.BusinessCurrentVatRegime(v.CurrentRegime),
		LegalName: f.LegalName, Street: f.Street, Line2: f.Line2, PostalCode: f.PostalCode, City: f.City,
		CountryCode: f.CountryCode, TaxNumber: f.TaxNumber, VatId: f.VATID, KleinunternehmerId: f.KleinunternehmerID,
		BankName: f.BankName, Iban: f.IBAN, Bic: f.BIC, Email: f.Email, Phone: f.Phone, Website: f.Website,
		FooterText: f.FooterText, DefaultLanguage: gen.BusinessDefaultLanguage(f.DefaultLanguage),
		InvoiceNumberFormat: f.InvoiceNumberFormat,
		QuoteNumberFormat:   f.QuoteNumberFormat,
		LogoSha256:          v.LogoSHA256,
		Owner:               &f.Owner, ContactName: f.ContactName,
	}
}

func businessFields(b gen.BusinessInput) business.Fields {
	f := business.Fields{
		LegalName: b.LegalName, Street: value(b.Street), Line2: value(b.Line2), PostalCode: value(b.PostalCode),
		City: value(b.City), CountryCode: value(b.CountryCode), TaxNumber: value(b.TaxNumber), VATID: value(b.VatId),
		KleinunternehmerID: value(b.KleinunternehmerId), BankName: value(b.BankName), IBAN: value(b.Iban),
		BIC: value(b.Bic), Email: value(b.Email), Phone: value(b.Phone), Website: value(b.Website),
		FooterText: value(b.FooterText), InvoiceNumberFormat: value(b.InvoiceNumberFormat),
		QuoteNumberFormat: value(b.QuoteNumberFormat), Owner: value(b.Owner), ContactName: value(b.ContactName),
	}
	if b.DefaultLanguage != nil {
		f.DefaultLanguage = string(*b.DefaultLanguage)
	}
	return f
}

// ListBusinesses implements gen.StrictServerInterface.
func (a *api) ListBusinesses(ctx context.Context, req gen.ListBusinessesRequestObject) (gen.ListBusinessesResponseObject, error) {
	p, err := pageOf(req.Params.Limit, req.Params.Cursor)
	if err != nil {
		return nil, err
	}
	found, err := a.businesses.List(ctx, userFrom(ctx).ID, p.Cursor, p.Rows())
	if err != nil {
		return nil, err
	}
	found, next := page.Cut(p, found, func(v business.View) uuid.UUID { return v.ID })
	items := make([]gen.Business, len(found))
	for i, v := range found {
		items[i] = businessOf(v)
	}
	return gen.ListBusinesses200JSONResponse{Items: items, NextCursor: next}, nil
}

// CreateBusiness implements gen.StrictServerInterface.
func (a *api) CreateBusiness(ctx context.Context, req gen.CreateBusinessRequestObject) (gen.CreateBusinessResponseObject, error) {
	u := userFrom(ctx)
	if !a.Auth.Allowed(u.Email) {
		return nil, problem.New(http.StatusForbidden, problem.Forbidden, "You may not create a business")
	}
	b, err := body(req.Body)
	if err != nil {
		return nil, err
	}
	input := gen.BusinessInput{
		LegalName: b.LegalName, Street: b.Street, Line2: b.Line2, PostalCode: b.PostalCode, City: b.City,
		CountryCode: b.CountryCode, TaxNumber: b.TaxNumber, VatId: b.VatId, KleinunternehmerId: b.KleinunternehmerId,
		BankName: b.BankName, Iban: b.Iban, Bic: b.Bic, Email: b.Email, Phone: b.Phone, Website: b.Website,
		FooterText: b.FooterText, InvoiceNumberFormat: b.InvoiceNumberFormat,
		QuoteNumberFormat: b.QuoteNumberFormat, Owner: b.Owner, ContactName: b.ContactName,
		DefaultLanguage: (*gen.BusinessInputDefaultLanguage)(b.DefaultLanguage),
	}
	var period *business.Period
	if b.VatRegimePeriod != nil {
		p := periodInput(*b.VatRegimePeriod)
		period = &p
	}
	v, err := a.businesses.Create(ctx, u.ID, businessFields(input), period)
	if err != nil {
		return nil, err
	}
	return gen.CreateBusiness201JSONResponse(businessOf(v)), nil
}

// GetBusiness implements gen.StrictServerInterface.
func (a *api) GetBusiness(ctx context.Context, req gen.GetBusinessRequestObject) (gen.GetBusinessResponseObject, error) {
	v, err := a.businesses.Get(ctx, req.BusinessId, userFrom(ctx).ID)
	if err != nil {
		return nil, err
	}
	return gen.GetBusiness200JSONResponse(businessOf(v)), nil
}

// UpdateBusiness implements gen.StrictServerInterface.
func (a *api) UpdateBusiness(ctx context.Context, req gen.UpdateBusinessRequestObject) (gen.UpdateBusinessResponseObject, error) {
	b, err := body(req.Body)
	if err != nil {
		return nil, err
	}
	v, err := a.businesses.Update(ctx, req.BusinessId, userFrom(ctx).ID, businessFields(b))
	if err != nil {
		return nil, err
	}
	return gen.UpdateBusiness200JSONResponse(businessOf(v)), nil
}

func memberOf(p business.Person) gen.Member {
	return gen.Member{UserId: p.UserID, Email: p.Email, Name: p.Name, Role: gen.MemberRole(p.Role)}
}

// ListMembers implements gen.StrictServerInterface.
func (a *api) ListMembers(ctx context.Context, req gen.ListMembersRequestObject) (gen.ListMembersResponseObject, error) {
	p, err := pageOf(req.Params.Limit, req.Params.Cursor)
	if err != nil {
		return nil, err
	}
	found, err := a.businesses.Members(ctx, req.BusinessId, userFrom(ctx).ID, p.Cursor, p.Rows())
	if err != nil {
		return nil, err
	}
	found, next := page.Cut(p, found, func(m business.Person) uuid.UUID { return m.MembershipID })
	items := make([]gen.Member, len(found))
	for i, m := range found {
		items[i] = memberOf(m)
	}
	return gen.ListMembers200JSONResponse{Items: items, NextCursor: next}, nil
}

// UpdateMember implements gen.StrictServerInterface.
func (a *api) UpdateMember(ctx context.Context, req gen.UpdateMemberRequestObject) (gen.UpdateMemberResponseObject, error) {
	b, err := body(req.Body)
	if err != nil {
		return nil, err
	}
	m, err := a.businesses.SetRole(ctx, req.BusinessId, userFrom(ctx).ID, req.UserId, business.Role(b.Role))
	if err != nil {
		return nil, err
	}
	return gen.UpdateMember200JSONResponse(memberOf(m)), nil
}

// RemoveMember implements gen.StrictServerInterface.
func (a *api) RemoveMember(ctx context.Context, req gen.RemoveMemberRequestObject) (gen.RemoveMemberResponseObject, error) {
	if err := a.businesses.Remove(ctx, req.BusinessId, userFrom(ctx).ID, req.UserId); err != nil {
		return nil, err
	}
	return gen.RemoveMember204Response{}, nil
}

func invitationOf(i business.Invitation) gen.Invitation {
	return gen.Invitation{Id: i.ID, Email: i.Email, Role: gen.InvitationRole(i.Role), CreatedAt: i.CreatedAt.UTC()}
}

// ListInvitations implements gen.StrictServerInterface.
func (a *api) ListInvitations(ctx context.Context, req gen.ListInvitationsRequestObject) (gen.ListInvitationsResponseObject, error) {
	p, err := pageOf(req.Params.Limit, req.Params.Cursor)
	if err != nil {
		return nil, err
	}
	found, err := a.businesses.Invitations(ctx, req.BusinessId, userFrom(ctx).ID, p.Cursor, p.Rows())
	if err != nil {
		return nil, err
	}
	found, next := page.Cut(p, found, func(i business.Invitation) uuid.UUID { return i.ID })
	items := make([]gen.Invitation, len(found))
	for i, v := range found {
		items[i] = invitationOf(v)
	}
	return gen.ListInvitations200JSONResponse{Items: items, NextCursor: next}, nil
}

// CreateInvitation implements gen.StrictServerInterface.
func (a *api) CreateInvitation(ctx context.Context, req gen.CreateInvitationRequestObject) (gen.CreateInvitationResponseObject, error) {
	b, err := body(req.Body)
	if err != nil {
		return nil, err
	}
	i, err := a.businesses.Invite(ctx, req.BusinessId, userFrom(ctx).ID, string(b.Email), business.Role(b.Role))
	if err != nil {
		return nil, err
	}
	return gen.CreateInvitation201JSONResponse(invitationOf(i)), nil
}

// RevokeInvitation implements gen.StrictServerInterface.
func (a *api) RevokeInvitation(ctx context.Context, req gen.RevokeInvitationRequestObject) (gen.RevokeInvitationResponseObject, error) {
	if err := a.businesses.Revoke(ctx, req.BusinessId, userFrom(ctx).ID, req.InvitationId); err != nil {
		return nil, err
	}
	return gen.RevokeInvitation204Response{}, nil
}

func periodInput(b gen.VatRegimePeriodInput) business.Period {
	return business.Period{ValidFrom: b.ValidFrom.Time, Regime: string(b.Regime), SupersedesID: b.SupersedesId, Note: value(b.Note)}
}

func periodOf(p business.Period) gen.VatRegimePeriod {
	return gen.VatRegimePeriod{
		Id: p.ID, ValidFrom: openapi_types.Date{Time: p.ValidFrom}, Regime: gen.VatRegimePeriodRegime(p.Regime),
		SupersedesId: p.SupersedesID, Superseded: p.Superseded, Note: p.Note, CreatedAt: p.CreatedAt.UTC(),
	}
}

// ListVatRegimePeriods implements gen.StrictServerInterface.
func (a *api) ListVatRegimePeriods(ctx context.Context, req gen.ListVatRegimePeriodsRequestObject) (gen.ListVatRegimePeriodsResponseObject, error) {
	p, err := pageOf(req.Params.Limit, req.Params.Cursor)
	if err != nil {
		return nil, err
	}
	found, err := a.businesses.Periods(ctx, req.BusinessId, userFrom(ctx).ID, newestFirst(p), p.Rows())
	if err != nil {
		return nil, err
	}
	found, next := page.Cut(p, found, func(v business.Period) uuid.UUID { return v.ID })
	items := make([]gen.VatRegimePeriod, len(found))
	for i, v := range found {
		items[i] = periodOf(v)
	}
	return gen.ListVatRegimePeriods200JSONResponse{Items: items, NextCursor: next}, nil
}

// CreateVatRegimePeriod implements gen.StrictServerInterface.
func (a *api) CreateVatRegimePeriod(ctx context.Context, req gen.CreateVatRegimePeriodRequestObject) (gen.CreateVatRegimePeriodResponseObject, error) {
	b, err := body(req.Body)
	if err != nil {
		return nil, err
	}
	p, err := a.businesses.AddPeriod(ctx, req.BusinessId, userFrom(ctx).ID, periodInput(b))
	if err != nil {
		return nil, err
	}
	return gen.CreateVatRegimePeriod201JSONResponse(periodOf(p)), nil
}

func seriesOf(s business.Series) gen.NumberSeries {
	return gen.NumberSeries{Year: s.Year, LastNumber: s.LastNumber, IssuedCount: s.IssuedCount, NextNumber: s.NextNumber}
}

// ListNumberSeries implements gen.StrictServerInterface. Its cursor is a year.
func (a *api) ListNumberSeries(ctx context.Context, req gen.ListNumberSeriesRequestObject) (gen.ListNumberSeriesResponseObject, error) {
	p, err := page.Parse(intOf(req.Params.Limit), nil)
	before := int64(9999)
	if err == nil && value(req.Params.Cursor) != "" {
		before, err = strconv.ParseInt(value(req.Params.Cursor), 10, 32)
	}
	if err != nil {
		return nil, problem.New(http.StatusBadRequest, problem.InvalidRequest, badPage)
	}
	found, err := a.businesses.NumberSeries(ctx, req.BusinessId, userFrom(ctx).ID, int32(before), p.Rows())
	if err != nil {
		return nil, err
	}
	next := ""
	if len(found) > p.Limit {
		found = found[:p.Limit]
		next = strconv.Itoa(int(found[len(found)-1].Year))
	}
	items := make([]gen.NumberSeries, len(found))
	for i, s := range found {
		items[i] = seriesOf(s)
	}
	return gen.ListNumberSeries200JSONResponse{Items: items, NextCursor: next}, nil
}

// SetNumberSeries implements gen.StrictServerInterface.
func (a *api) SetNumberSeries(ctx context.Context, req gen.SetNumberSeriesRequestObject) (gen.SetNumberSeriesResponseObject, error) {
	b, err := body(req.Body)
	if err != nil {
		return nil, err
	}
	s, err := a.businesses.SetLastNumber(ctx, req.BusinessId, userFrom(ctx).ID, req.Year, b.LastNumber)
	if err != nil {
		return nil, err
	}
	return gen.SetNumberSeries200JSONResponse(seriesOf(s)), nil
}

func customerOf(v customer.View) gen.Customer {
	f := v.Fields
	return gen.Customer{
		Id: v.ID, Archived: v.Archived, Name: f.Name, NameLine2: f.NameLine2, Street: f.Street, PostalCode: f.PostalCode,
		City: f.City, CountryCode: f.CountryCode, Email: f.Email, VatId: f.VATID, Language: gen.CustomerLanguage(f.Language),
		PaymentTermId: f.PaymentTermID, BuyerReference: f.BuyerReference,
	}
}

func customerFields(b gen.CustomerInput) customer.Fields {
	f := customer.Fields{
		Name: b.Name, NameLine2: value(b.NameLine2), Street: value(b.Street), PostalCode: value(b.PostalCode),
		City: value(b.City), CountryCode: value(b.CountryCode), Email: value(b.Email), VATID: value(b.VatId),
		PaymentTermID: b.PaymentTermId, BuyerReference: value(b.BuyerReference),
	}
	if b.Language != nil {
		f.Language = string(*b.Language)
	}
	return f
}

// ListCustomers implements gen.StrictServerInterface.
func (a *api) ListCustomers(ctx context.Context, req gen.ListCustomersRequestObject) (gen.ListCustomersResponseObject, error) {
	p, err := pageOf(req.Params.Limit, req.Params.Cursor)
	if err != nil {
		return nil, err
	}
	found, err := a.customers.List(ctx, req.BusinessId, userFrom(ctx).ID, newestFirst(p), p.Rows(), business.ReadOnly)
	if err != nil {
		return nil, err
	}
	found, next := page.Cut(p, found, func(v customer.View) uuid.UUID { return v.ID })
	items := make([]gen.Customer, len(found))
	for i, v := range found {
		items[i] = customerOf(v)
	}
	return gen.ListCustomers200JSONResponse{Items: items, NextCursor: next}, nil
}

// CreateCustomer implements gen.StrictServerInterface.
func (a *api) CreateCustomer(ctx context.Context, req gen.CreateCustomerRequestObject) (gen.CreateCustomerResponseObject, error) {
	b, err := body(req.Body)
	if err != nil {
		return nil, err
	}
	v, err := a.customers.Create(ctx, req.BusinessId, userFrom(ctx).ID, customerFields(b))
	if err != nil {
		return nil, err
	}
	return gen.CreateCustomer201JSONResponse(customerOf(v)), nil
}

// GetCustomer implements gen.StrictServerInterface.
func (a *api) GetCustomer(ctx context.Context, req gen.GetCustomerRequestObject) (gen.GetCustomerResponseObject, error) {
	v, err := a.customers.Get(ctx, req.BusinessId, userFrom(ctx).ID, req.CustomerId, business.ReadOnly)
	if err != nil {
		return nil, err
	}
	return gen.GetCustomer200JSONResponse(customerOf(v)), nil
}

// UpdateCustomer implements gen.StrictServerInterface.
func (a *api) UpdateCustomer(ctx context.Context, req gen.UpdateCustomerRequestObject) (gen.UpdateCustomerResponseObject, error) {
	b, err := body(req.Body)
	if err != nil {
		return nil, err
	}
	v, err := a.customers.Update(ctx, req.BusinessId, userFrom(ctx).ID, req.CustomerId, customerFields(b))
	if err != nil {
		return nil, err
	}
	return gen.UpdateCustomer200JSONResponse(customerOf(v)), nil
}

// ArchiveCustomer implements gen.StrictServerInterface.
func (a *api) ArchiveCustomer(ctx context.Context, req gen.ArchiveCustomerRequestObject) (gen.ArchiveCustomerResponseObject, error) {
	v, err := a.customers.SetArchived(ctx, req.BusinessId, userFrom(ctx).ID, req.CustomerId, true)
	if err != nil {
		return nil, err
	}
	return gen.ArchiveCustomer200JSONResponse(customerOf(v)), nil
}

// UnarchiveCustomer implements gen.StrictServerInterface.
func (a *api) UnarchiveCustomer(ctx context.Context, req gen.UnarchiveCustomerRequestObject) (gen.UnarchiveCustomerResponseObject, error) {
	v, err := a.customers.SetArchived(ctx, req.BusinessId, userFrom(ctx).ID, req.CustomerId, false)
	if err != nil {
		return nil, err
	}
	return gen.UnarchiveCustomer200JSONResponse(customerOf(v)), nil
}

func dateOf(t *time.Time) *openapi_types.Date {
	if t == nil {
		return nil
	}
	return &openapi_types.Date{Time: *t}
}

func day(d *openapi_types.Date) *time.Time {
	if d == nil {
		return nil
	}
	return &d.Time
}

func linesOf(v invoice.View) []gen.Line {
	lines := make([]gen.Line, len(v.Draft.Lines))
	for i, l := range v.Draft.Lines {
		lines[i] = gen.Line{
			Position: int32(i) + 1, Description: l.Description, QuantityThousandths: l.QuantityThousandths, //nolint:gosec // A line of a document.
			Unit: gen.LineUnit(l.Unit), UnitPriceCents: l.UnitPriceCents, VatRatePermyriad: l.VATRatePermyriad,
			NetCents: v.LineNetCents[i], Discount: discountOf(l.Discount),
		}
	}
	return lines
}

func discountOf(d docpayload.Discount) *gen.Discount {
	if (d == docpayload.Discount{}) {
		return nil
	}
	return &gen.Discount{PercentPermyriad: d.PercentPermyriad, AmountCents: d.AmountCents}
}

func discountFrom(d *gen.Discount) docpayload.Discount {
	if d == nil {
		return docpayload.Discount{}
	}
	return docpayload.Discount{PercentPermyriad: d.PercentPermyriad, AmountCents: d.AmountCents}
}

func totalsOf(t docpayload.Totals) gen.Totals {
	vat := make([]gen.VatTotal, len(t.VAT))
	for i, b := range t.VAT {
		vat[i] = gen.VatTotal{RatePermyriad: b.RatePermyriad, NetCents: b.NetCents, VatCents: b.VATCents}
	}
	return gen.Totals{
		NetCents: t.NetTotalCents, DiscountCents: t.DocumentDiscountCents, NetAfterDiscountCents: t.NetAfterDocumentDiscountCents,
		Vat: vat, VatCents: t.VATTotalCents, GrossCents: t.GrandTotalCents,
	}
}

func referenceOf(r invoice.Reference) gen.DocumentReference {
	return gen.DocumentReference{Id: r.ID, Number: r.Number, IssueDate: dateOf(r.IssueDate)}
}

func optionalReference(r *invoice.Reference) *gen.DocumentReference {
	if r == nil {
		return nil
	}
	out := referenceOf(*r)
	return &out
}

func invoiceOf(v invoice.View) gen.Invoice {
	d := v.Draft
	history := []gen.HistoricalPayment{}
	for _, h := range v.HistoricalPayments {
		history = append(history, gen.HistoricalPayment{Date: *dateOf(&h.PaymentDate), AmountCents: h.AmountCents})
	}
	out := gen.Invoice{
		HistoricalPayments: &history,
		Id:                 v.ID, Type: gen.InvoiceType(v.Type), Cancellation: v.Cancellation, Imported: v.Imported, State: gen.InvoiceState(v.State),
		Revision: v.Revision, VatRegime: gen.InvoiceVatRegime(v.VATRegime), Number: v.Number, IssueDate: dateOf(v.IssueDate),
		CustomerId: d.CustomerID, CustomerName: v.CustomerName, Language: gen.InvoiceLanguage(d.Language),
		ServiceDateFrom: dateOf(d.ServiceDateFrom), ServiceDateTo: dateOf(d.ServiceDateTo), DueDate: dateOf(d.DueDate),
		PaymentTemplate: &d.PaymentTemplate,
		PaymentDays:     d.PaymentDays, PaymentTermId: d.PaymentTermID,
		PaymentDate:         dateOf(d.PaymentDate),
		CashAccountId:       d.CashAccountID,
		PaymentDateOverride: &d.PaymentDateOverride,
		PaymentTextOverride: &d.PaymentTextOverride,
		PaymentTerms:        d.PaymentTerms,
		Notes:               d.Notes, Introduction: &d.Introduction, Subject: &d.Subject, CustomerReference: d.CustomerReference,
		Lines:    linesOf(v),
		Discount: discountOf(d.Discount), Totals: totalsOf(v.Totals), Corrects: optionalReference(v.Corrects),
		SupersededBy: optionalReference(v.SupersededBy), SourceQuote: optionalReference(v.SourceQuote),
		Settlement: settlementOf(v.Settlement), EInvoice: formatsOf(v.EInvoice),
		TaxCase: gen.InvoiceTaxCase(d.TaxCase), TaxExemptionReason: d.TaxExemptionReason, BuyerReference: d.BuyerReference,
	}
	if v.SaveRegime != "" {
		out.SaveVatRegime = (*gen.InvoiceSaveVatRegime)(&v.SaveRegime)
	}
	return out
}

func quoteOf(v invoice.View) gen.Quote {
	d := v.Draft
	invoices := make([]gen.DocumentReference, len(v.Invoices))
	for i, r := range v.Invoices {
		invoices[i] = referenceOf(r)
	}
	lines := make([]gen.QuoteLine, len(d.Lines))
	for i, l := range linesOf(v) {
		lines[i] = gen.QuoteLine{Position: l.Position, Description: l.Description, QuantityThousandths: l.QuantityThousandths, Unit: gen.QuoteLineUnit(l.Unit), UnitPriceCents: l.UnitPriceCents, VatRatePermyriad: l.VatRatePermyriad, NetCents: l.NetCents, Discount: quoteDiscount(d.Lines[i].Discount, d.Lines[i].DiscountReason)}
	}
	out := gen.Quote{
		Imported: &v.Imported, ImportedQuoteStatus: v.ImportedQuoteStatus,
		Id: v.ID, State: gen.QuoteState(v.State), Revision: v.Revision, VatRegime: gen.QuoteVatRegime(v.VATRegime),
		Number: v.Number, IssueDate: dateOf(v.IssueDate), ValidUntil: dateOf(d.ValidUntil), CustomerId: d.CustomerID,
		CustomerName: v.CustomerName, Language: gen.QuoteLanguage(d.Language), Notes: d.Notes,
		Subject: &d.Subject, Introduction: &d.Introduction, CustomerReference: d.CustomerReference, Lines: lines, Discount: quoteDiscount(d.Discount, d.DiscountReason), Totals: totalsOf(v.Totals),
		Invoices: invoices, TaxCase: gen.QuoteTaxCase(d.TaxCase), TaxExemptionReason: d.TaxExemptionReason,
	}
	if v.SaveRegime != "" {
		out.SaveVatRegime = (*gen.QuoteSaveVatRegime)(&v.SaveRegime)
	}
	return out
}

func entered(lines []gen.LineInput) []invoice.Line {
	out := make([]invoice.Line, len(lines))
	for i, l := range lines {
		out[i] = invoice.Line{
			Description: l.Description, QuantityThousandths: l.QuantityThousandths, Unit: string(l.Unit),
			UnitPriceCents: l.UnitPriceCents, VATRatePermyriad: l.VatRatePermyriad, Discount: discountFrom(l.Discount),
		}
	}
	return out
}

func draftOf(b gen.InvoiceInput) invoice.Draft {
	d := invoice.Draft{
		CustomerID: b.CustomerId, ServiceDateFrom: day(b.ServiceDateFrom), ServiceDateTo: day(b.ServiceDateTo),
		DueDate: day(b.DueDate),
		Choice: invoice.Choice{
			PaymentTermID: b.PaymentTermId, CashAccountID: b.CashAccountId,
			PaymentDate:         day(b.PaymentDate),
			PaymentTextOverride: b.PaymentTextOverride != nil && *b.PaymentTextOverride,
			PaymentDateOverride: b.PaymentDateOverride != nil && *b.PaymentDateOverride,
			Reselect:            b.ReselectTerm != nil && *b.ReselectTerm,
		},
		PaymentTerms: value(b.PaymentTerms),
		Notes:        value(b.Notes),
		Introduction: value(b.Introduction), KeepIntroduction: b.Introduction == nil,
		Subject: value(b.Subject), CustomerReference: value(b.CustomerReference), Lines: entered(b.Lines), Discount: discountFrom(b.Discount),
	}
	if b.Language != nil {
		d.Language = string(*b.Language)
	}
	taxFields(&d, b.TaxCase, b.TaxExemptionReason, b.BuyerReference)
	return d
}

func quoteDiscount(d docpayload.Discount, reason *string) *gen.QuoteDiscount {
	if (d == docpayload.Discount{}) {
		return nil
	}
	return &gen.QuoteDiscount{PercentPermyriad: d.PercentPermyriad, AmountCents: d.AmountCents, Reason: reason}
}

func readDiscount(path string, d *gen.QuoteDiscount, required bool) (docpayload.Discount, *string, error) {
	var out docpayload.Discount
	if d == nil {
		return out, nil, nil
	}
	if (d.AmountCents == nil) == (d.PercentPermyriad == nil) {
		return out, nil, problem.Invalid(path, "supply a percentage or an amount")
	}
	out.AmountCents, out.PercentPermyriad = d.AmountCents, d.PercentPermyriad
	if d.Reason == nil && !required {
		return out, nil, nil
	}
	reason := strings.TrimSpace(value(d.Reason))
	if reason == "" {
		return out, nil, problem.Invalid(path+".reason", "give a discount reason")
	}
	if err := problem.Text(path+".reason", reason, 1000); err != nil {
		return out, nil, err
	}
	return out, &reason, nil
}

func quoteDraftOf(b gen.QuoteInput, required bool) (invoice.Draft, error) {
	if b.Lines == nil {
		return invoice.Draft{}, problem.Invalid("lines", "supply an array")
	}
	d := invoice.Draft{
		CustomerID: b.CustomerId, ValidUntil: day(b.ValidUntil), Notes: value(b.Notes),
		Introduction: value(b.Introduction), KeepIntroduction: b.Introduction == nil,
		Subject: value(b.Subject), CustomerReference: value(b.CustomerReference), Lines: make([]invoice.Line, len(b.Lines)),
	}
	var err error
	d.Discount, d.DiscountReason, err = readDiscount("discount", b.Discount, required)
	if err != nil {
		return d, err
	}
	for i, l := range b.Lines {
		discount, reason, err := readDiscount(fmt.Sprintf("lines[%d].discount", i), l.Discount, required)
		if err != nil {
			return d, err
		}
		d.Lines[i] = invoice.Line{Description: l.Description, QuantityThousandths: l.QuantityThousandths, Unit: string(l.Unit), UnitPriceCents: l.UnitPriceCents, VATRatePermyriad: l.VatRatePermyriad, Discount: discount, DiscountReason: reason}
	}
	if b.Language != nil {
		d.Language = string(*b.Language)
	}
	taxFields(&d, b.TaxCase, b.TaxExemptionReason, nil)
	return d, nil
}

// ListInvoices implements gen.StrictServerInterface.
func (a *api) ListInvoices(ctx context.Context, req gen.ListInvoicesRequestObject) (gen.ListInvoicesResponseObject, error) {
	p, err := pageOf(req.Params.Limit, req.Params.Cursor)
	if err != nil {
		return nil, err
	}
	found, err := a.invoices.List(ctx, req.BusinessId, newestFirst(p), p.Rows(), may(ctx, req.BusinessId, business.ReadOnly))
	if err != nil {
		return nil, err
	}
	found, next := page.Cut(p, found, func(v invoice.Summary) uuid.UUID { return v.ID })
	items := make([]gen.InvoiceSummary, len(found))
	for i, v := range found {
		items[i] = gen.InvoiceSummary{
			Id: v.ID, Type: gen.InvoiceSummaryType(v.Type), Cancellation: v.Cancellation, Superseded: v.Superseded, Imported: v.Imported, State: gen.InvoiceSummaryState(v.State), Number: v.Number, CustomerId: v.CustomerID,
			CustomerName: v.CustomerName, IssueDate: dateOf(v.IssueDate), GrossCents: v.GrossCents, CreatedAt: v.CreatedAt.UTC(),
			Settlement: settlementOf(v.Settlement), Subject: v.Subject, DueDate: dateOf(v.DueDate), UpdatedAt: v.UpdatedAt.UTC(),
			SuggestedTransactionId: v.SuggestedTransactionID,
		}
	}
	return gen.ListInvoices200JSONResponse{Items: items, NextCursor: next}, nil
}

// CreateInvoice implements gen.StrictServerInterface.
func (a *api) CreateInvoice(ctx context.Context, req gen.CreateInvoiceRequestObject) (gen.CreateInvoiceResponseObject, error) {
	b, err := body(req.Body)
	if err != nil {
		return nil, err
	}
	v, err := a.invoices.Create(ctx, req.BusinessId, userFrom(ctx).ID, draftOf(b), may(ctx, req.BusinessId, business.Member))
	if err != nil {
		return nil, err
	}
	return gen.CreateInvoice201JSONResponse(invoiceOf(v)), nil
}

// GetInvoice implements gen.StrictServerInterface.
func (a *api) GetInvoice(ctx context.Context, req gen.GetInvoiceRequestObject) (gen.GetInvoiceResponseObject, error) {
	v, err := a.invoices.Get(ctx, req.BusinessId, req.InvoiceId, may(ctx, req.BusinessId, business.ReadOnly))
	if err != nil {
		return nil, err
	}
	return gen.GetInvoice200JSONResponse(invoiceOf(v)), nil
}

// UpdateInvoice implements gen.StrictServerInterface.
func (a *api) UpdateInvoice(ctx context.Context, req gen.UpdateInvoiceRequestObject) (gen.UpdateInvoiceResponseObject, error) {
	b, err := body(req.Body)
	if err != nil {
		return nil, err
	}
	d := draftOf(gen.InvoiceInput{
		CustomerId: b.CustomerId, ServiceDateFrom: b.ServiceDateFrom, ServiceDateTo: b.ServiceDateTo, DueDate: b.DueDate,
		Subject: b.Subject, PaymentTermId: b.PaymentTermId,
		PaymentDate:         b.PaymentDate,
		CashAccountId:       b.CashAccountId,
		PaymentDateOverride: b.PaymentDateOverride,
		PaymentTextOverride: b.PaymentTextOverride,
		ReselectTerm:        b.ReselectTerm,
		PaymentTerms:        b.PaymentTerms,
		Notes:               b.Notes, Introduction: b.Introduction, CustomerReference: b.CustomerReference,
		Lines:    b.Lines,
		Discount: b.Discount,
		Language: (*gen.InvoiceInputLanguage)(b.Language),
		TaxCase:  (*gen.InvoiceInputTaxCase)(b.TaxCase), TaxExemptionReason: b.TaxExemptionReason,
		BuyerReference: b.BuyerReference,
	})
	v, err := a.invoices.Update(ctx, req.BusinessId, userFrom(ctx).ID, req.InvoiceId, b.Revision, d, may(ctx, req.BusinessId, business.Member))
	if err != nil {
		return nil, err
	}
	return gen.UpdateInvoice200JSONResponse(invoiceOf(v)), nil
}

// DeleteInvoice implements gen.StrictServerInterface.
func (a *api) DeleteInvoice(ctx context.Context, req gen.DeleteInvoiceRequestObject) (gen.DeleteInvoiceResponseObject, error) {
	err := a.invoices.Delete(ctx, req.BusinessId, userFrom(ctx).ID, req.InvoiceId, may(ctx, req.BusinessId, business.Member))
	if err != nil {
		return nil, err
	}
	return gen.DeleteInvoice204Response{}, nil
}

// IssueInvoice implements gen.StrictServerInterface.
func (a *api) IssueInvoice(ctx context.Context, req gen.IssueInvoiceRequestObject) (gen.IssueInvoiceResponseObject, error) {
	b, err := body(req.Body)
	if err != nil {
		return nil, err
	}
	v, err := a.invoices.Issue(ctx, req.BusinessId, userFrom(ctx).ID, req.InvoiceId, b.Revision, may(ctx, req.BusinessId, business.Member))
	if err != nil {
		return nil, err
	}
	return gen.IssueInvoice200JSONResponse(invoiceOf(v)), nil
}

// GetInvoicePdf implements gen.StrictServerInterface.
func (a *api) GetInvoicePdf(ctx context.Context, req gen.GetInvoicePdfRequestObject) (gen.GetInvoicePdfResponseObject, error) {
	f, err := a.invoices.PDF(ctx, req.BusinessId, userFrom(ctx).ID, req.InvoiceId, may(ctx, req.BusinessId, business.ReadOnly))
	if err != nil {
		return nil, err
	}
	disposition := mime.FormatMediaType("attachment", map[string]string{"filename": f.Name})
	return gen.GetInvoicePdf200ApplicationpdfResponse{
		Body: bytes.NewReader(f.Content), ContentLength: int64(len(f.Content)),
		Headers: gen.GetInvoicePdf200ResponseHeaders{ContentDisposition: &disposition},
	}, nil
}

func termsOf(terms business.TermList) gen.PaymentTerms {
	out := gen.PaymentTerms{Items: make([]gen.PaymentTerm, len(terms.Items)), Revision: terms.Revision}
	for i, t := range terms.Items {
		out.Items[i] = gen.PaymentTerm{Id: t.ID, Name: t.Name, TextDe: t.TextDe, TextEn: t.TextEn, Kind: gen.PaymentTermKind(t.Kind), Days: t.Days, IsDefault: t.Default}
	}
	return out
}

func (a *api) GetPaymentTerms(ctx context.Context, req gen.GetPaymentTermsRequestObject) (gen.GetPaymentTermsResponseObject, error) {
	terms, err := a.businesses.Terms(ctx, req.BusinessId, userFrom(ctx).ID)
	if err != nil {
		return nil, err
	}
	return gen.GetPaymentTerms200JSONResponse(termsOf(terms)), nil
}

func (a *api) PutPaymentTerms(ctx context.Context, req gen.PutPaymentTermsRequestObject) (gen.PutPaymentTermsResponseObject, error) {
	b, err := body(req.Body)
	if err != nil {
		return nil, err
	}
	terms := make([]business.Term, len(b.Items))
	for i, t := range b.Items {
		terms[i] = business.Term{ID: t.Id, Name: t.Name, TextDe: t.TextDe, TextEn: t.TextEn, Kind: string(t.Kind), Days: t.Days, Default: t.IsDefault}
	}
	saved, err := a.businesses.ReplaceTerms(ctx, req.BusinessId, userFrom(ctx).ID, business.TermsChange{Items: terms, ExpectedRevision: b.ExpectedRevision, RemovedIDs: b.RemovedIds})
	if err != nil {
		return nil, err
	}
	return gen.PutPaymentTerms200JSONResponse(termsOf(saved)), nil
}
