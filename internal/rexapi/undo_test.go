package rexapi

import (
	"encoding/json"
	"slices"
	"strings"
	"testing"
	"time"

	"gorex/internal/rex"
)

// undoSession makes a session of one window with two blocks, attaches to
// it, and returns its ID, window and block IDs.
func undoSession(t *testing.T, c *testConn) (sid, window, block string) {
	t.Helper()
	created := callChecked(t, c, "session.create", map[string]any{
		"label": "undo",
		"initial_windows": []any{
			map[string]any{"window_label": "one", "layout": splitLayout("horizontal", 0.5)},
		},
	})
	sid = created["session_id"].(string)
	callChecked(t, c, "session.attach", map[string]any{"session_id": sid})
	view := viewOf(t, c, sid)
	window = windowOf(t, view, 0)["window_id"].(string)
	block = blockIDsOf(t, view, 0)[0]
	return sid, window, block
}

// TestUndoCloseBlock: an undoable block close keeps the block running, out
// of the view, until client.undo_close brings it back with its IDs.
func TestUndoCloseBlock(t *testing.T) {
	f := startFixture(t)
	f.setLayout(emptyStore())
	c := f.dialControl()
	c.hello(apiRevision)
	c1 := welcomeID(t, c.welcome)
	sid, window, block := undoSession(t, c)
	before := len(f.g.sessionsNow())

	res := callChecked(t, c, "block.close", map[string]any{
		"session_id": sid, "block_id": block, "undoable": true,
	})
	if res["block_id"] != block {
		t.Errorf("closed %v, want %v", res["block_id"], block)
	}
	if e := failure(t, c.request("desc", "session.describe_block", map[string]any{"session_id": sid, "block_id": block})); e["code"] != "not_found" {
		t.Errorf("the held block is still named: %v", e)
	}
	if got := len(f.g.sessionsNow()); got != before {
		t.Errorf("sessions = %d, want the held block's session still running (%d)", got, before)
	}

	out := callChecked(t, c, "client.undo_close", nil)
	if out["session_id"] != sid || out["window_id"] != window || out["block_id"] != block {
		t.Fatalf("undo brought %v, want %s/%s/%s", out, sid, window, block)
	}
	if got := result(t, c.request("desc2", "session.describe_block", map[string]any{"session_id": sid, "block_id": block})); got["block"] == nil {
		t.Error("the block did not come back")
	}
	if owner := ownerOfBlock(t, c, sid, block); owner != c1 {
		t.Errorf("owner %q, want the caller %q", owner, c1)
	}
	if e := failure(t, c.request("again", "client.undo_close", nil)); e["code"] != "not_found" {
		t.Errorf("a second undo: %v, want not_found", e)
	}
}

// TestUndoCloseWindow: an undoable window close brings the window back at
// its place with its label and blocks, its sessions running meanwhile.
func TestUndoCloseWindow(t *testing.T) {
	f := startFixture(t)
	f.setLayout(emptyStore())
	c := f.dialControl()
	c.hello(apiRevision)
	created := callChecked(t, c, "session.create", map[string]any{
		"label": "undo",
		"initial_windows": []any{
			map[string]any{"window_label": "one", "layout": blockLayout()},
			map[string]any{"window_label": "two", "layout": blockLayout()},
		},
	})
	sid := created["session_id"].(string)
	callChecked(t, c, "session.attach", map[string]any{"session_id": sid})
	view := viewOf(t, c, sid)
	first := windowOf(t, view, 0)["window_id"].(string)
	blocks := blockIDsOf(t, view, 0)
	before := len(f.g.sessionsNow())

	callChecked(t, c, "session.close_window", map[string]any{
		"session_id": sid, "window_id": first, "undoable": true,
	})
	if got := len(viewOf(t, c, sid)["windows"].([]any)); got != 1 {
		t.Fatalf("windows = %d, want 1", got)
	}
	if got := len(f.g.sessionsNow()); got != before {
		t.Errorf("sessions = %d, want the held window's sessions running (%d)", got, before)
	}

	out := callChecked(t, c, "client.undo_close", nil)
	if out["window_id"] != first || out["session_id"] != sid {
		t.Fatalf("undo brought %v, want window %s", out, first)
	}
	view = viewOf(t, c, sid)
	back := windowOf(t, view, 0)
	if back["window_id"] != first || back["label"] != "one" {
		t.Errorf("the window came back as %v", back)
	}
	if got := blocksOfWindow(back); !slices.Equal(got, blocks) {
		t.Errorf("blocks %v, want %v", got, blocks)
	}
	if out["block_id"] != back["focused_block_id"] {
		t.Errorf("answer block %v, window focus %v", out["block_id"], back["focused_block_id"])
	}
}

