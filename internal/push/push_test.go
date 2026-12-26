// SPDX-License-Identifier: Elastic-2.0

package push_test

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/google/go-cmp/cmp"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/ostendorf-cloud/solobill/internal/db"
	"github.com/ostendorf-cloud/solobill/internal/db/dbtest"
	"github.com/ostendorf-cloud/solobill/internal/db/sqlcgen"
	"github.com/ostendorf-cloud/solobill/internal/problem"
	"github.com/ostendorf-cloud/solobill/internal/push"
	"github.com/ostendorf-cloud/solobill/internal/push/pushtest"
	"github.com/ostendorf-cloud/solobill/internal/secret"
)

func TestMain(m *testing.M) { os.Exit(dbtest.Run(m)) }

const bankName = "Secretive Savings Bank"

// now is the clock of the tests.
var now = time.Date(2026, 3, 10, 12, 0, 0, 0, time.UTC)

type setup struct {
	owner, app      *pgxpool.Pool
	service         *push.Service
	server          *pushtest.Server
	log             *bytes.Buffer
	public, private string
}

// business is one business with its owner and one connection.
type business struct{ id, owner, connection uuid.UUID }

func (s *setup) exec(t *testing.T, sql string, args ...any) {
	t.Helper()
	if _, err := s.owner.Exec(t.Context(), sql, args...); err != nil {
		t.Fatalf("%s: %v", sql, err)
	}
}

func (s *setup) count(t *testing.T, sql string) (n int) {
	t.Helper()
	if err := s.owner.QueryRow(t.Context(), sql).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}

// options are those of a service whose client trusts the fake push service.
func (s *setup) options() push.Options {
	return push.Options{
		Pool: s.app, PublicKey: s.public, PrivateKey: secret.String(s.private), Subject: "mailto:operator@example.com",
		Logger: slog.New(slog.NewJSONHandler(s.log, nil)), Client: s.server.Client(), Now: func() time.Time { return now },
	}
}

func newSetup(t *testing.T) *setup {
	t.Helper()
	database := dbtest.NewMigrated(t)
	connect := func(u string) *pgxpool.Pool {
		pool, err := pgxpool.New(t.Context(), u)
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(pool.Close)
		return pool
	}
	s := &setup{owner: connect(database.Owner), app: connect(database.App), server: pushtest.New(t), log: &bytes.Buffer{}}
	s.public, s.private = pushtest.Keys(t)
	s.service = push.New(s.options())
	return s
}

func (s *setup) user(t *testing.T) uuid.UUID {
	t.Helper()
	id := uuid.New()
	s.exec(t, `INSERT INTO users (id, email, name) VALUES ($1, $2, 'Ada')`, id, id.String()+"@example.com")
	return id
}

func (s *setup) join(t *testing.T, businessID, user uuid.UUID, role string) {
	t.Helper()
	s.exec(t, `INSERT INTO memberships (id, business_id, user_id, role) VALUES ($1, $2, $3, $4)`, uuid.New(), businessID, user, role)
}

// business adds a business whose owner gave the consent of an active connection that is in order:
// its consent ends in 90 days and it was read an hour ago.
func (s *setup) business(t *testing.T) business {
	t.Helper()
	b := business{id: uuid.New(), owner: s.user(t), connection: uuid.New()}
	s.exec(t, `INSERT INTO businesses VALUES ($1, 'Firm', '', '', '', '', 'DE', '', '', '', '', '', '', '', '', '', '', 'de-DE', 'RE-{year}{seq:4}')`, b.id)
	s.join(t, b.id, b.owner, "owner")
	s.connection(t, b, b.connection)
	return b
}

func (s *setup) connection(t *testing.T, b business, id uuid.UUID) {
	t.Helper()
	s.exec(t, `INSERT INTO bank_connections (id, business_id, bank_name, bank_country, psu_type, state, session_id, key_id,
		consent_by, consent_expires_at, last_synced_at, created_at)
		VALUES ($1, $2, $3, 'DE', 'business', 'active', 'sealed', 'k', $4, $5, $6, $7)`,
		id, b.id, bankName, b.owner, now.Add(90*24*time.Hour), now.Add(-time.Hour), now.Add(-30*24*time.Hour))
}

// endingSoon moves the end of every consent into the warning.
func (s *setup) endingSoon(t *testing.T) {
	t.Helper()
	s.exec(t, `UPDATE bank_connections SET consent_expires_at = $1`, now.Add(10*24*time.Hour))
}

