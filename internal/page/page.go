// SPDX-License-Identifier: Elastic-2.0

// Package page cuts a list into pages along the IDs, which are UUIDv7 and so follow time.
package page

import (
	"errors"

	"github.com/google/uuid"
)

// The limits of one page.
const (
	DefaultLimit = 50
	MaxLimit     = 200
)

// ErrInvalid says that the limit or the cursor of a request is not usable.
var ErrInvalid = errors.New("the limit or the cursor is not valid")

// Request is the page a caller asks for.
type Request struct {
	Limit int
	// Cursor is the ID of the last item of the page before, or uuid.Nil.
	Cursor uuid.UUID
}

// Parse reads the parameters limit and cursor.
func Parse(limit *int, cursor *string) (Request, error) {
	r := Request{Limit: DefaultLimit}
	if limit != nil {
		if *limit < 1 || *limit > MaxLimit {
			return Request{}, ErrInvalid
		}
		r.Limit = *limit
	}
	if cursor != nil && *cursor != "" {
		id, err := uuid.Parse(*cursor)
		if err != nil {
			return Request{}, ErrInvalid
		}
		r.Cursor = id
	}
	return r, nil
}

// Rows is how many rows to read: one more than the page, to see whether another page follows.
// The limit is at most MaxLimit.
func (r Request) Rows() int32 { return int32(r.Limit + 1) } //nolint:gosec // At most 201.

// Cut returns the items of the page and the cursor of the next one, or an empty cursor.
func Cut[T any](r Request, rows []T, id func(T) uuid.UUID) ([]T, string) {
	if len(rows) <= r.Limit {
		return rows, ""
	}
	rows = rows[:r.Limit]
	return rows, id(rows[len(rows)-1]).String()
}
