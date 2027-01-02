// SPDX-License-Identifier: Elastic-2.0

package httpserver_test

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/ostendorf-cloud/solobill/internal/business"
	"github.com/ostendorf-cloud/solobill/internal/db"
	"github.com/ostendorf-cloud/solobill/internal/db/sqlcgen"

	"github.com/google/uuid"

	"github.com/ostendorf-cloud/solobill/internal/api/gen"
	"github.com/ostendorf-cloud/solobill/internal/auth"
)

type operation struct {
	method, path string
	// need is the lowest role that may call it, empty when no business is involved.
	need string
	body any
}

// operations are all of the contract. {b} is the business, {x} any other ID.
var operations = map[string]operation{
	"GetDeletionImpact":         {"GET", "/v1/accounts/current/deletion-impact", "", nil},
	"GetMe":                     {"GET", "/v1/me", "", nil},
	"ListBusinesses":            {"GET", "/v1/businesses", "", nil},
	"CreateBusiness":            {"POST", "/v1/businesses", "", object{"legal_name": "New"}},
	"GetBusiness":               {"GET", "/v1/businesses/{b}", "read_only", nil},
	"GetOverview":               {"GET", "/v1/businesses/{b}/overview", "read_only", nil},
	"GetPaymentTerms":           {"GET", "/v1/businesses/{b}/payment-terms", "read_only", nil},
	"PutPaymentTerms":           {"PUT", "/v1/businesses/{b}/payment-terms", "owner", object{"items": []object{{"name": "Cash", "text_de": "Bar", "text_en": "Cash", "kind": "paid", "is_default": true}}}},
	"UpdateBusiness":            {"PUT", "/v1/businesses/{b}", "owner", object{"legal_name": "New name"}},
	"ListMembers":               {"GET", "/v1/businesses/{b}/members", "read_only", nil},
	"UpdateMember":              {"PUT", "/v1/businesses/{b}/members/{x}", "owner", object{"role": "member"}},
	"RemoveMember":              {"DELETE", "/v1/businesses/{b}/members/{x}", "owner", nil},
	"ListInvitations":           {"GET", "/v1/businesses/{b}/invitations", "read_only", nil},
	"CreateInvitation":          {"POST", "/v1/businesses/{b}/invitations", "owner", object{"email": "new@example.com", "role": "member"}},
	"RevokeInvitation":          {"POST", "/v1/businesses/{b}/invitations/{x}/revoke", "owner", nil},
	"ListVatRegimePeriods":      {"GET", "/v1/businesses/{b}/vat-regime-periods", "read_only", nil},
	"CreateVatRegimePeriod":     {"POST", "/v1/businesses/{b}/vat-regime-periods", "owner", object{"valid_from": "2030-01-01", "regime": "standard"}},
	"ListNumberSeries":          {"GET", "/v1/businesses/{b}/number-series", "read_only", nil},
	"SetNumberSeries":           {"PUT", "/v1/businesses/{b}/number-series/2030", "owner", object{"last_number": 9}},
	"ListCustomers":             {"GET", "/v1/businesses/{b}/customers", "read_only", nil},
	"CreateCustomer":            {"POST", "/v1/businesses/{b}/customers", "member", object{"name": "New"}},
	"GetCustomer":               {"GET", "/v1/businesses/{b}/customers/{x}", "read_only", nil},
	"UpdateCustomer":            {"PUT", "/v1/businesses/{b}/customers/{x}", "member", object{"name": "New"}},
	"ArchiveCustomer":           {"POST", "/v1/businesses/{b}/customers/{x}/archive", "member", nil},
	"UnarchiveCustomer":         {"POST", "/v1/businesses/{b}/customers/{x}/unarchive", "member", nil},
	"ListInvoices":              {"GET", "/v1/businesses/{b}/invoices", "read_only", nil},
	"CreateInvoice":             {"POST", "/v1/businesses/{b}/invoices", "member", object{"customer_id": uuid.Nil, "lines": []object{}}},
	"GetInvoice":                {"GET", "/v1/businesses/{b}/invoices/{x}", "read_only", nil},
	"UpdateInvoice":             {"PUT", "/v1/businesses/{b}/invoices/{x}", "member", object{"customer_id": uuid.Nil, "lines": []object{}, "revision": 1}},
	"DeleteInvoice":             {"DELETE", "/v1/businesses/{b}/invoices/{x}", "member", nil},
	"IssueInvoice":              {"POST", "/v1/businesses/{b}/invoices/{x}/issue", "member", object{"revision": 1}},
	"PreviewInvoicePdf":         {"POST", "/v1/businesses/{b}/invoices/preview", "member", object{"input": object{"customer_id": uuid.Nil, "lines": []object{}}}},
	"GetInvoicePdf":             {"GET", "/v1/businesses/{b}/invoices/{x}/pdf", "read_only", nil},
	"GetInvoiceXrechnung":       {"GET", "/v1/businesses/{b}/invoices/{x}/xrechnung", "read_only", nil},
	"CorrectInvoice":            {"POST", "/v1/businesses/{b}/invoices/{x}/correct", "member", nil},
	"CancelInvoice":             {"POST", "/v1/businesses/{b}/invoices/{x}/cancel", "member", nil},
	"ListQuotes":                {"GET", "/v1/businesses/{b}/quotes", "read_only", nil},
	"CreateQuote":               {"POST", "/v1/businesses/{b}/quotes", "member", object{"customer_id": uuid.Nil, "lines": []object{}}},
	"GetQuote":                  {"GET", "/v1/businesses/{b}/quotes/{x}", "read_only", nil},
	"UpdateQuote":               {"PUT", "/v1/businesses/{b}/quotes/{x}", "member", object{"customer_id": uuid.Nil, "lines": []object{}, "revision": 1}},
	"DeleteQuote":               {"DELETE", "/v1/businesses/{b}/quotes/{x}", "member", nil},
	"IssueQuote":                {"POST", "/v1/businesses/{b}/quotes/{x}/issue", "member", object{"revision": 1}},
	"PreviewQuotePdf":           {"POST", "/v1/businesses/{b}/quotes/preview", "member", object{"input": object{"customer_id": uuid.Nil, "lines": []object{}}}},
	"GetQuotePdf":               {"GET", "/v1/businesses/{b}/quotes/{x}/pdf", "read_only", nil},
	"ConvertQuote":              {"POST", "/v1/businesses/{b}/quotes/{x}/convert", "member", nil},
	"ListMoneyAccounts":         {"GET", "/v1/businesses/{b}/money-accounts", "read_only", nil},
	"CreateMoneyAccount":        {"POST", "/v1/businesses/{b}/money-accounts", "owner", object{"type": "bank", "name": "New"}},
	"UpdateMoneyAccount":        {"PUT", "/v1/businesses/{b}/money-accounts/{x}", "owner", object{"type": "bank", "name": "New"}},
	"ArchiveMoneyAccount":       {"POST", "/v1/businesses/{b}/money-accounts/{x}/archive", "owner", nil},
	"UnarchiveMoneyAccount":     {"POST", "/v1/businesses/{b}/money-accounts/{x}/unarchive", "owner", nil},
	"ListPayments":              {"GET", "/v1/businesses/{b}/invoices/{x}/payments", "read_only", nil},
	"RecordPayment":             {"POST", "/v1/businesses/{b}/invoices/{x}/payments", "member", object{"amount_cents": 1, "payment_date": "2026-01-02", "money_account_id": uuid.Nil}},
	"ListWriteOffs":             {"GET", "/v1/businesses/{b}/invoices/{x}/write-offs", "read_only", nil},
	"WriteOffInvoice":           {"POST", "/v1/businesses/{b}/invoices/{x}/write-offs", "member", object{"amount_cents": 1, "reason": "r"}},
	"ReverseWriteOff":           {"POST", "/v1/businesses/{b}/write-offs/{x}/reverse", "member", nil},
	"ListOtherIncome":           {"GET", "/v1/businesses/{b}/other-income", "read_only", nil},
	"RecordOtherIncome":         {"POST", "/v1/businesses/{b}/other-income", "member", object{"description": "d", "category": "vat_refund", "vat_rate_permyriad": 0, "gross_cents": 1, "payment_date": "2026-01-02", "money_account_id": uuid.Nil}},
	"GetBooking":                {"GET", "/v1/businesses/{b}/bookings/{x}", "read_only", nil},
	"SetBookingReceipt":         {"PUT", "/v1/businesses/{b}/bookings/{x}/receipt", "member", object{"receipt_id": nil}},
	"ReverseBooking":            {"POST", "/v1/businesses/{b}/bookings/{x}/reverse", "member", nil},
	"GetFileStore":              {"GET", "/v1/file-store", "", nil},
	"ListReceipts":              {"GET", "/v1/businesses/{b}/receipts", "read_only", nil},
	"UploadReceipt":             {"POST", "/v1/businesses/{b}/receipts", "member", upload{name: "r.pdf", content: []byte("%PDF-1.7")}},
	"GetReceipt":                {"GET", "/v1/businesses/{b}/receipts/{x}", "read_only", nil},
	"GetReceiptContent":         {"GET", "/v1/businesses/{b}/receipts/{x}/content", "read_only", nil},
	"GetReceiptEInvoice":        {"GET", "/v1/businesses/{b}/receipts/{x}/e-invoice", "read_only", nil},
	"ListExpenses":              {"GET", "/v1/businesses/{b}/expenses", "read_only", nil},
	"RecordExpense":             {"POST", "/v1/businesses/{b}/expenses", "member", object{"description": "d", "payment_date": "2026-01-02", "money_account_id": uuid.Nil, "receipt_id": uuid.Nil, "lines": []object{{"category": "goods", "vat_rate_permyriad": 0, "gross_cents": 1}}}},
	"ListAssets":                {"GET", "/v1/businesses/{b}/assets", "read_only", nil},
	"CreateAsset":               {"POST", "/v1/businesses/{b}/assets", "member", object{"name": "n", "asset_group": "vehicle", "method": "linear", "acquired_on": "2025-01-02", "useful_life_months": 12, "opening": object{"cost_cents": 1, "opening_year": 2026, "opening_value_cents": 0}}},
	"GetAsset":                  {"GET", "/v1/businesses/{b}/assets/{x}", "read_only", nil},
	"ReverseAsset":              {"POST", "/v1/businesses/{b}/assets/{x}/reverse", "member", nil},
	"DisposeAsset":              {"POST", "/v1/businesses/{b}/assets/{x}/dispose", "member", object{"kind": "loss", "disposed_on": "2026-01-02"}},
	"ReverseAssetDisposal":      {"POST", "/v1/businesses/{b}/assets/{x}/reverse-disposal", "member", nil},
	"ListAssetPurchases":        {"GET", "/v1/businesses/{b}/asset-purchases", "read_only", nil},
	"GetDepreciation":           {"GET", "/v1/businesses/{b}/depreciation/2026", "read_only", nil},
	"GetLogo":                   {"GET", "/v1/businesses/{b}/logo", "read_only", nil},
	"SetLogo":                   {"PUT", "/v1/businesses/{b}/logo", "owner", upload{name: "l.png", content: []byte("no image")}},
	"DeleteLogo":                {"DELETE", "/v1/businesses/{b}/logo", "owner", nil},
	"GetIncomeSurplusStatement": {"GET", "/v1/businesses/{b}/tax-years/2025/income-surplus-statement", "read_only", nil},
	"GetAssetSchedule":          {"GET", "/v1/businesses/{b}/tax-years/2025/asset-schedule", "read_only", nil},
	"ListTaxYearEntries":        {"GET", "/v1/businesses/{b}/tax-years/2025/entries?category=goods", "read_only", nil},
	"ListTurnOfYearEntries":     {"GET", "/v1/businesses/{b}/tax-years/2025/turn-of-year-entries", "read_only", nil},
	"AssignTaxYear":             {"POST", "/v1/businesses/{b}/bookings/{x}/assign-tax-year", "member", object{"tax_year": 2025}},
	"ListManualAmounts":         {"GET", "/v1/businesses/{b}/tax-years/2025/manual-amounts", "read_only", nil},
	"RecordManualAmount":        {"POST", "/v1/businesses/{b}/tax-years/2030/manual-amounts", "member", object{"key": "commute_costs", "amount_cents": 1, "note": "n"}},
	"CheckTaxYear":              {"GET", "/v1/businesses/{b}/tax-years/2025/closing-check", "read_only", nil},
	"ListTaxYearClosings":       {"GET", "/v1/businesses/{b}/tax-years/2025/closings", "read_only", nil},
	"CloseTaxYear":              {"POST", "/v1/businesses/{b}/tax-years/2025/close", "owner", object{"figures_sha256": "00"}},
	"ReopenTaxYear":             {"POST", "/v1/businesses/{b}/tax-years/2025/reopen", "owner", object{"reason": "r"}},
	"ExportBusiness":            {"GET", "/v1/businesses/{b}/export", "read_only", nil},
	"ImportBankFile":            {"POST", "/v1/businesses/{b}/money-accounts/{x}/bank-imports", "member", upload{name: "b.csv", content: []byte("a,b")}},
	"ListBankImports":           {"GET", "/v1/businesses/{b}/bank-imports", "read_only", nil},
	"GetDataImportTemplate":     {"GET", "/v1/data-import-template", "", nil},
	"PreviewPdfImport":          {"POST", "/v1/businesses/{b}/data-imports/pdfs/preview", "owner", reviewedPDF{pdf: []byte("x")}},
	"CheckPdfImport":            {"POST", "/v1/businesses/{b}/data-imports/pdfs/check", "owner", reviewedPDF{pdf: []byte("x")}},
	"CommitPdfImport":           {"POST", "/v1/businesses/{b}/data-imports/pdfs/commit", "owner", reviewedPDF{pdf: []byte("x")}},
	"CheckDataImport":           {"POST", "/v1/businesses/{b}/data-imports/check", "owner", upload{name: "b.zip", content: []byte("x")}},
	"ImportData":                {"POST", "/v1/businesses/{b}/data-imports", "owner", upload{name: "b.zip", content: []byte("x")}},
	"ListDataImports":           {"GET", "/v1/businesses/{b}/data-imports", "read_only", nil},
	"GetFiledFigures":           {"GET", "/v1/businesses/{b}/tax-years/2025/filed-figures", "read_only", nil},
	"RecordFiledFigures":        {"POST", "/v1/businesses/{b}/tax-years/2025/filed-figures", "member", object{"amounts": []object{}}},
	"ListBankTransactions":      {"GET", "/v1/businesses/{b}/bank-transactions", "read_only", nil},
	"GetBankTransaction":        {"GET", "/v1/businesses/{b}/bank-transactions/{x}", "read_only", nil},
	"MarkBankTransaction":       {"POST", "/v1/businesses/{b}/bank-transactions/{x}/mark", "member", object{"mark": "private"}},
	"MatchBooking":              {"POST", "/v1/businesses/{b}/bookings/{x}/match", "member", object{"bank_transaction_id": uuid.Nil}},
	"UnmatchBooking":            {"POST", "/v1/businesses/{b}/bookings/{x}/unmatch", "member", nil},
	"GetBankApplication":        {"GET", "/v1/businesses/{b}/bank-application", "read_only", nil},
	"AddBankApplication":        {"POST", "/v1/businesses/{b}/bank-application", "owner", object{"application_id": "a", "private_key": "k"}},
	"RemoveBankApplication":     {"DELETE", "/v1/businesses/{b}/bank-application", "owner", nil},
	"ListBanks":                 {"GET", "/v1/businesses/{b}/banks?country=DE", "owner", nil},
	"ListBankConnections":       {"GET", "/v1/businesses/{b}/bank-connections", "read_only", nil},
	"AddBankConnection":         {"POST", "/v1/businesses/{b}/bank-connections", "owner", object{"bank_name": "Bank", "country": "DE", "psu_type": "business"}},
	"RemoveBankConnection":      {"DELETE", "/v1/businesses/{b}/bank-connections/{x}", "owner", nil},
	"AuthorizeBankConnection":   {"POST", "/v1/businesses/{b}/bank-connections/{x}/authorize", "owner", object{"locale": "en-US"}},
	"AssignBankAccounts":        {"PUT", "/v1/businesses/{b}/bank-connections/{x}/accounts", "owner", object{"accounts": []object{}}},
	"SyncBankConnection":        {"POST", "/v1/businesses/{b}/bank-connections/{x}/sync", "member", nil},
	"GetMailSettings":           {"GET", "/v1/businesses/{b}/mail-settings", "owner", nil},
	"TestMailSettings":          {"POST", "/v1/businesses/{b}/mail-settings/test", "owner", nil},
	"PutMailSettings":           {"PUT", "/v1/businesses/{b}/mail-settings", "owner", gen.MailSetup{}},
	"GetMailTemplate":           {"GET", "/v1/businesses/{b}/mail-templates/invoice/de-DE", "owner", nil},
	"PutMailTemplate":           {"PUT", "/v1/businesses/{b}/mail-templates/invoice/de-DE", "owner", object{}},
	"PreviewMailTemplate":       {"POST", "/v1/businesses/{b}/mail-templates/invoice/de-DE/preview", "owner", object{}},
	"PreviewInvoiceMail":        {"GET", "/v1/businesses/{b}/invoices/{x}/mail-preview", "member", nil},
	"ListInvoiceMail":           {"GET", "/v1/businesses/{b}/invoices/{x}/mail-attempts", "member", nil},
	"SendInvoiceMail":           {"POST", "/v1/businesses/{b}/invoices/{x}/mail-attempts", "member", gen.MailSubmission{}},
	"PreviewQuoteMail":          {"GET", "/v1/businesses/{b}/quotes/{x}/mail-preview", "member", nil},
	"ListQuoteMail":             {"GET", "/v1/businesses/{b}/quotes/{x}/mail-attempts", "member", nil},
	"SendQuoteMail":             {"POST", "/v1/businesses/{b}/quotes/{x}/mail-attempts", "member", gen.MailSubmission{}},
	"GetPushConfig":             {"GET", "/v1/push/config", "", nil},
	"CreatePushSubscription":    {"POST", "/v1/push/subscriptions", "", object{"endpoint": "https://push.example.com/1", "keys": object{"p256dh": "p", "auth": "a"}, "locale": "de-DE"}},
	"DeletePushSubscription":    {"DELETE", "/v1/push/subscriptions/{x}", "", nil},
}

