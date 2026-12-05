package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"gorex/internal/rex"
)

// gitIn runs git in dir for a test.
func gitIn(t *testing.T, dir string, args ...string) {
	t.Helper()
	if out, err := exec.Command("git", append([]string{"-C", dir}, args...)...).CombinedOutput(); err != nil {
		t.Fatalf("git %v: %v\n%s", args, err, out)
	}
}

// TestTeleportPane teleports a shell pane from the pane's menu to a host:
// the pane becomes a tab of the host's, in a work tree of the repo there,
// and its own session ends.
func TestTeleportPane(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("no git")
	}
	home := testDir(t)
	t.Cleanup(func() { os.RemoveAll(home) })
	cfg := filepath.Join(home, "gitconfig")
	os.WriteFile(cfg, []byte("[user]\n\tname = T\n\temail = t@example.com\n[init]\n\tdefaultBranch = main\n[commit]\n\tgpgsign = false\n"), 0o600)
	t.Setenv("GIT_CONFIG_GLOBAL", cfg)
	t.Setenv("GIT_CONFIG_NOSYSTEM", "1")
	bare, work := filepath.Join(home, "remote.git"), filepath.Join(home, "elsewhere", "proj")
	gitIn(t, home, "init", "-q", "--bare", bare)
	gitIn(t, home, "clone", "-q", bare, work)
	os.WriteFile(filepath.Join(work, "a.txt"), []byte("a\n"), 0o644)
	gitIn(t, work, "add", ".")
	gitIn(t, work, "commit", "-q", "-m", "a")
	gitIn(t, work, "push", "-q", "origin", "HEAD")
	os.WriteFile(filepath.Join(work, "a.txt"), []byte("changed\n"), 0o644)

	a, tt := newTestApp(t)
	// The host finds the clone where the source has it under its home,
	// both machines' here: a home of the test's, once
	// the terminals found their library under the user's.
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	fakeHosts(t)
	sock, remote := startHostServer(t)
	t.Cleanup(a.stopHosts)
	h := a.addHost(savedHost{ID: "h1", Name: "office-mac", Address: sock})
	waitFor(t, tt, "the host to connect", func() bool { return h.state == hostConnected })

	tab := a.newTab(work)
	p := tab.Focus
	waitFor(t, tt, "the shell", func() bool {
		refresh(a)
		return p.term != nil && strings.Contains(p.term.Text(), testShell.prompt) && p.info.Idle
	})
	if why := teleportBlocked(p); why != "" {
		t.Fatalf("blocked: %s", why)
	}
	items := a.teleportItems(func(string) bool { return true })
	if len(items) != 1 || items[0].title != "Teleport to office-mac" || items[0].disabled {
		t.Fatalf("palette items %+v", items)
	}
	tt.Frame()
	name, _ := p.label()
	if err := tt.RightClick(name); err != nil {
		t.Fatalf("%v; texts %q", err, tt.Texts())
	}
	if !slices.Contains(tt.Menu(), "Teleport to") {
		t.Fatalf("menu %q", tt.Menu())
	}
	// A banner of an earlier failure of the pane's goes with its success.
	p.teleportErr = "Teleport to office-mac failed: before"
	a.err = p.teleportErr
	if err := tt.ChooseMenuItem("Teleport to", "office-mac"); err != nil {
		t.Fatal(err)
	}
	waitFor(t, tt, "the pane on the host", func() bool {
		cur := a.tab()
		return p.closed && cur != nil && cur.host() == h && cur.Focus != nil && cur.Focus.SID != ""
	})
	if a.err != "" {
		t.Errorf("the banner stayed: %q", a.err)
	}
	// One tab of the session, though the host's list came meanwhile.
	for range 3 {
		refreshHosts(a)
		tt.Frame()
	}
	shows := 0
	for _, tb := range a.tabs {
		for _, q := range tb.allPanes() {
			if q.host == h && q.SID == a.tab().Focus.SID {
				shows++
			}
		}
	}
	if shows != 1 {
		t.Errorf("%d panes show the session", shows)
	}
	np := a.tab().Focus
	if !slices.Contains(sessionIDs(t, remote), np.SID) {
		t.Errorf("session %s is not the host's", np.SID)
	}
	waitFor(t, tt, "the source session to end", func() bool { return !slices.Contains(sessionIDs(t, a.client), p.SID) })
	trees, _ := filepath.Glob(filepath.Join(work, ".gorex", "teleport", "*", "a.txt"))
	if len(trees) != 1 {
		t.Fatalf("work trees %v", trees)
	}
	if b, _ := os.ReadFile(trees[0]); string(b) != "changed\n" {
		t.Errorf("a.txt there is %q", b)
	}
	if slices.Contains(a.tabs, tab) {
		t.Error("the pane's tab stayed")
	}
}

