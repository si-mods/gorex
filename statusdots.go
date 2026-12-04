package main

import (
	"fmt"
	"math"
	"strings"
	"sync/atomic"
	"time"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"gorex/internal/rex"
	"gorex/locales"
)

// activityBadge shows what a pane does: the working dots or error dot of
// its record.
func (a *App) activityBadge(k *colors, p *Pane) {
	if s := p.status(); hasTrailingStatusDot(s) {
		statusDot(k, s, 6).Style(ui.Style{Margin: style.Pad(0, 0, 0, 2)})
	}
}

// keyframeAt is the value of frames at d from their start, held at the
// last after them.
func keyframeAt(frames []ui.Keyframe, d time.Duration) float32 {
	for i := 1; i < len(frames); i++ {
		a, b := frames[i-1], frames[i]
		if d > b.At {
			continue
		}
		ease := b.Ease
		if ease == nil {
			ease = ui.Linear
		}
		return a.Value + (b.Value-a.Value)*ease(float32(max(d-a.At, 0))/float32(b.At-a.At))
	}
	return frames[len(frames)-1].Value
}

// needsUser tells a record of a program that waits for the user, or whose
// end the user did not see.
func needsUser(s *rex.ProgramStatus) bool {
	return s != nil && rex.StatusRank(s.State) >= rex.StatusRank("done")
}

// hasTrailingStatusDot reports whether s draws a trailing status mark on a
// tab, pane header, or regular sidebar row: working dots or an error dot.
// blocked and done use the program tile (bounce or blue corner dot) instead.
func hasTrailingStatusDot(s *rex.ProgramStatus) bool {
	return s != nil && (s.State == "working" || s.State == "error")
}

// statusDot shows a record a program reported on a tab, pane header, or
// regular sidebar row: three animated accent dots while working, or a red
// dot for an error.
func statusDot(k *colors, s *rex.ProgramStatus, size float32) ui.Element {
	// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
	if s == nil {
		return ui.Box().Style(ui.Style{Width: style.Px(0), Height: style.Px(0)})
	}
	if s.State == "working" {
		return workingDots(k.accent).Tooltip(statusTip(s))
	}
	// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
	if s.State == "error" {
		// TODO(mygo 1.0): .Radius(k.capsule(7)) became a field of a ui.Style made once, as the view runs once: if it changes, give Style a function, .Style(func() ui.Style { return ui.Style{…} }), reading signals
		// TODO(mygo 1.0): .Background(k.danger) became a field of a ui.Style made once, as the view runs once: if it changes, give Style a function, .Style(func() ui.Style { return ui.Style{…} }), reading signals
		return ui.Box().Style(ui.Style{Width: 7, Height: 7, Radius: k.capsule(7), Background: k.danger, NoShrink: true}).Tooltip(statusTip(s))
	}
	return ui.Box().Style(ui.Style{Width: style.Px(0), Height: style.Px(0)})
}

// inboxStatusDot shows a program status in the Inbox and Needs palette using
// semantic colors: accent working dots, orange for blocked, red for error,
// and blue for done.
func inboxStatusDot(k *colors, s *rex.ProgramStatus) ui.Element {
	// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
	if s == nil {
		return ui.Box().Style(ui.Style{Width: style.Px(0), Height: style.Px(0)})
	}
	if s.State == "working" {
		return workingDots(k.accent).Tooltip(statusTip(s))
	}
	var col style.Color
	// TODO(mygo 1.0): this switch runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
	switch s.State {
	case "blocked":
		col = k.attention
	case "error":
		col = k.danger
	case "done":
		col = k.done
	default:
		return ui.Box().Style(ui.Style{Width: style.Px(0), Height: style.Px(0)})
	}
	// TODO(mygo 1.0): .Radius(k.capsule(7)) became a field of a ui.Style made once, as the view runs once: if it changes, give Style a function, .Style(func() ui.Style { return ui.Style{…} }), reading signals
	// TODO(mygo 1.0): .Background(col) became a field of a ui.Style made once, as the view runs once: if it changes, give Style a function, .Style(func() ui.Style { return ui.Style{…} }), reading signals
	return ui.Box().Style(ui.Style{Width: 7, Height: 7, Radius: k.capsule(7), Background: col, NoShrink: true}).Tooltip(statusTip(s))
}

