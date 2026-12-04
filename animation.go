package main

import (
	"fmt"
	"strings"
	"sync/atomic"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// animations are the values of the Animation style setting, in the order
// of its control: Snappy, Natural, Off.
var animations = []string{"", "natural", "off"}

// The springs of the animation styles: Snappy's quick with a little
// bounce, Natural's slower and settling without one.
var (
	snappy  = ui.Animation{Spring: ui.SpringOptions{Duration: 320 * time.Millisecond, Bounce: 0.12}}
	natural = ui.Animation{Spring: ui.SpringOptions{Duration: 500 * time.Millisecond}}
	// springBack is how a float let go past the room's edge comes back,
	// with a bounce one feels.
	springBack = ui.Animation{Spring: ui.SpringOptions{Duration: 450 * time.Millisecond, Bounce: 0.3}}
)

const (
	durEnter    = 150 * time.Millisecond
	durExit     = 120 * time.Millisecond
	durExitMove = 180 * time.Millisecond
	durHover    = 120 * time.Millisecond
)

// exitIn makes the Exit of t ease in over d, in place of its entry's
// spring or curve.
func exitIn(t ui.Transition, d time.Duration) ui.Transition {
	t.ExitDuration, t.ExitEase = d, ui.EaseIn
	return t
}

// hoverFade is the transition of a color that follows the pointer.
var hoverFade = ui.Transition{Colors: true, Animation: ui.Animation{Duration: durHover, Ease: ui.EaseOut}}

// popFrom is where a popover goes as it closes, and popPose where it grows
// from as it opens: a little smaller, and faded.
var (
	popFrom = &ui.Style{Pose: s.Pose{Scale: 0.96}, Opacity: s.Frac(0)}
	popPose = s.Pose{Scale: 0.96}
)

const (
	menuLead = 120 * time.Millisecond
	menuRows = 180 * time.Millisecond
	menuStep = 30 * time.Millisecond
)

// menuReveal returns e; in MyGo 1.0 retained UI, entrance motion is
// driven by Style.Enter/Transition rather than per-frame AnimatePose.
func menuReveal(e ui.Element, entering bool, i int) ui.Element {
	return e
}

// ptrSig bridges a legacy *T field to a MyGo 1.0 *ui.Signal[T].
// When the signal changes, *ptr is updated to match.
func ptrSig[T comparable](ptr *T, onChange ...func()) *ui.Signal[T] {
	sig := ui.NewSignal(*ptr)
	ui.Effect(func() {
		v := sig.Get()
		if v != *ptr {
			*ptr = v
			for _, fn := range onChange {
				if fn != nil {
					fn()
				}
			}
		}
	})
	return sig
}

// boolSig bridges a legacy *bool field to a MyGo 1.0 *ui.Signal[bool].
func boolSig(ptr *bool, onChange ...func()) *ui.Signal[bool] {
	return ptrSig(ptr, onChange...)
}

// stringSig bridges a legacy *string field to a MyGo 1.0 *ui.Signal[string].
func stringSig(ptr *string, onChange ...func()) *ui.Signal[string] {
	return ptrSig(ptr, onChange...)
}

// intSig bridges a legacy *int field to a MyGo 1.0 *ui.Signal[int].
func intSig(ptr *int, onChange ...func()) *ui.Signal[int] {
	return ptrSig(ptr, onChange...)
}

// floatSig bridges a legacy *float64 field to a MyGo 1.0 *ui.Signal[float64].
func floatSig(ptr *float64, onChange ...func()) *ui.Signal[float64] {
	return ptrSig(ptr, onChange...)
}

// popoverBase wraps ui.PopoverBase for *bool state with optional motion.
func popoverBase(anchor ui.Element, open *bool, fn func(panel ui.Element, entering bool)) {
	sig := boolSig(open)
	ui.PopoverBase(anchor, sig, func(panel ui.Element) {
		fn(panel, false)
		if motion() != nil {
			tr := exitIn(ui.Transition{Animation: ui.Animation{Duration: durEnter, Ease: ui.EaseOut}, Colors: true, Opacity: true, Pose: true}, durExit)
			panel.Style(ui.Style{Transition: &tr, Enter: popFrom, Exit: popFrom})
		}
	})
}

// popoverIdle is a no-op in MyGo 1.0 retained UI.
func popoverIdle(anchor ui.Element) {}

// popoverOrigin is the corner of the panel that meets its anchor.
func popoverOrigin(anchor, panel ui.Element) (x, y float32) {
	c := ui.Current()
	ab, pb := anchor.Bounds(), panel.Bounds()
	winH := c.Size().Peek().Height
	switch {
	case pb.W > 0 && pb.H > 0:
		x = min(max((ab.X+ab.W/2-pb.X)/pb.W, 0), 1)
		if pb.Y+pb.H/2 < ab.Y+ab.H/2 {
			y = 1
		}
	case ab.Y+ab.H/2 > winH/2:
		y = 1
	}
	return x, y
}

// dialogMotion applies enter/exit transitions to a dialog's backdrop and panel.
func dialogMotion(backdrop, panel ui.Element, fresh bool) {
	anim := motion()
	if anim == nil {
		return
	}
	btr := exitIn(ui.Transition{Animation: ui.Animation{Duration: durEnter, Ease: ui.EaseOut}, Opacity: true}, durExit)
	backdrop.Style(ui.Style{Transition: &btr, Enter: &ui.Style{Opacity: s.Frac(0)}, Exit: &ui.Style{Opacity: s.Frac(0)}})
	ptr := exitIn(ui.Transition{Animation: *anim, Opacity: true, Pose: true}, durExit)
	panel.Style(ui.Style{Transition: &ptr, Enter: &ui.Style{Pose: paletteFrom, Opacity: s.Frac(0)}, Exit: &ui.Style{Opacity: s.Frac(0)}})
}

// dialogFresh reports false in MyGo 1.0 where Enter handles initial motion.
func dialogFresh(panel ui.Element) bool { return false }

// dialogEnter is dialogMotion for a dialog without its own fresh flag.
func dialogEnter(backdrop, panel ui.Element) {
	dialogMotion(backdrop, panel, false)
}

// motion is the spring that moves the panes and the sidebar: the user's
// style, nil for none, as while the desktop asks for less motion.
func motion() *ui.Animation {
	c := ui.Current()
	if c.Preferences().ReduceMotion {
		return nil
	}
	switch prefs.Animation {
	case "off":
		return nil
	case "natural":
		return &natural
	}
	return &snappy
}

// pop is where a pane comes from as it opens, and goes as it closes.
var pop = &ui.Style{Pose: s.Pose{Scale: 0.92}, Opacity: s.Frac(0)}

const layoutSettle = 1200 * time.Millisecond

// paneTransition is how the panes of tab t move, open and close, nil for
// not at all.
func (a *App) paneTransition(t *Tab) *ui.Transition {
	c := ui.Current()
	drag := a.dividerDrag
	a.dividerDrag = false
	now := c.Now()
	if l := t.layout(); l != t.laid {
		if t.laid != "" && !drag {
			t.settle = now.Add(layoutSettle)
		}
		t.laid = l
	}
	anim := motion()
	if anim == nil {
		return nil
	}
	moving := !drag && now.Before(t.settle)
	tr := exitIn(ui.Transition{Animation: *anim, Position: moving, Size: moving, Colors: !moving, Opacity: true, Pose: true}, durExitMove)
	return &tr
}

var suppressFadeColors atomic.Bool

func fadeColorsEnabled() bool {
	return !suppressFadeColors.Load()
}

// layout describes the tree of the tab's panes, their shares, and the one
// zoomed.
func (t *Tab) layout() string {
	var b strings.Builder
	if t.Zoom != nil {
		fmt.Fprintf(&b, "z%d ", t.Zoom.ID)
	}
	var walk func(n *Node)
	walk = func(n *Node) {
		switch {
		case n == nil:
		case n.Pane != nil:
			fmt.Fprintf(&b, "p%d ", n.Pane.ID)
		default:
			fmt.Fprintf(&b, "(%t %.4f ", n.Vertical, n.Ratio)
			walk(n.A)
			walk(n.B)
			b.WriteString(") ")
		}
	}
	walk(t.Root)
	return b.String()
}

// animated returns target in Phase 1 of the MyGo 1.0 migration.
func animated(e ui.Element, key string, target float32) float32 {
	return target
}
