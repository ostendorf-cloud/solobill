// SPDX-License-Identifier: Elastic-2.0

// Package connection keeps the bank connection of a business: its application at Enable Banking,
// the connections to banks, their consent and which money account each account of a bank goes to.
// Every write runs under the lock of the business, no request to a bank runs inside a database
// transaction, and no error or log line holds a key, a state, a code or a session id.
package connection

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"regexp"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/ostendorf-cloud/solobill/internal/audit"
	"github.com/ostendorf-cloud/solobill/internal/bank/enablebanking"
	"github.com/ostendorf-cloud/solobill/internal/business"
	"github.com/ostendorf-cloud/solobill/internal/db"
	"github.com/ostendorf-cloud/solobill/internal/db/sqlcgen"
	"github.com/ostendorf-cloud/solobill/internal/problem"
	"github.com/ostendorf-cloud/solobill/internal/seal"
	"github.com/ostendorf-cloud/solobill/internal/secret"
	"github.com/ostendorf-cloud/solobill/internal/token"
)

const (
	// CallbackPath is the path of the redirect address of the applications.
	CallbackPath = "/v1/bank-callback"
	// stateTTL is how long a started consent may take.
	stateTTL = 10 * time.Minute
	// maxConnections is the most connections of one business.
	maxConnections = 20
	// defaultCountry is asked when a new application is checked.
	defaultCountry = "DE"
	// maxText is what is kept of a name of a bank or of an account.
	maxText = 200

	stateActive = "active"
)

// The results of a return from a bank, which the page of the connection shows.
const (
	Connected = "connected"
	Refused   = "refused"
	Failed    = "failed"
)

// The contexts that bind a sealed value to its row.
func applicationContext(id uuid.UUID) string { return "bank_application:" + id.String() }

func sessionContext(id uuid.UUID) string { return "bank_connection:" + id.String() }

// Counter counts the finished syncs.
type Counter interface {
	BankSync(ctx context.Context, result string)
}

// Service keeps the bank connection.
type Service struct {
	Pool *pgxpool.Pool
	// Secrets seals the key and the session. It is nil when the connection is off.
	Secrets  *seal.Cipher
	Provider *enablebanking.Provider
	// PublicURL is the address of the API.
	PublicURL string
	// Counter counts the syncs that a renewal or a removal ends. Nil counts nothing.
	Counter Counter
	Logger  *slog.Logger
	Now     func() time.Time
}

// Application is the application of a business at Enable Banking, without its key.
type Application struct {
	ApplicationID string
	CreatedAt     time.Time
}

// Setup is what the page of the connection starts with.
type Setup struct {
	Enabled     bool
	RedirectURL string
	// Application is nil when the business has none.
	Application *Application
}

// Account is one account of a consent.
type Account = sqlcgen.ListBankConnectionAccountsRow

// Connection is a connection with its accounts and syncs.
type Connection struct {
	sqlcgen.ListBankConnectionsRow
	Accounts []Account
	LastRun  *sqlcgen.ListLatestBankSyncRunsRow
	// NextSync is set while no sync can start: the limit is reached, or the bank limited the
	// requests.
	NextSync *time.Time
	// NextScheduled is when the next scheduled sync is due, which can be past. It is nil while the
	// schedule reads nothing of the connection, and while a sync waits or runs.
	NextScheduled *time.Time
}

// Assignment says where an account of a bank goes. A nil money account reads it no more.
type Assignment struct {
	AccountID      uuid.UUID
	MoneyAccountID *uuid.UUID
}

func (s *Service) now() time.Time {
	if s.Now != nil {
		return s.Now()
	}
	return time.Now()
}

func (s *Service) logger() *slog.Logger {
	if s.Logger != nil {
		return s.Logger
	}
	return slog.Default()
}

// RedirectURL is the address an owner registers for the application.
func (s *Service) RedirectURL() string { return s.PublicURL + CallbackPath }

// Enabled reports whether the connection is on.
func (s *Service) Enabled() bool { return s.Secrets != nil }

func off() error {
	return problem.New(http.StatusConflict, problem.BankConnectionOff, "The bank connection is off")
}

func (s *Service) tx(ctx context.Context, businessID, user uuid.UUID, need business.Role, fn func(q *sqlcgen.Queries) error) error {
	check := business.Allow(businessID, user, need)
	return db.InBusinessTx(ctx, s.Pool, businessID, func(q *sqlcgen.Queries) error {
		if err := check(ctx, q); err != nil {
			return err
		}
		return fn(q)
	})
}

// locked runs fn with the business locked, as every write of the bookkeeping does. That one lock
// orders the writes of the connection, its syncs and the files of the bank.
func (s *Service) locked(ctx context.Context, businessID uuid.UUID, fn func(q *sqlcgen.Queries) error) error {
	return db.InBusinessTx(ctx, s.Pool, businessID, func(q *sqlcgen.Queries) error {
		if _, err := q.LockBusiness(ctx, businessID); err != nil {
			return fmt.Errorf("lock the business: %w", err)
		}
		return fn(q)
	})
}

// write is locked for a person with a role.
func (s *Service) write(ctx context.Context, businessID, user uuid.UUID, need business.Role, fn func(q *sqlcgen.Queries) error) error {
	check := business.Allow(businessID, user, need)
	return s.locked(ctx, businessID, func(q *sqlcgen.Queries) error {
		if err := check(ctx, q); err != nil {
			return err
		}
		return fn(q)
	})
}

