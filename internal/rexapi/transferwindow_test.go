package rexapi

import (
	"context"
	"encoding/json"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/coder/websocket"

	"gorex/internal/layout"
	"gorex/internal/rex"
)

// TestTransferWindow moves windows between sessions with Rex's
// session.transfer_window: before a window, keeping the window's ID,
// label, blocks, zoom and floating layer, the other session's active
// window staying unless focus asks otherwise; then a session's last
// window, which destroys the session. The errors come first, and change
// nothing.
func TestTransferWindow(t *testing.T) {
	f := startFixture(t)
	f.setLayout(spacesLayout())
	c := f.dialControl()
	c.hello(apiRevision)
	ids := sessionIDs(t, c)
	work, play := ids["work"], ids["play"]
	callChecked(t, c, "session.attach", map[string]any{"session_id": work})
	callChecked(t, c, "session.attach", map[string]any{"session_id": play})
	view := viewOf(t, c, work)
	editor := windowByLabel(t, view, "editor")["window_id"].(string)
	logs := windowByLabel(t, view, "logs")["window_id"].(string)
	last := windowByLabel(t, view, "last")["window_id"].(string)
	pv := viewOf(t, c, play)
	p1 := windowByLabel(t, pv, "p1")["window_id"].(string)
	p2 := windowByLabel(t, pv, "p2")["window_id"].(string)
	before := windowByLabel(t, view, "editor")

	for _, tc := range []struct {
		payload map[string]any
		code    string
	}{
		{map[string]any{"session_id": work, "window_id": editor}, "bad_request"},
		{map[string]any{"session_id": work, "to_session_id": play}, "bad_request"},
		{map[string]any{"session_id": work, "window_id": editor, "to_session_id": work}, "bad_request"},
		{map[string]any{"session_id": work, "window_id": editor, "to_session_id": "session:nope"}, "session_not_found"},
		{map[string]any{"session_id": "session:nope", "window_id": editor, "to_session_id": play}, "session_not_found"},
		{map[string]any{"session_id": work, "window_id": "window:nope", "to_session_id": play}, "not_found"},
		{map[string]any{"session_id": work, "window_id": p1, "to_session_id": play}, "not_found"},
		{map[string]any{"session_id": work, "window_id": editor, "to_session_id": play, "before_window_id": logs}, "not_found"},
		{map[string]any{"session_id": work, "window_id": editor, "to_session_id": play, "index": 1}, "bad_request"},
		{map[string]any{"session_id": work, "window_id": editor, "to_session_id": play, "focus": "yes"}, "bad_request"},
	} {
		e := failure(t, c.request("bad", "session.transfer_window", tc.payload))
		if e["code"] != tc.code {
			t.Errorf("%v: %v, want %s", tc.payload, e, tc.code)
		}
	}
	if got := windowIDsOf(t, viewOf(t, c, work)); !slices.Equal(got, []string{editor, logs, last}) {
		t.Fatalf("a refused move changed the windows: %v", got)
	}

	// Before a window of the other session, without focus.
	res := callChecked(t, c, "session.transfer_window", map[string]any{
		"session_id": work, "window_id": editor, "to_session_id": play, "before_window_id": p2,
	})
	seen := sessionEventsUntil(t, c, func(s map[string][]string) bool {
		return slices.Contains(s[work], "session_view_changed") && slices.Contains(s[play], "session_view_changed")
	})
	for sid, want := range map[string][]string{work: {"window_closed", "block_closed"}, play: {"window_created", "block_created"}} {
		for _, typ := range want {
			if !slices.Contains(seen[sid], typ) {
				t.Errorf("%s sent %v, no %s", sid, seen[sid], typ)
			}
		}
	}
	view, pv = viewOf(t, c, work), viewOf(t, c, play)
	if got := windowIDsOf(t, view); !slices.Equal(got, []string{logs, last}) || view["active_window_id"] != logs {
		t.Errorf("work has %v, active %v; want logs then last, logs active", got, view["active_window_id"])
	}
	if got := windowIDsOf(t, pv); !slices.Equal(got, []string{p1, editor, p2}) || pv["active_window_id"] != p2 {
		t.Errorf("play has %v, active %v; want p1 editor p2, p2 active", got, pv["active_window_id"])
	}
	if res["revision"] != view["revision"] || res["to_revision"] != pv["revision"] || res["session_destroyed"] != nil {
		t.Errorf("result %v; work at %v, play at %v", res, view["revision"], pv["revision"])
	}
	after := windowByLabel(t, pv, "editor")
	for _, k := range []string{"window_id", "label", "focused_block_id", "zoomed_block_id"} {
		if after[k] != before[k] {
			t.Errorf("the window's %s was %v, is %v", k, before[k], after[k])
		}
	}
	if got, want := blocksOfWindow(after), blocksOfWindow(before); !slices.Equal(got, want) || len(got) != 3 {
		t.Errorf("the window's blocks were %v, are %v", want, got)
	}
	if layer := layerOfBlock(t, map[string]any{"windows": []any{after}}, blockID("f1")); layer["state"] != "minimized" {
		t.Errorf("the floating layer: %v", layer)
	}

	// With focus, the window becomes the destination's active one.
	callChecked(t, c, "session.transfer_window", map[string]any{
		"session_id": work, "window_id": logs, "to_session_id": play, "focus": true,
	})
	pv = viewOf(t, c, play)
	if got := windowIDsOf(t, pv); !slices.Equal(got, []string{p1, editor, p2, logs}) || pv["active_window_id"] != logs {
		t.Errorf("play has %v, active %v; want the moved window last and active", got, pv["active_window_id"])
	}

	// The session's last window: GoRex destroys the emptied session, and
	// reports its last revision plus the change that removed it.
	view = viewOf(t, c, work)
	lastRev := view["revision"].(float64)
	res = callChecked(t, c, "session.transfer_window", map[string]any{
		"session_id": work, "window_id": last, "to_session_id": play,
	})
	if res["revision"] != lastRev+1 {
		t.Errorf("revision %v, want %v", res["revision"], lastRev+1)
	}
	if _, ok := sessionIDs(t, c)["work"]; ok {
		t.Error("the emptied session stays")
	}
	pv = viewOf(t, c, play)
	if res["to_revision"] != pv["revision"] {
		t.Errorf("to_revision %v, play at %v", res["to_revision"], pv["revision"])
	}
	if got := windowIDsOf(t, pv); !slices.Equal(got, []string{p1, editor, p2, logs, last}) {
		t.Errorf("play has %v", got)
	}
}

