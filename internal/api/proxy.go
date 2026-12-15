package api

import (
	"fmt"
	"net/http"
	"net/netip"
	"strings"
)

// ParseProxies reads PK95_TRUSTED_PROXIES: addresses and networks, separated by commas.
func ParseProxies(list string) ([]netip.Prefix, error) {
	var out []netip.Prefix
	for _, f := range strings.Split(list, ",") {
		f = strings.TrimSpace(f)
		if f == "" {
			continue
		}
		if a, ok := parseAddr(f); ok {
			out = append(out, netip.PrefixFrom(a, a.BitLen()))
			continue
		}
		p, err := netip.ParsePrefix(f)
		if err != nil {
			return nil, fmt.Errorf("%q ist weder eine IP-Adresse noch ein Netz wie 10.0.0.0/8", f)
		}
		out = append(out, p.Masked())
	}
	return out, nil
}

// parseAddr reads an address; IPv4 in IPv6 form (::ffff:192.0.2.1) becomes IPv4.
func parseAddr(s string) (netip.Addr, bool) {
	a, err := netip.ParseAddr(strings.TrimSpace(s))
	if err != nil {
		return a, false
	}
	return a.Unmap().WithZone(""), true
}

func (s *Server) trustedProxy(a netip.Addr) bool {
	for _, p := range s.Opt.TrustedProxies {
		if p.Contains(a) {
			return true
		}
	}
	return false
}

// forwardedIP is the client address with configured proxies: when the sender is one of them, the
// first entry of X-Forwarded-For from the right that is none. What stands further left came from
// the client and proves nothing. Without a usable entry the sender itself counts.
func (s *Server) forwardedIP(r *http.Request, peer string) string {
	if !s.fromProxy(r) {
		return peer
	}
	hops := strings.Split(strings.Join(r.Header.Values("X-Forwarded-For"), ","), ",")
	for i := len(hops) - 1; i >= 0; i-- {
		a, ok := parseAddr(hops[i])
		if !ok {
			return peer
		}
		if !s.trustedProxy(a) {
			return a.String()
		}
	}
	return peer
}
