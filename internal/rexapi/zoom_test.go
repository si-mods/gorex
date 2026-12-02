package rexapi

import (
	"encoding/json"
	"strings"
	"testing"

	"gorex/internal/layout"
)

// zoomStore is a tab of a split and a float, with the tiled layer zoomed
// on its first pane unless told otherwise.
func zoomStore(zoom, floatFocus, floatZoom bool) layout.Store {
	fl := layout.Float{Pane: pane("f1"), X: 0.1, Y: 0.1, W: 0.5, H: 0.5, Zoom: floatZoom}
	tab := layout.Tab{
		ID: "t", Root: split(pane("s1"), pane("s2"), false, 0.5), Focus: 0, Zoom: zoom,
		Floats: []layout.Float{fl},
	}
	if floatFocus {
		tab.FocusFloat = 1
	}
	return layout.Store{Version: layout.Version, Windows: []string{"w"}, Show: "w", Sessions: []layout.Workspace{{
		ID: "w", Name: "work", Layout: layout.Layout{Tabs: []layout.Tab{tab}},
	}}}
}

// TestViewTwoZooms maps Rex's two zoom members: the tiled zoom stays
// while a floating layer has focus, and zoomed_block_id names only the
// focused block when it is zoomed.
func TestViewTwoZooms(t *testing.T) {
	for _, tc := range []struct {
		name                string
		zoom, floatFocus    bool
		floatZoom           bool
		wantTiled, wantZoom string
		wantFocused         string
	}{
		{"tiled zoom with the tiled focus", true, false, false, blockID("s1"), blockID("s1"), blockID("s1")},
		{"tiled zoom behind an unzoomed float", true, true, false, blockID("s1"), "", blockID("f1")},
		{"tiled and floating zooms", true, true, true, blockID("s1"), blockID("f1"), blockID("f1")},
		{"one zoom, the float's", false, true, true, "", blockID("f1"), blockID("f1")},
	} {
		t.Run(tc.name, func(t *testing.T) {
			m, err := newMapper().build(layoutOfStore(t, zoomStore(tc.zoom, tc.floatFocus, tc.floatZoom)), "host:test", nil)
			if err != nil {
				t.Fatal(err)
			}
			w := m.sessions[0].view("host:test").Windows[0]
			if w.FocusedBlockID != tc.wantFocused {
				t.Errorf("focused %q, want %q", w.FocusedBlockID, tc.wantFocused)
			}
			if w.TiledZoomedBlockID != tc.wantTiled {
				t.Errorf("tiled zoomed %q, want %q", w.TiledZoomedBlockID, tc.wantTiled)
			}
			if w.ZoomedBlockID != tc.wantZoom {
				t.Errorf("zoomed %q, want %q", w.ZoomedBlockID, tc.wantZoom)
			}
		})
	}
}

// TestZoomBlockTwoLayers: session.zoom_block changes the layer of its
// target and leaves the other one alone.
func TestZoomBlockTwoLayers(t *testing.T) {
	f := startFixture(t)
	f.setLayout(zoomStore(true, false, false))
	c := f.dialControl()
	c.hello(apiRevision)
	sid := sessionID("w")
	callChecked(t, c, "session.attach", map[string]any{"session_id": sid})

	// A floating layer's zoom takes focus, and the tiled zoom stays.
	res := callChecked(t, c, "session.zoom_block", map[string]any{"session_id": sid, "block_id": blockID("f1")})
	if res["zoomed"] != true || res["block_id"] != blockID("f1") {
		t.Fatalf("zoom float: %v", res)
	}
	w := windowOf(t, viewOf(t, c, sid), 0)
	if w["tiled_zoomed_block_id"] != blockID("s1") || w["zoomed_block_id"] != blockID("f1") {
		t.Errorf("after zooming the float: tiled %v, zoomed %v", w["tiled_zoomed_block_id"], w["zoomed_block_id"])
	}

	// Unzooming the float leaves the tiled zoom behind it.
	callChecked(t, c, "session.zoom_block", map[string]any{"session_id": sid, "block_id": blockID("f1"), "zoom": false})
	w = windowOf(t, viewOf(t, c, sid), 0)
	if w["tiled_zoomed_block_id"] != blockID("s1") || w["zoomed_block_id"] != nil {
		t.Errorf("after unzooming the float: tiled %v, zoomed %v", w["tiled_zoomed_block_id"], w["zoomed_block_id"])
	}

	// Zooming another tiled block moves the tiled zoom there, and the
	// floating focus ends.
	callChecked(t, c, "session.zoom_block", map[string]any{"session_id": sid, "block_id": blockID("s2")})
	w = windowOf(t, viewOf(t, c, sid), 0)
	if w["tiled_zoomed_block_id"] != blockID("s2") || w["zoomed_block_id"] != blockID("s2") {
		t.Errorf("after zooming s2: tiled %v, zoomed %v", w["tiled_zoomed_block_id"], w["zoomed_block_id"])
	}
}

// TestTiledZoomHelp: the help document puts tiled_zoomed_block_id in
// every view window, and /llms.txt describes revision 21.
func TestTiledZoomHelp(t *testing.T) {
	doc := helpDocument(21, false)
	var methods []struct {
		Name   string          `json:"name"`
		Output json.RawMessage `json:"output_schema"`
	}
	if err := json.Unmarshal(doc["methods"], &methods); err != nil {
		t.Fatal(err)
	}
	found := false
	for _, m := range methods {
		switch m.Name {
		case "session.view", "session.attach", "session.bootstrap":
			var v any
			if err := json.Unmarshal(m.Output, &v); err != nil {
				t.Fatal(err)
			}
			if countKey(v, "tiled_zoomed_block_id") == 0 {
				t.Errorf("%s has no tiled_zoomed_block_id", m.Name)
			}
			found = true
		}
	}
	if !found {
		t.Fatal("the help document has no view methods")
	}
	if !strings.Contains(string(llmsTiledZoom), "tiled_zoomed_block_id") {
		t.Error("llms.txt has no revision 21 section")
	}
}

// countKey counts a key in a JSON value.
func countKey(v any, key string) int {
	switch x := v.(type) {
	case map[string]any:
		n := 0
		if _, ok := x[key]; ok {
			n++
		}
		for _, e := range x {
			n += countKey(e, key)
		}
		return n
	case []any:
		n := 0
		for _, e := range x {
			n += countKey(e, key)
		}
		return n
	}
	return 0
}
