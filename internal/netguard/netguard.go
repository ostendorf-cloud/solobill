// Copyright 2026 Simon Ostendorf
// SPDX-License-Identifier: Elastic-2.0

// Package netguard keeps solobill's outgoing mailbox connections away from
// the installation's own network. A tenant enters the host of its IMAP and
// SMTP server, so the host is attacker controlled input: without a guard it
// can name the database, the object store, a cluster service or the cloud
// metadata endpoint.
//
// The guard works at two points, as issue #46 requires:
//
//   - After name resolution. Every address a name resolves to must be allowed,
//     so a mixed answer is refused as a whole. The connection then goes to the
//     address that was checked, never to a second lookup of the name, so a DNS
//     answer that changes between the check and the connect cannot matter.
//   - When the socket connects. The address the operating system is about to
//     connect to is checked again, which also covers a name that did not pass
//     through the resolver step.
//
// An operator can allow private targets for one installation through
// Policy.AllowPrivate, for a mail server that lives in the same network. The
// cloud metadata addresses, the unspecified address, multicast, broadcast, the
// IPv4 compatible range and the Teredo range stay refused under that exception
// too.
package netguard

import (
	"context"
	"errors"
	"fmt"
	"net"
	"net/netip"
	"syscall"
)

// ErrBlocked is wrapped by every refusal of the guard.
var ErrBlocked = errors.New("target address is not allowed")

// Policy is the per installation decision about private targets.
type Policy struct {
	// AllowPrivate lets a connection reach loopback, private, link local and
	// shared address space. The default, false, refuses all of them.
	AllowPrivate bool
}

// Resolver is the name lookup the guard uses. *net.Resolver satisfies it.
type Resolver interface {
	LookupNetIP(ctx context.Context, network, host string) ([]netip.Addr, error)
}

// DialFunc opens a connection to one already checked address.
type DialFunc func(ctx context.Context, network, address string) (net.Conn, error)

// Dialer connects to a host only when every address it resolves to is allowed
// by Policy. The zero value of Resolver and Dial selects the system resolver
// and a net.Dialer whose socket control repeats the address check.
type Dialer struct {
	Policy   Policy
	Resolver Resolver
	// Dial opens the connection to an address the guard already checked. The
	// default repeats the check through net.Dialer.Control.
	Dial DialFunc
}

// DialContext resolves address, refuses it when any answer is not allowed and
// connects to the checked answers in order. It has the shape of
// net.Dialer.DialContext, so it fits http.Transport and mail clients.
func (d *Dialer) DialContext(ctx context.Context, network, address string) (net.Conn, error) {
	host, port, err := net.SplitHostPort(address)
	if err != nil {
		return nil, fmt.Errorf("split target address: %w", err)
	}
	addrs, err := d.resolve(ctx, host)
	if err != nil {
		return nil, err
	}
	for _, a := range addrs {
		if err := d.Policy.Check(a); err != nil {
			return nil, err
		}
	}

	dial := d.Dial
	if dial == nil {
		dial = d.netDialer().DialContext
	}
	var lastErr error
	for _, a := range addrs {
		conn, err := dial(ctx, network, net.JoinHostPort(a.String(), port))
		if err == nil {
			return conn, nil
		}
		if errors.Is(err, ErrBlocked) {
			return nil, err
		}
		lastErr = err
		if ctx.Err() != nil {
			break
		}
	}
	return nil, fmt.Errorf("connect to target: %w", lastErr)
}

func (d *Dialer) resolve(ctx context.Context, host string) ([]netip.Addr, error) {
	if ip, err := netip.ParseAddr(host); err == nil {
		return []netip.Addr{ip}, nil
	}
	r := d.Resolver
	if r == nil {
		r = net.DefaultResolver
	}
	addrs, err := r.LookupNetIP(ctx, "ip", host)
	if err != nil {
		return nil, fmt.Errorf("resolve target host: %w", err)
	}
	if len(addrs) == 0 {
		return nil, errors.New("resolve target host: no address")
	}
	return addrs, nil
}

func (d *Dialer) netDialer() *net.Dialer {
	return &net.Dialer{Control: d.Policy.Control}
}

// Control is a net.Dialer.Control function that checks the address the socket
// is about to connect to. A caller that builds its own net.Dialer sets it.
func (p Policy) Control(_, address string, _ syscall.RawConn) error {
	host, _, err := net.SplitHostPort(address)
	if err != nil {
		return fmt.Errorf("split connect address: %w", err)
	}
	ip, err := netip.ParseAddr(host)
	if err != nil {
		return fmt.Errorf("parse connect address: %w", err)
	}
	return p.Check(ip)
}

