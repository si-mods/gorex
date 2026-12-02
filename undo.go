package main

import (
	"slices"
	"strings"
	"time"

	"gorex/internal/rex"
	"gorex/locales"
)

// maxUndoCloses is the maximum number of undoable closes kept per window.
// Pushing past it drops the oldest entry and releases its hold on the server.
const maxUndoCloses = 8

// undoKind is what an undoable close closed.
type undoKind string

const (
	undoPane  undoKind = "pane"
	undoTab   undoKind = "tab"
	undoSpace undoKind = "space"
)

// undoEntry records one undoable close in a window's LIFO history.
type undoEntry struct {
	hold    string
	kind    undoKind
	label   string
	at      time.Time
	spaceID string
	tabID   string
	sid     string
}

// undoStack is a window's LIFO history of held closes, newest last,
// capped at maxUndoCloses.
type undoStack struct {
	entries []undoEntry
	now     func() time.Time
}

func (u *undoStack) clock() time.Time {
	if u.now != nil {
		return u.now()
	}
	return time.Now()
}

// push appends e and returns any oldest entries evicted past maxUndoCloses.
func (u *undoStack) push(e undoEntry) []undoEntry {
	u.entries = append(u.entries, e)
	if len(u.entries) <= maxUndoCloses {
		return nil
	}
	n := len(u.entries) - maxUndoCloses
	evicted := append([]undoEntry(nil), u.entries[:n]...)
	u.entries = append([]undoEntry(nil), u.entries[n:]...)
	return evicted
}

// popLive pops the newest entry whose age is still under ttl, skipping
// expired entries.
func (u *undoStack) popLive(ttl time.Duration) (undoEntry, bool) {
	now := u.clock()
	for len(u.entries) > 0 {
		e := u.entries[len(u.entries)-1]
		u.entries = u.entries[:len(u.entries)-1]
		if now.Sub(e.at) < ttl {
			return e, true
		}
	}
	return undoEntry{}, false
}

// pushUndo records a held close, releases any evicted oldest holds on the
// server, and shows a brief status toast.
func (a *App) pushUndo(e undoEntry) {
	evicted := a.undo.push(e)
	if a.st != nil {
		for _, old := range evicted {
			if old.hold != "" {
				a.st.send(rex.LayoutCommand{Op: "hold.release", Hold: old.hold}, nil)
			}
		}
	}
	if e.label != "" {
		msg := locales.ToastClosed(e.label)
		if keys := cmdUndoClose.Keys; keys != "" {
			msg = locales.ToastClosedUndo(e.label, keys)
		}
		a.showToast(&toastMsg{kind: toastStatus, text: msg})
	}
}

func paneUndoLabel(p *Pane) string {
	if p == nil {
		return ""
	}
	name, _ := p.label()
	return strings.TrimSpace(name)
}

func tabUndoLabel(t *Tab) string {
	if t == nil {
		return ""
	}
	name, _ := t.label()
	return strings.TrimSpace(name)
}

func tabLocalOnly(t *Tab) bool {
	if t == nil {
		return false
	}
	panes := t.allPanes()
	if len(panes) == 0 {
		return false
	}
	hasSID := false
	for _, p := range panes {
		if p.host != nil {
			return false
		}
		if p.SID != "" {
			hasSID = true
		}
	}
	return hasSID
}

func spaceLocalOnly(tabs []*Tab) bool {
	if len(tabs) == 0 {
		return false
	}
	hasSID := false
	for _, t := range tabs {
		for _, p := range t.allPanes() {
			if p.host != nil {
				return false
			}
			if p.SID != "" {
				hasSID = true
			}
		}
	}
	return hasSID
}

func (a *App) canHoldLocal() bool {
	return a.st != nil && a.st.client != nil && !a.st.readOnly && a.ws != nil && a.ws.host == nil
}

