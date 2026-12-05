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
		w.Update(func() { settingsInvalidate() })
	}
}

// toasts shows the window's toast, above the banner while that shows.
func (a *App) toasts(k *colors) {
	offset := float32(0)
	if a.err != "" || a.errMsg != nil || a.note() != nil {
		offset = 48
	}
	a.toast.build(k, offset)
}

// build shows the slot's toast: the one asked for since the last frame,
// in place of the one there. It sits at the bottom centre, as the banner,
// and above bannerTop, where the banner's panel starts, when that is not
// 0.
func (s *toastSlot) build(k *colors, bannerTop float32) {
	c := ui.Current()
	if m := s.next; m != nil {
		s.next = nil
		c.Post(func() {
			if old := s.now; old != nil && old.id != "" {
				c.CloseToast(old.id)
			}
			s.now = m
			m.id = c.AddToast(ui.Toast{Title: m.text, Timeout: m.lifeOf(), OnClose: func() {
				if s.now == m {
					s.now = nil
				}
			}})
		})
	}
	ui.ToastViewportBase(func(viewport ui.Element) {
		bottom := float32(bannerBottom) + bannerTop
		// Auto top/horizontal margins pin the viewport to the bottom center
		// and shrink-wrap it to the toast pill so it never intercepts clicks
		// on the title bar or pane header buttons.
		viewport.Style(ui.Style{
			Margin:    style.Pad(style.AutoMargin, style.AutoMargin, bottom, style.AutoMargin),
			AlignSelf: style.Center,
			Align:     style.Center,
		})
	}, func(tp ui.ToastParts) {
		if m := s.now; m != nil && m.id == tp.Toast.ID {
			toastView(k, tp, m)
		}
	})
}

// toastView draws toast t, of m: the banner's panel, with a status's icon
// or an error's dot, and the text.
func toastView(k *colors, tp ui.ToastParts, m *toastMsg) {
	root := tp.Root
	if m.kind == toastError {
		// Read out at once: what the user asked for did not happen.
		root.Role(ui.RoleAlert)
	}
	toastShadow(root.Style(ui.Style{
		Direction:   style.Horizontal,
		Gap:         10,
		Padding:     style.Pad(8, 10, 8, 14),
		Radius:      k.radius(radiusL),
		Background:  k.panel,
		BorderWidth: k.borderW(),
		BorderColor: k.panelBorder,
		Align:       style.Center,
	}), k)
	root.Children(func() {
		switch m.kind {
		case toastError:
			ui.Box().Style(ui.Style{Width: style.Px(8), Height: style.Px(8), Radius: k.capsule(8), Background: k.danger, NoShrink: true})
		case toastStatus:
			glyphIcon("check", 14, k.textMuted).Style(ui.Style{NoShrink: true})
		}
		ui.Text(m.text).Style(ui.Style{FontSize: fontCallout, TextColor: k.text, MaxWidth: style.Px(520)})
	})
}