func TestEveryOperationIsListed(t *testing.T) {
	contract := reflect.TypeFor[gen.StrictServerInterface]()
	if contract.NumMethod() != len(operations) {
		t.Errorf("the contract has %d operations, the test knows %d", contract.NumMethod(), len(operations))
	}
	for method := range contract.Methods() {
		if _, ok := operations[method.Name]; !ok {
			t.Errorf("%s is not tested", method.Name)
		}
	}
}

func path(o operation, business string) string {
	return strings.NewReplacer("{b}", business, "{x}", uuid.Must(uuid.NewV7()).String()).Replace(o.path)
}

func TestEveryRouteNeedsASessionAndTheOrigin(t *testing.T) {
	f := newFixture(t)
	owner := f.person(ada).shop()
	all := map[string]operation{"ExportAccount": {"GET", "/v1/accounts/current/export", "", nil}}
	for name, o := range operations {
		all[name] = o
	}
	for name, o := range all {
		p := path(o, owner.id)
		if w := f.do(request{method: o.method, path: p, body: o.body, origin: appURL}); w.Code != http.StatusUnauthorized {
			t.Errorf("%s without a session = %d", name, w.Code)
		}
		w := f.do(request{method: o.method, path: p, body: o.body, origin: "https://evil.example.com", cookies: owner.cookies})
		if w.Code != http.StatusForbidden {
			t.Errorf("%s from another origin = %d", name, w.Code)
		}
		if o.method != http.MethodGet {
			w := f.do(request{method: o.method, path: p, body: o.body, cookies: owner.cookies})
			if w.Code != http.StatusForbidden {
				t.Errorf("%s without an origin = %d", name, w.Code)
			}
			w = f.do(request{method: o.method, path: p, body: o.body, origin: appURL, cookies: owner.cookies, csrf: strings.Repeat("x", 43)})
			if w.Code != http.StatusForbidden {
				t.Errorf("%s without the token of the session = %d", name, w.Code)
			}
		}
	}
}

