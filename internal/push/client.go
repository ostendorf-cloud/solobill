// SPDX-License-Identifier: Elastic-2.0

package push

import (
	"errors"
	"net"
	"net/http"
	"syscall"
	"time"
)

// SafeClient makes requests that cannot reach private networks: the address of a subscription comes
// from a browser, and the server calls it. It does not follow redirects.
func SafeClient() *http.Client {
	dialer := &net.Dialer{
		Timeout: 5 * time.Second,
		Control: func(_, address string, _ syscall.RawConn) error {
			host, _, err := net.SplitHostPort(address)
			if err != nil {
				return err
			}
			if !PublicAddress(net.ParseIP(host)) {
				return errors.New("the address is not public")
			}
			return nil
		},
	}
	return &http.Client{
		Timeout:       10 * time.Second,
		Transport:     &http.Transport{DialContext: dialer.DialContext, MaxIdleConns: 4, IdleConnTimeout: 30 * time.Second},
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}
}

// notPublic are the ranges the standard library does not call private but the server must not
// reach: shared address space (RFC 6598), the NAT64 prefixes and 6to4.
var notPublic = []*net.IPNet{
	cidr(100, 64, 10),
	prefix("64:ff9b::", 96),
	prefix("64:ff9b:1::", 48),
	prefix("2002::", 16),
}

func cidr(a, b byte, bits int) *net.IPNet {
	return &net.IPNet{IP: net.IPv4(a, b, 0, 0).To4(), Mask: net.CIDRMask(bits, 32)}
}

func prefix(address string, bits int) *net.IPNet {
	return &net.IPNet{IP: net.ParseIP(address), Mask: net.CIDRMask(bits, 128)}
}

// PublicAddress reports whether ip is an address of the public internet.
func PublicAddress(ip net.IP) bool {
	if ip == nil || ip.IsLoopback() || ip.IsPrivate() || ip.IsLinkLocalUnicast() || ip.IsLinkLocalMulticast() ||
		ip.IsUnspecified() || ip.IsMulticast() || ip.IsInterfaceLocalMulticast() {
		return false
	}
	for _, n := range notPublic {
		if n.Contains(ip) {
			return false
		}
	}
	return true
}
