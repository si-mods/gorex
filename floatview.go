package main

import (
	"cmp"
	"math"
	"time"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"gorex/locales"
)

// floatCell places a float's pane over the tab's tiled ones, at its box of
// the room, which is bounds, with a grip that resizes it.
func (a *App) floatCell(k *colors, t *Tab, f *Float, bounds ui.Rect) {
	c := ui.Current()
	p := f.Pane
	if p == nil {
		return
	}
	cell := ui.Column().Key(cellKey(p.ID)).Style(style.Position(style.Absolute))
	anim := motion()
	if anim == &snappy {
		anim = &springBack
	}
	if f.built+1 != a.passes {
		// Not built in the last pass, as hidden or in another tab: it is
		// at rest.
		f.gliding, f.fling = false, nil
	}
	f.built = a.passes
	// Dragged past the room's edge, the float follows the pointer less and
	// less; let go, it glides from where it showed to its box, at the
	// pointer's velocity, and springs back in.
	s := share{f.X + rubber(f.overX), f.Y + rubber(f.overY), f.W, f.H}
	gliding := false
	if fl := f.fling; fl != nil && !fl.started {
		f.gliding = false
		if anim != nil && !f.Zoom {
			fl.started = true
			// The place goes in fractions of the room: it rests within a
			// tenth of a DIP of a room 1000 DIPs across.
			glide := *anim
			glide.Spring.Precision = 1e-4
			// The throw starts it toward its rest, no faster than it
			// settles there. A velocity of zero would keep the one the
			// value had: the least one stands for none.
			rate := glideRate(anim)
			gx, gy := glide, glide
			gx.Spring.Velocity = cmp.Or(glideVelocity(fl.vx, fl.x, f.X, rate), 1e-9)
			gy.Spring.Velocity = cmp.Or(glideVelocity(fl.vy, fl.y, f.Y, rate), 1e-9)
			ax := ui.NewAnimated(fl.x, gx)
			ay := ui.NewAnimated(fl.y, gy)
			ax.Animate(f.X, gx)
			ay.Animate(f.Y, gy)
			f.gliding = true
			gliding = true
			inside := fl.inside
			cell.Style(style.Dynamic(func() style.Attr {
				sx, sy := ax.Get(), ay.Get()
				if ax.Settled() && ay.Settled() {
					f.gliding, f.fling = false, nil
					sx, sy = f.X, f.Y
				} else {
					if bounds.W > 0 && inside[0] {
						sx = edgeBand(sx, f.W, glideOver/bounds.W)
					}
					if bounds.H > 0 && inside[1] {
						sy = edgeBand(sy, f.H, glideOver/bounds.H)
					}
				}
				f.shown = [2]float32{sx, sy}
				return style.Of(
					style.Left(style.Percent(sx*100)),
					style.Top(style.Percent(sy*100)),
				)
			}))
		} else {
			f.fling = nil
		}
	} else if f.gliding && (anim == nil || f.Zoom || f.dragging || f.fling == nil) {
		f.gliding, f.fling = false, nil
	}
	if !gliding {
		f.shown = [2]float32{s.x, s.y}
	}
	if f.Zoom {
		s = whole
	}
	dragSig := ui.NewSignal(0)
	f.dragSig = dragSig
	if !gliding {
		cell.Style(style.Dynamic(func() style.Attr {
			rev := dragSig.Get()
			cs := s
			if rev > 0 && !f.Zoom {
				cs = share{f.X + rubber(f.overX), f.Y + rubber(f.overY), f.W, f.H}
				f.shown = [2]float32{cs.x, cs.y}
			}
			return style.Of(
				style.Left(style.Percent(cs.x*100)),
				style.Top(style.Percent(cs.y*100)),
				style.Width(style.Percent(cs.w*100)),
				style.Height(style.Percent(cs.h*100)),
				style.Radius(a.cardR(k)),
			)
		}))
	} else {
		cell.Style(
			style.Width(style.Percent(s.w*100)),
			style.Height(style.Percent(s.h*100)),
			style.Radius(a.cardR(k)),
		)
	}
	// Under the glass setting a float is a pane of the system's Liquid
	// Glass, as the tiled panes are; where the system draws none, the
	// tiled panes blurred through its face on a GPU, and opaque elsewhere,
	// as before.
	if face := cardFace(k, t.Focus == p, true); glassOn() {
		tint := glassTint(k, t.Focus == p)
		systemGlass(cell, tint, paneGlass{face: tint, flat: face})
	} else {
		cell.Style(style.Background(face))
	}
	// Under the pointer, or gliding from it, it moves as it does; else, as
	// it is nudged by the keys, zooms, or floats from its place among the
	// tiled panes, it eases there.
	moves := false
	if anim != nil && !f.dragging && !f.gliding {
		tr := ui.Transition{Animation: *anim, Position: true, Size: true}
		cell.Style(ui.Animate(&tr))
		moves = true
	}
	// Shadows as of a sheet lifted off the panes: a tight one where it
	// nearly touches them, a soft one under it, and a wide one of the
	// light around; deeper while it has the focus.
	lift := float32(1)
	if t.Focus == p {
		lift = 1.35
	}
	// Over light cards a soft tinted shadow lifts it; over dark ones, as
	// terminals mostly are, it takes a deep black one to show at all.
	ink := style.RGBA(40, 30, 40, 1)
	alpha := [3]float32{0.10, 0.14, 0.16}
	if face := cardFace(k, false, true); c.Theme().Dark || int(face.R)+int(face.G)+int(face.B) < 3*110 {
		ink = style.RGBA(0, 0, 0, 1)
		alpha = [3]float32{0.55, 0.5, 0.55}
	}
	// A canvas's boxes lie on its plane, over no panes: they lift off none.
	if !f.free() {
		shadows := []style.BoxShadow{
			{X: 0, Y: 1, Blur: 3, Spread: 0, Color: ink.Alpha(min(alpha[0]*lift, 1))},
			{X: 0, Y: 12 * lift, Blur: 32 * lift, Spread: -4, Color: ink.Alpha(min(alpha[1]*lift, 1))},
			{X: 0, Y: 30 * lift, Blur: 80 * lift, Spread: -10, Color: ink.Alpha(min(alpha[2]*lift, 1))},
		}
		cell.Style(style.Shadow(style.BoxShadow{}, shadows...))
	}
	rest := ui.Rect{
		X: bounds.X + s.x*bounds.W,
		Y: bounds.Y + s.y*bounds.H,
		W: s.w * bounds.W,
		H: s.h * bounds.H,
	}
	// It moves from the frame its box changes, as from its place among
	// the tiled panes, until it rests.
	// Gliding, it moves too.
	starts := p.restAt(rest) && moves
	// TODO(mygo 1.0): .Peek is not in 1.0: see docs/ui/migration.md
	trMoving := cell.Transitioning().Peek()
	moving := f.gliding || starts || moves && trMoving
	// While the pointer resizes it or it eases to a new size, the terminal
	// keeps the size it rested at, and the program hears of the new one
	// once: else a shell redraws its prompt at every step, over itself.
	held := f.dragging || f.gliding || starts || trMoving
	cell.Children(func() {
		// Moving, the card goes with the cell, its colors not fading: an
		// element of a Transition of its own would be laid out where the
		// cell goes, its terminal out of the cell on the way.
		if moving {
			prev := suppressFadeColors.Swap(true)
			defer suppressFadeColors.Store(prev)
		}
		a.paneCard(k, t, p, held).Style(style.Grow(1))
		if f.Zoom {
			return
		}
		// Every edge and corner resizes it, on a band astride the edge.
		for _, e := range floatEdges {
			a.floatEdge(k, f, p, e, bounds)
		}
	})
}

