package main

import (
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"gorex/internal/rex"
	"gorex/locales"
)

func oneStatus(state string, at time.Time) []rex.ProgramStatus {
	return []rex.ProgramStatus{{State: state, Updated: at}}
}

func TestNeedsYouPredicate(t *testing.T) {
	now := time.Now()
	p := &Pane{}
	if p.needsYou() != 0 {
		t.Fatal("a quiet pane needs no one")
	}
	p.info.Statuses = oneStatus("working", now)
	if p.needsYou() != 0 {
		t.Fatal("working needs no one")
	}
	p.info.Statuses = oneStatus("done", now)
	done := p.needsYou()
	p.seen = now
	if done == 0 || p.needsYou() != 0 {
		t.Fatalf("done: unseen %d, seen %d", done, p.needsYou())
	}
	p.attention = true
	att := p.needsYou()
	p.info.Statuses = oneStatus("blocked", now)
	blocked := p.needsYou()
	if !(blocked > done && done > att && att > 0) {
		t.Fatalf("order: blocked %d, done %d, attention %d", blocked, done, att)
	}
	p.info.Statuses = oneStatus("error", now.Add(time.Second))
	if e := p.needsYou(); !(e > done && e < blocked) {
		t.Fatalf("error ranks %d", e)
	}
}

func TestJumpToNeedy(t *testing.T) {
	a, _ := newTestApp(t)
	old := prefs
	t.Cleanup(func() { prefs = old })
	prefs = settings{}
	now := time.Now()
	t1 := a.tab()
	first := t1.Focus
	t2 := a.newTab(appTempDir(t, a))
	t3 := a.newTab(appTempDir(t, a))
	a.syncBadge()
	if testBadge.Load() != 0 {
		t.Fatalf("badge %d without needs", testBadge.Load())
	}
	// Tab 3 has the focus and is blocked, tab 1 is done, tab 2 rang.
	t2.Focus.attention = true
	t3.Focus.info.Statuses = oneStatus("blocked", now)
	first.info.Statuses = oneStatus("done", now)
	a.syncBadge()
	if n := testBadge.Load(); n != 3 {
		t.Fatalf("badge %d, want 3", n)
	}
	got := a.needingList()
	if len(got) != 3 || got[0].pane != t3.Focus || got[1].pane != first || got[2].pane != t2.Focus {
		t.Fatalf("order wrong: %+v", got)
	}
	// Blocked is first but has the focus: on from the done one, to the bell,
	// and round to the blocked pane.
	want := []*Tab{t1, t2, t3}
	for i, w := range want {
		a.jumpToNeedy() // the focused blocked pane is skipped; going there sees the rest
		if a.tab() != w {
			t.Fatalf("press %d went to tab %d", i+1, a.active)
		}
		a.syncBadge()
	}
	if n := testBadge.Load(); n != 1 {
		t.Fatalf("badge %d, want only the blocked pane", n)
	}
	cur := a.active
	a.jumpToNeedy() // the only one asking has the focus
	if a.active != cur {
		t.Fatal("jumped with nothing else to jump to")
	}
	t3.Focus.info.Statuses = nil
	a.syncBadge()
	if n := testBadge.Load(); n != 0 {
		t.Fatalf("badge %d after all cleared", n)
	}
}

func TestDockBadgeSetting(t *testing.T) {
	a, _ := newTestApp(t)
	old := prefs
	t.Cleanup(func() { prefs = old })
	prefs = settings{}
	a.newTab(appTempDir(t, a)) // the first tab is no longer shown
	a.tabs[0].Focus.attention = true
	a.syncBadge()
	if testBadge.Load() != 1 {
		t.Fatalf("badge %d, want 1", testBadge.Load())
	}
	prefs.HideDockBadge = true
	a.syncBadge()
	if testBadge.Load() != 0 {
		t.Fatalf("badge %d with the setting off", testBadge.Load())
	}
}

// TestJumpToNeedyCycles visits three blocked panes in turn, which stay
// blocked when seen.
func TestJumpToNeedyCycles(t *testing.T) {
	a, tt := newTestApp(t)
	old := prefs
	t.Cleanup(func() { prefs = old })
	prefs = settings{}
	now := time.Now()
	ta := a.tab()
	tb := a.newTab(appTempDir(t, a))
	tc := a.newTab(appTempDir(t, a))
	for _, x := range []*Tab{ta, tb, tc} {
		x.Focus.info.Statuses = oneStatus("blocked", now)
	}
	a.selectTab(0)
	tt.Frame()
	for i, w := range []*Tab{tb, tc, ta, tb} {
		a.jumpToNeedy()
		if a.tab() != w {
			t.Fatalf("press %d went to tab %d", i+1, a.active)
		}
		tt.Frame()
	}
}

