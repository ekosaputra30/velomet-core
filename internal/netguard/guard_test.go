package netguard

import (
	"crypto/tls"
	"errors"
	"net"
	"net/http"
	"net/url"
	"sync/atomic"
	"testing"
	"time"
)

// countingListener accepts and closes connections while counting them, so a
// test can prove that a blocked dial never reached the network.
func countingListener(t *testing.T) (net.Listener, *atomic.Int64) {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("listen: %v", err)
	}
	var accepts atomic.Int64
	go func() {
		for {
			conn, err := ln.Accept()
			if err != nil {
				return
			}
			accepts.Add(1)
			_ = conn.Close()
		}
	}()
	t.Cleanup(func() { _ = ln.Close() })
	return ln, &accepts
}

func TestSSRFBlocked(t *testing.T) {
	cases := []struct {
		name string
		host string
	}{
		{"loopback_v4", "127.0.0.1"},
		{"short_loopback", "127.1"},
		{"loopback_v6", "[::1]"},
		{"private_10", "10.0.0.5"},
		{"private_172", "172.16.0.1"},
		{"private_192", "192.168.1.1"},
		{"link_local_metadata", "169.254.169.254"},
		{"link_local_v6", "[fe80::1]"},
		{"cgnat", "100.64.0.1"},
		{"nat64", "[64:ff9b::7f00:1]"},
		{"unspecified_v4", "0.0.0.0"},
		{"decimal", "2130706433"},
		{"ipv4_mapped", "[::ffff:127.0.0.1]"},
		{"hex", "0x7f.1"},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if err := RejectNonPublic("tcp", tc.host+":443"); !errors.Is(err, ErrSSRF) {
				t.Fatalf("expected ErrSSRF for %q, got %v", tc.host, err)
			}
		})
	}
}

func TestSSRFBlockedDialNeverAccepts(t *testing.T) {
	ln, accepts := countingListener(t)
	_, port, err := net.SplitHostPort(ln.Addr().String())
	if err != nil {
		t.Fatalf("split listener addr: %v", err)
	}

	client := &http.Client{Transport: NewTransport(nil), Timeout: 500 * time.Millisecond}
	for _, host := range []string{"127.0.0.1", "0.0.0.0", "::ffff:127.0.0.1"} {
		u := "http://" + net.JoinHostPort(host, port) + "/"
		req, err := http.NewRequest(http.MethodGet, u, nil)
		if err != nil {
			t.Fatalf("new request %q: %v", u, err)
		}
		if _, err := client.Do(req); err == nil {
			t.Fatalf("expected dial for %q to be rejected", host)
		}
	}

	if got := accepts.Load(); got != 0 {
		t.Fatalf("expected 0 accepted connections, got %d", got)
	}
}

func TestRedirectToMetadata(t *testing.T) {
	ln, accepts := countingListener(t)
	_, port, err := net.SplitHostPort(ln.Addr().String())
	if err != nil {
		t.Fatalf("split listener addr: %v", err)
	}

	transport := NewTransport(nil)
	public, err := http.NewRequest(http.MethodGet, "http://93.184.216.34/", nil)
	if err != nil {
		t.Fatalf("public request: %v", err)
	}
	metadata, err := http.NewRequest(http.MethodGet, "http://127.0.0.1:"+port+"/latest/meta-data/", nil)
	if err != nil {
		t.Fatalf("metadata request: %v", err)
	}
	if transport == nil {
		t.Fatal("expected non-nil hardened transport")
	}

	err = CheckRedirect(metadata, []*http.Request{public})
	if !errors.Is(err, ErrSSRF) {
		t.Fatalf("expected redirect to metadata to be rejected, got %v", err)
	}
	if got := accepts.Load(); got != 0 {
		t.Fatalf("expected 0 accepted connections, got %d", got)
	}
}

func TestRedirectAllowsPublic(t *testing.T) {
	public, err := http.NewRequest(http.MethodGet, "http://93.184.216.34/", nil)
	if err != nil {
		t.Fatalf("public request: %v", err)
	}
	next, err := http.NewRequest(http.MethodGet, "https://example.com/next", nil)
	if err != nil {
		t.Fatalf("next request: %v", err)
	}
	if err := CheckRedirect(next, []*http.Request{public}); err != nil {
		t.Fatalf("expected public redirect to be allowed, got %v", err)
	}
}

func TestRedirectRejectsUnsupportedScheme(t *testing.T) {
	req, err := http.NewRequest(http.MethodGet, "ftp://example.com/file", nil)
	if err != nil {
		t.Fatalf("new request: %v", err)
	}
	if err := CheckRedirect(req, nil); err == nil {
		t.Fatal("expected non-http scheme redirect to be rejected")
	}
}

func TestAllowsPublic(t *testing.T) {
	for _, address := range []string{
		"93.184.216.34:443",
		"8.8.8.8:53",
		"[2606:4700:4700::1111]:443",
	} {
		if err := RejectNonPublic("tcp", address); err != nil {
			t.Fatalf("expected public address %q to be allowed, got %v", address, err)
		}
	}
}

func TestRejectNonPublicEdgeClasses(t *testing.T) {
	for _, address := range []string{
		"example.com:443",
		"224.0.0.1:80",
		"[ff02::1]:80",
		"[ff01::1]:80",
		"127.0.0.1",
		"[::1]",
	} {
		if err := RejectNonPublic("tcp", address); !errors.Is(err, ErrSSRF) {
			t.Fatalf("expected ErrSSRF for %q, got %v", address, err)
		}
	}
}

func TestCheckRedirectGuards(t *testing.T) {
	tooMany := make([]*http.Request, 10)
	if err := CheckRedirect(&http.Request{URL: &url.URL{Scheme: "http", Host: "example.com"}}, tooMany); err == nil {
		t.Fatal("expected redirect limit error")
	}
	if err := CheckRedirect(&http.Request{}, nil); err == nil {
		t.Fatal("expected error for redirect without URL")
	}
	if err := CheckRedirect(&http.Request{URL: &url.URL{Scheme: "http"}}, nil); err == nil {
		t.Fatal("expected error for redirect without host")
	}
	literal := &http.Request{URL: &url.URL{Scheme: "https", Host: "169.254.169.254"}}
	if err := CheckRedirect(literal, nil); !errors.Is(err, ErrSSRF) {
		t.Fatalf("expected literal metadata host to be rejected, got %v", err)
	}
}

func TestNewTransportClonesBase(t *testing.T) {
	base := &http.Transport{DisableCompression: true}
	got := NewTransport(base)
	if got == base {
		t.Fatal("expected a cloned transport, got the same pointer")
	}
	if !got.DisableCompression {
		t.Fatal("expected base settings to be preserved")
	}
	if got.DialContext == nil || got.TLSClientConfig == nil || got.TLSClientConfig.MinVersion != tls.VersionTLS12 {
		t.Fatalf("expected guarded dialer and TLS 1.2 floor, got %+v", got)
	}
}