// join invites a person and signs them in.
func (s shop) join(email, role string) person {
	s.f.t.Helper()
	call[gen.Invitation](s.person, http.MethodPost, s.base+"/invitations", object{"email": email, "role": role}, http.StatusCreated)
	return s.f.person(email)
}

func TestRoles(t *testing.T) {
	f := newFixture(t)
	owner := f.person(ada).shop()
	rank := map[string]int{"read_only": 1, "member": 2, "owner": 3}
	people := map[string]person{
		"owner":     owner.person,
		"member":    owner.join("member@example.com", "member"),
		"read_only": owner.join("reader@example.com", "read_only"),
		"":          f.person(bob), // belongs to no business
	}
	for name, o := range operations {
		if o.need == "" {
			continue
		}
		for role, p := range people {
			w := p.do(o.method, path(o, owner.id), o.body)
			switch {
			case role == "" && w.Code != http.StatusNotFound:
				t.Errorf("%s as a stranger = %d %s, want 404", name, w.Code, w.Body)
			case role != "" && rank[role] < rank[o.need] && w.Code != http.StatusForbidden:
				t.Errorf("%s as %s = %d %s, want 403", name, role, w.Code, w.Body)
			case role != "" && rank[role] >= rank[o.need] && (w.Code == http.StatusForbidden || w.Code == http.StatusUnauthorized || w.Code >= 500):
				t.Errorf("%s as %s = %d %s, want it allowed", name, role, w.Code, w.Body)
			}
		}
	}
	// Only an allowed address creates a business.
	refused(people["member"], http.MethodPost, "/v1/businesses", object{"legal_name": "x"}, http.StatusForbidden, gen.Forbidden)
}

