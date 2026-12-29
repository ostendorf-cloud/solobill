// SPDX-License-Identifier: Elastic-2.0

package config

import (
	"net/mail"
	"strconv"
	"strings"

	"github.com/ostendorf-cloud/solobill/internal/submission"
)

// SMTP is the operator's relay for account messages.
type SMTP struct {
	Relay submission.Relay
}

// Enabled reports whether the operator configured a relay.
func (s SMTP) Enabled() bool { return s.Relay.Host != "" }

func (r *reader) smtp() SMTP {
	host := r.value("SMTP_HOST")
	if host == "" {
		for _, name := range []string{"SMTP_PORT", "SMTP_TLS", "SMTP_USERNAME", "SMTP_PASSWORD", "SMTP_PASSWORD_FILE", "SMTP_FROM"} {
			if r.value(name) != "" {
				r.fail(name, "requires SOLOBILL_SMTP_HOST")
			}
		}
		return SMTP{}
	}
	relay := submission.Relay{Host: host, Port: 587, Username: r.required("SMTP_USERNAME"), Password: r.secret("SMTP_PASSWORD")}
	if strings.ContainsAny(host, " /\t\r\n") {
		r.fail("SMTP_HOST", "expected a host name or IP address")
	}
	if raw := r.value("SMTP_PORT"); raw != "" {
		port, err := strconv.ParseUint(raw, 10, 16)
		if err != nil || port == 0 {
			r.fail("SMTP_PORT", "expected a port from 1 to 65535")
		}
		relay.Port = int32(port)
	}
	switch r.value("SMTP_TLS") {
	case "", "starttls":
	case "tls":
		relay.Implicit = true
	default:
		r.fail("SMTP_TLS", "expected starttls or tls")
	}
	from := r.required("SMTP_FROM")
	address, err := mail.ParseAddress(from)
	if err != nil || strings.ContainsAny(from, "\r\n") || !submission.Mailbox(address.Address) {
		r.fail("SMTP_FROM", "expected one sender address")
	} else {
		relay.Sender, relay.Name = address.Address, address.Name
		if relay.Name == "" {
			relay.Name = "Solobill"
		}
	}
	return SMTP{Relay: relay}
}
