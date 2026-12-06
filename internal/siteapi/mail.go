// Copyright 2026 Simon Ostendorf
// SPDX-License-Identifier: Elastic-2.0

package siteapi

import (
	"fmt"
	"strings"
	"time"

	"github.com/ostendorf-cloud/govue/optin"
)

// NewConfirmationMail returns the function optin calls to build the one mail
// an unconfirmed address receives. It asks for the confirmation and holds no
// advertising: the text names no product feature, price or offer. Both links
// are in the body, as optin requires. The language is a hint of the form:
// English for a tag that starts with "en", formal German otherwise.
//
// The mail names the time left until the link expires, measured with now, not
// the full life of an entry. A repeated request keeps the creation time of the
// first one, so its link can expire sooner than a fresh one.
func NewConfirmationMail(now func() time.Time) func(optin.ConfirmationData) optin.Content {
	return func(d optin.ConfirmationData) optin.Content {
		return confirmationMail(d, now())
	}
}

func confirmationMail(d optin.ConfirmationData, now time.Time) optin.Content {
	hours := wholeHoursLeft(d.Expires, now)

	if strings.HasPrefix(d.Language, "en") {
		return optin.Content{
			Subject: "Please confirm your address",
			Body: fmt.Sprintf(`Hello,

someone entered this address on solobill.de to be told when solobill launches.

To confirm it, open this link %s:

%s

If you did not ask for this, do nothing. The request is deleted when the link
expires and you get no further mail. To delete it now, open this link:

%s
`, windowEN(hours), d.ConfirmURL, d.UnsubscribeURL),
		}
	}

	return optin.Content{
		Subject: "Bitte bestätigen Sie Ihre Adresse",
		Body: fmt.Sprintf(`Guten Tag,

jemand hat diese Adresse auf solobill.de eingetragen, um über den Start von solobill informiert zu werden.

Zur Bestätigung öffnen Sie bitte %s diesen Link:

%s

Wenn Sie das nicht veranlasst haben, tun Sie nichts. Die Anfrage wird gelöscht, sobald der Link abläuft,
und Sie erhalten keine weitere E-Mail. Um sie sofort zu löschen, öffnen Sie diesen Link:

%s
`, windowDE(hours), d.ConfirmURL, d.UnsubscribeURL),
	}
}

// wholeHoursLeft is the time from now to expires in whole hours, rounded
// down. It is zero for less than one hour, and for an expiry in the past or
// the zero time, so the mail never promises more time than the link has.
func wholeHoursLeft(expires, now time.Time) int {
	left := expires.Sub(now)
	if left < time.Hour {
		return 0
	}

	return int(left / time.Hour)
}

func windowEN(hours int) string {
	switch hours {
	case 0:
		return "in less than one hour"
	case 1:
		return "within one hour"
	default:
		return fmt.Sprintf("within %d hours", hours)
	}
}

func windowDE(hours int) string {
	switch hours {
	case 0:
		return "in weniger als einer Stunde"
	case 1:
		return "innerhalb einer Stunde"
	default:
		return fmt.Sprintf("innerhalb von %d Stunden", hours)
	}
}
