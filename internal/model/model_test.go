package model

import "testing"

func TestSecureServer(t *testing.T) {
	for addr, want := range map[string]bool{"https://patch.example.de": true, "https://10.0.0.5:8445": true, "http://localhost:18098": true, "http://127.0.0.1:1": true, "http://[::1]:1": true,
		"http://patch.example.de": false, "http://10.0.0.5": false, "http://localhost.example.de": false, "ftp://x": false, "patch.example.de": false, "": false} {
		if SecureServer(addr) != want {
			t.Errorf("%q = %v", addr, !want)
		}
	}
}