// statusTip says what a record tells: the program, its state, why it
// waits, and its title and message.
func statusTip(s *rex.ProgramStatus) string {
	says := map[string]func() string{
		"idle": locales.StatusIdle, "working": locales.StatusWorking, "blocked": locales.StatusBlocked,
		"done": locales.StatusDone, "error": locales.StatusError,
		"permission": locales.StatusPermission, "question": locales.StatusQuestion, "auth": locales.StatusAuth,
	}
	var state string
	if f := says[s.State]; f != nil {
		state = f()
	}
	if f := says[s.Kind]; f != nil {
		state += ", " + f()
	}
	// The progress shows here only: beside the dot it squeezes the
	// tab's title.
	if s.Progress >= 0 {
		state += fmt.Sprintf(", %d%%", s.Progress)
	}
	var parts []string
	for _, p := range []string{s.App, state, s.Title, s.Message()} {
		if p != "" {
			parts = append(parts, p)
		}
	}
	return strings.Join(parts, " · ")
}

// unfocusedBreathing disables workingDots animation when the window being built
// lacks focus: out of it, a program working for hours would keep the window
// painting for nothing.
var unfocusedBreathing atomic.Bool

// onBattery caches whether the machine is on battery power, updated on real
// window frames in App.view so headless ui.NewTester frames never call into
// mygo.Power without a running event loop.
var onBattery atomic.Bool

// canAnimateFocused reports whether continuous ambient animations (working
// dots, agent pane glow) should run in the window being built: only while
// focused, visible, and with motion enabled.
func canAnimateFocused() bool {
	c := ui.Current()
	// TODO(mygo 1.0): c.WindowHidden() returns a ui.Reader[bool] in 1.0: read it with Get in a binding to follow it
	return !unfocusedBreathing.Load() && motion() != nil && !c.WindowHidden()
}

// ambientFPS caps continuous UI animations at 15 FPS while on battery power.
func ambientFPS(base float32) float32 {
	if base > 15 && onBattery.Load() {
		return 15
	}
	return base
}

// workingDots draws three dots that pulse and hop left-to-right while a
// program is working, or stand still when unfocused, hidden, or animation is off.
func workingDots(col style.Color) ui.Element {
	const dotBase = float32(3.0)
	const gap = float32(2.5)
	e := ui.Box().Style(ui.Style{Width: 16, Height: 10, NoShrink: true})
	animates := canAnimateFocused()
	fps := ambientFPS(30)
	e.Draw(func(p *ui.Painter, r ui.Rect) {
		if animates {
			p.AnimationFrameRate(fps)
		}
		startX := r.X + (r.W-(3*dotBase+2*gap))/2 + dotBase/2
		cy := r.Y + r.H/2
		for i := range 3 {
			alpha := float32(0.75)
			d := dotBase
			dy := float32(0)
			if animates {
				phase := dotPhase(p.Now(), i)
				alpha = 0.35 + 0.65*phase
				d = dotBase * (0.85 + 0.2*phase)
				dy = -1.5 * phase
			}
			cx := startX + float32(i)*(dotBase+gap)
			p.Fill(ui.Rect{X: cx - d/2, Y: cy + dy - d/2, W: d, H: d}, col.Alpha(alpha), d/2)
		}
	})
	return e
}

// dotPhase returns the 0..1 wave value for dot index at now across a
// 1.2s cycle, staggered left-to-right.
func dotPhase(now time.Time, index int) float32 {
	const period = 1200 * time.Millisecond
	t := float64(now.UnixNano()) / float64(period)
	shifted := math.Mod(t-float64(index)*0.16, 1)
	if shifted < 0 {
		shifted += 1
	}
	if shifted >= 0.5 {
		return 0
	}
	return float32(0.5 - 0.5*math.Cos(2*math.Pi*(shifted/0.5)))
}
