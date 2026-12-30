// SPDX-License-Identifier: Elastic-2.0

package dataimport

import (
	"cmp"
	"crypto/sha256"
	"fmt"
	"maps"
	"slices"
	"strconv"
	"strings"

	"github.com/google/uuid"

	"github.com/ostendorf-cloud/solobill/internal/db"
	"github.com/ostendorf-cloud/solobill/internal/db/sqlcgen"
	"github.com/ostendorf-cloud/solobill/internal/docpayload"
	"github.com/ostendorf-cloud/solobill/internal/filestore"
	"github.com/ostendorf-cloud/solobill/internal/numbering"
	"github.com/ostendorf-cloud/solobill/internal/receipt"
)

// loadDocuments reads the documents that solobill holds under the numbers of the batch.
func (r *run) loadDocuments() (map[string]sqlcgen.ListDocumentsByNumbersRow, error) {
	set := map[string]bool{}
	for _, i := range slices.Concat(r.batch.quotes, r.batch.invoices) {
		set[i.ref], set[i.data.Corrects] = true, true
	}
	for _, i := range r.batch.payments {
		set[i.data.Invoice] = true
	}
	delete(set, "")
	out := map[string]sqlcgen.ListDocumentsByNumbersRow{}
	for part := range slices.Chunk(slices.Sorted(maps.Keys(set)), MaxTableRows) {
		rows, err := r.q.ListDocumentsByNumbers(r.ctx, sqlcgen.ListDocumentsByNumbersParams{BusinessID: r.businessID, Numbers: part})
		if err != nil {
			return nil, fmt.Errorf("read the documents: %w", err)
		}
		for _, row := range rows {
			out[*row.DisplayNumber] = row
		}
	}
	return out, nil
}

// existing is the target of a document that solobill holds already.
func existing(d sqlcgen.ListDocumentsByNumbersRow) *target {
	return &target{id: d.ID, invoice: &originalInvoice{
		display: *d.DisplayNumber, number: *d.Number, year: *d.NumberYear, issueDate: *d.IssueDate,
		original: d.Type == docpayload.TypeInvoice,
	}}
}

func (r *run) invoices() error {
	documents, err := r.loadDocuments()
	if err != nil {
		return err
	}
	// The documents of solobill are targets too. A row of the batch replaces its own.
	for number, d := range documents {
		// An offer is no invoice.
		if d.Type != docpayload.TypeOffer {
			r.targets[Invoices][number] = existing(d)
		}
	}
	// Originals before what corrects them, each by issue date.
	later := func(i *item[invoiceData]) int {
		if i.data.Type == typeInvoice {
			return 0
		}
		return 1
	}
	ordered := slices.Clone(r.batch.invoices)
	slices.SortStableFunc(ordered, func(a, b *item[invoiceData]) int {
		return cmp.Or(cmp.Compare(later(a), later(b)), cmp.Compare(a.data.IssueDate, b.data.IssueDate))
	})
	apply := func(i *item[invoiceData]) (*target, error) {
		if _, taken := documents[i.ref]; taken {
			r.fail(i.first(), "number", NumberTaken, i.ref)
			return nil, nil
		}
		return r.invoice(i)
	}
	if len(r.batch.quotes) > 0 {
		invoiceFormat := r.format
		r.format, err = numbering.Parse(r.business.QuoteNumberFormat)
		if err != nil {
			return fmt.Errorf("read quote format: %w", err)
		}
		if err = each(r, Quotes, r.batch.quotes, apply); err != nil {
			return err
		}
		if err = r.raise(docpayload.TypeOffer); err != nil {
			return err
		}
		clear(r.sequences)
		r.format = invoiceFormat
	}
	return each(r, Invoices, ordered, apply)
}

// invoiceByNumber returns the document a number stands for.
func (r *run) invoiceByNumber(rec *record, column, number string) (uuid.UUID, bool) {
	// An invoice that an earlier import brought in is among the documents.
	t, ok := r.resolve(rec, column, Invoices, number)
	if !ok {
		return uuid.Nil, false
	}
	return t.id, true
}

// original returns the invoice that a correction or a cancellation corrects.
func (r *run) original(rec *record, number string) (*target, bool) {
	t, ok := r.resolve(rec, "corrects", Invoices, number)
	if !ok {
		return nil, false
	}
	if t.invoice == nil || !t.invoice.original {
		r.fail(rec, "corrects", ValueInvalid, "not the number of an original invoice")
		return nil, false
	}
	return t, true
}

