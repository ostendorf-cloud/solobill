// SPDX-License-Identifier: Elastic-2.0

// Package gen contains the OpenAPI server types and their request decoders.
package gen

import (
	"encoding/json"
	"errors"
)

// Decode presence separately because required zero values are valid mail inputs.
func decodeMail(data []byte, target any, required ...string) error {
	var fields map[string]json.RawMessage
	if err := json.Unmarshal(data, &fields); err != nil {
		return err
	}
	for _, key := range required {
		if fields[key] == nil {
			return errors.New("missing required mail field")
		}
	}
	for key, value := range fields {
		if string(value) == "null" && key != "expected_latest_id" {
			return errors.New("unexpected null mail field")
		}
	}
	return json.Unmarshal(data, target)
}

// UnmarshalJSON distinguishes omitted relay settings from explicit empty strings.
func (m *MailSetup) UnmarshalJSON(data []byte) error {
	type setup MailSetup
	return decodeMail(data, (*setup)(m), "host", "port", "encryption", "username", "sender_name", "sender", "reply_to", "bcc")
}

// UnmarshalJSON requires the latest attempt and copy decision even on a first send.
func (m *MailSubmission) UnmarshalJSON(data []byte) error {
	type submission MailSubmission
	return decodeMail(data, (*submission)(m), "id", "recipient", "subject", "body", "expected_latest_id", "confirm_copy")
}
