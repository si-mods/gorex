package rex

import (
	"os"
	"path/filepath"
	"testing"
)

func TestParseSSHConfigHosts(t *testing.T) {
	dir := t.TempDir()
	confD := filepath.Join(dir, "config.d")
	if err := os.MkdirAll(confD, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(confD, "extra.conf"), []byte(`
# Included host
Host build-box
  HostName=192.0.2.20
  User=ci
  Port=2222
`), 0o600); err != nil {
		t.Fatal(err)
	}

	mainCfg := filepath.Join(dir, "config")
	if err := os.WriteFile(mainCfg, []byte(`
Include config.d/*.conf

Host *
  ServerAliveInterval 60

Host alice-laptop
  HostName 192.0.2.10
  User alice
  Port 22

Host staging-* !staging-bad prod-box
  User deploy

Match host prod-box
  Port 9999

Host alice-laptop
  User ignored-second-user
`), 0o600); err != nil {
		t.Fatal(err)
	}

	got := ParseSSHConfigHosts(mainCfg, dir)
	if len(got) != 3 {
		t.Fatalf("ParseSSHConfigHosts returned %d hosts (%+v), want 3", len(got), got)
	}
	if got[0].Alias != "build-box" || got[0].Hostname != "192.0.2.20" || got[0].User != "ci" || got[0].Port != 2222 {
		t.Errorf("got[0] = %+v", got[0])
	}
	if got[0].Detail() != "ci@192.0.2.20:2222" {
		t.Errorf("got[0].Detail() = %q, want ci@192.0.2.20:2222", got[0].Detail())
	}
	if got[0].SSHURL() != "ssh://ci@build-box:2222" {
		t.Errorf("got[0].SSHURL() = %q, want ssh://ci@build-box:2222", got[0].SSHURL())
	}
	if got[1].Alias != "alice-laptop" || got[1].Hostname != "192.0.2.10" || got[1].User != "alice" || got[1].Port != 22 {
		t.Errorf("got[1] = %+v", got[1])
	}
	if got[1].Detail() != "alice@192.0.2.10" {
		t.Errorf("got[1].Detail() = %q, want alice@192.0.2.10", got[1].Detail())
	}
	if got[1].SSHURL() != "ssh://alice@alice-laptop" {
		t.Errorf("got[1].SSHURL() = %q, want ssh://alice@alice-laptop", got[1].SSHURL())
	}
	if got[2].Alias != "prod-box" || got[2].User != "deploy" || got[2].Port != 0 {
		t.Errorf("got[2] = %+v (Match block should not override Host port)", got[2])
	}
}
