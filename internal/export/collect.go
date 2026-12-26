// SPDX-License-Identifier: Elastic-2.0

package export

import (
	"context"
	"fmt"
	"slices"
	"strconv"

	"github.com/google/uuid"

	"github.com/ostendorf-cloud/solobill/internal/db"
	"github.com/ostendorf-cloud/solobill/internal/db/sqlcgen"
	"github.com/ostendorf-cloud/solobill/internal/euer"
	"github.com/ostendorf-cloud/solobill/internal/invoice"
	"github.com/ostendorf-cloud/solobill/internal/vault"
)

const pageSize = 1000

// all reads every row of a table, a page at a time.
func all[T any](id func(T) uuid.UUID, fetch func(after uuid.UUID) ([]T, error)) ([]T, error) {
	out := []T{}
	after := uuid.Nil
	for {
		rows, err := fetch(after)
		if err != nil {
			return nil, err
		}
		out = append(out, rows...)
		if len(rows) < pageSize {
			return out, nil
		}
		after = id(rows[len(rows)-1])
	}
}

// read is one table of the database.
type read struct {
	name, description string
	run               func() (table, error)
}

// tableFrom reads a table and keeps its rows for the flat files.
func tableFrom[T any](name, description string, id func(T) uuid.UUID, keep *[]T, fetch func(after uuid.UUID) ([]T, error)) read {
	return read{name: name, description: description, run: func() (table, error) {
		rows, err := all(id, fetch)
		if err != nil {
			return table{}, fmt.Errorf("table %s: %w", name, err)
		}
		if keep != nil {
			*keep = rows
		}
		return tableOf(name, description, rows)
	}}
}

// books are the rows the flat files and the blobs are made from.
type books struct {
	businesses []sqlcgen.Business
	documents  []sqlcgen.ExportDocumentsRow
	pdfs       []sqlcgen.ExportDocumentPdfsRow
	xmls       []sqlcgen.ExportDocumentXmlsRow
	files      []sqlcgen.File
	accounts   []sqlcgen.MoneyAccount
	bookings   []sqlcgen.Booking
	lines      []sqlcgen.BookingLine
	manual     []sqlcgen.ManualAmount
	closings   []sqlcgen.ExportYearClosingsRow
	reopenings []sqlcgen.YearReopening
}

