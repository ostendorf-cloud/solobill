// Copyright 2026 Simon Ostendorf
// SPDX-License-Identifier: Elastic-2.0

package mailbox

import (
	"context"
	"errors"
	"net"
	"net/netip"
	"net/textproto"
	"strings"
	"testing"
	"time"

	"github.com/ostendorf-cloud/solobill/internal/netguard"
	"github.com/ostendorf-cloud/solobill/internal/storage"
)

// The tests that need to connect set Policy{AllowPrivate: true}, because the
// fake servers listen on loopback. That is the operator exception, used on
// purpose here. TestTester_refusesPrivateTargetsByDefault tests the default.

func serverFor(f *fakeServer, mode storage.MailTLSMode) Server {
	return Server{Host: "127.0.0.1", Port: f.port(), TLSMode: mode, Username: fakeUser, Password: fakePass}
}

func assertFailure(t *testing.T, err error, want FailureCode) {
	t.Helper()

	var te *TestError
	if !errors.As(err, &te) {
		t.Fatalf("err = %v, want a TestError with code %q", err, want)
	}
	if te.Code != want {
		t.Fatalf("code = %q, want %q", te.Code, want)
	}
	for _, secret := range []string{fakePass, fakeUser} {
		if strings.Contains(err.Error(), secret) {
			t.Fatal("the error text carries a credential")
		}
	}
}

func TestTester_TestIMAP(t *testing.T) {
	t.Parallel()

	cert, pool := newCert(t, true)
	// The certificate of another host: it does not name 127.0.0.1.
	otherCert, _ := newCert(t, false, "other.example.org")
	const plain = "AUTH=PLAIN SASL-IR"

	tests := []struct {
		name    string
		b       imapBehaviour
		mode    storage.MailTLSMode
		folder  string
		trust   bool
		wantErr FailureCode
	}{
		{name: "implicit tls", b: imapBehaviour{cert: cert, implicit: true, caps: plain}, mode: storage.MailTLSModeImplicit, trust: true},
		{
			name: "implicit tls with folder", b: imapBehaviour{cert: cert, implicit: true, caps: plain, folders: []string{"Invoices"}},
			mode: storage.MailTLSModeImplicit, folder: "Invoices", trust: true,
		},
		{name: "starttls", b: imapBehaviour{cert: cert, startTLS: true, caps: plain}, mode: storage.MailTLSModeStartTLS, trust: true},
		{
			name: "plain auth after a continuation", b: imapBehaviour{cert: cert, implicit: true, caps: "AUTH=PLAIN"},
			mode: storage.MailTLSModeImplicit, trust: true,
		},
		{name: "login command", b: imapBehaviour{cert: cert, implicit: true, caps: ""}, mode: storage.MailTLSModeImplicit, trust: true},
		{
			name: "login disabled", b: imapBehaviour{cert: cert, implicit: true, caps: "LOGINDISABLED"},
			mode: storage.MailTLSModeImplicit, trust: true, wantErr: FailureAuth,
		},
		{
			name: "missing folder", b: imapBehaviour{cert: cert, implicit: true, caps: plain, folders: []string{"Other"}},
			mode: storage.MailTLSModeImplicit, folder: "Invoices", trust: true, wantErr: FailureFolder,
		},
		{
			name: "starttls not offered", b: imapBehaviour{cert: cert, caps: plain}, mode: storage.MailTLSModeStartTLS, trust: true,
			wantErr: FailureNoStartTLS,
		},
		{
			name: "certificate not trusted", b: imapBehaviour{cert: cert, implicit: true, caps: plain}, mode: storage.MailTLSModeImplicit,
			wantErr: FailureTLS,
		},
		{
			name: "certificate for another name", b: imapBehaviour{cert: otherCert, implicit: true, caps: plain},
			mode: storage.MailTLSModeImplicit, trust: true, wantErr: FailureTLS,
		},
		{
			name: "implicit tls against a plain server", b: imapBehaviour{cert: cert, caps: plain}, mode: storage.MailTLSModeImplicit,
			trust: true, wantErr: FailureTLS,
		},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			srv := startFake(t, imapHandler(tc.b))
			tester := &Tester{Policy: netguard.Policy{AllowPrivate: true}, Timeout: 5 * time.Second}
			if tc.trust {
				tester.RootCAs = pool
			}

			err := tester.TestIMAP(context.Background(), serverFor(srv, tc.mode), tc.folder)
			if tc.wantErr == "" {
				if err != nil {
					t.Fatalf("TestIMAP: %v", err)
				}
			} else {
				assertFailure(t, err, tc.wantErr)
			}
			if srv.clearAuth() {
				t.Fatal("credentials were sent before TLS")
			}
		})
	}
}

