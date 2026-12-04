package main

import (
	"strings"
	"time"
	"unicode/utf8"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"gorex/locales"
)

// Toasts (docs/DSK-013-messages.md): a toast answers what the user did
// just now, and goes by itself. A window has one toast slot: a new toast
// takes the place of the one there. MyGo
// keeps a toast's time, stops it while the pointer rests on the toast or
// the focus is in it, closes a focused toast on Escape, and announces its
// text; GoRex draws it, with the banner's look.

// toastKind is what a toast is: a status or an error.
type toastKind int

const (
	toastStatus toastKind = iota
	toastError
)

// A toast shows toastLife, longer for a long text, which reads at
// toastReadRate characters a second.
const (
	toastLife     = 5 * time.Second
	toastReadRate = 15
)

// toastMsg is a toast of the window's slot.
type toastMsg struct {
	kind toastKind
	text string
	// id is MyGo's ID of the toast once it shows.
	id string
}

// lifeOf is how long the toast shows.
func (m *toastMsg) lifeOf() time.Duration {
	return max(toastLife, time.Duration(utf8.RuneCountInString(m.text))*time.Second/toastReadRate)
}

// toastSlot is a window's one toast: now the one it shows, and next the
// one asked for since the last frame, which takes its place.
type toastSlot struct {
	now, next *toastMsg
}

// show puts m in the slot, in place of the toast there. The next frame
// adds it.
func (s *toastSlot) show(m *toastMsg) { s.next = m }

// text is what the slot's toast says, "" while none shows.
func (s *toastSlot) text() string {
	switch {
	case s.next != nil:
		return s.next.text
	case s.now != nil:
		return s.now.text
	}
	return ""
}

// showToast shows m in the window's toast slot, in place of the toast
// there.
func (a *App) showToast(m *toastMsg) {
	a.toast.show(m)
	a.updater()(func() {})
}

// toastError tells, in an error toast, that what the user asked for did
// not happen: text is a sentence of the catalog.
func (a *App) toastError(text string) {
	a.showToast(&toastMsg{kind: toastError, text: text})
}

// commandFailed tells that the action cmd failed, for err.
func (a *App) commandFailed(cmd *command, err error) {
	a.toastError(locales.ToastActionFailed(cmd.Title(), reasonOf(err)))
}

// reasonOf is err as the reason of a sentence: without the prefix of the
// session server's package or a full stop of its own.
func reasonOf(err error) string {
	s := strings.TrimSpace(err.Error())
	s = strings.TrimPrefix(s, "rex: ")
	return strings.TrimRight(s, ".")
}

// settingsToastError is toastError in the Settings window, which has a
// toast slot of its own.
func settingsToastError(text string) {
	settingsUI.toast.show(&toastMsg{kind: toastError, text: text})
	if w := settingsUI.win; w != nil {
		w.Update(func() {})
	}
}

// toasts shows the window's toast, above the banner while that shows.
func (a *App) toasts(k *colors) { a.toast.build(k, a.bannerTop) }

// build shows the slot's toast: the one asked for since the last frame,
// in place of the one there. It sits at the bottom centre, as the banner,
// and above bannerTop, where the banner's panel starts, when that is not
// 0.
func (s *toastSlot) build(k *colors, bannerTop float32) {
	c := ui.Current()
	if m := s.next; m != nil {
		s.next = nil
		if old := s.now; old != nil && old.id != "" {
			c.CloseToast(old.id)
		}
		s.now = m
		m.id = c.AddToast(ui.Toast{Title: m.text, Timeout: m.lifeOf(), OnClose: func() {
			if s.now == m {
				s.now = nil
			}
		}})
	}
	ui.ToastViewportBase(func(viewport ui.Element, list []ui.Toast) {
		bottom := float32(bannerBottom)
		if bannerTop > 0 {
			// TODO(mygo 1.0): c.Size() returns a ui.Reader[ui.Size] (.Get().Width, .Get().Height) in 1.0: read it with Get in a binding to follow it
			_, h := c.Size()
			bottom = h - bannerTop + 8
		}
		viewport.Padding(0, 0, bottom, 0).AlignItems(style.Center)
		for _, t := range list {
			if m := s.now; m != nil && m.id == t.ID {
				toastView(k, t, m)
			}
		}
	})
}

// toastView draws toast t, of m: the banner's panel, with a status's icon
// or an error's dot, and the text.
func toastView(k *colors, t ui.Toast, m *toastMsg) {
	// TODO(mygo 1.0): ui.ToastBase is gone: ToastViewportBase's toast function gets each toast's ToastParts, and c.AddToast adds one
	root := ui.ToastBase(t).Root
	if anim := motion(); anim != nil {
		// TODO(mygo 1.0): an element's transition is Style's Transition (&ui.Transition{…}, naming what animates: Colors, Opacity, Pose…), Enter and Exit in 1.0; a zero Animation is ui.Smooth's spring (see docs/ui/migration.md#animation)
		root.Transition(exitIn(ui.ElementTransition{Animation: anim, Position: true, Enter: bannerMotion, Exit: bannerMotion}, durExitMove))
	}
	if m.kind == toastError {
		// Read out at once: what the user asked for did not happen.
		root.Role(ui.RoleAlert)
	}
	toastShadow(root.Row().Gap(10).Padding(8, 10, 8, 14).Radius(k.radius(radiusL)).Background(k.panel).Border(k.borderW(), k.panelBorder), k).Style(ui.Style{Align: style.Center})
	root.Children(func() {
		// TODO(mygo 1.0): this switch runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		switch m.kind {
		case toastError:
			// TODO(mygo 1.0): .Radius(k.capsule(8)) became a field of a ui.Style made once, as the view runs once: if it changes, give Style a function, .Style(func() ui.Style { return ui.Style{…} }), reading signals
			// TODO(mygo 1.0): .Background(k.danger) became a field of a ui.Style made once, as the view runs once: if it changes, give Style a function, .Style(func() ui.Style { return ui.Style{…} }), reading signals
			ui.Box().Style(ui.Style{Width: 8, Height: 8, Radius: k.capsule(8), Background: k.danger, NoShrink: true})
		case toastStatus:
			glyphIcon("check", 14, k.textMuted).Style(ui.Style{NoShrink: true})
		}
		// TODO(mygo 1.0): .TextColor(k.text) became a field of a ui.Style made once, as the view runs once: if it changes, give Style a function, .Style(func() ui.Style { return ui.Style{…} }), reading signals
		ui.Text(m.text).Style(ui.Style{FontSize: fontCallout, TextColor: k.text, MaxWidth: 520})
	})
}
