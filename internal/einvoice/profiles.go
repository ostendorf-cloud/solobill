// SPDX-License-Identifier: Elastic-2.0

package einvoice

import (
	"bytes"
	"errors"
	"regexp"
	"slices"
	"strconv"
	"strings"

	lib "github.com/speedata/einvoice"

	"github.com/ostendorf-cloud/solobill/internal/docpayload"
)

// Availability says whether a document is or can be issued in a format. Missing names what is in the way:
// the path of a field of the payload, such as "seller.phone", or the code of a rule of the format
// that the XML breaks, such as "BR-DE-1".
type Availability struct {
	Profile   string
	Available bool
	Missing   []string
}

// Profiles checks a payload for every format, in the order ZUGFeRD, XRechnung. A quote is no
// invoice and has none.
func Profiles(p docpayload.FrozenPayloadV2) []Availability {
	if p.Type == docpayload.TypeOffer {
		return nil
	}
	out := make([]Availability, 0, 2)
	for _, profile := range []string{docpayload.ProfileZUGFeRD, docpayload.ProfileXRechnung} {
		missing := missingFields(p, profile)
		if len(missing) == 0 {
			missing = brokenRules(p, profile)
		}
		out = append(out, Availability{Profile: profile, Available: len(missing) == 0, Missing: missing})
	}
	return out
}

// countryPrefix is the start of a VAT ID (BR-CO-09).
var countryPrefix = regexp.MustCompile(`^[A-Z]{2}`)

func missingFields(p docpayload.FrozenPayloadV2, profile string) []string {
	var missing []string
	need := func(path string, ok bool) {
		if !ok {
			missing = append(missing, path)
		}
	}
	filled := func(path, value string) { need(path, strings.TrimSpace(value) != "") }
	code, _ := category(p)
	need("seller.tax_number", p.Seller.TaxNumber != "" || p.Seller.VATID != "")
	if code == categoryReverse {
		filled("customer.vat_id", p.Customer.VATID)
	}
	if code != categoryOutside {
		if v := p.Seller.VATID; v != "" {
			need("seller.vat_id", countryPrefix.MatchString(v))
		}
		if v := p.Customer.VATID; v != "" {
			need("customer.vat_id", countryPrefix.MatchString(v))
		}
	}
	// An amount that is due needs a day or terms (BR-CO-25).
	need("due_date", p.Totals.GrandTotalCents <= 0 || p.DueDate != "" || p.PaymentTerms != "")
	if profile == docpayload.ProfileXRechnung {
		filled("seller.phone", p.Seller.Phone)
		filled("seller.email", p.Seller.Email)
		need("customer.email", p.EInvoice.BuyerAddress.Address != "")
		filled("buyer_reference", p.EInvoice.BuyerReference)
		filled("seller.iban", p.Seller.IBAN)
	}
	return slices.Compact(missing)
}

// brokenRules writes the XML and checks it with the rules of the library.
func brokenRules(p docpayload.FrozenPayloadV2, profile string) []string {
	data, err := Write(p, profile)
	if err != nil {
		return []string{"xml"}
	}
	inv, err := lib.ParseReader(bytes.NewReader(data))
	if err != nil {
		return []string{"xml"}
	}
	return violations(inv.Validate())
}

// violations are the codes of the rules an error of the library names, each once.
func violations(err error) []string {
	var invalid *lib.ValidationError
	if !errors.As(err, &invalid) {
		return nil
	}
	var codes []string
	for _, v := range invalid.Violations() {
		if !slices.Contains(codes, v.Rule.Code) {
			codes = append(codes, v.Rule.Code)
		}
	}
	return codes
}

var leitwegID = regexp.MustCompile(`^([0-9]{2,12})(?:-([0-9A-Z]{1,30}))?-([0-9]{2})$`)

// IsLeitwegID reports whether s has the form of a Leitweg-ID and its check digits are right
// (ISO 7064, MOD 97-10, over the parts without their hyphens, a letter counted as 10 to 35).
func IsLeitwegID(s string) bool {
	m := leitwegID.FindStringSubmatch(strings.ToUpper(s))
	if m == nil {
		return false
	}
	rest := 0
	for _, r := range m[1] + m[2] + m[3] {
		v, err := strconv.ParseInt(string(r), 36, 32)
		if err != nil {
			return false
		}
		shift := 10
		if v > 9 {
			shift = 100
		}
		rest = (rest*shift + int(v)) % 97
	}
	return rest == 1
}

// Addresses are the electronic addresses of the two parties: the email of the seller, and for the
// buyer the reference when it is a Leitweg-ID, else their email.
func Addresses(sellerEmail, buyerReference, buyerEmail string) (seller, buyer docpayload.ElectronicAddress) {
	if sellerEmail != "" {
		seller = docpayload.ElectronicAddress{Scheme: docpayload.SchemeEmail, Address: sellerEmail}
	}
	switch {
	case IsLeitwegID(buyerReference):
		buyer = docpayload.ElectronicAddress{Scheme: docpayload.SchemeLeitwegID, Address: buyerReference}
	case buyerEmail != "":
		buyer = docpayload.ElectronicAddress{Scheme: docpayload.SchemeEmail, Address: buyerEmail}
	}
	return seller, buyer
}
