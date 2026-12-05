package main

import (
	"math"
	"path/filepath"
	"runtime"
	"slices"
	"testing"
	"time"

	"gorex/internal/rex"
	"gorex/locales"

	"github.com/egoist/mygo/ui"
)

// TestProjectNoteDropped shows another project: a note about the one the
// window left goes; a note of no project stays.
func TestProjectNoteDropped(t *testing.T) {
	a, tt := newTestApp(t)
	first := a.ws
	setProjectHome(t, a, tt, "", filepath.Join(appTempDir(t, a), "gone"))
	a.folderMissing("")
	if a.note() == nil {
		t.Fatal("no note")
	}
	other := a.st.newTestSpace()
	a.showWorkspace(other)
	tt.Frame()
	if a.errText() != "" {
		t.Errorf("the note of %s stays in %s: %q", first.Name, other.Name, a.errText())
	}
	a.err = "something else"
	a.showWorkspace(first)
	tt.Frame()
	if a.errText() != "something else" {
		t.Errorf("an error of no project went: %q", a.errText())
	}
}

// TestProjectAgentLaunchers verifies that on a host reporting installed
// agent CLIs an open project's New Tab row shows up to three pinned agents'
// glyphs and the chevron's menu lists only the remaining installed agents
// plus the pin submenu, and either opens a tab that runs the agent in the
// project (docs/MOD-010-agent-launchers.md).
func TestProjectAgentLaunchers(t *testing.T) {
	a, tt := newTestApp(t)
	old := prefs
	t.Cleanup(func() { prefs = old })
	prefs = settings{TabPlacement: "left"}

	dir := appTempDir(t, a)
	setProjectHome(t, a, tt, "", dir)
	agentCmd := []string{"/bin/sh", "-c", "sleep 5"}
	if runtime.GOOS == "windows" {
		agentCmd = []string{"cmd.exe", "/c", "ping -n 6 127.0.0.1 >nul"}
	}
	a.st.agents = []rex.AgentInfo{
		{ID: "claude", Name: "Claude Code", Command: agentCmd},
		{ID: "codex", Name: "Codex", Command: agentCmd},
		{ID: "agy", Name: "Antigravity", Command: agentCmd},
		{ID: "omp", Name: "omp", Command: agentCmd},
		{ID: "devin", Name: "Devin", Command: agentCmd},
	}
	tt.Frame()

	if _, ok := tt.Find(locales.CmdNewTab()); !ok {
		t.Fatalf("no New Tab row under the project; texts %q", tt.Texts())
	}
	for _, name := range []string{"Claude Code", "Codex", "Antigravity"} {
		if _, ok := tt.Find(name); !ok {
			t.Fatalf("%s launcher not found in sidebar; texts %q", name, tt.Texts())
		}
	}
	for _, name := range []string{"omp", "Devin"} {
		if _, ok := tt.Find(name); ok {
			t.Fatalf("%s launcher should not appear beyond the 3-glyph cap", name)
		}
	}

	before := len(a.tabs)
	tt.Click("Claude Code")
	tt.Frame()
	if len(a.tabs) != before+1 {
		t.Fatalf("clicking Claude Code launcher opened %d tabs (was %d)", len(a.tabs), before)
	}

	// The chevron's menu lists only installed agents not already shown as
	// glyphs on the row, plus the pin submenu; choosing one opens a tab.
	click(t, tt, "Quick Launchers")
	if m := tt.Menu(); slices.Contains(m, "Claude Code") || slices.Contains(m, "Codex") || slices.Contains(m, "Antigravity") ||
		!slices.Contains(m, "omp") || !slices.Contains(m, "Devin") || !slices.Contains(m, "Quick Launchers") {
		t.Fatalf("the agents' menu %q", m)
	}
	before = len(a.tabs)
	if err := tt.ChooseMenuItem("omp"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if len(a.tabs) != before+1 {
		t.Fatalf("choosing omp in the menu opened %d tabs (was %d)", len(a.tabs), before)
	}

	// Unpinning Claude Code moves it from the row into the chevron's menu
	// and promotes omp onto the row.
	a.toggleProjectLauncher(a.ws, "claude")
	tt.Frame()
	if _, ok := tt.Find("Claude Code"); ok {
		t.Fatalf("Claude Code launcher should be hidden when unpinned")
	}
	if _, ok := tt.Find("omp"); !ok {
		t.Fatalf("omp launcher should be promoted onto the row")
	}
	click(t, tt, "Quick Launchers")
	if m := tt.Menu(); !slices.Contains(m, "Claude Code") || slices.Contains(m, "omp") || !slices.Contains(m, "Devin") || !slices.Contains(m, "Quick Launchers") {
		t.Fatalf("after unpinning claude, the agents' menu %q", m)
	}
	tt.CloseMenu()
	tt.Frame()

	// When all installed agents fit on the row, the chevron's menu keeps
	// only the pin submenu (no duplicate agent items).
	a.st.agents = a.st.agents[:2]
	a.setProjectLaunchers(a.ws, nil)
	tt.Frame()
	if _, ok := tt.Find("Claude Code"); !ok {
		t.Fatalf("Claude Code launcher should reappear after reset")
	}
	click(t, tt, "Quick Launchers")
	if m := tt.Menu(); !slices.Equal(m, []string{"Quick Launchers"}) {
		t.Fatalf("when all installed agents are shown on the row, menu %q; want [Quick Launchers]", m)
	}
}

// TestProjectNewTabRowHover checks that the New Tab button in the project
// sidebar aligns its hover pill's leading edge with the tab rows above it
// (keeping concentric corners with the project group) and paints the hover
// face from that edge, even when sidebar.tabIndent is set.
func TestProjectNewTabRowHover(t *testing.T) {
	a, tt := newTestApp(t)
	old := prefs
	t.Cleanup(func() { prefs = old })
	prefs = settings{TabPlacement: "left"}

	dir := appTempDir(t, a)
	setProjectHome(t, a, tt, "", dir)
	a.st.agents = []rex.AgentInfo{
		{ID: "claude", Name: "Claude Code", Command: []string{"/bin/sh", "-c", "sleep 5"}},
		{ID: "codex", Name: "Codex", Command: []string{"/bin/sh", "-c", "sleep 5"}},
	}
	tt.Frame()

	name, detail := a.tabs[0].label()
	tabRect, ok := tt.Find(name + " " + detail)
	if !ok {
		t.Fatalf("active tab row not found; texts %q", tt.Texts())
	}
	// Use a pinned agent button in the same row for the row's Y coordinate;
	// on Linux the sidebar header also carries a "+" button labeled CmdNewTab.
	claudeRect, ok := tt.Find("Claude Code")
	if !ok {
		t.Fatalf("Claude Code launcher not found; texts %q", tt.Texts())
	}

	// Hovering inside the leading edge aligned with the tab row above
	// (tabRect.X + 4, which sits inside sidebarTabLead) must hit the New Tab
	// button and paint its hover face.
	probeX := tabRect.X + 4
	probeY := claudeRect.Y + claudeRect.H/2
	beforePx := tt.Image().RGBAAt(int(probeX), int(probeY))
	tt.MoveTo(ui.Point{X: probeX, Y: probeY})
	tt.Frame()
	tt.Advance(200 * time.Millisecond)
	tt.Frame()
	afterPx := tt.Image().RGBAAt(int(probeX), int(probeY))
	if afterPx == beforePx {
		t.Fatalf("pixel at (%.0f,%.0f) did not change on hover: stayed %v", probeX, probeY, beforePx)
	}

	// With sidebar.tabIndent set, the hover pill's leading edge stays aligned
	// with the tab row.
	prefs.SidebarTabIndent = 12
	tt.MoveTo(ui.Point{X: 0, Y: 0})
	tt.Frame()
	tt.Advance(200 * time.Millisecond)
	tt.Frame()
	tabIndented, ok := tt.Find(name + " " + detail)
	if !ok {
		t.Fatalf("active tab row not found after indent")
	}
	claudeIndented, ok := tt.Find("Claude Code")
	if !ok {
		t.Fatalf("Claude Code launcher not found after indent")
	}
	if math.Abs(float64(tabIndented.X-tabRect.X)) > 0.5 {
		t.Fatalf("tab row leading edge shifted from %.1f to %.1f", tabRect.X, tabIndented.X)
	}
	probeX = tabIndented.X + 4
	probeY = claudeIndented.Y + claudeIndented.H/2
	beforeIndented := tt.Image().RGBAAt(int(probeX), int(probeY))
	tt.MoveTo(ui.Point{X: probeX, Y: probeY})
	tt.Frame()
	tt.Advance(200 * time.Millisecond)
	tt.Frame()
	afterIndented := tt.Image().RGBAAt(int(probeX), int(probeY))
	if afterIndented == beforeIndented {
		t.Fatalf("indented pixel at (%.0f,%.0f) did not change on hover: stayed %v", probeX, probeY, beforeIndented)
	}
}

// TestEmptyProjectAgentLaunchers verifies that a shown project with zero
// tabs still renders its New Tab quick-launcher row (pinned glyphs and
// chevron menu), can launch an agent from it, can fold/unfold it, and
// omits the row when no agents are detected (docs/MOD-010-agent-launchers.md).
func TestEmptyProjectAgentLaunchers(t *testing.T) {
	a, tt := newTestApp(t)
	old := prefs
	t.Cleanup(func() { prefs = old })
	prefs = settings{TabPlacement: "left", Animation: "off"}

	dir := appTempDir(t, a)
	setProjectHome(t, a, tt, "", dir)
	agentCmd := []string{"/bin/sh", "-c", "sleep 5"}
	if runtime.GOOS == "windows" {
		agentCmd = []string{"cmd.exe", "/c", "ping -n 6 127.0.0.1 >nul"}
	}
	a.st.agents = []rex.AgentInfo{
		{ID: "claude", Name: "Claude Code", Command: agentCmd},
		{ID: "codex", Name: "Codex", Command: agentCmd},
		{ID: "agy", Name: "Antigravity", Command: agentCmd},
		{ID: "omp", Name: "omp", Command: agentCmd},
	}

	// Close the project's only tab so the project is shown with zero tabs.
	a.closeTab(a.tab())
	tt.Frame()
	if len(a.tabs) != 0 || a.ws.tabCount() != 0 {
		t.Fatalf("expected empty project, got %d tabs (%d on workspace)", len(a.tabs), a.ws.tabCount())
	}

	for _, name := range []string{"Claude Code", "Codex", "Antigravity", "Quick Launchers"} {
		if _, ok := tt.Find(name); !ok {
			t.Fatalf("%s launcher not found under empty project; texts %q", name, tt.Texts())
		}
	}

	// Clicking a pinned glyph opens a tab in the empty project.
	tt.Click("Claude Code")
	tt.Frame()
	if len(a.tabs) != 1 {
		t.Fatalf("clicking Claude Code on empty project opened %d tabs; want 1", len(a.tabs))
	}

	// Back to empty: choosing a remaining agent from the chevron menu opens a tab.
	a.closeTab(a.tab())
	tt.Frame()
	click(t, tt, "Quick Launchers")
	if m := tt.Menu(); !slices.Contains(m, "omp") || !slices.Contains(m, "Quick Launchers") {
		t.Fatalf("empty project chevron menu %q", m)
	}
	if err := tt.ChooseMenuItem("omp"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if len(a.tabs) != 1 {
		t.Fatalf("choosing omp from empty project menu opened %d tabs; want 1", len(a.tabs))
	}

	// Collapsing the empty project hides the launcher row; reopening restores it.
	a.closeTab(a.tab())
	tt.Frame()
	key := openKey(a.ws.host, a.ws.ID)
	setRowOpen(key, false)
	tt.Frame()
	if _, ok := tt.Find("Claude Code"); ok {
		t.Fatalf("Claude Code launcher should hide when empty project is collapsed")
	}
	setRowOpen(key, true)
	tt.Frame()
	if _, ok := tt.Find("Claude Code"); !ok {
		t.Fatalf("Claude Code launcher should reappear when empty project is reopened")
	}

	// With zero detected agents, the empty project has neither launchers nor a fold chevron.
	a.st.agents = nil
	tt.Frame()
	if _, ok := tt.Find("Quick Launchers"); ok {
		t.Fatalf("Quick Launchers should not appear with zero agents")
	}
	if _, ok := tt.Find(locales.ProjectsTabsOf(a.ws.Name)); ok {
		t.Fatalf("disclosure chevron should not appear on empty project with zero agents")
	}
}

// TestNoProjectAgentLaunchers verifies that the shown No Project group
// renders its New Tab quick-launcher row when agents are detected (both with
// open tabs and when empty), exposes Quick Launchers in its context menu,
// folds/unfolds it, and omits the row and chevron when no agents are detected.
func TestNoProjectAgentLaunchers(t *testing.T) {
	a, tt := newTestApp(t)
	old := prefs
	t.Cleanup(func() { prefs = old })
	prefs = settings{TabPlacement: "left", Animation: "off"}

	if a.ws == nil || a.ws.Dir != "" {
		t.Fatalf("expected default workspace to be No Project (Dir == \"\"), got %+v", a.ws)
	}
	agentCmd := []string{"/bin/sh", "-c", "sleep 5"}
	if runtime.GOOS == "windows" {
		agentCmd = []string{"cmd.exe", "/c", "ping -n 6 127.0.0.1 >nul"}
	}
	a.st.agents = []rex.AgentInfo{
		{ID: "claude", Name: "Claude Code", Command: agentCmd},
		{ID: "codex", Name: "Codex", Command: agentCmd},
		{ID: "agy", Name: "Antigravity", Command: agentCmd},
		{ID: "omp", Name: "omp", Command: agentCmd},
	}
	tt.Frame()

	// With a tab open, the New Tab row renders with the localized No Project
	// label, pinned glyphs, and Quick Launchers.
	for _, name := range []string{"Claude Code", "Codex", "Antigravity", "Quick Launchers"} {
		if _, ok := tt.Find(name); !ok {
			t.Fatalf("%s launcher not found under No Project; texts %q", name, tt.Texts())
		}
	}
	claudeRect, _ := tt.Find("Claude Code")
	if !slices.Contains(tt.Texts(), locales.CmdNewTab()) {
		t.Fatalf("no New Tab text under No Project; texts %q", tt.Texts())
	}
	wantRowLabel := locales.ProjectsNewTabIn(locales.ProjectsNoProject())
	hasRowLabel := false
	for _, info := range tt.AccessAll() {
		if info.Name == wantRowLabel && info.Bounds.H > 0 && info.Bounds.Y <= claudeRect.Y && claudeRect.Y <= info.Bounds.Y+info.Bounds.H {
			hasRowLabel = true
			break
		}
	}
	if !hasRowLabel {
		t.Fatalf("New Tab row missing label %q at Y=%.1f", wantRowLabel, claudeRect.Y)
	}

	// Clicking a pinned glyph opens a new tab in No Project.
	before := len(a.tabs)
	tt.Click("Claude Code")
	tt.Frame()
	if len(a.tabs) != before+1 || a.ws.Dir != "" {
		t.Fatalf("clicking Claude Code opened %d tabs (was %d) in Dir=%q", len(a.tabs), before, a.ws.Dir)
	}

	// Closing all tabs so No Project is empty still renders the quick launcher
	// row, and choosing omp from the chevron menu opens a tab.
	for len(a.tabs) > 0 {
		a.closeTab(a.tab())
	}
	tt.Frame()
	if len(a.tabs) != 0 || a.ws.tabCount() != 0 {
		t.Fatalf("expected empty No Project, got %d tabs (%d on workspace)", len(a.tabs), a.ws.tabCount())
	}
	for _, name := range []string{"Claude Code", "Codex", "Antigravity", "Quick Launchers"} {
		if _, ok := tt.Find(name); !ok {
			t.Fatalf("%s launcher not found under empty No Project; texts %q", name, tt.Texts())
		}
	}
	click(t, tt, "Quick Launchers")
	if m := tt.Menu(); !slices.Contains(m, "omp") || !slices.Contains(m, "Quick Launchers") {
		t.Fatalf("No Project chevron menu %q", m)
	}
	if err := tt.ChooseMenuItem("omp"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if len(a.tabs) != 1 || a.ws.Dir != "" {
		t.Fatalf("choosing omp from No Project menu opened %d tabs in Dir=%q; want 1", len(a.tabs), a.ws.Dir)
	}

	// Right-clicking No Project includes Quick Launchers in its context menu.
	rightClick(t, tt, locales.ProjectsNoProject())
	if m := tt.Menu(); !slices.Contains(m, locales.ProjectQuickLaunchers()) {
		t.Fatalf("No Project context menu %q missing %q", m, locales.ProjectQuickLaunchers())
	}
	tt.CloseMenu()
	tt.Frame()

	// Unpinning Claude Code hides it and promotes omp onto the row; resetting
	// restores Claude Code.
	a.toggleProjectLauncher(a.ws, "claude")
	tt.Frame()
	if _, ok := tt.Find("Claude Code"); ok {
		t.Fatalf("Claude Code launcher should be hidden when unpinned")
	}
	if _, ok := tt.Find("omp"); !ok {
		t.Fatalf("omp launcher should be promoted onto the row")
	}
	a.setProjectLaunchers(a.ws, nil)
	tt.Frame()
	if _, ok := tt.Find("Claude Code"); !ok {
		t.Fatalf("Claude Code launcher should reappear after reset")
	}

	// Collapsing and reopening No Project hides and restores the launcher row.
	for len(a.tabs) > 0 {
		a.closeTab(a.tab())
	}
	tt.Frame()
	key := openKey(a.ws.host, a.ws.ID)
	setRowOpen(key, false)
	tt.Frame()
	if _, ok := tt.Find("Claude Code"); ok {
		t.Fatalf("Claude Code launcher should hide when No Project is collapsed")
	}
	setRowOpen(key, true)
	tt.Frame()
	if _, ok := tt.Find("Claude Code"); !ok {
		t.Fatalf("Claude Code launcher should reappear when No Project is reopened")
	}

	// With zero detected agents and zero tabs, Quick Launchers and the
	// disclosure chevron do not appear.
	a.st.agents = nil
	tt.Frame()
	if _, ok := tt.Find("Quick Launchers"); ok {
		t.Fatalf("Quick Launchers should not appear with zero agents")
	}
	if _, ok := tt.Find(locales.ProjectsTabsOf(locales.ProjectsNoProject())); ok {
		t.Fatalf("disclosure chevron should not appear on empty No Project with zero agents")
	}
}