func TestTester_TestIMAP_wrongPassword(t *testing.T) {
	t.Parallel()

	cert, pool := newCert(t, true)
	for _, caps := range []string{"AUTH=PLAIN SASL-IR", "AUTH=PLAIN", ""} {
		srv := startFake(t, imapHandler(imapBehaviour{cert: cert, implicit: true, caps: caps}))
		tester := &Tester{Policy: netguard.Policy{AllowPrivate: true}, RootCAs: pool, Timeout: 5 * time.Second}
		s := serverFor(srv, storage.MailTLSModeImplicit)
		s.Password = "another placeholder"

		err := tester.TestIMAP(context.Background(), s, "")
		assertFailure(t, err, FailureAuth)
		if strings.Contains(err.Error(), s.Password) {
			t.Fatal("the error text carries the password")
		}
	}
}

func TestTester_TestSMTP(t *testing.T) {
	t.Parallel()

	cert, pool := newCert(t, true)
	otherCert, _ := newCert(t, false, "other.example.org")

	tests := []struct {
		name    string
		b       smtpBehaviour
		mode    storage.MailTLSMode
		trust   bool
		wantErr FailureCode
	}{
		{name: "implicit tls", b: smtpBehaviour{cert: cert, implicit: true, auth: "PLAIN"}, mode: storage.MailTLSModeImplicit, trust: true},
		{name: "starttls", b: smtpBehaviour{cert: cert, startTLS: true, auth: "PLAIN LOGIN"}, mode: storage.MailTLSModeStartTLS, trust: true},
		{name: "login mechanism only", b: smtpBehaviour{cert: cert, startTLS: true, auth: "LOGIN"}, mode: storage.MailTLSModeStartTLS, trust: true},
		{
			name: "no auth offered", b: smtpBehaviour{cert: cert, startTLS: true}, mode: storage.MailTLSModeStartTLS, trust: true,
			wantErr: FailureAuth,
		},
		{
			name: "starttls not offered", b: smtpBehaviour{cert: cert, auth: "PLAIN"}, mode: storage.MailTLSModeStartTLS, trust: true,
			wantErr: FailureNoStartTLS,
		},
		{
			name: "certificate not trusted", b: smtpBehaviour{cert: cert, implicit: true, auth: "PLAIN"}, mode: storage.MailTLSModeImplicit,
			wantErr: FailureTLS,
		},
		{
			name: "certificate for another name", b: smtpBehaviour{cert: otherCert, startTLS: true, auth: "PLAIN"},
			mode: storage.MailTLSModeStartTLS, trust: true, wantErr: FailureTLS,
		},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			srv := startFake(t, smtpHandler(tc.b))
			tester := &Tester{Policy: netguard.Policy{AllowPrivate: true}, Timeout: 5 * time.Second}
			if tc.trust {
				tester.RootCAs = pool
			}

			err := tester.TestSMTP(context.Background(), serverFor(srv, tc.mode))
			if tc.wantErr == "" {
				if err != nil {
					t.Fatalf("TestSMTP: %v", err)
				}
			} else {
				assertFailure(t, err, tc.wantErr)
			}
			if srv.clearAuth() {
				t.Fatal("credentials were sent before TLS")
			}
		})
	}
}

func TestTester_TestSMTP_wrongPassword(t *testing.T) {
	t.Parallel()

	cert, pool := newCert(t, true)
	for _, auth := range []string{"PLAIN", "LOGIN"} {
		srv := startFake(t, smtpHandler(smtpBehaviour{cert: cert, implicit: true, auth: auth}))
		tester := &Tester{Policy: netguard.Policy{AllowPrivate: true}, RootCAs: pool, Timeout: 5 * time.Second}
		s := serverFor(srv, storage.MailTLSModeImplicit)
		s.Password = "another placeholder"

		err := tester.TestSMTP(context.Background(), s)
		assertFailure(t, err, FailureAuth)
		if strings.Contains(err.Error(), s.Password) {
			t.Fatal("the error text carries the password")
		}
	}
}

