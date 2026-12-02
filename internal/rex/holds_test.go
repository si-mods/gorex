//go:build darwin || linux || windows

package rex

import (
	"encoding/json"
	"runtime"
	"slices"
	"testing"
	"time"

	"gorex/internal/layout"
)

// holdLayout gives the server a workspace of no tabs, and returns its
// client.
func holdLayout(t *testing.T) (*Server, *Client) {
	t.Helper()
	s, c := applyFixture(t)
	st := layout.Store{Version: layout.Version, Windows: []string{"w"}, Show: "w", Sessions: []layout.Workspace{{ID: "w", Name: "work"}}}
	raw, _ := json.Marshal(st)
	if err := c.SetLayout(raw); err != nil {
		t.Fatal(err)
	}
	return s, c
}

// holdSpaceOf returns the test layout's workspace.
func holdSpaceOf(t *testing.T, c *Client) *layout.Workspace {
	t.Helper()
	st := storeOf(t, c)
	return st.Space("w")
}

// startSleepingTab makes a tab of a program that stays running, and
// returns its tab ID and session.
func startSleepingTab(t *testing.T, c *Client, space string) (tab, sid string) {
	t.Helper()
	if runtime.GOOS == "windows" {
		t.Skip("the test program is a Unix shell")
	}
	res := command(t, c, LayoutCommand{Op: "tab.create", Space: space, Command: []string{"/bin/sh", "-c", "sleep 30"}})
	return res.Tab, res.New
}

// sidsOf returns the sessions in a workspace's tabs.
func sidsOf(w layout.Workspace) []string {
	var out []string
	for i := range w.Tabs {
		for _, n := range w.Tabs[i].Roots() {
			for _, l := range layout.Leaves(n) {
				out = append(out, l.SID)
			}
		}
	}
	return out
}

// waitUnlisted waits for the server to forget a session.
func waitUnlisted(t *testing.T, c *Client, sid string) {
	t.Helper()
	for deadline := time.Now().Add(5 * time.Second); time.Now().Before(deadline); time.Sleep(10 * time.Millisecond) {
		if !running(c, sid) {
			return
		}
	}
	t.Fatalf("session %s stays listed", sid)
}

// running mentions whether the server holds a session.
func running(c *Client, sid string) bool {
	infos, err := c.List()
	if err != nil {
		return false
	}
	for _, in := range infos {
		if in.ID == sid {
			return true
		}
	}
	return false
}

// TestHoldBlock: an undoable pane.close keeps the pane's session running,
// out of the layout, and hold.undo puts it back with its session; a
// release ends it.
func TestHoldBlock(t *testing.T) {
	s, c := holdLayout(t)
	tab, sid := startSleepingTab(t, c, "w")

	res := command(t, c, LayoutCommand{Op: "pane.close", Space: "w", SID: sid, Undoable: true})
	hold := res.Hold
	if hold == "" {
		t.Fatal("the close kept nothing")
	}
	if got := sidsOf(*holdSpaceOf(t, c)); len(got) != 0 {
		t.Fatalf("the layout still has %v", got)
	}
	if !running(c, sid) {
		t.Fatal("the held session is gone")
	}
	if got := s.inventory(); slices.ContainsFunc(got, func(js journalSession) bool { return js.ID == sid }) {
		t.Error("an upgrade would restore the held session")
	}

	// The orphan placement the app's open makes must not take the held
	// session back.
	s.placeOrphans()
	if got := sidsOf(*holdSpaceOf(t, c)); len(got) != 0 {
		t.Fatalf("placeOrphans put the held session back: %v", got)
	}

	res = command(t, c, LayoutCommand{Op: "hold.undo", Hold: hold})
	if res.New != sid || res.Tab != tab {
		t.Errorf("undo brought %q in %q, want %q in %q", res.New, res.Tab, sid, tab)
	}
	if got := sidsOf(*holdSpaceOf(t, c)); !slices.Equal(got, []string{sid}) {
		t.Fatalf("the layout has %v, want %q", got, sid)
	}
	if !running(c, sid) {
		t.Fatal("the restored session is gone")
	}

	// A released close ends its session at once.
	res = command(t, c, LayoutCommand{Op: "pane.close", Space: "w", SID: sid, Undoable: true})
	command(t, c, LayoutCommand{Op: "hold.release", Hold: res.Hold})
	if running(c, sid) {
		t.Fatal("the released session runs on")
	}
}

