// SPDX-License-Identifier: Elastic-2.0

package httpserver_test

import (
	"net/http"
	"testing"

	"github.com/google/uuid"

	"github.com/ostendorf-cloud/solobill/internal/api/gen"
	"github.com/ostendorf-cloud/solobill/internal/httpserver"
	"github.com/ostendorf-cloud/solobill/internal/push"
	"github.com/ostendorf-cloud/solobill/internal/push/pushtest"
	"github.com/ostendorf-cloud/solobill/internal/secret"
)

func device(browser *pushtest.Server, endpoint string) object {
	return object{"endpoint": endpoint, "keys": object{"p256dh": browser.P256dh(), "auth": browser.Auth()}, "locale": "de-DE"}
}

func TestPushWhileItIsOff(t *testing.T) {
	t.Parallel()
	p := newFixture(t).person(ada)
	browser := pushtest.New(t)
	w := p.do(http.MethodGet, "/v1/push/config", nil)
	if w.Code != http.StatusOK || w.Body.String() != "{\"public_key\":null}\n" {
		t.Errorf("config = %d %q", w.Code, w.Body)
	}
	refused(p, http.MethodPost, "/v1/push/subscriptions", device(browser, "https://push.example.com/1"), http.StatusConflict, gen.ProblemCode("push_off"))
}

func TestPushSubscriptions(t *testing.T) {
	t.Parallel()
	public, private := pushtest.Keys(t)
	browser := pushtest.New(t)
	f := newFixture(t, func(o *httpserver.Options) {
		o.Push = push.New(push.Options{Pool: o.Pool, PublicKey: public, PrivateKey: secret.String(private), Subject: "mailto:a@example.com"})
	})
	first, other := f.person(ada), f.person(bob)
	if got := call[gen.PushConfig](first, http.MethodGet, "/v1/push/config", nil, http.StatusOK); got.PublicKey == nil || *got.PublicKey != public {
		t.Errorf("config = %+v", got)
	}

	const path = "/v1/push/subscriptions"
	refused(first, http.MethodPost, path, device(browser, "http://push.example.com/1"), http.StatusBadRequest, gen.ProblemCode("invalid_request"))
	bad := device(browser, "https://push.example.com/1")
	bad["keys"] = object{"p256dh": "x", "auth": "y"}
	refused(first, http.MethodPost, path, bad, http.StatusBadRequest, gen.ProblemCode("invalid_request"))

	add := func(endpoint string) uuid.UUID {
		return call[gen.PushSubscription](first, http.MethodPost, path, device(browser, endpoint), http.StatusCreated).Id
	}
	id := add("https://push.example.com/1")
	if again := add("https://push.example.com/1"); again != id {
		t.Errorf("the same endpoint gives %s and %s", id, again)
	}
	refused(other, http.MethodDelete, path+"/"+id.String(), nil, http.StatusNotFound, gen.ProblemCode("not_found"))
	if w := first.do(http.MethodDelete, path+"/"+id.String(), nil); w.Code != http.StatusNoContent {
		t.Errorf("delete = %d %s", w.Code, w.Body)
	}
	refused(first, http.MethodDelete, path+"/"+id.String(), nil, http.StatusNotFound, gen.ProblemCode("not_found"))
}
