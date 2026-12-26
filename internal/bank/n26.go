// SPDX-License-Identifier: Elastic-2.0

package bank

import (
	"bytes"
	"encoding/csv"
	"errors"
	"fmt"
	"io"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/ostendorf-cloud/solobill/internal/problem"
)

// n26Columns are the columns of the CSV export of N26, in the order the identity of a row takes
// them. A file may have them in any order.
var n26Columns = []string{
	"Booking Date", "Value Date", "Partner Name", "Partner Iban", "Type", "Payment Reference", "Account Name",
	"Amount (EUR)", "Original Amount", "Original Currency", "Exchange Rate",
}

// maxCommas bounds the fields of a file. A line is split as a whole, and each field takes many
// times its comma in memory. The most rows a file may have need about half of it.
const maxCommas = 200000

// The columns of an unknown header that an answer names.
const (
	maxColumns    = 20
	maxColumnName = 60
)

// header returns the place of each column, or refuses a file with other ones.
func header(record []string) (map[string]int, error) {
	at := map[string]int{}
	wrong := []problem.Field{}
	named := func(name string) {
		if len(wrong) < maxColumns {
			wrong = append(wrong, problem.Field{Field: printable(name), Code: problem.FieldInvalid, Detail: "unknown or repeated column"})
		}
	}
	for i, name := range record {
		name = strings.TrimSpace(name)
		if _, seen := at[name]; seen || !slices.Contains(n26Columns, name) {
			named(name)
			continue
		}
		at[name] = i
	}
	for _, name := range n26Columns {
		if _, ok := at[name]; !ok {
			wrong = append(wrong, problem.Field{Field: name, Code: problem.FieldRequired, Detail: "missing column"})
		}
	}
	if len(wrong) == 0 {
		return at, nil
	}
	err := problem.New(http.StatusBadRequest, problem.BankFileColumns, "The file has other columns than a CSV export of N26")
	err.Fields = wrong
	return nil, err
}

// printable is a name of a column that is safe to show: at most 60 printable characters.
func printable(name string) string {
	out := []rune{}
	for _, r := range name {
		if len(out) == maxColumnName {
			break
		}
		if unicode.IsPrint(r) {
			out = append(out, r)
		}
	}
	return string(out)
}

// badRow refuses the whole file for one row, named by its line in the file.
func badRow(line int) error {
	err := problem.New(http.StatusBadRequest, problem.BankFileUnreadable, "The file cannot be read")
	err.Fields = []problem.Field{{Field: fmt.Sprintf("rows[%d]", line), Code: problem.FieldInvalid, Detail: "the row cannot be read"}}
	return err
}

// parseN26 reads the CSV export of N26. One unreadable row refuses the whole file.
func parseN26(data []byte) (Statement, error) {
	if !utf8.Valid(data) || bytes.Count(data, []byte(",")) > maxCommas {
		return Statement{}, unreadable()
	}
	reader := csv.NewReader(bytes.NewReader(bytes.TrimPrefix(data, byteOrderMark)))
	first, err := reader.Read()
	if err != nil {
		return Statement{}, unreadable()
	}
	at, err := header(first)
	if err != nil {
		return Statement{}, err
	}
	out := Statement{Source: SourceN26, Transactions: []Transaction{}}
	for rows := 1; ; rows++ {
		record, err := reader.Read()
		if errors.Is(err, io.EOF) {
			return out, nil
		}
		var parse *csv.ParseError
		if errors.As(err, &parse) {
			return Statement{}, badRow(parse.StartLine)
		}
		if err != nil {
			return Statement{}, unreadable()
		}
		if rows > MaxTransactions {
			return Statement{}, TooLarge()
		}
		line, _ := reader.FieldPos(0)
		t, ok := n26Transaction(func(column string) string { return strings.TrimSpace(record[at[column]]) })
		if !ok {
			return Statement{}, badRow(line)
		}
		if t.AmountCents == 0 {
			out.Skipped++
			continue
		}
		out.Transactions = append(out.Transactions, t)
	}
}

func n26Transaction(column func(string) string) (Transaction, bool) {
	booking, ok := dayOf(column("Booking Date"))
	if !ok {
		return Transaction{}, false
	}
	var value *time.Time
	if s := column("Value Date"); s != "" {
		v, ok := dayOf(s)
		if !ok {
			return Transaction{}, false
		}
		value = &v
	}
	amount, negative := strings.CutPrefix(column("Amount (EUR)"), "-")
	cents, ok := centsOf(amount)
	if !ok {
		return Transaction{}, false
	}
	if negative {
		cents = -cents
	}
	// The account name and the exchange rate say nothing about which payment it is.
	identity := []string{booking.Format(time.DateOnly), strconv.FormatInt(cents, 10)}
	for _, name := range []string{"Partner Name", "Partner Iban", "Type", "Payment Reference", "Original Amount", "Original Currency"} {
		identity = append(identity, column(name))
	}
	return Transaction{
		BookingDate: booking, ValueDate: value, AmountCents: cents, CounterpartyName: column("Partner Name"),
		CounterpartyIdentifier: identifier(column("Partner Iban")), Purpose: column("Payment Reference"),
		BankCode: column("Type"), identity: identity,
	}, true
}
