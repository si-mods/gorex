package main

import (
	"context"
	"image/png"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"gorex/internal/rex"
	"gorex/locales"
)

func TestValidateHostSSH(t *testing.T) {
	if msg := validateHost("ssh://alice@alice-laptop", "Alice Laptop", "", nil); msg != "" {
		t.Fatalf("validateHost valid ssh:// without pairAs = %q, want empty", msg)
	}
	if msg := validateHost("ssh://alice@alice-laptop:2222/run/gorex/server.sock", "Alice Laptop", "", nil); msg != "" {
		t.Fatalf("validateHost valid ssh:// with port and socket = %q, want empty", msg)
	}
	if msg := validateHost("ssh://alice:secret@alice-laptop", "Alice Laptop", "", nil); msg == "" {
		t.Fatal("validateHost ssh:// with password succeeded, want error")
	}
	if msg := validateHost("ssh://alice%3Asecret@alice-laptop", "Alice Laptop", "", nil); msg != locales.HostsBadSSHAddress() {
		t.Fatalf("validateHost ssh:// with encoded password = %q, want localized %q", msg, locales.HostsBadSSHAddress())
	}
}

func TestHostsCommandAddAndRm(t *testing.T) {
	t.Setenv("GOREX_DIR", t.TempDir())
	origDial := dialHost
	dialHost = func(ctx context.Context, _ string) (*rex.Client, error) {
		<-ctx.Done()
		return nil, ctx.Err()
	}
	t.Cleanup(func() { dialHost = origDial })
	a := &App{}
	t.Cleanup(func() { a.stopHosts() })

	res := a.command(rex.LayoutCommand{
		Op:           "hosts.add",
		Name:         "Alice Laptop",
		Host:         "ssh://alice@alice-laptop",
		ForwardAgent: true,
	})
	if res.Code != "" || res.New == "" {
		t.Fatalf("hosts.add failed: %+v", res)
	}
	if len(a.hosts) != 1 || a.hosts[0].Name != "Alice Laptop" || !a.hosts[0].ForwardAgent {
		t.Fatalf("a.hosts = %+v", a.hosts)
	}

	dup := a.command(rex.LayoutCommand{Op: "hosts.add", Name: "Alice Laptop", Host: "ssh://bob@bob-box"})
	if dup.Code != "name_taken" {
		t.Fatalf("duplicate name = %+v, want name_taken", dup)
	}

	rm := a.command(rex.LayoutCommand{Op: "hosts.rm", Host: "Alice Laptop"})
	if rm.Code != "" || rm.New != res.New {
		t.Fatalf("hosts.rm failed: %+v", rm)
	}
	if len(a.hosts) != 0 {
		t.Fatalf("expected 0 hosts after hosts.rm, got %d", len(a.hosts))
	}
}

func TestHostsSettingsSSHAndAgentUI(t *testing.T) {
	origPrefs := prefs
	origSection := settingsUI.section
	t.Cleanup(func() {
		prefs = origPrefs
		settingsUI.section = origSection
		closeAddHost()
	})
	prefs.SSHAgentForward = true
	prefs.SSHAgentSocket = "~/Library/Group Containers/2BUA8C4S2C.com.1password/t/agent.sock"
	settingsUI.section = "hosts"

	h := newHostConn(savedHost{
		ID:           "ssh1",
		Name:         "alice-laptop",
		Address:      "ssh://alice@alice-laptop",
		ForwardAgent: true,
	})
	h.state = hostConnected
	h.connectMs = 42
	h.pingMs = 8
	h.hello = rex.Hello{
		Version:      rex.ProtocolVersion,
		Host:         rex.HostInfo{Name: "alice-laptop", OS: "Linux", Model: "Linux x86_64"},
		Capabilities: []string{rex.CapabilitySSHAgent},
	}
	a := &App{hosts: []*hostConn{h}}

	shotDir := os.Getenv("GOREX_SSH_SHOT_DIR")
	for _, dark := range []bool{false, true} {
		mode := "light"
		if dark {
			mode = "dark"
		}
		tt := ui.NewTester(a.settingsView, 780, 620)
		tt.SetDark(dark)
		tt.Frame()
		for _, want := range []string{"alice-laptop", locales.HostsDiagTagSSH(), locales.HostsSSHAgentTitle(), locales.HostsSSHAgentHostToggle()} {
			if !tt.HasText(want) {
				t.Errorf("[%s] missing %q in %v", mode, want, tt.Texts())
			}
		}
		if shotDir != "" {
			if err := os.MkdirAll(shotDir, 0o755); err != nil {
				t.Fatal(err)
			}
			f, err := os.Create(filepath.Join(shotDir, "hosts-ssh-agent-"+mode+".png"))
			if err != nil {
				t.Fatal(err)
			}
			if err := png.Encode(f, tt.Image()); err != nil {
				f.Close()
				t.Fatal(err)
			}
			f.Close()
		}
	}

	// Render Add Remote Host sheet with an ssh:// address (no Pair as field).
	hostsUI.adding = true
	hostsUI.address = "ssh://alice@alice-laptop"
	hostsUI.name = "Alice Laptop"
	hostsUI.stage = addForm
	for _, dark := range []bool{false, true} {
		mode := "light"
		if dark {
			mode = "dark"
		}
		tt := ui.NewTester(a.settingsView, 780, 620)
		tt.SetDark(dark)
		tt.Frame()
		tt.Advance(time.Second)
		if !tt.HasText(locales.HostsAddTitle()) {
			t.Errorf("[%s] missing Add Remote Host title", mode)
		}
		if tt.HasText(locales.HostsPairAs()) {
			t.Errorf("[%s] Pair as field should be hidden for ssh:// address", mode)
		}
		if shotDir != "" {
			f, err := os.Create(filepath.Join(shotDir, "add-ssh-host-"+mode+".png"))
			if err != nil {
				t.Fatal(err)
			}
			if err := png.Encode(f, tt.Image()); err != nil {
				f.Close()
				t.Fatal(err)
			}
			f.Close()
		}
	}
}