// allowed refuses a person without the role, and everyone while the connection is off.
func (s *Service) allowed(ctx context.Context, businessID, user uuid.UUID, need business.Role) error {
	if err := s.tx(ctx, businessID, user, need, func(*sqlcgen.Queries) error { return nil }); err != nil {
		return err
	}
	if !s.Enabled() {
		return off()
	}
	return nil
}

// bankError turns an error of the provider into a refusal. The cause holds no identifier.
func (s *Service) bankError(ctx context.Context, what string, err error) error {
	switch {
	case errors.Is(err, enablebanking.ErrRejected):
		return problem.New(http.StatusConflict, problem.BankApplicationRejected, "Enable Banking does not accept the application ID and key")
	case errors.Is(err, enablebanking.ErrRateLimited):
		return problem.New(http.StatusTooManyRequests, problem.BankRateLimited, "The bank limits the requests")
	case errors.Is(err, enablebanking.ErrUnknownBank):
		return problem.New(http.StatusConflict, problem.BankUnknown, "The bank is not offered for this kind of account")
	}
	s.logger().WarnContext(ctx, what, "error", err)
	return problem.New(http.StatusServiceUnavailable, problem.BankUnavailable, "The bank cannot be reached")
}

func unreadableApplication() error {
	return problem.New(http.StatusConflict, problem.BankApplicationUnreadable, "The stored key cannot be used")
}

func missingApplication() error {
	return problem.New(http.StatusConflict, problem.BankApplicationMissing, "The business has no application of Enable Banking")
}

// Setup says whether the connection is on and which application the business has.
func (s *Service) Setup(ctx context.Context, businessID, user uuid.UUID) (Setup, error) {
	out := Setup{Enabled: s.Enabled(), RedirectURL: s.RedirectURL()}
	err := s.tx(ctx, businessID, user, business.ReadOnly, func(q *sqlcgen.Queries) error {
		row, err := q.GetBankApplication(ctx, businessID)
		if db.IsNoRows(err) {
			return nil
		}
		if err != nil {
			return fmt.Errorf("read the application: %w", err)
		}
		out.Application = &Application{ApplicationID: row.ApplicationID, CreatedAt: row.CreatedAt}
		return nil
	})
	return out, err
}

// AddApplication checks the pair with a request for a bank list, then stores the key sealed.
func (s *Service) AddApplication(ctx context.Context, businessID, user uuid.UUID, applicationID string, key secret.String) (Application, error) {
	var out Application
	if err := s.allowed(ctx, businessID, user, business.Owner); err != nil {
		return out, err
	}
	applicationID = strings.TrimSpace(applicationID)
	if applicationID == "" {
		return out, problem.Invalid("application_id", "is required")
	}
	if err := problem.Text("application_id", applicationID, 100); err != nil {
		return out, err
	}
	if key == "" || len(key.Reveal()) > 10000 {
		return out, problem.Invalid("private_key", "an RSA key in PEM")
	}
	exists := problem.New(http.StatusConflict, problem.BankApplicationExists, "The business has an application already")
	setup, err := s.Setup(ctx, businessID, user)
	if err != nil {
		return out, err
	}
	if setup.Application != nil {
		return out, exists
	}
	client, err := s.Provider.Client(enablebanking.Credentials{ApplicationID: applicationID, PrivateKey: key})
	if err != nil {
		return out, s.bankError(ctx, "reading a bank application failed", err)
	}
	if _, err := client.Banks(ctx, defaultCountry); err != nil {
		return out, s.bankError(ctx, "checking a bank application failed", err)
	}
	id, err := uuid.NewV7()
	if err != nil {
		return out, fmt.Errorf("make an id: %w", err)
	}
	sealed, keyID, err := s.Secrets.Seal(key, applicationContext(id))
	if err != nil {
		return out, fmt.Errorf("seal the key: %w", err)
	}
	err = s.write(ctx, businessID, user, business.Owner, func(q *sqlcgen.Queries) error {
		created, err := q.InsertBankApplication(ctx, sqlcgen.InsertBankApplicationParams{
			ID: id, BusinessID: businessID, ApplicationID: applicationID, PrivateKey: sealed, KeyID: keyID, CreatedBy: user,
		})
		if isUniqueViolation(err) {
			return exists
		}
		if err != nil {
			return fmt.Errorf("store the application: %w", err)
		}
		out = Application{ApplicationID: applicationID, CreatedAt: created}
		return audit.Record(ctx, q, audit.Event{
			Business: businessID, Actor: user, Action: "bank_application.added", Entity: "bank_application", EntityID: id,
			Changes: map[string]any{"application_id": applicationID},
		})
	})
	return out, err
}

// RemoveApplication removes the application that no connection uses.
func (s *Service) RemoveApplication(ctx context.Context, businessID, user uuid.UUID) error {
	if err := s.allowed(ctx, businessID, user, business.Owner); err != nil {
		return err
	}
	return s.write(ctx, businessID, user, business.Owner, func(q *sqlcgen.Queries) error {
		row, err := q.GetBankApplication(ctx, businessID)
		if db.IsNoRows(err) {
			return problem.NotFoundError()
		}
		if err != nil {
			return fmt.Errorf("read the application: %w", err)
		}
		used, err := q.CountBankConnections(ctx, businessID)
		if err != nil {
			return fmt.Errorf("count the connections: %w", err)
		}
		if used > 0 {
			return problem.New(http.StatusConflict, problem.BankApplicationInUse, "A connection uses the application")
		}
		if _, err := q.DeleteBankApplication(ctx, businessID); err != nil {
			return fmt.Errorf("remove the application: %w", err)
		}
		return audit.Record(ctx, q, audit.Event{
			Business: businessID, Actor: user, Action: "bank_application.removed", Entity: "bank_application", EntityID: row.ID,
			Changes: map[string]any{},
		})
	})
}