// TestTransferWindowOwner: the calling client becomes the owner of the
// blocks it brings when attached to the destination, even when another
// client owned them in the session they left.
func TestTransferWindowOwner(t *testing.T) {
	f := startFixture(t)
	f.setLayout(emptyStore())
	c := f.dialControl()
	c.hello(apiRevision)
	c1 := welcomeID(t, c.welcome)
	a := callChecked(t, c, "session.create", map[string]any{"label": "a", "initial_windows": []any{
		map[string]any{"window_label": "one", "layout": blockLayout()},
		map[string]any{"window_label": "two", "layout": blockLayout()},
	}})
	b := callChecked(t, c, "session.create", map[string]any{"label": "b", "initial_windows": []any{
		map[string]any{"window_label": "three", "layout": blockLayout()},
	}})
	sa, sb := a["session_id"].(string), b["session_id"].(string)
	one := a["initial_windows"].([]any)[0].(map[string]any)
	block := one["block_ids"].([]any)[0].(string)
	callChecked(t, c, "session.attach", map[string]any{"session_id": sa})
	callChecked(t, c, "session.attach", map[string]any{"session_id": sb})

	other := f.dialControl()
	other.hello(apiRevision)
	c2 := welcomeID(t, other.welcome)
	callChecked(t, other, "session.attach", map[string]any{"session_id": sa})
	callChecked(t, other, "session.own_block", map[string]any{"session_id": sa, "block_ids": []string{block}})
	if owner := ownerOfBlock(t, c, sa, block); owner != c2 {
		t.Fatalf("owner %q, want the other client %q", owner, c2)
	}

	callChecked(t, c, "session.transfer_window", map[string]any{
		"session_id": sa, "window_id": one["window_id"], "to_session_id": sb,
	})
	if owner := ownerOfBlock(t, c, sb, block); owner != c1 {
		t.Errorf("owner %q in the destination, want the caller %q", owner, c1)
	}
}

