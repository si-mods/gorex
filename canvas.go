package main

import (
	"cmp"
	"math"
	"slices"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"gorex/internal/layout"
	"gorex/internal/rex"
	"gorex/locales"
)

// The infinite canvas, an experiment of the Canvas setting: a tab has no
// tiled panes, and every pane is a float on an unbounded plane, which the
// wheel and a drag on the empty plane pan, and Ctrl or Cmd and the wheel
// zoom.
//
// A float's X, Y, W, H are fractions of the canvas's W, H, the tab's room
// as it became a canvas and fixed from then on: the window's size changes
// no pane's, so no terminal resizes with it, and an older client, which
// reads the fractions as of its room, still shows every pane. The plane
// shows through a transform, which changes no pane's laid-out size: a
// terminal keeps its columns and rows at every zoom.

// The least and the most a canvas zooms.
const (
	canvasMinScale = 0.25
	canvasMaxScale = 2
)

// canvasDefault is the room of a saved canvas that has none.
var canvasDefault = ui.Rect{W: 1280, H: 800}

// The keys of a canvas's background, of its layer of panes, and of what
// takes the pointer and the keys while Space pans it.
type (
	canvasBackKey  int
	canvasLayerKey int
	canvasPanKey   int
)

// free reports whether f is a float of a canvas, its box not kept inside
// the room.
func (f *Float) free() bool {
	return f != nil && f.Pane != nil && f.Pane.Tab != nil && f.Pane.Tab.canvas != nil
}

// shownFloats returns the panes of the tab's floats not hidden, the lowest
// first.
func (t *Tab) shownFloats() []*Pane {
	var out []*Pane
	for _, f := range t.Floats {
		if !f.Hidden && f.Pane != nil {
			out = append(out, f.Pane)
		}
	}
	return out
}

// loadCanvas returns a saved tab's canvas, with a size and a scale that
// make sense, nil for a tab of tiled panes.
func loadCanvas(s *layout.Canvas) *layout.Canvas {
	if s == nil {
		return nil
	}
	cv := *s
	if float32IsBad(cv.W) || float32IsBad(cv.H) || cv.W <= 0 || cv.H <= 0 {
		cv.W, cv.H = canvasDefault.W, canvasDefault.H
	}
	if float32IsBad(cv.X) || float32IsBad(cv.Y) {
		cv.X, cv.Y = 0, 0
	}
	if float32IsBad(cv.Scale) || cv.Scale <= 0 {
		cv.Scale = 1
	}
	cv.Scale = min(max(cv.Scale, canvasMinScale), canvasMaxScale)
	return &cv
}

// syncCanvas makes t a canvas, or tiled again, as the setting says, room
// being the tab's room. Tiled panes added to a canvas, as a new tab's or
// one moved there, become floats where they show.
func (a *App) syncCanvas(t *Tab, room ui.Rect) {
	switch {
	case prefs.Canvas && (t.canvas == nil || t.Root != nil):
		a.toCanvas(t, room)
	case !prefs.Canvas && t.canvas != nil:
		a.leaveCanvas(t)
	}
}

// syncCanvases syncs every tab of the window with the setting.
func (a *App) syncCanvases() {
	for _, t := range a.tabs {
		a.syncCanvas(t, a.floatRoom)
	}
}

// setCanvas turns the canvas on or off, keeps it, and shows it in every
// window.
func (a *App) setCanvas(on bool) {
	a.setWindowPref(func(s *settings) { s.Canvas = on })
	for _, o := range a.peers() {
		o.do(o.syncCanvases)
	}
}