// counter is the sequence and the year behind the number of an original invoice.
func (r *run) counter(rec *record, number string, d invoiceData) (int64, int32, bool) {
	switch {
	case d.Sequence != 0 && d.SequenceYear != 0:
		return d.Sequence, int32(d.SequenceYear), true //nolint:gosec // A year.
	case d.Sequence == 0 && d.SequenceYear == 0:
		if year, n, ok := r.match(number); ok {
			return n, year, true
		}
	}
	r.fail(rec, "sequence", SequenceMissing, "")
	return 0, 0, false
}

// reached notes the counters that the number of a document stands for: the given one, and the one
// that the format reads from the number. Else solobill would give the same number again.
func (r *run) reached(number string, d invoiceData) {
	raise := func(year int32, n int64) { r.sequences[year] = max(r.sequences[year], n) }
	if d.Sequence != 0 {
		raise(int32(d.SequenceYear), d.Sequence) //nolint:gosec // A year.
	}
	if year, n, ok := r.match(number); ok {
		raise(year, n)
	}
}

// match reads the counter behind a number that follows the number format of the business.
func (r *run) match(number string) (int32, int64, bool) {
	year, n, ok := r.format.Match(number)
	if !ok || year < 2000 || year > 2999 || n > 999_999_999 {
		return 0, 0, false
	}
	return int32(year), n, true //nolint:gosec // A year.
}

// vat checks the printed tax of a rate and returns its bucket.
func (r *run) vat(rec *record, column string, rate int32, net, vat int64) (docpayload.VATBucket, bool) {
	if net == 0 && vat == 0 {
		return docpayload.VATBucket{}, false
	}
	if computed := (net*int64(rate) + 5000) / 10000; vat-computed > 1 || computed-vat > 1 {
		r.warn(rec, column, VATDeviates, strconv.FormatInt(computed, 10))
	}
	return docpayload.VATBucket{RatePermyriad: rate, NetCents: net, VATCents: vat}, true
}

// pdfOf checks the original of an invoice. It returns the bytes for the import only: a check stores
// no PDF.
func (r *run) pdfOf(rec *record, e *entry) ([]byte, bool, error) {
	if e.size > receipt.MaxSize {
		r.fail(rec, "file", FileTooLarge, "at most 10 MiB")
		return nil, false, nil
	}
	contentType, err := e.detect()
	if err != nil {
		return nil, false, err
	}
	if contentType != filestore.TypePDF {
		r.fail(rec, "file", FileType, "PDF")
		return nil, false, nil
	}
	if e.size > MaxOriginalsSize-r.originals {
		r.fail(rec, "file", FileTooLarge, fmt.Sprintf(
			"the originals of the new invoices add up to more than %d MiB, split them over several ZIP files", MaxOriginalsSize>>20))
		return nil, false, nil
	}
	r.originals += e.size
	if !r.commit {
		return nil, true, nil
	}
	content, err := e.read(receipt.MaxSize)
	return content, err == nil, err
}

