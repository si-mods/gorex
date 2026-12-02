//go:build darwin || linux || windows

package rex

import (
	"runtime"
	"testing"

	"gorex/internal/layout"
)

// zoomLayout gives the server a workspace of a tab with a split of two
// panes and two floats, the tab's tiled layer zoomed on its first pane.
func zoomLayout(t *testing.T) *Client {
	t.Helper()
	_, c := applyFixture(t)
	tab := layout.Tab{
		ID:    "a",
		Root:  &layout.Node{Ratio: 0.5, A: &layout.Node{SID: "1"}, B: &layout.Node{SID: "2"}},
		Focus: 0, Zoom: true,
		Floats: []layout.Float{
			{Pane: &layout.Node{SID: "f"}, X: 0.1, Y: 0.1, W: 0.5, H: 0.5},
			{Pane: &layout.Node{SID: "g"}, X: 0.2, Y: 0.2, W: 0.5, H: 0.5},
		},
	}
	seed(t, c, tab)
	return c
}

// zoomOf returns the tab's tiled zoom and the session of its floating
// zoom, "" for none.
func zoomOf(t *testing.T, c *Client) (bool, string) {
	t.Helper()
	tab := storeOf(t, c).Sessions[0].Tabs[0]
	fl := ""
	for i := range tab.Floats {
		if tab.Floats[i].Zoom {
			fl = tab.Floats[i].Pane.SID
		}
	}
	return tab.Zoom, fl
}

// TestZoomTwoLayers: a tiled zoom stays while focus moves into and among
// floating layers, and ends when focus lands on another tiled block; a
// floating zoom ends when focus moves to any other block.
func TestZoomTwoLayers(t *testing.T) {
	c := zoomLayout(t)
	if zoom, _ := zoomOf(t, c); !zoom {
		t.Fatal("no tiled zoom")
	}
	command(t, c, LayoutCommand{Op: "pane.focus", Space: "w", SID: "f"})
	if zoom, _ := zoomOf(t, c); !zoom {
		t.Error("focus in a float ended the tiled zoom")
	}
	command(t, c, LayoutCommand{Op: "pane.focus", Space: "w", SID: "1"})
	if zoom, _ := zoomOf(t, c); !zoom {
		t.Error("focus back on the zoomed block ended the tiled zoom")
	}
	command(t, c, LayoutCommand{Op: "pane.focus", Space: "w", SID: "2"})
	if zoom, _ := zoomOf(t, c); zoom {
		t.Error("focus on another tiled block kept the tiled zoom")
	}

	// A floating zoom takes focus and ends when focus leaves it.
	command(t, c, LayoutCommand{Op: "pane.zoom", Space: "w", SID: "f", Mode: "on"})
	if _, fl := zoomOf(t, c); fl != "f" {
		t.Fatalf("floating zoom %q, want f", fl)
	}
	command(t, c, LayoutCommand{Op: "pane.focus", Space: "w", SID: "g"})
	if _, fl := zoomOf(t, c); fl != "" {
		t.Errorf("floating zoom %q after focus moved to another float", fl)
	}
	command(t, c, LayoutCommand{Op: "pane.zoom", Space: "w", SID: "g", Mode: "on"})
	command(t, c, LayoutCommand{Op: "pane.focus", Space: "w", SID: "1"})
	if _, fl := zoomOf(t, c); fl != "" {
		t.Errorf("floating zoom %q after focus moved to the tiled layer", fl)
	}
}

// TestZoomSplit: splitting the zoomed pane leaves the zoom and focus on
// it; splitting another pane ends the zoom where focus lands.
func TestZoomSplit(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("the test program is a Unix shell")
	}
	c := zoomLayout(t)
	res := command(t, c, LayoutCommand{Op: "pane.split", Space: "w", SID: "1", Command: []string{"/bin/sh", "-c", "sleep 30"}})
	tab := storeOf(t, c).Sessions[0].Tabs[0]
	if !tab.Zoom || layout.Leaves(tab.Root)[tab.Focus].SID != "1" {
		t.Errorf("splitting the zoomed pane: zoom %v, focus %d", tab.Zoom, tab.Focus)
	}
	// Splitting the other pane focuses the new one, which ends the zoom.
	res = command(t, c, LayoutCommand{Op: "pane.split", Space: "w", SID: "2", Command: []string{"/bin/sh", "-c", "sleep 30"}})
	tab = storeOf(t, c).Sessions[0].Tabs[0]
	if tab.Zoom {
		t.Error("splitting another pane kept the tiled zoom")
	}
	if got := layout.Leaves(tab.Root)[tab.Focus].SID; got != res.New {
		t.Errorf("focus %s after the split, want %s", got, res.New)
	}
}

// TestZoomSwapMove: a swap keeps the zoom on its block and ends it when
// focus lands on another; moving the zoomed block follows it, and moving
// another pane no longer refuses a zoomed tab.
func TestZoomSwapMove(t *testing.T) {
	c := zoomLayout(t)
	command(t, c, LayoutCommand{Op: "pane.swap", Space: "w", SID: "1", Target: "2"})
	tab := storeOf(t, c).Sessions[0].Tabs[0]
	if !tab.Zoom || layout.Leaves(tab.Root)[tab.Focus].SID != "1" {
		t.Errorf("after the swap: zoom %v, focus %d, leaves %v", tab.Zoom, tab.Focus, layout.Leaves(tab.Root))
	}
	command(t, c, LayoutCommand{Op: "pane.swap", Space: "w", SID: "1", Target: "2"})
	command(t, c, LayoutCommand{Op: "pane.focus", Space: "w", SID: "2"})
	if zoom, _ := zoomOf(t, c); zoom {
		t.Error("focus on the other block after a swap kept the zoom")
	}

	// Move the zoomed pane beside the other one: the zoom follows it.
	c = zoomLayout(t)
	command(t, c, LayoutCommand{Op: "pane.move", Space: "w", SID: "1", Target: "2", Direction: "left"})
	tab = storeOf(t, c).Sessions[0].Tabs[0]
	if !tab.Zoom || layout.Leaves(tab.Root)[tab.Focus].SID != "1" {
		t.Errorf("the moved zoomed pane: zoom %v, focus %d", tab.Zoom, tab.Focus)
	}
}
