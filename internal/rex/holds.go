//go:build darwin || linux || windows

package rex

import (
	"bytes"
	"encoding/json"
	"time"

	"gorex/internal/layout"
)

// HoldTTL is how long an undoable close keeps what it closed running, out
// of the layout, for a client to bring back with client.undo_close.
var HoldTTL = time.Minute

// heldClose is what an undoable close keeps: the sessions of the panes it
// closed stay running, and what the layout held is kept to be put back.
// The zero fields of the kinds that do not use them are left empty.
type heldClose struct {
	id    string
	kind  string // "block", "tab" or "space"
	space string // the workspace the close was in
	sids  []string
	timer *time.Timer

	// A block: the pane, and where it was. float is set for a floating
	// pane, whose place in the tab is floatIndex. A tiled pane is put
	// back where the node that took its split's place, sibling, is now,
	// as a split of ratio and vertical with the pane on the left (or
	// above) when left is set.
	pane       *layout.Node
	float      *layout.Float
	floatIndex int
	tabID      string
	tabName    string
	closedTab  bool // the pane was the tab's last, and took the tab with it
	sibling    []byte
	ratio      float32
	vertical   bool
	left       bool

	// A tab: the window's tab, and its place among the workspace's.
	tab      layout.Tab
	tabIndex int

	// A space: the workspace, and its place among the sessions.
	ws      layout.Workspace
	wsIndex int
}

// nodeShape is a subtree's arrangement, without its panes' facts: what
// tells the node that took a closed pane's place, when the pane comes
// back.
func nodeShape(n *layout.Node) []byte {
	type shape struct {
		SID      string  `json:"sid,omitempty"`
		Host     string  `json:"host,omitempty"`
		Ratio    float32 `json:"ratio,omitempty"`
		Vertical bool    `json:"vertical,omitempty"`
		A        *shape  `json:"a,omitempty"`
		B        *shape  `json:"b,omitempty"`
	}
	var shapeOf func(*layout.Node) *shape
	shapeOf = func(n *layout.Node) *shape {
		if n == nil {
			return nil
		}
		s := &shape{SID: n.SID, Host: n.Host}
		if !n.IsLeaf() {
			s.Ratio, s.Vertical = n.Ratio, n.Vertical
			s.A, s.B = shapeOf(n.A), shapeOf(n.B)
		}
		return s
	}
	b, _ := json.Marshal(shapeOf(n))
	return b
}

// findShape returns the node of root whose arrangement is shape, nil for
// none: the pane beside a closed one, as it is now.
func findShape(root *layout.Node, shape []byte) *layout.Node {
	if root == nil || shape == nil {
		return nil
	}
	if bytes.Equal(nodeShape(root), shape) {
		return root
	}
	if n := findShape(root.A, shape); n != nil {
		return n
	}
	return findShape(root.B, shape)
}

// newHold makes a held close of the sessions and the workspace.
func newHold(kind, space string, sids []string) *heldClose {
	return &heldClose{id: "hold_" + newID(), kind: kind, space: space, sids: sids}
}

// localOnly tells whether every pane under n runs on this machine, which
// a hold keeps: another host's session cannot be kept alive here.
func localOnly(nodes ...*layout.Node) bool {
	for _, n := range nodes {
		for _, l := range layout.Leaves(n) {
			if l.Host != "" {
				return false
			}
		}
	}
	return true
}

// holdPane records what closing p of t keeps: the pane and where it was.
// It returns nil when the pane runs on another host or has no session.
func holdPane(t *layout.Tab, p spot) *heldClose {
	if p.n.SID == "" || !localOnly(p.n) {
		return nil
	}
	h := newHold("block", p.w.ID, []string{p.n.SID})
	h.tabID, h.tabName = t.ID, t.Name
	if p.fi >= 0 {
		f := t.Floats[p.fi]
		h.float, h.floatIndex = &f, p.fi
		return h
	}
	if parent := layout.Parent(t.Root, p.n); parent != nil {
		var sibling *layout.Node
		h.left = parent.A == p.n
		if h.left {
			sibling = parent.B
		} else {
			sibling = parent.A
		}
		h.sibling, h.ratio, h.vertical = nodeShape(sibling), parent.Ratio, parent.Vertical
	}
	leaf := *p.n
	h.pane = &leaf
	return h
}

// holdTab records what closing t of w keeps: the tab, and its place among
// the workspace's.
func holdTab(w *layout.Workspace, ti int) *heldClose {
	t := &w.Tabs[ti]
	if !localOnly(t.Roots()...) {
		return nil
	}
	h := newHold("tab", w.ID, nil)
	for _, r := range t.Roots() {
		for _, l := range layout.Leaves(r) {
			if l.SID != "" {
				h.sids = append(h.sids, l.SID)
			}
		}
	}
	h.tab, h.tabIndex = *t, ti
	return h
}

