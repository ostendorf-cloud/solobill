// SPDX-License-Identifier: Elastic-2.0

package invoice

import (
	"testing"

	"github.com/ostendorf-cloud/solobill/internal/audit"
)

func TestAuditedCountsNoLineAndAnEmptyListAsTheSame(t *testing.T) {
	names := audit.Names(Draft{}.audited("standard"), Draft{Lines: []Line{}}.audited("standard"))
	if len(names) != 0 {
		t.Errorf("changed fields = %v, want none", names)
	}
}
