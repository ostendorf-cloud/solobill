// SPDX-License-Identifier: Elastic-2.0

package bank

// The parser is ported from internal/importer of ostendorf-cloud/fintrack.

import (
	"bytes"
	"encoding/xml"
	"errors"
	"io"
	"slices"
	"strconv"
	"strings"
	"time"

	"golang.org/x/text/encoding/charmap"

	"github.com/ostendorf-cloud/solobill/internal/bookkeeping"
)

// namespace is the start of the namespace of camt.053, followed by the version.
const namespace = "urn:iso:std:iso:20022:tech:xsd:camt.053."

var camtVersions = []string{namespace + "001.02", namespace + "001.08"}

// The limits of a CAMT file, besides MaxTransactions entries. Each decoded element takes many
// times its bytes in memory, so they are counted before the file is decoded.
const (
	// maxRepeats bounds each other element that is kept as often as it comes.
	maxRepeats = 10 * MaxTransactions
	// maxDepth is far above the about ten levels of the format.
	maxDepth = 100
	// maxAttributes bounds the attributes of a file, counted by their equals signs.
	maxAttributes = 200000
)

type camtDocument struct {
	XMLName    xml.Name
	Statements []camtStatement `xml:"BkToCstmrStmt>Stmt"`
}

type camtStatement struct {
	IBAN     string        `xml:"Acct>Id>IBAN"`
	Other    string        `xml:"Acct>Id>Othr>Id"`
	Currency string        `xml:"Acct>Ccy"`
	Balances []camtBalance `xml:"Bal"`
	Entries  []camtEntry   `xml:"Ntry"`
}

type camtAmount struct {
	Value    string `xml:",chardata"`
	Currency string `xml:"Ccy,attr"`
}

type camtDate struct {
	Date     string `xml:"Dt"`
	DateTime string `xml:"DtTm"`
}

type camtBalance struct {
	Code      string     `xml:"Tp>CdOrPrtry>Cd"`
	Amount    camtAmount `xml:"Amt"`
	Indicator string     `xml:"CdtDbtInd"`
	Date      camtDate   `xml:"Dt"`
}

// camtStatus is a plain code in version 2 and a Cd child in version 8.
type camtStatus struct {
	Text string `xml:",chardata"`
	Code string `xml:"Cd"`
}

type camtParty struct {
	Name  string `xml:"Nm"`
	Party string `xml:"Pty>Nm"`
}

type camtDetails struct {
	Creditor     camtParty `xml:"RltdPties>Cdtr"`
	CreditorIBAN string    `xml:"RltdPties>CdtrAcct>Id>IBAN"`
	Debtor       camtParty `xml:"RltdPties>Dbtr"`
	DebtorIBAN   string    `xml:"RltdPties>DbtrAcct>Id>IBAN"`
	Remittance   []string  `xml:"RmtInf>Ustrd"`
}

type camtEntry struct {
	Amount      camtAmount    `xml:"Amt"`
	Indicator   string        `xml:"CdtDbtInd"`
	Status      camtStatus    `xml:"Sts"`
	Booking     camtDate      `xml:"BookgDt"`
	Value       camtDate      `xml:"ValDt"`
	Reference   string        `xml:"AcctSvcrRef"`
	Domain      string        `xml:"BkTxCd>Domn>Cd"`
	Family      string        `xml:"BkTxCd>Domn>Fmly>Cd"`
	SubFamily   string        `xml:"BkTxCd>Domn>Fmly>SubFmlyCd"`
	Proprietary string        `xml:"BkTxCd>Prtry>Cd"`
	Details     []camtDetails `xml:"NtryDtls>TxDtls"`
	Info        string        `xml:"AddtlNtryInf"`
}

