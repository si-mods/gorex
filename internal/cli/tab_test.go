package cli

import (
	"encoding/json"
	"runtime"
	"strings"
	"testing"

	"gorex/internal/layout"
	"gorex/internal/rex"
)

type tabNewFields struct {
	Session   string `json:"session"`
	Project   string `json:"project"`
	ProjectID string `json:"projectId"`
	Tab       string `json:"tab"`
	Name      string `json:"name"`
}

func tabCreated(t *testing.T, args ...string) tabNewFields {
	t.Helper()
	code, _, out, errOut := runMain(t, append([]string{"tab", "new", "--json"}, args...)...)
	if code != ExitOK {
		t.Fatalf("tab new %v: code=%d err=%s", args, code, errOut)
	}
	var got tabNewFields
	if err := json.Unmarshal([]byte(out), &got); err != nil || got.Session == "" {
		t.Fatalf("tab new --json %q: %v", out, err)
	}
	return got
}

func layoutOf(t *testing.T, c *rex.Client) *layout.Store {
	t.Helper()
	raw, err := c.Layout()
	if err != nil {
		t.Fatal(err)
	}
	st := layout.Parse(raw)
	return &st
}

// TestTabNewPlacesInActiveProject is the issue's acceptance: the session
// `tab new` prints is a tab of the project, never an orphan, with the tab
// and label in --json.
func TestTabNewPlacesInActiveProject(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("uses sh")
	}
	c := startServer(t)
	ids := seedProjects(t, c, "alpha", "beta")
	if res, err := c.Command(rex.LayoutCommand{Op: "windows.set", Spaces: []string{ids["beta"]}}); err != nil || res.Code != "" {
		t.Fatalf("windows.set: %v %+v", err, res)
	}

	got := tabCreated(t, "--name", "build", "--", "sh")
	if got.Project != "beta" || got.ProjectID != ids["beta"] || got.Tab == "" || got.Name != "build" {
		t.Fatalf("tab new --json = %+v, want project beta (%s)", got, ids["beta"])
	}
	st := layoutOf(t, c)
	if !projectHasSID(st, ids["beta"], got.Session) {
		t.Fatalf("session %s not placed in beta: %+v", got.Session, st)
	}
	tab, w := findTab(st, got.Tab)
	if tab == nil || w == nil || w.ID != ids["beta"] || tab.Name != "build" {
		t.Fatalf("tab %s of --json not a tab of beta: tab=%+v project=%+v", got.Tab, tab, w)
	}
	if sids := tabSIDs(tab); len(sids) != 1 || sids[0] != got.Session {
		t.Fatalf("tab %s panes = %v, want [%s]", got.Tab, sids, got.Session)
	}

	// Without --json the command prints the session ID alone.
	code, _, out, errOut := runMain(t, "tab", "new", "--project", "alpha", "--", "sh")
	if code != ExitOK {
		t.Fatalf("tab new plain: code=%d err=%s", code, errOut)
	}
	sid := strings.TrimSpace(out)
	if sid == "" || strings.ContainsAny(sid, " \t\n") {
		t.Fatalf("tab new printed %q, want one session ID", out)
	}
	if !projectHasSID(layoutOf(t, c), ids["alpha"], sid) {
		t.Fatalf("plain session %s not in alpha", sid)
	}

	// The tab is visible to tab list as well.
	entities := tabListJSON(t, "--project", "beta")
	if len(entities) != 2 {
		t.Fatalf("tab list beta = %+v, want beta's two tabs", entities)
	}
	found := false
	for _, e := range entities {
		if e.ID == got.Tab && len(e.Sessions) == 1 && e.Sessions[0] == got.Session {
			found = true
		}
	}
	if !found {
		t.Fatalf("tab list does not show tab %s: %+v", got.Tab, entities)
	}
}

