// SPDX-License-Identifier: Elastic-2.0

package httpserver

import (
	"errors"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/ostendorf-cloud/solobill/internal/problem"
)

func TestPreviewLimiter(t *testing.T) {
	t.Parallel()
	now := time.Date(2027, time.January, 1, 12, 0, 0, 0, time.UTC)
	l := newPreviewLimiter(func() time.Time { return now })
	ada, bob := uuid.New(), uuid.New()
	started := func(person uuid.UUID) func() {
		t.Helper()
		done, err := l.start(person)
		if err != nil {
			t.Fatal(err)
		}
		return done
	}
	refused := func(why string) {
		t.Helper()
		_, err := l.start(ada)
		var p *problem.Error
		if !errors.As(err, &p) || p.Code != problem.RateLimited || p.RetryAfter <= 0 {
			t.Errorf("%s: %v", why, err)
		}
	}

	done := started(ada)
	refused("a second one while the first runs")
	started(bob)()
	done()
	started(ada)()
	refused("a third one at once")
	now = now.Add(time.Second / previewsPerSecond)
	started(ada)()
	refused("more than the refill")

	// From then on a person gets four in a second, never the burst on top.
	count := 0
	for range 100 {
		now = now.Add(10 * time.Millisecond)
		if end, err := l.start(ada); err == nil {
			count++
			end()
		}
	}
	if count != previewsPerSecond {
		t.Errorf("%d previews in a second", count)
	}
}

func TestPreviewLimiterForgets(t *testing.T) {
	t.Parallel()
	now := time.Date(2027, time.January, 1, 12, 0, 0, 0, time.UTC)
	l := newPreviewLimiter(func() time.Time { return now })
	running := uuid.New()
	done, err := l.start(running)
	if err != nil {
		t.Fatal(err)
	}
	for range maxPreviewers - 1 {
		end, err := l.start(uuid.New())
		if err != nil {
			t.Fatal(err)
		}
		end()
	}
	if _, err := l.start(uuid.New()); err == nil {
		t.Error("the memory has no bound")
	}
	now = now.Add(time.Second)
	end, err := l.start(uuid.New())
	if err != nil || len(l.people) != 2 {
		t.Errorf("%d people after a second, error %v", len(l.people), err)
	}
	end()
	if _, err := l.start(running); err == nil {
		t.Error("a running preview was forgotten")
	}
	done()
}
