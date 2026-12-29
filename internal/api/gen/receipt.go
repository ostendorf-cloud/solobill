// SPDX-License-Identifier: Elastic-2.0

package gen

import (
	"encoding/json"
	"errors"
)

// UnmarshalJSON requires an explicit null to remove an income receipt.
func (m *SetBookingReceiptJSONRequestBody) UnmarshalJSON(data []byte) error {
	var fields map[string]json.RawMessage
	if err := json.Unmarshal(data, &fields); err != nil {
		return err
	}
	if fields["receipt_id"] == nil {
		return errors.New("missing receipt_id")
	}
	return json.Unmarshal(fields["receipt_id"], &m.ReceiptId)
}
