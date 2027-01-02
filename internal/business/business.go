// SPDX-License-Identifier: Elastic-2.0

// Package business holds the rules of a business: its fields, who belongs to it with which role,
// its VAT periods and its number series.
package business

import (
	"context"
	"encoding/hex"
	"errors"
	"fmt"
	"net/http"
	"regexp"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/ostendorf-cloud/solobill/internal/audit"
	"github.com/ostendorf-cloud/solobill/internal/db"
	"github.com/ostendorf-cloud/solobill/internal/db/sqlcgen"
	"github.com/ostendorf-cloud/solobill/internal/docpayload"
	"github.com/ostendorf-cloud/solobill/internal/numbering"
	"github.com/ostendorf-cloud/solobill/internal/problem"
)

// Role says what a member may do. A higher role may do everything a lower one may.
type Role string

// The roles. read_only reads, member also writes customers and invoices, and owner also changes
// the business, its VAT periods, its number series and its members.
const (
	ReadOnly Role = "read_only"
	Member   Role = "member"
	Owner    Role = "owner"
)

var ranks = map[Role]int{ReadOnly: 1, Member: 2, Owner: 3}

// Allows reports whether a member of role r may do what needs the role need.
func (r Role) Allows(need Role) bool { return ranks[r] >= ranks[need] && ranks[need] > 0 }

// Check says whether a person may do something with a business. It runs in the transaction of
// what it guards, so a role that was just taken away counts.
type Check func(ctx context.Context, q *sqlcgen.Queries) error

type tokenKey struct{}

// WithToken requires current ownership in every transaction made with a business token.
func WithToken(ctx context.Context) context.Context {
	return context.WithValue(ctx, tokenKey{}, true)
}

// Allow is the check that user has at least the role need in the business. A person who does not
// belong to it learns nothing about it.
func Allow(business, user uuid.UUID, need Role) Check {
	return func(ctx context.Context, q *sqlcgen.Queries) error {
		m, err := q.GetMembership(ctx, sqlcgen.GetMembershipParams{BusinessID: business, UserID: user})
		switch {
		case db.IsNoRows(err) || (err == nil && m.RemovedAt != nil):
			return problem.NotFoundError()
		case err != nil:
			return fmt.Errorf("read the membership: %w", err)
		case !Role(m.Role).Allows(need) || (ctx.Value(tokenKey{}) == true && Role(m.Role) != Owner):
			return problem.New(http.StatusForbidden, problem.Forbidden, "Your role does not allow this")
		}
		return nil
	}
}

// Fields are what a person enters about a business.
type Fields struct {
	LegalName, Street, Line2, PostalCode, City, CountryCode string
	TaxNumber, VATID, KleinunternehmerID                    string
	BankName, IBAN, BIC, Email, Phone, Website, FooterText  string
	DefaultLanguage, InvoiceNumberFormat                    string
	// QuoteNumberFormat is the number format of the quotes. Its prefix differs from the one of
	// the invoices.
	QuoteNumberFormat string
	// ContactName is the contact person of an e-invoice, the legal name when it is empty.
	ContactName, Owner string
}

// View is a business as a member sees it.
type View struct {
	ID            uuid.UUID
	Role          Role
	CurrentRegime string
	Fields        Fields
	// LogoSHA256 is the hash of the logo that new documents print, empty without one.
	LogoSHA256 string
}

var countryCode = regexp.MustCompile(`^[A-Z]{2}$`)