// TestTeleportBlocked checks the panes that cannot go, and that the
// palette shows them disabled with the reason, and the menu its reason.
func TestTeleportBlocked(t *testing.T) {
	a, tt := newTestApp(t)
	p := a.tab().Focus
	waitFor(t, tt, "the shell", func() bool {
		refresh(a)
		return p.term != nil && p.info.Idle
	})
	tt.Frame()
	name, _ := p.label()
	if err := tt.RightClick(name); err != nil {
		t.Fatalf("%v; texts %q", err, tt.Texts())
	}
	if err := tt.ChooseMenuItem("Teleport to", "No host is connected"); err == nil || !strings.Contains(err.Error(), "disabled") {
		t.Errorf("the menu's reason: %v", err)
	}
	tt.CloseMenu()
	p.info.Idle, p.info.Program = false, "vim"
	if why := teleportBlocked(p); why != "vim is running: only a shell at its prompt, Claude Code, omp, pi, Codex or Antigravity can teleport" {
		t.Errorf("blocked %q", why)
	}
	p.info = rex.SessionInfo{Program: "claude", AgentSession: "5d454f1b-0c2e-4b8a-9f00-0123456789ab", Status: &rex.ProgramStatus{State: "working"}}
	if why := teleportBlocked(p); !strings.Contains(why, "working") {
		t.Errorf("blocked %q", why)
	}
	oldHost := &hostConn{savedHost: savedHost{ID: "h-old", Name: "office-mac"}, client: a.client, hello: rex.Hello{Capabilities: []string{rex.CapabilityTeleport}}}
	p.info = rex.SessionInfo{Idle: true}
	p.host = oldHost
	if why := teleportBlocked(p); why != "GoRex on office-mac is too old to teleport from" {
		t.Errorf("old source host blocked = %q", why)
	}
	p.host = &hostConn{savedHost: savedHost{ID: "h-new", Name: "office-mac"}, client: a.client, hello: rex.Hello{Capabilities: []string{rex.CapabilityTeleport, rex.CapabilityTeleportPack}}}
	if why := teleportBlocked(p); why != "" {
		t.Errorf("capable source host blocked = %q", why)
	}
	if hosts, _ := a.teleportTargets(p); len(hosts) == 0 || hosts[0] != nil {
		t.Errorf("remote pane targets = %v, want local (nil) first", hosts)
	}
	p.host = nil
	a.hosts = []*hostConn{oldHost}
	p.info = rex.SessionInfo{Program: "agy", AgentSession: "5d454f1b-0c2e-4b8a-9f00-0123456789ab", LastOutput: time.Now().Add(-time.Minute)}
	if _, why := a.teleportTargets(p); len(why) != 1 || why[0] != "GoRex on office-mac is too old to take agy" {
		t.Errorf("agy target without capability why = %v", why)
	}
	p.info = rex.SessionInfo{Program: "codex", AgentSession: "5d454f1b-0c2e-4b8a-9f00-0123456789ab", LastOutput: time.Now().Add(-time.Minute)}
	if _, why := a.teleportTargets(p); len(why) != 1 || why[0] != "GoRex on office-mac is too old to take codex" {
		t.Errorf("codex target without capability why = %v", why)
	}
	p.info = rex.SessionInfo{Program: "pi", AgentSession: "5d454f1b-0c2e-4b8a-9f00-0123456789ab", LastOutput: time.Now().Add(-time.Minute)}
	if _, why := a.teleportTargets(p); len(why) != 1 || why[0] != "GoRex on office-mac is too old to take pi" {
		t.Errorf("pi target without capability why = %v", why)
	}
	p.info = rex.SessionInfo{
		Program:    "devin",
		Dir:        "/src/proj",
		LastOutput: time.Now().Add(-time.Minute),
		Resume:     []rex.ProgramResumeRecord{{Command: []string{"devin", "--cloud", "-r", "s1"}, Chosen: true}},
	}
	if _, why := a.teleportTargets(p); len(why) != 1 || why[0] != "GoRex on office-mac is too old to take devin" {
		t.Errorf("osc7577 resume target without capability why = %v", why)
	}
	a.hosts = nil
}

