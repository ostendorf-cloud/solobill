// SPDX-License-Identifier: Elastic-2.0

package dataimport

import (
	"cmp"
	"fmt"
	"slices"
	"strconv"
	"time"
	"unicode/utf8"
)

// maxReference is the longest reference a row can have.
const maxReference = 100

// The types of a row of invoices.
const (
	typeInvoice      = "invoice"
	typeCorrection   = "correction"
	typeCancellation = "cancellation"
)

// The parsed rows. Their JSON is what a second run compares, so it holds the normalized values
// only: dates as 2006-01-02, amounts in cents, and no name of a file, whose hash is compared.
type (
	customerData struct {
		Name        string `json:"name"`
		NameLine2   string `json:"name_line2,omitempty"`
		Street      string `json:"street,omitempty"`
		PostalCode  string `json:"postal_code,omitempty"`
		City        string `json:"city,omitempty"`
		CountryCode string `json:"country_code,omitempty"`
		Email       string `json:"email,omitempty"`
		VATID       string `json:"vat_id,omitempty"`
		Language    string `json:"language,omitempty"`
	}
	invoiceData struct {
		ValidUntil   string `json:"valid_until,omitempty"`
		Status       string `json:"status,omitempty"`
		SourceQuote  string `json:"source_quote,omitempty"`
		Type         string `json:"type"`
		Corrects     string `json:"corrects,omitempty"`
		Customer     string `json:"customer"`
		IssueDate    string `json:"issue_date"`
		ServiceFrom  string `json:"service_from,omitempty"`
		ServiceTo    string `json:"service_to,omitempty"`
		DueDate      string `json:"due_date,omitempty"`
		TaxCase      string `json:"tax_case"`
		Net19        int64  `json:"net_19,omitempty"`
		VAT19        int64  `json:"vat_19,omitempty"`
		Net7         int64  `json:"net_7,omitempty"`
		VAT7         int64  `json:"vat_7,omitempty"`
		Net0         int64  `json:"net_0,omitempty"`
		Gross        int64  `json:"gross,omitempty"`
		Sequence     int64  `json:"sequence,omitempty"`
		SequenceYear int    `json:"sequence_year,omitempty"`
	}
	paymentData struct {
		Replace string `json:"replace_income,omitempty"`
		Invoice string `json:"invoice"`
		Date    string `json:"date"`
		Amount  int64  `json:"amount"`
		Account string `json:"account"`
		Note    string `json:"note,omitempty"`
		TaxYear int    `json:"tax_year,omitempty"`
	}
	incomeData struct {
		Date        string `json:"date"`
		Account     string `json:"account"`
		Description string `json:"description"`
		Category    string `json:"category"`
		VATRate     int32  `json:"vat_rate"`
		Gross       int64  `json:"gross"`
		ServiceFrom string `json:"service_from,omitempty"`
		ServiceTo   string `json:"service_to,omitempty"`
		TaxYear     int    `json:"tax_year,omitempty"`
	}
	expenseLineData struct {
		Category string `json:"category"`
		VATRate  int32  `json:"vat_rate"`
		Gross    int64  `json:"gross"`
		VAT      *int64 `json:"vat,omitempty"`
	}
	expenseData struct {
		Date        string            `json:"date"`
		Account     string            `json:"account"`
		Description string            `json:"description"`
		ServiceFrom string            `json:"service_from,omitempty"`
		ServiceTo   string            `json:"service_to,omitempty"`
		TaxYear     int               `json:"tax_year,omitempty"`
		Lines       []expenseLineData `json:"lines"`
	}
	assetData struct {
		Name         string `json:"name"`
		Group        string `json:"group"`
		Method       string `json:"method"`
		AcquiredOn   string `json:"acquired_on"`
		LifeMonths   *int32 `json:"useful_life_months,omitempty"`
		Price        int64  `json:"price"`
		VAT          *int64 `json:"vat,omitempty"`
		Expense      string `json:"expense,omitempty"`
		OpeningYear  int    `json:"opening_year,omitempty"`
		OpeningValue *int64 `json:"opening_value,omitempty"`
	}
	disposalData struct {
		Kind  string `json:"kind"`
		Date  string `json:"date"`
		Value *int64 `json:"value,omitempty"`
	}
)

