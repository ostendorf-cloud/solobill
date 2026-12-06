// Copyright 2026 Simon Ostendorf
// SPDX-License-Identifier: Elastic-2.0

package mailbox

import (
	"bufio"
	"context"
	"crypto/tls"
	"crypto/x509"
	"errors"
	"net"
	"strconv"
	"time"

	"github.com/ostendorf-cloud/solobill/internal/netguard"
	"github.com/ostendorf-cloud/solobill/internal/storage"
)

// FailureCode says why a connection test failed. It is the only thing a
// client learns: a server's own reply text is never passed on, because it is
// text of a host the tenant chose and it may repeat what was sent.
type FailureCode string

const (
	// FailureBlocked means the host resolves to an address solobill does not
	// connect to. See internal/netguard.
	FailureBlocked FailureCode = "blocked"
	// FailureConnect means no connection could be opened: unknown host, a
	// refused connection, no route.
	FailureConnect FailureCode = "connect"
	// FailureTimeout means the server did not answer in time.
	FailureTimeout FailureCode = "timeout"
	// FailureTLS means the TLS handshake failed, most often because the
	// certificate is not valid for the host. There is no option to skip it.
	FailureTLS FailureCode = "tls"
	// FailureNoStartTLS means the server does not offer STARTTLS in the
	// STARTTLS mode. Nothing was sent that needs protection.
	FailureNoStartTLS FailureCode = "starttls_unavailable"
	// FailureAuth means the server refused the credentials, or offers no
	// login mechanism that is safe inside TLS.
	FailureAuth FailureCode = "auth"
	// FailureFolder means the folder cannot be opened (IMAP only).
	FailureFolder FailureCode = "folder"
	// FailureProtocol means the server did not speak the expected protocol.
	FailureProtocol FailureCode = "protocol"
)

// TestError is the failure of a connection test. Error never contains a
// password, a user name or a server reply.
type TestError struct {
	Code  FailureCode
	cause error
}

// Error implements error.
func (e *TestError) Error() string { return "mailbox connection test failed: " + string(e.Code) }

// Unwrap exposes the cause for errors.Is, for example netguard.ErrBlocked or
// context.DeadlineExceeded. The cause is not part of Error, and it is never
// an error that carries a server reply.
func (e *TestError) Unwrap() error { return e.cause }

func fail(code FailureCode, cause error) error {
	return &TestError{Code: code, cause: cause}
}

// Server is what a connection test needs: the whole server with its plain
// password. It lives for one test and is never stored.
type Server struct {
	Host     string
	Port     int
	TLSMode  storage.MailTLSMode
	Username string
	Password string
}

// Tester opens a connection to a tenant's mail server, logs in and leaves.
// It sends no mail and changes no mailbox.
//
// Every connection goes through netguard.Dialer, so a tenant cannot point it
// at the installation's own network. Certificates are always verified. RootCAs
// and Policy exist for the installation operator and for tests, and are not
// reachable from the tenant's input.
type Tester struct {
	// Policy is the netguard policy. The zero value refuses private targets.
	Policy netguard.Policy
	// Resolver replaces the system resolver, for tests.
	Resolver netguard.Resolver
	// RootCAs replaces the system roots, for tests.
	RootCAs *x509.CertPool
	// Timeout bounds one whole test. Zero means DefaultTestTimeout.
	Timeout time.Duration
}

// DefaultTestTimeout bounds a connection test.
const DefaultTestTimeout = 20 * time.Second

func (t *Tester) timeout() time.Duration {
	if t.Timeout > 0 {
		return t.Timeout
	}

	return DefaultTestTimeout
}

// session is an open connection with a deadline that follows the context.
type session struct {
	conn net.Conn
	r    *bufio.Reader
	stop func() bool
}

// dial opens a connection through the guard and, for implicit TLS, runs the
// handshake. The returned session is closed by the caller.
func (t *Tester) dial(ctx context.Context, s Server) (*session, error) {
	d := &netguard.Dialer{Policy: t.Policy, Resolver: t.Resolver}
	addr := net.JoinHostPort(s.Host, strconv.Itoa(s.Port))
	conn, err := d.DialContext(ctx, "tcp", addr)
	if err != nil {
		return nil, classify(ctx, FailureConnect, err)
	}
	ss := &session{conn: conn}
	if dl, ok := ctx.Deadline(); ok {
		_ = conn.SetDeadline(dl) // a connection that rejects a deadline still ends with the context below
	}
	ss.stop = context.AfterFunc(ctx, func() { _ = conn.Close() })
	ss.r = bufio.NewReaderSize(conn, 64<<10)

	if s.TLSMode == storage.MailTLSModeImplicit {
		if err := ss.startTLS(ctx, t, s.Host); err != nil {
			ss.close()

			return nil, err
		}
	}

	return ss, nil
}

// startTLS wraps the connection in TLS and verifies the certificate against
// host.
func (ss *session) startTLS(ctx context.Context, t *Tester, host string) error {
	cfg := &tls.Config{ServerName: host, MinVersion: tls.VersionTLS12, RootCAs: t.RootCAs}
	tc := tls.Client(ss.conn, cfg)
	if err := tc.HandshakeContext(ctx); err != nil {
		return classify(ctx, FailureTLS, err)
	}
	ss.conn = tc
	ss.r = bufio.NewReaderSize(tc, 64<<10)

	return nil
}

func (ss *session) close() {
	ss.stop()
	_ = ss.conn.Close() // closing a connection that is already closed is not an error worth reporting
}

// classify maps an error to a TestError. A refusal of the guard, a context
// end and a timeout keep their own code and the others get fallback.
//
// The error it receives may come from the server: net/smtp and net/textproto
// put the server's reply text into it. The TestError therefore keeps only a
// sentinel as its cause, never err itself, so no server text is reachable
// through errors.Unwrap, errors.As or Error.
func classify(ctx context.Context, fallback FailureCode, err error) error {
	var ne net.Error
	switch {
	case errors.Is(err, netguard.ErrBlocked):
		return fail(FailureBlocked, netguard.ErrBlocked)
	case errors.Is(err, context.DeadlineExceeded), errors.Is(ctx.Err(), context.DeadlineExceeded):
		return fail(FailureTimeout, context.DeadlineExceeded)
	case errors.As(err, &ne) && ne.Timeout():
		return fail(FailureTimeout, context.DeadlineExceeded)
	}

	return fail(fallback, nil)
}

// TestIMAP connects, secures the connection, logs in and, when folder is not
// empty, opens it read only.
func (t *Tester) TestIMAP(ctx context.Context, s Server, folder string) error {
	ctx, cancel := context.WithTimeout(ctx, t.timeout())
	defer cancel()

	return t.testIMAP(ctx, s, folder)
}

// TestSMTP connects, secures the connection and logs in. It sends no mail.
func (t *Tester) TestSMTP(ctx context.Context, s Server) error {
	ctx, cancel := context.WithTimeout(ctx, t.timeout())
	defer cancel()

	return t.testSMTP(ctx, s)
}