func (s *Service) collect(ctx context.Context, q *sqlcgen.Queries, b uuid.UUID, a *Archive) error {
	var k books
	page := int32(pageSize)
	reads := []read{
		tableFrom("businesses", "The business", func(r sqlcgen.Business) uuid.UUID { return r.ID }, &k.businesses,
			func(after uuid.UUID) ([]sqlcgen.Business, error) {
				return q.ExportBusinesses(ctx, sqlcgen.ExportBusinessesParams{ID: b, After: after, MaxRows: page})
			}),
		tableFrom("users", "The people of the business and those its rows name", func(r sqlcgen.User) uuid.UUID { return r.ID }, nil,
			func(after uuid.UUID) ([]sqlcgen.User, error) {
				return q.ExportUsers(ctx, sqlcgen.ExportUsersParams{BusinessID: b, After: after, MaxRows: page})
			}),
		tableFrom("memberships", "Who has which role", func(r sqlcgen.Membership) uuid.UUID { return r.ID }, nil,
			func(after uuid.UUID) ([]sqlcgen.Membership, error) {
				return q.ExportMemberships(ctx, sqlcgen.ExportMembershipsParams{BusinessID: b, After: after, MaxRows: page})
			}),
		tableFrom("invitations", "Invitations", func(r sqlcgen.Invitation) uuid.UUID { return r.ID }, nil,
			func(after uuid.UUID) ([]sqlcgen.Invitation, error) {
				return q.ExportInvitations(ctx, sqlcgen.ExportInvitationsParams{BusinessID: b, After: after, MaxRows: page})
			}),
		tableFrom("vat_regime_periods", "VAT periods", func(r sqlcgen.VatRegimePeriod) uuid.UUID { return r.ID }, nil,
			func(after uuid.UUID) ([]sqlcgen.VatRegimePeriod, error) {
				return q.ExportVatRegimePeriods(ctx, sqlcgen.ExportVatRegimePeriodsParams{BusinessID: b, After: after, MaxRows: page})
			}),
		tableFrom("customers", "Customers", func(r sqlcgen.Customer) uuid.UUID { return r.ID }, nil,
			func(after uuid.UUID) ([]sqlcgen.Customer, error) {
				return q.ExportCustomers(ctx, sqlcgen.ExportCustomersParams{BusinessID: b, After: after, MaxRows: page})
			}),
		tableFrom("documents", "Invoices, corrections, cancellations and quotes", func(r sqlcgen.ExportDocumentsRow) uuid.UUID { return r.ID }, &k.documents,
			func(after uuid.UUID) ([]sqlcgen.ExportDocumentsRow, error) {
				return q.ExportDocuments(ctx, sqlcgen.ExportDocumentsParams{BusinessID: b, After: after, MaxRows: page})
			}),
		tableFrom("document_lines", "Lines of the documents", func(r sqlcgen.DocumentLine) uuid.UUID { return r.ID }, nil,
			func(after uuid.UUID) ([]sqlcgen.DocumentLine, error) {
				return q.ExportDocumentLines(ctx, sqlcgen.ExportDocumentLinesParams{BusinessID: b, After: after, MaxRows: page})
			}),
		tableFrom("document_numbers", "Number series", func(r sqlcgen.DocumentNumber) uuid.UUID { return r.ID }, nil,
			func(after uuid.UUID) ([]sqlcgen.DocumentNumber, error) {
				return q.ExportDocumentNumbers(ctx, sqlcgen.ExportDocumentNumbersParams{BusinessID: b, After: after, MaxRows: page})
			}),
		tableFrom("document_pdfs", "The stored PDF of each issued document", func(r sqlcgen.ExportDocumentPdfsRow) uuid.UUID { return r.ID }, &k.pdfs,
			func(after uuid.UUID) ([]sqlcgen.ExportDocumentPdfsRow, error) {
				return q.ExportDocumentPdfs(ctx, sqlcgen.ExportDocumentPdfsParams{BusinessID: b, After: after, MaxRows: page})
			}),
		tableFrom("document_xmls", "The stored XRechnung of each document that has one", func(r sqlcgen.ExportDocumentXmlsRow) uuid.UUID { return r.ID }, &k.xmls,
			func(after uuid.UUID) ([]sqlcgen.ExportDocumentXmlsRow, error) {
				return q.ExportDocumentXmls(ctx, sqlcgen.ExportDocumentXmlsParams{BusinessID: b, After: after, MaxRows: page})
			}),
		tableFrom("money_accounts", "Bank accounts and cash", func(r sqlcgen.MoneyAccount) uuid.UUID { return r.ID }, &k.accounts,
			func(after uuid.UUID) ([]sqlcgen.MoneyAccount, error) {
				return q.ExportMoneyAccounts(ctx, sqlcgen.ExportMoneyAccountsParams{BusinessID: b, After: after, MaxRows: page})
			}),
		tableFrom("bookings", "Movements of money", func(r sqlcgen.Booking) uuid.UUID { return r.ID }, &k.bookings,
			func(after uuid.UUID) ([]sqlcgen.Booking, error) {
				return q.ExportBookings(ctx, sqlcgen.ExportBookingsParams{BusinessID: b, After: after, MaxRows: page})
			}),
		tableFrom("booking_lines", "The categories and VAT rates of the bookings", func(r sqlcgen.BookingLine) uuid.UUID { return r.ID }, &k.lines,
			func(after uuid.UUID) ([]sqlcgen.BookingLine, error) {
				return q.ExportBookingLines(ctx, sqlcgen.ExportBookingLinesParams{BusinessID: b, After: after, MaxRows: page})
			}),
		tableFrom("write_offs", "Written off rests of invoices", func(r sqlcgen.WriteOff) uuid.UUID { return r.ID }, nil,
			func(after uuid.UUID) ([]sqlcgen.WriteOff, error) {
				return q.ExportWriteOffs(ctx, sqlcgen.ExportWriteOffsParams{BusinessID: b, After: after, MaxRows: page})
			}),
		tableFrom("files", "Receipts and logos", func(r sqlcgen.File) uuid.UUID { return r.ID }, &k.files,
			func(after uuid.UUID) ([]sqlcgen.File, error) {
				return q.ExportFiles(ctx, sqlcgen.ExportFilesParams{BusinessID: b, After: after, MaxRows: page})
			}),
		tableFrom("assets", "The register of assets", func(r sqlcgen.Asset) uuid.UUID { return r.ID }, nil,
			func(after uuid.UUID) ([]sqlcgen.Asset, error) {
				return q.ExportAssets(ctx, sqlcgen.ExportAssetsParams{BusinessID: b, After: after, MaxRows: page})
			}),
		tableFrom("asset_reversals", "Reversed entries of the register", func(r sqlcgen.AssetReversal) uuid.UUID { return r.ID }, nil,
			func(after uuid.UUID) ([]sqlcgen.AssetReversal, error) {
				return q.ExportAssetReversals(ctx, sqlcgen.ExportAssetReversalsParams{BusinessID: b, After: after, MaxRows: page})
			}),
		tableFrom("asset_disposals", "Disposals of assets", func(r sqlcgen.AssetDisposal) uuid.UUID { return r.ID }, nil,
			func(after uuid.UUID) ([]sqlcgen.AssetDisposal, error) {
				return q.ExportAssetDisposals(ctx, sqlcgen.ExportAssetDisposalsParams{BusinessID: b, After: after, MaxRows: page})
			}),
		tableFrom("tax_year_assignments", "Bookings assigned to a year", func(r sqlcgen.TaxYearAssignment) uuid.UUID { return r.ID }, nil,
			func(after uuid.UUID) ([]sqlcgen.TaxYearAssignment, error) {
				return q.ExportTaxYearAssignments(ctx, sqlcgen.ExportTaxYearAssignmentsParams{BusinessID: b, After: after, MaxRows: page})
			}),
		tableFrom("manual_amounts", "Amounts entered by hand", func(r sqlcgen.ManualAmount) uuid.UUID { return r.ID }, &k.manual,
			func(after uuid.UUID) ([]sqlcgen.ManualAmount, error) {
				return q.ExportManualAmounts(ctx, sqlcgen.ExportManualAmountsParams{BusinessID: b, After: after, MaxRows: page})
			}),
		tableFrom("year_closings", "Closes of years", func(r sqlcgen.ExportYearClosingsRow) uuid.UUID { return r.ID }, &k.closings,
			func(after uuid.UUID) ([]sqlcgen.ExportYearClosingsRow, error) {
				return q.ExportYearClosings(ctx, sqlcgen.ExportYearClosingsParams{BusinessID: b, After: after, MaxRows: page})
			}),
		tableFrom("year_reopenings", "Reopened years", func(r sqlcgen.YearReopening) uuid.UUID { return r.ID }, &k.reopenings,
			func(after uuid.UUID) ([]sqlcgen.YearReopening, error) {
				return q.ExportYearReopenings(ctx, sqlcgen.ExportYearReopeningsParams{BusinessID: b, After: after, MaxRows: page})
			}),
		tableFrom("audit_events", "The log of changes", func(r sqlcgen.AuditEvent) uuid.UUID { return r.ID }, nil,
			func(after uuid.UUID) ([]sqlcgen.AuditEvent, error) {
				return q.ExportAuditEvents(ctx, sqlcgen.ExportAuditEventsParams{BusinessID: b, After: after, MaxRows: page})
			}),
	}
	tables := make([]table, 0, len(reads)+2)
	for _, r := range reads {
		t, err := r.run()
		if err != nil {
			return err
		}
		tables = append(tables, t)
	}
	if len(k.businesses) != 1 {
		return fmt.Errorf("the business %s is not there", b)
	}
	journal, statement, err := s.flat(ctx, q, b, &k)
	if err != nil {
		return err
	}
	tables = append(tables, journal, statement)

	firm := k.businesses[0]
	xml, err := index(firm.LegalName, firm.City, tables)
	if err != nil {
		return err
	}
	a.files = []memory{{"index.xml", xml}, {dtdName, dtd}, {"LIESMICH.txt", readme}}
	for _, t := range tables {
		a.files = append(a.files, memory{t.name + ".csv", t.csv()})
	}
	for _, c := range k.closings {
		figures, err := q.ExportClosingFigures(ctx, sqlcgen.ExportClosingFiguresParams{BusinessID: b, ID: c.ID})
		if err != nil {
			return fmt.Errorf("read the figures of a close: %w", err)
		}
		a.files = append(a.files, memory{fmt.Sprintf("closings/%d-%d.json", c.TaxYear, c.Revision), figures})
	}
	a.blobs = s.blobs(b, &k)
	return nil
}