// invoice writes one imported document. It returns nil when it reported why it cannot.
func (r *run) invoice(i *item[invoiceData]) (*target, error) {
	rec, d := i.first(), i.data
	if err := numbering.ValidNumber(i.ref); err != nil {
		r.fail(rec, "number", ValueInvalid, strings.TrimPrefix(err.Error(), "numbering: "))
		return nil, nil
	}
	issued := day(d.IssueDate)
	if issued.After(r.today) || issued.Year() < 2000 {
		r.fail(rec, "issue_date", ValueInvalid, "from 2000 to today")
		return nil, nil
	}
	found, ok := r.resolve(rec, "customer", Customers, d.Customer)
	if !ok {
		return nil, nil
	}
	buyer, err := r.q.GetCustomer(r.ctx, sqlcgen.GetCustomerParams{BusinessID: r.businessID, ID: found.id})
	if db.IsNoRows(err) || err == nil && buyer.ArchivedAt != nil {
		r.fail(rec, "customer", ReferenceUnknown, d.Customer)
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("read the customer: %w", err)
	}

	id, errID := uuid.NewV7()
	pdfID, errPDF := uuid.NewV7()
	if errID != nil || errPDF != nil {
		return nil, fmt.Errorf("make an id: %w %w", errID, errPDF)
	}
	p := docpayload.FrozenPayloadV2{
		TaxCase: d.TaxCase,
		FrozenPayloadV1: docpayload.FrozenPayloadV1{
			Version: docpayload.Version2, Type: docpayload.TypeInvoice, Language: buyer.Language, Currency: docpayload.CurrencyEUR,
			Number: i.ref, IssueDate: d.IssueDate, DueDate: d.DueDate, Lines: []docpayload.Line{},
			Customer: docpayload.CustomerSnapshot{
				ID: buyer.ID.String(), Name: buyer.Name, VATID: buyer.VatID,
				Address: docpayload.Address{
					Street: buyer.Street, Line2: buyer.NameLine2, PostalCode: buyer.PostalCode, City: buyer.City, CountryCode: buyer.CountryCode,
				},
			},
			Imported: true, Original: &docpayload.OriginalDocument{FileID: pdfID.String(), SHA256: hexOf(i.file.sum)},
		},
	}
	if d.ServiceFrom != "" {
		p.ServicePeriod = &docpayload.ServicePeriod{From: d.ServiceFrom, To: d.ServiceTo}
	}

	row := sqlcgen.InsertImportedDocumentParams{
		ID: id, BusinessID: r.businessID, CustomerID: buyer.ID, Language: buyer.Language,
		ServiceDateFrom: optionalDay(d.ServiceFrom), ServiceDateTo: optionalDay(d.ServiceTo), DueDate: optionalDay(d.DueDate),
		IssueDate: &issued, IssuedAt: &r.now, IssuedBy: &r.user, Cancellation: d.Type == typeCancellation,
		TaxCase: d.TaxCase,
	}
	if rec.table == Quotes {
		p.Type, p.ValidUntil = docpayload.TypeOffer, d.ValidUntil
		row.ValidUntil, row.ImportedQuoteStatus = optionalDay(d.ValidUntil), &d.Status
	} else if d.SourceQuote != "" {
		quote, err := r.q.AcceptedQuote(r.ctx, sqlcgen.AcceptedQuoteParams{BusinessID: r.businessID, CustomerID: buyer.ID, DisplayNumber: &d.SourceQuote})
		if db.IsNoRows(err) {
			r.fail(rec, "source_quote", ReferenceUnknown, "expected an accepted imported quote for this customer")
			return nil, nil
		}
		if err != nil {
			return nil, fmt.Errorf("read accepted quote: %w", err)
		}
		row.SourceQuoteID = &quote
	}
	// A correction takes the VAT regime of its original and belongs to its number.
	regimeDay := issued
	var number int64
	var year int32
	var original *target
	if d.Type != typeInvoice {
		// Both or neither: one alone names no counter.
		if (d.Sequence == 0) != (d.SequenceYear == 0) {
			r.fail(rec, "sequence", SequenceMissing, "")
			return nil, nil
		}
		if original, ok = r.original(rec, d.Corrects); !ok {
			return nil, nil
		}
		newest, err := r.q.NewestInChain(r.ctx, sqlcgen.NewestInChainParams{BusinessID: r.businessID, OriginalID: original.id})
		if err != nil {
			return nil, fmt.Errorf("read the newest document: %w", err)
		}
		if newest.Cancellation {
			r.fail(rec, "corrects", RuleRefused, "the invoice is canceled")
			return nil, nil
		}
		// The newest document counts, so an older one must not come above it.
		if newest.IssueDate != nil && issued.Before(*newest.IssueDate) {
			r.fail(rec, "issue_date", RuleRefused, fmt.Sprintf("before %s of %s, the newest document of the invoice",
				*newest.DisplayNumber, newest.IssueDate.Format(docpayload.DateLayout)))
			return nil, nil
		}
		seq := int32(1)
		if newest.CorrectionSeq != nil {
			seq = *newest.CorrectionSeq + 1
		}
		if seq > numbering.MaxCorrectionSeq {
			r.fail(rec, "corrects", RuleRefused, "an invoice has at most 999 corrections")
			return nil, nil
		}
		o := original.invoice
		number, year, regimeDay = o.number, o.year, o.issueDate
		p.Type, p.CorrectionSeq = docpayload.TypeCorrection, int(seq)
		p.Corrects = &docpayload.DocumentReference{ID: original.id.String(), Number: o.display, IssueDate: o.issueDate.Format(docpayload.DateLayout)}
		row.CorrectsID, row.CorrectionBaseID, row.CorrectionSeq = &original.id, &newest.ID, &seq
	} else if number, year, ok = r.counter(rec, i.ref, d); !ok {
		return nil, nil
	}

	p.VATRegime, err = r.q.RegimeOn(r.ctx, sqlcgen.RegimeOnParams{BusinessID: r.businessID, Day: regimeDay})
	if db.IsNoRows(err) {
		r.fail(rec, "issue_date", VATPeriodMissing, regimeDay.Format(docpayload.DateLayout))
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("read the VAT regime: %w", err)
	}
	if !docpayload.TaxCaseAllowed(p.VATRegime, d.TaxCase) {
		r.fail(rec, "tax_case", ValueInvalid, "not a tax case of the VAT regime")
		return nil, nil
	}
	if (p.VATRegime == docpayload.RegimeKleinunternehmer || d.TaxCase != docpayload.TaxCaseDomestic) && d.Net19+d.VAT19+d.Net7+d.VAT7 != 0 {
		r.fail(rec, "net_19", ValueInvalid, "only net_0 for a small business and outside the tax case domestic")
		return nil, nil
	}

	p.NumberValue, p.NumberYear = number, int(year)
	buckets := []docpayload.VATBucket{}
	if d.Net0 != 0 {
		buckets = append(buckets, docpayload.VATBucket{NetCents: d.Net0})
	}
	if b, ok := r.vat(rec, "vat_7", 700, d.Net7, d.VAT7); ok {
		buckets = append(buckets, b)
	}
	if b, ok := r.vat(rec, "vat_19", 1900, d.Net19, d.VAT19); ok {
		buckets = append(buckets, b)
	}
	net, vat := d.Net0+d.Net7+d.Net19, d.VAT7+d.VAT19
	p.Totals = docpayload.Totals{
		NetTotalCents: net, NetAfterDocumentDiscountCents: net, VAT: buckets, VATTotalCents: vat, GrandTotalCents: net + vat,
	}
	if wrong := docpayload.ValidateImported(p); len(wrong) > 0 {
		path := docpayload.SortedPaths(wrong)[0]
		r.fail(rec, "", RuleRefused, path+": "+wrong[path])
		return nil, nil
	}
	content, ok, err := r.pdfOf(rec, i.file)
	if !ok {
		return nil, err
	}
	payload, err := docpayload.MarshalV2(p)
	if err != nil {
		return nil, err
	}
	hash := sha256.Sum256(payload)
	row.Type, row.VatRegime, row.Number, row.NumberYear = p.Type, p.VATRegime, &number, &year
	row.DisplayNumber, row.FrozenPayload, row.FrozenPayloadSha256 = &p.Number, payload, hash[:]
	if err := r.q.InsertImportedDocument(r.ctx, row); err != nil {
		return nil, fmt.Errorf("store the document: %w", err)
	}
	if r.commit {
		_, err = r.q.InsertPDF(r.ctx, sqlcgen.InsertPDFParams{
			ID: pdfID, BusinessID: r.businessID, DocumentID: id, Content: content, Sha256: i.file.sum[:],
		})
		if err != nil {
			return nil, fmt.Errorf("store the PDF: %w", err)
		}
	}
	err = r.record(p.Type+".imported", p.Type, id, map[string]any{"number": p.Number, "issue_date": p.IssueDate})
	if err != nil {
		return nil, err
	}
	r.reached(p.Number, d)
	return &target{id: id, invoice: &originalInvoice{
		display: p.Number, number: number, year: year, issueDate: issued, original: original == nil,
	}}, nil
}

// counters raises the counter of each year to the highest sequence of the imported documents. It
// never falls.
func (r *run) counters() error { return r.raise(docpayload.TypeInvoice) }

func (r *run) raise(kind string) error {
	for _, year := range slices.Sorted(maps.Keys(r.sequences)) {
		id, err := uuid.NewV7()
		if err != nil {
			return fmt.Errorf("make an id: %w", err)
		}
		// No row comes back when the counter is higher already.
		err = r.q.RaiseImportedCounter(r.ctx, sqlcgen.RaiseImportedCounterParams{Type: kind, ID: id, BusinessID: r.businessID, Year: year, LastNumber: r.sequences[year]})
		if err != nil {
			return fmt.Errorf("raise the counter: %w", err)
		}
	}
	return nil
}