// run adds a sync of the connection that many hours ago.
func (s *setup) run(t *testing.T, b business, hoursAgo int, state, code string) {
	t.Helper()
	s.exec(t, `INSERT INTO bank_sync_runs (id, business_id, bank_connection_id, state, error_code, created_at)
		VALUES ($1, $2, $3, $4, NULLIF($5, ''), $6)`, uuid.New(), b.id, b.connection, state, code, now.Add(-time.Duration(hoursAgo)*time.Hour))
}

func (s *setup) device(t *testing.T, user uuid.UUID, path string) uuid.UUID {
	t.Helper()
	id, err := s.service.Subscribe(t.Context(), user, push.Subscription{
		Endpoint: s.server.URL + path, P256dh: s.server.P256dh(), Auth: s.server.Auth(), Locale: "de-DE",
	})
	if err != nil {
		t.Fatal(err)
	}
	return id
}

func (s *setup) once(t *testing.T) {
	t.Helper()
	if err := s.service.Once(t.Context()); err != nil {
		t.Fatal(err)
	}
}

func (s *setup) sent(t *testing.T, want ...string) {
	t.Helper()
	slices.Sort(want)
	got := s.server.Kinds()
	if !slices.Equal(got, want) {
		t.Fatalf("received %v, want %v, log: %s", got, want, s.log)
	}
}

// clean fails when the log holds what it must not.
func (s *setup) clean(t *testing.T) {
	t.Helper()
	for _, secretText := range []string{bankName, s.server.URL, s.private, s.server.Auth(), s.server.P256dh(), "@example.com"} {
		if strings.Contains(s.log.String(), secretText) {
			t.Errorf("the log holds %q: %s", secretText, s.log)
		}
	}
}

func (s *setup) tx(t *testing.T, b business, fn func(ctx context.Context, q *sqlcgen.Queries) error) {
	t.Helper()
	err := db.InBusinessTx(t.Context(), s.app, b.id, func(q *sqlcgen.Queries) error { return fn(t.Context(), q) })
	if err != nil {
		t.Fatal(err)
	}
}

// renew stores a new consent that ends at expires.
func (s *setup) renew(t *testing.T, b business, expires time.Time) {
	t.Helper()
	key := "k"
	s.tx(t, b, func(ctx context.Context, q *sqlcgen.Queries) error {
		return q.ActivateBankConnection(ctx, sqlcgen.ActivateBankConnectionParams{
			BusinessID: b.id, ID: b.connection, SessionID: []byte("new"), KeyID: &key, ConsentBy: &b.owner, ConsentExpiresAt: &expires,
		})
	})
}

func (s *setup) synced(t *testing.T, b business, at time.Time) {
	t.Helper()
	s.tx(t, b, func(ctx context.Context, q *sqlcgen.Queries) error {
		return q.SetBankConnectionSynced(ctx, sqlcgen.SetBankConnectionSyncedParams{BusinessID: b.id, ID: b.connection, LastSyncedAt: &at})
	})
}

func TestAnEndingConsentIsAnnouncedOncePerConsent(t *testing.T) {
	t.Parallel()
	s := newSetup(t)
	b := s.business(t)
	s.device(t, b.owner, "/phone")
	s.once(t)
	s.sent(t)
	s.endingSoon(t)
	s.once(t)
	s.once(t)
	s.sent(t, push.KindConsentEnding)

	got := s.server.Received()[0]
	want := `{"business_id":"` + b.id.String() + `","kind":"consent_ending","locale":"de-DE"}`
	if got.Payload != want {
		t.Errorf("payload %s, want %s", got.Payload, want)
	}
	// The library adds mailto: by itself, so it must not be there twice.
	if got.Sender != "mailto:operator@example.com" {
		t.Errorf("sender %q", got.Sender)
	}
	// A new consent that ends soon too is announced again.
	s.renew(t, b, now.Add(13*24*time.Hour))
	s.once(t)
	s.sent(t, push.KindConsentEnding, push.KindConsentEnding)
	s.clean(t)
}

func TestAnEndedConsentIsAnnounced(t *testing.T) {
	t.Parallel()
	for name, tc := range map[string]struct {
		change string
		args   []any
		want   []string
	}{
		"expired": {"UPDATE bank_connections SET state = 'expired'", nil, []string{push.KindConsentEnded}},
		"revoked": {"UPDATE bank_connections SET state = 'revoked'", nil, []string{push.KindConsentEnded}},
		"the date has passed": {
			"UPDATE bank_connections SET consent_expires_at = $1", []any{now}, []string{push.KindConsentEnded},
		},
		"the person of the consent has left": {
			"UPDATE bank_connections SET consent_by = $1", []any{uuid.Nil}, []string{push.KindConsentEnded},
		},
		"removed": {"UPDATE bank_connections SET state = 'revoked', deleted_at = now()", nil, nil},
		"pending": {"UPDATE bank_connections SET state = 'pending'", nil, nil},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			s := newSetup(t)
			b := s.business(t)
			s.device(t, b.owner, "/phone")
			if len(tc.args) == 1 && tc.args[0] == uuid.Nil {
				// Somebody who is no member of the business.
				tc.args[0] = s.user(t)
			}
			s.exec(t, tc.change, tc.args...)
			s.once(t)
			s.once(t)
			s.sent(t, tc.want...)
		})
	}
}