// item is one thing to import: a row of a table, or the rows of one expense.
type item[T any] struct {
	// ref is how a second run knows the item: the reference, the number of an invoice or the asset
	// of a disposal.
	ref  string
	rows []*record
	data T
	// file is the original of an invoice or the receipt of a booking.
	file *entry
}

func (i *item[T]) first() *record { return i.rows[0] }

func (i *item[T]) broken() bool {
	return slices.ContainsFunc(i.rows, func(r *record) bool { return r.broken })
}

// batch is what the tables of an archive hold.
type batch struct {
	customers []*item[customerData]
	quotes    []*item[invoiceData]
	invoices  []*item[invoiceData]
	payments  []*item[paymentData]
	incomes   []*item[incomeData]
	expenses  []*item[expenseData]
	assets    []*item[assetData]
	disposals []*item[disposalData]
	// rows are the rows of each table, and sums what their amounts add up to.
	rows map[string][]*record
	sums map[string]int64
	// unread are the tables that could not be read, so a row that needs one of theirs is not told
	// that the reference is unknown.
	unread map[string]bool
}

// cells reads the cells of a row and reports what is wrong with them.
type cells struct {
	*record
	report *Report
}

func (c cells) fail(column, code, detail string) {
	c.broken = true
	c.report.add(Problem{Severity: SeverityError, Table: c.table, Row: c.line, Column: column, Code: code, Detail: detail})
}

func (c cells) text(column string) string { return c.cells[column] }

func (c cells) required(column string) string {
	v := c.cells[column]
	if v == "" {
		c.fail(column, ValueMissing, "")
	}
	return v
}

func (c cells) reference() string {
	const column = "reference"
	v := c.required(column)
	if utf8.RuneCountInString(v) > maxReference {
		c.fail(column, ValueInvalid, "at most 100 characters")
	}
	return v
}

// date returns the normalized date of an optional column, empty for an empty cell.
func (c cells) date(column string) string {
	v := c.cells[column]
	if v == "" {
		return ""
	}
	d, ok := parseDate(v)
	if !ok {
		c.fail(column, ValueInvalid, "a date such as 2025-03-31 or 31.03.2025")
		return ""
	}
	return d.Format(time.DateOnly)
}

func (c cells) requiredDate(column string) string {
	c.required(column)
	return c.date(column)
}

// amount returns the cents of an optional column, nil for an empty cell.
func (c cells) amount(column string) *int64 {
	v := c.cells[column]
	if v == "" {
		return nil
	}
	cents, ok := parseAmount(v)
	if !ok {
		c.fail(column, ValueInvalid, "an amount such as 1234.56, without a thousands separator")
		return nil
	}
	return &cents
}

func (c cells) cents(column string) int64 {
	if v := c.amount(column); v != nil {
		return *v
	}
	return 0
}

func (c cells) requiredCents(column string) int64 {
	c.required(column)
	return c.cents(column)
}

func (c cells) rate(column string) int32 {
	v := c.required(column)
	rate, ok := parseRate(v)
	if v != "" && !ok {
		c.fail(column, ValueInvalid, "0, 7 or 19")
	}
	return rate
}

// number returns a whole number of an optional column, 0 for an empty cell.
func (c cells) number(column string, least, most int32) int32 {
	v := c.cells[column]
	if v == "" {
		return 0
	}
	n, err := strconv.ParseInt(v, 10, 32)
	if err != nil || n < int64(least) || n > int64(most) {
		c.fail(column, ValueInvalid, fmt.Sprintf("%d to %d", least, most))
		return 0
	}
	return int32(n)
}

func (c cells) year(column string) int { return int(c.number(column, 2000, 2999)) }