// toCanvas makes t a canvas: each tiled pane a float at the box it shows
// at in room, below the floats it had. It waits for a room measured.
func (a *App) toCanvas(t *Tab, room ui.Rect) {
	if room.W <= 0 || room.H <= 0 {
		return
	}
	if t.canvas == nil {
		t.canvas = &layout.Canvas{W: room.W, H: room.H, Scale: 1}
	}
	cv := t.canvas
	var made []*Float
	t.Root.shares(whole, func(p *Pane, s share) {
		top, right, bottom, left := cellInsets(s)
		x, y := s.x*room.W+left, s.y*room.H+top
		w, h := s.w*room.W-left-right, s.h*room.H-top-bottom
		f := &Float{Pane: p,
			X: (cv.X + x/cv.Scale) / cv.W, Y: (cv.Y + y/cv.Scale) / cv.H,
			W: w / cv.Scale / cv.W, H: h / cv.Scale / cv.H,
			Zoom: t.Zoom == p}
		p.Node, p.float = &Node{ID: a.id(), Pane: p}, f
		f.clamp()
		made = append(made, f)
	}, func(*Node, share) {})
	t.Root, t.Zoom = nil, nil
	t.Floats = append(made, t.Floats...)
	a.changed()
}

// leaveCanvas makes t tiled again: every float docks, left to right as
// they lay, and the panes share the room evenly.
func (a *App) leaveCanvas(t *Tab) {
	t.canvas = nil
	focus := t.Focus
	fs := slices.Clone(t.Floats)
	slices.SortStableFunc(fs, func(f, g *Float) int { return cmp.Or(cmp.Compare(f.X, g.X), cmp.Compare(f.Y, g.Y)) })
	for _, f := range fs {
		a.dockPane(f.Pane)
	}
	equalizeTree(t.Root)
	if focus != nil {
		t.setFocus(focus)
		if a.tab() == t {
			a.focusReq = focus
		}
	}
	a.changed()
}

// placeOnCanvas puts pane p on t's canvas, in a box of of's size right of
// it, or below it, the gap apart, and past the boxes there, and pans the
// canvas to show it.
func (a *App) placeOnCanvas(t *Tab, of *Float, p *Pane, below bool) {
	cv := t.canvas
	gx, gy := gap/cv.W, gap/cv.H
	f := &Float{Pane: p, X: of.X + of.W + gx, Y: of.Y, W: of.W, H: of.H}
	if below {
		f.X, f.Y = of.X, of.Y+of.H+gy
	}
	overlaps := func(g *Float) bool {
		return !g.Hidden && f.X < g.X+g.W && g.X < f.X+f.W && f.Y < g.Y+g.H && g.Y < f.Y+f.H
	}
	// shortcut: steps past the boxes in one direction only; a packing
	// search would fill holes, if a crowded canvas needs it.
	for range 64 {
		if !slices.ContainsFunc(t.Floats, overlaps) {
			break
		}
		if below {
			f.Y += f.H + gy
		} else {
			f.X += f.W + gx
		}
	}
	p.Tab, p.Node, p.float = t, &Node{ID: a.id(), Pane: p}, f
	t.Floats = append(t.Floats, f)
	a.revealFloat(t, f)
}

// revealFloat pans t's canvas as little as shows f in the window's room,
// its top left first when it is the larger.
func (a *App) revealFloat(t *Tab, f *Float) {
	cv, room := t.canvas, a.floatRoom
	if cv == nil || room.W <= 0 || room.H <= 0 {
		return
	}
	vw, vh := room.W/cv.Scale, room.H/cv.Scale
	x0, y0 := f.X*cv.W-gap, f.Y*cv.H-gap
	x1, y1 := (f.X+f.W)*cv.W+gap, (f.Y+f.H)*cv.H+gap
	if x1 > cv.X+vw {
		cv.X = x1 - vw
	}
	if y1 > cv.Y+vh {
		cv.Y = y1 - vh
	}
	cv.X, cv.Y = min(cv.X, x0), min(cv.Y, y0)
}

// resetCanvasView shows the active tab's canvas from its start, at its
// size.
func (a *App) resetCanvasView() {
	if t := a.tab(); t != nil && t.canvas != nil {
		t.canvas.X, t.canvas.Y, t.canvas.Scale = 0, 0, 1
		a.changed()
	}
}

// canvasRoom makes room, t's, a canvas's: what shows past it is cut off,
// and a scroll or a pinch over it that nothing in it takes pans or zooms
// it.
func (a *App) canvasRoom(t *Tab, room ui.Element) {
	room.Style(ui.Style{Overflow: style.Clip}).
		OnScroll(func(ev ui.ScrollEvent) bool { return a.canvasScrollEvent(t, ev) }).
		OnPinch(func(pn ui.Pinch) { a.canvasPinch(t, pn) })
}

