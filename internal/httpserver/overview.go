// SPDX-License-Identifier: Elastic-2.0

package httpserver

import (
	"context"
	"errors"
	"net/http"

	"github.com/ostendorf-cloud/solobill/internal/api/gen"
	"github.com/ostendorf-cloud/solobill/internal/overview"
	"github.com/ostendorf-cloud/solobill/internal/page"
	"github.com/ostendorf-cloud/solobill/internal/problem"
)

func overviewBalance(b overview.Balance) gen.OverviewBalance {
	return gen.OverviewBalance{Count: int32(b.Count), OpenCents: int64(b.Open)} //nolint:gosec // The invoices of one business.
}

func overviewTask(t overview.Task) gen.OverviewTask {
	out := gen.OverviewTask{Kind: gen.OverviewTaskKind(t.Kind)}
	if r := t.Transaction; r != nil {
		out.Transaction = &gen.OverviewTransaction{
			Id: r.ID, BookingDate: *dateOf(&r.BookingDate), RestCents: r.RestCents, CounterpartyName: r.CounterpartyName,
		}
	}
	if i := t.Invoice; i != nil {
		out.Invoice = &gen.OverviewInvoice{
			Id: i.ID, Number: i.Number, CustomerName: i.CustomerName, OpenCents: i.OpenCents, DueDate: dateOf(i.DueDate),
			OverdueDays: int32(i.OverdueDays), //nolint:gosec // Days of this century.
		}
	}
	if d := t.Drafts; d != nil {
		out.Drafts = &gen.OverviewDrafts{
			Count: int32(d.Count), CustomerCount: int32(d.Customers), CustomerNames: d.CustomerNames, //nolint:gosec // The drafts of one business.
		}
	}
	return out
}

// GetOverview implements gen.StrictServerInterface.
func (a *api) GetOverview(ctx context.Context, req gen.GetOverviewRequestObject) (gen.GetOverviewResponseObject, error) {
	// The tasks are of several kinds, so their cursor is not the ID of one record.
	p, err := page.Parse(intOf(req.Params.Limit), nil)
	if err != nil {
		return nil, problem.New(http.StatusBadRequest, problem.InvalidRequest, badPage)
	}
	v, err := a.overview.Read(ctx, req.BusinessId, userFrom(ctx).ID, p.Limit, value(req.Params.Cursor))
	if errors.Is(err, overview.ErrCursor) {
		return nil, problem.New(http.StatusBadRequest, problem.InvalidRequest, badPage)
	}
	if err != nil {
		return nil, err
	}
	cash := v.Cash()
	out := gen.GetOverview200JSONResponse{
		Today: *dateOf(&v.Today), Open: overviewBalance(v.Open), Overdue: overviewBalance(v.Overdue),
		OldestOverdueDays: int32(v.OldestDays), Year: int32(v.Year), //nolint:gosec // Days and a year of this century.
		IncomeCents: int64(cash.Income), ExpenseCents: int64(cash.Expense),
		Quarters:                 make([]gen.OverviewQuarter, len(v.Quarters)),
		PreviousYear:             gen.OverviewYear{Year: int32(v.Year) - 1, Closed: v.LastYearClosedAt != nil}, //nolint:gosec // A year.
		OpenBankTransactionCount: int32(v.OpenTransactions),                                                    //nolint:gosec // The transactions of one business.
		TaskCount:                int32(v.TaskCount),                                                           //nolint:gosec // The tasks of one business.
		Items:                    make([]gen.OverviewTask, len(v.Tasks)), NextCursor: v.Next,
	}
	for i, q := range v.Quarters {
		out.Quarters[i] = gen.OverviewQuarter{Quarter: int32(i) + 1, IncomeCents: int64(q.Income), ExpenseCents: int64(q.Expense)}
	}
	if at := v.LastYearClosedAt; at != nil {
		utc := at.UTC()
		out.PreviousYear.ClosedAt = &utc
	}
	for i, t := range v.Tasks {
		out.Items[i] = overviewTask(t)
	}
	return out, nil
}
