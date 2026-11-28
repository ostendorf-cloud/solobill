package siteapi

import (
	"fmt"
	"strings"

	"github.com/ostendorf-cloud/govue/optin"
)

// ConfirmationMail builds the one mail an unconfirmed address receives. It
// asks for the confirmation and holds no advertising: the text names no
// product feature, price or offer. Both links are in the body, as optin
// requires. The language is a hint of the form: English for a tag that
// starts with "en", formal German otherwise.
func ConfirmationMail(d optin.ConfirmationData) optin.Content {
	hours := int(optin.DefaultPendingTTL.Hours())

	if strings.HasPrefix(d.Language, "en") {
		return optin.Content{
			Subject: "Please confirm your address",
			Body: fmt.Sprintf(`Hello,

someone entered this address on solobill.de to be told when solobill launches.

To confirm it, open this link within %d hours:

%s

If you did not ask for this, do nothing. The request is deleted after %d hours
and you get no further mail. To delete it now, open this link:

%s
`, hours, d.ConfirmURL, hours, d.UnsubscribeURL),
		}
	}

	return optin.Content{
		Subject: "Bitte bestätigen Sie Ihre Adresse",
		Body: fmt.Sprintf(`Guten Tag,

jemand hat diese Adresse auf solobill.de eingetragen, um über den Start von solobill informiert zu werden.

Zur Bestätigung öffnen Sie bitte innerhalb von %d Stunden diesen Link:

%s

Wenn Sie das nicht veranlasst haben, tun Sie nichts. Die Anfrage wird nach %d Stunden gelöscht,
und Sie erhalten keine weitere E-Mail. Um sie sofort zu löschen, öffnen Sie diesen Link:

%s
`, hours, d.ConfirmURL, hours, d.UnsubscribeURL),
	}
}
