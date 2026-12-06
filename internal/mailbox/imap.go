// Copyright 2026 Simon Ostendorf
// SPDX-License-Identifier: Elastic-2.0

package mailbox

import (
	"bufio"
	"bytes"
	"context"
	"encoding/base64"
	"errors"
	"fmt"
	"io"
	"slices"
	"strings"

	"github.com/ostendorf-cloud/solobill/internal/storage"
)

// This file is a probe of an IMAP server, not an IMAP client. It speaks only
// as much of RFC 9051 and RFC 3501 as a connection test needs: greeting,
// CAPABILITY, STARTTLS, AUTHENTICATE PLAIN or LOGIN, EXAMINE and LOGOUT. The
// receiving worker of a later pull request uses a full client library. The
// Go module proxy was not reachable while this was written, so no library
// could be added.

const (
	maxIMAPLines = 500
	maxLineBytes = 64 << 10
)

// imapConn is one IMAP conversation. Tags are a1, a2 and so on.
type imapConn struct {
	ss *session
	n  int
}

func (c *imapConn) readLine() (string, error) {
	line, err := c.ss.r.ReadSlice('\n')
	if errors.Is(err, bufio.ErrBufferFull) {
		return "", errors.New("imap line too long")
	}
	if err != nil {
		return "", fmt.Errorf("read imap line: %w", err)
	}
	if len(line) > maxLineBytes {
		return "", errors.New("imap line too long")
	}

	return string(bytes.TrimRight(line, "\r\n")), nil
}

// send writes one command and returns its tag.
func (c *imapConn) send(command string) (string, error) {
	c.n++
	tag := fmt.Sprintf("a%d", c.n)
	if _, err := io.WriteString(c.ss.conn, tag+" "+command+"\r\n"); err != nil {
		return "", fmt.Errorf("write imap command: %w", err)
	}

	return tag, nil
}

// reply is the answer to one command.
type reply struct {
	untagged []string
	// status is OK, NO or BAD for a tagged completion.
	status string
	// continuation is true when the server sent a "+" line instead.
	continuation bool
}

// read reads until the tagged completion of tag or a continuation request.
func (c *imapConn) read(tag string) (reply, error) {
	var r reply
	for range maxIMAPLines {
		line, err := c.readLine()
		if err != nil {
			return r, err
		}
		switch {
		case strings.HasPrefix(line, "* "):
			r.untagged = append(r.untagged, line[2:])
		case line == "+" || strings.HasPrefix(line, "+ "):
			r.continuation = true

			return r, nil
		case strings.HasPrefix(line, tag+" "):
			f := strings.Fields(line[len(tag)+1:])
			if len(f) == 0 {
				return r, errors.New("imap completion without status")
			}
			r.status = strings.ToUpper(f[0])

			return r, nil
		default:
			return r, errors.New("unexpected imap line")
		}
	}

	return r, errors.New("imap answer too long")
}

// do sends a command and reads its answer.
func (c *imapConn) do(command string) (reply, error) {
	tag, err := c.send(command)
	if err != nil {
		return reply{}, err
	}

	return c.read(tag)
}

// capabilities asks for the capability list, upper case.
func (c *imapConn) capabilities() ([]string, error) {
	r, err := c.do("CAPABILITY")
	if err != nil {
		return nil, err
	}
	if r.status != "OK" {
		return nil, errors.New("capability refused")
	}
	var caps []string
	for _, u := range r.untagged {
		f := strings.Fields(strings.ToUpper(u))
		if len(f) > 0 && f[0] == "CAPABILITY" {
			caps = append(caps, f[1:]...)
		}
	}

	return caps, nil
}

func (t *Tester) testIMAP(ctx context.Context, s Server, folder string) error {
	ss, err := t.dial(ctx, s)
	if err != nil {
		return err
	}
	defer ss.close()
	c := &imapConn{ss: ss}

	greeting, err := c.readLine()
	if err != nil {
		return classify(ctx, FailureProtocol, err)
	}
	if !strings.HasPrefix(strings.ToUpper(greeting), "* OK") {
		return fail(FailureProtocol, errors.New("imap greeting is not OK"))
	}

	caps, err := c.capabilities()
	if err != nil {
		return classify(ctx, FailureProtocol, err)
	}

	if s.TLSMode == storage.MailTLSModeStartTLS {
		if !slices.Contains(caps, "STARTTLS") {
			return fail(FailureNoStartTLS, nil)
		}
		r, err := c.do("STARTTLS")
		if err != nil {
			return classify(ctx, FailureProtocol, err)
		}
		if r.status != "OK" {
			return fail(FailureNoStartTLS, nil)
		}
		if err := ss.startTLS(ctx, t, s.Host); err != nil {
			return err
		}
		// What a server said before TLS cannot be trusted: ask again.
		if caps, err = c.capabilities(); err != nil {
			return classify(ctx, FailureProtocol, err)
		}
	}

	if err := c.login(ctx, caps, s); err != nil {
		return err
	}

	if folder != "" {
		r, err := c.do("EXAMINE " + quoteIMAP(encodeFolder(folder)))
		if err != nil {
			return classify(ctx, FailureProtocol, err)
		}
		if r.status != "OK" {
			return fail(FailureFolder, nil)
		}
	}

	// A failed LOGOUT changes nothing about the result of the test.
	_, _ = c.do("LOGOUT")

	return nil
}

// login authenticates. The connection is already inside TLS here, so a
// password never leaves in clear text. A server that disables LOGIN and
// offers no PLAIN is refused instead of tried with something weaker.
func (c *imapConn) login(ctx context.Context, caps []string, s Server) error {
	switch {
	case slices.Contains(caps, "AUTH=PLAIN"):
		return c.authPlain(ctx, caps, s)
	case slices.Contains(caps, "LOGINDISABLED"):
		return fail(FailureAuth, errors.New("imap login disabled"))
	}
	if !printableASCII(s.Username) || !printableASCII(s.Password) {
		return fail(FailureAuth, errors.New("imap login needs ascii credentials"))
	}
	r, err := c.do("LOGIN " + quoteIMAP(s.Username) + " " + quoteIMAP(s.Password))
	if err != nil {
		return classify(ctx, FailureProtocol, err)
	}
	if r.status != "OK" {
		return fail(FailureAuth, nil)
	}

	return nil
}

func (c *imapConn) authPlain(ctx context.Context, caps []string, s Server) error {
	token := base64.StdEncoding.EncodeToString([]byte("\x00" + s.Username + "\x00" + s.Password))

	var r reply
	var err error
	if slices.Contains(caps, "SASL-IR") {
		r, err = c.do("AUTHENTICATE PLAIN " + token)
	} else {
		var tag string
		if tag, err = c.send("AUTHENTICATE PLAIN"); err == nil {
			if r, err = c.read(tag); err == nil && r.continuation {
				if _, err = io.WriteString(c.ss.conn, token+"\r\n"); err == nil {
					r, err = c.read(tag)
				}
			}
		}
	}
	if err != nil {
		return classify(ctx, FailureProtocol, err)
	}
	if r.status != "OK" {
		return fail(FailureAuth, nil)
	}

	return nil
}

// quoteIMAP returns s as an IMAP quoted string. s must be printable ASCII.
func quoteIMAP(s string) string {
	s = strings.ReplaceAll(s, `\`, `\\`)
	s = strings.ReplaceAll(s, `"`, `\"`)

	return `"` + s + `"`
}

func printableASCII(s string) bool {
	for _, r := range s {
		if r < 0x20 || r > 0x7e {
			return false
		}
	}

	return true
}
