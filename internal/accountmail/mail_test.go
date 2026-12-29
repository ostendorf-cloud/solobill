// SPDX-License-Identifier: Elastic-2.0

package accountmail

import (
	"bytes"
	"context"
	"log/slog"
	"strings"
	"testing"

	accounts "github.com/ostendorf-cloud/accounts-go"

	"github.com/ostendorf-cloud/solobill/internal/submission"
)

func TestAccountMail(t *testing.T) {
	var logs bytes.Buffer
	s := New("https://app.example.org", submission.Relay{}, slog.New(slog.NewTextHandler(&logs, nil)))
	var sent submission.Message
	s.send = func(_ context.Context, _ submission.Relay, m submission.Message) (string, string) {
		sent = m
		return "failed", "connection"
	}
	for purpose, path := range map[accounts.MailPurpose]string{accounts.Confirmation: "confirm-email", accounts.DeletionConfirmation: "delete"} {
		err := s.Send(t.Context(), accounts.Message{Purpose: purpose, Recipient: "person@example.org", Token: "sample-proof"})
		if err == nil || !strings.Contains(sent.Body, "https://app.example.org/account/"+path+"#sample-proof") || !strings.Contains(sent.Body, "Minuten") || !strings.Contains(sent.Body, "minutes") {
			t.Fatal(purpose)
		}
	}
	if strings.Contains(logs.String(), "sample-proof") || strings.Contains(logs.String(), "person@example.org") {
		t.Fatal("private data in the log")
	}
	if err := s.Send(t.Context(), accounts.Message{Purpose: accounts.NewSignIn}); err != nil {
		t.Fatal(err)
	}
}

func TestQueue(t *testing.T) {
	s := New("", submission.Relay{}, slog.Default())
	release := make(chan struct{})
	for range cap(s.slots) {
		if !s.Submit(func(ctx context.Context) {
			if _, ok := ctx.Deadline(); !ok {
				t.Error("missing deadline")
			}
			<-release
		}) {
			t.Fatal("queue full early")
		}
	}
	if s.Submit(func(context.Context) { t.Error("ran past the limit") }) {
		t.Error("accepted past the limit")
	}
	close(release)
	s.Wait()
}