func TestARecordOfAnotherBusinessDoesNotExist(t *testing.T) {
	f := newFixture(t)
	mine := f.person(ada).shop()
	theirs := f.person(bob).shop()
	invoice := theirs.issue(theirs.draft(0))
	quote := theirs.issueQuote(theirs.quote())
	cancellation := theirs.follow(invoice, "cancel")
	for _, p := range []string{
		"/customers/" + theirs.customer, "/invoices/" + invoice.Id.String(), "/invoices/" + invoice.Id.String() + "/pdf",
		"/invoices/" + cancellation.Id.String(), "/quotes/" + quote.Id.String(), "/quotes/" + quote.Id.String() + "/pdf",
	} {
		refused(mine.person, http.MethodGet, mine.base+p, nil, http.StatusNotFound, gen.NotFound)
	}
	for _, p := range []string{
		"/invoices/" + invoice.Id.String() + "/correct", "/invoices/" + invoice.Id.String() + "/cancel",
		"/quotes/" + quote.Id.String() + "/convert",
	} {
		refused(mine.person, http.MethodPost, mine.base+p, nil, http.StatusNotFound, gen.NotFound)
	}
	for _, p := range []string{"/invoices", "/quotes"} {
		if list := call[gen.InvoiceList](mine.person, http.MethodGet, mine.base+p, nil, http.StatusOK); len(list.Items) != 0 {
			t.Errorf("%s shows %+v", p, list.Items)
		}
	}
	refused(mine.person, http.MethodPost, mine.base+"/invoices", object{"customer_id": theirs.customer, "lines": []object{}},
		http.StatusBadRequest, gen.InvalidRequest)
}

