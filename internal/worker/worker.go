// SPDX-License-Identifier: Elastic-2.0

// Package worker reads the banks. It claims a queued sync with a lease and works for its business,
// under row-level security. No request to a bank runs inside a database transaction. A log line
// holds the id of a sync and a code, never anything of an account or an entry.
package worker

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/ostendorf-cloud/solobill/internal/bank"
	"github.com/ostendorf-cloud/solobill/internal/bank/enablebanking"
	"github.com/ostendorf-cloud/solobill/internal/connection"
	"github.com/ostendorf-cloud/solobill/internal/db"
	"github.com/ostendorf-cloud/solobill/internal/db/sqlcgen"
	"github.com/ostendorf-cloud/solobill/internal/problem"
)

const (
	// interval is how often the queue is read.
	interval = time.Second
	// lease is how long a run is taken without a sign of life. Every page extends it.
	lease = 5 * time.Minute
	// scheduleEvery is how often the due scheduled syncs are queued.
	scheduleEvery = time.Minute
	// overlapDays is how far before the last sync a later one starts.
	overlapDays = 7
	// maxEntries is the most entries of one account that one sync reads.
	maxEntries = 50000
)

// errGone ends a run that was replaced, or whose connection was removed or takes no sync.
var errGone = errors.New("the sync has no active connection")

// errBank marks a failed request to a bank, so that it is told apart from a fault of solobill.
var errBank = errors.New("the bank request failed")

// Worker runs syncs.
type Worker struct {
	Pool        *pgxpool.Pool
	Connections *connection.Service
	// Counter counts the syncs. Nil counts nothing.
	Counter connection.Counter
	Logger  *slog.Logger
	Now     func() time.Time
}

func (w *Worker) now() time.Time {
	if w.Now != nil {
		return w.Now()
	}
	return time.Now()
}

func (w *Worker) logger() *slog.Logger {
	if w.Logger != nil {
		return w.Logger
	}
	return slog.Default()
}

// Run queues the due scheduled syncs and works on the queue until ctx ends. A run that is cut off
// stays claimed until its lease ends, then it starts again.
func (w *Worker) Run(ctx context.Context) {
	ticker := time.NewTicker(interval)
	defer ticker.Stop()
	var scheduled time.Time
	for {
		if now := w.now(); now.Sub(scheduled) >= scheduleEvery {
			scheduled = now
			if err := w.Connections.QueueDue(ctx); err != nil && ctx.Err() == nil {
				w.logger().ErrorContext(ctx, "scheduling the syncs failed", "error", err)
			}
		}
		for {
			worked, err := w.Once(ctx)
			if err != nil && ctx.Err() == nil {
				w.logger().ErrorContext(ctx, "a sync failed", "error", err)
			}
			if !worked || ctx.Err() != nil {
				break
			}
		}
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
	}
}

type run struct {
	id, business, connection uuid.UUID
	// consentBy is in whose name the transactions are stored.
	consentBy uuid.UUID
	// read are the accounts this run read.
	read map[uuid.UUID]bool
}

// Once claims and runs one sync. It reports whether there was one.
func (w *Worker) Once(ctx context.Context) (bool, error) {
	var claimed sqlcgen.ClaimBankSyncRow
	err := db.InTx(ctx, w.Pool, func(q *sqlcgen.Queries) (err error) {
		claimed, err = q.ClaimBankSync(ctx, int32(lease/time.Second))
		return err
	})
	if db.IsNoRows(err) {
		return false, nil
	}
	if err != nil {
		return false, fmt.Errorf("claim a sync: %w", err)
	}
	r := &run{id: claimed.ID, business: claimed.BusinessID, read: map[uuid.UUID]bool{}}
	err = w.sync(ctx, r)
	if ctx.Err() != nil {
		return true, ctx.Err()
	}
	code, state := classify(err)
	if code != "" && !errors.Is(err, errGone) {
		w.logger().WarnContext(ctx, "a sync ended with an error", "sync_run_id", r.id, "code", code)
	}
	return true, w.finish(ctx, r, code, state)
}

