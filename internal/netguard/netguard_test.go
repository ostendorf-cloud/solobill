// Copyright 2026 Simon Ostendorf
// SPDX-License-Identifier: Elastic-2.0

package netguard

import (
	"context"
	"errors"
	"net"
	"net/netip"
	"testing"
)

func TestPolicy_Check(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name         string
		ip           string
		allowPrivate bool
		wantBlocked  bool
	}{
		{name: "public IPv4", ip: "93.184.216.34"},
		{name: "public IPv6", ip: "2606:4700::1111"},
		{name: "loopback IPv4", ip: "127.0.0.1", wantBlocked: true},
		{name: "loopback IPv4 far end of the block", ip: "127.255.255.254", wantBlocked: true},
		{name: "loopback IPv6", ip: "::1", wantBlocked: true},
		{name: "private 10 block", ip: "10.1.2.3", wantBlocked: true},
		{name: "private 172.16 block", ip: "172.16.0.1", wantBlocked: true},
		{name: "just outside the 172.16 block", ip: "172.32.0.1"},
		{name: "private 192.168 block", ip: "192.168.1.10", wantBlocked: true},
		{name: "unique local IPv6", ip: "fd12:3456::1", wantBlocked: true},
		{name: "link local IPv4", ip: "169.254.10.10", wantBlocked: true},
		{name: "link local IPv6", ip: "fe80::1", wantBlocked: true},
		{name: "link local IPv6 with zone", ip: "fe80::1%eth0", wantBlocked: true},
		{name: "cloud metadata IPv4", ip: "169.254.169.254", wantBlocked: true},
		{name: "cloud metadata IPv6", ip: "fd00:ec2::254", wantBlocked: true},
		{name: "cloud metadata of a second provider", ip: "100.100.100.200", wantBlocked: true},
		{name: "shared address space", ip: "100.64.0.1", wantBlocked: true},
		{name: "this network", ip: "0.1.2.3", wantBlocked: true},
		{name: "unspecified IPv4", ip: "0.0.0.0", wantBlocked: true},
		{name: "unspecified IPv6", ip: "::", wantBlocked: true},
		{name: "multicast", ip: "224.0.0.251", wantBlocked: true},
		{name: "broadcast", ip: "255.255.255.255", wantBlocked: true},
		{name: "IPv4 mapped private", ip: "::ffff:10.0.0.1", wantBlocked: true},
		{name: "IPv4 mapped loopback", ip: "::ffff:127.0.0.1", wantBlocked: true},
		{name: "IPv4 mapped public", ip: "::ffff:93.184.216.34"},
		{name: "NAT64 carrying loopback", ip: "64:ff9b::7f00:1", wantBlocked: true},
		{name: "NAT64 carrying a public address", ip: "64:ff9b::5db8:d822"},
		{name: "6to4 carrying a private address", ip: "2002:0a00:0001::1", wantBlocked: true},
		{name: "allowed: private IPv4", ip: "10.1.2.3", allowPrivate: true},
		{name: "allowed: loopback IPv4", ip: "127.0.0.1", allowPrivate: true},
		{name: "allowed: unique local IPv6", ip: "fd12:3456::1", allowPrivate: true},
		{name: "allowed: link local IPv4", ip: "169.254.10.10", allowPrivate: true},
		{name: "allowed: shared address space", ip: "100.64.0.1", allowPrivate: true},
		{name: "allowed still refuses metadata IPv4", ip: "169.254.169.254", allowPrivate: true, wantBlocked: true},
		{name: "allowed still refuses metadata IPv6", ip: "fd00:ec2::254", allowPrivate: true, wantBlocked: true},
		{name: "allowed still refuses unspecified", ip: "0.0.0.0", allowPrivate: true, wantBlocked: true},
		{name: "allowed still refuses multicast", ip: "ff02::1", allowPrivate: true, wantBlocked: true},
		{name: "allowed still refuses metadata behind NAT64", ip: "64:ff9b::a9fe:a9fe", allowPrivate: true, wantBlocked: true},
		// Local use NAT64 (RFC 8215) splits the IPv4 address around octet 8.
		{name: "local NAT64 carrying a private address", ip: "64:ff9b:1:a00:0:100::", wantBlocked: true},
		{name: "local NAT64 carrying loopback", ip: "64:ff9b:1:7f00:0:100::", wantBlocked: true},
		{name: "local NAT64 carrying a public address", ip: "64:ff9b:1:5db8:d8:2200::"},
		{name: "allowed: local NAT64 carrying a private address", ip: "64:ff9b:1:a00:0:100::", allowPrivate: true},
		{name: "allowed still refuses metadata behind local NAT64", ip: "64:ff9b:1:a9fe:a9:fe00::", allowPrivate: true, wantBlocked: true},
		// The IPv4 compatible range is refused, with and without the exception.
		{name: "IPv4 compatible carrying a public address", ip: "::5db8:d822", wantBlocked: true},
		{name: "IPv4 compatible carrying loopback", ip: "::7f00:1", wantBlocked: true},
		{name: "allowed still refuses IPv4 compatible", ip: "::5db8:d822", allowPrivate: true, wantBlocked: true},
		{name: "allowed: IPv6 loopback", ip: "::1", allowPrivate: true},
		// Teredo is refused, with and without the exception.
		{name: "Teredo", ip: "2001:0:4136:e378:8000:63bf:3fff:fdd2", wantBlocked: true},
		{name: "allowed still refuses Teredo", ip: "2001:0:4136:e378:8000:63bf:3fff:fdd2", allowPrivate: true, wantBlocked: true},
		{name: "public IPv6 next to the Teredo range", ip: "2001:4860:4860::8888"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			ip := netip.MustParseAddr(tc.ip)
			err := Policy{AllowPrivate: tc.allowPrivate}.Check(ip)
			if got := errors.Is(err, ErrBlocked); got != tc.wantBlocked {
				t.Fatalf("Check(%s) blocked = %v, want %v (err %v)", tc.ip, got, tc.wantBlocked, err)
			}
			if !tc.wantBlocked && err != nil {
				t.Fatalf("Check(%s) = %v, want nil", tc.ip, err)
			}
		})
	}
}

