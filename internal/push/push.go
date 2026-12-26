// SPDX-License-Identifier: Elastic-2.0

// Package push keeps the devices on which a person switched notifications on and sends the owners of
// a business a web push: when a bank consent ends soon, when it has ended, and when the syncs of a
// connection keep failing. Push is off without a VAPID key pair.
//
// No log line and no error of this package holds the address of a device or a key: the address is
// enough to send to it, so a line names the id of the subscription.
package push

import (
	"context"
	"crypto/ecdh"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"time"

	"github.com/SherClockHolmes/webpush-go"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/ostendorf-cloud/solobill/internal/connection"
	"github.com/ostendorf-cloud/solobill/internal/db"
	"github.com/ostendorf-cloud/solobill/internal/db/sqlcgen"
	"github.com/ostendorf-cloud/solobill/internal/problem"
	"github.com/ostendorf-cloud/solobill/internal/secret"
)

// The kinds of a message. The service worker of the web app has a text for each.
const (
	KindConsentEnding = "consent_ending"
	KindConsentEnded  = "consent_ended"
	KindSyncFailing   = "sync_failing"
)

const (
	// consentWarning is how long before the end of a consent its message goes out. The banner of the
	// web app warns for as long: CONSENT_WARNING_MS in apps/app/app/utils/bank.ts.
	consentWarning = 14 * 24 * time.Hour
	// failingFor is how long a connection has no successful sync before its failures are reported.
	failingFor = 24 * time.Hour
	// interval is how often the due messages are sent.
	interval = 15 * time.Minute
	// devicesKept is how many devices of a person are kept, the newest ones.
	devicesKept = 20
	// timeToLive is how long a push service keeps a message for a device it cannot reach.
	timeToLive = 24 * time.Hour
	// cleanupTimeout is what a write after a send may take while the server stops.
	cleanupTimeout = 5 * time.Second
	// pageSize is how many businesses one query returns.
	pageSize = 100

	maxEndpoint = 2000
)

// Options are the inputs of a Service.
type Options struct {
	Pool *pgxpool.Pool
	// PublicKey and PrivateKey are the VAPID key pair. Without them push is off.
	PublicKey  string
	PrivateKey secret.String
	// Subject names the sender: a mailto: or https:// address.
	Subject string
	// Logger is slog.Default() when nil.
	Logger *slog.Logger
	// Now is the clock, time.Now when nil.
	Now func() time.Time
	// Client sends to the push services. The default is SafeClient.
	Client webpush.HTTPClient
}

// Service keeps the subscriptions and sends the messages.
type Service struct{ o Options }

// New returns a service.
func New(o Options) *Service {
	if o.Logger == nil {
		o.Logger = slog.Default()
	}
	if o.Now == nil {
		o.Now = time.Now
	}
	if o.Client == nil {
		o.Client = SafeClient()
	}
	return &Service{o: o}
}

func (s *Service) enabled() bool { return s.o.PublicKey != "" && s.o.PrivateKey != "" }

// PublicKey is the key a browser subscribes with, or empty while push is off.
func (s *Service) PublicKey() string {
	if !s.enabled() {
		return ""
	}
	return s.o.PublicKey
}

// Subscription is what a browser hands over.
type Subscription struct {
	Endpoint, P256dh, Auth, Locale string
}

// decodes reports whether key is base64url of size bytes.
func decodes(key string, size int) ([]byte, bool) {
	raw, err := base64.RawURLEncoding.DecodeString(strings.TrimRight(key, "="))
	return raw, err == nil && len(raw) == size
}

func (sub Subscription) check() error {
	u, err := url.Parse(sub.Endpoint)
	if err != nil || u.Scheme != "https" || !strings.HasPrefix(sub.Endpoint, "https://") || u.Host == "" || u.User != nil ||
		len(sub.Endpoint) > maxEndpoint {
		return problem.Invalid("endpoint", "want an https address of a push service")
	}
	point, ok := decodes(sub.P256dh, 65)
	if ok {
		_, err = ecdh.P256().NewPublicKey(point)
	}
	if !ok || err != nil {
		return problem.Invalid("keys.p256dh", "want a P-256 public key in base64url")
	}
	if _, ok := decodes(sub.Auth, 16); !ok {
		return problem.Invalid("keys.auth", "want 16 bytes in base64url")
	}
	if sub.Locale != "en-US" && sub.Locale != "de-DE" {
		return problem.Invalid("locale", "want en-US or de-DE")
	}
	return nil
}