// canvasContent lays out the panes of t, a canvas, in its room, of bounds:
// over a background a drag on pans, a layer of the floats, moved and
// scaled as the canvas shows, and a zoomed float over it, filling the
// room. The window's background shows through the plane.
func (a *App) canvasContent(k *colors, t *Tab, bounds ui.Rect) {
	cv := t.canvas
	panSig := ui.NewSignal(0)
	back := ui.Box().Key(canvasBackKey(t.ID)).Style(ui.Style{Position: style.Absolute, Left: style.Px(0), Top: style.Px(0), Width: style.Percent(100), Height: style.Percent(100)})
	// A press of any button on the plane says where its menu puts a new
	// box, in back's own axes, which the layer's are placed in. Its
	// handler, not the room's, gets the input over the plane, so it takes
	// a scroll or a pinch there too.
	var dragging bool
	var last ui.Point
	back.OnPointer(func(ev ui.PointerEvent) {
		switch ev.Kind {
		case ui.PointerPress:
			a.canvasAt = [2]float32{ev.X, ev.Y}
			if ev.Button == 0 {
				dragging = true
				last = ev.Window
				a.pointerDrag = true
			}
		case ui.PointerMove:
			if dragging {
				dx, dy := ev.Window.X-last.X, ev.Window.Y-last.Y
				last = ev.Window
				if dx != 0 || dy != 0 {
					cv.X -= dx / cv.Scale
					cv.Y -= dy / cv.Scale
					panSig.Set(panSig.Peek() + 1)
				}
			}
		case ui.PointerRelease, ui.PointerCancel:
			if dragging {
				dragging = false
				a.pointerDrag = false
				a.invDeferred = false
				a.changed()
				a.invalidate()
			}
		}
	}).OnScroll(func(ev ui.ScrollEvent) bool {
		return a.canvasScrollEvent(t, ev)
	}).OnPinch(func(pn ui.Pinch) {
		a.canvasPinch(t, pn)
	}).OnHover(func(in bool) {
		if in {
			a.canvasHover = t
		} else if a.canvasHover == t {
			a.canvasHover = nil
		}
	}).ContextMenu(func(m *ui.Menu) { a.canvasMenu(m, t) })
	layer := ui.Box().Key(canvasLayerKey(t.ID)).Style(func() ui.Style {
		_ = panSig.Get()
		return ui.Style{
			Position: style.Absolute,
			Left:     style.Px(0),
			Top:      style.Px(0),
			Width:    style.Px(cv.W),
			Height:   style.Px(cv.H),
			Pose: style.Pose{
				X:       -cv.X * cv.Scale,
				Y:       -cv.Y * cv.Scale,
				Scale:   cv.Scale,
				OriginX: style.Frac(0),
				OriginY: style.Frac(0),
			},
		}
	}).PassThrough()
	var zoomed *Float
	layer.Children(func() {
		for _, f := range slices.Clone(t.Floats) {
			switch {
			case f.Hidden:
			case f.Zoom:
				zoomed = f
			default:
				// Its box in the layer's DIPs, which the drags of its
				// header and edges come in.
				a.floatCell(k, t, f, ui.Rect{W: cv.W, H: cv.H})
			}
		}
	})
	if zoomed != nil {
		a.floatCell(k, t, zoomed, bounds)
	}
	// A minimized box is out of sight as on a tiled tab: its chip over
	// the canvas's bottom right shows it again.
	var minimized []*Float
	for _, f := range slices.Clone(t.Floats) {
		if f.Hidden {
			minimized = append(minimized, f)
		}
	}
	if len(minimized) > 0 {
		a.minimizedRail(k, minimized)
	}
	if a.canvasPan == t && a.tab() == t {
		a.canvasPanner(t, panSig)
	}
}

