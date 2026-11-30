package rex

import "testing"

func TestParseSSHAddress(t *testing.T) {
	valid := []struct {
		raw       string
		user      string
		host      string
		port      int
		socket    string
		canonical string
	}{
		{
			raw:       "ssh://alice@alice-laptop",
			user:      "alice",
			host:      "alice-laptop",
			canonical: "ssh://alice@alice-laptop",
		},
		{
			raw:       "ssh://alice-laptop",
			host:      "alice-laptop",
			canonical: "ssh://alice-laptop",
		},
		{
			raw:       "ssh://alice@alice-laptop:2222",
			user:      "alice",
			host:      "alice-laptop",
			port:      2222,
			canonical: "ssh://alice@alice-laptop:2222",
		},
		{
			raw:       "ssh://alice@alice-laptop:2222/run/gorex/server.sock",
			user:      "alice",
			host:      "alice-laptop",
			port:      2222,
			socket:    "/run/gorex/server.sock",
			canonical: "ssh://alice@alice-laptop:2222/run/gorex/server.sock",
		},
		{
			raw:       "ssh://alice%40example.com@alice-laptop/tmp/my%20dir/server.sock",
			user:      "alice@example.com",
			host:      "alice-laptop",
			socket:    "/tmp/my dir/server.sock",
			canonical: "ssh://alice@example.com@alice-laptop/tmp/my%20dir/server.sock",
		},
		{
			raw:       "ssh://[::1]:2222",
			host:      "::1",
			port:      2222,
			canonical: "ssh://[::1]:2222",
		},
		{
			raw:       "SSH://alice@192.0.2.10/",
			user:      "alice",
			host:      "192.0.2.10",
			canonical: "ssh://alice@192.0.2.10",
		},
	}

	for _, tc := range valid {
		got, err := ParseSSHAddress(tc.raw)
		if err != nil {
			t.Errorf("ParseSSHAddress(%q) unexpected error: %v", tc.raw, err)
			continue
		}
		if got.User != tc.user || got.Host != tc.host || got.Port != tc.port || got.Socket != tc.socket {
			t.Errorf("ParseSSHAddress(%q) = %+v, want user=%q host=%q port=%d socket=%q",
				tc.raw, got, tc.user, tc.host, tc.port, tc.socket)
		}
		if got.Canonical() != tc.canonical {
			t.Errorf("ParseSSHAddress(%q).Canonical() = %q, want %q", tc.raw, got.Canonical(), tc.canonical)
		}
		if !ValidRemoteAddress(tc.raw) {
			t.Errorf("ValidRemoteAddress(%q) = false, want true", tc.raw)
		}
	}

	invalid := []string{
		"http://alice-laptop",
		"ssh://",
		"ssh://@alice-laptop",
		"ssh://alice:secret@alice-laptop",
		"ssh://alice%3Asecret@alice-laptop",
		"ssh://alice%3asecret@alice-laptop",
		"ssh://alice@alice-laptop?foo=bar",
		"ssh://alice@alice-laptop#frag",
		"ssh://alice@alice laptop",
		"ssh://alice@alice-laptop\n",
		"ssh://-oProxyCommand=bad",
		"ssh://-l@alice-laptop",
		"ssh://alice@alice-laptop:0",
		"ssh://alice@alice-laptop:70000",
		"ssh://alice@alice-laptop:abc",
		"ssh://::1",
	}
	for _, raw := range invalid {
		if _, err := ParseSSHAddress(raw); err == nil {
			t.Errorf("ParseSSHAddress(%q) succeeded, want error", raw)
		}
		if ValidRemoteAddress(raw) {
			t.Errorf("ValidRemoteAddress(%q) = true, want false", raw)
		}
	}
}

func TestBuildSSHAddress(t *testing.T) {
	valid := []struct {
		user, host, port, socket string
		canonical                string
		target                   string
	}{
		{"", "alice-laptop", "", "", "ssh://alice-laptop", "alice-laptop"},
		{"alice", "alice-laptop", "", "", "ssh://alice@alice-laptop", "alice@alice-laptop"},
		{"alice", "alice-laptop", "2222", "", "ssh://alice@alice-laptop:2222", "alice@alice-laptop"},
		{"alice", "alice-laptop", "2222", "/run/gorex/server.sock", "ssh://alice@alice-laptop:2222/run/gorex/server.sock", "alice@alice-laptop"},
		{"", "::1", "2222", "", "ssh://[::1]:2222", "::1"},
		{"", "[::1]", "", "", "ssh://[::1]", "::1"},
		{"alice@example.com", "192.0.2.10", "", "/tmp/my dir/server.sock", "ssh://alice@example.com@192.0.2.10/tmp/my%20dir/server.sock", "alice@example.com@192.0.2.10"},
	}
	for _, tc := range valid {
		got, err := BuildSSHAddress(tc.user, tc.host, tc.port, tc.socket)
		if err != nil {
			t.Errorf("BuildSSHAddress(%q, %q, %q, %q) unexpected error: %v", tc.user, tc.host, tc.port, tc.socket, err)
			continue
		}
		if got.Canonical() != tc.canonical {
			t.Errorf("Canonical() = %q, want %q", got.Canonical(), tc.canonical)
		}
		if got.Target() != tc.target {
			t.Errorf("Target() = %q, want %q", got.Target(), tc.target)
		}
	}

	invalid := []struct {
		name                     string
		user, host, port, socket string
	}{
		{"empty host", "alice", "", "", ""},
		{"host with port", "alice", "alice-laptop:2222", "", ""},
		{"host with user", "", "alice@alice-laptop", "", ""},
		{"host with path", "", "alice-laptop/run/sock", "", ""},
		{"host leading dash", "", "-oProxyCommand=bad", "", ""},
		{"bad port zero", "alice", "alice-laptop", "0", ""},
		{"bad port high", "alice", "alice-laptop", "70000", ""},
		{"bad port text", "alice", "alice-laptop", "ssh", ""},
		{"user with password", "alice:secret", "alice-laptop", "", ""},
		{"user leading dash", "-l", "alice-laptop", "", ""},
		{"relative socket", "alice", "alice-laptop", "", "run/gorex.sock"},
		{"root socket", "alice", "alice-laptop", "", "/"},
		{"socket with query", "alice", "alice-laptop", "", "/run/gorex.sock?x=1"},
	}
	for _, tc := range invalid {
		if _, err := BuildSSHAddress(tc.user, tc.host, tc.port, tc.socket); err == nil {
			t.Errorf("%s: BuildSSHAddress(%q, %q, %q, %q) succeeded, want error", tc.name, tc.user, tc.host, tc.port, tc.socket)
		}
	}
}
