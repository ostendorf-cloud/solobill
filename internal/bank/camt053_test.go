// SPDX-License-Identifier: Elastic-2.0

package bank_test

import (
	"errors"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/google/go-cmp/cmp"
	"github.com/google/go-cmp/cmp/cmpopts"

	"github.com/ostendorf-cloud/solobill/internal/bank"
	"github.com/ostendorf-cloud/solobill/internal/problem"
)

const (
	iban  = "DE89370400440532013000"
	other = "DE02120300000000202051"
)

func camt(version, statements string) []byte {
	return []byte(`<?xml version="1.0" encoding="UTF-8"?>
<Document xmlns="urn:iso:std:iso:20022:tech:xsd:camt.053.001.` + version + `"><BkToCstmrStmt>` + statements + `</BkToCstmrStmt></Document>`)
}

func balance(code, amount, date string) string {
	return `<Bal><Tp><CdOrPrtry><Cd>` + code + `</Cd></CdOrPrtry></Tp><Amt Ccy="EUR">` + amount +
		`</Amt><CdtDbtInd>CRDT</CdtDbtInd><Dt><Dt>` + date + `</Dt></Dt></Bal>`
}

func statement(number, content string) string {
	return `<Stmt><Acct><Id><IBAN>` + number + `</IBAN></Id><Ccy>EUR</Ccy></Acct>` + content + `</Stmt>`
}

func entry(amount, indicator, status, extra string) string {
	return fmt.Sprintf(`<Ntry><Amt Ccy="EUR">%s</Amt><CdtDbtInd>%s</CdtDbtInd>%s<BookgDt><Dt>2026-01-15</Dt></BookgDt><ValDt><DtTm>2026-01-16T10:00:00+01:00</DtTm></ValDt>%s</Ntry>`,
		amount, indicator, status, extra)
}

const parties = `<AcctSvcrRef>R-1</AcctSvcrRef><BkTxCd><Domn><Cd>PMNT</Cd><Fmly><Cd>ICDT</Cd><SubFmlyCd>ESCT</SubFmlyCd></Fmly></Domn></BkTxCd><NtryDtls><TxDtls><RltdPties>
<Dbtr><Nm>Me</Nm></Dbtr><DbtrAcct><Id><IBAN>DE00</IBAN></Id></DbtrAcct>
<Cdtr><Pty><Nm>Bakery</Nm></Pty></Cdtr><CdtrAcct><Id><IBAN>DE02 1203 0000 0000 2020 51</IBAN></Id></CdtrAcct></RltdPties>
<RmtInf><Ustrd>Invoice</Ustrd><Ustrd>42</Ustrd></RmtInf></TxDtls></NtryDtls>`

var ignore = cmpopts.IgnoreUnexported(bank.Transaction{})

func date(s string) time.Time {
	t, err := time.Parse(time.DateOnly, s)
	if err != nil {
		panic(err)
	}
	return t
}

func read(t *testing.T, content []byte) (bank.Statement, error) {
	t.Helper()
	return bank.File("f", content).Read(t.Context())
}

// code is the problem code of an error, empty without one.
func code(err error) string {
	var p *problem.Error
	if errors.As(err, &p) {
		return p.Code
	}
	return ""
}

