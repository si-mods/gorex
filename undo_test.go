package main

import (
	"slices"
	"strings"
	"testing"
	"time"

	"gorex/internal/rex"
)

// TestUndoClosePane checks that a human pane close (⌘W / closeFocused) sends
// Undoable: true, keeps the session running, records a hold, shows a status
// toast, and that Undo Close restores the pane with its session and focus.
func TestUndoClosePane(t *testing.T) {
	a, tt := newTestApp(t)
	a.split(false)
	tab := a.tab()
	if len(tab.panes()) != 2 {
		t.Fatalf("panes = %d, want 2", len(tab.panes()))
	}
	closed := tab.Focus
	closedSID := closed.SID

	a.closeFocused()
	if len(tab.panes()) != 1 {
		t.Fatalf("after closeFocused, panes = %d, want 1", len(tab.panes()))
	}
	if len(a.undo.entries) != 1 {
		t.Fatalf("undo stack = %d, want 1", len(a.undo.entries))
	}
	e := a.undo.entries[0]
	if e.kind != undoPane || e.hold == "" || e.sid != closedSID || e.tabID != tab.UID || e.spaceID != a.ws.ID || e.at.IsZero() {
		t.Fatalf("unexpected undo entry: %+v", e)
	}
	if !slices.Contains(liveSIDs(t, a.client), closedSID) {
		t.Fatal("held pane session ended prematurely")
	}
	if got := a.toast.text(); !strings.Contains(got, "Closed") {
		t.Errorf("toast = %q, want status toast", got)
	}

	a.undoClose()
	if len(tab.panes()) != 2 {
		t.Fatalf("after undoClose, panes = %d, want 2", len(tab.panes()))
	}
	if p := a.localPane(closedSID); p == nil || tab.Focus != p {
		t.Fatalf("restored pane %q not found or not focused (focus=%v)", closedSID, tab.Focus)
	}
	if len(a.undo.entries) != 0 {
		t.Errorf("undo stack = %d, want 0", len(a.undo.entries))
	}
	_ = tt
}

// TestUndoCloseFloatPane checks that closing a floating pane through
// askClosePane (same path as the float × button) is undoable and restores
// the float with its session.
func TestUndoCloseFloatPane(t *testing.T) {
	a, _ := newTestApp(t)
	a.newFloat(nil)
	tab := a.tab()
	if len(tab.Floats) != 1 {
		t.Fatalf("floats = %d, want 1", len(tab.Floats))
	}
	fp := tab.Floats[0].Pane
	sid := fp.SID

	a.askClosePane(fp)
	if len(tab.Floats) != 0 {
		t.Fatalf("after askClosePane, floats = %d, want 0", len(tab.Floats))
	}
	if len(a.undo.entries) != 1 || a.undo.entries[0].sid != sid {
		t.Fatalf("undo stack = %+v, want hold for %s", a.undo.entries, sid)
	}
	if !slices.Contains(liveSIDs(t, a.client), sid) {
		t.Fatal("held float session ended prematurely")
	}

	a.undoClose()
	if len(tab.Floats) != 1 || tab.Floats[0].Pane.SID != sid {
		t.Fatalf("after undoClose, floats = %d, want float %s", len(tab.Floats), sid)
	}
}

// TestUndoCloseTab checks that ⇧⌘W (closeActiveTab) sends Undoable: true,
// records a tab hold, and Undo Close reopens the tab with its ID and session.
func TestUndoCloseTab(t *testing.T) {
	a, _ := newTestApp(t)
	a.newTab(testShell.dir)
	if len(a.tabs) != 2 {
		t.Fatalf("tabs = %d, want 2", len(a.tabs))
	}
	tab := a.tab()
	tabUID := tab.UID
	sid := tab.Focus.SID

	a.closeActiveTab()
	if len(a.tabs) != 1 {
		t.Fatalf("after closeActiveTab, tabs = %d, want 1", len(a.tabs))
	}
	if len(a.undo.entries) != 1 || a.undo.entries[0].kind != undoTab || a.undo.entries[0].tabID != tabUID {
		t.Fatalf("undo stack = %+v, want tab hold for %s", a.undo.entries, tabUID)
	}
	if !slices.Contains(liveSIDs(t, a.client), sid) {
		t.Fatal("held tab session ended prematurely")
	}

	a.undoClose()
	if len(a.tabs) != 2 {
		t.Fatalf("after undoClose, tabs = %d, want 2", len(a.tabs))
	}
	restored := a.tabByUID(tabUID)
	if restored == nil || a.tab() != restored || a.localPane(sid) == nil {
		t.Fatalf("restored tab %s not active or missing session %s", tabUID, sid)
	}
}

