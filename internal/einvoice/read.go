// SPDX-License-Identifier: Elastic-2.0

package einvoice

import (
	"bytes"
	"context"
	"encoding/xml"
	"errors"
	"io"
	"regexp"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/shopspring/decimal"
	lib "github.com/speedata/einvoice"
	pdf "github.com/speedata/pdfdisassembler"
	"golang.org/x/text/encoding/charmap"
	"golang.org/x/text/encoding/unicode"
)

// An incoming e-invoice is untrusted: these bound what reading one costs.
const (
	// MaxXMLSize is the largest XML that is read, also as the decoded size of an attachment.
	MaxXMLSize = 5 << 20
	// MaxLines is the number of lines that are shown, and above it the rules are not checked,
	// because their check grows faster than the number of lines.
	MaxLines = 500
	maxNotes = 20
	// The parser behind ParseReader slows down with the square of the depth, and copies the
	// namespaces in scope to every element. An e-invoice is about ten elements deep, and one of
	// some thousand lines stays far below the number of nodes.
	maxDepth      = 32
	maxNamespaces = 40
	maxNodes      = 300_000
	// The rules are not checked either when one element is repeated more often than this: the
	// check also grows faster than the number of allowances and other groups.
	maxRepeats = 10 * MaxLines
	// maxCents keeps every amount inside what an expense takes and far from an overflow.
	maxCents       = 1_000_000_000_000
	maxDescription = 500
)

// The states of a file.
const (
	StateNone       = "none"
	StateUnreadable = "unreadable"
	StateRead       = "read"
)

// The reasons why a read invoice proposes no expense.
const (
	ReasonReverseCharge  = "reverse_charge"
	ReasonIntraCommunity = "intra_community"
	ReasonForeignVAT     = "foreign_vat"
	ReasonCurrency       = "currency"
	ReasonVATRate        = "vat_rate"
	ReasonCreditNote     = "credit_note"
	ReasonSelfBilled     = "self_billed"
)

// attachments are the names an e-invoice has inside a PDF.
var attachments = []string{"factur-x.xml", "zugferd-invoice.xml", "ZUGFeRD-invoice.xml", "xrechnung.xml"}

// Received is what a file holds of an incoming e-invoice.
type Received struct {
	State string
	// Invoice is set when the state is read.
	Invoice *Content
	// RulesChecked is false when the rules were not run, and ViolatedRules then says nothing.
	RulesChecked  bool
	ViolatedRules []string
	// Proposal is the expense the invoice fills in, or nil with Reason saying why.
	Proposal *Proposal
	Reason   string
}

// Party is a seller or a buyer.
type Party struct {
	Name, Street, PostalCode, City, CountryCode, VATID, TaxNumber string
}

// Content is an invoice as it is shown.
type Content struct {
	Number, TypeCode, Currency                 string
	IssueDate, DueDate, ServiceFrom, ServiceTo *time.Time
	Seller, Buyer                              Party
	Lines                                      []ContentLine
	// LineCount is the number of lines of the invoice, of which Lines holds at most MaxLines.
	LineCount                      int
	Taxes                          []ContentTax
	NetCents, TaxCents, GrossCents int64
	Notes                          []string
	PaymentTerms, IBAN             string
}

// ContentLine is one line of an invoice. The quantity is a decimal number.
type ContentLine struct {
	Name, Description, Quantity, Unit string
	NetCents                          int64
}

// ContentTax is the VAT of one category and rate.
type ContentTax struct {
	Category             string
	RatePermyriad        int32
	BasisCents, TaxCents int64
	Reason               string
}

// Proposal is the expense an invoice fills in. The person chooses the category, the account and
// the day of the payment.
type Proposal struct {
	Description            string
	ServiceFrom, ServiceTo *time.Time
	Lines                  []ProposalLine
}

// ProposalLine is the part of an expense at one VAT rate.
type ProposalLine struct {
	RatePermyriad        int32
	GrossCents, VATCents int64
}

