// SPDX-License-Identifier: Elastic-2.0

// Package customer holds the rules of the customers of a business.
package customer

import (
	"context"
	"fmt"
	"regexp"
	"strings"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/ostendorf-cloud/solobill/internal/audit"
	"github.com/ostendorf-cloud/solobill/internal/business"
	"github.com/ostendorf-cloud/solobill/internal/db"
	"github.com/ostendorf-cloud/solobill/internal/db/sqlcgen"
	"github.com/ostendorf-cloud/solobill/internal/docpayload"
	"github.com/ostendorf-cloud/solobill/internal/problem"
)

// Fields are what a person enters about a customer.
type Fields struct {
	Name, NameLine2, Street, PostalCode, City, CountryCode, Email, VATID, Language string
	// BuyerReference is the default of the buyer reference of this customer's documents.
	BuyerReference string
	PaymentTermID  *uuid.UUID
}

// View is a customer.
type View struct {
	ID       uuid.UUID
	Archived bool
	Fields   Fields
}

var countryCode = regexp.MustCompile(`^[A-Z]{2}$`)

func (f *Fields) check() error {
	f.Name = strings.TrimSpace(f.Name)
	if f.Name == "" {
		return problem.Invalid("name", "a customer needs a name")
	}
	if f.CountryCode != "" && !countryCode.MatchString(f.CountryCode) {
		return problem.Invalid("country_code", "two capital letters")
	}
	if f.Language != "" && f.Language != docpayload.LanguageGerman && f.Language != docpayload.LanguageEnglish {
		return problem.Invalid("language", "de-DE or en-US")
	}
	for _, v := range []struct {
		field, value string
		limit        int
	}{
		{"name", f.Name, 200},
		{"name_line2", f.NameLine2, 200},
		{"street", f.Street, 200},
		{"postal_code", f.PostalCode, 20},
		{"city", f.City, 200},
		{"email", f.Email, 254},
		{"vat_id", f.VATID, 200},
		{"buyer_reference", f.BuyerReference, 200},
	} {
		if err := problem.Text(v.field, v.value, v.limit); err != nil {
			return err
		}
	}
	return nil
}

func view(r sqlcgen.GetCustomerRow) View {
	return View{ID: r.ID, Archived: r.ArchivedAt != nil, Fields: Fields{
		Name: r.Name, NameLine2: r.NameLine2, Street: r.Street, PostalCode: r.PostalCode, City: r.City,
		CountryCode: r.CountryCode, Email: r.Email, VATID: r.VatID, Language: r.Language, PaymentTermID: r.PaymentTermID, BuyerReference: r.BuyerReference,
	}}
}

// audited are the fields by their names in the record of changes.
func (f Fields) audited() map[string]any {
	return map[string]any{
		"name": f.Name, "name_line2": f.NameLine2, "street": f.Street, "postal_code": f.PostalCode, "city": f.City,
		"country_code": f.CountryCode, "email": f.Email, "vat_id": f.VATID, "language": f.Language,
		"payment_term_id": f.PaymentTermID, "buyer_reference": f.BuyerReference,
	}
}

// Service works on customers.
type Service struct {
	Pool *pgxpool.Pool
}

func (s *Service) tx(ctx context.Context, businessID uuid.UUID, check business.Check, fn func(q *sqlcgen.Queries) error) error {
	return db.InBusinessTx(ctx, s.Pool, businessID, func(q *sqlcgen.Queries) error {
		if err := check(ctx, q); err != nil {
			return err
		}
		return fn(q)
	})
}

func get(ctx context.Context, q *sqlcgen.Queries, businessID, id uuid.UUID) (View, error) {
	r, err := q.GetCustomer(ctx, sqlcgen.GetCustomerParams{BusinessID: businessID, ID: id})
	if db.IsNoRows(err) {
		return View{}, problem.NotFoundError()
	}
	if err != nil {
		return View{}, fmt.Errorf("read the customer: %w", err)
	}
	return view(r), nil
}

// List returns up to limit customers older than before, the newest first.
func (s *Service) List(ctx context.Context, businessID, user, before uuid.UUID, limit int32, need business.Role) ([]View, error) {
	var out []View
	err := s.tx(ctx, businessID, business.Allow(businessID, user, need), func(q *sqlcgen.Queries) error {
		rows, err := q.ListCustomers(ctx, sqlcgen.ListCustomersParams{BusinessID: businessID, Before: before, MaxRows: limit})
		if err != nil {
			return fmt.Errorf("list the customers: %w", err)
		}
		out = make([]View, len(rows))
		for i, r := range rows {
			out[i] = view(sqlcgen.GetCustomerRow(r))
		}
		return nil
	})
	return out, err
}

// Get reads one customer.
func (s *Service) Get(ctx context.Context, businessID, user, id uuid.UUID, need business.Role) (View, error) {
	var out View
	err := s.tx(ctx, businessID, business.Allow(businessID, user, need), func(q *sqlcgen.Queries) error {
		var err error
		out, err = get(ctx, q, businessID, id)
		return err
	})
	return out, err
}