// classify returns the code of a failed run and the state its connection gets, both empty for none.
func classify(err error) (code, state string) {
	var refused *problem.Error
	switch {
	case err == nil:
		return "", ""
	case errors.Is(err, errGone):
		return connection.CodeUnavailable, ""
	case errors.Is(err, enablebanking.ErrConsentExpired):
		return connection.CodeExpired, "expired"
	case errors.Is(err, enablebanking.ErrConsentRevoked):
		return connection.CodeRevoked, "revoked"
	case errors.Is(err, enablebanking.ErrRateLimited):
		return connection.CodeRateLimited, ""
	case errors.Is(err, enablebanking.ErrUnreadable), errors.Is(err, bank.ErrFetched):
		return connection.CodeUnreadable, ""
	case errors.Is(err, enablebanking.ErrRejected):
		return connection.CodeApplication, ""
	case errors.As(err, &refused):
		switch refused.Code {
		case problem.BankApplicationUnreadable, problem.BankApplicationMissing:
			return connection.CodeApplication, ""
		// The money account took a file of another account of the bank since it was assigned.
		case problem.BankFileAccount:
			return connection.CodeUnreadable, ""
		}
	case errors.Is(err, errBank):
		return connection.CodeUnavailable, ""
	}
	return connection.CodeInternal, ""
}

func (w *Worker) finish(ctx context.Context, r *run, code, connectionState string) error {
	result, state := "succeeded", "succeeded"
	var errorCode *string
	if code != "" {
		result, state, errorCode = code, "failed", &code
	}
	finished := false
	err := db.InBusinessTx(ctx, w.Pool, r.business, func(q *sqlcgen.Queries) error {
		// The lock orders this with a renewal, which ends a running sync as it stores the new session.
		if _, err := q.LockBusiness(ctx, r.business); db.IsNoRows(err) {
			return nil
		} else if err != nil {
			return fmt.Errorf("lock the business: %w", err)
		}
		n, err := q.FinishBankSync(ctx, sqlcgen.FinishBankSyncParams{BusinessID: r.business, ID: r.id, State: state, ErrorCode: errorCode})
		if err != nil {
			return fmt.Errorf("finish the sync: %w", err)
		}
		// A replaced run says nothing about the connection, which has a new session.
		if n == 0 {
			return nil
		}
		finished = true
		if connectionState != "" {
			if err := q.SetBankConnectionState(ctx, sqlcgen.SetBankConnectionStateParams{BusinessID: r.business, ID: r.connection, State: connectionState}); err != nil {
				return fmt.Errorf("set the state of the connection: %w", err)
			}
		}
		if code != "" {
			return nil
		}
		now := w.now()
		if err := q.SetBankConnectionSynced(ctx, sqlcgen.SetBankConnectionSyncedParams{BusinessID: r.business, ID: r.connection, LastSyncedAt: &now}); err != nil {
			return fmt.Errorf("set the time of the sync: %w", err)
		}
		return w.Connections.Resume(ctx, q, r.business, r.connection, r.read)
	})
	if err == nil && finished && w.Counter != nil {
		w.Counter.BankSync(ctx, result)
	}
	return err
}

// extend keeps the run claimed. A run that no longer runs ends with errGone.
func (w *Worker) extend(ctx context.Context, q *sqlcgen.Queries, r *run, added int) error {
	until := w.now().Add(lease)
	n, err := q.ExtendBankSyncLease(ctx, sqlcgen.ExtendBankSyncLeaseParams{
		BusinessID: r.business, ID: r.id, LeaseExpiresAt: &until,
		Added: int32(added), //nolint:gosec // At most maxEntries.
	})
	if err != nil {
		return fmt.Errorf("extend the lease: %w", err)
	}
	if n == 0 {
		return errGone
	}
	return nil
}

func (w *Worker) sync(ctx context.Context, r *run) error {
	var conn sqlcgen.ListBankConnectionsRow
	var accounts []connection.Account
	err := db.InBusinessTx(ctx, w.Pool, r.business, func(q *sqlcgen.Queries) error {
		var err error
		r.connection, err = q.GetRunningBankSync(ctx, sqlcgen.GetRunningBankSyncParams{BusinessID: r.business, ID: r.id})
		if db.IsNoRows(err) {
			return errGone
		}
		if err != nil {
			return fmt.Errorf("find the sync: %w", err)
		}
		found, err := q.ListBankConnections(ctx, sqlcgen.ListBankConnectionsParams{BusinessID: r.business, OnlyID: &r.connection})
		if err != nil {
			return fmt.Errorf("find the connection: %w", err)
		}
		// Without the person of the consent as a member, nothing is read until an owner renews it.
		if len(found) == 0 || found[0].State != "active" || !found[0].ConsentByMember {
			return errGone
		}
		conn = found[0]
		accounts, err = q.ListBankConnectionAccounts(ctx, sqlcgen.ListBankConnectionAccountsParams{BusinessID: r.business, BankConnectionID: &r.connection})
		if err != nil {
			return fmt.Errorf("list the accounts: %w", err)
		}
		return nil
	})
	if err != nil {
		return err
	}
	r.consentBy = *conn.ConsentBy
	if conn.ConsentExpiresAt != nil && !w.now().Before(*conn.ConsentExpiresAt) {
		return enablebanking.ErrConsentExpired
	}
	client, _, err := w.Connections.Client(ctx, r.business)
	if err != nil {
		return fmt.Errorf("load the application: %w", err)
	}
	for _, a := range accounts {
		if a.MoneyAccountID == nil || a.MoneyAccountArchived {
			continue
		}
		r.read[a.ID] = true
		if err := w.account(ctx, client, r, conn.BankName, a); err != nil {
			return err
		}
	}
	return nil
}

