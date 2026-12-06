// Copyright 2026 Simon Ostendorf
// SPDX-License-Identifier: Elastic-2.0

package mailbox

import (
	"bufio"
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/base64"
	"fmt"
	"math/big"
	"net"
	"strings"
	"sync"
	"testing"
	"time"
)

// newCert returns a certificate for the given DNS names, and for the
// loopback address when loopback is true, and a pool that trusts it.
func newCert(t *testing.T, loopback bool, dnsNames ...string) (tls.Certificate, *x509.CertPool) {
	t.Helper()

	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	tmpl := &x509.Certificate{
		SerialNumber: big.NewInt(1),
		Subject:      pkix.Name{CommonName: "test"},
		NotBefore:    time.Now().Add(-time.Hour),
		NotAfter:     time.Now().Add(time.Hour),
		KeyUsage:     x509.KeyUsageDigitalSignature,
		ExtKeyUsage:  []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth},
		DNSNames:     dnsNames,
	}
	if loopback {
		tmpl.IPAddresses = []net.IP{net.IPv4(127, 0, 0, 1)}
	}
	der, err := x509.CreateCertificate(rand.Reader, tmpl, tmpl, &key.PublicKey, key)
	if err != nil {
		t.Fatal(err)
	}
	cert, err := x509.ParseCertificate(der)
	if err != nil {
		t.Fatal(err)
	}
	pool := x509.NewCertPool()
	pool.AddCert(cert)

	return tls.Certificate{Certificate: [][]byte{der}, PrivateKey: key}, pool
}

// fakeServer is a TCP server whose connection handler is a function.
type fakeServer struct {
	ln   net.Listener
	mu   sync.Mutex
	hits int
	// sawClearAuth is set when a login arrived before TLS.
	sawClearAuth bool
}