func TestPolicy_Check_invalidAddress(t *testing.T) {
	t.Parallel()
	if err := (Policy{AllowPrivate: true}).Check(netip.Addr{}); !errors.Is(err, ErrBlocked) {
		t.Fatalf("Check(zero Addr) = %v, want ErrBlocked", err)
	}
}

func TestPolicy_Control(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name    string
		address string
		policy  Policy
		wantErr bool
	}{
		{name: "public IPv4", address: "93.184.216.34:993"},
		{name: "private IPv4", address: "10.0.0.5:993", wantErr: true},
		{name: "private IPv6", address: "[fd12:3456::1]:993", wantErr: true},
		{name: "private IPv6 allowed", address: "[fd12:3456::1]:993", policy: Policy{AllowPrivate: true}},
		{name: "metadata allowed policy", address: "169.254.169.254:80", policy: Policy{AllowPrivate: true}, wantErr: true},
		{name: "no port", address: "10.0.0.5", wantErr: true},
		{name: "not an address", address: "mail.example.com:993", wantErr: true},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			err := tc.policy.Control("tcp", tc.address, nil)
			if (err != nil) != tc.wantErr {
				t.Fatalf("Control(%q) = %v, wantErr %v", tc.address, err, tc.wantErr)
			}
		})
	}
}

// fakeResolver answers each lookup from the next entry of answers and keeps
// the last one for every later lookup. It records how often it was asked.
type fakeResolver struct {
	answers [][]netip.Addr
	err     error
	calls   int
}

func (r *fakeResolver) LookupNetIP(context.Context, string, string) ([]netip.Addr, error) {
	if r.err != nil {
		return nil, r.err
	}
	i := min(r.calls, len(r.answers)-1)
	r.calls++
	return r.answers[i], nil
}

// recordingDial records the addresses it was asked to connect to and refuses
// every connection, since the tests only look at where the guard sends it.
type recordingDial struct {
	addresses []string
	err       error
}

func (d *recordingDial) dial(_ context.Context, _, address string) (net.Conn, error) {
	d.addresses = append(d.addresses, address)
	return nil, d.err
}

func addrs(t *testing.T, ips ...string) []netip.Addr {
	t.Helper()
	out := make([]netip.Addr, 0, len(ips))
	for _, s := range ips {
		out = append(out, netip.MustParseAddr(s))
	}
	return out
}