func TestAnEndedConsentIsAnnouncedAgain(t *testing.T) {
	t.Parallel()
	for name, clearMark := range map[string]func(*setup, *testing.T, business){
		"after a new consent":     func(s *setup, t *testing.T, b business) { s.renew(t, b, now.Add(90*24*time.Hour)) },
		"after a successful sync": func(s *setup, t *testing.T, b business) { s.synced(t, b, now) },
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			s := newSetup(t)
			b := s.business(t)
			s.device(t, b.owner, "/phone")
			s.exec(t, "UPDATE bank_connections SET state = 'expired'")
			s.once(t)
			clearMark(s, t, b)
			s.exec(t, "UPDATE bank_connections SET state = 'expired'")
			s.once(t)
			s.sent(t, push.KindConsentEnded, push.KindConsentEnded)
		})
	}
}

// failing is a connection without a success for 25 hours and three failed syncs.
func (s *setup) failing(t *testing.T, b business) {
	t.Helper()
	s.exec(t, "UPDATE bank_connections SET last_synced_at = $1", now.Add(-25*time.Hour))
	for _, hoursAgo := range []int{3, 2, 1} {
		s.run(t, b, hoursAgo, "failed", "bank_unavailable")
	}
}

func TestSyncsThatKeepFailingAreAnnouncedUntilASuccess(t *testing.T) {
	t.Parallel()
	s := newSetup(t)
	b := s.business(t)
	s.device(t, b.owner, "/phone")
	s.failing(t, b)
	s.once(t)
	s.once(t)
	s.sent(t, push.KindSyncFailing)
	s.synced(t, b, now.Add(-25*time.Hour))
	s.once(t)
	s.sent(t, push.KindSyncFailing, push.KindSyncFailing)
	s.clean(t)
}

func TestSyncsThatAreNotReported(t *testing.T) {
	t.Parallel()
	for name, prepare := range map[string]func(*setup, *testing.T, business){
		"two failures": func(s *setup, t *testing.T, b business) {
			s.run(t, b, 2, "failed", "internal")
			s.run(t, b, 1, "failed", "internal")
		},
		"a success among the last three": func(s *setup, t *testing.T, b business) {
			s.run(t, b, 3, "failed", "internal")
			s.run(t, b, 2, "succeeded", "")
			s.run(t, b, 1, "failed", "internal")
		},
		"a success in the last 24 hours": func(s *setup, t *testing.T, b business) {
			s.failing(t, b)
			s.exec(t, "UPDATE bank_connections SET last_synced_at = $1", now.Add(-23*time.Hour))
		},
		"a connection younger than 24 hours": func(s *setup, t *testing.T, b business) {
			s.failing(t, b)
			s.exec(t, "UPDATE bank_connections SET last_synced_at = NULL, created_at = $1", now.Add(-23*time.Hour))
		},
		"a sync that waits": func(s *setup, t *testing.T, b business) {
			s.failing(t, b)
			s.run(t, b, 0, "queued", "")
		},
		"a sync that runs": func(s *setup, t *testing.T, b business) {
			s.failing(t, b)
			s.run(t, b, 0, "running", "")
		},
		"a run that a renewal ended is needed to reach three": func(s *setup, t *testing.T, b business) {
			s.run(t, b, 4, "succeeded", "")
			s.run(t, b, 3, "failed", "consent_renewed")
			s.run(t, b, 2, "failed", "internal")
			s.run(t, b, 1, "failed", "internal")
		},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			s := newSetup(t)
			b := s.business(t)
			s.device(t, b.owner, "/phone")
			s.exec(t, "UPDATE bank_connections SET last_synced_at = $1", now.Add(-25*time.Hour))
			prepare(s, t, b)
			s.once(t)
			s.sent(t)
		})
	}
}

