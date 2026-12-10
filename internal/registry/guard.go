package registry

import (
	"context"
	"errors"
	"fmt"
	"net"
	"net/http"
	"net/netip"
	"slices"
	"strings"
	"syscall"
	"time"
)

// The image names come from the clients, and a registry names the address of its token service
// itself. Without a guard a manipulated client could make the server fetch addresses of the
// internal network. So only public addresses over HTTPS – internal registries must be listed
// (PK95PATCH_REGISTRIES).

// ErrInternal: the registry (or where it points to) has no public address and is not listed.
var ErrInternal = errors.New("interne Adresse – nicht abgefragt (eigene Registry in PK95PATCH_REGISTRIES eintragen)")

// New returns a client that reaches public registries and the listed internal ones
// ("registry.example.lan:5000").
func New(internal []string) *Client {
	var list []string
	for _, h := range internal {
		if h = strings.ToLower(strings.TrimSpace(h)); h != "" {
			list = append(list, h)
		}
	}
	dial := func(control func(context.Context, string, string, syscall.RawConn) error) *http.Transport {
		return &http.Transport{DialContext: (&net.Dialer{Timeout: 10 * time.Second, ControlContext: control}).DialContext,
			TLSHandshakeTimeout: 10 * time.Second, IdleConnTimeout: 30 * time.Second, MaxIdleConns: 10, ForceAttemptHTTP2: true}
	}
	proxied := dial(nil)
	proxied.Proxy = http.ProxyFromEnvironment
	return &Client{HTTP: &http.Client{Timeout: 20 * time.Second, Transport: &guard{internal: list, public: dial(onlyPublic), open: dial(nil), proxied: proxied}}, internal: list}
}

// internalKey marks (in the context) the requests of a check whose registry is listed.
type internalKey struct{}

// guard is the transport: every request, redirects and token requests included, passes it.
type guard struct {
	internal              []string
	public, open, proxied http.RoundTripper
}

func (g *guard) RoundTrip(r *http.Request) (*http.Response, error) {
	if r.URL.Scheme != "https" {
		return nil, errors.New("Registry ohne HTTPS – nicht abgefragt")
	}
	// another registry must not point to a listed one either
	if ok, _ := r.Context().Value(internalKey{}).(bool); ok && slices.Contains(g.internal, strings.ToLower(r.URL.Host)) {
		return g.open.RoundTrip(r)
	}
	if ip, err := netip.ParseAddr(r.URL.Hostname()); err == nil && !publicAddr(ip) {
		return nil, ErrInternal
	}
	if u, err := http.ProxyFromEnvironment(r); err != nil || u != nil {
		return g.proxied.RoundTrip(r) // the proxy resolves the name and decides what is reachable
	}
	return g.public.RoundTrip(r)
}

// onlyPublic checks the address right before the connection (after the name was resolved).
func onlyPublic(_ context.Context, _, address string, _ syscall.RawConn) error {
	ap, err := netip.ParseAddrPort(address)
	if err != nil {
		return fmt.Errorf("Adresse %q: %w", address, err)
	}
	if !publicAddr(ap.Addr()) {
		return ErrInternal
	}
	return nil
}

var reserved = func() []netip.Prefix {
	var out []netip.Prefix
	for _, p := range []string{"0.0.0.0/8", "100.64.0.0/10", "192.0.0.0/24", "198.18.0.0/15", "240.0.0.0/4", "64:ff9b:1::/48", "2001::/32", "2002::/16", "fec0::/10"} {
		out = append(out, netip.MustParsePrefix(p))
	}
	return out
}()

var nat64 = netip.MustParsePrefix("64:ff9b::/96")

func publicAddr(ip netip.Addr) bool {
	ip = ip.Unmap().WithZone("")
	if nat64.Contains(ip) { // an IPv4 address behind NAT64
		b := ip.As16()
		ip = netip.AddrFrom4([4]byte(b[12:]))
	}
	return ip.IsGlobalUnicast() && !ip.IsPrivate() && !slices.ContainsFunc(reserved, func(p netip.Prefix) bool { return p.Contains(ip) })
}