// parse reads the tables of the archive.
func parse(a *archive, report *Report) (*batch, error) {
	b := &batch{rows: map[string][]*record{}, sums: map[string]int64{}, unread: map[string]bool{}}
	for _, name := range a.names {
		if base, ok := tableFile(a, name); ok && !slices.ContainsFunc(Tables, func(t Table) bool { return t.Name+".csv" == base }) {
			a.files[name].used = true
			report.add(Problem{Severity: SeverityError, Table: base, Code: TableUnknown})
		}
	}
	for _, t := range Tables {
		e := a.files[a.folder+t.Name+".csv"]
		if e == nil {
			continue
		}
		e.used = true
		if e.size > MaxTableSize {
			report.add(Problem{Severity: SeverityError, Table: t.Name, Code: FileTooLarge, Detail: "at most 5 MiB"})
			b.unread[t.Name] = true
			continue
		}
		content, err := e.read(MaxTableSize)
		if err != nil {
			return nil, err
		}
		rows, ok, err := readTable(t, content, report)
		if err != nil {
			return nil, err
		}
		b.unread[t.Name] = !ok
		b.rows[t.Name] = rows
	}
	b.parseCustomers(report)
	b.parseInvoices(a, report)
	b.parseBookings(a, report)
	b.parseAssets(report)
	return b, nil
}

// tableFile returns the base name of a CSV file in the folder of the tables.
func tableFile(a *archive, name string) (string, bool) {
	if !isTable(name) || len(name) <= len(a.folder) {
		return "", false
	}
	return name[len(a.folder):], true
}

// add appends an item and reports a reference that an earlier row has.
func add[T any](list *[]*item[T], seen map[string]bool, column string, i *item[T], c cells) {
	if i.ref != "" && seen[i.ref] {
		c.fail(column, ReferenceDuplicate, "")
		// The first row keeps the reference.
		i.ref = ""
	}
	seen[i.ref] = true
	*list = append(*list, i)
}

func (b *batch) parseCustomers(report *Report) {
	seen := map[string]bool{}
	for _, r := range b.rows[Customers] {
		c := cells{r, report}
		i := &item[customerData]{ref: c.reference(), rows: []*record{r}, data: customerData{
			Name: c.required("name"), NameLine2: c.text("name_line2"), Street: c.text("street"),
			PostalCode: c.text("postal_code"), City: c.text("city"), CountryCode: cmp.Or(c.text("country_code"), "DE"),
			Email: c.text("email"), VATID: c.text("vat_id"), Language: c.text("language"),
		}}
		add(&b.customers, seen, "reference", i, c)
	}
}

func (b *batch) parseInvoices(a *archive, report *Report) {
	seen := map[string]bool{}
	for _, r := range slices.Concat(b.rows[Quotes], b.rows[Invoices]) {
		c := cells{r, report}
		d := invoiceData{
			Type: cmp.Or(c.text("type"), typeInvoice), Corrects: c.text("corrects"), Customer: c.required("customer"),
			IssueDate: c.requiredDate("issue_date"), ServiceFrom: c.date("service_from"), ServiceTo: c.date("service_to"),
			DueDate: c.date("due_date"), TaxCase: cmp.Or(c.text("tax_case"), "domestic"),
			Net19: c.cents("net_19"), VAT19: c.cents("vat_19"), Net7: c.cents("net_7"), VAT7: c.cents("vat_7"),
			Net0: c.cents("net_0"), Sequence: int64(c.number("sequence", 1, 999_999_999)), SequenceYear: c.year("sequence_year"),
		}
		i := &item[invoiceData]{ref: c.required("number"), rows: []*record{r}}
		if d.Type == typeCancellation {
			d.Gross = c.cents("gross")
		} else {
			d.Gross = c.requiredCents("gross")
		}
		b.sums[r.table] += d.Gross
		dest := &b.invoices
		if r.table == Quotes {
			dest = &b.quotes
			d.ValidUntil = c.requiredDate("valid_until")
			d.Status = c.required("status")
			if !slices.Contains([]string{"open", "accepted", "declined"}, d.Status) {
				c.fail("status", ValueInvalid, "open, accepted or declined")
			}
		} else {
			d.SourceQuote = c.text("source_quote")
			if d.SourceQuote != "" && d.Type != typeInvoice {
				c.fail("source_quote", ValueInvalid, "only an invoice can name a quote")
			}
		}
		checkInvoice(c, d)
		i.data = d
		if name := c.required("file"); name != "" {
			if i.file = a.find(name); i.file == nil {
				c.fail("file", FileMissing, "")
			} else {
				i.file.used = true
			}
		}
		add(dest, seen, "number", i, c)
	}
}

