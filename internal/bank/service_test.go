// SPDX-License-Identifier: Elastic-2.0

package bank_test

import (
	"os"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/google/go-cmp/cmp"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/ostendorf-cloud/solobill/internal/bank"
	"github.com/ostendorf-cloud/solobill/internal/db"
	"github.com/ostendorf-cloud/solobill/internal/db/dbtest"
	"github.com/ostendorf-cloud/solobill/internal/problem"
)

func TestMain(m *testing.M) { os.Exit(dbtest.Run(m)) }

var (
	business = uuid.MustParse("00000000-0000-7000-8000-00000000000a")
	person   = uuid.MustParse("00000000-0000-7000-8000-000000000001")
	account  = uuid.MustParse("30000000-0000-7000-8000-00000000000a")
)

type books struct {
	t       *testing.T
	service *bank.Service
}

// newBooks is a business with its owner and a bank account.
func newBooks(t *testing.T) books {
	t.Helper()
	database := dbtest.NewMigrated(t)
	owner, err := pgx.Connect(t.Context(), database.Owner)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = owner.Close(t.Context()) }()
	_, err = owner.Exec(t.Context(), `INSERT INTO users (id, email, name) VALUES ('`+person.String()+`', 'u@example.com', 'U');
INSERT INTO businesses VALUES ('`+business.String()+`', 'Firm', '', '', '', 'Town', 'DE', '', '', '', '', '', '', '', '', '', '', 'de-DE', 'RE-{year}{seq:4}');
INSERT INTO memberships (id, business_id, user_id, role) VALUES ('10000000-0000-7000-8000-00000000000a', '`+business.String()+`', '`+person.String()+`', 'owner');
INSERT INTO money_accounts (id, business_id, type, name) VALUES ('`+account.String()+`', '`+business.String()+`', 'bank', 'Bank');`)
	if err != nil {
		t.Fatal(err)
	}
	pool, err := db.Connect(t.Context(), database.App)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)
	return books{t: t, service: &bank.Service{Pool: pool, Now: time.Now}}
}

func (b books) add(content []byte) (bank.Import, error) {
	return b.service.Import(b.t.Context(), business, person, account, bank.File("f", content))
}

// counts imports a file and returns how many rows were added and known.
func (b books) counts(content []byte) [2]int32 {
	b.t.Helper()
	got, err := b.add(content)
	if err != nil {
		b.t.Fatal(err)
	}
	return [2]int32{got.Added, got.Known}
}

func (b books) rows() []bank.Row {
	b.t.Helper()
	rows, err := b.service.Transactions(b.t.Context(), business, person, "", uuid.Max, 200)
	if err != nil {
		b.t.Fatal(err)
	}
	return rows
}

func (b books) want(got [2]int32, added, known int32) {
	b.t.Helper()
	if got != [2]int32{added, known} {
		b.t.Errorf("added and known = %v, want %d and %d", got, added, known)
	}
}

// line is an entry of a CAMT file.
func line(day, amount, reference, text string) string {
	if reference != "" {
		reference = "<AcctSvcrRef>" + reference + "</AcctSvcrRef>"
	}
	return `<Ntry><Amt Ccy="EUR">` + amount + `</Amt><CdtDbtInd>CRDT</CdtDbtInd><BookgDt><Dt>` + day + `</Dt></BookgDt>` +
		reference + `<AddtlNtryInf>` + text + `</AddtlNtryInf></Ntry>`
}

func file(lines ...string) []byte { return camt("02", statement(iban, strings.Join(lines, ""))) }

// csvLine is a row of an N26 file.
func csvLine(day, amount, text string) string {
	return day + ",,Partner,,Credit Transfer," + text + ",Main," + amount + ",,,"
}