// userClosePane closes p for a human action (⌘W, close button, confirm yes),
// asking the server to hold the pane so Undo Close can reopen it.
// Falls back to immediate closePane when the pane cannot be held.
func (a *App) userClosePane(p *Pane) {
	if p == nil || p.closed {
		return
	}
	if !a.canHoldLocal() || p.host != nil || p.SID == "" || p.Tab == nil {
		a.closePane(p)
		return
	}
	spaceID, tabID, sid, label := a.ws.ID, p.Tab.UID, p.SID, paneUndoLabel(p)
	a.st.send(rex.LayoutCommand{
		Op:       "pane.close",
		Space:    spaceID,
		Tab:      tabID,
		SID:      sid,
		Undoable: true,
	}, func(res rex.LayoutCommand) {
		if res.Code == "" && res.Hold != "" {
			a.pushUndo(undoEntry{
				hold:    res.Hold,
				kind:    undoPane,
				label:   label,
				at:      a.undo.clock(),
				spaceID: spaceID,
				tabID:   tabID,
				sid:     sid,
			})
		}
	})
}

// userCloseTab closes t for a human action (⇧⌘W, tab close button, menu,
// confirm yes), asking the server to hold the tab so Undo Close can reopen it.
// Falls back to immediate closeTab when the tab cannot be held.
func (a *App) userCloseTab(t *Tab) {
	if t == nil {
		return
	}
	if !a.canHoldLocal() || t.UID == "" || !tabLocalOnly(t) {
		a.closeTab(t)
		return
	}
	spaceID, tabID, label := a.ws.ID, t.UID, tabUndoLabel(t)
	a.st.send(rex.LayoutCommand{
		Op:       "tab.close",
		Space:    spaceID,
		Tab:      tabID,
		Undoable: true,
	}, func(res rex.LayoutCommand) {
		if res.Code == "" && res.Hold != "" {
			a.pushUndo(undoEntry{
				hold:    res.Hold,
				kind:    undoTab,
				label:   label,
				at:      a.undo.clock(),
				spaceID: spaceID,
				tabID:   tabID,
			})
		}
	})
}

// userCloseWorkspace closes the window's workspace for a human action
// (Close Project confirm yes), asking the server to hold it so Undo Close
// can reopen it. Falls back to immediate closeWorkspace when it cannot be held.
func (a *App) userCloseWorkspace() {
	st, w := a.st, a.ws
	if st == nil || w == nil {
		return
	}
	if !a.canHoldLocal() || !spaceLocalOnly(a.tabs) {
		a.closeWorkspace()
		return
	}
	spaceID, label := w.ID, strings.TrimSpace(w.Name)
	next := st.freeAfter(w)
	if next == nil {
		next = st.freeWorkspace()
	}
	if next != nil {
		a.show(next)
	}
	st.send(rex.LayoutCommand{
		Op:       "space.close",
		Space:    spaceID,
		Undoable: true,
	}, func(res rex.LayoutCommand) {
		if res.Code == "" && res.Hold != "" {
			a.pushUndo(undoEntry{
				hold:    res.Hold,
				kind:    undoSpace,
				label:   label,
				at:      a.undo.clock(),
				spaceID: spaceID,
			})
		}
	})
}

// undoClose pops the newest live held close from the window's stack and asks
// the server to put it back. Expired or already-released holds are skipped;
// if nothing live remains, it does nothing visible.
func (a *App) undoClose() {
	if a.st == nil || a.st.client == nil || a.st.readOnly {
		return
	}
	e, ok := a.undo.popLive(rex.HoldTTL)
	if !ok {
		return
	}
	a.st.send(rex.LayoutCommand{Op: "hold.undo", Hold: e.hold}, func(res rex.LayoutCommand) {
		if res.Code == "hold_not_found" {
			a.undoClose()
			return
		}
		if res.Code != "" {
			return
		}
		if res.Space != "" && (a.ws == nil || a.ws.ID != res.Space) {
			if w := a.st.byID(res.Space); w != nil {
				a.showWorkspace(w)
			}
		}
		if res.Tab != "" {
			if t := a.tabByUID(res.Tab); t != nil {
				if i := slices.Index(a.tabs, t); i >= 0 && a.active != i {
					a.selectTab(i)
				}
			}
		}
		if res.New != "" {
			if p := a.localPane(res.New); p != nil {
				a.revealNew(p)
			}
		}
	})
}