func TestSignInAndMembers(t *testing.T) {
	f := newFixture(t)
	for name, claims := range map[string]map[string]any{
		"an address nobody let in":       {"email": "stranger@example.com"},
		"an unverified address":          {"email_verified": false},
		"an address without the flag":    {"email_verified": nil},
		"a flag that is another text":    {"email_verified": "yes"},
		"no address":                     {"email": ""},
		"an identity without a subject":  {"sub": ""},
		"an address in another spelling": {"Email": ada},
	} {
		if cookies, w := f.signIn(ada, claims); cookies != nil || w.Code < 400 || strings.Contains(w.Body.String(), ada) {
			t.Errorf("%s: %v, %d %s", name, cookies, w.Code, w.Body)
		}
	}
	// Some providers send the flag as text.
	if cookies, w := f.signIn(ada, map[string]any{"email_verified": "true"}); cookies == nil {
		t.Errorf("the flag as text: %d %s", w.Code, w.Body)
	}

	owner := f.person(ada).shop()
	guest := owner.join("guest@example.com", "member")
	me := call[gen.Me](guest, http.MethodGet, "/v1/me", nil, http.StatusOK)
	if me.CanCreateBusinesses {
		t.Error("a guest may create a business")
	}
	adaID := call[gen.Me](owner.person, http.MethodGet, "/v1/me", nil, http.StatusOK).Id.String()
	refused(owner.person, http.MethodPut, owner.base+"/members/"+adaID, object{"role": "member"}, http.StatusConflict, gen.LastOwner)
	refused(owner.person, http.MethodDelete, owner.base+"/members/"+adaID, nil, http.StatusConflict, gen.LastOwner)
	refused(owner.person, http.MethodPost, owner.base+"/invitations", object{"email": "Guest@example.com", "role": "owner"},
		http.StatusConflict, gen.AlreadyMember)

	// Without a business and off the list the session ends at once.
	call[struct{}](owner.person, http.MethodDelete, owner.base+"/members/"+me.Id.String(), nil, http.StatusNoContent)
	refused(guest, http.MethodGet, "/v1/me", nil, http.StatusUnauthorized, gen.Unauthenticated)
	if w := guest.do(http.MethodGet, "/v1/sessions/current", nil); w.Code != http.StatusUnauthorized {
		t.Errorf("the removed member still has a session: %d", w.Code)
	}
	if cookies, _ := f.signIn("guest@example.com", nil); cookies != nil {
		t.Error("the removed member signs in again")
	}

	call[struct{}](owner.person, http.MethodDelete, "/v1/sessions/current", nil, http.StatusNoContent)
	refused(owner.person, http.MethodGet, "/v1/me", nil, http.StatusUnauthorized, gen.Unauthenticated)
}

