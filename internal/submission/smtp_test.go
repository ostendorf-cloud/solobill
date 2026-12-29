// SPDX-License-Identifier: Elastic-2.0

package submission

import (
	"bufio"
	"bytes"
	"context"
	"crypto/tls"
	"crypto/x509"
	"encoding/base64"
	"errors"
	"fmt"
	"io"
	"mime"
	"mime/multipart"
	"net"
	"net/http/httptest"
	"net/mail"
	"net/netip"
	"net/textproto"
	"strings"
	"testing"
)

func TestDestinations(t *testing.T) {
	for _, s := range []string{"127.0.0.1", "169.254.169.254", "10.1.1.1", "100.64.1.1", "::ffff:192.168.1.1", "::1", "fc00::1", "fe80::1", "64:ff9b::a00:1"} {
		if public(netip.MustParseAddr(s)) {
			t.Error(s)
		}
	}
	for _, s := range []string{"a@example.org\r\nBcc: other@example.org", "a@b, c@d", "A <a@b>"} {
		if Mailbox(s) {
			t.Error(s)
		}
	}
}

func checkAttachment(data, want []byte) error {
	msg, err := mail.ReadMessage(bytes.NewReader(data))
	if err != nil {
		return err
	}
	_, params, err := mime.ParseMediaType(msg.Header.Get("Content-Type"))
	if err != nil {
		return err
	}
	parts := multipart.NewReader(msg.Body, params["boundary"])
	if _, err = parts.NextPart(); err != nil {
		return err
	}
	pdf, err := parts.NextPart()
	if err != nil {
		return err
	}
	got, err := io.ReadAll(base64.NewDecoder(base64.StdEncoding, pdf))
	if err != nil {
		return err
	}
	if pdf.FileName() != "a.pdf" || pdf.Header.Get("Content-Type") != "application/pdf" || !bytes.Equal(got, want) {
		return fmt.Errorf("wrong attachment")
	}
	if _, err = parts.NextPart(); !errors.Is(err, io.EOF) {
		return fmt.Errorf("unexpected extra part")
	}
	return nil
}

