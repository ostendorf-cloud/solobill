// SPDX-License-Identifier: Elastic-2.0

// Package overview answers how a business stands today: what its customers owe, what was paid in the
// year and what waits for a person. It only reads, and every amount follows the rules of the package
// it comes from.
package overview

import (
	"cmp"
	"context"
	"encoding/base64"
	"errors"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/ostendorf-cloud/solobill/internal/bank"
	"github.com/ostendorf-cloud/solobill/internal/bookkeeping"
	"github.com/ostendorf-cloud/solobill/internal/business"
	"github.com/ostendorf-cloud/solobill/internal/db"
	"github.com/ostendorf-cloud/solobill/internal/db/sqlcgen"
	"github.com/ostendorf-cloud/solobill/internal/euer"
	"github.com/ostendorf-cloud/solobill/internal/invoice"
	"github.com/ostendorf-cloud/solobill/internal/money"
)

// The kinds of a task.
const (
	TaskMatchPayment   = "match_payment"
	TaskRecordExpense  = "record_expense"
	TaskOverdueInvoice = "overdue_invoice"
	TaskDrafts         = "drafts"
)

// order is the order of the kinds in the list.
var order = []string{TaskMatchPayment, TaskRecordExpense, TaskOverdueInvoice, TaskDrafts}

// Service reads the overview of the businesses.
type Service struct {
	Pool *pgxpool.Pool
	Now  func() time.Time
}

// Balance is a number of invoices and what is open of them.
type Balance struct {
	Count int
	Open  money.Cents
}

func (b *Balance) add(cents int64) { b.Count, b.Open = b.Count+1, b.Open+money.Cents(cents) }

// Drafts are the invoices that are not issued.
type Drafts struct {
	Count, Customers int64
	// CustomerNames are at most 3, the one of the newest edit first.
	CustomerNames []string
}

// Task is one thing that waits for a person.
type Task struct {
	Kind string
	// Transaction is set for a payment to match and for an expense to record.
	Transaction *bank.Row
	// Invoice is set for a payment to match and for an overdue invoice.
	Invoice *invoice.OpenInvoice
	// Drafts is set for the one task of all drafts.
	Drafts *Drafts
}

// View is the overview of one business.
type View struct {
	Today time.Time
	// Overdue is a part of Open. OldestDays is how long the oldest of them is overdue.
	Open, Overdue Balance
	OldestDays    int
	// Year is the year of Today, Quarters are its calendar quarters.
	Year     int
	Quarters [4]bookkeeping.Cash
	// LastYearClosedAt is nil as long as the year before is open.
	LastYearClosedAt *time.Time
	OpenTransactions int
	// TaskCount counts every task, Tasks are those of the page.
	TaskCount int
	Tasks     []Task
	Next      string
}

// Cash is what was paid in the year, the sum of its quarters.
func (v View) Cash() bookkeeping.Cash {
	var out bookkeeping.Cash
	for _, q := range v.Quarters {
		out.Income, out.Expense = out.Income+q.Income, out.Expense+q.Expense
	}
	return out
}

// ErrCursor says that a cursor is not one of this list.
var ErrCursor = errors.New("the cursor is not valid")

// Read returns the overview with up to limit tasks after the cursor. Counts and sums do not depend
// on the page.
func (s *Service) Read(ctx context.Context, businessID, user uuid.UUID, limit int, cursor string) (View, error) {
	after, err := parse(cursor)
	if err != nil {
		return View{}, err
	}
	today := invoice.Today(s.Now())
	out := View{Today: today, Year: today.Year()}
	var leads []bank.Lead
	var in waiting
	err = bank.InTurn(ctx, func(ctx context.Context) error {
		check := business.Allow(businessID, user, business.ReadOnly)
		err := db.InBusinessTx(ctx, s.Pool, businessID, func(q *sqlcgen.Queries) error {
			if err := check(ctx, q); err != nil {
				return err
			}
			var err error
			in, err = read(ctx, q, businessID, &out)
			return err
		})
		if err != nil {
			return err
		}
		// The connection is free again while the transactions are compared with the invoices.
		leads, err = in.transactions.Leads(ctx, in.invoices)
		return err
	})
	if err != nil {
		return View{}, err
	}
	all := tasks(leads, in.invoices, in.drafts)
	out.TaskCount = len(all)
	out.Tasks, out.Next = cut(all, after, limit)
	return out, nil
}

// waiting is what the tasks are made of.
type waiting struct {
	invoices     []invoice.OpenInvoice
	transactions bank.OpenTransactions
	drafts       Drafts
}

