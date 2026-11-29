package main

import (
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