// canvasSpace takes Space for the window, from whatever has the keys,
// when it is pressed over the active canvas's empty plane, and while it is
// held, so that its repeats go nowhere; over a box, or with a field of the
// window's open, it is theirs. Space held pans the canvas (canvasPanner).
func (a *App) canvasSpace() {
	t := a.tab()
	if a.canvasPan != nil && (a.canvasPan != t || !a.focusedWin || t.canvas == nil) {
		// Let go of in another window, or away from the canvas.
		a.endCanvasPan()
	}
	if t == nil || t.canvas == nil || a.canvasPan != t && a.canvasHover != t ||
		a.paletteOpen || a.wsConfirm || a.teleportAsk.open || a.pickerOpen || a.spaces.open || a.hostOpen || a.inboxOpen || a.paneRenaming != nil || a.renaming != nil || a.findPane != nil {
		return
	}
	ui.Shortcut(0, ui.KeySpace, func() {
		if a.canvasPan != t {
			a.canvasPan = t
			a.changed()
			a.invalidate()
		}
	})
}

// canvasPanner lays out, over t's canvas, what Space held makes of it: a
// hand a drag anywhere pans the canvas with, which has the keys until Space
// is let go of.
func (a *App) canvasPanner(t *Tab, panSig *ui.Signal[int]) {
	cv := t.canvas
	pan := ui.Box().Key(canvasPanKey(t.ID)).Style(ui.Style{
		Position: style.Absolute,
		Left:     style.Px(0),
		Top:      style.Px(0),
		Width:    style.Percent(100),
		Height:   style.Percent(100),
		Cursor:   style.CursorGrab,
		Pressed:  &ui.Style{Cursor: style.CursorGrabbing},
	}).Focusable().AutoFocus()
	var dragging bool
	var last ui.Point
	pan.OnPointer(func(ev ui.PointerEvent) {
		switch ev.Kind {
		case ui.PointerPress:
			if ev.Button == 0 {
				dragging = true
				last = ev.Window
				a.pointerDrag = true
			}
		case ui.PointerMove:
			if dragging {
				dx, dy := ev.Window.X-last.X, ev.Window.Y-last.Y
				last = ev.Window
				if dx != 0 || dy != 0 {
					cv.X -= dx / cv.Scale
					cv.Y -= dy / cv.Scale
					panSig.Set(panSig.Peek() + 1)
				}
			}
		case ui.PointerRelease, ui.PointerCancel:
			if dragging {
				dragging = false
				a.pointerDrag = false
				a.invDeferred = false
				a.changed()
				a.invalidate()
			}
		}
	}).OnKey(func(ev ui.KeyEvent) bool {
		if ev.Key == ui.KeyEscape {
			a.endCanvasPan()
			a.invalidate()
			return true
		}
		return true
	}).OnKeyUp(func(ev ui.KeyEvent) bool {
		if ev.Key == ui.KeySpace {
			a.endCanvasPan()
			a.invalidate()
			return true
		}
		return true
	})
}

// endCanvasPan ends the pan of Space, and gives the keys back to the
// focused pane.
func (a *App) endCanvasPan() {
	t := a.canvasPan
	a.canvasPan = nil
	if t != nil && t.Focus != nil && a.tab() == t {
		a.focusReq = t.Focus
	}
	a.changed()
}

// canvasMenu is the menu of t's empty plane: a new terminal, browser or
// note there, its box's top left where it was clicked.
func (a *App) canvasMenu(m *ui.Menu, t *Tab) {
	x, y := a.canvasAt[0], a.canvasAt[1]
	h := t.host()
	m.Item(locales.CanvasNewTerminal()).Disabled(h != nil && h.current() == nil).OnClick(func() {
		a.canvasNew(t, "terminal", x, y)
		a.invalidate()
	})
	// A tab's panes are on one host, which a browser's or a note's is not.
	if t.host() != nil {
		return
	}
	// Each enabled pack's pane kind is an item of its own, named by the
	// pack, whose names are not localized.
	for _, pk := range allPaneKinds() {
		if pk.program.Name == "" {
			continue
		}
		kind := pk.kind
		m.Item("New " + pk.program.Name).OnClick(func() {
			a.canvasNew(t, kind, x, y)
			a.invalidate()
		})
	}
}

