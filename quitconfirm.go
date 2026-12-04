package main

import (
	"github.com/egoist/mygo"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"gorex/internal/layout"
	"gorex/internal/rex"
	"gorex/locales"
)

// Quit and End All Sessions asks first (docs/DSK-013-messages.md, G1): it
// ends every session of this machine, and the programs in them, which
// nothing brings back.

// askQuitAndEnd is Quit and End All Sessions: a question while this
// machine has sessions, else the quit at once.
func (a *App) askQuitAndEnd() {
	if a.localSessions() == 0 {
		a.quitAndEnd()
		return
	}
	a.quitAsk = true
	a.focusReq = nil // the question takes the focus
}

// localSessions counts the sessions of this machine that the layout
// holds: those Quit and End All Sessions ends.
func (a *App) localSessions() int {
	n := 0
	if a.st == nil {
		for _, t := range a.tabs {
			for _, p := range t.allPanes() {
				if p.host == nil && p.SID != "" {
					n++
				}
			}
		}
		return n
	}
	for _, w := range a.st.workspaces {
		if w.host != nil {
			continue
		}
		for _, t := range w.savedLayout().Tabs {
			for _, r := range t.Roots() {
				for _, l := range layout.Leaves(r) {
					if l.SID != "" && l.Host == "" {
						n++
					}
				}
			}
		}
	}
	return n
}

// quitConfirm asks before Quit and End All Sessions, as Close Space asks
// (workspaceConfirm). Cancel has the focus, so that keys typed on for
// the terminal keep the sessions.
func (a *App) quitConfirm(k *colors) {
	if !a.quitAsk {
		return
	}
	n := a.localSessions()
	title := locales.QuitEndTitle(n)
	// TODO(mygo 1.0): ui.DialogBase takes a signal in 1.0, not a pointer: keep a.quitAsk in a *ui.Signal and pass it
	ui.DialogBase(&a.quitAsk, func(backdrop, panel ui.Element) {
		dialogEnter(backdrop, panel)
		backdrop.Background(k.backdrop)
		dialogPanel(panel, k, 380).Role(ui.RoleDialog).Label(title)
		ui.Column().Style(ui.Style{Gap: 10}).Children(func() {
			// TODO(mygo 1.0): .TextColor(k.text) became a field of a ui.Style made once, as the view runs once: if it changes, give Style a function, .Style(func() ui.Style { return ui.Style{…} }), reading signals
			ui.Text(title).Style(ui.Style{FontSize: fontTitle, FontWeight: 700, TextColor: k.text})
			// TODO(mygo 1.0): .TextColor(k.textMuted) became a field of a ui.Style made once, as the view runs once: if it changes, give Style a function, .Style(func() ui.Style { return ui.Style{…} }), reading signals
			ui.Text(locales.QuitEndBody(n)).Style(ui.Style{FontSize: fontBody, TextColor: k.textMuted, LineHeight: 1.35})
			ui.Row().Style(ui.Style{Gap: 8, Justify: s.End, Margin: s.Pad(8, 0, 0, 0)}).Children(func() {
				// TODO(mygo 1.0): this handler changes a.quitAsk, which the view now reads once: keep it in a signal (ui.NewSignal) and give the elements showing it the signal or a function
				cancelButton(locales.SessionCancel()).AutoFocus().OnClick(func() {
					a.quitAsk = false
				})
				dangerButton(k, locales.QuitEndConfirm()).Focusable().OnClick(func() {
					a.quitAsk = false
					a.later(a.quitAndEnd)
				})
			})
		})
	}).Key("quit-confirm")

	if !a.quitAsk {
		if t := a.tab(); t != nil && a.focusReq == nil {
			a.focusReq = t.Focus
		}
	}
}

// endAndQuit ends this machine's sessions through c, and quits the app;
// tests, which run no app, take its place.
var endAndQuit = func(c *rex.Client) {
	c.Shutdown()
	mygo.App.Quit()
}