// checkInvoice checks what the cells of one row have to each other.
func checkInvoice(c cells, d invoiceData) {
	switch d.Type {
	case typeInvoice:
		if d.Corrects != "" {
			c.fail("corrects", ValueInvalid, "only a correction and a cancellation correct an invoice")
		}
	case typeCorrection, typeCancellation:
		if d.Corrects == "" {
			c.fail("corrects", ValueMissing, "")
		}
	default:
		c.fail("type", ValueInvalid, "invoice, correction or cancellation")
		return
	}
	if (d.ServiceFrom == "") != (d.ServiceTo == "") || d.ServiceFrom > d.ServiceTo {
		c.fail("service_to", ValueInvalid, "both dates of the service period in order, or neither")
	}
	amounts := []int64{d.Net19, d.VAT19, d.Net7, d.VAT7, d.Net0, d.Gross}
	if d.Type == typeCancellation {
		if slices.ContainsFunc(amounts, func(v int64) bool { return v != 0 }) {
			c.fail("gross", ValueInvalid, "a cancellation has no amounts")
		}
		return
	}
	if slices.ContainsFunc(amounts, func(v int64) bool { return v < 0 }) {
		c.fail("gross", ValueInvalid, "no amount of an invoice is below 0")
		return
	}
	if d.Gross == 0 && !c.broken {
		c.fail("gross", ValueInvalid, "above 0")
	}
	if !c.broken && d.Net19+d.VAT19+d.Net7+d.VAT7+d.Net0 != d.Gross {
		c.fail("gross", TotalsDiffer, "")
	}
}

func (b *batch) parseBookings(a *archive, report *Report) {
	seen := map[string]bool{}
	for _, r := range b.rows[Payments] {
		c := cells{r, report}
		i := &item[paymentData]{ref: c.reference(), rows: []*record{r}, data: paymentData{
			Replace: c.text("replace_income"), Invoice: c.required("invoice"), Date: c.requiredDate("date"), Amount: c.requiredCents("amount"),
			Account: c.text("account"), Note: c.text("note"), TaxYear: c.year("tax_year"),
		}}
		if !r.broken && (day(i.data.Date).Year() >= firstYear || i.data.TaxYear >= firstYear) {
			c.required("account")
		}
		if i.data.Amount == 0 && !r.broken {
			c.fail("amount", ValueInvalid, "not 0")
		}
		b.sums[Payments] += i.data.Amount
		add(&b.payments, seen, "reference", i, c)
	}
	seen = map[string]bool{}
	for _, r := range b.rows[OtherIncome] {
		c := cells{r, report}
		i := &item[incomeData]{ref: c.reference(), rows: []*record{r}, data: incomeData{
			Date: c.requiredDate("date"), Account: c.required("account"), Description: c.required("description"),
			Category: c.required("category"), VATRate: c.rate("vat_rate"), Gross: c.requiredCents("gross"),
			ServiceFrom: c.date("service_from"), ServiceTo: c.date("service_to"), TaxYear: c.year("tax_year"),
		}}
		i.file = c.receiptFile(a, c.text("file"))
		b.sums[OtherIncome] += i.data.Gross
		add(&b.incomes, seen, "reference", i, c)
	}
	b.parseExpenses(a, report)
}

