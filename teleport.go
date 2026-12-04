package main

import (
	"context"
	"slices"
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"gorex/internal/layout"
	"gorex/internal/rex"
	"gorex/locales"
)

// teleportRun is a teleport of a pane under way: the host it goes to,
// the step it is at, and how to stop it.
type teleportRun struct {
	host   *hostConn
	step   string
	cancel context.CancelFunc
}

// teleportBlocked says why pane p cannot teleport now, "" when it can:
// only a pane of this machine, a shell at its prompt, or Claude Code or
// omp waiting for the user (docs/DSK-003-teleport.md).
func teleportBlocked(p *Pane) string {
	switch {
	case p.teleport != nil:
		return locales.TeleportBusy()
	case p.host != nil:
		return locales.TeleportFromHost()
	}
	switch rex.TeleportRefusal(p.info) {
	case rex.TeleportEnded:
		return locales.TeleportEnded()
	case rex.TeleportProgram:
		return locales.TeleportProgram(p.info.ProgramName())
	case rex.TeleportUnknown:
		return locales.TeleportUnknown(p.info.ProgramName())
	case rex.TeleportWorking:
		return locales.TeleportWorking(p.info.ProgramName())
	}
	return ""
}

// teleportHosts are the hosts a pane may teleport to: those connected.
// why says, for each, why it cannot take one, "" when it can.
func (a *App) teleportHosts() (hosts []*hostConn, why []string) {
	for _, h := range a.hosts {
		if h.current() == nil {
			continue
		}
		reason := ""
		if !h.hello.Can(rex.CapabilityTeleport) {
			reason = locales.TeleportTooOld(h.label())
		}
		hosts, why = append(hosts, h), append(why, reason)
	}
	return hosts, why
}

// teleportMenu fills the pane menu's Teleport to submenu: the hosts, or
// why the pane or a host cannot.
func (a *App) teleportMenu(m *ui.Menu, p *Pane) {
	hosts, why := a.teleportHosts()
	reason := teleportBlocked(p)
	if reason == "" && len(hosts) == 0 {
		reason = locales.TeleportNoHosts()
	}
	if reason != "" {
		m.Item(reason).Disabled(true)
		return
	}
	for i, h := range hosts {
		label := h.label()
		if why[i] != "" {
			label = why[i]
		}
		if m.Item(label).Disabled(why[i] != "").Chosen() {
			a.teleport(p, h)
		}
	}
}

// teleportItems are the palette's Teleport to a host, for the focused
// pane: disabled, with the reason, when it cannot go.
func (a *App) teleportItems(match func(string) bool) []paletteItem {
	t := a.tab()
	if t == nil || t.Focus == nil || t.Focus.SID == "" || t.Focus.ext != nil {
		return nil
	}
	p := t.Focus
	hosts, why := a.teleportHosts()
	reason := teleportBlocked(p)
	var items []paletteItem
	for i, h := range hosts {
		title := locales.CmdTeleportTo(h.label())
		if !match(title) && !match(locales.In("en").CmdTeleportTo(h.label())) {
			continue
		}
		detail := reason
		if detail == "" {
			detail = why[i]
		}
		items = append(items, paletteItem{title: title, detail: detail, glyph: "square-arrow-out-up-right", disabled: detail != "",
			run: func() { a.teleport(p, h) }})
	}
	return items
}

// teleport moves pane p's work to host h: its server packs it, h's
// unpacks it and starts it again there, and the pane becomes that
// session, its own ending. Until h answers, the pane is as it was, under
// an overlay that tells the step and cancels it.
func (a *App) teleport(p *Pane, h *hostConn) {
	if teleportBlocked(p) != "" || p.SID == "" {
		return
	}
	dst := h.current()
	if dst == nil {
		a.offline(h)
		return
	}
	ctx, cancel := context.WithCancel(context.Background())
	run := &teleportRun{host: h, step: rex.TeleportPacking, cancel: cancel}
	p.teleport = run
	a.changed()
	update := a.hostUpdate()
	src, sid := a.client, p.SID
	go func() {
		var expected string
		in, err := rex.Teleport(ctx, src, sid, dst, func(step, newSID string) {
			// Marked before the host can start it: its pane takes it,
			// not a tab of its own.
			if newSID != "" && expected == "" {
				expected = newSID
				h.expecting(newSID, true)
			}
			update(func() {
				run.step = step
				a.changed()
			})
		})
		update(func() {
			if p.teleport == run {
				p.teleport = nil
			}
			cancelled := ctx.Err() != nil
			cancel()
			switch {
			case err == nil:
				a.teleported(p, h, in)
			case !cancelled:
				// A banner as the others, until dismissed or the pane's
				// next teleport goes.
				p.teleportErr = locales.TeleportFailed(h.label(), strings.TrimPrefix(strings.TrimPrefix(err.Error(), "rex: "), "teleport: "))
				a.err, a.errMsg = p.teleportErr, nil
			}
			if expected != "" {
				h.expecting(expected, false)
			}
			a.changed()
		})
	}()
}