// TestUndoCloseConfirmDialog checks that confirming a running-pane popconfirm
// still closes undoably.
func TestUndoCloseConfirmDialog(t *testing.T) {
	a, _ := newTestApp(t)
	a.split(false)
	p := a.tab().Focus
	p.info.Command = true
	sid := p.SID

	a.askClosePane(p)
	if !a.closeAsk.open || len(a.tab().panes()) != 2 {
		t.Fatalf("expected popconfirm open with 2 panes, open=%v panes=%d", a.closeAsk.open, len(a.tab().panes()))
	}
	a.endAsked()
	if len(a.tab().panes()) != 1 {
		t.Fatalf("after endAsked, panes = %d, want 1", len(a.tab().panes()))
	}
	if len(a.undo.entries) != 1 || a.undo.entries[0].sid != sid {
		t.Fatalf("undo stack = %+v, want hold for %s", a.undo.entries, sid)
	}

	a.undoClose()
	if a.localPane(sid) == nil {
		t.Fatalf("pane %s not restored after undoClose", sid)
	}
}

// TestUndoCloseWorkspace checks that confirming Close Project sends
// Undoable: true, switches to another space, keeps sessions alive, and Undo
// Close brings the workspace back.
func TestUndoCloseWorkspace(t *testing.T) {
	a, tt := newTestApp(t)
	st := a.st
	first := a.ws
	firstID := first.ID
	firstSID := a.tab().Focus.SID
	other := st.newTestSpace()
	a.showWorkspace(other)
	a.newTab(testShell.dir)
	a.showWorkspace(first)

	a.askCloseWorkspace()
	tt.Frame()
	if err := tt.Click(cmdCloseSession.Title()); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	tt.Frame()
	if a.ws != other || slices.Contains(st.workspaces, first) {
		t.Fatalf("after Close Project, ws=%v, still in store=%v", a.ws, slices.Contains(st.workspaces, first))
	}
	if len(a.undo.entries) != 1 || a.undo.entries[0].kind != undoSpace || a.undo.entries[0].spaceID != firstID {
		t.Fatalf("undo stack = %+v, want space hold for %s", a.undo.entries, firstID)
	}
	if !slices.Contains(liveSIDs(t, a.client), firstSID) {
		t.Fatal("held workspace session ended prematurely")
	}

	a.undoClose()
	if a.ws == nil || a.ws.ID != firstID || a.localPane(firstSID) == nil {
		t.Fatalf("after undoClose, ws=%v pane=%v, want space %s with %s", a.ws, a.localPane(firstSID), firstID, firstSID)
	}
}

// TestNonHumanClosesNotUndoable checks that scripted/internal closes
// (closePane, closeTab, closeWorkspace, clientCommand) do not record holds
// and end their sessions immediately.
func TestNonHumanClosesNotUndoable(t *testing.T) {
	a, _ := newTestApp(t)
	a.split(false)
	p := a.tab().Focus
	pSID := p.SID
	a.closePane(p)
	a.saveNow()
	if len(a.undo.entries) != 0 {
		t.Fatalf("closePane recorded undo entries: %+v", a.undo.entries)
	}
	if slices.Contains(liveSIDs(t, a.client), pSID) {
		t.Errorf("closePane kept session %s alive", pSID)
	}

	a.newTab(testShell.dir)
	tab := a.tab()
	tabSID := tab.Focus.SID
	a.closeTab(tab)
	a.saveNow()
	if len(a.undo.entries) != 0 {
		t.Fatalf("closeTab recorded undo entries: %+v", a.undo.entries)
	}
	if slices.Contains(liveSIDs(t, a.client), tabSID) {
		t.Errorf("closeTab kept session %s alive", tabSID)
	}

	a.split(false)
	cliSID := a.tab().Focus.SID
	if res := clientCommand(a, rex.LayoutCommand{Op: "pane.close", Space: a.ws.ID, SID: cliSID}); res.Code != "" {
		t.Fatalf("client pane.close: %+v", res)
	}
	if len(a.undo.entries) != 0 {
		t.Fatalf("scripted pane.close recorded undo entries: %+v", a.undo.entries)
	}
	if slices.Contains(liveSIDs(t, a.client), cliSID) {
		t.Errorf("scripted pane.close kept session %s alive", cliSID)
	}
}