func TestEveryCurrentOwnerAndNobodyElseGetsIt(t *testing.T) {
	t.Parallel()
	s := newSetup(t)
	b, other := s.business(t), s.business(t)
	second, member, reader, removed := s.user(t), s.user(t), s.user(t), s.user(t)
	s.join(t, b.id, second, "owner")
	s.join(t, b.id, member, "member")
	s.join(t, b.id, reader, "read_only")
	s.join(t, b.id, removed, "owner")
	s.exec(t, "UPDATE memberships SET removed_at = now() WHERE user_id = $1", removed)
	for user, path := range map[uuid.UUID]string{
		b.owner: "/first", second: "/second", member: "/member", reader: "/reader", removed: "/removed", other.owner: "/other",
	} {
		s.device(t, user, path)
	}
	s.exec(t, "UPDATE bank_connections SET state = 'expired' WHERE id = $1", b.connection)
	s.once(t)
	var paths []string
	for _, m := range s.server.Received() {
		paths = append(paths, m.Path)
	}
	slices.Sort(paths)
	if diff := cmp.Diff([]string{"/first", "/second"}, paths); diff != "" {
		t.Errorf("devices (-want +got):\n%s", diff)
	}
}

func TestOneMessagePerKindAndBusiness(t *testing.T) {
	t.Parallel()
	s := newSetup(t)
	a, b := s.business(t), s.business(t)
	s.connection(t, a, uuid.New())
	s.device(t, a.owner, "/a")
	s.device(t, b.owner, "/b")
	s.endingSoon(t)
	s.once(t)
	var got []string
	for _, m := range s.server.Received() {
		got = append(got, m.Path+" "+m.BusinessID)
	}
	slices.Sort(got)
	if diff := cmp.Diff([]string{"/a " + a.id.String(), "/b " + b.id.String()}, got); diff != "" {
		t.Errorf("messages (-want +got):\n%s", diff)
	}
	// Both connections of the first business are marked.
	if n := s.count(t, "SELECT count(*) FROM bank_connections WHERE consent_ending_notified_at IS NOT NULL"); n != 3 {
		t.Errorf("%d marks, want 3", n)
	}
}

func TestMoreBusinessesThanOnePage(t *testing.T) {
	t.Parallel()
	s := newSetup(t)
	first := s.business(t)
	s.device(t, first.owner, "/phone")
	for range 100 {
		b := s.business(t)
		s.join(t, b.id, first.owner, "owner")
	}
	s.endingSoon(t)
	s.once(t)
	if n := len(s.server.Received()); n != 101 {
		t.Errorf("%d messages, want 101", n)
	}
}

func TestADeviceThatIsGoneIsRemoved(t *testing.T) {
	t.Parallel()
	for _, status := range []int{http.StatusNotFound, http.StatusGone} {
		t.Run(fmt.Sprint(status), func(t *testing.T) {
			t.Parallel()
			s := newSetup(t)
			b := s.business(t)
			s.device(t, b.owner, "/phone")
			s.endingSoon(t)
			s.server.Answer("/phone", status)
			s.once(t)
			if n := s.count(t, "SELECT count(*) FROM push_subscriptions"); n != 0 {
				t.Errorf("%d devices stay", n)
			}
			// Nobody got the message, so it is due again for the next device.
			if n := s.count(t, "SELECT count(*) FROM bank_connections WHERE consent_ending_notified_at IS NOT NULL"); n != 0 {
				t.Error("the mark stays")
			}
		})
	}
}

func TestAMessageThatNoDeviceAcceptsIsDueAgain(t *testing.T) {
	t.Parallel()
	for name, prepare := range map[string]func(*setup, *testing.T, business){
		push.KindConsentEnding: func(s *setup, t *testing.T, _ business) { s.endingSoon(t) },
		push.KindConsentEnded: func(s *setup, t *testing.T, _ business) {
			s.exec(t, "UPDATE bank_connections SET state = 'expired'")
		},
		push.KindSyncFailing: func(s *setup, t *testing.T, b business) { s.failing(t, b) },
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			s := newSetup(t)
			b := s.business(t)
			s.device(t, b.owner, "/phone")
			s.device(t, b.owner, "/laptop")
			prepare(s, t, b)
			s.server.Answer("/phone", http.StatusServiceUnavailable)
			s.server.Answer("/laptop", http.StatusServiceUnavailable)
			s.once(t)
			s.sent(t)
			s.server.Answer("/phone", 0)
			s.server.Answer("/laptop", 0)
			s.once(t)
			s.sent(t, name, name)
			s.clean(t)
		})
	}
}

