// SPDX-License-Identifier: Elastic-2.0

package main

import (
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/ostendorf-cloud/solobill/internal/bankstub"
)

func TestHealthcheck(t *testing.T) {
	t.Parallel()

	server := httptest.NewServer(bankstub.New(bankstub.Options{}))
	t.Cleanup(server.Close)

	if err := healthcheck(t.Context(), strings.TrimPrefix(server.URL, "http://")); err != nil {
		t.Fatal(err)
	}
	if err := run(t.Context(), []string{"nonsense"}); err == nil {
		t.Fatal("an unknown command passed")
	}
}