// needingList is the list of needing, for tests.
func (a *App) needingList() []needy {
	l, _ := a.needing(nil)
	return l
}

// TestJumpWalksInOrder checks that the jump goes on from the pane it went
// to though that pane left the list, and does not come back to a pane that
// stays blocked between the others.
func TestJumpWalksInOrder(t *testing.T) {
	a, tt := newTestApp(t)
	old := prefs
	t.Cleanup(func() { prefs = old })
	prefs = settings{}
	now := time.Now()
	ta := a.tab()
	tb := a.newTab(appTempDir(t, a))
	tc := a.newTab(appTempDir(t, a))
	a.newTab(appTempDir(t, a))
	ta.Focus.info.Statuses = oneStatus("blocked", now)
	tb.Focus.info.Statuses = oneStatus("done", now)
	tc.Focus.info.Statuses = oneStatus("blocked", now)
	tt.Frame()
	// Blocked first (a, c), then done (b), which leaves once seen, and round.
	for i, w := range []*Tab{ta, tc, tb, ta, tc} {
		a.jumpToNeedy()
		if a.tab() != w {
			t.Fatalf("press %d went to tab %d", i+1, a.active)
		}
		tt.Frame()
	}
}

// TestJumpIntoZoomedTab checks that the target is drawn, and that the pane
// the tab had in focus is not marked seen.
func TestJumpIntoZoomedTab(t *testing.T) {
	a, tt := newTestApp(t)
	old := prefs
	t.Cleanup(func() { prefs = old })
	prefs = settings{}
	now := time.Now()
	t1 := a.tab()
	a.split(false)
	panes := t1.panes()
	first, second := panes[0], panes[1]
	t1.setFocus(first)
	a.zoom(first, true)
	second.info.Statuses = oneStatus("blocked", now)
	first.info.Statuses = oneStatus("done", now)
	a.newTab(appTempDir(t, a)) // away from the first tab
	tt.Frame()
	a.jumpToNeedy()
	if a.tab() != t1 || t1.Focus != second || t1.Zoom != second {
		t.Fatalf("tab %d focus second %v zoom second %v", a.active, t1.Focus == second, t1.Zoom == second)
	}
	if first.status() == nil {
		t.Fatal("the pane the tab had in focus was marked seen")
	}
}

// TestNeedsPalette checks What Needs You…: the panes that need the user
// under a header for each state, with what their programs told last and
// how long ago, a host that is not connected at the end, and a row that
// goes to its pane, which drops out once its done record was seen.
func TestNeedsPalette(t *testing.T) {
	a, tt := newTestApp(t)
	old := prefs
	t.Cleanup(func() { prefs = old })
	prefs = settings{}
	now := time.Now()
	t1 := a.tab()
	t2 := a.newTab(appTempDir(t, a))
	t3 := a.newTab(appTempDir(t, a))
	t4 := a.newTab(appTempDir(t, a))
	t1.Focus.info.Statuses = []rex.ProgramStatus{{State: "done", Msg: "", LastMsg: "Wrote tests", Updated: now.Add(-5 * time.Minute)}}
	t2.Focus.info.Statuses = []rex.ProgramStatus{{State: "blocked", Msg: "Allow edit?", Updated: now}}
	t3.Focus.attention = true
	t4.Focus.info.Statuses = []rex.ProgramStatus{{State: "error", Msg: "Build failed", Updated: now.Add(-2 * time.Hour)}}
	a.hosts = append(a.hosts, newHostConn(savedHost{ID: "h", Name: "mini", Address: "10.0.0.9:7297"}))

	cmdNeeds.Run(a)
	tt.Frame()
	var got []string
	for _, it := range a.paletteItems() {
		got = append(got, it.title+"|"+it.detail)
	}
	want := []string{
		locales.StatusBlocked() + "|", "|Allow edit?",
		locales.StatusError() + "|", "|Build failed",
		locales.StatusDone() + "|", "|Wrote tests",
		locales.PaneNeedsAttention() + "|", "", // the bell's pane, by its directory
		"mini|" + locales.HostsConnecting(),
	}
	if len(got) != len(want) {
		t.Fatalf("rows %q", got)
	}
	for i := range want {
		if !strings.HasSuffix(got[i], want[i]) || strings.HasSuffix(want[i], "|") && got[i] != want[i] {
			t.Fatalf("row %d is %q, want %q; rows %q", i, got[i], want[i], got)
		}
	}
	for _, s := range []string{locales.StatusBlocked(), "Allow edit?", locales.AgoNow(), locales.Ago(roundDur(2 * time.Hour)), locales.Ago(locales.HostDurMinutes(5)), "mini"} {
		if !tt.HasText(s) {
			t.Errorf("no %q in the palette; texts %q", s, tt.Texts())
		}
	}
	// The times go on as the minutes do.
	tt.Advance(time.Minute)
	tt.Frame()
	if !tt.HasText(locales.Ago(locales.HostDurMinutes(1))) || !tt.HasText(locales.Ago(locales.HostDurMinutes(6))) {
		t.Errorf("the times did not go on; texts %q", tt.Texts())
	}
	if a.paletteSel != 1 {
		t.Errorf("selection on row %d, not the first pane's", a.paletteSel)
	}
	// Down goes over the header to the failed pane, and Enter goes there.
	tt.Key(0, ui.KeyDown)
	tt.Frame()
	tt.Key(0, ui.KeyEnter)
	tt.Frame()
	if a.paletteOpen || a.tab() != t4 {
		t.Fatalf("Enter went to tab %d", a.active)
	}

	// Seen, the done pane drops out.
	cmdNeeds.Run(a)
	tt.Frame()
	tt.Type("wrote")
	tt.Frame()
	tt.Key(0, ui.KeyEnter)
	tt.Frame()
	if a.tab() != t1 {
		t.Fatalf("the done row went to tab %d", a.active)
	}
	cmdNeeds.Run(a)
	tt.Frame()
	if tt.HasText("Wrote tests") || tt.HasText(locales.StatusDone()) {
		t.Errorf("the seen done pane is still listed; texts %q", tt.Texts())
	}

	// A click on a row goes to its pane.
	tt.Click("Allow edit?")
	tt.Frame()
	if a.paletteOpen || a.tab() != t2 {
		t.Fatalf("the click went to tab %d", a.active)
	}

	cmdNeeds.Run(a)
	tt.Frame()
	// With nothing asking and no host away, it says so.
	a.hosts = nil
	for _, tab := range a.tabs {
		tab.Focus.info.Statuses, tab.Focus.attention = nil, false
	}
	tt.Frame()
	if !tt.HasText(locales.NeedsNothing()) {
		t.Errorf("no empty state; texts %q", tt.Texts())
	}
}

