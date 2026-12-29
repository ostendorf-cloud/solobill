// SPDX-License-Identifier: Elastic-2.0

// Package submission sends a single message through an authenticated TLS relay.
package submission

import (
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
	"net/mail"
	"net/netip"
	"net/smtp"
	"net/textproto"
	"strconv"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/ostendorf-cloud/solobill/internal/secret"
)

// Relay holds credentials and the sender envelope for one handoff.
type Relay struct {
	Host, Username, Sender, Name, Reply, BCC string
	Port                                     int32
	Implicit                                 bool
	Password                                 secret.String
}

// Message carries plain text and an optional PDF.
type Message struct {
	To, Subject, Body, Filename string
	PDF                         []byte
}

// Transport validates relay destinations before opening a TLS session.
type Transport struct {
	// OperatorRelay allows the private address of a relay chosen by the operator.
	OperatorRelay bool
	Lookup        func(context.Context, string, string) ([]netip.Addr, error)
	Dial          func(context.Context, string, string) (net.Conn, error)
	Roots         *x509.CertPool
}

// Mailbox accepts one bare ASCII address.
func Mailbox(s string) bool {
	if len(s) > 254 || strings.ContainsAny(s, "\r\n<>") || strings.IndexFunc(s, func(r rune) bool { return r > 126 || r < 33 }) >= 0 {
		return false
	}
	a, err := mail.ParseAddress(s)
	return err == nil && a.Address == s
}

func public(ip netip.Addr) bool {
	ip = ip.Unmap()
	if !ip.IsGlobalUnicast() || ip.IsPrivate() || ip.IsLoopback() || ip.Zone() != "" {
		return false
	}
	if ip.Is6() && !netip.MustParsePrefix("2000::/3").Contains(ip) {
		return false
	}
	for _, cidr := range []string{"0.0.0.0/8", "100.64.0.0/10", "192.0.0.0/24", "192.0.2.0/24", "192.88.99.0/24", "198.18.0.0/15", "198.51.100.0/24", "203.0.113.0/24", "240.0.0.0/4", "168.63.129.16/32", "2001::/23", "2001:db8::/32", "2002::/16", "3fff::/20"} {
		if netip.MustParsePrefix(cidr).Contains(ip) {
			return false
		}
	}
	return true
}

func (t Transport) connect(ctx context.Context, r Relay) (net.Conn, string) {
	lookup := t.Lookup
	if lookup == nil {
		lookup = net.DefaultResolver.LookupNetIP
	}
	ips, err := lookup(ctx, "ip", r.Host)
	if err != nil || len(ips) == 0 {
		return nil, "dns"
	}
	for _, ip := range ips {
		if !public(ip) && (!t.OperatorRelay || !ip.Unmap().IsPrivate()) {
			return nil, "dns"
		}
	}
	dial := t.Dial
	if dial == nil {
		dial = (&net.Dialer{Timeout: 5 * time.Second}).DialContext
	}
	for _, ip := range ips {
		conn, err := dial(ctx, "tcp", net.JoinHostPort(ip.String(), strconv.Itoa(int(r.Port))))
		if err == nil {
			return conn, ""
		}
	}
	return nil, "connection"
}

// Limit all incoming bytes for one handoff, including the TLS handshake.
type limitedConn struct {
	net.Conn
	reader io.Reader
}

func (c limitedConn) Read(p []byte) (int, error) {
	return c.reader.Read(p)
}

