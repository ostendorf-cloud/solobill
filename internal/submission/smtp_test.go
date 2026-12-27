// SPDX-License-Identifier: Elastic-2.0

package submission

import (
	"bufio"
	"context"
	"crypto/tls"
	"crypto/x509"
	"fmt"
	"net"
	"net/http/httptest"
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

func TestHandoff(t *testing.T) {
	fixture := httptest.NewTLSServer(nil)
	defer fixture.Close()
	pool := x509.NewCertPool()
	pool.AddCert(fixture.Certificate())
	for _, tc := range []struct{ stop, want string }{
		{"first", "failed"}, {"second", "failed"}, {"reject", "failed"}, {"lost", "unknown"}, {"ok", "accepted"},
	} {
		t.Run(tc.stop, func(t *testing.T) {
			client, server := net.Pipe()
			tr := Transport{roots: pool, lookup: func(context.Context, string, string) ([]netip.Addr, error) {
				return []netip.Addr{netip.MustParseAddr("8.8.8.8")}, nil
			}, dial: func(context.Context, string, string) (net.Conn, error) { return client, nil }}
			done := make(chan struct{})
			go func() {
				defer close(done)
				defer func() { _ = server.Close() }()
				c := tls.Server(server, fixture.TLS.Clone())
				reader := textproto.NewReader(bufio.NewReader(c))
				_, _ = fmt.Fprint(c, "220 ready\r\n")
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
				if err != nil || strings.Contains(string(data), "copy@example.org") || !strings.Contains(string(data), "cGRm") {
					t.Error("wrong MIME message")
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
			state, reason := tr.Send(t.Context(), Relay{Host: "example.com", Implicit: true, Sender: "sender@example.org", BCC: "copy@example.org"}, Message{To: "to@example.org", PDF: []byte("pdf"), Filename: "a.pdf"})
			<-done
			if state != tc.want {
				t.Error(state, reason)
			}
		})
	}
}