// holdSpace records what closing w keeps: the workspace and its place
// among the sessions.
func holdSpace(st *layout.Store, w *layout.Workspace) *heldClose {
	var roots []*layout.Node
	for i := range w.Tabs {
		roots = append(roots, w.Tabs[i].Roots()...)
	}
	if !localOnly(roots...) {
		return nil
	}
	h := newHold("space", w.ID, nil)
	for _, r := range roots {
		for _, l := range layout.Leaves(r) {
			if l.SID != "" {
				h.sids = append(h.sids, l.SID)
			}
		}
	}
	h.ws = *w
	h.wsIndex = -1
	for i := range st.Sessions {
		if st.Sessions[i].ID == w.ID {
			h.wsIndex = i
			break
		}
	}
	return h
}

// addHolds starts the held closes of a successful change, under
// applyMu: their sessions stay running until the hold is undone or
// released.
func (s *Server) addHolds(list []*heldClose) {
	if len(list) == 0 {
		return
	}
	s.mu.Lock()
	if s.holds == nil {
		s.holds = map[string]*heldClose{}
		s.heldSIDs = map[string]bool{}
	}
	for _, h := range list {
		s.holds[h.id] = h
		for _, sid := range h.sids {
			s.heldSIDs[sid] = true
		}
		id := h.id
		h.timer = time.AfterFunc(HoldTTL, func() { s.expireHold(id) })
	}
	s.mu.Unlock()
}

// takeHold removes a held close and stops its timer, and returns the
// sessions it keeps, which the caller ends once the layout is settled.
// Under applyMu; it locks s.mu.
func (s *Server) takeHold(id string) *heldClose {
	s.mu.Lock()
	defer s.mu.Unlock()
	h := s.holds[id]
	if h == nil {
		return nil
	}
	delete(s.holds, id)
	for _, sid := range h.sids {
		delete(s.heldSIDs, sid)
	}
	if h.timer != nil {
		h.timer.Stop()
	}
	return h
}

// expireHold releases a hold whose minute ran out: its sessions end, and
// nothing of the layout changes, as the close already took it away.
func (s *Server) expireHold(id string) {
	s.applyMu.Lock()
	h := s.takeHold(id)
	s.applyMu.Unlock()
	if h != nil {
		s.endAll(h.sids)
	}
}

// releaseHold makes a hold.release command: the sessions end at once, as
// when the hold runs out.
func (s *Server) releaseHold(id string) LayoutCommand {
	s.applyMu.Lock()
	h := s.takeHold(id)
	s.applyMu.Unlock()
	if h == nil {
		return LayoutCommand{Code: "hold_not_found", Error: "no such held close"}
	}
	s.endAll(h.sids)
	return LayoutCommand{}
}

// undoHold puts a held close back into the layout, under applyMu: the
// sessions it kept go back in the places they had, or into a new tab at
// the end when that place is gone.
func (s *Server) undoHold(st *layout.Store, a *applying, c LayoutCommand) LayoutCommand {
	s.mu.Lock()
	h := s.holds[c.Hold]
	s.mu.Unlock()
	if h == nil {
		return LayoutCommand{Code: "hold_not_found", Error: "no such held close, or its minute ran out"}
	}
	res := LayoutCommand{Space: h.space}
	switch h.kind {
	case "block":
		return undoBlock(st, a, h, res)
	case "tab":
		w := st.Space(h.space)
		if w == nil {
			return LayoutCommand{Code: "hold_not_found", Error: "the session of the held window is gone"}
		}
		t := h.tab
		at := min(h.tabIndex, len(w.Tabs))
		w.Tabs = append(w.Tabs, layout.Tab{})
		copy(w.Tabs[at+1:], w.Tabs[at:])
		w.Tabs[at] = t
		w.Active = at
		a.touch(t.ID, nil)
		res.Tab = t.ID
		res.New = focusedSID(&t)
	case "space":
		ws := h.ws
		if st.Space(ws.ID) != nil {
			return LayoutCommand{Code: "conflict", Error: "the session is back already"}
		}
		at := max(min(h.wsIndex, len(st.Sessions)), 0)
		st.Sessions = append(st.Sessions, layout.Workspace{})
		copy(st.Sessions[at+1:], st.Sessions[at:])
		st.Sessions[at] = ws
		for i := range ws.Tabs {
			a.touch(ws.Tabs[i].ID, nil)
		}
		if ws.Active >= 0 && ws.Active < len(ws.Tabs) {
			res.Tab = ws.Tabs[ws.Active].ID
		}
		res.New = activeSID(&ws)
	default:
		return LayoutCommand{Code: "internal", Error: "unknown held close kind " + h.kind}
	}
	a.holdsUndone = append(a.holdsUndone, h.id)
	return res
}

