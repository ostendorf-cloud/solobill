// Copyright 2026 Simon Ostendorf
// SPDX-License-Identifier: Elastic-2.0

package pgstore

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgconn"
	"github.com/ostendorf-cloud/govue/optin"
)

func TestRetry(t *testing.T) {
	t.Parallel()

	unique := &pgconn.PgError{Code: codeUniqueViolation, ConstraintName: "waitlist_entries_pkey"}
	serialization := &pgconn.PgError{Code: codeSerializationFailure}
	check := &pgconn.PgError{Code: "23514", ConstraintName: "waitlist_entries_shape"}
	boom := errors.New("connection reset")

	tests := []struct {
		name      string
		results   []error
		wantCalls int
		wantErr   error
	}{
		{name: "succeeds at once", results: []error{nil}, wantCalls: 1},
		{name: "runs again after a unique violation", results: []error{storeError("insert", unique), nil}, wantCalls: 2},
		{name: "runs again after a serialization failure", results: []error{storeError("commit", serialization), nil}, wantCalls: 2},
		{name: "gives up after the last attempt", results: repeat(storeError("insert", unique), 10), wantCalls: 3, wantErr: ErrTooManyConflicts},
		{name: "stops on a check violation", results: []error{storeError("insert", check), nil}, wantCalls: 1, wantErr: check},
		{name: "stops on a plain error", results: []error{boom, nil}, wantCalls: 1, wantErr: boom},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			calls := 0
			err := retry(context.Background(), 3, func() error {
				result := tt.results[calls]
				calls++

				return result
			})

			if calls != tt.wantCalls {
				t.Errorf("fn ran %d times, want %d", calls, tt.wantCalls)
			}
			if tt.wantErr == nil {
				if err != nil {
					t.Fatalf("got error %v, want none", err)
				}

				return
			}
			if !errors.Is(err, tt.wantErr) {
				t.Errorf("got error %v, want %v", err, tt.wantErr)
			}
		})
	}
}

func TestRetry_stopsOnADoneContext(t *testing.T) {
	t.Parallel()

	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	calls := 0
	err := retry(ctx, 3, func() error {
		calls++

		return nil
	})

	if !errors.Is(err, context.Canceled) {
		t.Errorf("got error %v, want context.Canceled", err)
	}
	if calls != 0 {
		t.Errorf("fn ran %d times on a done context, want 0", calls)
	}
}

func TestStoreError_keepsTheCodeAndDropsTheText(t *testing.T) {
	t.Parallel()

	const address = "ada.lovelace@example.org"
	// PgError.Error prints Severity, Message and Code, never Detail. The
	// address sits in Message too, the way a value rejected by an input check
	// is quoted, so the assertion below can fail when the text passes through.
	pgErr := &pgconn.PgError{
		Code:           codeUniqueViolation,
		Message:        `invalid input syntax for type bytea: "` + address + `"`,
		Detail:         "Key (address)=(" + address + ") already exists.",
		ConstraintName: "waitlist_entries_pkey",
	}

	err := storeError("insert", pgErr)

	for name, text := range map[string]string{"Error": err.Error(), "%+v": fmt.Sprintf("%+v", err)} {
		if strings.Contains(text, address) {
			t.Errorf("%s text %q carries the address", name, text)
		}
	}
	for _, want := range []string{"insert", codeUniqueViolation, "waitlist_entries_pkey"} {
		if !strings.Contains(err.Error(), want) {
			t.Errorf("error text %q lacks %q", err.Error(), want)
		}
	}

	var got *pgconn.PgError
	if !errors.As(err, &got) || got.Code != codeUniqueViolation {
		t.Errorf("errors.As does not reach the PgError with code %s", codeUniqueViolation)
	}
}

func TestToParams(t *testing.T) {
	t.Parallel()

	created := time.Date(2026, time.November, 28, 10, 0, 0, 0, time.UTC)
	hash := optin.TokenHash{1, 2, 3}

	tests := []struct {
		name         string
		entry        optin.Entry
		wantHash     bool
		wantConfirm  bool
		wantLastSent bool
		wantErr      bool
	}{
		{
			name:     "pending keeps the token hash",
			entry:    optin.Entry{State: optin.StatePending, Address: "ada@example.org", ConsentVersion: "v1", Created: created, ConfirmHash: hash},
			wantHash: true,
		},
		{
			name:        "confirmed drops the token hash",
			entry:       optin.Entry{State: optin.StateConfirmed, Address: "ada@example.org", ConsentVersion: "v1", Created: created, Confirmed: created, ConfirmHash: hash},
			wantConfirm: true,
		},
		{
			name:         "counter keeps the send time",
			entry:        optin.Entry{State: optin.StateCounter, Created: created, Sends: 1, LastSent: created},
			wantLastSent: true,
		},
		{name: "state none is refused", entry: optin.Entry{State: optin.StateNone}, wantErr: true},
		{name: "an unknown state is refused", entry: optin.Entry{State: optin.State(9)}, wantErr: true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			p, err := toParams(tt.entry)
			if tt.wantErr {
				if err == nil {
					t.Fatal("got no error, want one")
				}

				return
			}
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}

			if got := p.ConfirmHash != nil; got != tt.wantHash {
				t.Errorf("token hash stored = %v, want %v", got, tt.wantHash)
			}
			if got := p.ConfirmedAt.Valid; got != tt.wantConfirm {
				t.Errorf("confirmation time stored = %v, want %v", got, tt.wantConfirm)
			}
			if got := p.LastSentAt.Valid; got != tt.wantLastSent {
				t.Errorf("last send time stored = %v, want %v", got, tt.wantLastSent)
			}
		})
	}
}

func repeat(err error, n int) []error {
	out := make([]error, n)
	for i := range out {
		out[i] = err
	}

	return out
}
