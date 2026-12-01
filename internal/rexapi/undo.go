package rexapi

import (
	"time"

	"gorex/internal/rex"
)

// maxUndoCloses is how many closes one client may undo: a new one past it
// frees the oldest held close, as Rex frees what a client closed many
// closes ago.
const maxUndoCloses = 8

// heldClose is a close the calling client may undo: the hold the GoRex
// server keeps, its sessions, and the blocks whose block_closed waits for
// it.
type heldClose struct {
	id      string
	client  string
	session string
	blocks  []string
	// quiet tells that no block_closed goes out when the hold is freed,
	// as Rex sends none for the blocks of a held session.
	quiet bool
	// suppressed tells that the event diff left a block_closed out for
	// the hold, which a close that the server did not keep sends now.
	suppressed bool
	timer      *time.Timer
}

// undoEntry is one close of a client's history, newest last.
type undoEntry struct {
	hold    string
	kind    string // "block", "window" or "session"
	session string
}

// pushUndo records a close, and returns the entries it pushed out.
func (r *clientRecord) pushUndo(e undoEntry) []undoEntry {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.undo = append(r.undo, e)
	if len(r.undo) <= maxUndoCloses {
		return nil
	}
	n := len(r.undo) - maxUndoCloses
	out := append([]undoEntry(nil), r.undo[:n]...)
	r.undo = append([]undoEntry(nil), r.undo[n:]...)
	return out
}

// popUndo returns the client's newest close, if any.
func (r *clientRecord) popUndo() (undoEntry, bool) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if len(r.undo) == 0 {
		return undoEntry{}, false
	}
	e := r.undo[len(r.undo)-1]
	r.undo = r.undo[:len(r.undo)-1]
	return e, true
}

// takeUndo returns the client's closes whose sessions match sid (all
// when sid is ""), and that match keep, leaving the rest.
func (r *clientRecord) takeUndo(sid string, all bool) []undoEntry {
	r.mu.Lock()
	defer r.mu.Unlock()
	var kept, out []undoEntry
	for _, e := range r.undo {
		if all || sid != "" && e.session == sid {
			out = append(out, e)
		} else {
			kept = append(kept, e)
		}
	}
	r.undo = kept
	return out
}

// beginHeld marks the blocks whose block_closed waits for a hold, before
// the close is made: the view may change before the close's answer comes,
// and its block_closed must not go out then.
func (g *Gateway) beginHeld(rec *clientRecord, session string, blocks []string, quiet bool) *heldClose {
	h := &heldClose{client: rec.id, session: session, blocks: blocks, quiet: quiet}
	g.mu.Lock()
	if g.heldBlocks == nil {
		g.heldBlocks = map[string]*heldClose{}
	}
	for _, b := range blocks {
		g.heldBlocks[b] = h
	}
	g.mu.Unlock()
	return h
}

// dropHeld forgets a held close the server did not keep: its blocks are
// closed like any other.
func (g *Gateway) dropHeld(h *heldClose) {
	if h == nil {
		return
	}
	g.mu.Lock()
	for _, b := range h.blocks {
		if g.heldBlocks[b] == h {
			delete(g.heldBlocks, b)
		}
	}
	g.mu.Unlock()
}

// emitBlockClosed sends block_closed for blocks whose close the event diff
// left out.
func (g *Gateway) emitBlockClosed(session string, blocks []string) {
	for _, b := range blocks {
		g.emitSession(session, "block_closed", blockIDPayload{BlockID: b})
	}
}

// finishHeldClose attaches the server's hold to a close marked by
// beginHeld, and makes the client's history name it. A close the server
// did not keep is forgotten.
func (g *Gateway) finishHeldClose(rec *clientRecord, kind string, h *heldClose, hold string) {
	if h == nil {
		return
	}
	if hold == "" {
		g.dropHeld(h)
		return
	}
	h.id = hold
	h.timer = time.AfterFunc(rex.HoldTTL, func() { g.releaseHeldClose(hold) })
	g.mu.Lock()
	if g.holds == nil {
		g.holds = map[string]*heldClose{}
	}
	g.holds[hold] = h
	g.mu.Unlock()
	for _, e := range rec.pushUndo(undoEntry{hold: hold, kind: kind, session: h.session}) {
		g.releaseHeldClose(e.hold)
	}
}

// holdLive tells whether a hold still waits to be undone.
func (g *Gateway) holdLive(hold string) bool {
	g.mu.Lock()
	defer g.mu.Unlock()
	return g.holds[hold] != nil
}

// heldBlock tells whether a block's block_closed waits for a hold, so the
// event diff leaves it out.
func (g *Gateway) heldBlock(block string) bool {
	g.mu.Lock()
	defer g.mu.Unlock()
	return g.heldBlocks[block] != nil
}

// finishHeld forgets a hold that was undone: its blocks came back, so no
// block_closed goes out.
func (g *Gateway) finishHeld(hold string) {
	g.mu.Lock()
	h := g.holds[hold]
	if h == nil {
		g.mu.Unlock()
		return
	}
	delete(g.holds, hold)
	for _, b := range h.blocks {
		if g.heldBlocks[b] == h {
			delete(g.heldBlocks, b)
		}
	}
	g.mu.Unlock()
	if h.timer != nil {
		h.timer.Stop()
	}
}

