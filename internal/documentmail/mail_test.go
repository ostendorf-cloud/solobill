// SPDX-License-Identifier: Elastic-2.0

package documentmail

import (
	"bytes"
	"testing"

	"github.com/google/uuid"

	"github.com/ostendorf-cloud/solobill/internal/api/gen"
	"github.com/ostendorf-cloud/solobill/internal/db/sqlcgen"
	"github.com/ostendorf-cloud/solobill/internal/docpayload"
	"github.com/ostendorf-cloud/solobill/internal/seal"
)

func TestAmount(t *testing.T) {
	for _, tc := range []struct {
		lang  string
		cents int64
		want  string
	}{
		{"de-DE", 123456, "1.234,56 EUR"},
		{"en-US", 123456, "1,234.56 EUR"},
		{"de-DE", -123456, "-1.234,56 EUR"},
		{"en-US", -123456, "-1,234.56 EUR"},
	} {
		var p docpayload.FrozenPayloadV3
		p.Language = tc.lang
		p.Totals.GrandTotalCents = tc.cents
		got, err := render(gen.MailTemplate{Subject: "Amount", Body: "{amount}"}, "invoice", p)
		if err != nil || got.Body != tc.want {
			t.Errorf("%v: %s %v", tc, got.Body, err)
		}
	}
}

func TestRelayBinding(t *testing.T) {
	c, err := seal.New(bytes.Repeat([]byte{7}, seal.KeySize))
	if err != nil {
		t.Fatal(err)
	}
	s := Service{Cipher: c}
	row := sqlcgen.MailSetting{BusinessID: uuid.New(), ID: uuid.New()}
	row.SealedPassword, row.KeyID, err = c.Seal("fixture", binding(row.BusinessID, row.ID))
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := s.relay(row); !ok {
		t.Fatal("cannot read original")
	}
	other := row
	other.ID = uuid.New()
	if _, ok := s.relay(other); ok {
		t.Fatal("wrong row")
	}
	other = row
	other.BusinessID = uuid.New()
	if _, ok := s.relay(other); ok {
		t.Fatal("wrong business")
	}
}
