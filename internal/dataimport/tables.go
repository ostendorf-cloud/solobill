// SPDX-License-Identifier: Elastic-2.0

package dataimport

import (
	"archive/zip"
	"bytes"
	"fmt"
	"strings"
)

// The names of the tables.
const (
	Customers   = "customers"
	Quotes      = "quotes"
	Invoices    = "invoices"
	Payments    = "payments"
	OtherIncome = "other_income"
	Expenses    = "expenses"
	Assets      = "assets"
	Disposals   = "disposals"
)

// Table is one CSV table of the format. The header of a file holds every column, in any order.
type Table struct {
	Name    string
	Columns []string
}

// Tables are the tables in the order they are read in.
var Tables = []Table{
	table(Customers, "reference;name;name_line2;street;postal_code;city;country_code;email;vat_id;language"),
	table(Quotes, "number;customer;issue_date;valid_until;status;tax_case;net_19;vat_19;net_7;vat_7;net_0;gross;sequence;sequence_year;file"),
	table(Invoices, "number;type;corrects;customer;issue_date;service_from;service_to;due_date;tax_case;"+
		"net_19;vat_19;net_7;vat_7;net_0;gross;sequence;sequence_year;file;source_quote"),
	table(Payments, "reference;invoice;date;amount;account;note;tax_year;replace_income"),
	table(OtherIncome, "reference;date;account;description;category;vat_rate;gross;service_from;service_to;tax_year;file"),
	table(Expenses, "reference;date;account;description;category;vat_rate;gross;vat;service_from;service_to;file;tax_year"),
	table(Assets, "reference;name;group;method;acquired_on;useful_life_months;price;vat;expense;opening_year;opening_value"),
	table(Disposals, "asset;kind;date;value"),
}

func table(name, header string) Table { return Table{Name: name, Columns: strings.Split(header, ";")} }

// Template is a ZIP with every table and only its header.
func Template() ([]byte, error) {
	var out bytes.Buffer
	z := zip.NewWriter(&out)
	for _, t := range Tables {
		w, err := z.Create(t.Name + ".csv")
		if err != nil {
			return nil, fmt.Errorf("add the table %s: %w", t.Name, err)
		}
		if _, err := w.Write([]byte(strings.Join(t.Columns, ";") + "\r\n")); err != nil {
			return nil, fmt.Errorf("write the table %s: %w", t.Name, err)
		}
	}
	if err := z.Close(); err != nil {
		return nil, fmt.Errorf("close the template: %w", err)
	}
	return out.Bytes(), nil
}
