// SPDX-License-Identifier: Elastic-2.0

package push_test

import (
	"errors"
	"net"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/ostendorf-cloud/solobill/internal/push"
)

func TestPublicAddress(t *testing.T) {
	t.Parallel()
	for ip, want := range map[string]bool{
		"93.184.216.34": true, "2606:4700:4700::1111": true, "100.128.0.1": true,
		"127.0.0.1": false, "::1": false, "10.1.2.3": false, "192.168.0.1": false, "172.16.5.5": false,
		"169.254.169.254": false, "0.0.0.0": false, "100.64.0.1": false, "100.127.255.255": false,
		"::ffff:10.0.0.1": false, "64:ff9b::7f00:1": false, "64:ff9b::808:808": false, "64:ff9b:1::1": false,
		"2002:7f00:1::": false, "fd00::1": false, "224.0.0.1": false,
	} {
		if got := push.PublicAddress(net.ParseIP(ip)); got != want {
			t.Errorf("PublicAddress(%s) = %v, want %v", ip, got, want)
		}
	}
}

func TestSafeClientRefusesLoopbackAndRedirects(t *testing.T) {
	t.Parallel()
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusOK) }))
	t.Cleanup(server.Close)
	request, err := http.NewRequestWithContext(t.Context(), http.MethodGet, server.URL, nil)
	if err != nil {
		t.Fatal(err)
	}
	response, err := push.SafeClient().Do(request)
	if err == nil {
		_ = response.Body.Close()
		t.Fatal("the client reached a loopback address")
	}
	if err := push.SafeClient().CheckRedirect(request, nil); !errors.Is(err, http.ErrUseLastResponse) {
		t.Errorf("the client follows a redirect: %v", err)
	}
}