// undoBlock puts a held pane back in its tab, or into a new tab at the
// end when its place is gone.
func undoBlock(st *layout.Store, a *applying, h *heldClose, res LayoutCommand) LayoutCommand {
	w := st.Space(h.space)
	var t *layout.Tab
	if w != nil {
		for i := range w.Tabs {
			if w.Tabs[i].ID == h.tabID {
				t = &w.Tabs[i]
				res.Tab = t.ID
				break
			}
		}
	}
	leaf := *h.pane
	if t != nil {
		a.touch(t.ID, t)
		if h.float != nil {
			at := min(h.floatIndex, len(t.Floats))
			t.Floats = append(t.Floats, layout.Float{})
			copy(t.Floats[at+1:], t.Floats[at:])
			t.Floats[at] = *h.float
			t.FocusFloat = at + 1
			w.Active = tabIndex(w, t.ID)
			res.New = leaf.SID
			a.holdsUndone = append(a.holdsUndone, h.id)
			return res
		}
		if n := findShape(t.Root, h.sibling); n != nil {
			split := &layout.Node{Ratio: h.ratio, Vertical: h.vertical}
			if h.left {
				split.A, split.B = &leaf, n
			} else {
				split.A, split.B = n, &leaf
			}
			t.Replace(n, split)
			t.Focus, t.FocusFloat, t.Zoom = layout.LeafIndex(t.Root, leaf.SID), 0, false
			w.Active = tabIndex(w, t.ID)
			res.New = leaf.SID
			a.holdsUndone = append(a.holdsUndone, h.id)
			return res
		}
	}
	// The place is gone: a new window at the end.
	if w == nil {
		return LayoutCommand{Code: "hold_not_found", Error: "the session of the held block is gone"}
	}
	id := layout.NewTabID()
	if h.closedTab && st.Space(h.space) != nil && !hasTab(st, h.tabID) {
		// The window closed with its last pane: it comes back with its
		// ID, as Rex says.
		id = h.tabID
	}
	nt := layout.Tab{ID: id, Name: h.tabName, Root: &leaf}
	at := len(w.Tabs)
	w.Tabs = append(w.Tabs, nt)
	w.Active = at
	a.touch(nt.ID, nil)
	res.Tab, res.New = nt.ID, leaf.SID
	a.holdsUndone = append(a.holdsUndone, h.id)
	return res
}

// tabIndex returns the place of a tab in a workspace, 0 for none.
func tabIndex(w *layout.Workspace, id string) int {
	for i := range w.Tabs {
		if w.Tabs[i].ID == id {
			return i
		}
	}
	return 0
}

// focusedSID returns the session of a tab's focused pane, "" for none.
func focusedSID(t *layout.Tab) string {
	if t.FocusFloat > 0 && t.FocusFloat <= len(t.Floats) {
		if l := layout.FirstLeaf(t.Floats[t.FocusFloat-1].Pane); l != nil {
			return l.SID
		}
	}
	if leaves := layout.Leaves(t.Root); t.Focus >= 0 && t.Focus < len(leaves) {
		return leaves[t.Focus].SID
	}
	if l := layout.FirstLeaf(t.Root); l != nil {
		return l.SID
	}
	return ""
}

// activeSID returns the session of a workspace's active tab's focused
// pane, "" for none.
func activeSID(w *layout.Workspace) string {
	if w.Active < 0 || w.Active >= len(w.Tabs) {
		return ""
	}
	return focusedSID(&w.Tabs[w.Active])
}

// holdPaneIf holds p when the close asked to be undoable and the pane can
// be kept.
func holdPaneIf(c LayoutCommand, t *layout.Tab, p spot) *heldClose {
	if !c.Undoable {
		return nil
	}
	return holdPane(t, p)
}

// holdTabIf holds t when the close asked to be undoable and the tab can
// be kept.
func holdTabIf(c LayoutCommand, w *layout.Workspace, ti int) *heldClose {
	if !c.Undoable {
		return nil
	}
	return holdTab(w, ti)
}

// holdSpaceIf holds w when the close asked to be undoable and the space
// can be kept.
func holdSpaceIf(c LayoutCommand, st *layout.Store, w *layout.Workspace) *heldClose {
	if !c.Undoable {
		return nil
	}
	return holdSpace(st, w)
}