// normalize fills the defaults and refuses what breaks a limit.
func (f *Fields) normalize() error {
	f.LegalName = strings.TrimSpace(f.LegalName)
	if f.DefaultLanguage == "" {
		f.DefaultLanguage = docpayload.LanguageGerman
	}
	if f.InvoiceNumberFormat == "" {
		f.InvoiceNumberFormat = numbering.Default
	}
	if f.QuoteNumberFormat == "" {
		f.QuoteNumberFormat = numbering.DefaultQuote(f.InvoiceNumberFormat)
	}
	if f.LegalName == "" {
		return problem.Invalid("legal_name", "a business needs a name")
	}
	if f.CountryCode != "" && !countryCode.MatchString(f.CountryCode) {
		return problem.Invalid("country_code", "two capital letters")
	}
	if f.DefaultLanguage != docpayload.LanguageGerman && f.DefaultLanguage != docpayload.LanguageEnglish {
		return problem.Invalid("default_language", "de-DE or en-US")
	}
	invoices, err := numbering.Parse(f.InvoiceNumberFormat)
	if err != nil {
		return problem.Invalid("invoice_number_format", err.Error())
	}
	quotes, err := numbering.Parse(f.QuoteNumberFormat)
	if err != nil {
		return problem.Invalid("quote_number_format", err.Error())
	}
	if numbering.PrefixesOverlap(invoices, quotes) {
		return problem.Invalid("quote_number_format", "the prefix overlaps the one of the invoice numbers")
	}
	for _, v := range []struct {
		field, value string
		limit        int
	}{
		{"legal_name", f.LegalName, 80},
		{"street", f.Street, 80},
		{"line2", f.Line2, 80},
		{"postal_code", f.PostalCode, 20},
		{"city", f.City, 80},
		{"tax_number", f.TaxNumber, 80},
		{"vat_id", f.VATID, 80},
		{"kleinunternehmer_id", f.KleinunternehmerID, 80},
		{"bank_name", f.BankName, 80},
		{"iban", f.IBAN, 80},
		{"bic", f.BIC, 80},
		{"email", f.Email, 80},
		{"phone", f.Phone, 80},
		{"website", f.Website, 80},
		{"footer_text", f.FooterText, 300},
		{"invoice_number_format", f.InvoiceNumberFormat, 40},
		{"quote_number_format", f.QuoteNumberFormat, 40},
		{"owner", f.Owner, 80},
		{"contact_name", f.ContactName, 80},
	} {
		if err := problem.Text(v.field, v.value, v.limit); err != nil {
			return err
		}
	}
	return nil
}

func fields(b sqlcgen.Business) Fields {
	return Fields{
		LegalName: b.LegalName, Street: b.Street, Line2: b.Line2, PostalCode: b.PostalCode, City: b.City,
		CountryCode: b.CountryCode, TaxNumber: b.TaxNumber, VATID: b.VatID, KleinunternehmerID: b.KleinunternehmerID,
		BankName: b.BankName, IBAN: b.Iban, BIC: b.Bic, Email: b.Email, Phone: b.Phone, Website: b.Website,
		FooterText: b.FooterText, DefaultLanguage: b.DefaultLanguage, InvoiceNumberFormat: b.InvoiceNumberFormat,
		QuoteNumberFormat: b.QuoteNumberFormat, Owner: b.Owner, ContactName: b.ContactName,
	}
}

// audited are the fields by their names in the record of changes.
func (f Fields) audited() map[string]any {
	return map[string]any{
		"legal_name": f.LegalName, "street": f.Street, "line2": f.Line2, "postal_code": f.PostalCode, "city": f.City,
		"country_code": f.CountryCode, "tax_number": f.TaxNumber, "vat_id": f.VATID,
		"kleinunternehmer_id": f.KleinunternehmerID, "bank_name": f.BankName, "iban": f.IBAN, "bic": f.BIC,
		"email": f.Email, "phone": f.Phone, "website": f.Website, "footer_text": f.FooterText,
		"default_language": f.DefaultLanguage, "invoice_number_format": f.InvoiceNumberFormat,
		"quote_number_format": f.QuoteNumberFormat, "owner": f.Owner, "contact_name": f.ContactName,
	}
}

// Service works on businesses.
type Service struct {
	Pool *pgxpool.Pool
	// Today is the calendar day that decides the VAT regime.
	Today func() time.Time
}

// tx runs fn for a business once check has passed.
func (s *Service) tx(ctx context.Context, business uuid.UUID, check Check, fn func(q *sqlcgen.Queries) error) error {
	return db.InBusinessTx(ctx, s.Pool, business, func(q *sqlcgen.Queries) error {
		if err := check(ctx, q); err != nil {
			return err
		}
		return fn(q)
	})
}

// lockedTx is tx with the business locked, which orders writes that depend on each other: the
// number series, the number format and who is an owner.
func (s *Service) lockedTx(ctx context.Context, business uuid.UUID, check Check, fn func(q *sqlcgen.Queries) error) error {
	return db.InBusinessTx(ctx, s.Pool, business, func(q *sqlcgen.Queries) error {
		if _, err := q.LockBusiness(ctx, business); db.IsNoRows(err) {
			return problem.NotFoundError()
		} else if err != nil {
			return fmt.Errorf("lock the business: %w", err)
		}
		if err := check(ctx, q); err != nil {
			return err
		}
		return fn(q)
	})
}

