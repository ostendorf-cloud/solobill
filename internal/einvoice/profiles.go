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

// Profiles is ProfilesOf for a payload without an introduction.
func Profiles(p docpayload.FrozenPayloadV3) []Availability {
	return ProfilesOf(docpayload.Current(p))
}

// ProfilesOf checks a payload for every format, in the order ZUGFeRD, XRechnung. A quote is no
// invoice and has none.
func ProfilesOf(p docpayload.FrozenPayloadV5) []Availability {
	if p.Type == docpayload.TypeOffer {
		return nil
	}
	out := make([]Availability, 0, 2)
	for _, profile := range []string{docpayload.ProfileZUGFeRD, docpayload.ProfileXRechnung} {
		missing := missingFields(p.FrozenPayloadV3, profile)
		if len(missing) == 0 {
			missing = brokenRules(p, profile)
		}
		out = append(out, Availability{Profile: profile, Available: len(missing) == 0, Missing: missing})
	}
	return out
}

// vatPrefixes are the country codes a VAT ID may start with (BR-CO-09), as the validator lists
// them: ISO 3166-1 alpha-2 with 1A and XI, and EL for Greece.
var vatPrefixes = strings.Fields(`
	1A AD AE AF AG AI AL AM AN AO AQ AR AS AT AU AW AX AZ BA BB BD BE BF BG BH BI BL BJ BM BN BO BQ
	BR BS BT BV BW BY BZ CA CC CD CF CG CH CI CK CL CM CN CO CR CU CV CW CX CY CZ DE DJ DK DM DO DZ
	EC EE EG EH EL ER ES ET FI FJ FK FM FO FR GA GB GD GE GF GG GH GI GL GM GN GP GQ GR GS GT GU GW
	GY HK HM HN HR HT HU ID IE IL IM IN IO IQ IR IS IT JE JM JO JP KE KG KH KI KM KN KP KR KW KY KZ
	LA LB LC LI LK LR LS LT LU LV LY MA MC MD ME MF MG MH MK ML MM MN MO MP MQ MR MS MT MU MV MW MX
	MY MZ NA NC NE NF NG NI NL NO NP NR NU NZ OM PA PE PF PG PH PK PL PM PN PR PS PT PW PY QA RE RO
	RS RU RW SA SB SC SD SE SG SH SI SJ SK SL SM SN SO SR ST SV SX SY SZ TC TD TF TG TH TJ TK TL TM
	TN TO TR TT TV TW TZ UA UG UM US UY UZ VA VC VE VG VI VN VU WF WS XI YE YT ZA ZM ZW`)

func hasCountryPrefix(vatID string) bool {
	return len(vatID) >= 2 && slices.Contains(vatPrefixes, vatID[:2])
}

// The form XRechnung asks of a line of the payment terms that grants a cash discount (BR-DE-18).
var (
	discountLine   = regexp.MustCompile(`^#SKONTO#TAGE=[0-9]+#PROZENT=[0-9]+\.[0-9]{2}(#BASISBETRAG=-?[0-9]+\.[0-9]{2})?#$`)
	betweenHashes  = regexp.MustCompile(`#.+#`)
	lineBreakFirst = regexp.MustCompile(`^\s*\n`)
)

func xmlSpace(r rune) bool { return r == ' ' || r == '\t' || r == '\r' || r == '\n' }

// discountLines returns the lines of the terms that start with "#", with their space normalized.
func discountLines(terms string) []string {
	var out []string
	for _, l := range strings.Split(terms, "\n") {
		if l = strings.Join(strings.FieldsFunc(l, xmlSpace), " "); strings.HasPrefix(l, "#") {
			out = append(out, l)
		}
	}
	return out
}

// paymentTerms are the terms as they go into the XML. A discount line ends with a line break there,
// also the last one, whose break a form trims.
func paymentTerms(terms string) string {
	if len(discountLines(terms)) > 0 && !strings.HasSuffix(terms, "\n") {
		return terms + "\n"
	}
	return terms
}

// discountLinesValid is the check of BR-DE-18, which the library does not make.
func discountLinesValid(terms string) bool {
	terms = paymentTerms(terms)
	lines := discountLines(terms)
	if len(lines) == 0 {
		return true
	}
	for _, l := range lines {
		if !discountLine.MatchString(l) {
			return false
		}
	}
	rest := betweenHashes.Split(terms, -1)
	return lineBreakFirst.MatchString(rest[len(rest)-1])
}

func missingFields(p docpayload.FrozenPayloadV3, profile string) []string {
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
			need("seller.vat_id", hasCountryPrefix(v))
		}
		if v := p.Customer.VATID; v != "" {
			need("customer.vat_id", hasCountryPrefix(v))
		}
	}
	// An amount that is due needs a day or terms (BR-CO-25).
	need("due_date", p.Cash != nil || p.Totals.GrandTotalCents <= 0 || p.DueDate != "" || p.PaymentTerms != "")
	if profile == docpayload.ProfileXRechnung {
		filled("seller.phone", p.Seller.Phone)
		filled("seller.email", p.Seller.Email)
		need("customer.email", p.EInvoice.BuyerAddress.Address != "")
		filled("buyer_reference", p.EInvoice.BuyerReference)
		if p.Cash == nil {
			filled("seller.iban", p.Seller.IBAN)
		}
		need("payment_terms", discountLinesValid(p.PaymentTerms))
	}
	return slices.Compact(missing)
}

// brokenRules writes the XML and checks it with the rules of the library.
func brokenRules(p docpayload.FrozenPayloadV5, profile string) []string {
	data, err := WriteDocument(p, profile)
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