// blobs are the files that are read one by one after the tables.
func (s *Service) blobs(b uuid.UUID, k *books) []blob {
	out := []blob{}
	row := func(fetch func(ctx context.Context, q *sqlcgen.Queries) ([]byte, error)) func(context.Context) ([]byte, error) {
		return func(ctx context.Context) (content []byte, err error) {
			err = db.InBusinessTx(ctx, s.Pool, b, func(q *sqlcgen.Queries) error {
				content, err = fetch(ctx, q)
				return err
			})
			return content, err
		}
	}
	// A document is named after its number, which has no path in it, and its id keeps it unique.
	names := map[uuid.UUID]string{}
	for _, d := range k.documents {
		if d.FrozenPayloadSha256 == nil {
			continue
		}
		names[d.ID] = "documents/" + d.ID.String()
		id := d.ID
		out = append(out, blob{path: names[id] + ".json", sum: d.FrozenPayloadSha256, read: row(func(ctx context.Context, q *sqlcgen.Queries) ([]byte, error) {
			return q.ExportPayload(ctx, sqlcgen.ExportPayloadParams{BusinessID: b, ID: id})
		})})
	}
	for _, p := range k.pdfs {
		id := p.ID
		out = append(out, blob{path: names[p.DocumentID] + ".pdf", sum: p.Sha256, read: row(func(ctx context.Context, q *sqlcgen.Queries) ([]byte, error) {
			return q.ExportPDFContent(ctx, sqlcgen.ExportPDFContentParams{BusinessID: b, ID: id})
		})})
	}
	for _, x := range k.xmls {
		id := x.ID
		out = append(out, blob{path: names[x.DocumentID] + ".xml", sum: x.Sha256, read: row(func(ctx context.Context, q *sqlcgen.Queries) ([]byte, error) {
			return q.ExportXMLContent(ctx, sqlcgen.ExportXMLContentParams{BusinessID: b, ID: id})
		})})
	}
	for _, f := range k.files {
		file := vault.File{ID: f.ID, Key: f.ObjectKey, Version: f.ObjectVersion, SHA256: f.Sha256, Size: f.SizeBytes, ContentType: f.ContentType}
		out = append(out, blob{path: filePath(f.ID, f.ContentType), sum: f.Sha256, read: func(ctx context.Context) ([]byte, error) {
			return s.Vault.Read(ctx, file)
		}})
	}
	return out
}

