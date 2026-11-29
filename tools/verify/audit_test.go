package main

import "testing"

func TestAuditHelpers(t *testing.T) {
	if got := auditArch("darwin"); got != "arm64" {
		t.Errorf("auditArch(darwin) = %q, want arm64", got)
	}
	for _, goos := range []string{"linux", "windows"} {
		if got := auditArch(goos); got != "amd64" {
			t.Errorf("auditArch(%s) = %q, want amd64", goos, got)
		}
	}

	if got := filepathSlash(`internal\rex\server.go`); got != "internal/rex/server.go" {
		t.Errorf("filepathSlash = %q", got)
	}

	for _, path := range []string{"ios/tailnet/a.go", "web/tailnet/a.go", "web/jsbridge/a.go", "web/wsclient/a.go"} {
		if !blind(path) {
			t.Errorf("blind(%q) = false, want true", path)
		}
	}
	for _, path := range []string{"internal/rex/server.go", "app.go", "tools/verify/main.go"} {
		if blind(path) {
			t.Errorf("blind(%q) = true, want false", path)
		}
	}

	line := `internal/rex/session.go:1124:6: unreachable func: session.paste`
	m := deadcodeFinding.FindStringSubmatch(line)
	if m == nil {
		t.Fatalf("deadcodeFinding did not match %q", line)
	}
	f := deadFinding{path: filepathSlash(m[1]), line: m[2], name: m[4]}
	if got := f.String(); got != "internal/rex/session.go:1124: session.paste" {
		t.Errorf("deadFinding.String() = %q", got)
	}
}