// parseExpenses makes one expense of the rows with the same reference.
func (b *batch) parseExpenses(a *archive, report *Report) {
	byRef := map[string]*item[expenseData]{}
	// files are the names the first row of each expense gives.
	files := map[*item[expenseData]]string{}
	for _, r := range b.rows[Expenses] {
		c := cells{r, report}
		ref := c.reference()
		head := expenseData{
			Date: c.requiredDate("date"), Account: c.required("account"), Description: c.required("description"),
			ServiceFrom: c.date("service_from"), ServiceTo: c.date("service_to"), TaxYear: c.year("tax_year"),
		}
		line := expenseLineData{Category: c.required("category"), VATRate: c.rate("vat_rate"), Gross: c.requiredCents("gross"), VAT: c.amount("vat")}
		b.sums[Expenses] += line.Gross
		name := c.required("file")
		file := c.receiptFile(a, name)
		i := byRef[ref]
		if i == nil || ref == "" {
			i = &item[expenseData]{ref: ref, data: head, file: file}
			byRef[ref], files[i] = i, name
			b.expenses = append(b.expenses, i)
		} else {
			first := i.data
			first.Lines = nil
			for column, same := range map[string]bool{
				"date": first.Date == head.Date, "account": first.Account == head.Account,
				"description": first.Description == head.Description, "service_from": first.ServiceFrom == head.ServiceFrom,
				"service_to": first.ServiceTo == head.ServiceTo, "tax_year": first.TaxYear == head.TaxYear, "file": files[i] == name,
			} {
				if !same && !r.broken {
					c.fail(column, ValueInvalid, "not as in the first row of the expense")
				}
			}
		}
		i.rows = append(i.rows, r)
		i.data.Lines = append(i.data.Lines, line)
	}
	for _, i := range b.expenses {
		// The order of the lines is not part of what the expense says.
		slices.SortStableFunc(i.data.Lines, func(x, y expenseLineData) int {
			return cmp.Or(cmp.Compare(x.Category, y.Category), cmp.Compare(x.VATRate, y.VATRate))
		})
	}
}

func (b *batch) parseAssets(report *Report) {
	seen := map[string]bool{}
	for _, r := range b.rows[Assets] {
		c := cells{r, report}
		d := assetData{
			Name: c.required("name"), Group: c.required("group"), Method: c.required("method"),
			AcquiredOn: c.requiredDate("acquired_on"), Price: c.requiredCents("price"), VAT: c.amount("vat"),
			Expense: c.text("expense"), OpeningYear: c.year("opening_year"), OpeningValue: c.amount("opening_value"),
		}
		if months := c.number("useful_life_months", 1, 600); months != 0 {
			d.LifeMonths = &months
		}
		opening := c.text("opening_year") != "" || c.text("opening_value") != ""
		switch {
		case (d.Expense != "") == opening:
			c.fail("expense", ValueInvalid, "either expense or opening_year and opening_value")
		case opening && (c.text("opening_year") == "" || c.text("opening_value") == ""):
			c.fail("opening_value", ValueMissing, "opening_year and opening_value belong together")
		case opening && d.VAT != nil:
			c.fail("vat", ValueInvalid, "only for a purchase line at 0 %")
		}
		b.sums[Assets] += d.Price
		add(&b.assets, seen, "reference", &item[assetData]{ref: c.reference(), rows: []*record{r}, data: d}, c)
	}
	seen = map[string]bool{}
	for _, r := range b.rows[Disposals] {
		c := cells{r, report}
		i := &item[disposalData]{ref: c.required("asset"), rows: []*record{r}, data: disposalData{
			Kind: c.required("kind"), Date: c.requiredDate("date"), Value: c.amount("value"),
		}}
		if i.data.Value != nil {
			b.sums[Disposals] += *i.data.Value
		}
		add(&b.disposals, seen, "asset", i, c)
	}
}

func (c cells) receiptFile(a *archive, name string) *entry {
	if name == "" {
		return nil
	}
	file := a.find(name)
	if file == nil {
		c.fail("file", FileMissing, "")
	} else {
		file.used = true
	}
	return file
}
