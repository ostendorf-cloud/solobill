// SPDX-License-Identifier: Elastic-2.0

package documentmail

import (
	"context"
	"fmt"
	"strings"
	"unicode/utf8"

	"github.com/google/uuid"

	"github.com/ostendorf-cloud/solobill/internal/api/gen"
	"github.com/ostendorf-cloud/solobill/internal/business"
	"github.com/ostendorf-cloud/solobill/internal/db"
	"github.com/ostendorf-cloud/solobill/internal/db/sqlcgen"
	"github.com/ostendorf-cloud/solobill/internal/docpayload"
	"github.com/ostendorf-cloud/solobill/internal/problem"
)

var defaults = map[string]gen.MailTemplate{
	"invoicede-DE": {Subject: "Rechnung {number}", Body: "Guten Tag {customer},\n\nanbei erhalten Sie die Rechnung über {amount}."},
	"quotede-DE":   {Subject: "Angebot {number}", Body: "Guten Tag {customer},\n\nanbei erhalten Sie unser Angebot über {amount}."},
	"invoiceen-US": {Subject: "Invoice {number}", Body: "Hello {customer},\n\nPlease find your invoice for {amount} attached."},
	"quoteen-US":   {Subject: "Quote {number}", Body: "Hello {customer},\n\nPlease find our quote for {amount} attached."},
}

func load(ctx context.Context, q *sqlcgen.Queries, b uuid.UUID, k, l string) (gen.MailTemplate, error) {
	row, err := q.GetMailTemplate(ctx, sqlcgen.GetMailTemplateParams{BusinessID: b, Kind: k, Locale: l})
	if db.IsNoRows(err) {
		return defaults[k+l], nil
	}
	return gen.MailTemplate{Subject: row.Subject, Body: row.Body}, err
}

func valid(subject, body string) bool {
	return single(subject, 200) && strings.TrimSpace(subject) != "" && strings.TrimSpace(body) != "" && utf8.RuneCountInString(body) <= 10000 && !strings.ContainsRune(body, 0)
}

func render(t gen.MailTemplate, k string, p docpayload.FrozenPayloadV2) (gen.MailTemplate, error) {
	cents := p.Totals.GrandTotalCents
	amount := fmt.Sprintf("%03d", cents)
	if cents < 0 {
		amount = fmt.Sprintf("%04d", cents)
	}
	sep := "."
	if p.Language == "de-DE" {
		sep = ","
	}
	i := len(amount) - 2
	pairs := []string{"{customer}", p.Customer.Name, "{number}", p.Number, "{amount}", amount[:i] + sep + amount[i:] + " EUR"}
	if k == "invoice" {
		pairs = append(pairs, "{due_date}", docpayload.PrintedDate(p.DueDate, p.Language))
	} else {
		pairs = append(pairs, "{valid_until}", docpayload.PrintedDate(p.ValidUntil, p.Language))
	}
	tokens := make([]string, len(pairs))
	for i := 0; i < len(pairs); i += 2 {
		tokens[i] = pairs[i]
	}
	rest := strings.NewReplacer(tokens...).Replace(t.Subject + "\n" + t.Body)
	if strings.ContainsAny(rest, "{}") || !valid(t.Subject, t.Body) {
		return gen.MailTemplate{}, problem.Invalid("template", "Check the text and placeholders")
	}
	r := strings.NewReplacer(pairs...)
	out := gen.MailTemplate{Subject: strings.TrimSpace(r.Replace(t.Subject)), Body: strings.TrimSpace(r.Replace(t.Body))}
	if !valid(out.Subject, out.Body) {
		return out, problem.Invalid("template", "Check the rendered text length")
	}
	return out, nil
}

// Template reads, previews or saves text for a document kind and language.
func (s Service) Template(ctx context.Context, b, u uuid.UUID, k, l string, in *gen.MailTemplate, preview bool) (gen.MailTemplate, error) {
	var out gen.MailTemplate
	err := s.tx(ctx, b, u, business.Owner, func(q *sqlcgen.Queries) error {
		if (k != "invoice" && k != "quote") || (l != "de-DE" && l != "en-US") {
			return problem.NotFoundError()
		}
		var err error
		if in == nil {
			out, err = load(ctx, q, b, k, l)
			return err
		}
		var p docpayload.FrozenPayloadV2
		p.Customer.Name = "Example GmbH"
		p.Language = l
		p.Number = "2026-001"
		p.Totals.GrandTotalCents = 12345
		p.DueDate, p.ValidUntil = "2026-03-01", "2026-03-15"
		out, err = render(*in, k, p)
		if err != nil || preview {
			return err
		}
		out = *in
		_, err = q.SaveMailTemplate(ctx, sqlcgen.SaveMailTemplateParams{ID: uuid.Must(uuid.NewV7()), BusinessID: b, Kind: k, Locale: l, Subject: in.Subject, Body: in.Body})
		return err
	})
	return out, err
}