// teleported makes pane p, whose work went to host h, the session in
// there: a tab of the host's (docs/MOD-002-projects.md: a tab lives on one host),
// with no project there, named as p's was, which the window shows; p's
// own session ends.
func (a *App) teleported(p *Pane, h *hostConn, in rex.SessionInfo) {
	if p.closed || p.Tab == nil {
		// Closed meanwhile, its session ended: the new one goes too.
		h.kill(in.ID)
		return
	}
	if p.teleportErr != "" && a.err == p.teleportErr {
		a.err = ""
	}
	title := ""
	if len(p.Tab.allPanes()) == 1 {
		title = p.Tab.Name
	}
	split := &layout.Node{SID: in.ID, Name: p.Name}
	a.closePane(p)
	a.changed()
	ad := layout.Adoption{ID: "teleport-" + in.ID, Tabs: []layout.AdoptTab{{Title: title, Split: split}}}
	a.askOn(h, rex.LayoutCommand{Op: "project.adopt", Adopt: &ad}, func(rex.LayoutCommand) {
		if a.st == nil {
			return
		}
		w := a.st.noProjectOf(h)
		for _, o := range a.st.hostWorkspaces(h) {
			if slices.ContainsFunc(o.savedLayout().Tabs, func(t savedTab) bool {
				return slices.ContainsFunc(t.Roots(), func(r *layout.Node) bool { return layout.Find(r, in.ID) != nil })
			}) {
				w = o
			}
		}
		if w != nil {
			a.showWorkspace(w)
		}
		if np := a.paneOn(h, in.ID); np != nil {
			a.selectTab(slices.Index(a.tabs, np.Tab))
			a.focusReq = np
		}
	})
}

// teleportOverlay frosts pane p while its teleport runs: where it goes,
// the step it is at, and a Cancel button.
func (a *App) teleportOverlay(k *colors, p *Pane) {
	run := p.teleport
	if run == nil {
		return
	}
	step := locales.TeleportPackingStep()
	switch run.step {
	case rex.TeleportSending:
		step = locales.TeleportSendingStep(run.host.label())
	case rex.TeleportStarting:
		step = locales.TeleportStartingStep(run.host.label())
	}
	title := locales.TeleportTitle(run.host.label())
	ui.Column().Key("teleport").Style(ui.Style{Position: s.Absolute, Top: s.Px(0), Left: s.Px(0), Right: s.Px(0), Bottom: s.Px(0), Justify: s.Center, Align: s.Center, Gap: 8}).
		Draw(func(pt *ui.Painter, r ui.Rect) { paintFrost(pt, r, 16, 0, k.panelGlass, k.panel) }).Label(title).Children(func() {
		// TODO(mygo 1.0): .TextColor(k.text) became a field of a ui.Style made once, as the view runs once: if it changes, give Style a function, .Style(func() ui.Style { return ui.Style{…} }), reading signals
		ui.Text(title).Style(ui.Style{FontSize: fontTitle, FontWeight: 600, TextColor: k.text})
		// TODO(mygo 1.0): .TextColor(k.textMuted) became a field of a ui.Style made once, as the view runs once: if it changes, give Style a function, .Style(func() ui.Style { return ui.Style{…} }), reading signals
		ui.Text(step).Style(ui.Style{FontSize: fontCallout, TextColor: k.textMuted})
		// A cancel stops the target before it starts the session.
		ui.Button(locales.TeleportCancel()).Key("cancel").OnClick(func() {
			run.cancel()
		})
	})
}