func TestCAMT(t *testing.T) {
	t.Parallel()
	// The status is plain text in version 2 and a code in version 8.
	for version, status := range map[string]string{"02": "<Sts>BOOK</Sts>", "08": "<Sts><Cd>BOOK</Cd></Sts>"} {
		data := camt(version, statement(iban, balance("OPBD", "1.00", "2026-01-01")+balance("CLBD", "7.00", "2026-01-31")+
			entry("12.50", "DBIT", status, parties))+
			// A reversal of a debit arrives as a credit and books a plus.
			statement(iban, balance("OPBD", "9.00", "2026-02-01")+balance("CLBD", "100.50", "2026-02-28")+
				entry("0003.00000", "CRDT", status, "<RvslInd>true</RvslInd><AcctSvcrRef>NONREF</AcctSvcrRef><AddtlNtryInf>Returned</AddtlNtryInf>")+
				entry("9.99", "DBIT", "<Sts><Cd>PDNG</Cd></Sts>", "")+entry("0.00", "DBIT", status, "")))
		got, err := read(t, data)
		if err != nil {
			t.Fatalf("version %s: %v", version, err)
		}
		value := date("2026-01-16")
		want := []bank.Transaction{
			{
				BookingDate: date("2026-01-15"), ValueDate: &value, AmountCents: -1250, CounterpartyName: "Bakery",
				CounterpartyIdentifier: other, Purpose: "Invoice 42", BankReference: "R-1", BankCode: "PMNT-ICDT-ESCT",
			},
			{BookingDate: date("2026-01-15"), ValueDate: &value, AmountCents: 300, Purpose: "Returned"},
		}
		if diff := cmp.Diff(want, got.Transactions, ignore); diff != "" {
			t.Errorf("version %s:\n%s", version, diff)
		}
		if got.Source != bank.SourceCAMT053 || got.AccountIdentifier != iban || got.Skipped != 2 {
			t.Errorf("version %s: %s %s %d skipped", version, got.Source, got.AccountIdentifier, got.Skipped)
		}
		if diff := cmp.Diff(&bank.Balance{Cents: 100, Date: date("2026-01-01")}, got.Opening); diff != "" {
			t.Errorf("version %s opening:\n%s", version, diff)
		}
		if diff := cmp.Diff(&bank.Balance{Cents: 10050, Date: date("2026-02-28")}, got.Closing); diff != "" {
			t.Errorf("version %s closing:\n%s", version, diff)
		}
	}
}

// Two statements of one day follow each other in the file.
func TestCAMTStatementsOfOneDay(t *testing.T) {
	t.Parallel()
	got, err := read(t, camt("02",
		statement(iban, balance("OPBD", "1.00", "2026-01-01")+balance("CLBD", "2.00", "2026-01-01"))+
			statement(iban, balance("OPBD", "2.00", "2026-01-01")+balance("CLBD", "5.00", "2026-01-01"))))
	if err != nil {
		t.Fatal(err)
	}
	if diff := cmp.Diff(&bank.Balance{Cents: 100, Date: date("2026-01-01")}, got.Opening); diff != "" {
		t.Error(diff)
	}
	if diff := cmp.Diff(&bank.Balance{Cents: 500, Date: date("2026-01-01")}, got.Closing); diff != "" {
		t.Error(diff)
	}
}

// PRCD is the closing balance of the day before, so what it starts is the day after.
func TestCAMTOpeningFromThePreviousClosing(t *testing.T) {
	t.Parallel()
	got, err := read(t, camt("02", statement(iban, balance("PRCD", "5.00", "2025-12-31"))))
	if err != nil {
		t.Fatal(err)
	}
	if diff := cmp.Diff(&bank.Balance{Cents: 500, Date: date("2026-01-01")}, got.Opening); diff != "" {
		t.Error(diff)
	}
	if got.Closing != nil {
		t.Errorf("closing = %+v", got.Closing)
	}
}

func TestCAMTInWindows1252(t *testing.T) {
	t.Parallel()
	for _, charset := range []string{"Windows-1252", "ISO-8859-1"} {
		data := camt("02", statement(iban, entry("1", "DBIT", "", "<AddtlNtryInf>Br\xf6tchen</AddtlNtryInf>")))
		got, err := read(t, []byte(strings.Replace(string(data), "UTF-8", charset, 1)))
		if err != nil || got.Transactions[0].Purpose != "Brötchen" {
			t.Errorf("%s: %v %+v", charset, err, got.Transactions)
		}
	}
}