// A float's edges, as the sides of its box a drag of each moves.
const (
	edgeLeft = 1 << iota
	edgeRight
	edgeTop
	edgeBottom
)

// floatEdges are the handles of a float's sides, then of its corners,
// which lie over them.
var floatEdges = []int{
	edgeLeft, edgeRight, edgeTop, edgeBottom,
	edgeLeft | edgeTop, edgeRight | edgeTop, edgeLeft | edgeBottom, edgeRight | edgeBottom,
}

// floatEdge is the handle of edges e of float f: dragging it moves those
// sides of its box, the others staying put.
func (a *App) floatEdge(k *colors, f *Float, p *Pane, e int, bounds ui.Rect) {
	const band, corner = 8, 16
	st := style.Position(style.Absolute)
	switch {
	case e&(edgeLeft|edgeRight) != 0 && e&(edgeTop|edgeBottom) != 0:
		st = style.Of(st, style.Width(corner))
		st = style.Of(st, style.Height(corner))
		st = style.Of(st, style.Cursor(style.CursorResizeNWSE))
		if e == edgeRight|edgeTop || e == edgeLeft|edgeBottom {
			st = style.Of(st, style.Cursor(style.CursorResizeNESW))
		}
	case e&(edgeLeft|edgeRight) != 0:
		st = style.Of(st, style.Width(band))
		st = style.Of(st, style.Top(style.Percent(0)))
		st = style.Of(st, style.Height(style.Percent(100)))
		st = style.Of(st, style.Cursor(style.CursorResizeEW))
	default:
		st = style.Of(st, style.Height(band))
		st = style.Of(st, style.Left(style.Percent(0)))
		st = style.Of(st, style.Width(style.Percent(100)))
		st = style.Of(st, style.Cursor(style.CursorResizeNS))
	}
	if e&edgeLeft != 0 {
		st = style.Of(st, style.Left(-band/2))
	}
	if e&edgeRight != 0 {
		st = style.Of(st, style.Right(-band/2))
	}
	if e&edgeTop != 0 {
		st = style.Of(st, style.Top(-band/2))
	}
	if e&edgeBottom != 0 {
		st = style.Of(st, style.Bottom(-band/2))
	}
	h := ui.Box().Key(floatGripKey(p.ID*16 + e)).Style(st)
	var dragging bool
	var last ui.Point
	h.OnPointer(func(ev ui.PointerEvent) {
		switch ev.Kind {
		case ui.PointerPress:
			if ev.Button == 0 {
				dragging = true
				last = ev.Window
				f.dragging = true
				a.pointerDrag = true
			}
		case ui.PointerMove:
			if dragging {
				dx, dy := ev.Window.X-last.X, ev.Window.Y-last.Y
				last = ev.Window
				rb := a.roomEl.LayoutBounds()
				if rb.W <= 0 || rb.H <= 0 {
					rb = bounds
				}
				if (dx != 0 || dy != 0) && rb.W > 0 && rb.H > 0 {
					f.resizeEdges(e, dx/rb.W, dy/rb.H)
					if f.dragSig != nil {
						f.dragSig.Set(f.dragSig.Peek() + 1)
					}
				}
			}
		case ui.PointerRelease, ui.PointerCancel:
			if dragging {
				dragging = false
				f.dragging = false
				a.pointerDrag = false
				a.invDeferred = false
				a.changed()
				a.invalidate()
			}
		}
	})
}