func TestAgo(t *testing.T) {
	now := time.Now()
	for _, c := range []struct {
		d    time.Duration
		want string
		next time.Duration
	}{
		{10 * time.Second, locales.AgoNow(), 50 * time.Second},
		{90 * time.Second, locales.Ago(locales.HostDurMinutes(1)), 30 * time.Second},
		{3*time.Hour + time.Minute, locales.Ago(locales.HostDurHoursMinutes(3, 1)), time.Minute},
		{50 * time.Hour, locales.Ago(locales.HostDurDays(2)), time.Minute},
	} {
		if s, next := ago(now.Add(-c.d), now); s != c.want || next != c.next {
			t.Errorf("%v ago: %q, next in %v; want %q in %v", c.d, s, next, c.want, c.next)
		}
	}
}

// TestNeedsPaletteSelection checks that the selection stays on its pane
// as a status comes in before it, and that with only a host not connected
// the palette says nothing needs the user, lists the host, and does not
// select it.
func TestNeedsPaletteSelection(t *testing.T) {
	a, tt := newTestApp(t)
	old := prefs
	t.Cleanup(func() { prefs = old })
	prefs = settings{}
	now := time.Now()
	t1 := a.tab()
	t2 := a.newTab(appTempDir(t, a))
	t3 := a.newTab(appTempDir(t, a))
	t1.Focus.info.Statuses = oneStatus("done", now)
	t2.Focus.info.Statuses = oneStatus("done", now)
	a.selectTab(2)

	cmdNeeds.Run(a)
	tt.Frame()
	tt.Key(0, ui.KeyDown) // the second done pane
	tt.Frame()
	// A pane blocks, and its rows come before the selected one.
	t3.Focus.info.Statuses = oneStatus("blocked", now)
	tt.Frame()
	tt.Key(0, ui.KeyEnter)
	tt.Frame()
	if a.paletteOpen || a.tab() != t2 {
		t.Fatalf("Enter went to tab %d, not the selected pane's", a.active+1)
	}

	for _, tab := range a.tabs {
		tab.Focus.info.Statuses, tab.Focus.attention = nil, false
	}
	a.hosts = append(a.hosts, newHostConn(savedHost{ID: "h", Name: "mini", Address: "10.0.0.9:7297"}))
	cmdNeeds.Run(a)
	tt.Frame()
	if !tt.HasText(locales.NeedsNothing()) || !tt.HasText("mini") {
		t.Fatalf("want the empty state and the host; texts %q", tt.Texts())
	}
	tt.Key(0, ui.KeyEnter)
	tt.Frame()
	// The host's row has nothing to run: Enter on it would panic.
	if !a.paletteOpen {
		t.Fatal("Enter closed the palette on the host's row")
	}
}

