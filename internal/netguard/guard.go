package netguard

import (
	"crypto/tls"
	"errors"
	"fmt"
	"net"
	"net/http"
	"net/netip"
	"syscall"
	"time"
)

// ErrSSRF is returned when a target resolves to a non-public address.
var ErrSSRF = errors.New("netguard: target resolves to a non-public address")

const dialTimeout = 5 * time.Second

var (
	cgnatPrefix = netip.MustParsePrefix("100.64.0.0/10")
	nat64Prefix = netip.MustParsePrefix("64:ff9b::/96")
)

// NewTransport returns an *http.Transport hardened with a dial-time SSRF guard
// and a per-hop redirect guard. The guard validates the resolved netip.Addr
// inside the dialer Control hook, so DNS rebinding cannot bypass it.
func NewTransport(base *http.Transport) *http.Transport {
	if base == nil {
		base = http.DefaultTransport.(*http.Transport).Clone()
	} else {
		base = base.Clone()
	}
	dialer := &net.Dialer{
		Timeout: dialTimeout,
		Control: func(network, address string, _ syscall.RawConn) error {
			return RejectNonPublic(network, address)
		},
	}
	base.DialContext = dialer.DialContext
	base.TLSClientConfig = withTLSFloor(base.TLSClientConfig)
	return base
}

// withTLSFloor clones cfg (never aliases the caller's) and enforces a TLS 1.2
// minimum, preserving any other settings already present.
func withTLSFloor(cfg *tls.Config) *tls.Config {
	if cfg == nil {
		return &tls.Config{MinVersion: tls.VersionTLS12}
	}
	cloned := cfg.Clone()
	if cloned.MinVersion < tls.VersionTLS12 {
		cloned.MinVersion = tls.VersionTLS12
	}
	return cloned
}

// RejectNonPublic validates a dial address of the form host:port. Only the
// resolved netip.Addr is judged; hostname strings are never trusted.
func RejectNonPublic(network, address string) error {
	host := hostFromAddress(address)
	addr, err := netip.ParseAddr(host)
	if err != nil {
		return fmt.Errorf("%w: unparseable address %q", ErrSSRF, host)
	}
	addr = addr.Unmap()
	if isNonPublic(addr) {
		return fmt.Errorf("%w: %s", ErrSSRF, addr)
	}
	return nil
}

// isNonPublic reports whether addr belongs to a class we must never dial.
func isNonPublic(addr netip.Addr) bool {
	if !addr.IsValid() {
		return true
	}
	return addr.IsLoopback() ||
		addr.IsPrivate() ||
		addr.IsLinkLocalUnicast() ||
		addr.IsLinkLocalMulticast() ||
		addr.IsInterfaceLocalMulticast() ||
		addr.IsMulticast() ||
		addr.IsUnspecified() ||
		cgnatPrefix.Contains(addr) ||
		nat64Prefix.Contains(addr)
}

// CheckRedirect enforces scheme and literal-host policy on every redirect hop.
// Wire it into http.Client.CheckRedirect alongside NewTransport; the transport
// interface has no redirect hook of its own.
func CheckRedirect(req *http.Request, via []*http.Request) error {
	if len(via) >= 10 {
		return errors.New("netguard: stopped after 10 redirects")
	}
	if req.URL == nil {
		return fmt.Errorf("%w: redirect without URL", ErrSSRF)
	}
	if req.URL.Scheme != "http" && req.URL.Scheme != "https" {
		return fmt.Errorf("%w: unsupported scheme %q", ErrSSRF, req.URL.Scheme)
	}
	host := req.URL.Hostname()
	if host == "" {
		return fmt.Errorf("%w: redirect without host", ErrSSRF)
	}
	if addr, err := netip.ParseAddr(host); err == nil {
		if isNonPublic(addr.Unmap()) {
			return fmt.Errorf("%w: %s", ErrSSRF, addr.Unmap())
		}
	}
	return nil
}

// hostFromAddress splits an optional port from a dial address, tolerating
// bracketed IPv6 literals and bare hosts.
func hostFromAddress(address string) string {
	host, _, err := net.SplitHostPort(address)
	if err == nil {
		return host
	}
	if len(address) > 1 && address[0] == '[' && address[len(address)-1] == ']' {
		return address[1 : len(address)-1]
	}
	return address
}
