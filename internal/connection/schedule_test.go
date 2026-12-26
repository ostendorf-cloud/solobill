// SPDX-License-Identifier: Elastic-2.0

package connection

import (
	"testing"
	"time"

	"github.com/ostendorf-cloud/solobill/internal/db/sqlcgen"
)

var start = time.Date(2026, 1, 15, 0, 0, 0, 0, time.UTC)

func hours(n int) time.Time { return start.Add(time.Duration(n) * time.Hour) }

type kind int

const (
	manual kind = iota
	scheduled
)

func ran(at int, k kind) sqlcgen.ListRecentBankSyncRunsRow {
	finished := hours(at).Add(time.Minute)
	return sqlcgen.ListRecentBankSyncRunsRow{CreatedAt: hours(at), Scheduled: k == scheduled, State: "succeeded", FinishedAt: &finished}
}

func limited(at int, k kind) sqlcgen.ListRecentBankSyncRunsRow {
	r, code := ran(at, k), CodeRateLimited
	r.State, r.ErrorCode = "failed", &code
	return r
}

func TestSchedule(t *testing.T) {
	t.Parallel()
	minute := time.Minute
	for name, tc := range map[string]struct {
		// runs are newest first.
		runs                     []sqlcgen.ListRecentBankSyncRunsRow
		limit, manual, scheduled time.Time
	}{
		"no run": {},
		// The sync after a consent is a run like one that a person asked for.
		"after a sync of a person or a consent": {
			runs: []sqlcgen.ListRecentBankSyncRunsRow{ran(0, manual)}, scheduled: hours(8),
		},
		"after a scheduled sync": {
			runs: []sqlcgen.ListRecentBankSyncRunsRow{ran(0, scheduled)}, scheduled: hours(8),
		},
		"after a rate limit": {
			runs:   []sqlcgen.ListRecentBankSyncRunsRow{limited(0, scheduled)},
			manual: hours(6).Add(minute), scheduled: hours(6).Add(minute),
		},
		"an older rate limit counts no more": {
			runs: []sqlcgen.ListRecentBankSyncRunsRow{ran(7, manual), limited(0, scheduled)}, scheduled: hours(15),
		},
		"three scheduled leave one to the person": {
			runs:      []sqlcgen.ListRecentBankSyncRunsRow{ran(16, scheduled), ran(8, scheduled), ran(0, scheduled)},
			scheduled: hours(24),
		},
		"the third newest scheduled counts, not the oldest run": {
			runs:      []sqlcgen.ListRecentBankSyncRunsRow{ran(17, scheduled), ran(9, scheduled), ran(1, scheduled), ran(0, manual)},
			limit:     hours(24),
			manual:    hours(24),
			scheduled: hours(25),
		},
		"four runs block both": {
			runs:      []sqlcgen.ListRecentBankSyncRunsRow{ran(3, manual), ran(2, manual), ran(1, manual), ran(0, manual)},
			limit:     hours(24),
			manual:    hours(24),
			scheduled: hours(24),
		},
		"the limit lasts longer than a rate limit": {
			runs:      []sqlcgen.ListRecentBankSyncRunsRow{limited(3, manual), ran(2, manual), ran(1, manual), ran(0, manual)},
			limit:     hours(24),
			manual:    hours(24),
			scheduled: hours(24),
		},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			if got := limitFrees(tc.runs); !got.Equal(tc.limit) {
				t.Errorf("limit %v, want %v", got, tc.limit)
			}
			if got := manualAt(tc.runs); !got.Equal(tc.manual) {
				t.Errorf("manual %v, want %v", got, tc.manual)
			}
			if got := scheduledAt(tc.runs); !got.Equal(tc.scheduled) {
				t.Errorf("scheduled %v, want %v", got, tc.scheduled)
			}
		})
	}
}