// account reads every page of one account and stores them in one transaction, so that a failed
// read moves nothing. The first read asks for the longest history, a later one starts 7 days before
// the last.
func (w *Worker) account(ctx context.Context, client *enablebanking.Client, r *run, bankName string, a connection.Account) error {
	at := w.now().UTC()
	from := ""
	if a.SyncedUntil != nil {
		from = a.SyncedUntil.AddDate(0, 0, -overlapDays).Format(time.DateOnly)
	}
	var entries []enablebanking.Transaction
	var stopped error
	err := client.Transactions(ctx, a.ProviderUid, from, func(page []enablebanking.Transaction) error {
		entries = append(entries, page...)
		if len(entries) > maxEntries {
			stopped = fmt.Errorf("more than %d entries: %w", maxEntries, bank.ErrFetched)
			return stopped
		}
		stopped = db.InBusinessTx(ctx, w.Pool, r.business, func(q *sqlcgen.Queries) error { return w.extend(ctx, q, r, 0) })
		return stopped
	})
	if stopped != nil {
		return stopped
	}
	if err != nil {
		return fmt.Errorf("%w: %w", errBank, err)
	}
	statements, err := bank.Fetch{IBAN: a.Iban, BankName: bankName, From: from, At: at, Entries: entries}.Statements()
	if err != nil {
		return err
	}
	today := time.Date(at.Year(), at.Month(), at.Day(), 0, 0, 0, 0, time.UTC)
	return db.InBusinessTx(ctx, w.Pool, r.business, func(q *sqlcgen.Queries) error {
		if _, err := q.LockBusiness(ctx, r.business); db.IsNoRows(err) {
			return errGone
		} else if err != nil {
			return fmt.Errorf("lock the business: %w", err)
		}
		if err := w.extend(ctx, q, r, 0); err != nil {
			return err
		}
		// The membership may have ended while the bank was sending the pages.
		member, err := q.GetMembership(ctx, sqlcgen.GetMembershipParams{BusinessID: r.business, UserID: r.consentBy})
		if db.IsNoRows(err) || err == nil && member.RemovedAt != nil {
			return errGone
		}
		if err != nil {
			return fmt.Errorf("check the consent holder: %w", err)
		}
		now, err := q.ListBankConnectionAccounts(ctx, sqlcgen.ListBankConnectionAccountsParams{BusinessID: r.business, BankConnectionID: &r.connection})
		if err != nil {
			return fmt.Errorf("list the accounts: %w", err)
		}
		// Another assignment since the read: what was read belongs elsewhere now.
		if !unchanged(now, a) {
			delete(r.read, a.ID)
			return nil
		}
		added, err := bank.AddFetched(ctx, q, r.business, r.consentBy, *a.MoneyAccountID, statements)
		if err != nil {
			return err
		}
		if err := q.SetBankConnectionAccountSynced(ctx, sqlcgen.SetBankConnectionAccountSyncedParams{BusinessID: r.business, ID: a.ID, SyncedUntil: &today}); err != nil {
			return fmt.Errorf("set how far the account is read: %w", err)
		}
		return w.extend(ctx, q, r, added)
	})
}

// unchanged reports whether the account still goes to the same money account, which takes
// transactions.
func unchanged(now []connection.Account, a connection.Account) bool {
	for _, n := range now {
		if n.ID == a.ID {
			return n.MoneyAccountID != nil && *n.MoneyAccountID == *a.MoneyAccountID && !n.MoneyAccountArchived
		}
	}
	return false
}