// TestTester_TestSMTP_noServerTextInTheErrorChain: net/smtp puts the server's
// reply text into its errors. No link of the chain a caller can reach through
// errors.Unwrap or errors.As may carry it.
func TestTester_TestSMTP_noServerTextInTheErrorChain(t *testing.T) {
	t.Parallel()

	const marker = "reply-text-of-the-server"
	cert, pool := newCert(t, true)

	tests := []struct {
		name string
		b    smtpBehaviour
	}{
		{name: "greeting refused", b: smtpBehaviour{cert: cert, implicit: true, greeting: "554 5.7.1 " + marker}},
		{name: "EHLO refused", b: smtpBehaviour{cert: cert, implicit: true, ehlo: "501 5.5.4 " + marker}},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			srv := startFake(t, smtpHandler(tc.b))
			tester := &Tester{Policy: netguard.Policy{AllowPrivate: true}, RootCAs: pool, Timeout: 5 * time.Second}

			err := tester.TestSMTP(context.Background(), serverFor(srv, storage.MailTLSModeImplicit))
			assertFailure(t, err, FailureProtocol)

			for link := err; link != nil; link = errors.Unwrap(link) {
				if strings.Contains(link.Error(), marker) {
					t.Fatalf("a link of the error chain carries the server text: %T", link)
				}
			}
			var pe *textproto.Error
			if errors.As(err, &pe) {
				t.Fatal("the error chain exposes the server's textproto error")
			}
		})
	}
}

// TestTester_refusesPrivateTargetsByDefault is the guard at work: the zero
// Policy refuses loopback, and nothing connects.
func TestTester_refusesPrivateTargetsByDefault(t *testing.T) {
	t.Parallel()

	cert, pool := newCert(t, true)
	imap := startFake(t, imapHandler(imapBehaviour{cert: cert, implicit: true, caps: "AUTH=PLAIN"}))
	smtp := startFake(t, smtpHandler(smtpBehaviour{cert: cert, implicit: true, auth: "PLAIN"}))
	tester := &Tester{RootCAs: pool, Timeout: 5 * time.Second}

	errIMAP := tester.TestIMAP(context.Background(), serverFor(imap, storage.MailTLSModeImplicit), "")
	assertFailure(t, errIMAP, FailureBlocked)
	if !errors.Is(errIMAP, netguard.ErrBlocked) {
		t.Fatal("the failure must wrap netguard.ErrBlocked")
	}
	errSMTP := tester.TestSMTP(context.Background(), serverFor(smtp, storage.MailTLSModeImplicit))
	assertFailure(t, errSMTP, FailureBlocked)

	if imap.connections() != 0 || smtp.connections() != 0 {
		t.Fatal("a refused target still received a connection")
	}
}

// TestTester_refusesNameThatResolvesPrivate: the host is a name, and the
// resolver answers a private address. The check runs on the answer.
func TestTester_refusesNameThatResolvesPrivate(t *testing.T) {
	t.Parallel()

	tester := &Tester{Resolver: staticResolver{"mail.example.org": "10.0.0.5"}, Timeout: 5 * time.Second}
	err := tester.TestSMTP(context.Background(), Server{Host: "mail.example.org", Port: 465, TLSMode: storage.MailTLSModeImplicit, Username: fakeUser, Password: fakePass})
	assertFailure(t, err, FailureBlocked)
}

func TestTester_timeout(t *testing.T) {
	t.Parallel()

	srv := startFake(t, func(_ *fakeServer, c net.Conn) {
		// Accept and stay silent until the client gives up.
		buf := make([]byte, 1)
		_, _ = c.Read(buf)
	})
	tester := &Tester{Policy: netguard.Policy{AllowPrivate: true}, Timeout: 300 * time.Millisecond}

	for name, run := range map[string]func() error{
		"imap": func() error {
			return tester.TestIMAP(context.Background(), serverFor(srv, storage.MailTLSModeStartTLS), "")
		},
		"smtp": func() error {
			return tester.TestSMTP(context.Background(), serverFor(srv, storage.MailTLSModeStartTLS))
		},
	} {
		start := time.Now()
		err := run()
		assertFailure(t, err, FailureTimeout)
		if time.Since(start) > 5*time.Second {
			t.Fatalf("%s: the test did not end at its deadline", name)
		}
	}
}

func TestTester_cancelledContext(t *testing.T) {
	t.Parallel()

	cert, pool := newCert(t, true)
	srv := startFake(t, imapHandler(imapBehaviour{cert: cert, implicit: true, caps: "AUTH=PLAIN"}))
	tester := &Tester{Policy: netguard.Policy{AllowPrivate: true}, RootCAs: pool}

	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	err := tester.TestIMAP(ctx, serverFor(srv, storage.MailTLSModeImplicit), "")
	var te *TestError
	if !errors.As(err, &te) {
		t.Fatalf("err = %v, want a TestError", err)
	}
}

// staticResolver answers fixed names.
type staticResolver map[string]string

func (r staticResolver) LookupNetIP(_ context.Context, _, host string) ([]netip.Addr, error) {
	ip, ok := r[host]
	if !ok {
		return nil, errors.New("no such host")
	}

	return []netip.Addr{netip.MustParseAddr(ip)}, nil
}
