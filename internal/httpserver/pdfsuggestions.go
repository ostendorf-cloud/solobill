// SPDX-License-Identifier: Elastic-2.0

package httpserver

import (
	"bytes"
	"encoding/csv"
	"errors"
	"fmt"
	"io"
	"regexp"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/ostendorf-cloud/solobill/internal/api/gen"
	"github.com/ostendorf-cloud/solobill/internal/dataimport"
	"github.com/ostendorf-cloud/solobill/internal/einvoice"
	"github.com/ostendorf-cloud/solobill/internal/problem"
)

var (
	numberLabel = regexp.MustCompile(`(?i)(rechnung|angebot|invoice|quote)(?:s?(?:nummer|[ .-]*nr\.?| no\.?))?\s*[:#]?\s+([A-Z0-9][A-Z0-9._/-]{0,99})`)
	dateLabel   = regexp.MustCompile(`(?i)(?:datum|date)\s*:?\s*(\d{2}\.\d{2}\.\d{4}|\d{4}-\d{2}-\d{2})`)
	grossLabel  = regexp.MustCompile(`(?i)(?:gesamtbetrag|brutto|total)\s*:?\s*(?:EUR\s*)?([0-9]+[.,][0-9]{2})\b`)
)

func suggest(d *gen.PdfReview, k, v, source string) {
	if v == "" {
		return
	}
	if old := d.Fields[k]; old != "" {
		if old != v {
			d.Warnings = append(d.Warnings, "conflict:"+k)
		}
		return
	}
	d.Fields[k] = v
	d.Sources[k] = source
}

func suggestPDF(r einvoice.Received, id string) gen.PdfReview {
	d := gen.PdfReview{Id: id, Kind: "invoice", Fields: gen.PdfFields{}, Sources: map[string]string{}, Customer: map[string]string{}, Warnings: []string{}, Payments: []map[string]string{}}
	euros := func(n int64) string { return fmt.Sprintf("%d.%02d", n/100, n%100) }
	if x := r.Invoice; x != nil {
		if x.Currency != "EUR" || x.TypeCode != "380" {
			d.Warnings = append(d.Warnings, "unsupported")
		} else {
			suggest(&d, "number", x.Number, "xml")
			suggest(&d, "gross", euros(x.GrossCents), "xml")
			for k, date := range map[string]*time.Time{"issue_date": x.IssueDate, "due_date": x.DueDate, "service_from": x.ServiceFrom, "service_to": x.ServiceTo} {
				if date != nil {
					suggest(&d, k, date.Format(time.DateOnly), "xml")
				}
			}
			d.Customer = map[string]string{"name": x.Buyer.Name, "street": x.Buyer.Street, "postal_code": x.Buyer.PostalCode, "city": x.Buyer.City, "country_code": x.Buyer.CountryCode, "vat_id": x.Buyer.VATID}
			d.Sources["customer"] = "xml"
			for _, tax := range x.Taxes {
				switch tax.RatePermyriad {
				case 0, 700, 1900:
					rate := fmt.Sprint(tax.RatePermyriad / 100)
					suggest(&d, "net_"+rate, euros(tax.BasisCents), "xml")
					if rate != "0" {
						suggest(&d, "vat_"+rate, euros(tax.TaxCents), "xml")
					}
				default:
					d.Warnings = append(d.Warnings, "unsupported")
				}
			}
		}
	}
	if m := numberLabel.FindStringSubmatch(r.PDFText); m != nil {
		if strings.EqualFold(m[1], "angebot") || strings.EqualFold(m[1], "quote") {
			if r.Invoice == nil {
				d.Kind = "quote"
			} else {
				d.Warnings = append(d.Warnings, "conflict:kind")
			}
		}
		suggest(&d, "number", m[2], "pdf")
	}
	if m := dateLabel.FindStringSubmatch(r.PDFText); m != nil {
		date := m[1]
		if dt, err := time.Parse("02.01.2006", date); err == nil {
			date = dt.Format(time.DateOnly)
		}
		suggest(&d, "issue_date", date, "pdf")
	}
	if m := grossLabel.FindStringSubmatch(r.PDFText); m != nil {
		suggest(&d, "gross", strings.ReplaceAll(m[1], ",", "."), "pdf")
	}
	if len(d.Fields) == 0 {
		d.Warnings = append(d.Warnings, "manual")
	}
	return d
}

func (u pdfUpload) matchLists() error {
	invalid := problem.Invalid("lists", "Expected UTF-8 CSV with a unique number and document type")
	rows := map[string][]map[string]string{}
	for _, b := range u.lists {
		if !utf8.Valid(b) {
			return invalid
		}
		r := csv.NewReader(bytes.NewReader(bytes.TrimPrefix(b, []byte("\xef\xbb\xbf"))))
		if bytes.Contains(bytes.SplitN(b, []byte("\n"), 2)[0], []byte(";")) {
			r.Comma = ';'
		}
		header, err := r.Read()
		if err != nil || len(header) > 60 {
			return invalid
		}
		aliases := map[string]string{"belegnummer": "number", "rechnungsnummer": "number", "angebotsnummer": "number", "nummer": "number", "belegdatum": "issue_date", "datum": "issue_date", "brutto": "gross", "gesamtbetrag": "gross", "belegtyp": "kind", "typ": "kind", "type": "kind"}
		kind := ""
		seen := map[string]bool{}
		for i, k := range header {
			k = strings.ToLower(strings.TrimSpace(k))
			switch k {
			case "angebotsnummer":
				kind = "quote"
			case "rechnungsnummer":
				kind = "invoice"
			}
			if aliases[k] != "" {
				k = aliases[k]
			}
			if seen[k] {
				return invalid
			}
			seen[k] = true
			header[i] = k
		}
		if !seen["number"] {
			return invalid
		}
		for i := 0; ; i++ {
			row, err := r.Read()
			if errors.Is(err, io.EOF) {
				break
			}
			if err != nil || i >= dataimport.MaxTableRows {
				return invalid
			}
			fields := map[string]string{"kind": kind}
			for j, v := range row {
				if len(v) > 1024 {
					return invalid
				}
				fields[header[j]] = strings.TrimSpace(v)
			}
			switch strings.ToLower(fields["kind"]) {
			case "rechnung", "invoice":
				fields["kind"] = "invoice"
			case "angebot", "quote":
				fields["kind"] = "quote"
			default:
				fields["kind"] = "unsupported"
			}
			key := fields["kind"] + "|" + fields["number"]
			rows[key] = append(rows[key], fields)
		}
	}
	counts := map[string]int{}
	for _, d := range u.review {
		counts[d.Kind+"|"+d.Fields["number"]]++
	}
	for i := range u.review {
		d := &u.review[i]
		key := d.Kind + "|" + d.Fields["number"]
		if len(u.lists) == 0 {
			continue
		}
		if len(rows["unsupported|"+d.Fields["number"]]) != 0 {
			d.Warnings = append(d.Warnings, "unsupported")
			continue
		}
		if d.Fields["number"] == "" || len(rows[key]) != 1 || counts[key] != 1 || u.source == "lexoffice" && d.Kind == "quote" {
			d.Warnings = append(d.Warnings, "unmatched")
			continue
		}
		for _, k := range []string{"issue_date", "gross", "net_0", "net_7", "net_19", "vat_7", "vat_19", "valid_until", "due_date", "service_from", "service_to"} {
			v := rows[key][0][k]
			if date, err := time.Parse("02.01.2006", v); err == nil {
				v = date.Format(time.DateOnly)
			}
			suggest(d, k, strings.ReplaceAll(v, ",", "."), "csv")
		}
	}
	return nil
}
