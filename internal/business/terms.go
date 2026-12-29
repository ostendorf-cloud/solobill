// SPDX-License-Identifier: Elastic-2.0

package business

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"

	"github.com/google/uuid"

	"github.com/ostendorf-cloud/solobill/internal/audit"
	"github.com/ostendorf-cloud/solobill/internal/db/sqlcgen"
	"github.com/ostendorf-cloud/solobill/internal/problem"
)

// Term is one entry in the ordered business settings.
type Term struct {
	ID       *uuid.UUID `json:"id"`
	Name     string     `json:"name"`
	TextDe   string     `json:"text_de"`
	TextEn   string     `json:"text_en"`
	Kind     string     `json:"kind"`
	Days     *int32     `json:"days"`
	Default  bool       `json:"is_default"`
	Position int        `json:"position"`
}

// Terms lists the active choices in display order.
func (s *Service) Terms(ctx context.Context, b, user uuid.UUID) ([]Term, error) {
	var out []Term
	err := s.tx(ctx, b, Allow(b, user, ReadOnly), func(q *sqlcgen.Queries) error {
		rows, err := q.ListTerms(ctx, b)
		if err != nil {
			return fmt.Errorf("read terms: %w", err)
		}
		for _, r := range rows {
			out = append(out, Term{ID: &r.ID, Name: r.Name, TextDe: r.TextDe, TextEn: r.TextEn, Kind: r.Kind, Days: r.Days, Default: r.IsDefault})
		}
		return nil
	})
	return out, err
}

// ActiveTerm resolves a preference, falling back only when none was given.
func ActiveTerm(ctx context.Context, q *sqlcgen.Queries, b uuid.UUID, id *uuid.UUID) (sqlcgen.PaymentTerm, error) {
	rows, err := q.ListTerms(ctx, b)
	if err != nil {
		return sqlcgen.PaymentTerm{}, fmt.Errorf("read terms: %w", err)
	}
	for _, r := range rows {
		if id == nil && r.IsDefault || id != nil && *id == r.ID {
			return r, nil
		}
	}
	return sqlcgen.PaymentTerm{}, problem.Invalid("payment_term_id", "choose an active term of this business")
}

func (t Term) check() error {
	if (t.Kind != "days" && t.Kind != "paid") || (t.Kind == "days") != (t.Days != nil) || t.Days != nil && *t.Days < 0 {
		return problem.Invalid("days", "only days terms require a nonnegative number of days")
	}
	if err := problem.Text("name", t.Name, 80); err != nil {
		return err
	}
	for _, v := range []string{t.TextDe, t.TextEn} {
		if err := problem.Text("items", v, 1000); err != nil {
			return err
		}
		if strings.TrimSpace(v) == "" {
			return problem.Invalid("items", "both translations are required")
		}
		if t.Kind == "days" {
			v = strings.NewReplacer("{days}", "", "{due_date}", "").Replace(v)
		}
		if strings.ContainsAny(v, "{}") {
			return problem.Invalid("items", "unknown placeholder")
		}
	}
	return nil
}

// ReplaceTerms saves the complete collection under the business lock.
func (s *Service) ReplaceTerms(ctx context.Context, b, user uuid.UUID, terms []Term) error {
	return s.lockedTx(ctx, b, Allow(b, user, Owner), func(q *sqlcgen.Queries) error {
		if len(terms) > 100 {
			return problem.Invalid("items", "at most 100 terms")
		}
		rows, err := q.ListTerms(ctx, b)
		if err != nil {
			return fmt.Errorf("read terms: %w", err)
		}
		active := map[uuid.UUID]bool{}
		for _, r := range rows {
			active[r.ID] = true
		}
		names := map[string]bool{}
		ids := make([]uuid.UUID, len(terms))
		defaults := 0
		for i := range terms {
			t := &terms[i]
			t.Position = i
			if err := t.check(); err != nil {
				return err
			}
			t.Name = strings.TrimSpace(t.Name)
			key := strings.ToLower(t.Name)
			if key == "" || names[key] {
				return problem.Invalid("name", "give each term a distinct name")
			}
			names[key] = true
			if t.ID == nil {
				id := uuid.Must(uuid.NewV7())
				t.ID = &id
			} else if !active[*t.ID] {
				return problem.Invalid("id", "unknown or duplicate term")
			}
			delete(active, *t.ID)
			ids[i] = *t.ID
			if t.Default {
				defaults++
			}
		}
		if defaults != 1 {
			return problem.Invalid("items", "choose one default")
		}
		data, err := json.Marshal(terms)
		if err != nil {
			return fmt.Errorf("encode terms: %w", err)
		}
		if err := q.RetireTerms(ctx, b); err != nil {
			return fmt.Errorf("retire terms: %w", err)
		}
		if err := q.SaveTerms(ctx, sqlcgen.SaveTermsParams{BusinessID: b, Terms: data}); err != nil {
			return fmt.Errorf("save terms: %w", err)
		}
		if err := q.ClearPreferences(ctx, sqlcgen.ClearPreferencesParams{BusinessID: b, Keep: ids}); err != nil {
			return fmt.Errorf("clear preferences: %w", err)
		}
		return audit.Record(ctx, q, audit.Event{Business: b, Actor: user, Action: "business.payment_terms_updated", Entity: "business", EntityID: b, Changes: map[string]any{"payment_terms": ids}})
	})
}
