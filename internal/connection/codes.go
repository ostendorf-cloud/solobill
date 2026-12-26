// SPDX-License-Identifier: Elastic-2.0

package connection

// The codes of a failed sync.
const (
	// CodeExpired and CodeRevoked also change the state of the connection.
	CodeExpired = "consent_expired"
	CodeRevoked = "consent_revoked"
	// CodeRenewed ends a sync whose session or assignment was replaced.
	CodeRenewed     = "consent_renewed"
	CodeRateLimited = "bank_rate_limited"
	CodeUnavailable = "bank_unavailable"
	// CodeUnreadable is what the bank sent and cannot be stored.
	CodeUnreadable = "bank_data_unreadable"
	// CodeApplication is an application whose key cannot be used.
	CodeApplication = "application_unreadable"
	CodeInternal    = "internal"
)
