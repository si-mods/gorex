package main

import (
	"slices"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"gorex/locales"
)

// closeAsk is the close a popconfirm asks about: of a tab, or of a pane
// when pane is set. The close button that asked draws it, anchored to it
// (closeConfirm); where no button shows, as with pane headers off, it is
// a small dialog (closeAskFallback).
type closeAsk struct {
	tab  *Tab
	pane *Pane
	open bool
	// shown tells that a close button drew it in this frame.
	shown bool
}

// running reports whether closing the pane ends a program: the command
// the session was started with, one in the foreground of its shell, or
// one that reported it works or waits for the user. A shell at its
// prompt runs none, also with a done or error record not seen yet.
func (p *Pane) running() bool {
	if !p.terminal() || p.info.Exited {
		return false
	}
	if p.info.Command {
		return true
	}
	for _, s := range p.info.Statuses {
		if s.State == "working" || s.State == "blocked" {
			return true
		}
	}
	return !p.info.Idle && p.info.Program != ""
}

// terminal reports whether the pane is a terminal: not a browser or a note.
func (p *Pane) terminal() bool { return p.ext == nil }

// terminals counts the terminals among the tabs' panes, and those of them
// that run a program.
func terminals(tabs ...*Tab) (n, running int) {
	for _, t := range tabs {
		for _, p := range t.allPanes() {
			if p.terminal() {
				n++
				if p.running() {
					running++
				}
			}
		}
	}
	return
}

// runningPane is the first of the tab's panes that runs a program, nil
// for none.
func (t *Tab) runningPane() *Pane {
	for _, p := range t.allPanes() {
		if p.running() {
			return p
		}
	}
	return nil
}

// askCloseTab closes the tab, or asks first while a program runs in it.
func (a *App) askCloseTab(t *Tab) {
	if t.runningPane() == nil {
		a.userCloseTab(t)
		return
	}
	a.closeAsk = closeAsk{tab: t, open: true}
}

// askClosePane closes the pane, or asks first while a program runs in it.
func (a *App) askClosePane(p *Pane) {
	if !p.running() {
		a.userClosePane(p)
		return
	}
	a.closeAsk = closeAsk{tab: p.Tab, pane: p, open: true}
}

// asking reports whether the popconfirm asks about closing t, or p when
// p is set.
func (a *App) asking(t *Tab, p *Pane) bool {
	return a.closeAsk.open && a.closeAsk.pane == p && (p != nil || a.closeAsk.tab == t)
}

// askedThere reports whether what the question asks about is still in
// the window: not closed, and in a tab of the space it shows.
func (a *App) askedThere() bool {
	ask := a.closeAsk
	if ask.pane != nil {
		return !ask.pane.closed && slices.Contains(a.tabs, ask.pane.Tab)
	}
	return ask.tab != nil && slices.Contains(a.tabs, ask.tab)
}

// endAsked closes what the popconfirm asked about, if it is still there;
// gone, or in a space the window no longer shows, it closes nothing.
func (a *App) endAsked() {
	if !a.askedThere() {
		a.closeAsk = closeAsk{}
		return
	}
	ask := a.closeAsk
	a.closeAsk = closeAsk{}
	if ask.pane != nil {
		a.userClosePane(ask.pane)
	} else {
		a.userCloseTab(ask.tab)
	}
}

// closeConfirm draws the popconfirm from anchor, the close button of t,
// or of p when p is set, while it asks about closing it.
func (a *App) closeConfirm(k *colors, anchor ui.Element, t *Tab, p *Pane) {
	if !a.asking(t, p) {
		popoverIdle(anchor)
		return
	}
	// A tab's row scrolled out of the sidebar's list leaves the question
	// to the dialog: its button is clipped.
	if r, list := anchor.Bounds(), a.sideList; p == nil && isSidebarPlacement(tabPlacement()) && r.H > 0 && list.H > 0 &&
		(r.Y+r.H/2 < list.Y || r.Y+r.H/2 > list.Y+list.H) {
		popoverIdle(anchor)
		return
	}
	a.closeAsk.shown = true
	popoverBase(anchor, &a.closeAsk.open, func(panel ui.Element, _ bool) {
		k := k.window() // the panel is the window's, not the tab row's face
		// TODO(mygo 1.0): .Border(k.borderW()) became a field of a ui.Style made once, as the view runs once: if it changes, give Style a function, .Style(func() ui.Style { return ui.Style{…} }), reading signals
		popoverShadow(glassPanel(panel.Margin(8, 0, 0, 0).Width(280).Padding(14).Radius(k.radius(radiusXL)), k).Style(ui.Style{BorderWidth: k.borderW(), BorderColor: k.panelBorder}), k)
		a.closeAskBody(k, panel)
	})
	a.closeAskDone()
}