// Client returns the client of the application of a business.
func (s *Service) Client(ctx context.Context, businessID uuid.UUID) (*enablebanking.Client, uuid.UUID, error) {
	if !s.Enabled() {
		return nil, uuid.Nil, off()
	}
	var row sqlcgen.GetBankApplicationRow
	err := db.InBusinessTx(ctx, s.Pool, businessID, func(q *sqlcgen.Queries) (err error) {
		row, err = q.GetBankApplication(ctx, businessID)
		return err
	})
	if db.IsNoRows(err) {
		return nil, uuid.Nil, missingApplication()
	}
	if err != nil {
		return nil, uuid.Nil, fmt.Errorf("read the application: %w", err)
	}
	key, err := s.Secrets.Open(row.PrivateKey, row.KeyID, applicationContext(row.ID))
	if err != nil {
		return nil, uuid.Nil, unreadableApplication()
	}
	client, err := s.Provider.Client(enablebanking.Credentials{ApplicationID: row.ApplicationID, PrivateKey: key})
	if err != nil {
		return nil, uuid.Nil, unreadableApplication()
	}
	return client, row.ID, nil
}

var countryPattern = regexp.MustCompile(`^[A-Z]{2}$`)

// Banks lists the banks of a country.
func (s *Service) Banks(ctx context.Context, businessID, user uuid.UUID, country string) ([]enablebanking.Bank, error) {
	if err := s.allowed(ctx, businessID, user, business.Owner); err != nil {
		return nil, err
	}
	if !countryPattern.MatchString(country) {
		return nil, problem.Invalid("country", "two capital letters")
	}
	client, _, err := s.Client(ctx, businessID)
	if err != nil {
		return nil, err
	}
	banks, err := client.Banks(ctx, country)
	if err != nil {
		return nil, s.bankError(ctx, "listing the banks failed", err)
	}
	return banks, nil
}

// list reads the connections of a business, or one of them.
func (s *Service) list(ctx context.Context, q *sqlcgen.Queries, businessID uuid.UUID, id *uuid.UUID) ([]Connection, error) {
	rows, err := q.ListBankConnections(ctx, sqlcgen.ListBankConnectionsParams{BusinessID: businessID, OnlyID: id})
	if err != nil {
		return nil, fmt.Errorf("list the connections: %w", err)
	}
	accounts, err := q.ListBankConnectionAccounts(ctx, sqlcgen.ListBankConnectionAccountsParams{BusinessID: businessID, BankConnectionID: id})
	if err != nil {
		return nil, fmt.Errorf("list the accounts: %w", err)
	}
	runs, err := q.ListLatestBankSyncRuns(ctx, businessID)
	if err != nil {
		return nil, fmt.Errorf("list the syncs: %w", err)
	}
	out := make([]Connection, 0, len(rows))
	for _, row := range rows {
		c := Connection{ListBankConnectionsRow: row, Accounts: []Account{}}
		for _, a := range accounts {
			if a.BankConnectionID == row.ID {
				c.Accounts = append(c.Accounts, a)
			}
		}
		for i := range runs {
			if runs[i].BankConnectionID == row.ID {
				c.LastRun = &runs[i]
			}
		}
		recent, err := recentRuns(ctx, q, businessID, row.ID)
		if err != nil {
			return nil, err
		}
		c.NextSync = s.pending(manualAt(recent))
		if readable(row) && assigned(c.Accounts) && !waiting(recent) {
			at := scheduledAt(recent)
			if at.IsZero() {
				at = s.now()
			}
			at = at.UTC()
			c.NextScheduled = &at
		}
		out = append(out, c)
	}
	return out, nil
}

// readable reports whether syncs may run: the consent is given by someone who is still a member.
func readable(c sqlcgen.ListBankConnectionsRow) bool {
	return c.State == stateActive && c.ConsentByMember
}

// assigned reports whether an account goes to a money account that takes transactions.
func assigned(accounts []Account) bool {
	for _, a := range accounts {
		if a.MoneyAccountID != nil && !a.MoneyAccountArchived {
			return true
		}
	}
	return false
}

func (s *Service) find(ctx context.Context, q *sqlcgen.Queries, businessID, id uuid.UUID) (Connection, error) {
	found, err := s.list(ctx, q, businessID, &id)
	if err != nil {
		return Connection{}, err
	}
	if len(found) == 0 {
		return Connection{}, problem.NotFoundError()
	}
	return found[0], nil
}

// Connections lists the connections of a business.
func (s *Service) Connections(ctx context.Context, businessID, user uuid.UUID) ([]Connection, error) {
	if err := s.allowed(ctx, businessID, user, business.ReadOnly); err != nil {
		return nil, err
	}
	var out []Connection
	err := s.tx(ctx, businessID, user, business.ReadOnly, func(q *sqlcgen.Queries) (err error) {
		out, err = s.list(ctx, q, businessID, nil)
		return err
	})
	return out, err
}

