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
	if msg := validateHost("ssh://alice@alice-laptop", "", "", nil); msg != "" {
		t.Fatalf("validateHost valid ssh:// with empty name = %q, want empty (defaults to target)", msg)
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
	existing := []*hostConn{newHostConn(savedHost{ID: "h1", Name: "alice@alice-laptop", Address: "ssh://alice@alice-laptop"})}
	if msg := validateHost("SSH://alice@alice-laptop/", "Other", "", existing); msg != locales.HostsAlreadySaved() {
		t.Fatalf("validateHost duplicate canonical ssh:// = %q, want %q", msg, locales.HostsAlreadySaved())
	}
}

func TestAddHostSSHStructuredForm(t *testing.T) {
	origSection := settingsUI.section
	origScan := scanSSHConfigHosts
	t.Cleanup(func() {
		settingsUI.section = origSection
		scanSSHConfigHosts = origScan
		closeAddHost()
	})
	settingsUI.section = "hosts"
	scanSSHConfigHosts = func() []rex.SSHConfigHost {
		return []rex.SSHConfigHost{
			{Alias: "alice-laptop", Hostname: "192.0.2.10", User: "alice", Port: 22},
			{Alias: "build-box", Hostname: "192.0.2.20", User: "ci", Port: 2222},
		}
	}

	a := &App{
		hosts: []*hostConn{newHostConn(savedHost{ID: "h1", Name: "alice-laptop", Address: "ssh://alice@alice-laptop"})},
	}
	a.openAddHost()

	// Switch to SSH mode.
	hostsUI.mode = addModeSSH
	tt := ui.NewTester(a.settingsViewRoot, 780, 720)
	tt.Frame()
	tt.Advance(time.Second)

	for _, want := range []string{
		locales.HostsAddModeAddress(),
		locales.HostsAddModeSSH(),
		locales.HostsSSHConfigFound(),
		"alice-laptop",
		locales.HostsAlreadySaved(),
		"build-box",
		"ci@192.0.2.20:2222",
		locales.HostsAddFound(),
		locales.HostsSSHHost(),
		locales.HostsSSHPort(),
		locales.HostsSSHUser(),
		locales.HostsSSHSocket(),
		locales.HostsSSHAuthLabel(),
		locales.HostsSSHAuthValue(),
	} {
		if !tt.HasText(want) {
			t.Errorf("SSH mode missing %q in %v", want, tt.Texts())
		}
	}
	if shotDir := os.Getenv("GOREX_SSH_SHOT_DIR"); shotDir != "" {
		if err := os.MkdirAll(shotDir, 0o755); err != nil {
			t.Fatal(err)
		}
		f, err := os.Create(filepath.Join(shotDir, "add-ssh-aliases-light.png"))
		if err != nil {
			t.Fatal(err)
		}
		if err := png.Encode(f, tt.Image()); err != nil {
			f.Close()
			t.Fatal(err)
		}
		f.Close()
	}
	if tt.HasText(locales.HostsPairAs()) {
		t.Errorf("SSH mode should hide Pair as")
	}
	// Empty hostname does not show required error before submit.
	if tt.HasText(locales.HostsSSHHostRequired()) {
		t.Errorf("empty hostname should not show required error before submit")
	}

	// Clicking Add with empty hostname shows inline required error.
	a.submitHost()
	tt.Frame()
	if !tt.HasText(locales.HostsSSHHostRequired()) {
		t.Errorf("expected %q after empty submit, got %v", locales.HostsSSHHostRequired(), tt.Texts())
	}

	// Invalid values show per-field inline validation errors.
	hostsUI.sshHost = "alice@alice-laptop"
	hostsUI.sshPort = "70000"
	hostsUI.sshUser = "-bad"
	hostsUI.sshSocket = "relative/server.sock"
	tt.Frame()
	for _, want := range []string{
		locales.HostsSSHHostInvalid(),
		locales.HostsSSHPortInvalid(),
		locales.HostsSSHUserInvalid(),
		locales.HostsSSHSocketInvalid(),
	} {
		if !tt.HasText(want) {
			t.Errorf("expected inline validation %q in %v", want, tt.Texts())
		}
	}

	// Pasting an ssh:// URL into Hostname splits it into structured fields.
	hostsUI.sshHost = "ssh://alice@alice-laptop:2222/run/gorex/server.sock"
	splitPastedSSHURL()
	if hostsUI.sshHost != "alice-laptop" || hostsUI.sshPort != "2222" || hostsUI.sshUser != "alice" || hostsUI.sshSocket != "/run/gorex/server.sock" {
		t.Fatalf("splitPastedSSHURL got host=%q port=%q user=%q socket=%q",
			hostsUI.sshHost, hostsUI.sshPort, hostsUI.sshUser, hostsUI.sshSocket)
	}
	if got := addHostDefaultName(); got != "alice@alice-laptop" {
		t.Fatalf("addHostDefaultName() = %q, want alice@alice-laptop", got)
	}
	hostsUI.sshUser = ""
	if got := addHostDefaultName(); got != "alice-laptop" {
		t.Fatalf("addHostDefaultName() without user = %q, want alice-laptop", got)
	}
	tt.Frame()
	for _, unwanted := range []string{
		locales.HostsSSHHostInvalid(),
		locales.HostsSSHPortInvalid(),
		locales.HostsSSHUserInvalid(),
		locales.HostsSSHSocketInvalid(),
	} {
		if tt.HasText(unwanted) {
			t.Errorf("unexpected validation error %q for valid fields", unwanted)
		}
	}
}