// releaseHeldClose frees a hold: the server ends its sessions, and
// block_closed goes out for its blocks once they are gone, unless the
// close was a held session.
func (g *Gateway) releaseHeldClose(hold string) {
	g.mu.Lock()
	h := g.holds[hold]
	if h == nil {
		g.mu.Unlock()
		return
	}
	delete(g.holds, hold)
	for _, b := range h.blocks {
		if g.heldBlocks[b] == h {
			delete(g.heldBlocks, b)
		}
	}
	g.mu.Unlock()
	if h.timer != nil {
		h.timer.Stop()
	}
	// The server frees the sessions now, rather than when its own minute
	// runs out: both are the same minute, and this one knows when.
	g.opt.Client.Command(rex.LayoutCommand{Op: "hold.release", Hold: hold})
	if h.quiet {
		return
	}
	for _, b := range h.blocks {
		g.emitSession(h.session, "block_closed", blockIDPayload{BlockID: b})
	}
}

// releaseClientHolds frees the client's holds: all of them, or those of a
// session it left.
func (g *Gateway) releaseClientHolds(rec *clientRecord, sid string, all bool) {
	for _, e := range rec.takeUndo(sid, all) {
		g.releaseHeldClose(e.hold)
	}
}

// keepSessionHolds marks the client whose holds survive a session's
// close, while finder runs: "" releases every hold of the session.
func (g *Gateway) keepSessionHolds(session, client string, keep bool) {
	g.mu.Lock()
	if keep {
		if g.keepHolds == nil {
			g.keepHolds = map[string]string{}
		}
		g.keepHolds[session] = client
	} else if g.keepHolds != nil {
		delete(g.keepHolds, session)
	}
	g.mu.Unlock()
}

// releaseSessionHolds frees the holds of a session that is gone, except
// those of the client that destroyed it with an undoable destroy.
func (g *Gateway) releaseSessionHolds(session string) {
	g.mu.Lock()
	keep := g.keepHolds[session]
	if g.keepHolds != nil {
		delete(g.keepHolds, session)
	}
	var ids []string
	for id, h := range g.holds {
		if h.session == session && h.client != keep {
			ids = append(ids, id)
		}
	}
	g.mu.Unlock()
	for _, id := range ids {
		g.releaseHeldClose(id)
	}
}

// filterHeldBlocks drops the block_closed events of blocks whose close is
// held: they go out when the hold is freed.
func (g *Gateway) filterHeldBlocks(events []change) []change {
	out := events[:0]
	for _, e := range events {
		if e.typ == "block_closed" {
			if p, ok := e.payload.(blockIDPayload); ok {
				g.mu.Lock()
				if h := g.heldBlocks[p.BlockID]; h != nil {
					h.suppressed = true
					g.mu.Unlock()
					continue
				}
				g.mu.Unlock()
			}
		}
		out = append(out, e)
	}
	return out
}

// methodClientUndoClose reopens what the calling client closed most
// recently, if it can still be undone.
func methodClientUndoClose(c *control, a args) (any, *apiError) {
	if aerr := a.reject(); aerr != nil {
		return nil, aerr
	}
	for {
		e, ok := c.rec.popUndo()
		if !ok {
			return nil, errNotFound("nothing left to reopen")
		}
		if !c.g.holdLive(e.hold) {
			continue
		}
		res, aerr := c.g.command(rex.LayoutCommand{Op: "hold.undo", Hold: e.hold})
		if aerr != nil {
			if aerr.Code == "not_found" {
				c.g.releaseHeldClose(e.hold)
				continue
			}
			return nil, aerr
		}
		c.g.finishHeld(e.hold)
		m, aerr := c.g.afterCommand(nil)
		if aerr != nil {
			return nil, aerr
		}
		sid := sessionID(res.Space)
		wid := ""
		if res.Tab != "" {
			wid = nameID(kWindow, "tab "+res.Tab)
			if s := m.byID[sid]; s != nil {
				for _, w := range s.windows {
					if w.tab == res.Tab {
						wid = w.id
						break
					}
				}
			}
		}
		if e.kind != "session" && c.rec.attachedTo(sid) {
			if s := m.byID[sid]; s != nil {
				var ids []string
				switch e.kind {
				case "block":
					ids = []string{blockID(res.New)}
				case "window":
					if w := s.window(wid); w != nil {
						for _, b := range w.allBlocks() {
							ids = append(ids, b.id)
						}
					}
				}
				if len(ids) > 0 {
					if _, changes := c.g.claimBlocks(c.rec, s, ids, "take", "take"); len(changes) > 0 {
						c.g.emitOwnerChanges(changes)
						c.g.rebuild()
					}
				}
			}
		}
		c.noteFocus(sid)
		out := map[string]any{"session_id": sid}
		if wid != "" {
			out["window_id"] = wid
		}
		if res.New != "" {
			out["block_id"] = blockID(res.New)
		}
		return out, nil
	}
}
