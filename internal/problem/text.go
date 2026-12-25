// SPDX-License-Identifier: Elastic-2.0

package problem

import (
	"fmt"
	"strings"
	"unicode/utf8"
)

// Text refuses a value that is no text or longer than limit characters.
func Text(field, value string, limit int) error {
	if !utf8.ValidString(value) || strings.ContainsRune(value, 0) {
		return Invalid(field, "not a text")
	}
	if utf8.RuneCountInString(value) > limit {
		return Invalid(field, fmt.Sprintf("at most %d characters", limit))
	}
	return nil
}