// TestTransferWindowNoOwner: a caller not attached to the destination
// leaves the blocks it brought with no owner, as Rex says, until a client
// claims them.
func TestTransferWindowNoOwner(t *testing.T) {
	f := startFixture(t)
	f.setLayout(emptyStore())
	c := f.dialControl()
	c.hello(apiRevision)
	a := callChecked(t, c, "session.create", map[string]any{"label": "a", "initial_windows": []any{
		map[string]any{"window_label": "one", "layout": blockLayout()},
		map[string]any{"window_label": "two", "layout": blockLayout()},
	}})
	b := callChecked(t, c, "session.create", map[string]any{"label": "b", "initial_windows": []any{
		map[string]any{"window_label": "three", "layout": blockLayout()},
	}})
	sa, sb := a["session_id"].(string), b["session_id"].(string)
	one := a["initial_windows"].([]any)[0].(map[string]any)
	block := one["block_ids"].([]any)[0].(string)
	callChecked(t, c, "session.attach", map[string]any{"session_id": sa})

	other := f.dialControl()
	other.hello(apiRevision)
	callChecked(t, other, "session.attach", map[string]any{"session_id": sb})

	callChecked(t, c, "session.transfer_window", map[string]any{
		"session_id": sa, "window_id": one["window_id"], "to_session_id": sb,
	})
	if owner := ownerOfBlock(t, other, sb, block); owner != "" {
		t.Errorf("owner %q, want none until a client claims it", owner)
	}
}

// TestTransferWindowStreamsEnd: a data stream opened on a block through
// the session it leaves ends, as Rex's transfer says, and the block goes
// on in the destination.
func TestTransferWindowStreamsEnd(t *testing.T) {
	f := startFixture(t)
	first, err := f.desk.Create(rex.CreateOptions{Cols: 80, Rows: 24})
	if err != nil {
		t.Fatal(err)
	}
	second, err := f.desk.Create(rex.CreateOptions{Cols: 80, Rows: 24})
	if err != nil {
		t.Fatal(err)
	}
	f.setLayout(layout.Store{Version: layout.Version, Sessions: []layout.Workspace{
		{ID: "a", Name: "a", Layout: layout.Layout{Tabs: []layout.Tab{{ID: "t-a", Name: "term", Root: &layout.Node{SID: first.ID}}}}},
		{ID: "b", Name: "b", Layout: layout.Layout{Tabs: []layout.Tab{{ID: "t-b", Name: "keep", Root: &layout.Node{SID: second.ID}}}}},
	}})
	session, dest := sessionID("a"), sessionID("b")
	block := blockID(first.ID)
	c := f.dialControl()
	c.hello(apiRevision)
	callChecked(t, c, "session.attach", map[string]any{"session_id": session})
	callChecked(t, c, "session.attach", map[string]any{"session_id": dest})
	view := viewOf(t, c, session)
	window := view["windows"].([]any)[0].(map[string]any)["window_id"].(string)

	ws, _, _ := openData(t, f, session, block)
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	callChecked(t, c, "session.transfer_window", map[string]any{
		"session_id": session, "window_id": window, "to_session_id": dest, "focus": true,
	})
	for {
		if _, _, err := ws.Read(ctx); err != nil {
			if got := websocket.CloseStatus(err); got != 4000 {
				t.Fatalf("stream ended with %v, want 4000 as a closed block's", err)
			}
			break
		}
	}

	view = viewOf(t, c, dest)
	if got := blocksOfWindow(windowByLabel(t, view, "term")); !slices.Contains(got, block) {
		t.Errorf("the block is not in the destination: %v", got)
	}
}

// TestTransferWindowHelp: the help document and /llms.txt describe the
// method, and its result schema compiles.
func TestTransferWindowHelp(t *testing.T) {
	for name, doc := range map[string]map[string]json.RawMessage{
		"session.help": helpDocument(0, true),
		"help.all":     helpAllDocument(0),
	} {
		var methods []map[string]any
		if err := json.Unmarshal(doc["methods"], &methods); err != nil {
			t.Fatal(err)
		}
		found := false
		for _, m := range methods {
			if m["name"] == "session.transfer_window" {
				found = true
			}
		}
		if !found {
			t.Errorf("%s has no session.transfer_window at revision 0", name)
		}
	}
	if !strings.Contains(string(llmsTransferWindow), "session.transfer_window") {
		t.Error("llms.txt has no session.transfer_window section")
	}
	schemaFor(t, "session.transfer_window")
}
