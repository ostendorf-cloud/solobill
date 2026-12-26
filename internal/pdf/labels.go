// SPDX-License-Identifier: Elastic-2.0

package pdf

import "github.com/ostendorf-cloud/solobill/internal/docpayload"

// labels are the fixed texts of the template in one language. They are
// product content: German and English, chosen by the document language.
type labels struct {
	Title             string
	QuoteTitle        string
	CorrectionTitle   string
	CancellationTitle string
	// CorrectionSentence and CancellationSentence name the original: its number, then its date.
	CorrectionSentence   string
	CancellationSentence string
	QuoteNumber          string
	ValidUntil           string
	Watermark            string
	Number               string
	Date                 string
	ServiceDate          string
	ServicePeriod        string
	PeriodTo             string
	CustomerNumber       string
	CustomerReference    string
	CustomerVATID        string
	DueDate              string
	Position             string
	Description          string
	Quantity             string
	Unit                 string
	UnitPrice            string
	VATRate              string
	Amount               string
	Discount             string
	NetTotal             string
	DocumentDiscount     string
	NetAfterDiscount     string
	VATOn                string
	VAT                  string
	GrandTotal           string
	PaymentTerms         string
	Notes                string
	Page                 string
	PageOf               string
	Phone                string
	Email                string
	Web                  string
	TaxNumber            string
	VATID                string
	KleinunternehmerID   string
	Bank                 string
	IBAN                 string
	BIC                  string
	Countries            map[string]string
	// Units are the printed names of the units of a line.
	Units map[string]string
}

// unit is the printed name of a unit. A unit the labels do not know prints as it is.
func (l labels) unit(u string) string {
	if name, ok := l.Units[u]; ok {
		return name
	}

	return u
}

var labelsByLanguage = map[string]labels{
	docpayload.LanguageGerman: {
		Title:                "Rechnung",
		QuoteTitle:           "Angebot",
		CorrectionTitle:      "Rechnungskorrektur",
		CancellationTitle:    "Stornierung",
		CorrectionSentence:   "Diese Rechnungskorrektur ersetzt die Rechnung %s vom %s.",
		CancellationSentence: docpayload.CancellationSentence(docpayload.LanguageGerman),
		QuoteNumber:          "Angebotsnummer",
		ValidUntil:           "Gültig bis",
		Watermark:            "Entwurf",
		Number:               "Rechnungsnummer",
		Date:                 "Datum",
		ServiceDate:          "Leistungsdatum",
		ServicePeriod:        "Leistungszeitraum",
		PeriodTo:             "bis",
		CustomerNumber:       "Kundennummer",
		CustomerReference:    "Ihre Referenz",
		CustomerVATID:        "Ihre USt-IdNr.",
		DueDate:              "Zahlbar bis",
		Position:             "Pos.",
		Description:          "Beschreibung",
		Quantity:             "Menge",
		Unit:                 "Einheit",
		UnitPrice:            "Einzelpreis",
		VATRate:              "USt.",
		Amount:               "Betrag",
		Discount:             "Rabatt",
		NetTotal:             "Summe netto",
		DocumentDiscount:     "Rabatt",
		NetAfterDiscount:     "Summe netto nach Rabatt",
		VATOn:                "auf",
		VAT:                  "Umsatzsteuer",
		GrandTotal:           "Gesamtbetrag",
		PaymentTerms:         "Zahlungsbedingungen",
		Notes:                "Hinweise",
		Page:                 "Seite",
		PageOf:               "von",
		Phone:                "Tel.",
		Email:                "E-Mail",
		Web:                  "Web",
		TaxNumber:            "Steuernummer",
		VATID:                "USt-IdNr.",
		KleinunternehmerID:   "Kleinunternehmer-ID",
		Bank:                 "Bank",
		IBAN:                 "IBAN",
		BIC:                  "BIC",
		Units:                map[string]string{"piece": "Stück", "hour": "Std.", "day": "Tage", "month": "Monate", "kilometer": "km", "flat_rate": "pauschal"},
		Countries: map[string]string{
			"AT": "Österreich", "BE": "Belgien", "CH": "Schweiz", "CZ": "Tschechien",
			"DE": "Deutschland", "DK": "Dänemark", "ES": "Spanien", "FI": "Finnland",
			"FR": "Frankreich", "GB": "Vereinigtes Königreich", "IE": "Irland",
			"IT": "Italien", "LU": "Luxemburg", "NL": "Niederlande", "NO": "Norwegen",
			"PL": "Polen", "PT": "Portugal", "SE": "Schweden", "US": "Vereinigte Staaten",
		},
	},
	docpayload.LanguageEnglish: {
		Title:                "Invoice",
		QuoteTitle:           "Quote",
		CorrectionTitle:      "Corrected invoice",
		CancellationTitle:    "Cancellation",
		CorrectionSentence:   "This corrected invoice replaces invoice %s of %s.",
		CancellationSentence: docpayload.CancellationSentence(docpayload.LanguageEnglish),
		QuoteNumber:          "Quote number",
		ValidUntil:           "Valid until",
		Watermark:            "Draft",
		Number:               "Invoice number",
		Date:                 "Date",
		ServiceDate:          "Date of supply",
		ServicePeriod:        "Service period",
		PeriodTo:             "to",
		CustomerNumber:       "Customer number",
		CustomerReference:    "Your reference",
		CustomerVATID:        "Your VAT ID",
		DueDate:              "Due date",
		Position:             "No.",
		Description:          "Description",
		Quantity:             "Qty",
		Unit:                 "Unit",
		UnitPrice:            "Unit price",
		VATRate:              "VAT",
		Amount:               "Amount",
		Discount:             "Discount",
		NetTotal:             "Net total",
		DocumentDiscount:     "Discount",
		NetAfterDiscount:     "Net total after discount",
		VATOn:                "on",
		VAT:                  "VAT",
		GrandTotal:           "Total",
		PaymentTerms:         "Payment terms",
		Notes:                "Notes",
		Page:                 "Page",
		PageOf:               "of",
		Phone:                "Phone",
		Email:                "Email",
		Web:                  "Web",
		TaxNumber:            "Tax number",
		VATID:                "VAT ID",
		KleinunternehmerID:   "Small business ID",
		Bank:                 "Bank",
		IBAN:                 "IBAN",
		BIC:                  "BIC",
		Units:                map[string]string{"piece": "pcs", "hour": "hrs", "day": "days", "month": "months", "kilometer": "km", "flat_rate": "flat"},
		Countries: map[string]string{
			"AT": "Austria", "BE": "Belgium", "CH": "Switzerland", "CZ": "Czechia",
			"DE": "Germany", "DK": "Denmark", "ES": "Spain", "FI": "Finland",
			"FR": "France", "GB": "United Kingdom", "IE": "Ireland",
			"IT": "Italy", "LU": "Luxembourg", "NL": "Netherlands", "NO": "Norway",
			"PL": "Poland", "PT": "Portugal", "SE": "Sweden", "US": "United States",
		},
	},
}
