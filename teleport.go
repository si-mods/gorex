package main

import (
	"context"
	"slices"
	"strings"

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
// a shell at its prompt, or Claude Code, omp, pi, Codex or Antigravity
// waiting for the user (docs/DSK-003-teleport.md). A remote pane's host
// must be connected and support remote packing (CapabilityTeleportPack).
func teleportBlocked(p *Pane) string {
	switch {
	case p.teleport != nil:
		return locales.TeleportBusy()
	case p.host != nil && p.host.current() == nil:
		return locales.HostsNotConnectedTo(p.host.label())
	case p.host != nil && !p.host.hello.Can(rex.CapabilityTeleportPack):
		return locales.TeleportFromTooOld(p.host.label())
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

// teleportAgentCap returns the target capability required for pane p's
// running program, or "" when base CapabilityTeleport suffices.
func teleportAgentCap(p *Pane) string {
	if p.info.Idle {
		return ""
	}
	switch strings.ToLower(p.info.Program) {
	case "claude", "omp":
		return ""
	case "agy":
		return rex.CapabilityTeleportAgy
	case "pi":
		return rex.CapabilityTeleportPi
	case "codex":
		return rex.CapabilityTeleportCodex
	default:
		return rex.CapabilityTeleportResume
	}
}

// teleportTargets are the hosts pane p may teleport to: this machine
// (nil) when p is on a remote host, plus every other connected host.
// why says, for each, why it cannot take p, "" when it can.
func (a *App) teleportTargets(p *Pane) (hosts []*hostConn, why []string) {
	needCap := teleportAgentCap(p)
	if p.host != nil && a.client != nil {
		hosts, why = append(hosts, nil), append(why, "")
	}
	for _, h := range a.hosts {
		if h == p.host || h.current() == nil {
			continue
		}
		reason := ""
		switch {
		case !h.hello.Can(rex.CapabilityTeleport):
			reason = locales.TeleportTooOld(h.label())
		case needCap != "" && !h.hello.Can(needCap):
			reason = locales.TeleportAgentTooOld(h.label(), p.info.ProgramName())
		}
		hosts, why = append(hosts, h), append(why, reason)
	}
	return hosts, why
}

// teleportMenu fills the pane menu's Teleport to submenu: the hosts, or
// why the pane or a host cannot.
func (a *App) teleportMenu(m *ui.Menu, p *Pane) {
	hosts, why := a.teleportTargets(p)
	reason := teleportBlocked(p)
	if reason == "" && len(hosts) == 0 {
		reason = locales.TeleportNoHosts()
	}
	if reason != "" {
		m.Item(reason).Disabled(true)
		return
	}
	for i, h := range hosts {
		label := a.hostName(h)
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
	hosts, why := a.teleportTargets(p)
	reason := teleportBlocked(p)
	var items []paletteItem
	for i, h := range hosts {
		name := a.hostName(h)
		title := locales.CmdTeleportTo(name)
		if !match(title) && !match(locales.In("en").CmdTeleportTo(name)) {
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

// teleport moves pane p's work to host h (nil for this machine): its
// server packs it, h's unpacks it and starts it again there, and the
// pane becomes that session, its own ending. Until h answers, the pane
// is as it was, under an overlay that tells the step and cancels it.
func (a *App) teleport(p *Pane, h *hostConn) {
	if teleportBlocked(p) != "" || p.SID == "" || p.host == h {
		return
	}
	var src, dst *rex.Client
	if p.host == nil {
		src = a.client
	} else {
		src = p.host.current()
		if src == nil {
			a.offline(p.host)
			return
		}
	}
	if h == nil {
		dst = a.client
	} else {
		dst = h.current()
		if dst == nil {
			a.offline(h)
			return
		}
	}
	if src == nil || dst == nil {
		return
	}
	ctx, cancel := context.WithCancel(context.Background())
	run := &teleportRun{host: h, step: rex.TeleportPacking, cancel: cancel}
	p.teleport = run
	a.changed()
	update := a.hostUpdate()
	sid := p.SID
	go func() {
		var expected string
		in, err := rex.Teleport(ctx, src, sid, dst, func(step, newSID string) {
			// Marked before the host can start it: its pane takes it,
			// not a tab of its own.
			if newSID != "" && expected == "" {
				expected = newSID
				if h != nil {
					h.expecting(newSID, true)
				}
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
				p.teleportErr = locales.TeleportFailed(a.hostName(h), strings.TrimPrefix(strings.TrimPrefix(err.Error(), "rex: "), "teleport: "))
				a.err, a.errMsg = p.teleportErr, nil
			}
			if expected != "" && h != nil {
				h.expecting(expected, false)
			}
			a.changed()
		})
	}()
}

// teleported makes pane p, whose work went to host h (nil for this
// machine), the session in there: a tab of the host's
// (docs/MOD-002-projects.md: a tab lives on one host), with no project
// there, named as p's was, which the window shows; p's own session ends.
func (a *App) teleported(p *Pane, h *hostConn, in rex.SessionInfo) {
	if p.closed || p.Tab == nil {
		// Closed meanwhile, its session ended: the new one goes too.
		if h != nil {
			h.kill(in.ID)
		} else if a.client != nil {
			a.client.Kill(in.ID)
		}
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
func (a *App) teleportOverlay(c *ui.Context, k *colors, p *Pane) {
	run := p.teleport
	if run == nil {
		return
	}
	name := a.hostName(run.host)
	step := locales.TeleportPackingStep()
	switch run.step {
	case rex.TeleportSending:
		step = locales.TeleportSendingStep(name)
	case rex.TeleportStarting:
		step = locales.TeleportStartingStep(name)
	}
	title := locales.TeleportTitle(name)
	ui.Column(c.Key("teleport")).Absolute().Top(0).Left(0).Right(0).Bottom(0).Justify(ui.Center).AlignItems(ui.Center).Gap(8).
		Draw(func(pt *ui.Painter, r ui.Rect) { paintFrost(pt, r, 16, 0, k.panelGlass, k.panel) }).Label(title).Children(func() {
		ui.Text(c, title).FontSize(fontTitle).FontWeight(600).TextColor(k.text)
		ui.Text(c, step).FontSize(fontCallout).TextColor(k.textMuted)
		// A cancel stops the target before it starts the session.
		if ui.Button(c.Key("cancel"), locales.TeleportCancel()).Clicked() {
			run.cancel()
		}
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
	hosts, why := a.teleportTargets(ps[0])
	if i := slices.Index(hosts, h); i >= 0 {
		return why[i]
	}
	return locales.HostsNotConnectedTo(a.hostName(h))
}

// teleportConfirm asks before a tab dropped on another host's place
// teleports there, or tells why it cannot.
func (a *App) teleportConfirm(c *ui.Context, k *colors) {
	ask := &a.teleportAsk
	if !ask.open || !slices.Contains(a.tabs, ask.tab) || ask.host != nil && !slices.Contains(a.hosts, ask.host) {
		*ask = teleportAsk{}
		return
	}
	name, _ := ask.tab.label()
	title := locales.TeleportAskTitle(name, a.hostName(ask.host))
	reason := a.tabTeleportBlocked(ask.tab, ask.host)
	ui.DialogBase(c, &ask.open, func(backdrop, panel ui.Element) {
		dialogEnter(c, backdrop, panel)
		backdrop.Background(k.backdrop)
		dialogPanel(panel, k, 380).Role(ui.RoleDialog).Label(title)
		ui.Column(c).Gap(10).Children(func() {
			ui.Text(c, title).FontSize(fontTitle).FontWeight(700).TextColor(k.text)
			body := reason
			if body == "" {
				body = locales.TeleportAskBody(a.hostName(ask.host))
			}
			ui.Text(c, body).FontSize(fontBody).TextColor(k.textMuted).LineHeight(1.35)
			ui.Row(c).Gap(8).Justify(ui.End).Margin(8, 0, 0, 0).Children(func() {
				if ui.Button(c, locales.TeleportCancel()).Clicked() {
					ask.open = false
				}
				if reason == "" && ui.PrimaryButton(c, locales.TeleportAskConfirm()).Clicked() {
					// The tab comes to the front, so that its overlay
					// shows the step and its Cancel.
					t, p, h := ask.tab, ask.tab.allPanes()[0], ask.host
					ask.open = false
					a.later(c, func() {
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