// Create adds a pending connection to a bank.
func (s *Service) Create(ctx context.Context, businessID, user uuid.UUID, bankName, country, psuType string) (Connection, error) {
	var out Connection
	if err := s.allowed(ctx, businessID, user, business.Owner); err != nil {
		return out, err
	}
	bankName = strings.TrimSpace(bankName)
	switch {
	case bankName == "":
		return out, problem.Invalid("bank_name", "is required")
	case !countryPattern.MatchString(country):
		return out, problem.Invalid("country", "two capital letters")
	case psuType != enablebanking.PSUBusiness && psuType != enablebanking.PSUPersonal:
		return out, problem.Invalid("psu_type", "business or personal")
	}
	if err := problem.Text("bank_name", bankName, maxText); err != nil {
		return out, err
	}
	err := s.write(ctx, businessID, user, business.Owner, func(q *sqlcgen.Queries) error {
		app, err := q.GetBankApplication(ctx, businessID)
		if db.IsNoRows(err) {
			return missingApplication()
		}
		if err != nil {
			return fmt.Errorf("read the application: %w", err)
		}
		n, err := q.CountBankConnections(ctx, businessID)
		if err != nil {
			return fmt.Errorf("count the connections: %w", err)
		}
		if n >= maxConnections {
			return problem.Invalid("bank_name", "a business has at most 20 connections")
		}
		id, err := uuid.NewV7()
		if err != nil {
			return fmt.Errorf("make an id: %w", err)
		}
		if err := q.InsertBankConnection(ctx, sqlcgen.InsertBankConnectionParams{
			ID: id, BusinessID: businessID, BankApplicationID: &app.ID, BankName: bankName, BankCountry: country, PsuType: psuType,
		}); err != nil {
			return fmt.Errorf("store the connection: %w", err)
		}
		out, err = s.find(ctx, q, businessID, id)
		return err
	})
	return out, err
}

// Authorize starts the consent of a connection, also to renew one. It returns the address of the
// bank. The state carries the language and the business to return to.
func (s *Service) Authorize(ctx context.Context, businessID, user, id uuid.UUID, locale string) (string, error) {
	if err := s.allowed(ctx, businessID, user, business.Owner); err != nil {
		return "", err
	}
	var row Connection
	if err := s.tx(ctx, businessID, user, business.Owner, func(q *sqlcgen.Queries) (err error) {
		row, err = s.find(ctx, q, businessID, id)
		return err
	}); err != nil {
		return "", err
	}
	client, applicationID, err := s.Client(ctx, businessID)
	if err != nil {
		return "", err
	}
	if row.BankApplicationID == nil || *row.BankApplicationID != applicationID {
		return "", missingApplication()
	}
	state := locale + "." + businessID.String() + "." + token.New()
	expires := s.now().Add(stateTTL)
	if err := s.write(ctx, businessID, user, business.Owner, func(q *sqlcgen.Queries) error {
		if _, err := s.find(ctx, q, businessID, id); err != nil {
			return err
		}
		return q.SetBankAuthState(ctx, sqlcgen.SetBankAuthStateParams{
			BusinessID: businessID, ID: id, AuthStateHash: token.Hash(state), AuthStateUserID: &user, AuthStateExpiresAt: &expires,
		})
	}); err != nil {
		return "", err
	}
	target, err := client.Authorize(ctx, enablebanking.ConsentRequest{
		Bank: row.BankName, Country: row.BankCountry, PSUType: row.PsuType, State: state, RedirectURL: s.RedirectURL(),
	})
	if err != nil {
		return "", s.bankError(ctx, "starting a consent failed", err)
	}
	return target, nil
}

// Finish completes a consent: the person who started it, still an owner, uses the state once, the
// session is stored sealed and the session it replaces is ended. It returns Connected with the
// connection, or Refused or Failed with no connection and the cause of a failure.
func (s *Service) Finish(ctx context.Context, businessID, user uuid.UUID, state, code string) (string, uuid.UUID, error) {
	if !s.Enabled() {
		return Failed, uuid.Nil, off()
	}
	var id uuid.UUID
	err := s.write(ctx, businessID, user, business.Owner, func(q *sqlcgen.Queries) error {
		row, err := q.TakeBankAuthState(ctx, sqlcgen.TakeBankAuthStateParams{
			BusinessID: businessID, AuthStateHash: token.Hash(state), AuthStateUserID: user,
		})
		if db.IsNoRows(err) {
			return nil
		}
		if err != nil {
			return fmt.Errorf("take the state: %w", err)
		}
		if row.AuthStateExpiresAt != nil && s.now().Before(*row.AuthStateExpiresAt) {
			id = row.ID
		}
		return nil
	})
	if err != nil {
		return Failed, uuid.Nil, err
	}
	if id == uuid.Nil {
		return Failed, uuid.Nil, nil
	}
	if code == "" {
		return Refused, uuid.Nil, nil
	}
	client, _, err := s.Client(ctx, businessID)
	if err != nil {
		return Failed, uuid.Nil, err
	}
	session, err := client.CreateSession(ctx, code)
	if err != nil {
		return Failed, uuid.Nil, s.bankError(ctx, "creating a bank session failed", err)
	}
	var old secret.String
	var ended int64
	err = s.write(ctx, businessID, user, business.Owner, func(q *sqlcgen.Queries) error {
		old, ended, err = s.store(ctx, q, businessID, user, id, session)
		return err
	})
	if err != nil {
		if err := s.end(ctx, client, session.ID); err != nil {
			s.logger().WarnContext(ctx, "ending a consent failed", "error", err)
		}
		return Failed, uuid.Nil, err
	}
	s.count(ctx, ended, CodeRenewed)
	if old != "" && old != session.ID {
		if err := s.end(ctx, client, old); err != nil {
			s.logger().WarnContext(ctx, "ending a consent failed", "error", err)
		}
	}
	return Connected, id, nil
}