func TestSignInIsRateLimited(t *testing.T) {
	f := newFixture(t)
	start := request{method: http.MethodPost, path: "/v1/sessions/oidc/start", origin: appURL, body: object{"provider": auth.ProviderID, "redirect": true}}
	last := 0
	for range 31 {
		last = f.do(start).Code
	}
	if last != http.StatusTooManyRequests {
		t.Errorf("the 31st sign-in of one address = %d", last)
	}
	start.client = "192.0.2.9"
	if other := f.do(start).Code; other != http.StatusOK {
		t.Errorf("another address = %d", other)
	}
}

func TestAnInvitationNeverLowersARole(t *testing.T) {
	f := newFixture(t)
	owner := f.person(ada).shop()
	const other = "carol@example.com"
	call[gen.Invitation](owner.person, http.MethodPost, owner.base+"/invitations",
		object{"email": other, "role": "read_only"}, http.StatusCreated)
	// The provider now gives the account of the only owner the invited address.
	cookies, w := f.signIn(other, map[string]any{"sub": "sub-" + ada})
	if cookies == nil {
		t.Fatalf("did not sign in: %d %s", w.Code, w.Body)
	}
	members := call[gen.MemberList](person{f, cookies}, http.MethodGet, owner.base+"/members", nil, http.StatusOK)
	if len(members.Items) != 1 || members.Items[0].Role != "owner" {
		t.Errorf("members = %+v", members.Items)
	}
}

func (s shop) key() (string, string) {
	return s.token("quote-handover")
}

func (s shop) token(scope string) (string, string) {
	s.f.t.Helper()
	w := s.do(http.MethodPost, keysPath, object{"name": "Casecount", "scope": scope + ":" + s.id})
	var grant struct {
		Key    struct{ ID string }
		Secret string
	}
	if w.Code != http.StatusCreated || json.Unmarshal(w.Body.Bytes(), &grant) != nil || grant.Secret == "" {
		s.f.t.Fatalf("create key = %d", w.Code)
	}
	return grant.Key.ID, grant.Secret
}

func TestHandoverAccess(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	s := f.person(ada).shop()
	id, key := s.key()
	check := func(method, path string, session bool, want int) {
		t.Helper()
		r := httptest.NewRequestWithContext(t.Context(), method, appURL+path, nil)
		r.Header.Set("Authorization", "Bearer "+key)
		if session {
			s.sign(r)
		}
		w := httptest.NewRecorder()
		f.handler.ServeHTTP(w, r)
		if w.Code != want {
			t.Errorf("%s %s = %d, want %d", method, path, w.Code, want)
		}
	}
	path := s.base + "/customers"
	check("GET", path, false, 200)
	check("GET", path+"/"+s.customer, false, 200)
	check("GET", path, true, 401)
	check("GET", s.person.shop().base+"/customers", false, 401)
	check("HEAD", path, false, 401)
	check("POST", path, false, 401)
	check("GET", s.base+"/quotes", false, 401)
	check("POST", s.base+"/quotes/"+uuid.NewString()+"/issue", false, 401)
	check("POST", s.base+"/quotes/preview", false, 401)
	check("POST", s.base+"/invoices/preview", false, 401)
	check("GET", keysPath, true, 401)
	other := s.join("other@example.com", "owner")
	revoke := keysPath + "/" + id
	if other.do(http.MethodDelete, revoke, nil).Code != http.StatusNoContent {
		t.Error("foreign key disclosed")
	}
	check("GET", path, false, 200)
	if other.do(http.MethodPut, s.base+"/members/"+s.userID(), object{"role": "member"}).Code != http.StatusOK {
		t.Fatal("change owner role")
	}
	check("GET", path, false, 401)
	if got := s.do(http.MethodDelete, revoke, nil).Code; got != http.StatusForbidden {
		t.Errorf("revoke as member = %d", got)
	}
}

