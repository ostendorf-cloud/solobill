// SPDX-License-Identifier: Elastic-2.0

// Package problem is the error a rule of the service returns to a caller: a status, a stable code
// and fixed text. The HTTP server writes it as an RFC 9457 answer. It never holds data of a
// request, with one exception: the answer to a bank file with other columns names them, at most 20
// of 60 printable characters each. That text goes into the answer only, never into a log or the
// audit log.
package problem

import (
	"net/http"
	"time"
)

// The codes of api/openapi.yaml.
const (
	InvalidRequest      = "invalid_request"
	Unauthenticated     = "unauthenticated"
	Forbidden           = "forbidden"
	NotFound            = "not_found"
	MethodNotAllowed    = "method_not_allowed"
	Conflict            = "conflict"
	IdempotencyConflict = "idempotency_conflict"
	QuoteGone           = "quote_gone"
	TooLarge            = "too_large"
	RateLimited         = "rate_limited"
	Unavailable         = "unavailable"
	Internal            = "internal"
	VatRegimeMissing    = "vat_regime_missing"
	VatRegimeMismatch   = "vat_regime_mismatch"
	DraftChanged        = "draft_changed"
	NotDraft            = "not_draft"
	ValidationFailed    = "validation_failed"
	LastOwner           = "last_owner"
	AlreadyMember       = "already_member"
	AlreadyInvited      = "already_invited"
	NumberSeriesLocked  = "number_series_locked"
	NumberSeriesLower   = "number_series_lower"
	NumberFormatLocked  = "number_format_locked"
	NumberTaken         = "number_taken"
	Archived            = "archived"
	NotIssued           = "not_issued"
	NotAnEInvoice       = "not_an_e_invoice"
	InvoiceCanceled     = "invoice_canceled"
	CorrectionBase      = "correction_base_changed"
	AlreadyReversed     = "already_reversed"
	RefundTooHigh       = "refund_too_high"
	OpenAmountChanged   = "open_amount_changed"
	FileStoreDown       = "file_store_unavailable"
	LogoUnreadable      = "logo_unreadable"
	LogoNotPrintable    = "logo_not_printable"
	LogoTooManyPixels   = "logo_too_many_pixels"
	FileTypeNotAllowed  = "file_type_not_allowed"
	PoolMixed           = "pool_mixed"
	AssetExists         = "asset_exists"
	AssetDisposed       = "asset_disposed"
	AssetLimitReached   = "asset_limit_reached"
	YearClosed          = "year_closed"
	YearNotClosable     = "year_not_closable"
	FiguresChanged      = "figures_changed"
	BankFileUnreadable  = "bank_file_unreadable"
	BankFileColumns     = "bank_file_columns"
	BankFileAccount     = "bank_file_account"
	BankFileCurrency    = "bank_file_currency"
	AlreadyImported     = "already_imported"
	AlreadyMatched      = "already_matched"
	ImportRefused       = "import_refused"
	ImportUnreadable    = "import_unreadable"
	FiledFiguresDiffer  = "filed_figures_differ"

	BankConnectionOff         = "bank_connection_off"
	BankApplicationMissing    = "bank_application_missing"
	BankApplicationExists     = "bank_application_exists"
	BankApplicationInUse      = "bank_application_in_use"
	BankApplicationRejected   = "bank_application_rejected"
	BankApplicationUnreadable = "bank_application_unreadable"
	BankUnknown               = "bank_unknown"
	BankUnavailable           = "bank_unavailable"
	BankRateLimited           = "bank_rate_limited"
	BankConnectionNotActive   = "bank_connection_not_active"
	BankAccountMismatch       = "bank_account_mismatch"
	BankSyncLimit             = "bank_sync_limit"

	PushOff = "push_off"
)

// The codes of a field.
const (
	FieldRequired     = "required"
	FieldInvalid      = "invalid"
	FieldNotPrintable = "not_printable"
)

// Field is one field that is missing or wrong.
type Field struct {
	Field, Code, Detail string
}

// Error is an answer to a caller.
type Error struct {
	Status        int
	Code          string
	Title, Detail string
	Fields        []Field
	// RetryAfter is when to ask again, for an answer with the header Retry-After.
	RetryAfter time.Duration
}

func (e *Error) Error() string { return e.Code + ": " + e.Title }

// New builds an Error.
func New(status int, code, title string) *Error {
	return &Error{Status: status, Code: code, Title: title}
}

// Invalid is a request with one wrong field.
func Invalid(field, detail string) *Error {
	return &Error{
		Status: http.StatusBadRequest, Code: InvalidRequest, Title: "The request is not valid", Detail: field + ": " + detail,
		Fields: []Field{{Field: field, Code: FieldInvalid, Detail: detail}},
	}
}

// NotFoundError is the answer for what does not exist or belongs to a business of others.
func NotFoundError() *Error { return New(http.StatusNotFound, NotFound, "Not found") }
