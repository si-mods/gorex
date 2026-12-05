package main

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"

	"gorex/internal/cli"
)

func isolateAgentHome(t *testing.T) string {
	t.Helper()
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	t.Setenv("APPDATA", filepath.Join(home, "AppData", "Roaming"))
	t.Setenv("CLAUDE_CONFIG_DIR", "")
	t.Setenv("CODEX_HOME", "")
	t.Setenv("XDG_CONFIG_HOME", "")
	t.Setenv("PI_CODING_AGENT_DIR", "")
	return home
}

func TestIntegrationsSettingsView(t *testing.T) {
	isolateSettings(t, "")
	home := isolateAgentHome(t)
	for _, dir := range []string{
		filepath.Join(home, ".claude"),
		filepath.Join(home, ".gemini", "antigravity-cli"),
	} {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	oldSection := settingsUI.section
	resetIntegrationsUI()
	t.Cleanup(func() {
		settingsUI.section = oldSection
		resetIntegrationsUI()
		settingsUI.toast = toastSlot{}
	})

	registerFonts()
	a := &App{st: &store{}}
	settingsUI.section = "appearance"
	tt := ui.NewTester(a.settingsViewRoot, 780, 540)
	tt.Frame()

	// Navigate via the sidebar Integrations tab.
	tab, ok := tt.AccessByRole(ui.RoleTab, "Integrations")
	if !ok {
		t.Fatalf("no Integrations tab in sidebar; texts %q", tt.Texts())
	}
	tt.ClickAt(ui.Point{X: tab.Bounds.X + tab.Bounds.W/2, Y: tab.Bounds.Y + tab.Bounds.H/2})
	tt.Frame()

	for _, want := range []string{
		"Coding Agents",
		"Integrate with available agents",
		"Installs a GoRex skill and session hooks for supported agents.",
		"Auto-name panes",
	} {
		if !tt.HasText(want) {
			t.Fatalf("missing text %q; texts %q", want, tt.Texts())
		}
	}

	clickSwitch := func(label string) {
		t.Helper()
		sw, ok := tt.AccessByRole(ui.RoleSwitch, label)
		if !ok {
			t.Fatalf("no switch %q; texts %q", label, tt.Texts())
		}
		tt.ClickAt(ui.Point{X: sw.Bounds.X + sw.Bounds.W/2, Y: sw.Bounds.Y + sw.Bounds.H/2})
		tt.Frame()
	}

	// Turn integration on: installs skill and SessionStart hooks with pane naming enabled by default.
	clickSwitch("Integrate with available agents")
	if !integrationsUI.status.Integrated || !integrationsUI.status.PaneNaming {
		t.Fatalf("after enabling integration: status = %+v", integrationsUI.status)
	}
	agyHooksPath := filepath.Join(home, ".gemini", "config", "hooks.json")
	raw, err := os.ReadFile(agyHooksPath)
	if err != nil {
		t.Fatalf("read agy hooks.json: %v", err)
	}
	if !strings.Contains(string(raw), "--feature-pane-naming=true") {
		t.Fatalf("agy hooks.json missing pane-naming=true:\n%s", string(raw))
	}

	// Toggle Auto-name panes off while keeping integration enabled.
	clickSwitch("Auto-name panes")
	if !integrationsUI.status.Integrated || integrationsUI.status.PaneNaming {
		t.Fatalf("after disabling pane naming: status = %+v", integrationsUI.status)
	}
	raw, err = os.ReadFile(agyHooksPath)
	if err != nil {
		t.Fatalf("read agy hooks.json after toggle: %v", err)
	}
	if !strings.Contains(string(raw), "--feature-pane-naming=false") {
		t.Fatalf("agy hooks.json missing pane-naming=false:\n%s", string(raw))
	}

	// Turn integration off: removes GoRex skill and hooks.
	clickSwitch("Integrate with available agents")
	if integrationsUI.status.Integrated || integrationsUI.status.PaneNaming {
		t.Fatalf("after disabling integration: status = %+v", integrationsUI.status)
	}

	// A hard error from a mutation must remain visible inline after status refresh.
	a.applyIntegrationResult(cli.IntegrationResult{}, errors.New("permission denied"), true, false)
	if integrationsUI.err != "permission denied" {
		t.Fatalf("hard error was cleared after refresh: got %q", integrationsUI.err)
	}
}
