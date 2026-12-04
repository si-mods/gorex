package cli

import (
	"path/filepath"
	"strings"
	"testing"
)

func TestAgentIntegrationLifecycle(t *testing.T) {
	home := tempHome(t)
	mkdirs(t,
		filepath.Join(home, ".claude"),
		filepath.Join(home, ".gemini", "antigravity-cli"),
	)

	// Initially nothing is installed.
	st, err := AgentIntegrationStatus()
	if err != nil {
		t.Fatalf("AgentIntegrationStatus: %v", err)
	}
	if st.Integrated || st.PaneNaming {
		t.Fatalf("initial status = %+v, want not integrated", st)
	}

	// Setup with pane naming enabled installs skills and hooks.
	res, err := SetupAgentIntegrations(true)
	if err != nil {
		t.Fatalf("SetupAgentIntegrations(true): %v", err)
	}
	if len(res.Conflicts) != 0 {
		t.Fatalf("unexpected conflicts: %v", res.Conflicts)
	}
	if !res.Status.Integrated || !res.Status.PaneNaming {
		t.Fatalf("after setup(true): %+v", res.Status)
	}
	agyHooks := readFile(t, filepath.Join(home, ".gemini", "config", "hooks.json"))
	if !strings.Contains(agyHooks, "--feature-pane-naming=true") {
		t.Fatalf("agy hooks.json missing pane-naming=true:\n%s", agyHooks)
	}

	// Switching pane naming off updates the hooks while staying integrated.
	res, err = SetupAgentIntegrations(false)
	if err != nil {
		t.Fatalf("SetupAgentIntegrations(false): %v", err)
	}
	if !res.Status.Integrated || res.Status.PaneNaming {
		t.Fatalf("after setup(false): %+v", res.Status)
	}
	agyHooks = readFile(t, filepath.Join(home, ".gemini", "config", "hooks.json"))
	if !strings.Contains(agyHooks, "--feature-pane-naming=false") {
		t.Fatalf("agy hooks.json missing pane-naming=false:\n%s", agyHooks)
	}

	// Remove uninstalls GoRex's skill and hooks.
	res, err = RemoveAgentIntegrations()
	if err != nil {
		t.Fatalf("RemoveAgentIntegrations: %v", err)
	}
	if res.Status.Integrated || res.Status.PaneNaming {
		t.Fatalf("after remove: %+v", res.Status)
	}
}

func TestAgentIntegrationConflictPreserved(t *testing.T) {
	home := tempHome(t)
	mkdirs(t, filepath.Join(home, ".gemini", "antigravity-cli"))
	hooksPath := filepath.Join(home, ".gemini", "config", "hooks.json")
	writeFile(t, hooksPath, "{not valid json")

	res, err := SetupAgentIntegrations(true)
	if err != nil {
		t.Fatalf("SetupAgentIntegrations returned hard error: %v", err)
	}
	if len(res.Conflicts) == 0 {
		t.Fatalf("expected conflict for malformed hooks.json, got %+v", res)
	}
	if got := readFile(t, hooksPath); got != "{not valid json" {
		t.Fatalf("malformed hooks.json was overwritten: %q", got)
	}
}