// TestTeleportOverlay checks the frosted overlay of a teleport under way:
// the host, the step, and a Cancel that stops it.
func TestTeleportOverlay(t *testing.T) {
	a, tt := newTestApp(t)
	p := a.tab().Focus
	cancelled := false
	p.teleport = &teleportRun{host: &hostConn{savedHost: savedHost{Name: "office-mac"}}, step: rex.TeleportSending, cancel: func() { cancelled = true }}
	tt.Frame()
	for _, s := range []string{"Teleporting to office-mac", "Sending it to office-mac…"} {
		if !tt.HasText(s) {
			t.Errorf("no %q in %q", s, tt.Texts())
		}
	}
	if teleportBlocked(p) != "Teleporting already" {
		t.Errorf("a pane teleporting may teleport again")
	}
	if err := tt.Click("Cancel"); err != nil {
		t.Fatal(err)
	}
	if !cancelled {
		t.Error("Cancel did not cancel")
	}
}

// refreshHosts adopts what each host lists, as its watch does.
func refreshHosts(a *App) {
	for _, h := range a.hosts {
		if c := h.current(); c != nil {
			if infos, err := c.List(); err == nil {
				byID := map[string]rex.SessionInfo{}
				for _, in := range infos {
					byID[in.ID] = in
				}
				a.apply(h, byID)
			}
		}
	}
}

// TestPaletteTitleWidth checks that a palette row's title keeps its width
// beside a long detail: a teleport row, disabled, with its reason.
func TestPaletteTitleWidth(t *testing.T) {
	a, tt := newTestApp(t)
	fakeHosts(t)
	sock, _ := startHostServer(t)
	t.Cleanup(a.stopHosts)
	h := a.addHost(savedHost{ID: "h1", Name: "tp-office-mac-studio", Address: sock})
	waitFor(t, tt, "the host to connect", func() bool { return h.state == hostConnected })
	p := a.tab().Focus
	title := "Teleport to tp-office-mac-studio"
	width := func(program string) float32 {
		t.Helper()
		p.info = rex.SessionInfo{Idle: program == "", Program: program, LastOutput: time.Now().Add(-time.Minute)}
		a.paletteOpen, a.paletteQuery = true, "teleport"
		tt.Frame()
		r, ok := tt.Find(title)
		if !ok {
			t.Fatalf("no row %q in %q", title, tt.Texts())
		}
		return r.W
	}
	alone := width("")
	beside := width("a-long-running-program-whose-name-takes-room")
	if beside < alone-1 {
		t.Errorf("the title is %v wide beside the detail, %v alone", beside, alone)
	}
}

// TestTabDropTeleportAsks drags a tab onto a tab of another host's, in the
// tab strip and the sidebar: it asks to teleport there, and neither
// merges nor moves. Onto a tab of its own host's, it moves as before.
func TestTabDropTeleportAsks(t *testing.T) {
	old := prefs
	t.Cleanup(func() { prefs = old })
	for _, place := range []string{placementLeft, placementAbove} {
		t.Run("placement="+place, func(t *testing.T) {
			prefs = settings{TabPlacement: place}
			a, src, dst := newMergeTestTabs()
			src.Name, dst.Name = "source", "target"
			h := &hostConn{savedHost: savedHost{ID: "h1", Name: "office-mac"}}
			a.hosts = []*hostConn{h}
			dst.Focus.host = h
			tt := ui.NewTester(func(c *ui.Context) {
				k := colorsOf(c)
				list := ui.Column(c)
				if place == placementAbove {
					list = ui.Row(c)
				}
				list.Children(func() {
					for i, tab := range slices.Clone(a.tabs) {
						a.tabEvents(c, ui.Box(c.Key(tab.ID)).Size(120, 32).Label(tab.Name), k, i, tab)
					}
				})
			}, 300, 100)
			drag := func(from, to string, at float32) {
				t.Helper()
				f, _ := tt.Find(from)
				r, ok := tt.Find(to)
				if !ok {
					t.Fatalf("no %q in %q", to, tt.Texts())
				}
				x, y := r.X+r.W*at, r.Y+r.H/2
				if place != placementAbove {
					x, y = r.X+r.W/2, r.Y+r.H*at
				}
				tt.Press(f.X+f.W/2, f.Y+f.H/2)
				tt.Frame()
				tt.Move(f.X+f.W/2+5, f.Y+f.H/2+5)
				tt.Frame()
				tt.Move(x, y)
				tt.Frame()
				tt.Release(x, y)
				tt.Frame()
			}
			drag("source", "target", 0.5)
			if ask := a.teleportAsk; !ask.open || ask.tab != src || ask.host != h {
				t.Fatalf("dropped on the host's tab: ask %+v", ask)
			}
			if len(a.tabs) != 2 || a.tabs[0] != src || len(src.panes()) != 2 || len(dst.panes()) != 1 {
				t.Fatalf("the drop moved or merged tabs: %d tabs, source %d panes", len(a.tabs), len(src.panes()))
			}
			a.teleportAsk = teleportAsk{}
			// Of one host, the target's leading edge moves it.
			dst.Focus.host = nil
			a.hosts = nil
			drag("target", "source", 0.1)
			if a.teleportAsk.open || a.tabs[0] != dst {
				t.Errorf("a drop on a tab of the same host: ask %v, first tab %q", a.teleportAsk.open, a.tabs[0].Name)
			}
		})
	}
}