// store keeps a new session and its accounts. It returns the session it replaces and how many
// running syncs it ended.
func (s *Service) store(ctx context.Context, q *sqlcgen.Queries, businessID, user, id uuid.UUID, session enablebanking.Session) (secret.String, int64, error) {
	row, err := s.find(ctx, q, businessID, id)
	if err != nil {
		return "", 0, err
	}
	old := s.openSession(id, row.SessionID, row.KeyID)
	sealed, keyID, err := s.Secrets.Seal(session.ID, sessionContext(id))
	if err != nil {
		return "", 0, fmt.Errorf("seal the session: %w", err)
	}
	// Without an end date from the bank, the end of the consent is not known.
	var validUntil *time.Time
	if !session.ValidUntil.IsZero() {
		validUntil = &session.ValidUntil
	}
	if err := q.ActivateBankConnection(ctx, sqlcgen.ActivateBankConnectionParams{
		BusinessID: businessID, ID: id, SessionID: sealed, KeyID: &keyID, ConsentBy: &user, ConsentExpiresAt: validUntil,
	}); err != nil {
		return "", 0, fmt.Errorf("activate the connection: %w", err)
	}
	if err := storeAccounts(ctx, q, businessID, row, session.Accounts); err != nil {
		return "", 0, err
	}
	// A running sync reads with the replaced session, so it ends and a new one takes its place.
	ended, err := endRunning(ctx, q, businessID, id, CodeRenewed)
	if err != nil {
		return "", 0, err
	}
	after, err := s.find(ctx, q, businessID, id)
	if err != nil {
		return "", 0, err
	}
	if assigned(after.Accounts) {
		if err := s.queueNow(ctx, q, businessID, id); err != nil {
			return "", 0, err
		}
	}
	return old, ended, audit.Record(ctx, q, audit.Event{
		Business: businessID, Actor: user, Action: "bank_connection.consented", Entity: "bank_connection", EntityID: id,
		Changes: map[string]any{"account_count": len(after.Accounts)},
	})
}

// short removes what the database does not store in text and shortens the rest.
func short(s string) string {
	s = strings.ReplaceAll(strings.ToValidUTF8(s, ""), "\x00", "")
	if utf8.RuneCountInString(s) > maxText {
		s = string([]rune(s)[:maxText])
	}
	return s
}

// match finds the stored account of an account of a new consent: by the identification hash, else
// by IBAN and currency. The uid of a session never identifies an account.
func match(stored []Account, taken map[uuid.UUID]bool, a enablebanking.Account, iban string) (uuid.UUID, bool) {
	if a.IdentificationHash != "" {
		for _, s := range stored {
			if !taken[s.ID] && s.IdentificationHash == a.IdentificationHash {
				return s.ID, true
			}
		}
	}
	if iban != "" {
		for _, s := range stored {
			if !taken[s.ID] && s.Iban == iban && s.Currency == a.Currency {
				return s.ID, true
			}
		}
	}
	return uuid.Nil, false
}

// storeAccounts keeps the accounts of a consent. An account that matches a stored one keeps its
// money account and how far it was read. An account the consent does not name is removed.
func storeAccounts(ctx context.Context, q *sqlcgen.Queries, businessID uuid.UUID, c Connection, accounts []enablebanking.Account) error {
	taken := map[uuid.UUID]bool{}
	kept := []uuid.UUID{}
	for _, a := range accounts {
		iban := short(strings.ToUpper(strings.Join(strings.Fields(a.IBAN), "")))
		name := short(strings.TrimSpace(a.Name))
		if name == "" {
			name = c.BankName
		}
		uid, hash := short(a.UID), short(a.IdentificationHash)
		id, found := match(c.Accounts, taken, a, iban)
		if found {
			if err := q.UpdateBankConnectionAccount(ctx, sqlcgen.UpdateBankConnectionAccountParams{
				BusinessID: businessID, ID: id, ProviderUid: uid, IdentificationHash: hash, Iban: iban, Name: name, Currency: a.Currency,
			}); err != nil {
				return fmt.Errorf("update an account: %w", err)
			}
		} else {
			var err error
			if id, err = uuid.NewV7(); err != nil {
				return fmt.Errorf("make an id: %w", err)
			}
			if err := q.InsertBankConnectionAccount(ctx, sqlcgen.InsertBankConnectionAccountParams{
				ID: id, BusinessID: businessID, BankConnectionID: c.ID, ProviderUid: uid, IdentificationHash: hash,
				Iban: iban, Name: name, Currency: a.Currency,
			}); err != nil {
				return fmt.Errorf("add an account: %w", err)
			}
		}
		taken[id] = true
		kept = append(kept, id)
	}
	if err := q.DeleteBankConnectionAccounts(ctx, sqlcgen.DeleteBankConnectionAccountsParams{
		BusinessID: businessID, BankConnectionID: c.ID, Kept: kept,
	}); err != nil {
		return fmt.Errorf("remove old accounts: %w", err)
	}
	return nil
}

// endRunning ends the running sync of a connection and returns how many it ended.
func endRunning(ctx context.Context, q *sqlcgen.Queries, businessID, id uuid.UUID, code string) (int64, error) {
	n, err := q.EndRunningBankSync(ctx, sqlcgen.EndRunningBankSyncParams{BusinessID: businessID, BankConnectionID: id, ErrorCode: &code})
	if err != nil {
		return 0, fmt.Errorf("end the running sync: %w", err)
	}
	return n, nil
}

// count counts the syncs that a renewal or a removal ended, after its transaction. The worker
// finds no running sync then and counts nothing.
func (s *Service) count(ctx context.Context, ended int64, code string) {
	if s.Counter == nil {
		return
	}
	for range ended {
		s.Counter.BankSync(ctx, code)
	}
}