func (s *Service) view(ctx context.Context, q *sqlcgen.Queries, id uuid.UUID, role Role) (View, error) {
	b, err := q.GetBusiness(ctx, id)
	if err != nil {
		return View{}, fmt.Errorf("read the business: %w", err)
	}
	regime, err := q.RegimeOn(ctx, sqlcgen.RegimeOnParams{BusinessID: id, Day: s.Today()})
	if err != nil && !db.IsNoRows(err) {
		return View{}, fmt.Errorf("read the VAT regime: %w", err)
	}
	var logo string
	if b.LogoFileID != nil {
		file, err := q.GetFile(ctx, sqlcgen.GetFileParams{BusinessID: id, ID: *b.LogoFileID})
		if err != nil {
			return View{}, fmt.Errorf("read the logo: %w", err)
		}
		logo = hex.EncodeToString(file.Sha256)
	}
	return View{ID: id, Role: role, CurrentRegime: regime, Fields: fields(b), LogoSHA256: logo}, nil
}

// List returns up to limit businesses of the user after the given one.
func (s *Service) List(ctx context.Context, user, after uuid.UUID, limit int32) ([]View, error) {
	var found []sqlcgen.UserBusinessesRow
	err := db.InTx(ctx, s.Pool, func(q *sqlcgen.Queries) error {
		var err error
		found, err = q.UserBusinesses(ctx, sqlcgen.UserBusinessesParams{UserID: user, After: after, MaxRows: limit})
		return err
	})
	if err != nil {
		return nil, fmt.Errorf("list the businesses: %w", err)
	}
	out := make([]View, len(found))
	for i, f := range found {
		// One transaction for each business: row-level security shows one at a time.
		err := db.InBusinessTx(ctx, s.Pool, f.BusinessID, func(q *sqlcgen.Queries) error {
			var err error
			out[i], err = s.view(ctx, q, f.BusinessID, Role(f.Role))
			return err
		})
		if err != nil {
			return nil, err
		}
	}
	return out, nil
}

// Get reads a business.
func (s *Service) Get(ctx context.Context, business, user uuid.UUID) (View, error) {
	var out View
	err := db.InBusinessTx(ctx, s.Pool, business, func(q *sqlcgen.Queries) error {
		if err := Allow(business, user, ReadOnly)(ctx, q); err != nil {
			return err
		}
		m, err := q.GetMembership(ctx, sqlcgen.GetMembershipParams{BusinessID: business, UserID: user})
		if err != nil {
			return fmt.Errorf("read the membership: %w", err)
		}
		out, err = s.view(ctx, q, business, Role(m.Role))
		return err
	})
	return out, err
}

// Create adds a business with user as its owner, and its first VAT period if one is given.
func (s *Service) Create(ctx context.Context, user uuid.UUID, f Fields, period *Period) (View, error) {
	if err := f.normalize(); err != nil {
		return View{}, err
	}
	if period != nil {
		if period.SupersedesID != nil {
			return View{}, problem.Invalid("vat_regime_period.supersedes_id", "a new business has no period to replace")
		}
		if err := period.check(); err != nil {
			return View{}, err
		}
	}
	id := uuid.Must(uuid.NewV7())
	var out View
	err := db.InBusinessTx(ctx, s.Pool, id, func(q *sqlcgen.Queries) error {
		if err := LockPerson(ctx, q, user); err != nil {
			return err
		}
		err := q.InsertBusiness(ctx, sqlcgen.InsertBusinessParams{
			ID: id, LegalName: f.LegalName, Street: f.Street, Line2: f.Line2, PostalCode: f.PostalCode, City: f.City,
			CountryCode: f.CountryCode, TaxNumber: f.TaxNumber, VatID: f.VATID, KleinunternehmerID: f.KleinunternehmerID,
			BankName: f.BankName, Iban: f.IBAN, Bic: f.BIC, Email: f.Email, Phone: f.Phone, Website: f.Website,
			FooterText: f.FooterText, DefaultLanguage: f.DefaultLanguage, InvoiceNumberFormat: f.InvoiceNumberFormat,
			QuoteNumberFormat: f.QuoteNumberFormat, Owner: f.Owner, ContactName: f.ContactName,
		})
		if err != nil {
			return fmt.Errorf("store the business: %w", err)
		}
		err = q.UpsertMembership(ctx, sqlcgen.UpsertMembershipParams{ID: uuid.Must(uuid.NewV7()), BusinessID: id, UserID: user, Role: string(Owner)})
		if err != nil {
			return fmt.Errorf("store the owner: %w", err)
		}
		err = audit.Record(ctx, q, audit.Event{
			Business: id, Actor: user, Action: "business.created", Entity: "business", EntityID: id,
			Changes: audit.Changed(Fields{}.audited(), f.audited()),
		})
		if err != nil {
			return err
		}
		if period != nil {
			if _, err := addPeriod(ctx, q, id, user, *period); err != nil {
				return err
			}
		}
		out, err = s.view(ctx, q, id, Owner)
		return err
	})
	return out, err
}