// minimizedRail lists the tab's minimized floats over its bottom right:
// one chip each, which shows that float again. A hidden float is a
// minimized layer to Rex's clients, and GoRex draws no pane for it, so
// this is where the desktop finds it.
func (a *App) minimizedRail(k *colors, floats []*Float) {
	rail := ui.Row().Key("minimized-rail").Style(style.Position(style.Absolute), style.Bottom(10), style.Right(10), style.Gap(6), style.Align(style.Center))
	rail.Children(func() {
		// TODO(mygo 1.0): this loop runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		for _, f := range floats {
			if f.Pane == nil {
				continue
			}
			name, _ := f.Pane.label()
			label := locales.FloatRestore(name)
			// TODO(mygo 1.0): chipButton no longer takes a context: give the key to the element it makes with .Key
			chip := chipButton(k, label, k.radius(radiusM), k.panel).Style(style.Gap(6), style.Padding(4, 8))
			chip.Tooltip(label)
			chip.OnClick(func() {
				a.later(func() { a.showFloat(f) })
			})
			chip.Children(func() {
				glyphIcon("square-terminal", 12, k.iconMuted)
				// TODO(mygo 1.0): .TextColor(k.text) became a field of a ui.Style made once, as the view runs once: if it changes, give Style a function, .Style(func() ui.Style { return ui.Style{…} }), reading signals
				ui.Text(name).Style(style.FontSize(fontFootnote), style.FontWeight(500), style.TextColor(k.text), style.MaxLines(1), style.Ellipsis("…"), style.MaxWidth(180))
			})
		}
	})
}

// floatHandle is the row a float keeps when pane headers are off: a grip
// that moves it, and its minimize, zoom and close buttons.
func (a *App) floatHandle(k *colors, t *Tab, p *Pane, f *Float) {
	h := ui.Row().Style(style.Height(14), style.NoShrink(true), style.Padding(0, 4, 0, 6), style.Align(style.Center), style.Cursor(style.CursorMove))
	a.dragFloatWithPress(f, h, func() {
		a.raiseFloat(f)
		t.setFocus(p)
		a.focusReq = p
		a.invalidate()
	})
	h.Children(func() {
		ui.Spacer()
		iconButton(k, "minus", locales.PaneMinimize(), 18, 12).Tooltip(locales.PaneMinimize()).OnClick(func() {
			a.later(func() { a.hideFloat(f) })
		})
		zoom, label := "maximize-2", locales.PaneZoom()
		if f.Zoom {
			zoom, label = "minimize-2", locales.PaneUnzoom()
		}
		iconButton(k, zoom, label, 18, 12).Tooltip(label).OnClick(func() {
			t.setFocus(p)
			a.toggleZoom()
		})
		x := iconButton(k, "x", locales.CmdClosePane(), 18, 11).Tooltip(locales.CmdClosePane())
		x.OnClick(func() {
			a.later(func() { a.askClosePane(p) })
		})
		a.closeConfirm(k, x, t, p)
	})
}

