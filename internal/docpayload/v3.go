// SPDX-License-Identifier: Elastic-2.0

package docpayload

// Version3 identifies documents issued with the new print fields.
const Version3 = 3

// FrozenPayloadV3 adds print fields and the settlement made at issue.
type FrozenPayloadV3 struct {
	FrozenPayloadV2
	Subject     string          `json:"subject,omitempty"`
	SellerOwner string          `json:"seller_owner,omitempty"`
	Cash        *CashSettlement `json:"cash,omitempty"`
}

// CashSettlement records the facts at issue, before any subsequent reversal.
type CashSettlement struct {
	PaidCents   int64  `json:"paid_cents"`
	PaymentDate string `json:"payment_date"`
	AccountID   string `json:"account_id,omitempty"`
}