func TestDialer_DialContext(t *testing.T) {
	t.Parallel()

	errConnect := errors.New("connection refused")

	tests := []struct {
		name         string
		address      string
		answers      [][]netip.Addr
		policy       Policy
		wantBlocked  bool
		wantDialed   []string
		wantResolves int
	}{
		{
			name:         "name with a public answer",
			address:      "mail.example.com:993",
			answers:      [][]netip.Addr{addrs(t, "93.184.216.34")},
			wantDialed:   []string{"93.184.216.34:993"},
			wantResolves: 1,
		},
		{
			name:         "name resolving to a private IPv4 address",
			address:      "mail.example.com:993",
			answers:      [][]netip.Addr{addrs(t, "10.0.0.5")},
			wantBlocked:  true,
			wantResolves: 1,
		},
		{
			name:         "name resolving to a private IPv6 address",
			address:      "mail.example.com:993",
			answers:      [][]netip.Addr{addrs(t, "fd12:3456::1")},
			wantBlocked:  true,
			wantResolves: 1,
		},
		{
			name:         "name resolving to loopback",
			address:      "localtest.example.com:25",
			answers:      [][]netip.Addr{addrs(t, "127.0.0.1")},
			wantBlocked:  true,
			wantResolves: 1,
		},
		{
			name:         "name with one public and one private answer",
			address:      "mail.example.com:993",
			answers:      [][]netip.Addr{addrs(t, "93.184.216.34", "192.168.1.1")},
			wantBlocked:  true,
			wantResolves: 1,
		},
		{
			name:         "name resolving to the metadata address",
			address:      "mail.example.com:993",
			answers:      [][]netip.Addr{addrs(t, "169.254.169.254")},
			wantBlocked:  true,
			wantResolves: 1,
		},
		{
			name:        "private IPv4 literal",
			address:     "10.0.0.5:993",
			wantBlocked: true,
		},
		{
			name:        "private IPv6 literal",
			address:     "[fd12:3456::1]:993",
			wantBlocked: true,
		},
		{
			name:        "loopback literal",
			address:     "127.0.0.1:25",
			wantBlocked: true,
		},
		{
			name:       "public literal",
			address:    "93.184.216.34:587",
			wantDialed: []string{"93.184.216.34:587"},
		},
		{
			name:         "allowed exception reaches a private name",
			address:      "mail.internal.example:993",
			answers:      [][]netip.Addr{addrs(t, "10.0.0.5")},
			policy:       Policy{AllowPrivate: true},
			wantDialed:   []string{"10.0.0.5:993"},
			wantResolves: 1,
		},
		{
			name:       "allowed exception reaches a private literal",
			address:    "192.168.1.10:143",
			policy:     Policy{AllowPrivate: true},
			wantDialed: []string{"192.168.1.10:143"},
		},
		{
			name:         "allowed exception still refuses metadata",
			address:      "mail.internal.example:993",
			answers:      [][]netip.Addr{addrs(t, "169.254.169.254")},
			policy:       Policy{AllowPrivate: true},
			wantBlocked:  true,
			wantResolves: 1,
		},
		{
			// The first answer is checked and public. A second lookup would
			// return a private address. The guard connects to the checked
			// address and never asks again, so the second answer is never used.
			name:    "answer that changes after the check",
			address: "rebind.example.com:993",
			answers: [][]netip.Addr{
				addrs(t, "93.184.216.34"),
				addrs(t, "127.0.0.1"),
			},
			wantDialed:   []string{"93.184.216.34:993"},
			wantResolves: 1,
		},
		{
			name:         "falls through to the next public answer",
			address:      "mail.example.com:993",
			answers:      [][]netip.Addr{addrs(t, "93.184.216.34", "2606:4700::1111")},
			wantDialed:   []string{"93.184.216.34:993", "[2606:4700::1111]:993"},
			wantResolves: 1,
		},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			res := &fakeResolver{answers: tc.answers}
			dial := &recordingDial{err: errConnect}
			d := &Dialer{Policy: tc.policy, Resolver: res, Dial: dial.dial}

			conn, err := d.DialContext(t.Context(), "tcp", tc.address)
			if conn != nil {
				t.Fatalf("DialContext returned a connection from a refusing dial")
			}
			if got := errors.Is(err, ErrBlocked); got != tc.wantBlocked {
				t.Fatalf("blocked = %v, want %v (err %v)", got, tc.wantBlocked, err)
			}
			if !tc.wantBlocked && !errors.Is(err, errConnect) {
				t.Fatalf("err = %v, want the dial error", err)
			}
			if got := len(dial.addresses); got != len(tc.wantDialed) {
				t.Fatalf("dialed %v, want %v", dial.addresses, tc.wantDialed)
			}
			for i, want := range tc.wantDialed {
				if dial.addresses[i] != want {
					t.Fatalf("dialed %v, want %v", dial.addresses, tc.wantDialed)
				}
			}
			if res.calls != tc.wantResolves {
				t.Fatalf("resolver called %d times, want %d", res.calls, tc.wantResolves)
			}
		})
	}
}