func insertRun(ctx context.Context, q *sqlcgen.Queries, businessID, id uuid.UUID, scheduled bool) error {
	run, err := uuid.NewV7()
	if err != nil {
		return fmt.Errorf("make an id: %w", err)
	}
	// One that already waits or runs stays the only one.
	if _, err := q.InsertBankSyncRun(ctx, sqlcgen.InsertBankSyncRunParams{ID: run, BusinessID: businessID, BankConnectionID: id, Scheduled: scheduled}); err != nil {
		return fmt.Errorf("queue the sync: %w", err)
	}
	return nil
}

// queueNow queues the sync after a consent or an assignment. Only the limit of a day stops it, not
// the wait after a rate limit: some banks give old history only right after the consent.
func (s *Service) queueNow(ctx context.Context, q *sqlcgen.Queries, businessID, id uuid.UUID) error {
	recent, err := recentRuns(ctx, q, businessID, id)
	if err != nil {
		return err
	}
	if s.pending(limitFrees(recent)) != nil {
		return nil
	}
	return insertRun(ctx, q, businessID, id, false)
}

// Resume queues a sync for the accounts that were assigned while a sync ran, which did not read
// them. It runs under the lock of the business.
func (s *Service) Resume(ctx context.Context, q *sqlcgen.Queries, businessID, id uuid.UUID, read map[uuid.UUID]bool) error {
	found, err := s.list(ctx, q, businessID, &id)
	if err != nil || len(found) == 0 || !readable(found[0].ListBankConnectionsRow) {
		return err
	}
	for _, a := range found[0].Accounts {
		if a.MoneyAccountID != nil && !a.MoneyAccountArchived && a.SyncedUntil == nil && !read[a.ID] {
			return s.queueNow(ctx, q, businessID, id)
		}
	}
	return nil
}

func mismatch() error {
	return problem.New(http.StatusConflict, problem.BankAccountMismatch, "The money account belongs to another account of the bank")
}

// Assign sets the money account of accounts of a connection. An account that gets a money account
// is read from the start, and a sync is queued for it.
func (s *Service) Assign(ctx context.Context, businessID, user, id uuid.UUID, in []Assignment) (Connection, error) {
	var out Connection
	if err := s.allowed(ctx, businessID, user, business.Owner); err != nil {
		return out, err
	}
	err := s.write(ctx, businessID, user, business.Owner, func(q *sqlcgen.Queries) error {
		c, err := s.find(ctx, q, businessID, id)
		if err != nil {
			return err
		}
		all, err := q.ListBankConnectionAccounts(ctx, sqlcgen.ListBankConnectionAccountsParams{BusinessID: businessID})
		if err != nil {
			return fmt.Errorf("list the accounts: %w", err)
		}
		changed, added, err := changes(c.Accounts, in)
		if err != nil {
			return err
		}
		if len(changed) == 0 {
			out = c
			return nil
		}
		// Every changed account lets go first, so that two can swap their money accounts.
		for _, a := range changed {
			if err := q.AssignBankConnectionAccount(ctx, sqlcgen.AssignBankConnectionAccountParams{BusinessID: businessID, ID: a.account.ID}); err != nil {
				return fmt.Errorf("unassign an account: %w", err)
			}
		}
		for _, a := range changed {
			if a.to == nil {
				continue
			}
			if err := assignable(ctx, q, businessID, a.account, *a.to, all); err != nil {
				return err
			}
			err := q.AssignBankConnectionAccount(ctx, sqlcgen.AssignBankConnectionAccountParams{BusinessID: businessID, ID: a.account.ID, MoneyAccountID: a.to})
			if isUniqueViolation(err) {
				return mismatch()
			}
			if err != nil {
				return fmt.Errorf("assign an account: %w", err)
			}
		}
		if out, err = s.find(ctx, q, businessID, id); err != nil {
			return err
		}
		if added && readable(out.ListBankConnectionsRow) {
			if err := s.queueNow(ctx, q, businessID, id); err != nil {
				return err
			}
			if out, err = s.find(ctx, q, businessID, id); err != nil {
				return err
			}
		}
		money := []any{}
		for _, a := range changed {
			money = append(money, map[string]any{"account_id": a.account.ID, "money_account_id": a.to})
		}
		return audit.Record(ctx, q, audit.Event{
			Business: businessID, Actor: user, Action: "bank_connection.assigned", Entity: "bank_connection", EntityID: id,
			Changes: map[string]any{"accounts": money},
		})
	})
	return out, err
}

type change struct {
	account Account
	to      *uuid.UUID
}

// changes returns what the input changes, and whether an account gets a money account it did not
// have.
func changes(accounts []Account, in []Assignment) ([]change, bool, error) {
	byID := map[uuid.UUID]Account{}
	for _, a := range accounts {
		byID[a.ID] = a
	}
	var out []change
	added := false
	seen := map[uuid.UUID]bool{}
	for _, v := range in {
		a, ok := byID[v.AccountID]
		if !ok || seen[v.AccountID] {
			return nil, false, problem.Invalid("accounts", "each account of the connection once")
		}
		seen[v.AccountID] = true
		if (a.MoneyAccountID == nil) == (v.MoneyAccountID == nil) && (v.MoneyAccountID == nil || *a.MoneyAccountID == *v.MoneyAccountID) {
			continue
		}
		out = append(out, change{account: a, to: v.MoneyAccountID})
		added = added || v.MoneyAccountID != nil
	}
	return out, added, nil
}

