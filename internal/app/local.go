package app

import (
	"net/netip"
	"net/url"
	"strings"
)

// LocalAddress tells whether commanderd's address is on this machine: a
// unix socket, or a ws:// or wss:// address on the loopback (localhost,
// 127.0.0.0/8, ::1). Then the daemon's desktop is the person's, and the
// SSH hosts' "ext" (a terminal on that desktop) makes sense.
func LocalAddress(address string) bool {
	if strings.HasPrefix(address, "unix:") {
		return true
	}
	parsed, err := url.Parse(address)
	if err != nil || (parsed.Scheme != "ws" && parsed.Scheme != "wss") {
		return false
	}
	host := parsed.Hostname()
	if strings.EqualFold(host, "localhost") {
		return true
	}
	ip, err := netip.ParseAddr(host)
	return err == nil && ip.Unmap().IsLoopback()
}
