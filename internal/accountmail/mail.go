// SPDX-License-Identifier: Elastic-2.0

// Package accountmail sends account messages through the operator's relay.
package accountmail

import (
	"context"
	"errors"
	"log/slog"
	"sync"
	"time"

	accounts "github.com/ostendorf-cloud/accounts-go"

	"github.com/ostendorf-cloud/solobill/internal/submission"
)

// Sender limits concurrent account messages.
type Sender struct {
	origin string
	relay  submission.Relay
	logger *slog.Logger
	send   func(context.Context, submission.Relay, submission.Message) (string, string)
	slots  chan struct{}
	jobs   sync.WaitGroup
}

// New uses the operator relay and the configured app origin.
func New(origin string, relay submission.Relay, logger *slog.Logger) *Sender {
	return &Sender{origin: origin, relay: relay, logger: logger, slots: make(chan struct{}, 8), send: submission.Transport{OperatorRelay: true}.Send}
}

// Submit takes a free slot immediately. Delivery and invalidation of a failed
// link have their own deadline, independent of the request.
func (s *Sender) Submit(job func(context.Context)) bool {
	select {
	case s.slots <- struct{}{}:
	default:
		return false
	}
	s.jobs.Go(func() {
		defer func() { <-s.slots }()
		ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		defer cancel()
		job(ctx)
	})
	return true
}

// Wait drains the jobs after requests and cleanup have stopped.
func (s *Sender) Wait() { s.jobs.Wait() }

// Send delivers the supported account messages in both languages.
func (s *Sender) Send(ctx context.Context, msg accounts.Message) error {
	m := submission.Message{To: msg.Recipient}
	switch msg.Purpose {
	case accounts.NewSignIn:
		return nil
	case accounts.Confirmation:
		m.Subject = "E-Mail-Adresse bestätigen / Confirm your email address"
		link := s.origin + "/account/confirm-email#" + msg.Token
		m.Body = "Bestätige deine E-Mail-Adresse für Solobill. Der Link gilt 30 Minuten und funktioniert einmal. Falls du die Bestätigung nicht angefordert hast, ignoriere diese Nachricht.\n\n" + link +
			"\n\nConfirm your email address for Solobill. The link works once within 30 minutes. If you did not request confirmation, ignore this message.\n\n" + link
	case accounts.DeletionConfirmation:
		m.Subject = "Konto löschen / Delete your account"
		link := s.origin + "/account/delete#" + msg.Token
		m.Body = "Öffne den Link und bestätige das Löschen deines Solobill-Kontos. Der Link gilt 30 Minuten und funktioniert einmal. Falls du das Löschen nicht angefordert hast, ziehe die Anfrage in deinem Konto zurück.\n\n" + link +
			"\n\nOpen the link and confirm deletion of your Solobill account. The link works once within 30 minutes. If you did not request deletion, withdraw the request in your account.\n\n" + link
	case accounts.DeletionCompleted:
		m.Subject = "Konto gelöscht / Account deleted"
		m.Body = "Dein Solobill-Konto wurde gelöscht.\n\nYour Solobill account has been deleted."
	case accounts.InvitationMail, accounts.InvitationConfirmation, accounts.PasswordReset, accounts.EmailSignIn:
		return errors.New("unsupported account mail purpose")
	default:
		return errors.New("unknown account mail purpose")
	}
	status, reason := s.send(ctx, s.relay, m)
	if status != "accepted" {
		s.logger.WarnContext(ctx, "sending account mail failed", "purpose", msg.Purpose, "status", status, "reason", reason)
		return errors.New("the relay did not accept the account mail")
	}
	return nil
}