// read fills the figures and returns what the tasks are made of.
func read(ctx context.Context, q *sqlcgen.Queries, businessID uuid.UUID, out *View) (waiting, error) {
	open, err := invoice.Open(ctx, q, businessID, out.Today)
	if err != nil {
		return waiting{}, err
	}
	for _, i := range open {
		if i.OpenCents <= 0 {
			continue
		}
		out.Open.add(i.OpenCents)
		if i.OverdueDays > 0 {
			out.Overdue.add(i.OpenCents)
			out.OldestDays = max(out.OldestDays, i.OverdueDays)
		}
	}
	transactions, err := bank.ReadOpen(ctx, q, businessID)
	if err != nil {
		return waiting{}, err
	}
	out.OpenTransactions = len(transactions.Rows)
	drafts, err := q.DraftInvoices(ctx, businessID)
	if err != nil {
		return waiting{}, fmt.Errorf("count the drafts: %w", err)
	}
	if out.Quarters, err = bookkeeping.CashOfYear(ctx, q, businessID, out.Year); err != nil {
		return waiting{}, err
	}
	if out.LastYearClosedAt, err = euer.ClosedAt(ctx, q, businessID, out.Year-1); err != nil {
		return waiting{}, err
	}
	return waiting{
		invoices: open, transactions: transactions,
		drafts: Drafts{Count: drafts.Documents, Customers: drafts.Customers, CustomerNames: drafts.CustomerNames},
	}, nil
}

// tasks lists what waits for a person. An overdue invoice whose payment is probably there has the
// task to match it and no second one.
func tasks(leads []bank.Lead, open []invoice.OpenInvoice, drafts Drafts) []Task {
	out := []Task{}
	paid := map[uuid.UUID]bool{}
	for i := range leads {
		t, first := &leads[i].Row, leads[i].First
		switch {
		case t.RestCents > 0 && first != nil && first.Invoice != nil:
			paid[first.Invoice.ID] = true
			out = append(out, Task{Kind: TaskMatchPayment, Transaction: t, Invoice: first.Invoice})
		case t.RestCents < 0 && first == nil:
			out = append(out, Task{Kind: TaskRecordExpense, Transaction: t})
		}
	}
	for i := range open {
		if open[i].OverdueDays > 0 && !paid[open[i].ID] {
			out = append(out, Task{Kind: TaskOverdueInvoice, Invoice: &open[i]})
		}
	}
	if drafts.Count > 0 {
		out = append(out, Task{Kind: TaskDrafts, Drafts: &drafts})
	}
	slices.SortFunc(out, func(a, b Task) int { return a.place().compare(b.place()) })
	return out
}

// place is where a task stands in the list. It stays the same while other tasks come and go, so a
// cursor still fits when its task is done.
type place struct {
	kind int
	// due is the due date of an overdue invoice, the longest overdue first.
	due string
	// id orders the rest, the newest first.
	id uuid.UUID
}

func (t Task) place() place {
	p := place{kind: slices.Index(order, t.Kind)}
	switch t.Kind {
	case TaskOverdueInvoice:
		p.due, p.id = t.Invoice.DueDate.Format(time.DateOnly), t.Invoice.ID
	case TaskMatchPayment, TaskRecordExpense:
		p.id = t.Transaction.ID
	}
	return p
}

func (p place) compare(other place) int {
	return cmp.Or(cmp.Compare(p.kind, other.kind), cmp.Compare(p.due, other.due), -cmp.Compare(p.id.String(), other.id.String()))
}

func (p place) cursor() string {
	return base64.RawURLEncoding.EncodeToString([]byte(strconv.Itoa(p.kind) + "|" + p.due + "|" + p.id.String()))
}

// parse reads a cursor. The empty one is before every task.
func parse(cursor string) (place, error) {
	if cursor == "" {
		return place{kind: -1}, nil
	}
	text, err := base64.RawURLEncoding.DecodeString(cursor)
	if err != nil {
		return place{}, ErrCursor
	}
	parts := strings.Split(string(text), "|")
	if len(parts) != 3 {
		return place{}, ErrCursor
	}
	kind, errKind := strconv.Atoi(parts[0])
	id, errID := uuid.Parse(parts[2])
	if errKind != nil || errID != nil || kind < 0 || kind >= len(order) {
		return place{}, ErrCursor
	}
	if _, err := time.Parse(time.DateOnly, parts[1]); parts[1] != "" && err != nil {
		return place{}, ErrCursor
	}
	return place{kind: kind, due: parts[1], id: id}, nil
}

func cut(all []Task, after place, limit int) ([]Task, string) {
	rest := slices.DeleteFunc(slices.Clone(all), func(t Task) bool { return t.place().compare(after) <= 0 })
	if len(rest) <= limit {
		return rest, ""
	}
	return rest[:limit], rest[limit-1].place().cursor()
}