// dragFloat moves float f as its handle h is dragged, once the pointer
// went floatDragStart from where it pressed, and throws it once the drag
// ends, at the pointer's velocity (throwFloat).
//
// It is not MyGo's Draggable: that moves the element the pointer presses,
// while a float moves by its header, an element of its own (clicked,
// double-clicked, with a menu) inside the float's cell; and the cell's
// Draggable, moved by the app instead, would start its spring at one
// velocity for both axes.
func (a *App) dragFloat(f *Float, h ui.Element) {
	a.dragFloatWithPress(f, h, nil)
}

func (a *App) dragFloatWithPress(f *Float, h ui.Element, onPress func()) {
	a.dragFloatWithHandlers(f, h, onPress, nil)
}

func (a *App) dragFloatWithHandlers(f *Float, h ui.Element, onPress, onDoubleClick func()) {
	var pressed bool
	var last ui.Point
	var lastTime time.Time
	var vx, vy float32
	h.OnPointer(func(ev ui.PointerEvent) {
		room := a.roomEl.LayoutBounds()
		if room.W <= 0 || room.H <= 0 {
			room = a.floatRoom
		}
		if f.free() {
			// The header's drags come in the canvas's DIPs.
			room = ui.Rect{W: f.Pane.Tab.canvas.W, H: f.Pane.Tab.canvas.H}
		}
		switch ev.Kind {
		case ui.PointerPress:
			if ev.Button == 0 {
				if ev.Clicks >= 2 && onDoubleClick != nil {
					onDoubleClick()
					return
				}
				pressed = true
				last = ev.Window
				lastTime = time.Now()
				vx, vy = 0, 0
				f.travel = [2]float32{}
				a.catchFloat(f)
				if onPress != nil {
					onPress()
				}
			}
		case ui.PointerMove:
			if pressed {
				now := time.Now()
				dx, dy := ev.Window.X-last.X, ev.Window.Y-last.Y
				if dt := now.Sub(lastTime).Seconds(); dt > 0 {
					vx, vy = float32(float64(dx)/dt), float32(float64(dy)/dt)
				}
				last, lastTime = ev.Window, now
				if !f.dragging {
					f.travel[0] += dx
					f.travel[1] += dy
					dx, dy = 0, 0
					if t := f.travel; t[0]*t[0]+t[1]*t[1] >= floatDragStart*floatDragStart {
						f.dragging, f.travel = true, [2]float32{}
						a.pointerDrag = true
						dx, dy = t[0], t[1]
					}
				}
				if f.dragging && (dx != 0 || dy != 0) {
					a.moveFloatPx(f, dx, dy, room)
					if f.dragSig != nil {
						f.dragSig.Set(f.dragSig.Peek() + 1)
					}
				}
			}
		case ui.PointerRelease, ui.PointerCancel:
			if pressed {
				pressed = false
				f.travel = [2]float32{}
				if f.dragging {
					a.pointerDrag = false
					a.invDeferred = false
					a.throwFloat(f, vx, vy, room, motion() == nil)
					a.invalidate()
				}
			}
		}
	})
}

// glideOver is how far, in DIPs, a gliding float shows past the room's
// edge at most.
const glideOver = 24

// glideRate is the rate, in radians per second, of the spring of anim: a
// glide starting no faster than the distance to its rest times it settles
// there without flying past.
func glideRate(anim *ui.Animation) float32 {
	d := anim.Spring.Duration
	if d <= 0 {
		d = 500 * time.Millisecond
	}
	return float32(2 * math.Pi / d.Seconds())
}

// The keys of the animated place of a float gliding to rest.
type glideKey int

const (
	glideX glideKey = iota
	glideY
)

// rubber is how far a float shows past the room's edge, dragged d past it:
// half as far at first, less and less as d grows, as a scroll view's
// rubber band.
func rubber(d float32) float32 {
	const most, give = 0.6, 0.55
	if d == 0 {
		return 0
	}
	m := most * (1 - 1/(abs(d)*give/most+1))
	if d < 0 {
		return -m
	}
	return m
}