// Read reads the e-invoice of a PDF or an XML file. Any other file has none. The proposal is the
// one for a reader who deducts input VAT: see ForSmallBusiness. It fails with ErrBusy, when ctx
// ends or when the reader of a PDF cannot be started, never because of what the file holds.
func (r *Reader) Read(ctx context.Context, content []byte) (out Received, failed error) {
	// A library that panics on a crafted file makes it unreadable, not the server unavailable.
	defer func() {
		if recover() != nil {
			out, failed = Received{State: StateUnreadable}, nil
		}
	}()
	release, err := r.acquire(ctx)
	if err != nil {
		return Received{}, err
	}
	defer release()
	var data []byte
	switch {
	case bytes.HasPrefix(content, []byte("%PDF-")):
		found, err := r.attachment(ctx, content)
		if errors.Is(err, errUnreadable) {
			return Received{State: StateUnreadable}, nil
		}
		if err != nil {
			return Received{}, err
		}
		if found == nil {
			return Received{State: StateNone}, nil
		}
		data = found
	case bytes.HasPrefix(content, []byte("\x89PNG")), bytes.HasPrefix(content, []byte("\xff\xd8\xff")):
		return Received{State: StateNone}, nil
	default:
		data = content
	}
	if len(data) > MaxXMLSize {
		return Received{State: StateUnreadable}, nil
	}
	data, err = toUTF8(data)
	if err != nil || len(data) > MaxXMLSize {
		return Received{State: StateUnreadable}, nil
	}
	repeats, ok := measure(data)
	if !ok {
		return Received{State: StateUnreadable}, nil
	}
	inv, err := lib.ParseReader(bytes.NewReader(data))
	if err != nil || inv.InvoiceNumber == "" {
		return Received{State: StateUnreadable}, nil
	}
	c, err := contentOf(inv)
	if err != nil {
		return Received{State: StateUnreadable}, nil
	}
	out = Received{State: StateRead, Invoice: c}
	if len(inv.InvoiceLines) <= MaxLines && repeats <= maxRepeats && inv.CanValidate() {
		out.RulesChecked = true
		out.ViolatedRules = violations(inv.Validate())
	}
	out.Proposal, out.Reason = propose(c, false)
	return out, nil
}

// ForSmallBusiness returns the file with the proposal for a reader who deducts no input VAT.
func (r Received) ForSmallBusiness() Received {
	if r.Invoice != nil {
		r.Proposal, r.Reason = propose(r.Invoice, true)
	}
	return r
}

// measure walks the XML once. ok says that it is small enough in its structure to be parsed: the
// size alone does not bound what reading it costs. repeats is how often its most frequent element
// occurs.
func measure(data []byte) (repeats int, ok bool) {
	dec := xml.NewDecoder(bytes.NewReader(data))
	// The same encodings as the parser reads.
	dec.CharsetReader = func(name string, input io.Reader) (io.Reader, error) {
		switch strings.ToLower(name) {
		case "iso-8859-1", "latin-1", "latin1":
			return charmap.ISO8859_1.NewDecoder().Reader(input), nil
		case "us-ascii", "ascii", "utf-8":
			return input, nil
		}
		return nil, errors.New("einvoice: an unsupported encoding")
	}
	// inScope holds, for each open element, the namespace declarations of it and its parents.
	var inScope []int
	nodes := 0
	names := map[xml.Name]int{}
	for {
		token, err := dec.Token()
		if errors.Is(err, io.EOF) {
			return repeats, true
		}
		if err != nil {
			return 0, false
		}
		switch t := token.(type) {
		case xml.StartElement:
			declared := 0
			if len(inScope) > 0 {
				declared = inScope[len(inScope)-1]
			}
			for _, a := range t.Attr {
				if a.Name.Space == "xmlns" || (a.Name.Space == "" && a.Name.Local == "xmlns") {
					declared++
				}
			}
			inScope = append(inScope, declared)
			if len(inScope) > maxDepth || declared > maxNamespaces {
				return 0, false
			}
			nodes += 1 + len(t.Attr)
			names[t.Name]++
			repeats = max(repeats, names[t.Name])
		case xml.EndElement:
			inScope = inScope[:len(inScope)-1]
		default:
			nodes++
		}
		if nodes > maxNodes {
			return 0, false
		}
	}
}

// attached returns the XML of a PDF, or nil when it holds none.
func attached(content []byte) ([]byte, error) {
	r, err := pdf.Open(bytes.NewReader(content), pdf.WithMaxStreamSize(MaxXMLSize))
	if err != nil {
		return nil, errors.New("einvoice: not a readable PDF")
	}
	defer func() { _ = r.Close() }()
	if _, err := r.Catalog(); err != nil {
		return nil, errors.New("einvoice: a PDF without a catalog")
	}
	files := r.EmbeddedFiles()
	for _, name := range attachments {
		for _, f := range files {
			if f.Name != name {
				continue
			}
			ef, ok := f.Spec.Dict("EF")
			if !ok {
				return nil, errors.New("einvoice: an attachment without a file")
			}
			for _, key := range []string{"F", "UF"} {
				if stream, ok := ef.Stream(key); ok {
					return stream.Content()
				}
			}
			return nil, errors.New("einvoice: an attachment without a stream")
		}
	}
	return nil, nil
}