// teleportAsk is the question after tab was dropped on host's place in
// the tabs, host nil for this machine: whether its pane teleports there.
type teleportAsk struct {
	open bool
	tab  *Tab
	host *hostConn
}

// teleportsTo reports whether tab t dropped on host h's place teleports
// there rather than moves: it has panes, and they are another host's.
func teleportsTo(t *Tab, h *hostConn) bool {
	return len(t.allPanes()) > 0 && t.host() != h
}

// askTeleport asks whether tab t, dropped on host h's place, teleports.
func (a *App) askTeleport(t *Tab, h *hostConn) {
	a.teleportAsk = teleportAsk{open: true, tab: t, host: h}
	a.changed()
}

// tabTeleportBlocked says why tab t cannot teleport to host h, "" when it
// can: a tab of one pane that may go, to a host connected that takes it.
func (a *App) tabTeleportBlocked(t *Tab, h *hostConn) string {
	ps := t.allPanes()
	if len(ps) != 1 {
		return locales.TeleportOnePane()
	}
	if why := teleportBlocked(ps[0]); why != "" {
		return why
	}
	hosts, why := a.teleportHosts()
	if i := slices.Index(hosts, h); i >= 0 {
		return why[i]
	}
	return locales.HostsNotConnectedTo(a.hostName(h))
}

// teleportConfirm asks before a tab dropped on another host's place
// teleports there, or tells why it cannot.
func (a *App) teleportConfirm(k *colors) {
	ask := &a.teleportAsk
	if !ask.open || !slices.Contains(a.tabs, ask.tab) || ask.host != nil && !slices.Contains(a.hosts, ask.host) {
		*ask = teleportAsk{}
		return
	}
	name, _ := ask.tab.label()
	title := locales.TeleportAskTitle(name, a.hostName(ask.host))
	reason := a.tabTeleportBlocked(ask.tab, ask.host)
	// TODO(mygo 1.0): ui.DialogBase takes a signal in 1.0, not a pointer: keep ask.open in a *ui.Signal and pass it
	ui.DialogBase(&ask.open, func(backdrop, panel ui.Element) {
		dialogEnter(backdrop, panel)
		backdrop.Background(k.backdrop)
		dialogPanel(panel, k, 380).Role(ui.RoleDialog).Label(title)
		ui.Column().Style(ui.Style{Gap: 10}).Children(func() {
			// TODO(mygo 1.0): .TextColor(k.text) became a field of a ui.Style made once, as the view runs once: if it changes, give Style a function, .Style(func() ui.Style { return ui.Style{…} }), reading signals
			ui.Text(title).Style(ui.Style{FontSize: fontTitle, FontWeight: 700, TextColor: k.text})
			body := reason
			if body == "" {
				body = locales.TeleportAskBody(a.hostName(ask.host))
			}
			// TODO(mygo 1.0): .TextColor(k.textMuted) became a field of a ui.Style made once, as the view runs once: if it changes, give Style a function, .Style(func() ui.Style { return ui.Style{…} }), reading signals
			ui.Text(body).Style(ui.Style{FontSize: fontBody, TextColor: k.textMuted, LineHeight: 1.35})
			ui.Row().Style(ui.Style{Gap: 8, Justify: s.End, Margin: s.Pad(8, 0, 0, 0)}).Children(func() {
				// TODO(mygo 1.0): this handler changes ask.open, which the view now reads once: keep it in a signal (ui.NewSignal) and give the elements showing it the signal or a function
				ui.Button(locales.TeleportCancel()).OnClick(func() {
					ask.open = false
				})
				// TODO(mygo 1.0): Clicked() is gone: run the code in .OnClick(func() { … })
				// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
				if reason == "" && ui.PrimaryButton(locales.TeleportAskConfirm()).Clicked() {
					// The tab comes to the front, so that its overlay
					// shows the step and its Cancel.
					t, p, h := ask.tab, ask.tab.allPanes()[0], ask.host
					ask.open = false
					a.later(func() {
						if i := slices.Index(a.tabs, t); i >= 0 {
							a.selectTab(i)
						}
						a.teleport(p, h)
					})
				}
			})
		})
	})
	if !ask.open {
		if t := a.tab(); t != nil && a.focusReq == nil {
			a.focusReq = t.Focus
		}
		*ask = teleportAsk{}
	}
}