// Update replaces the fields of a business. Once an invoice is issued, only the prefix of the
// invoice number format may change, so no new number can equal an old one. The same holds for the
// quote number format once a quote is issued.
func (s *Service) Update(ctx context.Context, business, user uuid.UUID, f Fields) (View, error) {
	if err := f.normalize(); err != nil {
		return View{}, err
	}
	var out View
	err := s.lockedTx(ctx, business, Allow(business, user, Owner), func(q *sqlcgen.Queries) error {
		before, err := q.GetBusiness(ctx, business)
		if err != nil {
			return fmt.Errorf("read the business: %w", err)
		}
		for _, format := range []struct{ documentType, old, next string }{
			{docpayload.TypeInvoice, before.InvoiceNumberFormat, f.InvoiceNumberFormat},
			{docpayload.TypeOffer, before.QuoteNumberFormat, f.QuoteNumberFormat},
		} {
			if format.old == format.next {
				continue
			}
			if err := formatMayChange(ctx, q, business, format.documentType, format.old, format.next); err != nil {
				return err
			}
		}
		err = q.UpdateBusiness(ctx, sqlcgen.UpdateBusinessParams{
			ID: business, LegalName: f.LegalName, Street: f.Street, Line2: f.Line2, PostalCode: f.PostalCode, City: f.City,
			CountryCode: f.CountryCode, TaxNumber: f.TaxNumber, VatID: f.VATID, KleinunternehmerID: f.KleinunternehmerID,
			BankName: f.BankName, Iban: f.IBAN, Bic: f.BIC, Email: f.Email, Phone: f.Phone, Website: f.Website,
			FooterText: f.FooterText, DefaultLanguage: f.DefaultLanguage, InvoiceNumberFormat: f.InvoiceNumberFormat,
			QuoteNumberFormat: f.QuoteNumberFormat, Owner: f.Owner, ContactName: f.ContactName,
		})
		if err != nil {
			return fmt.Errorf("store the business: %w", err)
		}
		err = audit.Record(ctx, q, audit.Event{
			Business: business, Actor: user, Action: "business.updated", Entity: "business", EntityID: business,
			Changes: audit.Changed(fields(before).audited(), f.audited()),
		})
		if err != nil {
			return err
		}
		out, err = s.view(ctx, q, business, Owner)
		return err
	})
	return out, err
}

func formatMayChange(ctx context.Context, q *sqlcgen.Queries, business uuid.UUID, documentType, old, next string) error {
	issued, err := q.HasIssuedDocument(ctx, sqlcgen.HasIssuedDocumentParams{BusinessID: business, Type: documentType})
	if err != nil {
		return fmt.Errorf("look for issued documents: %w", err)
	}
	if !issued {
		return nil
	}
	before, errBefore := numbering.Parse(old)
	after, errAfter := numbering.Parse(next)
	if err := errors.Join(errBefore, errAfter); err != nil {
		return fmt.Errorf("read the number format: %w", err)
	}
	if numbering.ValidateChange(before, after) != nil {
		return problem.New(http.StatusConflict, problem.NumberFormatLocked, "Only the prefix of the number format can change now")
	}
	return nil
}
