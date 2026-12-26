// SPDX-License-Identifier: Elastic-2.0

package enablebanking

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"strings"

	eb "github.com/ostendorf-cloud/enablebanking-go"
)

// mapError turns an error of the library into one of this package. The library error is never
// wrapped, since its fields can echo identifiers. Its text holds the operation, status and code.
func mapError(err error) error {
	var api *eb.APIError
	isAPI := errors.As(err, &api)

	switch {
	case errors.Is(err, eb.ErrConsentExpired):
		return fmt.Errorf("enablebanking: %w", ErrConsentExpired)
	case errors.Is(err, eb.ErrConsentRevoked):
		return fmt.Errorf("enablebanking: %w", ErrConsentRevoked)
	case errors.Is(err, eb.ErrRateLimited):
		return fmt.Errorf("enablebanking: %w", ErrRateLimited)
	case errors.Is(err, eb.ErrUnauthorized), isAPI && api.Status == http.StatusForbidden && api.Code == "":
		return fmt.Errorf("enablebanking: %w", ErrRejected)
	case errors.Is(err, context.Canceled):
		return fmt.Errorf("enablebanking: request: %w", context.Canceled)
	case errors.Is(err, context.DeadlineExceeded):
		return fmt.Errorf("enablebanking: request: %w", context.DeadlineExceeded)
	case isAPI:
		text := fmt.Sprintf("enablebanking: %s: status %d", api.Op, api.Status)
		// A code with digits is none of the API and could be an identifier.
		if api.Code != "" && strings.Trim(api.Code, "ABCDEFGHIJKLMNOPQRSTUVWXYZ_") == "" {
			text += " " + api.Code
		}

		return errors.New(text)
	default:
		return errors.New(err.Error())
	}
}