// Subscribe stores a device of the person and returns its id. The same address again is the same
// device.
func (s *Service) Subscribe(ctx context.Context, userID uuid.UUID, sub Subscription) (uuid.UUID, error) {
	if !s.enabled() {
		return uuid.Nil, problem.New(http.StatusConflict, problem.PushOff, "Notifications are off")
	}
	if err := sub.check(); err != nil {
		return uuid.Nil, err
	}
	var id uuid.UUID
	err := db.InTx(ctx, s.o.Pool, func(q *sqlcgen.Queries) (err error) {
		id, err = q.UpsertPushSubscription(ctx, sqlcgen.UpsertPushSubscriptionParams{
			ID: uuid.Must(uuid.NewV7()), UserID: userID, Endpoint: sub.Endpoint,
			P256dh: sub.P256dh, Auth: sub.Auth, Locale: sub.Locale,
		})
		if err != nil {
			return fmt.Errorf("store the subscription: %w", err)
		}
		if err := q.DeleteOldPushSubscriptions(ctx, sqlcgen.DeleteOldPushSubscriptionsParams{UserID: userID, Kept: devicesKept}); err != nil {
			return fmt.Errorf("delete the oldest subscriptions: %w", err)
		}
		return nil
	})
	return id, err
}

// Unsubscribe removes a device of the person. It works while push is off.
func (s *Service) Unsubscribe(ctx context.Context, userID, id uuid.UUID) error {
	return db.InTx(ctx, s.o.Pool, func(q *sqlcgen.Queries) error {
		n, err := q.DeletePushSubscription(ctx, sqlcgen.DeletePushSubscriptionParams{UserID: userID, ID: id})
		if err != nil {
			return fmt.Errorf("delete the subscription: %w", err)
		}
		if n == 0 {
			return problem.NotFoundError()
		}
		return nil
	})
}

// Run sends the due messages at once and then every 15 minutes, until ctx ends. It returns at once
// while push is off.
func (s *Service) Run(ctx context.Context) {
	if !s.enabled() {
		return
	}
	ticker := time.NewTicker(interval)
	defer ticker.Stop()
	for {
		if err := s.Once(ctx); err != nil && ctx.Err() == nil {
			s.o.Logger.ErrorContext(ctx, "push: sending the notifications failed", "error", err)
		}
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
	}
}

// Once sends what is due to the owners of every business. A business that fails does not stop the
// others.
func (s *Service) Once(ctx context.Context) error {
	if !s.enabled() {
		return nil
	}
	var failed []error
	after := uuid.Nil
	for ctx.Err() == nil {
		var businesses []uuid.UUID
		err := db.InTx(ctx, s.o.Pool, func(q *sqlcgen.Queries) (err error) {
			businesses, err = q.ListBusinessesToNotify(ctx, sqlcgen.ListBusinessesToNotifyParams{After: after, MaxRows: pageSize})
			return err
		})
		if err != nil {
			return errors.Join(append(failed, fmt.Errorf("list the businesses: %w", err))...)
		}
		for _, business := range businesses {
			if ctx.Err() != nil {
				break
			}
			if err := s.notify(ctx, business); err != nil {
				failed = append(failed, fmt.Errorf("notify business %s: %w", business, err))
			}
		}
		if len(businesses) < pageSize {
			break
		}
		after = businesses[len(businesses)-1]
	}
	return errors.Join(failed...)
}

// notice is one claimed message: what it says, and how to give the claim back.
type notice struct {
	kind    string
	release func(ctx context.Context, q *sqlcgen.Queries) error
}

// claim marks the due messages of a business as sent and returns them with the devices of its
// owners. The mark is what keeps two processes from sending the same message.
func (s *Service) claim(ctx context.Context, business uuid.UUID) (notices []notice, devices []sqlcgen.ListOwnerDevicesRow, err error) {
	err = db.InBusinessTx(ctx, s.o.Pool, business, func(q *sqlcgen.Queries) error {
		now := s.o.Now().UTC()
		add := func(kind string, ids []uuid.UUID, release func(ctx context.Context, q *sqlcgen.Queries, ids []uuid.UUID) error) {
			if len(ids) > 0 {
				notices = append(notices, notice{kind: kind, release: func(ctx context.Context, q *sqlcgen.Queries) error {
					return release(ctx, q, ids)
				}})
			}
		}
		ending, err := q.ClaimConsentEndingNotices(ctx, sqlcgen.ClaimConsentEndingNoticesParams{
			BusinessID: business, Now: now, WarnUntil: now.Add(consentWarning),
		})
		if err != nil {
			return fmt.Errorf("claim the ending consents: %w", err)
		}
		add(KindConsentEnding, ending, func(ctx context.Context, q *sqlcgen.Queries, ids []uuid.UUID) error {
			return q.ReleaseConsentEndingNotices(ctx, sqlcgen.ReleaseConsentEndingNoticesParams{BusinessID: business, Ids: ids})
		})
		ended, err := q.ClaimConsentEndedNotices(ctx, sqlcgen.ClaimConsentEndedNoticesParams{BusinessID: business, Now: now})
		if err != nil {
			return fmt.Errorf("claim the ended consents: %w", err)
		}
		add(KindConsentEnded, ended, func(ctx context.Context, q *sqlcgen.Queries, ids []uuid.UUID) error {
			return q.ReleaseConsentEndedNotices(ctx, sqlcgen.ReleaseConsentEndedNoticesParams{BusinessID: business, Ids: ids})
		})
		failing, err := q.ClaimSyncFailingNotices(ctx, sqlcgen.ClaimSyncFailingNoticesParams{
			BusinessID: business, Now: now, NoSuccessSince: now.Add(-failingFor), RenewedCode: connection.CodeRenewed,
		})
		if err != nil {
			return fmt.Errorf("claim the failing syncs: %w", err)
		}
		add(KindSyncFailing, failing, func(ctx context.Context, q *sqlcgen.Queries, ids []uuid.UUID) error {
			return q.ReleaseSyncFailingNotices(ctx, sqlcgen.ReleaseSyncFailingNoticesParams{BusinessID: business, Ids: ids})
		})
		if len(notices) == 0 {
			return nil
		}
		devices, err = q.ListOwnerDevices(ctx, business)
		if err != nil {
			return fmt.Errorf("list the devices: %w", err)
		}
		return nil
	})
	if err != nil {
		return nil, nil, err
	}
	return notices, devices, nil
}