// parseCAMT reads camt.053 of the versions 02 and 08. A broken file is refused as a whole. No
// error quotes the file.
func parseCAMT(data []byte) (Statement, error) {
	// A document type can declare entities, so a file with one is refused before it is decoded.
	if bytes.Contains(bytes.ToUpper(data), []byte("<!DOCTYPE")) {
		return Statement{}, unreadable()
	}
	if err := checkCAMTSize(data); err != nil {
		return Statement{}, err
	}
	var doc camtDocument
	// The error of the decoder can quote the input, so it is not passed on.
	if err := camtDecoder(data).Decode(&doc); err != nil {
		return Statement{}, unreadable()
	}
	if doc.XMLName.Local != "Document" || !slices.Contains(camtVersions, doc.XMLName.Space) || len(doc.Statements) == 0 {
		return Statement{}, unreadable()
	}
	out := Statement{Source: SourceCAMT053, Transactions: []Transaction{}}
	first := ""
	for i, s := range doc.Statements {
		id := identifier(s.IBAN)
		if id == "" {
			id = strings.TrimSpace(s.Other)
		}
		if id == "" {
			return Statement{}, unreadable()
		}
		if i > 0 && id != first {
			return Statement{}, otherAccount()
		}
		first = id
		if c := strings.TrimSpace(s.Currency); c != "" && c != "EUR" {
			return Statement{}, otherCurrency()
		}
		if err := balances(&out, s.Balances); err != nil {
			return Statement{}, err
		}
		for _, e := range s.Entries {
			status := strings.TrimSpace(e.Status.Code)
			if status == "" {
				status = strings.TrimSpace(e.Status.Text)
			}
			// Only booked entries are kept.
			if status != "" && status != "BOOK" {
				out.Skipped++
				continue
			}
			t, err := camtTransaction(e)
			if err != nil {
				return Statement{}, err
			}
			if t.AmountCents == 0 {
				out.Skipped++
				continue
			}
			out.Transactions = append(out.Transactions, t)
		}
	}
	out.AccountIdentifier = cut(first)
	return out, nil
}

// balances takes the earliest opening and the latest closing balance of the statements. On one day,
// the first statement opens and the last one closes. The opening one of a statement is OPBD, or PRCD
// without it: the closing one of the day before.
func balances(out *Statement, all []camtBalance) error {
	var opening, previous *Balance
	for _, b := range all {
		code := strings.TrimSpace(b.Code)
		if code != "OPBD" && code != "PRCD" && code != "CLBD" {
			continue
		}
		cents, err := camtSigned(b.Amount, b.Indicator)
		if err != nil {
			return err
		}
		date, ok := camtDay(b.Date)
		if !ok {
			return unreadable()
		}
		found := Balance{Cents: cents, Date: date}
		switch code {
		case "OPBD":
			opening = &found
		case "PRCD":
			found.Date = date.AddDate(0, 0, 1)
			previous = &found
		default:
			if out.Closing == nil || !date.Before(out.Closing.Date) {
				out.Closing = &found
			}
		}
	}
	if opening == nil {
		opening = previous
	}
	if opening != nil && (out.Opening == nil || opening.Date.Before(out.Opening.Date)) {
		out.Opening = opening
	}
	return nil
}

func camtDecoder(data []byte) *xml.Decoder {
	decoder := xml.NewDecoder(bytes.NewReader(bytes.TrimPrefix(data, byteOrderMark)))
	decoder.CharsetReader = func(label string, input io.Reader) (io.Reader, error) {
		switch strings.ToLower(label) {
		case "iso-8859-1":
			return charmap.ISO8859_1.NewDecoder().Reader(input), nil
		case "windows-1252":
			return charmap.Windows1252.NewDecoder().Reader(input), nil
		}
		return nil, errors.New("unsupported charset")
	}
	return decoder
}

// checkCAMTSize reads the file token by token and stops at the first element over a limit, so that
// an oversized file is never decoded.
func checkCAMTSize(data []byte) error {
	if bytes.Count(data, []byte("=")) > maxAttributes {
		return unreadable()
	}
	// The elements the decoder keeps every one of.
	limits := map[string]int{"Ntry": MaxTransactions, "Stmt": maxRepeats, "Bal": maxRepeats, "TxDtls": maxRepeats, "Ustrd": maxRepeats}
	counts := map[string]int{}
	depth := 0
	decoder := camtDecoder(data)
	for {
		token, err := decoder.Token()
		if errors.Is(err, io.EOF) {
			return nil
		}
		if err != nil {
			return unreadable()
		}
		switch t := token.(type) {
		case xml.StartElement:
			if depth++; depth > maxDepth {
				return unreadable()
			}
			name := t.Name.Local
			limit, kept := limits[name]
			if !kept {
				continue
			}
			if counts[name]++; counts[name] > limit {
				if name == "Ntry" {
					return TooLarge()
				}
				return unreadable()
			}
		case xml.EndElement:
			depth--
		}
	}
}