// The rows of the two flat tables. The GoBD ask for mostly denormalized data.
type journalRow struct {
	BookingID        uuid.UUID
	Position         int32
	PaymentDate      string
	TaxYear          int32
	Kind             string
	DocumentNumber   *string
	Description      string
	Category         string
	FormLine         *int32
	FormCode         string
	VatRatePermyriad int32
	NetCents         int64
	VatCents         int64
	GrossCents       int64
	MoneyAccount     string
	ReceiptFile      string
	ReversesID       *uuid.UUID
	ReversedByID     *uuid.UUID
}

type statementRow struct {
	TaxYear     int32
	Line        *int32
	Code        string
	Key         string
	Label       string
	Side        string
	Sign        int32
	AmountCents int64
	Closed      bool
}

// flat makes journal.csv and euer.csv.
func (s *Service) flat(ctx context.Context, q *sqlcgen.Queries, b uuid.UUID, k *books) (journal, statement table, err error) {
	assigned, err := all(func(r sqlcgen.ExportTaxYearsRow) uuid.UUID { return r.ID }, func(after uuid.UUID) ([]sqlcgen.ExportTaxYearsRow, error) {
		return q.ExportTaxYears(ctx, sqlcgen.ExportTaxYearsParams{BusinessID: b, After: after, MaxRows: pageSize})
	})
	if err != nil {
		return journal, statement, fmt.Errorf("read the years of the bookings: %w", err)
	}
	years := map[uuid.UUID]int32{}
	for _, r := range assigned {
		years[r.ID] = r.TaxYear
	}
	numbers := map[uuid.UUID]*string{}
	for _, d := range k.documents {
		numbers[d.ID] = d.DisplayNumber
	}
	accounts := map[uuid.UUID]string{}
	for _, a := range k.accounts {
		accounts[a.ID] = a.Name
	}
	receipts := map[uuid.UUID]string{}
	for _, f := range k.files {
		receipts[f.ID] = filePath(f.ID, f.ContentType)
	}
	bookings := map[uuid.UUID]sqlcgen.Booking{}
	reversedBy := map[uuid.UUID]uuid.UUID{}
	for _, r := range k.bookings {
		bookings[r.ID] = r
		if r.ReversesID != nil {
			reversedBy[*r.ReversesID] = r.ID
		}
	}
	slices.SortStableFunc(k.lines, func(x, y sqlcgen.BookingLine) int {
		if c := bookings[x.BookingID].PaymentDate.Compare(bookings[y.BookingID].PaymentDate); c != 0 {
			return c
		}
		if c := slices.Compare(x.BookingID[:], y.BookingID[:]); c != 0 {
			return c
		}
		return int(x.Position - y.Position)
	})
	entries := make([]journalRow, len(k.lines))
	for i, l := range k.lines {
		booking := bookings[l.BookingID]
		row := journalRow{
			BookingID: l.BookingID, Position: l.Position, PaymentDate: booking.PaymentDate.Format(dateLayout), TaxYear: years[l.BookingID],
			Kind: booking.Kind, Description: booking.Description, Category: l.Category, VatRatePermyriad: l.VatRatePermyriad,
			NetCents: l.NetCents, VatCents: l.VatCents, GrossCents: l.GrossCents, MoneyAccount: accounts[booking.MoneyAccountID],
			ReversesID: booking.ReversesID,
		}
		if booking.DocumentID != nil {
			row.DocumentNumber = numbers[*booking.DocumentID]
		}
		if booking.ReceiptID != nil {
			row.ReceiptFile = receipts[*booking.ReceiptID]
		}
		if id, ok := reversedBy[l.BookingID]; ok {
			row.ReversedByID = &id
		}
		if m, ok := euer.MappingOf(int(row.TaxYear)); ok {
			if key, ok := m.Keys[l.Category]; ok {
				line := int32(key.Line) //nolint:gosec // A line of a form.
				row.FormLine, row.FormCode = &line, key.Code
			}
		}
		entries[i] = row
	}
	journal, err = tableOf("journal", "One row per line of a booking, with the line of the form and the receipt", entries)
	if err != nil {
		return journal, statement, err
	}
	// The payment date is formatted already.
	for i, c := range journal.columns {
		if c.name == "payment_date" {
			journal.columns[i].kind = date
		}
	}
	amounts, err := s.statements(ctx, q, b, k, years)
	if err != nil {
		return journal, statement, err
	}
	statement, err = tableOf("euer", "The income surplus statement, one row per year and line", amounts)
	return journal, statement, err
}