// Send returns a state and a safe failure category. Never expose the server's reply.
func (t Transport) Send(ctx context.Context, r Relay, m Message) (string, string) {
	if !Mailbox(r.Sender) || !Mailbox(m.To) || r.BCC != "" && !Mailbox(r.BCC) || r.Reply != "" && !Mailbox(r.Reply) || strings.ContainsAny(m.Subject+r.Name, "\r\n") {
		return "failed", "refused"
	}
	ctx, cancel := context.WithTimeout(ctx, 25*time.Second)
	defer cancel()
	conn, reason := t.connect(ctx, r)
	if conn == nil {
		return "failed", reason
	}
	defer func() { _ = conn.Close() }()
	stop := context.AfterFunc(ctx, func() { _ = conn.Close() })
	defer stop()
	end, _ := ctx.Deadline()
	if conn.SetDeadline(end) != nil {
		return "failed", "connection"
	}
	config := &tls.Config{ServerName: r.Host, RootCAs: t.Roots, MinVersion: tls.VersionTLS12}
	limit := &io.LimitedReader{R: conn, N: 1 << 20}
	var stream net.Conn = limitedConn{Conn: conn, reader: limit}
	if r.Implicit {
		encrypted := tls.Client(stream, config)
		if encrypted.HandshakeContext(ctx) != nil {
			return "failed", "tls"
		}
		stream = encrypted
	}
	c, err := smtp.NewClient(stream, r.Host)
	if err != nil {
		return "failed", "connection"
	}
	if !r.Implicit {
		if ok, _ := c.Extension("STARTTLS"); !ok || c.StartTLS(config) != nil {
			return "failed", "tls"
		}
	}
	if c.Auth(smtp.PlainAuth("", r.Username, r.Password.Reveal(), r.Host)) != nil {
		return "failed", "authentication"
	}
	if c.Mail(r.Sender) != nil || c.Rcpt(m.To) != nil || r.BCC != "" && r.BCC != m.To && c.Rcpt(r.BCC) != nil {
		return "failed", "refused"
	}
	w, err := c.Data()
	if err != nil || limit.N == 0 {
		return "failed", "refused"
	}
	if _, err = w.Write(encode(r, m)); err != nil {
		return "failed", "connection"
	}
	err = w.Close()
	// A partial line at EOF can still parse as a valid SMTP reply.
	if limit.N == 0 {
		return "unknown", "connection"
	}
	if err != nil {
		var reply *textproto.Error
		if errors.As(err, &reply) && reply.Code >= 400 && reply.Code < 600 {
			return "failed", "refused"
		}
		return "unknown", "connection"
	}
	return "accepted", ""
}

func encoded(w io.Writer, data []byte) {
	for len(data) > 0 {
		n := min(len(data), 57)
		_, _ = fmt.Fprintf(w, "%s\r\n", base64.StdEncoding.EncodeToString(data[:n]))
		data = data[n:]
	}
}

// Fold only between complete encoded words. Unfolding preserves their decoded text.
func foldWords(value string) string {
	if !strings.HasPrefix(value, "=?") {
		return value
	}
	return strings.ReplaceAll(value, "?= =?", "?=\r\n =?")
}

func encode(r Relay, m Message) []byte {
	var b bytes.Buffer
	from := mail.Address{Name: r.Name, Address: r.Sender}
	fmt.Fprintf(&b, "From: %s\r\nTo: %s\r\nSubject: %s\r\nDate: %s\r\nMessage-ID: <%s@%s>\r\nMIME-Version: 1.0\r\n", foldWords(from.String()), m.To, foldWords(mime.QEncoding.Encode("utf-8", m.Subject)), time.Now().UTC().Format(time.RFC1123Z), uuid.NewString(), strings.Split(r.Sender, "@")[1])
	if r.Reply != "" {
		fmt.Fprintf(&b, "Reply-To: %s\r\n", r.Reply)
	}
	parts := multipart.NewWriter(&b)
	fmt.Fprintf(&b, "Content-Type: multipart/mixed; boundary=%q\r\n\r\n", parts.Boundary())
	text, _ := parts.CreatePart(textproto.MIMEHeader{"Content-Type": {"text/plain; charset=utf-8"}, "Content-Transfer-Encoding": {"base64"}})
	encoded(text, []byte(m.Body))
	if m.PDF != nil {
		pdf, _ := parts.CreatePart(textproto.MIMEHeader{"Content-Type": {"application/pdf"}, "Content-Disposition": {mime.FormatMediaType("attachment", map[string]string{"filename": m.Filename})}, "Content-Transfer-Encoding": {"base64"}})
		encoded(pdf, m.PDF)
	}
	_ = parts.Close()
	return b.Bytes()
}