// Check returns an error wrapping ErrBlocked when ip may not be connected to.
func (p Policy) Check(ip netip.Addr) error {
	ip = ip.Unmap().WithZone("")
	if ip.IsValid() {
		if reason := p.reason(ip); reason != "" {
			return fmt.Errorf("%w: %s", ErrBlocked, reason)
		}
		return nil
	}
	return fmt.Errorf("%w: invalid address", ErrBlocked)
}

// reason names why ip is refused, or is empty when it is allowed.
func (p Policy) reason(ip netip.Addr) string {
	if embedded, ok := embeddedIPv4(ip); ok {
		return p.reason(embedded)
	}
	switch {
	case ip.IsUnspecified():
		return "unspecified address"
	case ip.IsMulticast():
		return "multicast address"
	case ip == broadcast:
		return "broadcast address"
	case metadata[ip]:
		return "metadata address"
	case ip != loopback6 && ipv4Compatible.Contains(ip):
		return "IPv4 compatible address"
	case teredo.Contains(ip):
		return "Teredo address"
	}
	if p.AllowPrivate {
		return ""
	}
	switch {
	case ip.IsLoopback():
		return "loopback address"
	case ip.IsPrivate():
		return "private address"
	case ip.IsLinkLocalUnicast():
		return "link local address"
	}
	for _, prefix := range reserved {
		if prefix.Contains(ip) {
			return "reserved address range"
		}
	}
	return ""
}

var (
	broadcast = netip.MustParseAddr("255.255.255.255")

	// metadata holds the instance metadata endpoints of the common clouds.
	// 169.254.169.254 is link local, fd00:ec2::254 is unique local and
	// 100.100.100.200 is shared address space, so they are named on their own
	// to stay refused when an operator allows private targets.
	metadata = map[netip.Addr]bool{
		netip.MustParseAddr("169.254.169.254"): true,
		netip.MustParseAddr("fd00:ec2::254"):   true,
		netip.MustParseAddr("100.100.100.200"): true,
	}

	// reserved are ranges the netip helpers do not call private.
	reserved = []netip.Prefix{
		netip.MustParsePrefix("0.0.0.0/8"),     // "this network"
		netip.MustParsePrefix("100.64.0.0/10"), // shared address space, carrier grade NAT
		netip.MustParsePrefix("192.0.0.0/24"),  // IETF protocol assignments
		netip.MustParsePrefix("198.18.0.0/15"), // benchmarking
		netip.MustParsePrefix("240.0.0.0/4"),   // reserved for future use
		netip.MustParsePrefix("100::/64"),      // discard only
		netip.MustParsePrefix("2001:db8::/32"), // documentation
		netip.MustParsePrefix("fec0::/10"),     // deprecated site local
	}

	nat64      = netip.MustParsePrefix("64:ff9b::/96")
	nat64Local = netip.MustParsePrefix("64:ff9b:1::/48") // local use NAT64, RFC 8215
	sixTo4     = netip.MustParsePrefix("2002::/16")

	// ipv4Compatible is the deprecated IPv4 compatible range, ::a.b.c.d. A
	// stack may route it to the embedded IPv4 address, so it is refused. ::1 is
	// the loopback address and keeps its own rule.
	ipv4Compatible = netip.MustParsePrefix("::/96")
	loopback6      = netip.MustParseAddr("::1")

	// teredo is the Teredo tunnel range. It carries an IPv4 address in an
	// obfuscated form, so it is refused whole.
	teredo = netip.MustParsePrefix("2001::/32")
)

// embeddedIPv4 returns the IPv4 address a NAT64 or 6to4 IPv6 address carries,
// so 64:ff9b::7f00:1 is judged as 127.0.0.1.
func embeddedIPv4(ip netip.Addr) (netip.Addr, bool) {
	if !ip.Is6() {
		return netip.Addr{}, false
	}
	b := ip.As16()
	switch {
	case nat64.Contains(ip):
		return netip.AddrFrom4([4]byte{b[12], b[13], b[14], b[15]}), true
	case nat64Local.Contains(ip):
		// RFC 6052 section 2.2 for a /48 prefix: the IPv4 address is split
		// around the reserved octet 8.
		return netip.AddrFrom4([4]byte{b[6], b[7], b[9], b[10]}), true
	case sixTo4.Contains(ip):
		return netip.AddrFrom4([4]byte{b[2], b[3], b[4], b[5]}), true
	}
	return netip.Addr{}, false
}