// statements are the figures of every year from the first one with data to the current one: the
// stored ones of a closed year, computed ones of an open year.
func (s *Service) statements(ctx context.Context, q *sqlcgen.Queries, b uuid.UUID, k *books, assigned map[uuid.UUID]int32) ([]statementRow, error) {
	current := int32(invoice.Today(s.Now()).Year()) //nolint:gosec // A year.
	first := current
	for _, y := range assigned {
		first = min(first, y)
	}
	for _, m := range k.manual {
		first = min(first, m.TaxYear)
	}
	reopened := map[uuid.UUID]bool{}
	for _, r := range k.reopenings {
		reopened[r.ClosingID] = true
	}
	closed := map[int32]bool{}
	for _, c := range k.closings {
		if !reopened[c.ID] {
			closed[c.TaxYear] = true
			first = min(first, c.TaxYear)
		}
	}
	// An older asset is depreciated from its opening year on, without a booking.
	assets, err := q.ListCountingAssets(ctx, b)
	if err != nil {
		return nil, fmt.Errorf("list the assets: %w", err)
	}
	for _, a := range assets {
		year := int32(a.AcquiredOn.Year()) //nolint:gosec // A year.
		if a.OpeningYear != nil {
			year = *a.OpeningYear
		}
		first = min(first, year)
	}
	out := []statementRow{}
	for year := first; year <= max(current, lastYear(closed)); year++ {
		var figures euer.FiguresV1
		if closed[year] {
			row, err := q.GetOpenClosing(ctx, sqlcgen.GetOpenClosingParams{BusinessID: b, TaxYear: year})
			if err != nil {
				return nil, fmt.Errorf("read the closing of %s: %w", strconv.Itoa(int(year)), err)
			}
			if figures, err = euer.Decode(row.Figures); err != nil {
				return nil, err
			}
		} else if figures, err = euer.Compute(ctx, q, b, int(year)); err != nil {
			return nil, err
		}
		for _, r := range figures.Rows {
			row := statementRow{
				TaxYear: year, Code: r.Code, Key: r.Key, Label: r.Label, Side: r.Side,
				Sign: int32(r.Sign), AmountCents: r.AmountCents, Closed: closed[year], //nolint:gosec // -1 to 1.
			}
			if r.Line != 0 {
				line := int32(r.Line) //nolint:gosec // A line of a form.
				row.Line = &line
			}
			out = append(out, row)
		}
	}
	return out, nil
}

func lastYear(years map[int32]bool) int32 {
	var out int32
	for y := range years {
		out = max(out, y)
	}
	return out
}