func TestHandoff(t *testing.T) {
	pdf := bytes.Repeat([]byte("%PDF-1.7\r\n.\x00\xff"), 64)
	fixture := httptest.NewTLSServer(nil)
	defer fixture.Close()
	pool := x509.NewCertPool()
	pool.AddCert(fixture.Certificate())
	for _, tc := range []struct{ stop, want string }{
		{"large greeting", "failed"},
		{"large final", "unknown"},
		{"first", "failed"},
		{"second", "failed"},
		{"reject", "failed"},
		{"lost", "unknown"},
		{"ok", "accepted"},
		{"upgrade", "accepted"},
		{"no upgrade", "failed"},
	} {
		t.Run(tc.stop, func(t *testing.T) {
			implicit := tc.stop != "large greeting" && tc.stop != "upgrade" && tc.stop != "no upgrade"
			client, server := net.Pipe()
			tr := Transport{Roots: pool, Lookup: func(context.Context, string, string) ([]netip.Addr, error) {
				return []netip.Addr{netip.MustParseAddr("8.8.8.8")}, nil
			}, Dial: func(context.Context, string, string) (net.Conn, error) { return client, nil }}
			done := make(chan struct{})
			go func() {
				defer close(done)
				defer func() { _ = server.Close() }()
				c := tls.Server(server, fixture.TLS.Clone())
				reader := textproto.NewReader(bufio.NewReader(c))
				if tc.stop == "large greeting" {
					if _, err := fmt.Fprintf(server, "220 %s\r\n", strings.Repeat("x", 1<<20)); err == nil {
						t.Error("read the entire greeting")
					}
					return
				}
				if implicit {
					_, _ = fmt.Fprint(c, "220 ready\r\n")
				} else {
					plain := textproto.NewReader(bufio.NewReader(server))
					_, _ = fmt.Fprint(server, "220 ready\r\n")
					if hello, err := plain.ReadLine(); err != nil || !strings.HasPrefix(hello, "EHLO ") {
						t.Error("expected EHLO")
						return
					}
					if tc.stop == "no upgrade" {
						_, _ = fmt.Fprint(server, "250-local\r\n250 AUTH PLAIN\r\n")
						if _, err := plain.ReadLine(); err == nil {
							t.Error("client continued without TLS")
						}
						return
					}
					_, _ = fmt.Fprint(server, "250-local\r\n250 STARTTLS\r\n")
					if cmd, err := plain.ReadLine(); err != nil || cmd != "STARTTLS" {
						t.Error("expected STARTTLS")
						return
					}
					_, _ = fmt.Fprint(server, "220 ready\r\n")
				}
				for i, verb := range []string{"EHLO", "AUTH PLAIN", "MAIL FROM", "RCPT TO:<to@example.org>", "RCPT TO:<copy@example.org>", "DATA"} {
					line, err := reader.ReadLine()
					if err != nil || !strings.HasPrefix(line, verb) {
						t.Errorf("command %d", i)
						return
					}
					switch {
					case i == 0:
						_, _ = fmt.Fprint(c, "250-local\r\n250 AUTH PLAIN\r\n")
					case i == 1:
						_, _ = fmt.Fprint(c, "235 ok\r\n")
					case i == 3 && tc.stop == "first" || i == 4 && tc.stop == "second":
						_, _ = fmt.Fprint(c, "550 no\r\n")
						return
					case i == 5:
						_, _ = fmt.Fprint(c, "354 go\r\n")
					default:
						_, _ = fmt.Fprint(c, "250 ok\r\n")
					}
				}
				data, err := reader.ReadDotBytes()
				if err != nil || strings.Contains(string(data), "copy@example.org") || checkAttachment(data, pdf) != nil {
					t.Error("wrong MIME message")
				}
				if tc.stop == "large final" {
					if _, err := fmt.Fprintf(c, "250 %s\r\n", strings.Repeat("x", 1<<20)); err == nil {
						t.Error("read the entire final reply")
					}
					return
				}
				if tc.stop == "lost" {
					return
				}
				if tc.stop == "reject" {
					_, _ = fmt.Fprint(c, "550 no\r\n")
					return
				}
				_, _ = fmt.Fprint(c, "250 accepted\r\n")
			}()
			state, reason := tr.Send(t.Context(), Relay{Host: "example.com", Implicit: implicit, Sender: "sender@example.org", BCC: "copy@example.org"}, Message{To: "to@example.org", PDF: pdf, Filename: "a.pdf"})
			<-done
			if state != tc.want || tc.stop == "no upgrade" && reason != "tls" {
				t.Error(state, reason)
			}
		})
	}
}

func TestLongHeaders(t *testing.T) {
	name := strings.Repeat("ü", 200)
	data := encode(Relay{Name: name, Sender: "sender@example.org"}, Message{Subject: name, To: "to@example.org"})
	for line := range bytes.SplitSeq(data, []byte("\r\n")) {
		if len(line) > 998 {
			t.Fatalf("line has %d bytes", len(line))
		}
	}
	msg, err := mail.ReadMessage(bytes.NewReader(data))
	if err != nil {
		t.Fatal(err)
	}
	subject, err := new(mime.WordDecoder).DecodeHeader(msg.Header.Get("Subject"))
	if err != nil || subject != name {
		t.Fatal("wrong decoded subject")
	}
	from, err := mail.ParseAddress(msg.Header.Get("From"))
	if err != nil || from.Name != name {
		t.Fatal("wrong decoded sender")
	}
}

func TestPrivateOperatorRelay(t *testing.T) {
	tr := Transport{
		Lookup: func(context.Context, string, string) ([]netip.Addr, error) {
			return []netip.Addr{netip.MustParseAddr("10.0.0.1")}, nil
		},
		Dial: func(context.Context, string, string) (net.Conn, error) { return nil, io.EOF },
	}
	if _, reason := tr.connect(t.Context(), Relay{}); reason != "dns" {
		t.Fatal(reason)
	}
	tr.OperatorRelay = true
	if _, reason := tr.connect(t.Context(), Relay{}); reason != "connection" {
		t.Fatal(reason)
	}
}