func TestHostsCommandAddAndRm(t *testing.T) {
	t.Setenv("GOREX_DIR", t.TempDir())
	dialed := make(chan struct{}, 1)
	dialDone := make(chan struct{})
	origDial := dialHost
	dialHost = func(ctx context.Context, _ string) (*rex.Client, error) {
		select {
		case dialed <- struct{}{}:
		default:
		}
		<-ctx.Done()
		select {
		case <-dialDone:
		default:
			close(dialDone)
		}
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
	select {
	case <-dialed:
	case <-time.After(5 * time.Second):
		t.Fatal("host dial did not start")
	}

	dup := a.command(rex.LayoutCommand{Op: "hosts.add", Name: "Alice Laptop", Host: "ssh://bob@bob-box"})
	if dup.Code != "name_taken" {
		t.Fatalf("duplicate name = %+v, want name_taken", dup)
	}

	rm := a.command(rex.LayoutCommand{Op: "hosts.rm", Host: "Alice Laptop"})
	if rm.Code != "" || rm.New != res.New {
		t.Fatalf("hosts.rm failed: %+v", rm)
	}
	select {
	case <-dialDone:
	case <-time.After(5 * time.Second):
		t.Fatal("host dial did not stop after hosts.rm")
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
		tt := ui.NewTester(a.settingsViewRoot, 780, 620)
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

	// Render Add Remote Host sheet in SSH mode (structured fields, no Pair as).
	hostsUI.adding = true
	hostsUI.mode = addModeSSH
	hostsUI.sshHost = "alice-laptop"
	hostsUI.sshPort = "2222"
	hostsUI.sshUser = "alice"
	hostsUI.sshSocket = ""
	hostsUI.name = ""
	hostsUI.stage = addForm
	for _, dark := range []bool{false, true} {
		mode := "light"
		if dark {
			mode = "dark"
		}
		tt := ui.NewTester(a.settingsViewRoot, 780, 680)
		tt.SetDark(dark)
		tt.Frame()
		tt.Advance(time.Second)
		if !tt.HasText(locales.HostsAddTitle()) {
			t.Errorf("[%s] missing Add Remote Host title", mode)
		}
		if !tt.HasText(locales.HostsSSHHost()) || !tt.HasText(locales.HostsSSHPort()) {
			t.Errorf("[%s] missing structured SSH fields", mode)
		}
		if tt.HasText(locales.HostsPairAs()) {
			t.Errorf("[%s] Pair as field should be hidden in SSH mode", mode)
		}
		if shotDir != "" {
			if err := os.MkdirAll(shotDir, 0o755); err != nil {
				t.Fatal(err)
			}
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

	// Render empty SSH form in zh-Hans to verify CJK placeholders use UI font.
	hostsUI.sshHost, hostsUI.sshPort, hostsUI.sshUser, hostsUI.sshSocket, hostsUI.name = "", "", "", "", ""
	tt := ui.NewTester(a.settingsViewRoot, 780, 680)
	tt.SetLocale("zh-Hans")
	tt.Frame()
	tt.Advance(time.Second)
	if shotDir != "" {
		if err := os.MkdirAll(shotDir, 0o755); err != nil {
			t.Fatal(err)
		}
		f, err := os.Create(filepath.Join(shotDir, "add-ssh-host-zh-light.png"))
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