// TestNeedSection checks that every rank names a section, those no state
// has among them.
func TestNeedSection(t *testing.T) {
	for rank := -1; rank <= 6; rank++ {
		if needSection(rank) == "" {
			t.Errorf("rank %d names no section", rank)
		}
	}
	if needSection(rex.StatusRank("blocked")) != locales.StatusBlocked() || needSection(2) != locales.PaneNeedsAttention() {
		t.Error("sections misnamed")
	}
}

// TestNeedsHiddenRemote: a session of a host's in a space no window shows
// needs the user by the host's last list. It counts on the badge, which
// the host's changes count again, and in the Needs You palette, under its
// host and space, but not once seen nor while the host is not connected.
// Its row, made before the hosts were read again, shows the space and
// focuses its pane, which starts from the host's list: it counts once,
// and the next poll tells nothing new.
func TestNeedsHiddenRemote(t *testing.T) {
	a, tt := newTestApp(t)
	old := prefs
	t.Cleanup(func() { prefs = old })
	prefs = settings{}
	h := newHostConn(savedHost{ID: "h1", Name: "mini", Address: "10.0.0.9:7297"})
	h.state = hostConnected
	a.hosts = []*hostConn{h}
	a.st.hosts = a.hosts // as syncHosts shares them
	w := a.st.newTestSpace()
	w.Name = "icy-ridge"
	// Another session of the host's is the one it shows first.
	w.layout = savedLayout{Tabs: []savedTab{{ID: "r0-tab", Root: &savedNode{SID: "r0", Host: "h1"}}, {ID: "r1-tab", Root: &savedNode{SID: "r1", Host: "h1"}}}}
	// The host's goroutines change it through its update, as they would.
	h.update = a.hostUpdate()
	list := func(s rex.ProgramStatus) {
		h.update(func() { h.infos = map[string]rex.SessionInfo{"r1": {ID: "r1", Statuses: []rex.ProgramStatus{s}}} })
	}
	badge := func() int64 {
		tt.Frame()
		return testBadge.Load()
	}
	asks := rex.ProgramStatus{ID: "a", State: "blocked", Kind: "question", Msg: "Allow edit?", Updated: time.Now()}
	list(asks)
	if n := badge(); n != 1 {
		t.Fatalf("the badge counts %d, want the host's session", n)
	}

	// Not connected, its list is old.
	h.update(func() { h.state = hostFailed })
	if n := badge(); n != 0 {
		t.Errorf("the badge counts %d with the host away", n)
	}
	h.update(func() { h.state = hostConnected })

	// A done record seen counts no more.
	done := rex.ProgramStatus{ID: "a", State: "done", Updated: time.Now()}
	list(done)
	if n := badge(); n != 1 {
		t.Fatalf("the badge counts %d for an unseen done record", n)
	}
	// A pane of this app saw it, on a host whose server keeps no seen.
	h.update(func() { a.st.recordSeen("r1", done.Updated) })
	if n := badge(); n != 0 {
		t.Errorf("the badge counts %d for a done record a pane saw", n)
	}
	h.update(func() { a.st.seen = nil })
	if n := badge(); n != 1 {
		t.Fatalf("the badge counts %d for an unseen done record", n)
	}
	// The host's server tells that a client saw it.
	h.update(func() {
		h.infos = map[string]rex.SessionInfo{"r1": {ID: "r1", Statuses: []rex.ProgramStatus{done}, StatusSeen: done.Updated}}
	})
	if n := badge(); n != 0 {
		t.Errorf("the badge counts %d for a seen done record", n)
	}

	list(asks)
	tt.Frame()
	cmdNeeds.Run(a)
	tt.Frame()
	var row *paletteItem
	for _, it := range a.paletteItems() {
		if it.detail == "Allow edit?" {
			row = &it
			if it.aside != "mini · icy-ridge" {
				t.Errorf("the row is aside %q, want its host and space", it.aside)
			}
		}
	}
	if row == nil {
		t.Fatalf("the palette does not list the host's session; texts %q", tt.Texts())
	}
	tt.Key(0, ui.KeyEscape)
	tt.Frame()

	// The hosts read again are new values of the same hosts.
	h2 := newHostConn(h.savedHost)
	h2.state, h2.infos = hostConnected, h.infos
	a.hosts = []*hostConn{h2}
	a.st.hosts = a.hosts
	row.run()
	tt.Frame()
	p := a.tab().Focus
	if a.ws != w || p == nil || p.SID != "r1" || p.host != h2 {
		t.Fatalf("the row went to space %q, pane %+v", a.ws.Name, p)
	}
	// Shown, the session counts from its pane, once, as the host's list
	// said; the next poll brings nothing new.
	a.syncBadge()
	if n := badge(); n != 1 {
		t.Errorf("the badge counts %d once the space shows", n)
	}
	if ev := statusEvents(p, p.info.Statuses, h2.infos["r1"].Statuses); len(ev) > 0 {
		t.Errorf("the next poll would tell %v", ev)
	}
}
