package rexapi

import "testing"

func TestIsHostPort(t *testing.T) {
	cases := []struct {
		endpoint string
		want     bool
	}{
		{"localhost:7297", true},
		{"127.0.0.1:1", true},
		{"[::1]:1", true},
		{"[::]:7297", true},
		{"example.test:443", true},
		{"", false},
		{":7297", false},
		{"localhost", false},
		{"localhost:", false},
		{"localhost:abc", false},
		{"localhost:7297x", false},
		{"C:\\WINDOWS\\Temp\\g.sock", false},
		{"C:\\WINDOWS\\Temp\\dir:name\\g.sock", false},
		{"D:/x.sock", false},
		{"D:/dir:name/x.sock", false},
		{"\\\\server\\share\\x.sock", false},
		{`\\.\pipe\g.sock`, false},
		{"/tmp/g.sock", false},
		{"unix:///tmp/g.sock", false},
	}
	for _, c := range cases {
		if got := isHostPort(c.endpoint); got != c.want {
			t.Errorf("isHostPort(%q) = %v, want %v", c.endpoint, got, c.want)
		}
	}
}

func TestGatewayTransportSocketPaths(t *testing.T) {
	cases := []struct {
		endpoint string
		wsURL    string
	}{
		{"C:\\WINDOWS\\Temp\\g.sock", "ws://localhost/api/control"},
		{"D:/x.sock", "ws://localhost/api/control"},
		{"\\\\server\\share\\x.sock", "ws://localhost/api/control"},
		{"/tmp/g.sock", "ws://localhost/api/control"},
		{"unix:///tmp/g.sock", "ws://localhost/api/control"},
		{"localhost:7297", "ws://localhost:7297/api/control"},
		{"127.0.0.1:1", "ws://127.0.0.1:1/api/control"},
		{"[::1]:1", "ws://[::1]:1/api/control"},
		{"http://127.0.0.1:7297", "ws://127.0.0.1:7297/api/control"},
		{"https://127.0.0.1:7297", "wss://127.0.0.1:7297/api/control"},
	}
	for _, c := range cases {
		if _, got := gatewayTransport(c.endpoint); got != c.wsURL {
			t.Errorf("gatewayTransport(%q) URL = %q, want %q", c.endpoint, got, c.wsURL)
		}
	}
}