var declaration = regexp.MustCompile(`^\s*<\?xml[^>]*\?>`)

// toUTF8 converts XML in UTF-16 with a byte order mark, which the parser does not read. Its
// declaration names the old encoding, so it goes too.
func toUTF8(data []byte) ([]byte, error) {
	if !bytes.HasPrefix(data, []byte("\xff\xfe")) && !bytes.HasPrefix(data, []byte("\xfe\xff")) {
		return data, nil
	}
	out, err := unicode.UTF16(unicode.LittleEndian, unicode.ExpectBOM).NewDecoder().Bytes(data)
	if err != nil {
		return nil, err
	}
	return declaration.ReplaceAll(out, nil), nil
}

// The root elements of an e-invoice: CII, and the invoice and the credit note of UBL.
var roots = []xml.Name{
	{Space: "urn:un:unece:uncefact:data:standard:CrossIndustryInvoice:100", Local: "CrossIndustryInvoice"},
	{Space: "urn:oasis:names:specification:ubl:schema:xsd:Invoice-2", Local: "Invoice"},
	{Space: "urn:oasis:names:specification:ubl:schema:xsd:CreditNote-2", Local: "CreditNote"},
}

// IsInvoiceXML reports whether the root element of data is the one of an e-invoice, with or
// without an XML declaration, in UTF-8 or UTF-16. It reads no further than that element.
func IsInvoiceXML(data []byte) bool {
	data, err := toUTF8(data)
	if err != nil {
		return false
	}
	dec := xml.NewDecoder(bytes.NewReader(bytes.TrimPrefix(data, []byte("\xef\xbb\xbf"))))
	for {
		token, err := dec.Token()
		if err != nil {
			return false
		}
		switch t := token.(type) {
		case xml.StartElement:
			return slices.Contains(roots, t.Name)
		case xml.CharData:
			if len(bytes.TrimSpace(t)) > 0 {
				return false
			}
		}
	}
}

var errAmount = errors.New("einvoice: an amount out of range")

// toCents is an amount in cents.
func toCents(d decimal.Decimal) (int64, error) {
	v := d.Shift(2).Round(0)
	if v.Abs().GreaterThan(decimal.NewFromInt(maxCents)) {
		return 0, errAmount
	}
	return v.IntPart(), nil
}

func optional(t time.Time) *time.Time {
	if t.IsZero() {
		return nil
	}
	return &t
}

func partyOf(p lib.Party) Party {
	out := Party{Name: p.Name, VATID: p.VATaxRegistration, TaxNumber: p.FCTaxRegistration}
	if a := p.PostalAddress; a != nil {
		out.Street, out.PostalCode, out.City, out.CountryCode = a.Line1, a.PostcodeCode, a.City, a.CountryID
	}
	return out
}