// assignable refuses a money account that cannot take the transactions of an account of a bank.
func assignable(ctx context.Context, q *sqlcgen.Queries, businessID uuid.UUID, a Account, moneyAccount uuid.UUID, all []Account) error {
	m, err := q.GetMoneyAccount(ctx, sqlcgen.GetMoneyAccountParams{BusinessID: businessID, ID: moneyAccount})
	switch {
	case db.IsNoRows(err):
		return problem.NotFoundError()
	case err != nil:
		return fmt.Errorf("read the money account: %w", err)
	case m.ArchivedAt != nil:
		return problem.New(http.StatusConflict, problem.Archived, "The money account is archived")
	case m.Type == "cash":
		return problem.Invalid("money_account_id", "a cash account is no account of a bank")
	case a.Currency != "EUR":
		return problem.Invalid("money_account_id", "only an account in euros is read")
	}
	if a.Iban != "" {
		other, err := q.HasOtherBankAccount(ctx, sqlcgen.HasOtherBankAccountParams{
			BusinessID: businessID, MoneyAccountID: moneyAccount, AccountIdentifier: a.Iban,
		})
		if err != nil {
			return fmt.Errorf("compare the account of the bank: %w", err)
		}
		if other {
			return mismatch()
		}
	}
	// The same bank account is not read twice through two connections.
	for _, o := range all {
		if o.BankConnectionID != a.BankConnectionID && o.MoneyAccountID != nil && same(a, o) {
			return mismatch()
		}
	}
	return nil
}

func same(a, b Account) bool {
	return (a.IdentificationHash != "" && a.IdentificationHash == b.IdentificationHash) ||
		(a.Iban != "" && a.Iban == b.Iban && a.Currency == b.Currency)
}

func (s *Service) openSession(id uuid.UUID, sealed []byte, keyID *string) secret.String {
	if len(sealed) == 0 || keyID == nil {
		return ""
	}
	session, err := s.Secrets.Open(sealed, *keyID, sessionContext(id))
	if err != nil {
		return ""
	}
	return session
}

// end treats an expired or revoked session as already ended.
func (s *Service) end(ctx context.Context, client *enablebanking.Client, session secret.String) error {
	err := client.EndSession(context.WithoutCancel(ctx), session)
	if errors.Is(err, enablebanking.ErrConsentExpired) || errors.Is(err, enablebanking.ErrConsentRevoked) {
		return nil
	}
	if err != nil {
		return fmt.Errorf("end the consent: %w", err)
	}
	return nil
}

// EndConsents also finds the consent of a former member. For a business that
// goes with the account, every session must be ended before its keys go.
func (s *Service) EndConsents(ctx context.Context, businessID, user uuid.UUID, whole bool, accepted time.Time) error {
	var rows []sqlcgen.ListBankConnectionsRow
	err := db.InBusinessTx(ctx, s.Pool, businessID, func(q *sqlcgen.Queries) (err error) {
		rows, err = q.ListBankConnections(ctx, sqlcgen.ListBankConnectionsParams{BusinessID: businessID})
		return err
	})
	if err != nil {
		return fmt.Errorf("list the bank connections: %w", err)
	}
	var failures []error
	for _, row := range rows {
		if err := s.endConsent(ctx, businessID, user, whole, accepted, row); err != nil {
			failures = append(failures, err)
		}
	}
	return errors.Join(failures...)
}

func (s *Service) endConsent(ctx context.Context, businessID, user uuid.UUID, whole bool, accepted time.Time, row sqlcgen.ListBankConnectionsRow) error {
	revoke := len(row.SessionID) != 0 && (whole || row.ConsentBy != nil && *row.ConsentBy == user)
	if revoke {
		if err := s.revokeRemote(ctx, businessID, row); err != nil {
			if s.now().Before(accepted.Add(24 * time.Hour)) {
				return err
			}
			s.logger().WarnContext(ctx, "bank consent could not be ended after 24 hours", "connection_id", row.ID)
		}
	}
	var ended int64
	err := s.locked(ctx, businessID, func(q *sqlcgen.Queries) error {
		if err := q.ClearBankAuthorization(ctx, sqlcgen.ClearBankAuthorizationParams{BusinessID: businessID, ID: row.ID, AuthStateUserID: &user}); err != nil {
			return fmt.Errorf("clear the authorization: %w", err)
		}
		if !revoke {
			return nil
		}
		n, err := q.RevokeBankConsent(ctx, sqlcgen.RevokeBankConsentParams{BusinessID: businessID, ID: row.ID, ConsentBy: row.ConsentBy, SessionID: row.SessionID})
		if err != nil {
			return fmt.Errorf("revoke the consent: %w", err)
		}
		if n == 0 {
			return nil
		}
		code := CodeRevoked
		if err := q.EndQueuedBankSync(ctx, sqlcgen.EndQueuedBankSyncParams{BusinessID: businessID, BankConnectionID: row.ID, ErrorCode: &code}); err != nil {
			return fmt.Errorf("end the queued sync: %w", err)
		}
		ended, err = endRunning(ctx, q, businessID, row.ID, code)
		if err != nil {
			return err
		}
		return audit.Record(ctx, q, audit.Event{Business: businessID, Actor: user, Action: "bank_connection.consent_ended", Entity: "bank_connection", EntityID: row.ID, Changes: map[string]any{}})
	})
	if db.IsNoRows(err) {
		return nil
	}
	if err == nil {
		s.count(ctx, ended, CodeRevoked)
	}
	return err
}