// Create adds a customer. Without a language it has the one of the business.
func (s *Service) Create(ctx context.Context, businessID, user uuid.UUID, f Fields) (View, error) {
	return s.save(ctx, businessID, user, uuid.Nil, f)
}

// Update replaces the fields of a customer. Issued invoices keep what they were issued with.
func (s *Service) Update(ctx context.Context, businessID, user, id uuid.UUID, f Fields) (View, error) {
	return s.save(ctx, businessID, user, id, f)
}

func (s *Service) save(ctx context.Context, businessID, user, id uuid.UUID, f Fields) (View, error) {
	if err := f.prepare(); err != nil {
		return View{}, err
	}
	var out View
	err := s.tx(ctx, businessID, business.Allow(businessID, user, business.Member), func(q *sqlcgen.Queries) error {
		var err error
		out, err = store(ctx, q, businessID, user, id, f)
		return err
	})
	return out, err
}

// prepare checks the fields and fills the country.
func (f *Fields) prepare() error {
	if err := f.check(); err != nil {
		return err
	}
	if f.CountryCode == "" {
		f.CountryCode = "DE"
	}
	return nil
}

// CreateIn is Create inside a transaction of the caller, which has checked the role.
func CreateIn(ctx context.Context, q *sqlcgen.Queries, businessID, user uuid.UUID, f Fields) (View, error) {
	if err := f.prepare(); err != nil {
		return View{}, err
	}
	return store(ctx, q, businessID, user, uuid.Nil, f)
}

func store(ctx context.Context, q *sqlcgen.Queries, businessID, user, id uuid.UUID, f Fields) (View, error) {
	if f.PaymentTermID != nil {
		if _, err := q.LockBusiness(ctx, businessID); err != nil {
			return View{}, fmt.Errorf("lock business: %w", err)
		}
		if _, err := business.ActiveTerm(ctx, q, businessID, f.PaymentTermID); err != nil {
			return View{}, err
		}
	}
	var before View
	if id != uuid.Nil {
		var err error
		if before, err = get(ctx, q, businessID, id); err != nil {
			return View{}, err
		}
	}
	if f.Language == "" {
		b, err := q.GetBusiness(ctx, businessID)
		if err != nil {
			return View{}, fmt.Errorf("read the business: %w", err)
		}
		f.Language = b.DefaultLanguage
	}
	action, target := "customer.updated", id
	var err error
	if id == uuid.Nil {
		action, target = "customer.created", uuid.Must(uuid.NewV7())
		err = q.InsertCustomer(ctx, sqlcgen.InsertCustomerParams{
			ID: target, BusinessID: businessID, Name: f.Name, NameLine2: f.NameLine2, Street: f.Street,
			PostalCode: f.PostalCode, City: f.City, CountryCode: f.CountryCode, Email: f.Email, VatID: f.VATID, Language: f.Language,
			PaymentTermID: f.PaymentTermID, BuyerReference: f.BuyerReference,
		})
	} else {
		err = q.UpdateCustomer(ctx, sqlcgen.UpdateCustomerParams{
			BusinessID: businessID, ID: target, Name: f.Name, NameLine2: f.NameLine2, Street: f.Street,
			PostalCode: f.PostalCode, City: f.City, CountryCode: f.CountryCode, Email: f.Email, VatID: f.VATID, Language: f.Language,
			PaymentTermID: f.PaymentTermID, BuyerReference: f.BuyerReference,
		})
	}
	if err != nil {
		return View{}, fmt.Errorf("store the customer: %w", err)
	}
	err = audit.Record(ctx, q, audit.Event{
		Business: businessID, Actor: user, Action: action, Entity: "customer", EntityID: target,
		Changes: map[string]any{"fields": audit.Names(before.Fields.audited(), f.audited())},
	})
	if err != nil {
		return View{}, err
	}
	return get(ctx, q, businessID, target)
}

// SetArchived takes a customer out of the choice for new invoices, or puts it back.
func (s *Service) SetArchived(ctx context.Context, businessID, user, id uuid.UUID, archived bool) (View, error) {
	var out View
	err := s.tx(ctx, businessID, business.Allow(businessID, user, business.Member), func(q *sqlcgen.Queries) error {
		if _, err := get(ctx, q, businessID, id); err != nil {
			return err
		}
		if err := q.SetCustomerArchived(ctx, sqlcgen.SetCustomerArchivedParams{BusinessID: businessID, ID: id, Archived: archived}); err != nil {
			return fmt.Errorf("archive the customer: %w", err)
		}
		action := "customer.archived"
		if !archived {
			action = "customer.unarchived"
		}
		if err := audit.Record(ctx, q, audit.Event{Business: businessID, Actor: user, Action: action, Entity: "customer", EntityID: id}); err != nil {
			return err
		}
		var err error
		out, err = get(ctx, q, businessID, id)
		return err
	})
	return out, err
}