// closeAskFallback shows the question as a dialog while no close button
// drew it, as for the close shortcut on a pane without a header, and
// lets it go once what it asks about is gone.
func (a *App) closeAskFallback(k *colors) {
	ask := &a.closeAsk
	shown := ask.shown
	ask.shown = false
	if !ask.open || shown {
		return
	}
	if !a.askedThere() {
		*ask = closeAsk{}
		return
	}
	// TODO(mygo 1.0): ui.DialogBase takes a signal in 1.0, not a pointer: keep ask.open in a *ui.Signal and pass it
	ui.DialogBase(&ask.open, func(backdrop, panel ui.Element) {
		dialogEnter(backdrop, panel)
		backdrop.Background(k.backdrop)
		dialogPanel(panel, k, 320)
		a.closeAskBody(k, panel)
	})
	a.closeAskDone()
}

// closeAskBody is the question: what runs, what closing ends, and the
// buttons. Cancel has the focus, so that keys typed on for the terminal
// keep the session: Enter or Space cancel, and so does Escape; End
// Session takes a click, or Tab then Enter.
func (a *App) closeAskBody(k *colors, panel ui.Element) {
	ask := a.closeAsk
	p := ask.pane
	if p == nil {
		p = ask.tab.runningPane()
	}
	name := ""
	if p != nil {
		if name = p.info.ProgramName(); name == "" {
			name = p.program().Name
		}
	}
	body := locales.CloseRunningPane()
	if ask.pane == nil {
		n, _ := terminals(ask.tab)
		body = locales.CloseRunningTab(n)
	}
	panel.Role(ui.RoleDialog).Label(locales.CloseRunningTitle(name))
	ui.Column().Style(ui.Style{Gap: 8}).Children(func() {
		// TODO(mygo 1.0): .TextColor(k.text) became a field of a ui.Style made once, as the view runs once: if it changes, give Style a function, .Style(func() ui.Style { return ui.Style{…} }), reading signals
		ui.Text(locales.CloseRunningTitle(name)).Style(ui.Style{FontSize: fontTitle, FontWeight: 700, TextColor: k.text, MaxLines: 1, Ellipsis: "…"})
		// TODO(mygo 1.0): .TextColor(k.textMuted) became a field of a ui.Style made once, as the view runs once: if it changes, give Style a function, .Style(func() ui.Style { return ui.Style{…} }), reading signals
		ui.Text(body).Style(ui.Style{FontSize: fontBody, TextColor: k.textMuted, LineHeight: 1.35})
		ui.Row().Style(ui.Style{Gap: 8, Justify: style.End, Margin: style.Pad(6, 0, 0, 0)}).Children(func() {
			// TODO(mygo 1.0): this handler changes a.closeAsk.open, which the view now reads once: keep it in a signal (ui.NewSignal) and give the elements showing it the signal or a function
			cancelButton(locales.SessionCancel()).AutoFocus().OnClick(func() {
				a.closeAsk.open = false
			})
			dangerButton(k, locales.CloseEndSession()).Focusable().OnClick(func() {
				a.closeAsk.open = false
				a.later(a.endAsked)
			})
		})
	})
}

// closeAskDone gives the focus back to the tab's pane once the question
// is answered or dismissed. What it asked about stays in closeAsk for
// endAsked, which runs after the frame.
func (a *App) closeAskDone() {
	if t := a.tab(); !a.closeAsk.open && t != nil && a.focusReq == nil {
		a.focusReq = t.Focus
	}
}
