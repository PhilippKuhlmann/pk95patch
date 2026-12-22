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
			TLSHandshakeTimeout: 10 * time.Second, IdleConnTimeout: 30 * time.Second, MaxIdleConns: 10, ForceAttemptHTTP2: true,
			MaxResponseHeaderBytes: 64 << 10}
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
	lookup                func(ctx context.Context, network, host string) ([]netip.Addr, error) // tests; nil = DNS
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
		// the proxy connects, but the name must still lead to public addresses only: a proxy
		// usually reaches the internal network too
		if err := g.checkName(r.Context(), r.URL.Hostname()); err != nil {
			return nil, err
		}
		return g.proxied.RoundTrip(r)
	}
	return g.public.RoundTrip(r)
}

// checkName resolves a host name and accepts it only when every address is public (a name the
// server cannot resolve itself is left to the proxy: then it is no name of the internal network
// either, which the server's resolver knows).
func (g *guard) checkName(ctx context.Context, host string) error {
	if _, err := netip.ParseAddr(host); err == nil {
		return nil // checked above
	}
	// "10.1" or "0x7f.1" is no name, but many programs read it as an IPv4 address
	h := strings.TrimSuffix(host, ".")
	if tld := h[strings.LastIndex(h, ".")+1:]; tld == "" || !(tld[0] >= 'a' && tld[0] <= 'z' || tld[0] >= 'A' && tld[0] <= 'Z') {
		return ErrInternal
	}
	lookup := g.lookup
	if lookup == nil {
		lookup = net.DefaultResolver.LookupNetIP
	}
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	addrs, err := lookup(ctx, "ip", host)
	if err != nil {
		var dnsErr *net.DNSError
		if errors.As(err, &dnsErr) && dnsErr.IsNotFound {
			return nil
		}
		return fmt.Errorf("Registry %s: %w", host, err)
	}
	for _, a := range addrs {
		if !publicAddr(a) {
			return ErrInternal
		}
	}
	return nil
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
