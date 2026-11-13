package app

import "testing"

// The daemon is local at a unix socket or a loopback ws:// address.
func TestLocalAddress(t *testing.T) {
	for address, want := range map[string]bool{
		"unix:///run/user/1000/commanderd.sock": true, "ws://127.0.0.1:50000/clients": true, "wss://localhost:1/clients": true,
		"ws://[::1]:5/clients": true, "ws://192.0.2.1:50000/clients": false, "ws://example.com/clients": false, "http://127.0.0.1/": false, "": false,
	} {
		if got := LocalAddress(address); got != want {
			t.Errorf("LocalAddress(%q) = %v, want %v", address, got, want)
		}
	}
}
