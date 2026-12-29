// SPDX-License-Identifier: Elastic-2.0

// Package filestore keeps files that never change: in an S3 store with versioning and object lock,
// or in a folder for development. The interface has no delete.
package filestore

import (
	"bytes"
	"context"
	"errors"
	"log/slog"
	"sync"
	"time"

	// The retention ends with a calendar year in Germany, also in an image without time zones.
	_ "time/tzdata"

	"github.com/ostendorf-cloud/solobill/internal/einvoice"
)

// MaxSize is the size of the largest receipt upload.
const MaxSize = 10 << 20

// A scaled 2400 by 2400 PNG can hold four bytes per pixel plus encoding overhead.
const maxStoredSize = 24 << 20

// RetentionYears is how long a voucher or an invoice is kept, counted from the end of the calendar
// year of the upload (section 147 AO).
const RetentionYears = 8

// ErrNotFound is a key or a version the store does not hold.
var ErrNotFound = errors.New("filestore: no such file")

// Lock says what keeps a stored file from being removed.
type Lock string

// The locks. A folder has none.
const (
	LockNone       Lock = "none"
	LockGovernance Lock = "governance"
	LockCompliance Lock = "compliance"
)

// State says whether files can be stored, and why not.
type State string

// The states.
const (
	Ready         State = "ready"
	NotConfigured State = "not_configured"
	Unreachable   State = "unreachable"
	NoVersioning  State = "no_versioning"
	NoObjectLock  State = "no_object_lock"
)

// Object is a file to store.
type Object struct {
	// Key is "<business>/<file>".
	Key         string
	Body        []byte
	ContentType string
	SHA256      []byte
	RetainUntil time.Time
}

// Stored is what the store confirmed about a file.
type Stored struct {
	// Version is empty for a folder.
	Version string
	Lock    Lock
}

// Content is a file as the store holds it.
type Content struct {
	Body []byte
	// Version is the version that was read. It differs from the one asked for when that one is gone
	// and the latest object of the key was read instead. Empty for a folder.
	Version string
}

// Store keeps files.
type Store interface {
	// Put stores a new file. It returns only when the lock it reports is confirmed.
	Put(ctx context.Context, o Object) (Stored, error)
	// Get reads one version of a file, at most maxStoredSize+1 bytes of it. When that version is gone, as
	// after a restore from a copy, it reads the latest object of the key. The caller has to compare
	// size and hash, because this fallback returns whatever lies under the key.
	Get(ctx context.Context, key, version string) (Content, error)
	// Retain locks one version until the date at least, and reports whether it had to change the lock.
	// It never shortens or weakens a lock, and returns only when the lock is confirmed.
	Retain(ctx context.Context, key, version string, lock Lock, until time.Time) (bool, error)
	// Check looks at the store now.
	Check(ctx context.Context) State
	// Lock is the lock of a file stored today.
	Lock() Lock
}

var berlin = func() *time.Location {
	l, err := time.LoadLocation("Europe/Berlin")
	if err != nil {
		panic(err)
	}
	return l
}()

// RetainUntil is the date until which a file that is uploaded now is kept: the start of the year
// after RetentionYears full calendar years in Germany.
func RetainUntil(now time.Time) time.Time {
	return time.Date(now.In(berlin).Year()+RetentionYears+1, time.January, 1, 0, 0, 0, 0, berlin)
}

// The types of the files the store takes.
const (
	TypePDF  = "application/pdf"
	TypeJPEG = "image/jpeg"
	TypePNG  = "image/png"
	TypeXML  = "application/xml"
)

// DetectType tells the type of a file from its content. A name or a type that a client sends
// decides nothing. XML without a declaration is one when its root element is the one of an
// e-invoice.
func DetectType(b []byte) (string, bool) {
	switch {
	case bytes.HasPrefix(b, []byte("%PDF-")):
		return TypePDF, true
	case bytes.HasPrefix(b, []byte("\x89PNG\r\n\x1a\n")):
		return TypePNG, true
	case bytes.HasPrefix(b, []byte("\xff\xd8\xff")):
		return TypeJPEG, true
	case isXML(b), einvoice.IsInvoiceXML(b):
		return TypeXML, true
	}
	return "", false
}

// isXML looks for "<?xml" after an optional byte order mark and white space, in UTF-8 or UTF-16.
func isXML(b []byte) bool {
	const space, start = " \t\r\n", "<?xml"
	switch {
	case bytes.HasPrefix(b, []byte("\xff\xfe")):
		return utf16Starts(b[2:], 0, start)
	case bytes.HasPrefix(b, []byte("\xfe\xff")):
		return utf16Starts(b[2:], 1, start)
	}
	b = bytes.TrimPrefix(b, []byte("\xef\xbb\xbf"))
	return bytes.HasPrefix(bytes.TrimLeft(b, space), []byte(start))
}

// utf16Starts reports whether the two byte units of b spell s, whose characters are ASCII. low is
// the index of the low byte in a unit.
func utf16Starts(b []byte, low int, s string) bool {
	if len(b) < 2*len(s) {
		return false
	}
	for i := range len(s) {
		if b[2*i+low] != s[i] || b[2*i+1-low] != 0 {
			return false
		}
	}
	return true
}

// stateTTL is how long a checked state counts.
const stateTTL = time.Minute

// Monitor holds the store with its state. The state is checked when it is asked for and the last
// check is older than a minute. No goroutine runs.
type Monitor struct {
	store  Store
	logger *slog.Logger
	now    func() time.Time

	mu      sync.Mutex
	state   State
	checked time.Time
}

// NewMonitor watches store, which is nil when none is configured. now is time.Now when nil.
func NewMonitor(store Store, logger *slog.Logger, now func() time.Time) *Monitor {
	if now == nil {
		now = time.Now
	}
	return &Monitor{store: store, logger: logger, now: now}
}

// State returns the state of the store. A change of it is logged.
func (m *Monitor) State(ctx context.Context) State {
	m.mu.Lock()
	defer m.mu.Unlock()
	now := m.now()
	if m.state != "" && now.Sub(m.checked) < stateTTL {
		return m.state
	}
	state := NotConfigured
	if m.store != nil {
		// A request that goes away must not leave "unreachable" behind for the next minute.
		state = m.store.Check(context.WithoutCancel(ctx))
	}
	if state != m.state && (m.state != "" || state != Ready) {
		m.logger.WarnContext(ctx, "file store state changed", "state", string(state), "before", string(m.state))
	}
	m.state, m.checked = state, now
	return state
}

// Lock is the lock of a file stored today.
func (m *Monitor) Lock() Lock {
	if m.store == nil {
		return LockNone
	}
	return m.store.Lock()
}

// Store returns the store, which is nil when none is configured.
func (m *Monitor) Store() Store { return m.store }