func (s *Service) revokeRemote(ctx context.Context, businessID uuid.UUID, row sqlcgen.ListBankConnectionsRow) error {
	var session secret.String
	if s.Enabled() {
		session = s.openSession(row.ID, row.SessionID, row.KeyID)
	}
	if session != "" {
		client, _, err := s.Client(ctx, businessID)
		if err == nil {
			return s.end(ctx, client, session)
		}
		var refused *problem.Error
		if !errors.As(err, &refused) || refused.Code != problem.BankApplicationMissing && refused.Code != problem.BankApplicationUnreadable {
			return err
		}
	}
	s.logger().WarnContext(ctx, "bank consent cannot be opened", "connection_id", row.ID)
	return nil
}

// Remove ends the consent and removes the connection with its session and accounts. Imports and
// transactions stay. It also works when the stored session cannot be opened.
func (s *Service) Remove(ctx context.Context, businessID, user, id uuid.UUID) error {
	if err := s.allowed(ctx, businessID, user, business.Owner); err != nil {
		return err
	}
	var row Connection
	if err := s.tx(ctx, businessID, user, business.Owner, func(q *sqlcgen.Queries) (err error) {
		row, err = s.find(ctx, q, businessID, id)
		return err
	}); err != nil {
		return err
	}
	if session := s.openSession(id, row.SessionID, row.KeyID); session != "" {
		client, _, err := s.Client(ctx, businessID)
		if err != nil {
			s.logger().WarnContext(ctx, "ending a consent failed", "error", err)
		} else {
			if err := s.end(ctx, client, session); err != nil {
				s.logger().WarnContext(ctx, "ending a consent failed", "error", err)
			}
		}
	}
	var ended int64
	err := s.write(ctx, businessID, user, business.Owner, func(q *sqlcgen.Queries) (err error) {
		if _, err := s.find(ctx, q, businessID, id); err != nil {
			return err
		}
		if ended, err = endRunning(ctx, q, businessID, id, CodeUnavailable); err != nil {
			return err
		}
		if err := q.DeleteBankConnectionAccounts(ctx, sqlcgen.DeleteBankConnectionAccountsParams{
			BusinessID: businessID, BankConnectionID: id, Kept: []uuid.UUID{},
		}); err != nil {
			return fmt.Errorf("remove the accounts: %w", err)
		}
		if err := q.RemoveBankConnection(ctx, sqlcgen.RemoveBankConnectionParams{BusinessID: businessID, ID: id}); err != nil {
			return fmt.Errorf("remove the connection: %w", err)
		}
		return audit.Record(ctx, q, audit.Event{
			Business: businessID, Actor: user, Action: "bank_connection.removed", Entity: "bank_connection", EntityID: id,
			Changes: map[string]any{},
		})
	})
	if err != nil {
		return err
	}
	s.count(ctx, ended, CodeUnavailable)
	return nil
}

func inactive() error {
	return problem.New(http.StatusConflict, problem.BankConnectionNotActive, "The consent of the connection has to be given first")
}

// Sync queues a sync of a connection. One that already waits or runs stays the only one.
func (s *Service) Sync(ctx context.Context, businessID, user, id uuid.UUID) (Connection, error) {
	var out Connection
	if err := s.allowed(ctx, businessID, user, business.Member); err != nil {
		return out, err
	}
	err := s.write(ctx, businessID, user, business.Member, func(q *sqlcgen.Queries) error {
		c, err := s.find(ctx, q, businessID, id)
		if err != nil {
			return err
		}
		if !readable(c.ListBankConnectionsRow) {
			return inactive()
		}
		recent, err := recentRuns(ctx, q, businessID, id)
		if err != nil {
			return err
		}
		if !waiting(recent) {
			if next := s.pending(manualAt(recent)); next != nil {
				e := problem.New(http.StatusTooManyRequests, problem.BankSyncLimit, "The bank was read too often")
				e.RetryAfter = next.Sub(s.now())
				return e
			}
			if err := insertRun(ctx, q, businessID, id, false); err != nil {
				return err
			}
		}
		out, err = s.find(ctx, q, businessID, id)
		return err
	})
	return out, err
}

// QueueDue queues a sync for every connection whose next scheduled one is due. A connection that
// fails does not stop the others.
func (s *Service) QueueDue(ctx context.Context) error {
	var idle []sqlcgen.ListIdleBankConnectionsRow
	err := db.InTx(ctx, s.Pool, func(q *sqlcgen.Queries) (err error) {
		idle, err = q.ListIdleBankConnections(ctx, int32(rateLimitWait/time.Second))
		return err
	})
	if err != nil {
		return fmt.Errorf("list the idle connections: %w", err)
	}
	var failed []error
	for _, c := range idle {
		if err := s.queueIfDue(ctx, c.BusinessID, c.ID); err != nil {
			failed = append(failed, fmt.Errorf("schedule connection %s: %w", c.ID, err))
		}
	}
	return errors.Join(failed...)
}

func (s *Service) queueIfDue(ctx context.Context, businessID, id uuid.UUID) error {
	// The lock keeps two processes from queueing one after the other.
	return s.locked(ctx, businessID, func(q *sqlcgen.Queries) error {
		found, err := s.list(ctx, q, businessID, &id)
		if err != nil || len(found) == 0 {
			return err
		}
		due := found[0].NextScheduled
		if due == nil || due.After(s.now()) {
			return nil
		}
		return insertRun(ctx, q, businessID, id, true)
	})
}

func isUniqueViolation(err error) bool {
	var pg *pgconn.PgError
	return errors.As(err, &pg) && pg.Code == "23505"
}