// TestHoldWindowAndSession: an undoable tab.close keeps the window's
// sessions and brings the window back at its place; an undoable
// space.close keeps the whole workspace and brings it back.
func TestHoldWindowAndSession(t *testing.T) {
	_, c := holdLayout(t)
	tab, sid := startSleepingTab(t, c, "w")
	other, otherSID := startSleepingTab(t, c, "w")

	res := command(t, c, LayoutCommand{Op: "tab.close", Space: "w", Tab: tab, Undoable: true})
	if res.Hold == "" || running(c, sid) == false {
		t.Fatalf("the window close kept nothing: %+v", res)
	}
	if got := len(holdSpaceOf(t, c).Tabs); got != 1 {
		t.Fatalf("tabs = %d, want 1", got)
	}
	command(t, c, LayoutCommand{Op: "hold.undo", Hold: res.Hold})
	w := holdSpaceOf(t, c)
	if len(w.Tabs) != 2 || w.Tabs[0].ID != tab || w.Active != 0 {
		t.Fatalf("the window is back as %+v, active %d", w.Tabs, w.Active)
	}
	if !running(c, sid) {
		t.Fatal("the restored window's session is gone")
	}

	res = command(t, c, LayoutCommand{Op: "space.close", Space: "w", Undoable: true})
	if res.Hold == "" || !running(c, sid) || !running(c, otherSID) {
		t.Fatalf("the session close kept nothing: %+v", res)
	}
	if s := holdSpaceOf(t, c); s != nil {
		t.Fatal("the session stays in the layout")
	}
	command(t, c, LayoutCommand{Op: "hold.undo", Hold: res.Hold})
	w = holdSpaceOf(t, c)
	if w == nil || len(w.Tabs) != 2 || w.Tabs[0].ID != tab || w.Tabs[1].ID != other {
		t.Fatalf("the session is back as %+v", w)
	}
	if !running(c, sid) || !running(c, otherSID) {
		t.Fatal("a restored session is gone")
	}
}

// TestHoldExpiry: a held close released by its minute answers
// hold_not_found to an undo, and its sessions are gone.
func TestHoldExpiry(t *testing.T) {
	old := HoldTTL
	HoldTTL = 30 * time.Millisecond
	t.Cleanup(func() { HoldTTL = old })
	_, c := holdLayout(t)
	_, sid := startSleepingTab(t, c, "w")
	res := command(t, c, LayoutCommand{Op: "pane.close", Space: "w", SID: sid, Undoable: true})
	waitUnlisted(t, c, sid)
	if out, err := c.Command(LayoutCommand{Op: "hold.undo", Hold: res.Hold}); err != nil || out.Code != "hold_not_found" {
		t.Fatalf("undo after the minute: %+v %v", out, err)
	}
}

// TestHoldPlaceGone: a closed pane whose place is gone comes back in a
// new tab at the end.
func TestHoldPlaceGone(t *testing.T) {
	_, c := holdLayout(t)
	tab, sid := startSleepingTab(t, c, "w")
	// Split the pane so that it has a place in a split.
	command(t, c, LayoutCommand{Op: "pane.split", Space: "w", SID: sid, Command: []string{"/bin/sh", "-c", "sleep 30"}})
	res := command(t, c, LayoutCommand{Op: "pane.close", Space: "w", SID: sid, Undoable: true})
	// Close the tab that held its place: the pane's tab is gone.
	command(t, c, LayoutCommand{Op: "tab.close", Space: "w", Tab: tab})
	command(t, c, LayoutCommand{Op: "hold.undo", Hold: res.Hold})
	w := holdSpaceOf(t, c)
	if w == nil || len(w.Tabs) != 1 || w.Tabs[0].ID == tab {
		t.Fatalf("the session has %+v, want a new tab", w)
	}
	got := sidsOf(*w)
	if !slices.Equal(got, []string{sid}) {
		t.Fatalf("the new tab has %v, want %q", got, sid)
	}
}

// TestHoldFloat: an undoable pane.close on a floating pane keeps its session
// running and hold.undo puts the float back into its tab.
func TestHoldFloat(t *testing.T) {
	_, c := holdLayout(t)
	tab, _ := startSleepingTab(t, c, "w")
	made := command(t, c, LayoutCommand{Op: "pane.split", Space: "w", Tab: tab, Float: true, Command: []string{"/bin/sh", "-c", "sleep 30"}})
	fsid := made.New
	res := command(t, c, LayoutCommand{Op: "pane.close", Space: "w", Tab: tab, SID: fsid, Undoable: true})
	if res.Hold == "" || !running(c, fsid) {
		t.Fatalf("undoable float pane.close: hold=%q running=%v", res.Hold, running(c, fsid))
	}
	w := holdSpaceOf(t, c)
	if w == nil || len(w.Tabs) != 1 || len(w.Tabs[0].Floats) != 0 {
		t.Fatalf("after float close, floats = %+v", w)
	}
	undone := command(t, c, LayoutCommand{Op: "hold.undo", Hold: res.Hold})
	if undone.New != fsid || undone.Tab != tab {
		t.Fatalf("hold.undo: %+v, want tab=%s sid=%s", undone, tab, fsid)
	}
	w = holdSpaceOf(t, c)
	if w == nil || len(w.Tabs) != 1 || len(w.Tabs[0].Floats) != 1 || w.Tabs[0].Floats[0].Pane.SID != fsid {
		t.Fatalf("after hold.undo, floats = %+v", w)
	}
}