// TestUndoCloseSkipsExpiredAndNoOpWhenEmpty checks that Undo Close skips
// locally expired and server-released holds, and does nothing visible when
// nothing live remains.
func TestUndoCloseSkipsExpiredAndNoOpWhenEmpty(t *testing.T) {
	a, _ := newTestApp(t)
	// Empty stack is a silent no-op.
	a.undoClose()
	if a.err != "" || a.toast.text() != "" {
		t.Fatalf("empty undoClose showed feedback: err=%q toast=%q", a.err, a.toast.text())
	}

	// Create 3 extra panes and close them in order: p1, p2, p3.
	a.split(false)
	p1 := a.tab().Focus.SID
	a.split(false)
	p2 := a.tab().Focus.SID
	a.split(false)
	p3 := a.tab().Focus.SID

	now := time.Now()
	a.undo.now = func() time.Time { return now }

	a.askClosePane(a.localPane(p1))
	a.askClosePane(a.localPane(p2))
	a.askClosePane(a.localPane(p3))
	if len(a.undo.entries) != 3 {
		t.Fatalf("undo stack = %d, want 3", len(a.undo.entries))
	}

	// Mark p3 locally expired (older than HoldTTL) and release p2 on the server
	// so the server returns hold_not_found for p2; undoClose must skip both and
	// restore p1.
	a.undo.entries[2].at = now.Add(-rex.HoldTTL - time.Second)
	if res := clientCommand(a, rex.LayoutCommand{Op: "hold.release", Hold: a.undo.entries[1].hold}); res.Code != "" {
		t.Fatalf("hold.release: %+v", res)
	}

	a.undoClose()
	if a.localPane(p1) == nil {
		t.Fatalf("expected p1 (%s) to be restored after skipping expired p3 and released p2", p1)
	}
	if a.localPane(p2) != nil || a.localPane(p3) != nil {
		t.Fatal("expired or released pane should not be restored")
	}
	if a.err != "" {
		t.Errorf("unexpected error banner: %q", a.err)
	}
}

// TestUndoCloseStackCapsAt8 checks that pushing a 9th undoable close drops
// the oldest entry and releases its hold on the server.
func TestUndoCloseStackCapsAt8(t *testing.T) {
	a, _ := newTestApp(t)
	sids := make([]string, 9)
	for i := range sids {
		a.split(false)
		p := a.tab().Focus
		sids[i] = p.SID
		a.closeFocused()
	}
	if len(a.undo.entries) != maxUndoCloses {
		t.Fatalf("undo stack = %d, want %d", len(a.undo.entries), maxUndoCloses)
	}
	if a.undo.entries[0].sid != sids[1] || a.undo.entries[maxUndoCloses-1].sid != sids[8] {
		t.Fatalf("stack bounds = [%s .. %s], want [%s .. %s]",
			a.undo.entries[0].sid, a.undo.entries[maxUndoCloses-1].sid, sids[1], sids[8])
	}
	// The oldest (sids[0]) was evicted and released on the server.
	if slices.Contains(liveSIDs(t, a.client), sids[0]) {
		t.Errorf("evicted hold session %s is still alive on server", sids[0])
	}
	// The newest (sids[8]) is still live and undoable.
	a.undoClose()
	if a.localPane(sids[8]) == nil {
		t.Fatalf("newest closed pane %s not restored", sids[8])
	}
}

// TestUndoCloseThenShellExitClosesOtherPane checks that after an undoable
// close syncs the layout immediately, a shell exiting in another pane still
// reconciles and closes its pane cleanly.
func TestUndoCloseThenShellExitClosesOtherPane(t *testing.T) {
	a, tt := newTestApp(t)
	tab := a.tab()
	a.split(false)
	right := tab.Focus
	waitFor(t, tt, "right shell", func() bool { return right.term != nil })

	a.newTab(testShell.dir)
	if len(a.tabs) != 2 {
		t.Fatalf("tabs = %d, want 2", len(a.tabs))
	}
	a.closeFocused()
	if len(a.tabs) != 1 || len(a.undo.entries) != 1 {
		t.Fatalf("after undoable close: tabs=%d holds=%d", len(a.tabs), len(a.undo.entries))
	}

	a.selectTab(0)
	tab.setFocus(right)
	right.term.Send([]byte("exit\r"))
	waitFor(t, tt, "exited pane to close", func() bool { return len(tab.panes()) == 1 })
}
