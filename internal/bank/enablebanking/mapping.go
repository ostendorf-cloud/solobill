// SPDX-License-Identifier: Elastic-2.0

package enablebanking

import (
	"fmt"
	"regexp"
	"strings"
	"time"

	eb "github.com/ostendorf-cloud/enablebanking-go"
)

var (
	amountPattern   = regexp.MustCompile(`^-?[0-9]{1,15}(\.[0-9]{1,4})?$`)
	currencyPattern = regexp.MustCompile(`^[A-Z]{3}$`)
)

// signed sets the sign of a valid amount. Zero carries none.
func signed(amount string, negative bool) string {
	amount = strings.TrimPrefix(amount, "-")
	if negative && strings.Trim(amount, "0.") != "" {
		return "-" + amount
	}

	return amount
}

func mapAccount(a eb.AccountResource) Account {
	name := a.Name
	if name == "" {
		name = a.Product
	}
	if name == "" {
		name = a.Details
	}

	// XXX is the code for no currency. Failing here would lose a session whose code is spent.
	currency := strings.ToUpper(a.Currency)
	if !currencyPattern.MatchString(currency) {
		currency = "XXX"
	}

	return Account{
		UID:                a.UID,
		IdentificationHash: a.IdentificationHash,
		IBAN:               a.AccountID.IBAN,
		Name:               name,
		Currency:           currency,
	}
}

// mapPage maps the booked entries of one page. Every other entry moved no money yet or at all, and
// is left out, as are entries before from.
func mapPage(in []eb.Transaction, from string) ([]Transaction, error) {
	out := make([]Transaction, 0, len(in))
	for _, t := range in {
		if !t.IsBooked() {
			continue
		}

		row, err := mapTransaction(t)
		if err != nil {
			return nil, err
		}

		if from != "" && row.BookingDate < from {
			continue
		}

		out = append(out, row)
	}

	return out, nil
}

func formatDate(d time.Time) string {
	if d.IsZero() {
		return ""
	}

	return d.Format(time.DateOnly)
}

// unreadable says why an entry cannot be read, without anything of it.
func unreadable(why string) error {
	return fmt.Errorf("enablebanking: get transactions: an entry %s: %w", why, ErrUnreadable)
}

// mapTransaction maps one entry. Its errors hold nothing of the entry.
func mapTransaction(t eb.Transaction) (Transaction, error) {
	booking := formatDate(t.BookingDate)
	if booking == "" {
		booking = formatDate(t.ValueDate)
	}
	if booking == "" {
		booking = formatDate(t.TransactionDate)
	}
	if booking == "" {
		return Transaction{}, unreadable("has no date")
	}

	if !amountPattern.MatchString(t.Amount.Value) || !currencyPattern.MatchString(t.Amount.Currency) {
		return Transaction{}, unreadable("has an invalid amount")
	}

	row := Transaction{
		Reference:   t.EntryReference,
		BookingDate: booking,
		ValueDate:   formatDate(t.ValueDate),
		Currency:    t.Amount.Currency,
		Purpose:     strings.Join(t.RemittanceInformation, " "),
		BankCode:    t.BankTransactionCode.Code,
		Raw:         t.Raw,
	}

	// The indicator alone gives the direction.
	switch t.CreditDebitIndicator {
	case eb.CreditDebitDebit:
		row.Amount = signed(t.Amount.Value, true)
		row.CounterpartyName, row.CounterpartyIBAN = t.Creditor.Name, t.CreditorAccount.IBAN
	case eb.CreditDebitCredit:
		row.Amount = signed(t.Amount.Value, false)
		row.CounterpartyName, row.CounterpartyIBAN = t.Debtor.Name, t.DebtorAccount.IBAN
	default:
		return Transaction{}, unreadable("has no direction")
	}

	return row, nil
}
