package api

import (
	"iter"
	"net/http"
	"net/netip"
	"slices"
	"strings"
)

// forwardedFor lists the addresses a request went through: each proxy adds,
// on the right, the one it received the request from.
const forwardedFor = "X-Forwarded-For"

// Sizes of the network that counts as one client. An IPv6 client can change
// address at will in its /64. One that gets a larger network, often a /56,
// counts as several clients (ADR 0032).
const (
	ipv4ClientBits = 32
	ipv6ClientBits = 64
)

// clientNetwork returns the network of the client that sent r, the key of the
// limits per address (ADR 0032).
//
// X-Forwarded-For is only read when the request comes from one of
// trustedProxies, from right to left, up to the first address that is not
// one of them: what is further left was written by the client. A peer
// without readable address gives the zero Prefix, one key for all of them.
func clientNetwork(r *http.Request, trustedProxies []netip.Prefix) netip.Prefix {
	client := clientAddress(r, trustedProxies)
	bits := ipv6ClientBits
	if client.Is4() {
		bits = ipv4ClientBits
	}
	network, err := client.Prefix(bits)
	if err != nil {
		return netip.Prefix{}
	}
	return network
}

func clientAddress(r *http.Request, trustedProxies []netip.Prefix) netip.Addr {
	peer, err := netip.ParseAddrPort(r.RemoteAddr)
	if err != nil {
		return netip.Addr{}
	}
	address := plainAddress(peer.Addr())
	for hop := range hopsFromTheRight(r) {
		if !trusted(address, trustedProxies) {
			break
		}
		previous, err := netip.ParseAddr(strings.TrimSpace(hop))
		if err != nil {
			break
		}
		address = plainAddress(previous)
	}
	return address
}

// hopsFromTheRight gives the entries of X-Forwarded-For, the last one first.
// It does not split the header, which a client can make very long.
func hopsFromTheRight(r *http.Request) iter.Seq[string] {
	return func(yield func(string) bool) {
		for _, rest := range slices.Backward(r.Header.Values(forwardedFor)) {
			for more := true; more; {
				comma := strings.LastIndexByte(rest, ',')
				if !yield(rest[comma+1:]) {
					return
				}
				more = comma >= 0
				rest = rest[:max(comma, 0)]
			}
		}
	}
}

// plainAddress writes an IPv4 address received over IPv6 as IPv4, and drops
// the zone, which no Prefix contains.
func plainAddress(address netip.Addr) netip.Addr {
	return address.Unmap().WithZone("")
}

func trusted(address netip.Addr, proxies []netip.Prefix) bool {
	return slices.ContainsFunc(proxies, func(proxy netip.Prefix) bool { return proxy.Contains(address) })
}