func TestCAMTRefused(t *testing.T) {
	t.Parallel()
	good := statement(iban, entry("1", "DBIT", "", ""))
	whole := string(camt("02", good))
	with := func(old, replacement string) []byte { return []byte(strings.Replace(whole, old, replacement, 1)) }
	for name, tc := range map[string]struct {
		data []byte
		want string
	}{
		"early booking day":  {with("<BookgDt><Dt>2026-01-15", "<BookgDt><Dt>0001-01-01"), problem.BankFileUnreadable},
		"early value day":    {with("2026-01-16T", "0000-01-16T"), problem.BankFileUnreadable},
		"early balance day":  {camt("02", statement(iban, balance("CLBD", "1", "1899-12-31"))), problem.BankFileUnreadable},
		"doctype":            {with("<Document", `<!DOCTYPE d [<!ENTITY x "y">]><Document`), problem.BankFileUnreadable},
		"entity":             {camt("02", statement(iban, entry("1", "DBIT", "", "<AddtlNtryInf>&x;</AddtlNtryInf>"))), problem.BankFileUnreadable},
		"other message":      {with("camt.053", "camt.052"), problem.BankFileUnreadable},
		"other version":      {camt("13", good), problem.BankFileUnreadable},
		"cut off":            {[]byte(whole[:len(whole)-20]), problem.BankFileUnreadable},
		"no statement":       {camt("02", ""), problem.BankFileUnreadable},
		"no account":         {camt("02", statement("", "")), problem.BankFileUnreadable},
		"broken amount":      {camt("02", statement(iban, entry("-1", "DBIT", "", ""))), problem.BankFileUnreadable},
		"broken indicator":   {camt("02", statement(iban, entry("1", "X", "", ""))), problem.BankFileUnreadable},
		"parts of a cent":    {camt("02", statement(iban, entry("1.001", "DBIT", "", ""))), problem.BankFileUnreadable},
		"too much money":     {camt("02", statement(iban, entry("10000000000.01", "DBIT", "", ""))), problem.BankFileUnreadable},
		"two accounts":       {camt("02", good+statement(other, "")), problem.BankFileAccount},
		"another currency":   {with("<Ccy>EUR", "<Ccy>CHF"), problem.BankFileCurrency},
		"another in entries": {with(`Ccy="EUR"`, `Ccy="USD"`), problem.BankFileCurrency},
		"a zero byte":        {[]byte("<a>\x00</a>"), problem.BankFileUnreadable},
		"empty":              {nil, problem.BankFileUnreadable},
		"too large":          {make([]byte, bank.MaxFileSize+1), problem.TooLarge},
		"too many entries":   {camt("02", statement(iban, strings.Repeat(entry("1", "DBIT", "", ""), bank.MaxTransactions+1))), problem.TooLarge},
	} {
		if _, err := read(t, tc.data); code(err) != tc.want {
			t.Errorf("%s: %v, want %s", name, err, tc.want)
		}
	}
}

// Only the limit refuses these files: without it each is read.
func TestCAMTOversized(t *testing.T) {
	t.Parallel()
	const over = 10*bank.MaxTransactions + 1
	// inStatement is a whole file with more content in its one statement.
	inStatement := func(content string) []byte { return camt("02", statement(iban, content)) }
	details := func(content string) []byte {
		return inStatement(entry("1", "DBIT", "", "<NtryDtls>"+content+"</NtryDtls>"))
	}
	for name, data := range map[string][]byte{
		"statements": camt("02", strings.Repeat("<Stmt/>", over)),
		"balances":   inStatement(strings.Repeat("<Bal/>", over)),
		"details":    details(strings.Repeat("<TxDtls/>", over)),
		"remittance": details("<TxDtls><RmtInf>" + strings.Repeat("<Ustrd/>", over) + "</RmtInf></TxDtls>"),
		"depth":      inStatement(strings.Repeat("<a>", 100) + strings.Repeat("</a>", 100)),
		"attributes": inStatement("<a" + strings.Repeat(` b=""`, 200001) + "/>"),
	} {
		if _, err := read(t, data); code(err) != problem.BankFileUnreadable {
			t.Errorf("%s: %v", name, err)
		}
	}
	// The file is cut off behind the entry over the limit, so the rest of it is never read.
	cut := camt("02", "<Stmt>"+strings.Repeat("<Ntry/>", bank.MaxTransactions+1))
	cut = cut[:strings.LastIndex(string(cut), "</BkToCstmrStmt>")]
	if _, err := read(t, cut); code(err) != problem.TooLarge {
		t.Error("entries:", err)
	}
}

// refusal fails for an error that is not one of the refusals with their fixed texts.
func refusal(t *testing.T, err error) {
	t.Helper()
	if err != nil && code(err) == "" {
		t.Errorf("an error of its own: %v", err)
	}
}

func FuzzCAMT(f *testing.F) {
	f.Add(camt("02", statement(iban, balance("OPBD", "1", "2026-01-01")+entry("12.50", "DBIT", "<Sts>BOOK</Sts>", parties))))
	f.Add([]byte("<Document"))
	f.Fuzz(func(t *testing.T, data []byte) {
		_, err := read(t, append([]byte("<"), data...))
		refusal(t, err)
	})
}