func contentOf(inv *lib.Invoice) (*Content, error) {
	var failed error
	cents := func(d decimal.Decimal) int64 {
		v, err := toCents(d)
		if err != nil {
			failed = err
		}
		return v
	}
	c := &Content{
		Number: inv.InvoiceNumber, TypeCode: inv.InvoiceTypeCode.String(), Currency: inv.InvoiceCurrencyCode,
		IssueDate: optional(inv.InvoiceDate), Seller: partyOf(inv.Seller), Buyer: partyOf(inv.Buyer),
		Lines: []ContentLine{}, LineCount: len(inv.InvoiceLines), Taxes: []ContentTax{}, Notes: []string{},
		NetCents: cents(inv.TaxBasisTotal), TaxCents: cents(inv.TaxTotal), GrossCents: cents(inv.GrandTotal),
		ServiceFrom: optional(inv.BillingSpecifiedPeriodStart), ServiceTo: optional(inv.BillingSpecifiedPeriodEnd),
	}
	if day := optional(inv.OccurrenceDateTime); day != nil && c.ServiceFrom == nil && c.ServiceTo == nil {
		c.ServiceFrom, c.ServiceTo = day, day
	}
	if c.ServiceFrom == nil {
		c.ServiceFrom = c.ServiceTo
	}
	if c.ServiceTo == nil {
		c.ServiceTo = c.ServiceFrom
	}
	for _, l := range inv.InvoiceLines[:min(len(inv.InvoiceLines), MaxLines)] {
		c.Lines = append(c.Lines, ContentLine{
			Name: l.ItemName, Description: l.Description, Quantity: l.BilledQuantity.String(), Unit: l.BilledQuantityUnit,
			NetCents: cents(l.Total),
		})
	}
	for _, t := range inv.TradeTaxes[:min(len(inv.TradeTaxes), MaxLines)] {
		rate, err := toCents(t.Percent)
		if err != nil || rate < 0 || rate > 100_00 {
			return nil, errAmount
		}
		c.Taxes = append(c.Taxes, ContentTax{
			Category: t.CategoryCode, RatePermyriad: int32(rate), BasisCents: cents(t.BasisAmount),
			TaxCents: cents(t.CalculatedAmount), Reason: t.ExemptionReason,
		})
	}
	for _, n := range inv.Notes[:min(len(inv.Notes), maxNotes)] {
		c.Notes = append(c.Notes, n.Text)
	}
	for _, t := range inv.SpecifiedTradePaymentTerms {
		if c.PaymentTerms == "" {
			c.PaymentTerms = t.Description
		}
		if c.DueDate == nil {
			c.DueDate = optional(t.DueDate)
		}
	}
	for _, m := range inv.PaymentMeans {
		if c.IBAN == "" {
			c.IBAN = m.PayeePartyCreditorFinancialAccountIBAN
		}
	}
	return c, failed
}

// propose returns the expense of an invoice, or the reason why there is none.
func propose(c *Content, smallBusiness bool) (*Proposal, string) {
	has := func(category string) bool {
		return slices.ContainsFunc(c.Taxes, func(t ContentTax) bool { return t.Category == category })
	}
	switch {
	case c.TypeCode == "261" || c.TypeCode == "389":
		return nil, ReasonSelfBilled
	case c.TypeCode == "381" || c.GrossCents <= 0:
		return nil, ReasonCreditNote
	case c.Currency != "EUR":
		return nil, ReasonCurrency
	case has(categoryReverse):
		return nil, ReasonReverseCharge
	case has(categoryIntraEU):
		return nil, ReasonIntraCommunity
	case c.Seller.CountryCode != "DE" && c.TaxCents > 0:
		return nil, ReasonForeignVAT
	}
	for _, t := range c.Taxes {
		if t.RatePermyriad != 0 && t.RatePermyriad != 700 && t.RatePermyriad != standardRate {
			return nil, ReasonVATRate
		}
	}
	out := &Proposal{Description: describe(c), ServiceFrom: c.ServiceFrom, ServiceTo: c.ServiceTo}
	if smallBusiness || (len(c.Taxes) == 0 && c.TaxCents == 0) {
		out.Lines = []ProposalLine{{GrossCents: c.GrossCents}}
		return out, ""
	}
	for _, t := range c.Taxes {
		i := slices.IndexFunc(out.Lines, func(l ProposalLine) bool { return l.RatePermyriad == t.RatePermyriad })
		if i < 0 {
			i = len(out.Lines)
			out.Lines = append(out.Lines, ProposalLine{RatePermyriad: t.RatePermyriad})
		}
		out.Lines[i].GrossCents += t.BasisCents + t.TaxCents
		out.Lines[i].VATCents += t.TaxCents
	}
	out.Lines = slices.DeleteFunc(out.Lines, func(l ProposalLine) bool { return l.GrossCents == 0 && l.VATCents == 0 })
	// A rate that gives money back is a credit inside the invoice, which an expense cannot hold.
	if slices.ContainsFunc(out.Lines, func(l ProposalLine) bool { return l.GrossCents <= 0 || l.VATCents < 0 }) {
		return nil, ReasonCreditNote
	}
	if len(out.Lines) == 0 {
		return nil, ReasonVATRate
	}
	return out, ""
}

// describe is the text of the expense: the seller and the number.
func describe(c *Content) string {
	text := strings.Join(strings.Fields(c.Seller.Name+" "+c.Number), " ")
	if utf8.RuneCountInString(text) > maxDescription {
		text = string([]rune(text)[:maxDescription])
	}
	return text
}