func TestAddingWithoutDuplicates(t *testing.T) {
	t.Parallel()
	b := newBooks(t)
	a, c := line("2026-01-10", "1.00", "", "a"), line("2026-01-12", "3.00", "", "c")
	first := file(a, line("2026-01-11", "2.00", "", "b"))
	b.want(b.counts(first), 2, 0)
	if _, err := b.add(first); code(err) != problem.AlreadyImported {
		t.Errorf("the same file again: %v", err)
	}
	// Two files that overlap.
	b.want(b.counts(file(a, c)), 1, 1)
	// Two equal payments in one file both stay, also when only a later file has the second one.
	twice := line("2026-02-01", "5.00", "", "same")
	b.want(b.counts(file(twice)), 1, 0)
	b.want(b.counts(file(twice, twice)), 1, 1)
	b.want(b.counts(file(twice, twice, line("2026-02-02", "1.00", "", "d"))), 1, 2)
	// With a reference of the bank, another text is the same payment. Without one it is not.
	b.want(b.counts(file(line("2026-03-01", "7.00", "R1", "text"))), 1, 0)
	b.want(b.counts(file(line("2026-03-01", "7.00", "R1", "other text"))), 0, 1)
	b.want(b.counts(file(line("2026-03-02", "8.00", "", "text"))), 1, 0)
	b.want(b.counts(file(line("2026-03-02", "8.00", "", "other text"))), 1, 0)
	if n := len(b.rows()); n != 9 {
		t.Errorf("%d transactions", n)
	}
	if _, err := b.add(camt("02", statement(other, line("2026-01-10", "1.00", "", "a")))); code(err) != problem.BankFileAccount {
		t.Errorf("a file of another account: %v", err)
	}
}

func TestBetweenSources(t *testing.T) {
	t.Parallel()
	csv := n26(csvLine("2026-01-10", "1.00", "x"), csvLine("2026-01-11", "2.00", "y"), csvLine("2026-01-11", "2.00", "y"))
	xml := file(line("2026-01-10", "1.00", "R1", "a"), line("2026-01-11", "2.00", "R2", "b"), line("2026-01-11", "2.00", "R3", "c"),
		line("2026-01-11", "2.00", "R4", "d"))
	t.Run("CSV then CAMT", func(t *testing.T) {
		t.Parallel()
		b := newBooks(t)
		b.want(b.counts(csv), 3, 0)
		b.want(b.counts(xml), 1, 3)
	})
	t.Run("CAMT then CSV", func(t *testing.T) {
		t.Parallel()
		b := newBooks(t)
		b.want(b.counts(xml), 4, 0)
		b.want(b.counts(csv), 0, 3)
	})
}

func TestTwoUploadsAtOnce(t *testing.T) {
	t.Parallel()
	b := newBooks(t)
	content := file(line("2026-01-10", "1.00", "", "a"))
	var wait sync.WaitGroup
	got := make([]error, 2)
	for i := range got {
		wait.Go(func() { _, got[i] = b.add(content) })
	}
	wait.Wait()
	codes := []string{code(got[0]), code(got[1])}
	slices.Sort(codes)
	if !slices.Equal(codes, []string{"", problem.AlreadyImported}) {
		t.Errorf("%v %v", got[0], got[1])
	}
	if n := len(b.rows()); n != 1 {
		t.Errorf("%d transactions", n)
	}
}

func TestLongTextsAreCut(t *testing.T) {
	t.Parallel()
	b := newBooks(t)
	b.counts(file(line("2026-01-10", "1.00", "", strings.Repeat("ä", 2000))))
	if got := b.rows()[0].Purpose; got != strings.Repeat("ä", 1000) {
		t.Errorf("%d bytes", len(got))
	}
}

// month is a file with one payment and the balances around it.
func month(number int, opening, closing int) []byte {
	m := "2026-0" + strconv.Itoa(number)
	content := line(m+"-10", "10.00", "", m) + balance("CLBD", strconv.Itoa(closing), m+"-28")
	if opening >= 0 {
		content = balance("OPBD", strconv.Itoa(opening), m+"-01") + content
	}
	return file(content)
}

func TestBalance(t *testing.T) {
	t.Parallel()
	b := newBooks(t)
	difference := func() []string {
		t.Helper()
		found, err := b.service.Imports(t.Context(), business, person, uuid.Max, 200)
		if err != nil {
			t.Fatal(err)
		}
		out := []string{}
		for _, i := range found {
			if i.DifferenceCents == nil {
				out = append(out, "none")
				continue
			}
			out = append(out, strconv.FormatInt(*i.DifferenceCents, 10))
		}
		return out
	}
	check := func(want ...string) {
		t.Helper()
		if diff := cmp.Diff(want, difference()); diff != "" {
			t.Error(diff)
		}
	}
	// Without any opening balance there is nothing to start from.
	b.counts(month(3, -1, 130))
	check("none")
	b.counts(month(1, 100, 110))
	// The newest first: March now starts at January, and February is missing.
	check("0", "1000")
	b.counts(month(2, 110, 120))
	check("0", "0", "0")
	b.counts(n26(csvLine("2026-04-01", "1.00", "x")))
	check("none", "0", "0", "0")
}
