// SPDX-License-Identifier: Elastic-2.0

package connection

import (
	"context"
	"fmt"
	"slices"
	"time"

	"github.com/google/uuid"

	"github.com/ostendorf-cloud/solobill/internal/db/sqlcgen"
)

const (
	// RunsPerDay is the most syncs of one connection in 24 hours. Every fetch counts as
	// unattended, and many banks allow 4 a day.
	RunsPerDay = 4
	// scheduledPerDay is how many of them the schedule may use. The rest is left to the person.
	scheduledPerDay = 3
	// scheduleInterval is how long after the latest run the next scheduled one is due.
	scheduleInterval = 8 * time.Hour
	// rateLimitWait is how long no sync starts after the bank limited the requests. It is shorter
	// than scheduleInterval, so it is the shortest wait of the schedule.
	rateLimitWait = 6 * time.Hour
	day           = 24 * time.Hour
)

// The functions below take the newest runs of a connection, newest first. RunsPerDay of them are
// enough, because there are never more in 24 hours. A zero time means at once.

func later(a, b time.Time) time.Time {
	if b.After(a) {
		return b
	}
	return a
}

// limitFrees returns from when the limit of all syncs has room.
func limitFrees(runs []sqlcgen.ListRecentBankSyncRunsRow) time.Time {
	if len(runs) < RunsPerDay {
		return time.Time{}
	}
	return runs[RunsPerDay-1].CreatedAt.Add(day)
}

func rateLimited(runs []sqlcgen.ListRecentBankSyncRunsRow) bool {
	return len(runs) > 0 && runs[0].ErrorCode != nil && *runs[0].ErrorCode == CodeRateLimited && runs[0].FinishedAt != nil
}

// manualAt returns from when a sync that a person asks for can start.
func manualAt(runs []sqlcgen.ListRecentBankSyncRunsRow) time.Time {
	at := limitFrees(runs)
	if rateLimited(runs) {
		at = later(at, runs[0].FinishedAt.Add(rateLimitWait))
	}
	return at
}

// scheduledAt returns when the next scheduled sync is due.
func scheduledAt(runs []sqlcgen.ListRecentBankSyncRunsRow) time.Time {
	at := manualAt(runs)
	scheduled := 0
	for _, r := range runs {
		if !r.Scheduled {
			continue
		}
		if scheduled++; scheduled == scheduledPerDay {
			at = later(at, r.CreatedAt.Add(day))
			break
		}
	}
	// After a rate limit, the wait above stands in place of the interval.
	if len(runs) > 0 && !rateLimited(runs) {
		at = later(at, runs[0].CreatedAt.Add(scheduleInterval))
	}
	return at
}

// waiting reports whether a run is queued or running.
func waiting(runs []sqlcgen.ListRecentBankSyncRunsRow) bool {
	return slices.ContainsFunc(runs, func(r sqlcgen.ListRecentBankSyncRunsRow) bool { return r.State == "queued" || r.State == "running" })
}

func recentRuns(ctx context.Context, q *sqlcgen.Queries, businessID, id uuid.UUID) ([]sqlcgen.ListRecentBankSyncRunsRow, error) {
	runs, err := q.ListRecentBankSyncRuns(ctx, sqlcgen.ListRecentBankSyncRunsParams{BusinessID: businessID, BankConnectionID: id, MaxRows: RunsPerDay})
	if err != nil {
		return nil, fmt.Errorf("list the recent syncs: %w", err)
	}
	return runs, nil
}

// pending returns at when it is still to come, else nil.
func (s *Service) pending(at time.Time) *time.Time {
	if !at.After(s.now()) {
		return nil
	}
	at = at.UTC()
	return &at
}