// camtSigned applies the credit or debit indicator to the unsigned amount. A reversal has the
// indicator of the money that moves, so it needs no rule of its own.
func camtSigned(amount camtAmount, indicator string) (int64, error) {
	cents, ok := centsOf(strings.TrimSpace(amount.Value))
	if !ok {
		return 0, unreadable()
	}
	switch strings.TrimSpace(amount.Currency) {
	case "EUR":
	case "":
		return 0, unreadable()
	default:
		return 0, otherCurrency()
	}
	switch strings.TrimSpace(indicator) {
	case "CRDT":
		return cents, nil
	case "DBIT":
		return -cents, nil
	}
	return 0, unreadable()
}

// centsOf reads an amount without a sign, such as "12", "12.5" or "12.50000". More than two
// decimal places other than zeros are no amount.
func centsOf(s string) (int64, bool) {
	whole, fraction, _ := strings.Cut(s, ".")
	if !digits(whole) || (fraction != "" && !digits(fraction)) {
		return 0, false
	}
	fraction = strings.TrimRight(fraction, "0")
	if len(fraction) > 2 {
		return 0, false
	}
	whole = strings.TrimLeft(whole, "0")
	// MaxAmount has 13 digits, so a longer number would be too large and might overflow.
	if len(whole) > 13 {
		return 0, false
	}
	cents, err := strconv.ParseInt("0"+whole+(fraction + "00")[:2], 10, 64)
	return cents, err == nil && cents <= bookkeeping.MaxAmount
}

func digits(s string) bool {
	return s != "" && strings.Trim(s, "0123456789") == ""
}

// camtDay takes a date or the date part of a date and time.
func camtDay(d camtDate) (time.Time, bool) {
	value := strings.TrimSpace(d.Date)
	if value == "" {
		value = strings.TrimSpace(d.DateTime)
	}
	if len(value) < len(time.DateOnly) {
		return time.Time{}, false
	}
	return dayOf(value[:len(time.DateOnly)])
}

// dayOf reads a date. An earlier year than 1900 is a broken file.
func dayOf(value string) (time.Time, bool) {
	t, err := time.Parse(time.DateOnly, value)
	return t, err == nil && t.Year() >= 1900
}

func camtTransaction(e camtEntry) (Transaction, error) {
	cents, err := camtSigned(e.Amount, e.Indicator)
	if err != nil {
		return Transaction{}, err
	}
	booking, ok := camtDay(e.Booking)
	if !ok {
		return Transaction{}, unreadable()
	}
	var value *time.Time
	if e.Value != (camtDate{}) {
		v, ok := camtDay(e.Value)
		if !ok {
			return Transaction{}, unreadable()
		}
		value = &v
	}
	// The other side is who was paid for a debit, and who paid for a credit.
	debit := strings.TrimSpace(e.Indicator) == "DBIT"
	var name, number string
	var remittance []string
	for _, d := range e.Details {
		party, account := d.Debtor, d.DebtorIBAN
		if debit {
			party, account = d.Creditor, d.CreditorIBAN
		}
		if name == "" {
			name = strings.TrimSpace(party.Name)
		}
		if name == "" {
			name = strings.TrimSpace(party.Party)
		}
		if number == "" {
			number = identifier(account)
		}
		for _, line := range d.Remittance {
			if line = strings.TrimSpace(line); line != "" {
				remittance = append(remittance, line)
			}
		}
	}
	purpose := strings.Join(remittance, " ")
	if purpose == "" {
		purpose = strings.TrimSpace(e.Info)
	}
	code := strings.TrimSpace(e.Proprietary)
	if domain := strings.TrimSpace(e.Domain); domain != "" {
		code = strings.Trim(domain+"-"+strings.TrimSpace(e.Family)+"-"+strings.TrimSpace(e.SubFamily), "-")
	}
	reference := strings.TrimSpace(e.Reference)
	if reference == "NONREF" {
		reference = ""
	}
	return Transaction{
		BookingDate: booking, ValueDate: value, AmountCents: cents, CounterpartyName: name,
		CounterpartyIdentifier: number, Purpose: purpose, BankReference: reference, BankCode: code,
		identity: []string{booking.Format(time.DateOnly), strconv.FormatInt(cents, 10), name, number, purpose, code},
	}, nil
}