// TestTabNewProjectByFlag checks --project by exact name and by ID.
func TestTabNewProjectByFlag(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("uses sh")
	}
	c := startServer(t)
	ids := seedProjects(t, c, "alpha", "beta")
	for _, target := range []string{"alpha", ids["alpha"]} {
		got := tabCreated(t, "--project", target, "--", "sh")
		if got.ProjectID != ids["alpha"] || got.Project != "alpha" {
			t.Fatalf("tab new --project %s = %+v, want alpha (%s)", target, got, ids["alpha"])
		}
		if !projectHasSID(layoutOf(t, c), ids["alpha"], got.Session) {
			t.Fatalf("tab new --project %s session %s not in alpha", target, got.Session)
		}
	}
}

// TestTabNewDefaultProject checks the default is the caller's project, else
// the project an open window shows, and that no context is an error.
func TestTabNewDefaultProject(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("uses sh")
	}
	c := startServer(t)
	ids := seedProjects(t, c, "alpha", "beta")
	if res, err := c.Command(rex.LayoutCommand{Op: "windows.set", Spaces: []string{ids["beta"]}}); err != nil || res.Code != "" {
		t.Fatalf("windows.set: %v %+v", err, res)
	}

	// A shell inside an alpha pane defaults to alpha, even with beta shown.
	alphaTab := layoutOf(t, c).Space(ids["alpha"]).Tabs[0]
	t.Setenv("GOREX_SESSION", alphaTab.Root.SID)
	if got := tabCreated(t, "--", "sh"); got.ProjectID != ids["alpha"] {
		t.Fatalf("tab new from GOREX_SESSION = %+v, want alpha", got)
	}

	// With no caller session, the window's project wins.
	t.Setenv("GOREX_SESSION", "")
	if got := tabCreated(t, "--", "sh"); got.ProjectID != ids["beta"] {
		t.Fatalf("tab new with window = %+v, want beta", got)
	}

	// With neither, it errors with the project list and starts nothing.
	if res, err := c.Command(rex.LayoutCommand{Op: "windows.set", Spaces: nil}); err != nil || res.Code != "" {
		t.Fatalf("windows.set clear: %v %+v", err, res)
	}
	before, _ := c.List()
	code, _, _, errOut := runMain(t, "tab", "new", "--", "sh")
	if code != ExitTarget || !strings.Contains(errOut, "no active project") || !strings.Contains(errOut, "alpha") || !strings.Contains(errOut, "beta") {
		t.Fatalf("tab new without context: code=%d err=%q", code, errOut)
	}
	if after, _ := c.List(); len(after) != len(before) {
		t.Fatalf("failed tab new leaked a session: before=%d after=%d", len(before), len(after))
	}
}

// TestTabNewProjectErrors checks an unknown project and a server with no
// project at all.
func TestTabNewProjectErrors(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("uses sh")
	}
	c := startServer(t)
	code, _, _, errOut := runMain(t, "tab", "new", "--", "sh")
	if code != ExitTarget || !strings.Contains(errOut, "no project") {
		t.Fatalf("tab new with no project: code=%d err=%q", code, errOut)
	}

	seedProjects(t, c, "alpha")
	before, _ := c.List()
	code, _, _, errOut = runMain(t, "tab", "new", "--project", "nonexistent", "--", "sh")
	if code != ExitTarget || !strings.Contains(errOut, "no such project") {
		t.Fatalf("tab new --project nonexistent: code=%d err=%q", code, errOut)
	}
	if code, _, _, _ := runMain(t, "tab", "new", "--project", "", "--", "sh"); code != ExitUsage {
		t.Fatalf("tab new --project empty: code=%d, want %d", code, ExitUsage)
	}
	if after, _ := c.List(); len(after) != len(before) {
		t.Fatalf("failed tab new leaked a session: before=%d after=%d", len(before), len(after))
	}
}