func startFake(t *testing.T, handle func(s *fakeServer, c net.Conn)) *fakeServer {
	t.Helper()

	var lc net.ListenConfig
	ln, err := lc.Listen(context.Background(), "tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	s := &fakeServer{ln: ln}
	t.Cleanup(func() { _ = ln.Close() })
	go func() {
		for {
			c, err := ln.Accept()
			if err != nil {
				return
			}
			s.mu.Lock()
			s.hits++
			s.mu.Unlock()
			go func() {
				defer func() { _ = c.Close() }()
				_ = c.SetDeadline(time.Now().Add(10 * time.Second))
				handle(s, c)
			}()
		}
	}()

	return s
}

func (s *fakeServer) port() int {
	addr, ok := s.ln.Addr().(*net.TCPAddr)
	if !ok {
		panic("fake server does not listen on TCP")
	}

	return addr.Port
}

func (s *fakeServer) connections() int {
	s.mu.Lock()
	defer s.mu.Unlock()

	return s.hits
}

func (s *fakeServer) markClearAuth() {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.sawClearAuth = true
}

func (s *fakeServer) clearAuth() bool {
	s.mu.Lock()
	defer s.mu.Unlock()

	return s.sawClearAuth
}

const (
	fakeUser = "mailbox-user"
	fakePass = "fake placeholder secret"
)

// imapBehaviour describes the fake IMAP server.
type imapBehaviour struct {
	cert     tls.Certificate
	implicit bool
	// startTLS offers STARTTLS before TLS.
	startTLS bool
	// caps are the capabilities after TLS, without STARTTLS.
	caps    string
	folders []string
}

func writeLine(c net.Conn, format string, args ...any) {
	_, _ = fmt.Fprintf(c, format+"\r\n", args...)
}

func imapHandler(b imapBehaviour) func(*fakeServer, net.Conn) {
	return func(s *fakeServer, c net.Conn) {
		secure := false
		if b.implicit {
			c = tls.Server(c, &tls.Config{Certificates: []tls.Certificate{b.cert}, MinVersion: tls.VersionTLS12})
			secure = true
		}
		r := bufio.NewReader(c)
		writeLine(c, "* OK fake imap ready")
		for {
			line, err := r.ReadString('\n')
			if err != nil {
				return
			}
			line = strings.TrimRight(line, "\r\n")
			tag, rest, _ := strings.Cut(line, " ")
			cmd, args, _ := strings.Cut(rest, " ")
			switch strings.ToUpper(cmd) {
			case "CAPABILITY":
				caps := b.caps
				if !secure && b.startTLS {
					caps += " STARTTLS"
				}
				writeLine(c, "* CAPABILITY IMAP4rev1 %s", caps)
				writeLine(c, "%s OK done", tag)
			case "STARTTLS":
				writeLine(c, "%s OK begin tls", tag)
				c = tls.Server(c, &tls.Config{Certificates: []tls.Certificate{b.cert}, MinVersion: tls.VersionTLS12})
				r = bufio.NewReader(c)
				secure = true
			case "AUTHENTICATE":
				if !secure {
					s.markClearAuth()
				}
				_, token, _ := strings.Cut(args, " ")
				if token == "" {
					writeLine(c, "+ ")
					token, _ = r.ReadString('\n')
					token = strings.TrimSpace(token)
				}
				raw, _ := base64.StdEncoding.DecodeString(token)
				parts := strings.Split(string(raw), "\x00")
				if len(parts) == 3 && parts[1] == fakeUser && parts[2] == fakePass {
					writeLine(c, "%s OK authenticated", tag)
				} else {
					writeLine(c, "%s NO [AUTHENTICATIONFAILED] rejected for %s", tag, parts[len(parts)-1])
				}
			case "LOGIN":
				if !secure {
					s.markClearAuth()
				}
				if args == fmt.Sprintf("%q %q", fakeUser, fakePass) {
					writeLine(c, "%s OK logged in", tag)
				} else {
					writeLine(c, "%s NO login failed", tag)
				}
			case "EXAMINE":
				name := strings.Trim(args, `"`)
				found := false
				for _, f := range b.folders {
					found = found || f == name
				}
				if found {
					writeLine(c, "* 3 EXISTS")
					writeLine(c, "%s OK [READ-ONLY] examined", tag)
				} else {
					writeLine(c, "%s NO no such folder", tag)
				}
			case "LOGOUT":
				writeLine(c, "* BYE")
				writeLine(c, "%s OK bye", tag)

				return
			default:
				writeLine(c, "%s BAD unknown", tag)
			}
		}
	}
}

// smtpBehaviour describes the fake SMTP server.
type smtpBehaviour struct {
	cert     tls.Certificate
	implicit bool
	// startTLS offers STARTTLS before TLS.
	startTLS bool
	// auth is the AUTH line after TLS, for example "PLAIN LOGIN". Empty
	// offers no AUTH at all.
	auth string
	// greeting replaces the greeting line, for example "554 reply text".
	greeting string
	// ehlo replaces the answer to EHLO with one line, for example "501 reply text".
	ehlo string
}

func smtpHandler(b smtpBehaviour) func(*fakeServer, net.Conn) {
	return func(s *fakeServer, c net.Conn) {
		secure := false
		if b.implicit {
			c = tls.Server(c, &tls.Config{Certificates: []tls.Certificate{b.cert}, MinVersion: tls.VersionTLS12})
			secure = true
		}
		r := bufio.NewReader(c)
		greeting := "220 fake smtp ready"
		if b.greeting != "" {
			greeting = b.greeting
		}
		writeLine(c, "%s", greeting)
		for {
			line, err := r.ReadString('\n')
			if err != nil {
				return
			}
			line = strings.TrimRight(line, "\r\n")
			cmd, args, _ := strings.Cut(line, " ")
			switch strings.ToUpper(cmd) {
			case "EHLO":
				if b.ehlo != "" {
					writeLine(c, "%s", b.ehlo)

					continue
				}
				writeLine(c, "250-fake")
				if !secure && b.startTLS {
					writeLine(c, "250-STARTTLS")
				}
				if secure && b.auth != "" {
					writeLine(c, "250-AUTH %s", b.auth)
				}
				writeLine(c, "250 8BITMIME")
			case "STARTTLS":
				writeLine(c, "220 go ahead")
				c = tls.Server(c, &tls.Config{Certificates: []tls.Certificate{b.cert}, MinVersion: tls.VersionTLS12})
				r = bufio.NewReader(c)
				secure = true
			case "AUTH":
				if !secure {
					s.markClearAuth()
				}
				mech, token, _ := strings.Cut(args, " ")
				user, pass := "", ""
				switch strings.ToUpper(mech) {
				case "PLAIN":
					if token == "" {
						writeLine(c, "334 ")
						token, _ = r.ReadString('\n')
						token = strings.TrimSpace(token)
					}
					raw, _ := base64.StdEncoding.DecodeString(token)
					if parts := strings.Split(string(raw), "\x00"); len(parts) == 3 {
						user, pass = parts[1], parts[2]
					}
				case "LOGIN":
					writeLine(c, "334 %s", base64.StdEncoding.EncodeToString([]byte("Username:")))
					u, _ := r.ReadString('\n')
					writeLine(c, "334 %s", base64.StdEncoding.EncodeToString([]byte("Password:")))
					p, _ := r.ReadString('\n')
					ub, _ := base64.StdEncoding.DecodeString(strings.TrimSpace(u))
					pb, _ := base64.StdEncoding.DecodeString(strings.TrimSpace(p))
					user, pass = string(ub), string(pb)
				}
				if user == fakeUser && pass == fakePass {
					writeLine(c, "235 2.7.0 authenticated")
				} else {
					writeLine(c, "535 5.7.8 rejected for %s", pass)
				}
			case "QUIT":
				writeLine(c, "221 bye")

				return
			default:
				writeLine(c, "502 not implemented")
			}
		}
	}
}