func TestOneDeviceIsEnough(t *testing.T) {
	t.Parallel()
	s := newSetup(t)
	b := s.business(t)
	s.device(t, b.owner, "/phone")
	s.device(t, b.owner, "/laptop")
	s.endingSoon(t)
	s.server.Answer("/phone", http.StatusServiceUnavailable)
	s.once(t)
	s.server.Answer("/phone", 0)
	s.once(t)
	if got := s.server.Received(); len(got) != 1 || got[0].Path != "/laptop" {
		t.Fatalf("received %+v", got)
	}
}

func TestTwoRoundsAtOnceSendOneMessage(t *testing.T) {
	t.Parallel()
	s := newSetup(t)
	b := s.business(t)
	s.device(t, b.owner, "/phone")
	s.endingSoon(t)
	var rounds sync.WaitGroup
	for range 2 {
		rounds.Go(func() {
			if err := s.service.Once(t.Context()); err != nil {
				t.Error(err)
			}
		})
	}
	rounds.Wait()
	s.sent(t, push.KindConsentEnding)
}

func TestNoPrivateAddressIsReached(t *testing.T) {
	t.Parallel()
	s := newSetup(t)
	b := s.business(t)
	s.device(t, b.owner, "/phone")
	s.endingSoon(t)
	options := s.options()
	options.Client = nil
	if err := push.New(options).Once(t.Context()); err != nil {
		t.Fatal(err)
	}
	if n := s.server.Requests(); n != 0 {
		t.Errorf("%d requests to a loopback address", n)
	}
	s.clean(t)
}

func TestSubscribe(t *testing.T) {
	t.Parallel()
	s := newSetup(t)
	user, stranger := s.user(t), s.user(t)
	first := s.device(t, user, "/0")
	if again := s.device(t, user, "/0"); again != first {
		t.Errorf("the same address gives %s and %s", first, again)
	}
	for i := 1; i <= 20; i++ {
		s.device(t, user, fmt.Sprintf("/%d", i))
	}
	if n := s.count(t, "SELECT count(*) FROM push_subscriptions"); n != 20 {
		t.Errorf("%d devices, want 20", n)
	}
	if n := s.count(t, "SELECT count(*) FROM push_subscriptions WHERE endpoint LIKE '%/0'"); n != 0 {
		t.Error("the oldest device stays")
	}

	last := s.device(t, user, "/20")
	var refused *problem.Error
	if err := s.service.Unsubscribe(t.Context(), stranger, last); !errors.As(err, &refused) || refused.Status != http.StatusNotFound {
		t.Errorf("a device of another person: %v", err)
	}
	options := s.options()
	options.PublicKey, options.PrivateKey = "", ""
	off := push.New(options)
	_, err := off.Subscribe(t.Context(), user, push.Subscription{})
	if !errors.As(err, &refused) || refused.Code != problem.PushOff {
		t.Errorf("subscribe while off: %v", err)
	}
	if off.PublicKey() != "" || off.Once(t.Context()) != nil {
		t.Error("push is not off")
	}
	// Deleting works while push is off.
	if err := off.Unsubscribe(t.Context(), user, last); err != nil {
		t.Error(err)
	}
}

func TestSubscribeRefusesWhatIsNoDevice(t *testing.T) {
	t.Parallel()
	server := pushtest.New(t)
	public, private := pushtest.Keys(t)
	service := push.New(push.Options{PublicKey: public, PrivateKey: secret.String(private)})
	good := push.Subscription{Endpoint: "https://push.example.com/1", P256dh: server.P256dh(), Auth: server.Auth(), Locale: "en-US"}
	for name, change := range map[string]func(*push.Subscription){
		"http":           func(s *push.Subscription) { s.Endpoint = "http://push.example.com/1" },
		"other case":     func(s *push.Subscription) { s.Endpoint = "HTTPS://push.example.com/1" },
		"a user":         func(s *push.Subscription) { s.Endpoint = "https://a@push.example.com/1" },
		"no host":        func(s *push.Subscription) { s.Endpoint = "https:///1" },
		"too long":       func(s *push.Subscription) { s.Endpoint += strings.Repeat("a", 2000) },
		"no point":       func(s *push.Subscription) { s.P256dh = strings.Repeat("A", 87) },
		"a short secret": func(s *push.Subscription) { s.Auth = "AAAA" },
		"a language":     func(s *push.Subscription) { s.Locale = "fr-FR" },
	} {
		bad := good
		change(&bad)
		var refused *problem.Error
		if _, err := service.Subscribe(t.Context(), uuid.New(), bad); !errors.As(err, &refused) || refused.Status != http.StatusBadRequest {
			t.Errorf("%s: %v", name, err)
		}
	}
}