var tokenRights = map[string]string{
	"GetDeletionImpact":         "session",
	"GetMe":                     "session",
	"ListBusinesses":            "session",
	"CreateBusiness":            "session",
	"GetBusiness":               "read",
	"GetOverview":               "read",
	"GetPaymentTerms":           "read",
	"PutPaymentTerms":           "session",
	"UpdateBusiness":            "session",
	"ListMembers":               "session",
	"UpdateMember":              "session",
	"RemoveMember":              "session",
	"ListInvitations":           "session",
	"CreateInvitation":          "session",
	"RevokeInvitation":          "session",
	"ListVatRegimePeriods":      "read",
	"CreateVatRegimePeriod":     "session",
	"ListNumberSeries":          "read",
	"SetNumberSeries":           "session",
	"ListCustomers":             "read",
	"CreateCustomer":            "full",
	"GetCustomer":               "read",
	"UpdateCustomer":            "full",
	"ArchiveCustomer":           "full",
	"UnarchiveCustomer":         "full",
	"ListInvoices":              "read",
	"CreateInvoice":             "draft",
	"PreviewInvoicePdf":         "session",
	"PreviewQuotePdf":           "session",
	"GetInvoice":                "read",
	"UpdateInvoice":             "full",
	"DeleteInvoice":             "full",
	"IssueInvoice":              "full",
	"GetInvoicePdf":             "read",
	"GetInvoiceXrechnung":       "read",
	"CorrectInvoice":            "full",
	"CancelInvoice":             "full",
	"ListQuotes":                "read",
	"CreateQuote":               "draft",
	"GetQuote":                  "read",
	"UpdateQuote":               "full",
	"DeleteQuote":               "full",
	"IssueQuote":                "full",
	"GetQuotePdf":               "read",
	"ConvertQuote":              "full",
	"ListMoneyAccounts":         "read",
	"CreateMoneyAccount":        "session",
	"UpdateMoneyAccount":        "session",
	"ArchiveMoneyAccount":       "session",
	"UnarchiveMoneyAccount":     "session",
	"ListPayments":              "read",
	"RecordPayment":             "full",
	"ListWriteOffs":             "read",
	"WriteOffInvoice":           "full",
	"ReverseWriteOff":           "full",
	"ListOtherIncome":           "read",
	"RecordOtherIncome":         "full",
	"GetBooking":                "read",
	"SetBookingReceipt":         "full",
	"ReverseBooking":            "full",
	"GetFileStore":              "session",
	"ListReceipts":              "read",
	"UploadReceipt":             "full",
	"GetReceipt":                "read",
	"GetReceiptContent":         "read",
	"GetReceiptEInvoice":        "read",
	"ListExpenses":              "read",
	"RecordExpense":             "full",
	"ListAssets":                "read",
	"CreateAsset":               "full",
	"GetAsset":                  "read",
	"ReverseAsset":              "full",
	"DisposeAsset":              "full",
	"ReverseAssetDisposal":      "full",
	"ListAssetPurchases":        "read",
	"GetDepreciation":           "read",
	"GetLogo":                   "read",
	"SetLogo":                   "session",
	"DeleteLogo":                "session",
	"GetIncomeSurplusStatement": "read",
	"GetAssetSchedule":          "read",
	"ListTaxYearEntries":        "read",
	"ListTurnOfYearEntries":     "read",
	"AssignTaxYear":             "full",
	"ListManualAmounts":         "read",
	"RecordManualAmount":        "full",
	"CheckTaxYear":              "read",
	"ListTaxYearClosings":       "read",
	"CloseTaxYear":              "session",
	"ReopenTaxYear":             "session",
	"ExportBusiness":            "session",
	"ImportBankFile":            "full",
	"ListBankImports":           "read",
	"GetDataImportTemplate":     "session",
	"PreviewPdfImport":          "session",
	"CheckPdfImport":            "session",
	"CommitPdfImport":           "session",
	"CheckDataImport":           "session",
	"ImportData":                "session",
	"ListDataImports":           "session",
	"GetFiledFigures":           "read",
	"RecordFiledFigures":        "full",
	"ListBankTransactions":      "read",
	"GetBankTransaction":        "read",
	"MarkBankTransaction":       "full",
	"MatchBooking":              "full",
	"UnmatchBooking":            "full",
	"GetBankApplication":        "session",
	"AddBankApplication":        "session",
	"RemoveBankApplication":     "session",
	"ListBanks":                 "session",
	"ListBankConnections":       "session",
	"AddBankConnection":         "session",
	"RemoveBankConnection":      "session",
	"AuthorizeBankConnection":   "session",
	"AssignBankAccounts":        "session",
	"SyncBankConnection":        "session",
	"GetMailSettings":           "session",
	"TestMailSettings":          "session",
	"PutMailSettings":           "session",
	"GetMailTemplate":           "session",
	"PutMailTemplate":           "session",
	"PreviewMailTemplate":       "session",
	"PreviewInvoiceMail":        "full",
	"ListInvoiceMail":           "full",
	"SendInvoiceMail":           "full",
	"PreviewQuoteMail":          "full",
	"ListQuoteMail":             "full",
	"SendQuoteMail":             "full",
	"GetPushConfig":             "session",
	"CreatePushSubscription":    "session",
	"DeletePushSubscription":    "session",
}

func TestTokenContract(t *testing.T) {
	contract, err := os.ReadFile("../../api/openapi.yaml")
	if err != nil {
		t.Fatal(err)
	}
	found := map[string]string{}
	var op string
	for line := range strings.Lines(string(contract)) {
		if id, ok := strings.CutPrefix(strings.TrimSpace(line), "operationId: "); ok {
			op = strings.ToUpper(id[:1]) + id[1:]
		}
		if _, tail, ok := strings.Cut(line, "apiToken: ["); ok {
			found[op], _, _ = strings.Cut(tail, "]")
		}
	}
	if len(tokenRights) != len(operations) {
		t.Error("wrong number of rights")
	}
	for name := range operations {
		want := tokenRights[name]
		switch want {
		case "session":
			want = ""
		case "":
			t.Errorf("missing classification for %s", name)
		}
		if found[name] != want {
			t.Errorf("%s documents %q, want %q", name, found[name], want)
		}
		delete(found, name)
	}
	if len(found) > 0 {
		t.Errorf("extra permissions %v", found)
	}
}