// canvasNew puts a new pane of kind, "terminal", "browser" or a pack's,
// on t's canvas at x, y of the room: a terminal on the tab's host, in the
// current directory, as a new float's.
func (a *App) canvasNew(t *Tab, kind string, x, y float32) {
	switch h := t.host(); {
	case kind == "terminal" && h == nil:
		a.askPane(t.Focus, rex.LayoutCommand{Op: "pane.split", Float: true, Dir: a.currentDir()}, func(p *Pane) {
			if p.float != nil && p.Tab == t {
				t.removeFloat(p.float)
				a.dropOnCanvas(t, p, x, y)
			}
		})
	case kind == "terminal" && !a.offline(h):
		cols, rows := t.Focus.paneSize()
		if cols <= 0 || rows <= 0 {
			cols, rows = 80, 24
		}
		a.newPaneRun(h, a.currentDir(), cols, rows, nil, func(p *Pane) bool {
			if !slices.Contains(a.tabs, t) || t.canvas == nil {
				return false
			}
			a.dropOnCanvas(t, p, x, y)
			return true
		})
	case h != nil:
	default:
		if p := a.newExtPane(kind); p != nil {
			a.dropOnCanvas(t, p, x, y)
		}
	}
}

// dropOnCanvas puts pane p on t's canvas, focused, its box's top left at
// x, y of the room, of the focused box's size, or else a new float's.
func (a *App) dropOnCanvas(t *Tab, p *Pane, x, y float32) {
	cv := t.canvas
	if cv == nil || p == nil {
		return
	}
	_, _, w, h := floatBox(0)
	if t.Focus != nil && t.Focus.float != nil {
		w, h = t.Focus.float.W, t.Focus.float.H
	}
	// A float of a canvas's tab is free: its box stays where it is put.
	p.Tab = t
	a.floatOver(t, p, savedFloat{X: (cv.X + x/cv.Scale) / cv.W, Y: (cv.Y + y/cv.Scale) / cv.H, W: w, H: h})
	t.setFocus(p)
	if a.tab() == t {
		a.focusReq = p
	}
	a.changed()
}

// canvasHitFloat reports whether (x, y) in room coordinates falls over a visible float.
func canvasHitFloat(t *Tab, x, y float32) bool {
	cv := t.canvas
	px, py := cv.X+x/cv.Scale, cv.Y+y/cv.Scale
	for _, f := range t.Floats {
		if f.Hidden {
			continue
		}
		if f.Zoom || px >= f.X*cv.W && px < (f.X+f.W)*cv.W && py >= f.Y*cv.H && py < (f.Y+f.H)*cv.H {
			return true
		}
	}
	return false
}

// canvasScrollEvent pans t's canvas by a scroll over its empty plane, or zooms
// it around the pointer with Ctrl or Cmd held, and reports whether it did:
// a scroll over a pane is the pane's.
func (a *App) canvasScrollEvent(t *Tab, ev ui.ScrollEvent) bool {
	cv := t.canvas
	if cv == nil || canvasHitFloat(t, ev.X, ev.Y) {
		return false
	}
	px, py := cv.X+ev.X/cv.Scale, cv.Y+ev.Y/cv.Scale
	if ev.Mods&(ui.Ctrl|ui.Super) != 0 {
		by := float32(math.Exp(-float64(ev.DY) / 300))
		s := min(max(cv.Scale*by, canvasMinScale), canvasMaxScale)
		// The point under the pointer stays there.
		cv.X, cv.Y, cv.Scale = px-ev.X/s, py-ev.Y/s, s
	} else {
		dx, dy := ev.DX, ev.DY
		if ev.Mods&ui.Shift != 0 && dx == 0 {
			dx, dy = dy, 0
		}
		cv.X += dx / cv.Scale
		cv.Y += dy / cv.Scale
	}
	a.changed()
	a.invalidate()
	return true
}

// canvasPinch zooms t's canvas around the pinch center over its empty plane.
func (a *App) canvasPinch(t *Tab, pn ui.Pinch) {
	cv := t.canvas
	if cv == nil || canvasHitFloat(t, pn.X, pn.Y) {
		return
	}
	px, py := cv.X+pn.X/cv.Scale, cv.Y+pn.Y/cv.Scale
	s := min(max(cv.Scale*pn.Scale, canvasMinScale), canvasMaxScale)
	cv.X, cv.Y, cv.Scale = px-pn.X/s, py-pn.Y/s, s
	a.changed()
	a.invalidate()
}