func TestTabNewIdempotencyKey(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("uses sh")
	}
	c := startServer(t)
	seedProjects(t, c, "alpha")
	before, _ := c.List()

	first := tabCreated(t, "--project", "alpha", "--idempotency-key", "cli-key-1", "--", "sh")
	second := tabCreated(t, "--project", "alpha", "--idempotency-key", "cli-key-1", "--", "sh")
	if first.Tab != second.Tab || first.Session != second.Session {
		t.Fatalf("idempotent tab new mismatch: first=%+v second=%+v", first, second)
	}
	if infos, _ := c.List(); len(infos) != len(before)+1 {
		t.Fatalf("idempotent tab new created duplicate sessions: before=%d after=%d", len(before), len(infos))
	}
}

func tabSIDs(tab *layout.Tab) []string {
	var sids []string
	for _, r := range tab.Roots() {
		for _, l := range layout.Leaves(r) {
			if l.SID != "" {
				sids = append(sids, l.SID)
			}
		}
	}
	return sids
}

func tabListJSON(t *testing.T, args ...string) []tabJSON {
	t.Helper()
	code, _, out, errOut := runMain(t, append([]string{"tab", "list", "--json"}, args...)...)
	if code != ExitOK {
		t.Fatalf("tab list %v: code=%d err=%s", args, code, errOut)
	}
	var got []tabJSON
	if err := json.Unmarshal([]byte(out), &got); err != nil {
		t.Fatalf("tab list --json %q: %v", out, err)
	}
	return got
}

// TestTabListShape checks every tab's ID, name, project and pane sessions,
// in JSON and text, and the --project filter.
func TestTabListShape(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("uses sh")
	}
	c := startServer(t)
	ids := seedProjects(t, c, "alpha", "beta")
	if res, err := c.Command(rex.LayoutCommand{Op: "tab.rename", Space: ids["beta"], Tab: layoutOf(t, c).Space(ids["beta"]).Tabs[0].ID, Name: "logs"}); err != nil || res.Code != "" {
		t.Fatalf("tab.rename: %v %+v", err, res)
	}
	got := tabCreated(t, "--project", "alpha", "--name", "build", "--", "sh")

	all := tabListJSON(t)
	if len(all) != 3 {
		t.Fatalf("tab list = %+v, want alpha's two tabs and beta's one", all)
	}
	projects := map[string]int{}
	for _, e := range all {
		projects[e.Project]++
		if e.ID == "" || len(e.Sessions) == 0 || e.ProjectID == "" {
			t.Fatalf("tab list item %+v lacks id, sessions or projectId", e)
		}
		if e.ID == got.Tab && (e.Name != "build" || e.Project != "alpha") {
			t.Fatalf("tab list item for %s = %+v, want name build in alpha", got.Tab, e)
		}
	}
	if projects["alpha"] != 2 || projects["beta"] != 1 {
		t.Fatalf("tab list projects = %v, want 2 alpha and 1 beta", projects)
	}

	beta := tabListJSON(t, "--project", "beta")
	if len(beta) != 1 || beta[0].Name != "logs" || beta[0].ProjectID != ids["beta"] {
		t.Fatalf("tab list --project beta = %+v", beta)
	}

	code, _, out, errOut := runMain(t, "tab", "list")
	if code != ExitOK {
		t.Fatalf("tab list: code=%d err=%s", code, errOut)
	}
	for _, want := range []string{"TAB", "NAME", "PROJECT", "SESSIONS", "alpha", "beta", "logs", "build"} {
		if !strings.Contains(out, want) {
			t.Fatalf("tab list text lacks %q: %s", want, out)
		}
	}
	if !strings.Contains(out, got.Tab) {
		t.Fatalf("tab list text lacks tab %s: %s", got.Tab, out)
	}

	if code, _, _, errOut := runMain(t, "tab", "list", "--project", "nonexistent"); code != ExitTarget || !strings.Contains(errOut, "no such project") {
		t.Fatalf("tab list --project nonexistent: code=%d err=%q", code, errOut)
	}
	if code, _, _, _ := runMain(t, "tab", "list", "extra"); code != ExitUsage {
		t.Fatalf("tab list extra: code=%d, want %d", code, ExitUsage)
	}
}