func (s shop) bearer(secret, method, url string, body any, session bool) *httptest.ResponseRecorder {
	s.f.t.Helper()
	data, err := json.Marshal(body)
	if err != nil {
		s.f.t.Fatal(err)
	}
	r := httptest.NewRequestWithContext(s.f.t.Context(), method, appURL+url, strings.NewReader(string(data)))
	r.Header.Set("Authorization", "Bearer "+secret)
	r.Header.Set("Content-Type", "application/json")
	if method == "POST" && url == s.base+"/quotes" {
		r.Header.Set("Idempotency-Key", uuid.NewString())
	}
	if session {
		s.sign(r)
	}
	w := httptest.NewRecorder()
	s.f.handler.ServeHTTP(w, r)
	return w
}

func TestTokenRights(t *testing.T) {
	for level, scope := range []string{"quote-handover", "business-read", "business-draft", "business-full"} {
		t.Run(scope, func(t *testing.T) {
			f := newFixture(t)
			s := f.person(ada).shop()
			id, key := s.token(scope)
			for name, o := range operations {
				allowed := level >= map[string]int{"read": 1, "draft": 2, "full": 3, "session": 4}[tokenRights[name]]
				if level == 0 {
					allowed = name == "ListCustomers" || name == "GetCustomer" || name == "CreateQuote"
				}
				got := s.bearer(key, o.method, path(o, s.id), o.body, false).Code
				if allowed && (got == 401 || got == 403) || !allowed && got != 401 {
					t.Errorf("%s = %d, allowed %t", name, got, allowed)
				}
			}
			customers := s.base + "/customers"
			denied := func(method, url string, session bool) {
				t.Helper()
				if got := s.bearer(key, method, url, nil, session).Code; got != 401 {
					t.Errorf("%s %s = %d", method, url, got)
				}
			}
			denied("GET", "/v1/accounts/current/export", false)
			denied("GET", keysPath, false)
			denied("GET", s.person.shop().base+"/customers", false)
			denied("GET", customers, true)
			denied("HEAD", customers, false)
			if s.do("DELETE", keysPath+"/"+id, nil).Code != 204 {
				t.Fatal("revoke")
			}
			denied("GET", customers, false)
			id, key = s.token(scope)
			other := s.join("other@example.com", "owner")
			if other.do("PUT", s.base+"/members/"+s.userID(), object{"role": "member"}).Code != 200 {
				t.Fatal("demote")
			}
			denied("GET", customers, false)
			if s.do("DELETE", keysPath+"/"+id, nil).Code != 403 {
				t.Error("member revoked a token")
			}
		})
	}
}

func TestTokenExpiry(t *testing.T) {
	f := newFixture(t)
	s := f.person(ada).shop()
	for _, scope := range []string{"unknown:" + s.id, "business-full:" + uuid.NewString(), "business-read:{" + s.id + "}"} {
		if s.do("POST", keysPath, object{"name": "test", "scope": scope}).Code != 403 {
			t.Errorf("accepted %s", scope)
		}
	}
	for _, scope := range []string{"quote-handover", "business-read", "business-draft", "business-full"} {
		input := object{"name": "test", "scope": scope + ":" + s.id, "expires_at": f.clock.Now().Add(time.Minute)}
		var grant struct{ Secret string }
		w := s.do("POST", keysPath, input)
		if w.Code != 201 || json.Unmarshal(w.Body.Bytes(), &grant) != nil {
			t.Fatalf("grant %s = %d", scope, w.Code)
		}
		f.clock.Advance(time.Minute)
		if s.bearer(grant.Secret, "GET", s.base+"/customers", nil, false).Code != 401 {
			t.Errorf("expired %s", scope)
		}
	}
	f.clock.Advance(time.Hour)
	w := s.do("POST", keysPath, object{"name": "test", "scope": "business-full:" + s.id})
	if w.Code != 403 || problemCode(w) != "fresh_authentication_required" {
		t.Error("expected fresh proof")
	}
}

func TestTokenTransaction(t *testing.T) {
	f := newFixture(t)
	s := f.person(ada).shop()
	member := s.join("member@example.com", "member")
	pool, err := pgxpool.New(t.Context(), f.app)
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()
	id := uuid.MustParse(s.id)
	for _, role := range []business.Role{business.ReadOnly, business.Member, business.Owner} {
		for _, user := range []string{member.userID(), s.userID()} {
			allow := business.Allow(id, uuid.MustParse(user), role)
			for _, token := range []bool{false, true} {
				ctx := t.Context()
				if token {
					ctx = business.WithToken(ctx)
				}
				err := db.InBusinessTx(ctx, pool, id, func(q *sqlcgen.Queries) error { return allow(ctx, q) })
				if (err == nil) != (user == s.userID() || !token && role != business.Owner) {
					t.Errorf("token=%t role=%s err=%v", token, role, err)
				}
			}
		}
	}
}