func TestDialer_DialContext_failures(t *testing.T) {
	t.Parallel()

	t.Run("resolver error", func(t *testing.T) {
		t.Parallel()
		errLookup := errors.New("no such host")
		d := &Dialer{Resolver: &fakeResolver{err: errLookup}, Dial: (&recordingDial{}).dial}
		_, err := d.DialContext(t.Context(), "tcp", "mail.example.com:993")
		if !errors.Is(err, errLookup) {
			t.Fatalf("err = %v, want the lookup error", err)
		}
		if errors.Is(err, ErrBlocked) {
			t.Fatalf("a lookup failure must not read as a block")
		}
	})

	t.Run("empty answer", func(t *testing.T) {
		t.Parallel()
		d := &Dialer{Resolver: &fakeResolver{answers: [][]netip.Addr{{}}}, Dial: (&recordingDial{}).dial}
		if _, err := d.DialContext(t.Context(), "tcp", "mail.example.com:993"); err == nil {
			t.Fatal("DialContext succeeded without an address")
		}
	})

	t.Run("address without a port", func(t *testing.T) {
		t.Parallel()
		d := &Dialer{Resolver: &fakeResolver{}, Dial: (&recordingDial{}).dial}
		if _, err := d.DialContext(t.Context(), "tcp", "mail.example.com"); err == nil {
			t.Fatal("DialContext succeeded without a port")
		}
	})

	t.Run("cancelled context stops after the first answer", func(t *testing.T) {
		t.Parallel()
		ctx, cancel := context.WithCancel(t.Context())
		cancel()
		dial := &recordingDial{err: context.Canceled}
		d := &Dialer{
			Resolver: &fakeResolver{answers: [][]netip.Addr{addrs(t, "93.184.216.34", "93.184.216.35")}},
			Dial:     dial.dial,
		}
		_, err := d.DialContext(ctx, "tcp", "mail.example.com:993")
		if !errors.Is(err, context.Canceled) {
			t.Fatalf("err = %v, want context.Canceled", err)
		}
		if len(dial.addresses) != 1 {
			t.Fatalf("dialed %v, want one attempt", dial.addresses)
		}
	})
}

// TestDialer_defaultDialRepeatsTheCheck proves the net.Dialer the guard builds
// refuses at socket level. The target is a real listener on loopback, so the
// only thing that can stop the connect is the Control function.
func TestDialer_defaultDialRepeatsTheCheck(t *testing.T) {
	t.Parallel()

	lc := net.ListenConfig{}
	ln, err := lc.Listen(t.Context(), "tcp", "127.0.0.1:0")
	if err != nil {
		t.Skipf("no loopback listener in this environment: %v", err)
	}
	t.Cleanup(func() { _ = ln.Close() })
	go func() {
		for {
			c, err := ln.Accept()
			if err != nil {
				return
			}
			_ = c.Close()
		}
	}()
	target := ln.Addr().String()

	t.Run("refused by default", func(t *testing.T) {
		t.Parallel()
		d := &Dialer{}
		conn, err := d.netDialer().DialContext(t.Context(), "tcp", target)
		if err == nil {
			_ = conn.Close()
		}
		if !errors.Is(err, ErrBlocked) {
			t.Fatalf("err = %v, want ErrBlocked", err)
		}
	})

	t.Run("refused through DialContext", func(t *testing.T) {
		t.Parallel()
		d := &Dialer{}
		conn, err := d.DialContext(t.Context(), "tcp", target)
		if err == nil {
			_ = conn.Close()
		}
		if !errors.Is(err, ErrBlocked) {
			t.Fatalf("err = %v, want ErrBlocked", err)
		}
	})

	t.Run("reached with the operator exception", func(t *testing.T) {
		t.Parallel()
		d := &Dialer{Policy: Policy{AllowPrivate: true}}
		conn, err := d.DialContext(t.Context(), "tcp", target)
		if err != nil {
			t.Fatalf("DialContext: %v", err)
		}
		_ = conn.Close()
	})
}