// TestTeleportDropDialog drops a tab on a host's header in the sidebar: a
// tab of two panes is told why it cannot go, with no Teleport button; a
// tab of one pane is asked, and Teleport starts its teleport to the host.
func TestTeleportDropDialog(t *testing.T) {
	old := prefs
	t.Cleanup(func() { prefs = old })
	a, tt := newTestApp(t)
	prefs = settings{TabPlacement: "left"}
	fakeHosts(t)
	sock, _ := startHostServer(t)
	t.Cleanup(a.stopHosts)
	h := a.addHost(savedHost{ID: "h1", Name: "office-mac", Address: sock})
	waitFor(t, tt, "the host to connect", func() bool { return h.state == hostConnected })
	tab := a.tab()
	tab.Name = "source"
	drop := func() {
		t.Helper()
		tt.Frame()
		name, detail := tab.label()
		f, ok := tt.Find(name + " " + detail)
		header, ok2 := tt.Find("office-mac")
		if !ok || !ok2 {
			t.Fatalf("no tab or header in %q", tt.Texts())
		}
		x, y := f.X+f.W/2, f.Y+f.H/2
		tt.Press(x, y)
		tt.Frame()
		for _, yy := range []float32{y + 4, y + 10, y + 20, header.Y + header.H/2} {
			tt.Move(x, yy)
			tt.Frame()
		}
		tt.Release(x, header.Y+header.H/2)
		tt.Frame()
		if ask := a.teleportAsk; !ask.open || ask.tab != tab || ask.host != h {
			t.Fatalf("dropped on the header: ask %+v", ask)
		}
		if !tt.HasText("Teleport “source” to office-mac?") {
			t.Fatalf("no title in %q", tt.Texts())
		}
	}

	a.split(false)
	drop()
	if !tt.HasText("Only a tab with one pane can teleport") {
		t.Errorf("no reason in %q", tt.Texts())
	}
	if _, ok := tt.Find("Teleport"); ok {
		t.Error("a Teleport button for a tab of two panes")
	}
	if err := tt.Click("Cancel"); err != nil {
		t.Fatal(err)
	}
	if a.teleportAsk.open {
		t.Fatal("Cancel left the question open")
	}

	a.closePane(tab.Focus)
	p := tab.Focus
	waitFor(t, tt, "the shell", func() bool {
		refresh(a)
		return len(tab.allPanes()) == 1 && p.term != nil && p.info.Idle
	})
	// Another tab is in front: the dragged one comes to it on Teleport,
	// so that its overlay shows.
	a.newTabOn(nil, appTempDir(t, a))
	drop()
	if !tt.HasText("move to office-mac") {
		t.Errorf("no body in %q", tt.Texts())
	}
	if err := tt.Click("Teleport"); err != nil {
		t.Fatal(err)
	}
	// The temporary directory is no work tree: the teleport goes, and
	// fails there.
	waitFor(t, tt, "the teleport", func() bool { return p.teleport != nil || p.teleportErr != "" })
	if a.teleportAsk.open || !slices.Contains(a.tabs, tab) || a.tab() != tab {
		t.Errorf("after Teleport: ask %v, the tab kept %v, in front %v", a.teleportAsk.open, slices.Contains(a.tabs, tab), a.tab() == tab)
	}
}