// notify claims what is due for a business and sends it after the transaction. A message that no
// device accepted is due again.
func (s *Service) notify(ctx context.Context, business uuid.UUID) error {
	notices, devices, err := s.claim(ctx, business)
	if err != nil {
		return err
	}
	// The writes after a send also run while the server stops: a claim that stays loses a message.
	write := func(fn func(ctx context.Context, q *sqlcgen.Queries) error) error {
		ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), cleanupTimeout)
		defer cancel()
		return db.InBusinessTx(ctx, s.o.Pool, business, func(q *sqlcgen.Queries) error { return fn(ctx, q) })
	}
	var failed []error
	for _, n := range notices {
		delivered := false
		var gone []sqlcgen.ListOwnerDevicesRow
		for _, device := range devices {
			switch s.send(ctx, n.kind, business, device) {
			case sent:
				delivered = true
			case unknown:
				gone = append(gone, device)
			case refused:
			}
		}
		for _, device := range gone {
			err := write(func(ctx context.Context, q *sqlcgen.Queries) error {
				_, err := q.DeletePushSubscription(ctx, sqlcgen.DeletePushSubscriptionParams{UserID: device.UserID, ID: device.ID})
				return err
			})
			if err != nil {
				failed = append(failed, fmt.Errorf("remove a subscription that is gone: %w", err))
			}
		}
		devices = slices.DeleteFunc(devices, func(d sqlcgen.ListOwnerDevicesRow) bool { return slices.Contains(gone, d) })
		if !delivered {
			if err := write(n.release); err != nil {
				failed = append(failed, fmt.Errorf("release the claim of %s: %w", n.kind, err))
			}
		}
	}
	return errors.Join(failed...)
}

type result int

const (
	refused result = iota
	sent
	// unknown is a subscription that the push service no longer has.
	unknown
)

// send sends one message to one device. The payload names the kind, the language and the business
// and nothing of a bank.
func (s *Service) send(ctx context.Context, kind string, business uuid.UUID, device sqlcgen.ListOwnerDevicesRow) result {
	payload, err := json.Marshal(map[string]string{"kind": kind, "locale": device.Locale, "business_id": business.String()})
	if err != nil {
		s.o.Logger.ErrorContext(ctx, "push: encoding the message failed", "subscription_id", device.ID)
		return refused
	}
	resp, err := webpush.SendNotificationWithContext(ctx, payload, &webpush.Subscription{
		Endpoint: device.Endpoint, Keys: webpush.Keys{Auth: device.Auth, P256dh: device.P256dh},
	}, &webpush.Options{
		HTTPClient: s.o.Client,
		// The library puts mailto: before every subject that is no https address.
		Subscriber:     strings.TrimPrefix(s.o.Subject, "mailto:"),
		VAPIDPublicKey: s.o.PublicKey, VAPIDPrivateKey: s.o.PrivateKey.Reveal(),
		TTL: int(timeToLive / time.Second),
	})
	if err != nil {
		// The error of the client holds the address of the device, so it is not logged.
		s.o.Logger.WarnContext(ctx, "push: the request failed", "subscription_id", device.ID)
		return refused
	}
	_ = resp.Body.Close()
	switch {
	case resp.StatusCode >= 200 && resp.StatusCode < 300:
		return sent
	case resp.StatusCode == http.StatusNotFound || resp.StatusCode == http.StatusGone:
		return unknown
	default:
		s.o.Logger.WarnContext(ctx, "push: the push service refused", "subscription_id", device.ID, "status", resp.StatusCode)
		return refused
	}
}
