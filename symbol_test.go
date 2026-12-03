package main

import (
	"bytes"
	"testing"
)

// TestSettingsIconMatchesGear checks that the settings icon uses the gear SVG
// on non-macOS platforms and maps to the gearshape SF Symbol on macOS.
func TestSettingsIconMatchesGear(t *testing.T) {
	if got := sfSymbols["settings"]; got != "gearshape" {
		t.Fatalf("sfSymbols[%q] = %q, want %q", "settings", got, "gearshape")
	}
	data, err := assets.ReadFile("assets/icons/settings.svg")
	if err != nil {
		t.Fatalf("assets/icons/settings.svg missing: %v", err)
	}
	if !bytes.Contains(data, []byte(`class="lucide lucide-settings"`)) {
		t.Fatalf("assets/icons/settings.svg does not contain the Lucide gear icon")
	}
	if got, term := icon("settings"), icon("terminal"); got == nil || got == term {
		t.Fatalf("icon(%q) fell back to terminal or nil", "settings")
	}
}