// TestUndoCloseSession: an undoable destroy keeps the session hidden with
// its programs running, and brings it back with its ID and no owner.
func TestUndoCloseSession(t *testing.T) {
	f := startFixture(t)
	f.setLayout(emptyStore())
	c := f.dialControl()
	c.hello(apiRevision)
	created := callChecked(t, c, "session.create", map[string]any{"label": "gone", "initial_windows": []any{
		map[string]any{"window_label": "one", "layout": blockLayout()},
	}})
	sid := created["session_id"].(string)
	callChecked(t, c, "session.attach", map[string]any{"session_id": sid})
	view := viewOf(t, c, sid)
	window := windowOf(t, view, 0)["window_id"].(string)
	block := blockIDsOf(t, view, 0)[0]
	before := len(f.g.sessionsNow())

	obs := f.dialControl()
	obs.hello(apiRevision)
	callChecked(t, obs, "session.attach_all", map[string]any{"event_scope": "session"})
	callChecked(t, c, "session.destroy", map[string]any{"session_id": sid, "undoable": true})
	sessionEventsUntil(t, obs, func(s map[string][]string) bool { return slices.Contains(s[""], "session_destroyed") })
	if _, ok := sessionIDs(t, c)["gone"]; ok {
		t.Fatal("the destroyed session is still listed")
	}
	if got := len(f.g.sessionsNow()); got != before {
		t.Errorf("sessions = %d, want the held session's programs running (%d)", got, before)
	}

	out := callChecked(t, c, "client.undo_close", nil)
	if out["session_id"] != sid || out["window_id"] != window || out["block_id"] != block {
		t.Fatalf("undo brought %v, want %s/%s/%s", out, sid, window, block)
	}
	if _, ok := sessionIDs(t, c)["gone"]; !ok {
		t.Fatal("the session did not come back")
	}
	// No client is attached to it, the caller included: attach to read
	// its blocks, which have no owner.
	if e := failure(t, c.request("blocks", "session.list_blocks", map[string]any{"session_id": sid})); e["code"] != "conflict" {
		t.Errorf("the restored session answers an unattached client: %v", e)
	}
	callChecked(t, c, "session.attach", map[string]any{"session_id": sid})
	if owner := ownerOfBlock(t, c, sid, block); owner != "" {
		t.Errorf("owner %q of a restored session, want none", owner)
	}
}

// TestUndoCloseExpiry: after the hold's minute the block is freed with its
// block_closed, and undo_close finds nothing.
func TestUndoCloseExpiry(t *testing.T) {
	old := rex.HoldTTL
	rex.HoldTTL = 150 * time.Millisecond
	t.Cleanup(func() { rex.HoldTTL = old })
	f := startFixture(t)
	f.setLayout(emptyStore())
	c := f.dialControl()
	c.hello(apiRevision)
	sid, _, block := undoSession(t, c)
	before := len(f.g.sessionsNow())

	callChecked(t, c, "block.close", map[string]any{"session_id": sid, "block_id": block, "undoable": true})
	seen := sessionEventsUntil(t, c, func(s map[string][]string) bool {
		return slices.Contains(s[sid], "block_closed")
	})
	if !slices.Contains(seen[sid], "block_closed") {
		t.Fatalf("no block_closed when the hold ended: %v", seen)
	}
	waitFor(t, "the freed block's session to end", func() bool { return len(f.g.sessionsNow()) == before-1 })
	if e := failure(t, c.request("undo", "client.undo_close", nil)); e["code"] != "not_found" {
		t.Errorf("undo after the minute: %v, want not_found", e)
	}
}

// TestUndoCloseDetachReleases: leaving the session frees its held blocks
// at once, and undo_close finds nothing.
func TestUndoCloseDetachReleases(t *testing.T) {
	f := startFixture(t)
	f.setLayout(emptyStore())
	c := f.dialControl()
	c.hello(apiRevision)
	sid, _, block := undoSession(t, c)
	before := len(f.g.sessionsNow())

	callChecked(t, c, "block.close", map[string]any{"session_id": sid, "block_id": block, "undoable": true})
	callChecked(t, c, "session.detach", map[string]any{"session_id": sid})
	waitFor(t, "the held block to be freed", func() bool { return len(f.g.sessionsNow()) == before-1 })
	if e := failure(t, c.request("undo", "client.undo_close", nil)); e["code"] != "not_found" {
		t.Errorf("undo after leaving the session: %v, want not_found", e)
	}
}

// TestUndoCloseHelp: the help document lists client.undo_close and the
// undoable member of the closes, and /llms.txt describes them.
func TestUndoCloseHelp(t *testing.T) {
	for name, doc := range map[string]map[string]json.RawMessage{
		"session.help": helpDocument(20, true),
		"help.all":     helpAllDocument(20),
	} {
		var methods []struct {
			Name  string `json:"name"`
			Input struct {
				Properties map[string]any `json:"properties"`
			} `json:"input_schema"`
		}
		if err := json.Unmarshal(doc["methods"], &methods); err != nil {
			t.Fatal(err)
		}
		found := map[string]bool{}
		for _, m := range methods {
			found[m.Name] = true
			if undoableMethods[m.Name] {
				if _, ok := m.Input.Properties["undoable"]; !ok {
					t.Errorf("%s: %s has no undoable", name, m.Name)
				}
			}
		}
		if !found["client.undo_close"] {
			t.Errorf("%s has no client.undo_close at revision 20", name)
		}
	}
	if !strings.Contains(string(llmsUndoClose), "client.undo_close") {
		t.Error("llms.txt has no client.undo_close section")
	}
	schemaFor(t, "client.undo_close")
}
