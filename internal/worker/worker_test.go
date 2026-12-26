// SPDX-License-Identifier: Elastic-2.0

package worker

import (
	"errors"
	"fmt"
	"testing"

	"github.com/ostendorf-cloud/solobill/internal/bank"
	"github.com/ostendorf-cloud/solobill/internal/bank/enablebanking"
)

func TestClassify(t *testing.T) {
	t.Parallel()
	for name, tc := range map[string]struct {
		err         error
		code, state string
	}{
		"none":         {nil, "", ""},
		"expired":      {fmt.Errorf("%w: %w", errBank, enablebanking.ErrConsentExpired), "consent_expired", "expired"},
		"revoked":      {fmt.Errorf("%w: %w", errBank, enablebanking.ErrConsentRevoked), "consent_revoked", "revoked"},
		"rate limited": {fmt.Errorf("%w: %w", errBank, enablebanking.ErrRateLimited), "bank_rate_limited", ""},
		"bad entry":    {fmt.Errorf("%w: %w", errBank, enablebanking.ErrUnreadable), "bank_data_unreadable", ""},
		"not storable": {bank.ErrFetched, "bank_data_unreadable", ""},
		"bank down":    {fmt.Errorf("%w: status 500", errBank), "bank_unavailable", ""},
		"replaced":     {errGone, "bank_unavailable", ""},
		"other":        {errors.New("boom"), "internal", ""},
	} {
		if code, state := classify(tc.err); code != tc.code || state != tc.state {
			t.Errorf("%s: %q, %q", name, code, state)
		}
	}
}
