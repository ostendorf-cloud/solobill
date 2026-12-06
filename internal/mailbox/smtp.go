// Copyright 2026 Simon Ostendorf
// SPDX-License-Identifier: Elastic-2.0

package mailbox

import (
	"context"
	"crypto/tls"
	"errors"
	"net/smtp"
	"net/textproto"
	"slices"
	"strings"

	"github.com/ostendorf-cloud/solobill/internal/storage"
)

// heloName is what the test sends in EHLO. It is never the name of the
// machine, which would tell the tenant's server which pod connects.
const heloName = "localhost"

func (t *Tester) testSMTP(ctx context.Context, s Server) error {
	ss, err := t.dial(ctx, s)
	if err != nil {
		return err
	}
	defer ss.close()

	c, err := smtp.NewClient(ss.conn, s.Host)
	if err != nil {
		return classify(ctx, FailureProtocol, err)
	}
	// Closing the client closes the connection, which the session does too.
	defer func() { _ = c.Close() }()

	if err := c.Hello(heloName); err != nil {
		return classify(ctx, FailureProtocol, err)
	}

	if s.TLSMode == storage.MailTLSModeStartTLS {
		if ok, _ := c.Extension("STARTTLS"); !ok {
			return fail(FailureNoStartTLS, nil)
		}
		cfg := &tls.Config{ServerName: s.Host, MinVersion: tls.VersionTLS12, RootCAs: t.RootCAs}
		if err := c.StartTLS(cfg); err != nil {
			var pe *textproto.Error
			if errors.As(err, &pe) {
				return fail(FailureNoStartTLS, nil)
			}

			return classify(ctx, FailureTLS, err)
		}
	}
	if _, ok := c.TLSConnectionState(); !ok {
		// Unreachable by construction: both modes end in TLS. The check
		// stays so a later change cannot send a password in clear text.
		return fail(FailureTLS, errors.New("connection is not secured"))
	}

	_, params := c.Extension("AUTH")
	mechs := strings.Fields(strings.ToUpper(params))
	var auth smtp.Auth
	switch {
	case slices.Contains(mechs, "PLAIN"):
		auth = &plainAuth{user: s.Username, pass: s.Password}
	case slices.Contains(mechs, "LOGIN"):
		auth = &loginAuth{user: s.Username, pass: s.Password}
	default:
		return fail(FailureAuth, errors.New("no usable auth mechanism"))
	}
	if err := c.Auth(auth); err != nil {
		var pe *textproto.Error
		if errors.As(err, &pe) {
			return fail(FailureAuth, nil)
		}

		return classify(ctx, FailureProtocol, err)
	}

	// A failed QUIT changes nothing about the result of the test.
	_ = c.Quit()

	return nil
}

// plainAuth is AUTH PLAIN. The connection is inside TLS before it is used,
// which testSMTP checks, so net/smtp's own host and TLS checks are not needed.
type plainAuth struct{ user, pass string }

// Start implements smtp.Auth.
func (a *plainAuth) Start(*smtp.ServerInfo) (string, []byte, error) {
	return "PLAIN", []byte("\x00" + a.user + "\x00" + a.pass), nil
}

// Next implements smtp.Auth. PLAIN is answered in Start.
func (a *plainAuth) Next(_ []byte, more bool) ([]byte, error) {
	if more {
		return nil, errors.New("unexpected server challenge")
	}

	return nil, nil
}

// loginAuth is AUTH LOGIN, which older servers offer instead of PLAIN.
type loginAuth struct{ user, pass string }

// Start implements smtp.Auth.
func (a *loginAuth) Start(*smtp.ServerInfo) (string, []byte, error) {
	return "LOGIN", nil, nil
}

// Next implements smtp.Auth. It answers the username and password prompts.
func (a *loginAuth) Next(challenge []byte, more bool) ([]byte, error) {
	if !more {
		return nil, nil
	}
	switch strings.ToLower(strings.TrimSpace(string(challenge))) {
	case "username:":
		return []byte(a.user), nil
	case "password:":
		return []byte(a.pass), nil
	}

	return nil, errors.New("unexpected server challenge")
}
