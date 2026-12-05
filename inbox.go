package main

import (
	"cmp"
	"fmt"
	"slices"
	"time"

	"github.com/egoist/mygo/ui"

	"gorex/internal/rex"
	"gorex/locales"
)

// inboxActionableStates are the program states that count toward the Inbox
// badge and appear in the active queue, in urgency order.
var inboxActionableStates = []string{"blocked", "error", "done"}

// inboxItem is one program status entry shown in the desktop Inbox.
type inboxItem struct {
	id        string
	state     string
	status    *rex.ProgramStatus
	prog      program
	scheduled bool
	heading   string
	detail    string
	hostName  string
	updated   time.Time
	target    needy
}

// inboxGroup is one actionable state's items in the Inbox.
type inboxGroup struct {
	state string
	items []inboxItem
}

// inboxSummary holds the counts shown by the Inbox badge and header.
type inboxSummary struct {
	attentionCount int
	hasError       bool
	workingCount   int
}

func isInboxState(state string) bool {
	return state == "blocked" || state == "error" || state == "done" || state == "working"
}

func isInboxActionable(state string) bool {
	return state == "blocked" || state == "error" || state == "done"
}

// inboxBadgeText formats count for the Inbox button's capsule badge: empty for
// 0, capped at "99+".
func inboxBadgeText(count int) string {
	if count <= 0 {
		return ""
	}
	if count > 99 {
		return "99+"
	}
	return fmt.Sprint(count)
}

// summarizeInbox counts actionable items, whether any failed, and background
// working items.
func summarizeInbox(items []inboxItem) inboxSummary {
	var sum inboxSummary
	for _, it := range items {
		switch {
		case it.state == "working":
			sum.workingCount++
		case isInboxActionable(it.state):
			sum.attentionCount++
			if it.state == "error" {
				sum.hasError = true
			}
		}
	}
	return sum
}

// groupInbox splits items into non-empty actionable groups (blocked, error,
// done) and background working items, each sorted newest Updated first.
func groupInbox(items []inboxItem) (attention []inboxGroup, working []inboxItem) {
	byState := make(map[string][]inboxItem, len(inboxActionableStates))
	for _, it := range items {
		if it.state == "working" {
			working = append(working, it)
		} else if isInboxActionable(it.state) {
			byState[it.state] = append(byState[it.state], it)
		}
	}
	newestFirst := func(x, y inboxItem) int {
		return y.updated.Compare(x.updated)
	}
	for _, state := range inboxActionableStates {
		group := byState[state]
		if len(group) == 0 {
			continue
		}
		slices.SortStableFunc(group, newestFirst)
		attention = append(attention, inboxGroup{state: state, items: group})
	}
	slices.SortStableFunc(working, newestFirst)
	return attention, working
}

// inboxItems collects active program status items across all open windows and
// hidden workspaces on this machine and connected remote hosts.
func (a *App) inboxItems() []inboxItem {
	apps := slices.Clone(a.peers())
	slices.SortFunc(apps, func(x, y *App) int { return x.slot - y.slot })
	var out []inboxItem
	for _, o := range apps {
		for _, t := range o.tabs {
			for _, p := range t.allPanes() {
				s := p.status()
				if s == nil || !isInboxState(s.State) {
					continue
				}
				name, dir := p.label()
				detail := cmp.Or(s.Message(), s.Title, dir)
				if detail == name {
					detail = ""
				}
				out = append(out, inboxItem{
					id:        fmt.Sprintf("pane:%d:%s:%s", p.ID, hostKey(p.host), p.SID),
					state:     s.State,
					status:    s,
					prog:      p.program(),
					scheduled: sessionScheduled(p.info),
					heading:   name,
					detail:    detail,
					hostName:  a.hostName(p.host),
					updated:   s.Updated,
					target:    needy{app: o, tab: t, pane: p, rank: rex.StatusRank(s.State)},
				})
			}
		}
	}
	if a.st == nil {
		return out
	}
	for _, w := range a.st.workspaces {
		if w.app != nil {
			continue
		}
		a.st.eachHost(func(h *hostConn) {
			infos, id, ok := a.st.listOf(h)
			if !ok {
				return
			}
			a.st.visitSIDs(w, id, func(sid string) {
				info := infos[sid]
				s := rex.MostUrgent(info.Statuses, a.st.seenOf(sid, info))
				if s == nil || !isInboxState(s.State) {
					return
				}
				p := &Pane{SID: sid, info: info, host: h}
				name, dir := p.label()
				detail := cmp.Or(s.Message(), s.Title, dir)
				if detail == name {
					detail = ""
				}
				out = append(out, inboxItem{
					id:        fmt.Sprintf("hidden:%s:%s:%s", hostKey(h), w.ID, sid),
					state:     s.State,
					status:    s,
					prog:      p.program(),
					scheduled: sessionScheduled(info),
					heading:   name,
					detail:    detail,
					hostName:  a.hostName(h),
					updated:   s.Updated,
					target:    needy{ws: w, sid: sid, host: h, rank: rex.StatusRank(s.State)},
				})
			})
		})
	}
	return out
}

// toggleInbox toggles the Inbox in the sidebar when visible, or the Inbox
// popover when using a horizontal tab bar or hidden sidebar.
func (a *App) toggleInbox() {
	if isSidebarPlacement(tabPlacement()) && !prefs.SidebarHidden {
		a.inboxMode = !a.inboxMode
		a.inboxOpen = false
		return
	}
	a.inboxOpen = !a.inboxOpen
}

// inboxBadgeColors returns the background and contrasting text ink for an Inbox
// count badge: danger when any item failed, else attention, with foreground
// derived from the fill via inkOnFill so themes with darker or lighter
// semantic colors stay readable.
func inboxBadgeColors(k *colors, hasError bool) (bg, fg ui.Color) {
	bg = k.attention
	if hasError {
		bg = k.danger
	}
	return bg, inkOnFill(bg)
}

// inboxButton renders the badged Inbox toggle button, scanning items on demand.
func (a *App) inboxButton(c *ui.Context, k *colors, popover bool) {
	items := a.inboxItems()
	a.inboxButtonWith(c, k, popover, items, summarizeInbox(items))
}

// inboxButtonWith renders the badged Inbox toggle button using precomputed
// items and summary. When popover is false it toggles sidebar Inbox mode and
// clears any lingering popover state; when popover is true it opens the Inbox
// popover.
func (a *App) inboxButtonWith(c *ui.Context, k *colors, popover bool, items []inboxItem, sum inboxSummary) {
	if !popover && a.inboxOpen {
		a.inboxOpen = false
	}
	active := a.inboxMode
	if popover {
		active = a.inboxOpen
	}
	label := locales.InboxTitle()
	if !popover && active {
		label = locales.InboxShowAllTabs()
	}
	badge := inboxBadgeText(sum.attentionCount)
	b := iconButtonWith(c, k, "inbox", label, 30, 16, active, func() {
		if badge == "" {
			return
		}
		bg, fg := inboxBadgeColors(k, sum.hasError)
		ui.Row(c).Absolute().Top(0).Right(0).Height(14).MinWidth(14).Padding(0, 4).
			Radius(k.capsule(14)).Background(bg).AlignItems(ui.Center).Justify(ui.Center).Children(func() {
			ui.Text(c, badge).FontSize(fontCaption).FontWeight(700).TextColor(fg).SingleLine()
		})
	}).Tooltip(tip(label, &cmdInbox))
	if b.Clicked() {
		if popover {
			a.inboxOpen = !a.inboxOpen
		} else {
			a.inboxMode = !a.inboxMode
		}
	}
	if popover {
		a.inboxPopover(c, k, b, items, sum)
	}
}

// inboxSurface selects how Inbox rows and shelf headers paint active and hover
// faces: sidebar rows use the sidebar's theme-aware tab faces, while popover
// rows stay on glassPanel's flat hover fill without pulling sidebar surface
// helpers into the glass call graph.
type inboxSurface struct {
	closePopover bool
	active       func(ui.Element, *colors) *colors
	hover        func(ui.Element, *colors) *colors
}

var sidebarInboxSurface = inboxSurface{
	active: func(e ui.Element, k *colors) *colors {
		paintFace(e, k, roleTabActiveBackground, k.tabActive)
		return surface(k, roleTabActiveBackground).on(k)
	},
	hover: func(e ui.Element, k *colors) *colors {
		paintFace(e, k, roleTabHoverBackground, hoverFace(k))
		return sidebarHoverColors(k)
	},
}

var popoverInboxSurface = inboxSurface{
	closePopover: true,
	hover: func(e ui.Element, k *colors) *colors {
		e.Background(k.hover)
		return k
	},
}

// inboxPopover opens the Inbox list as a glass popover anchored to anchor.
func (a *App) inboxPopover(c *ui.Context, k *colors, anchor ui.Element, items []inboxItem, sum inboxSummary) {
	popoverBase(c, anchor, &a.inboxOpen, func(panel ui.Element, _ bool) {
		k := k.window()
		_, winH := c.Size()
		room := winH - 24
		if r := anchor.Bounds(); r.H > 0 {
			room = min(room, max(r.Y, winH-r.Y-r.H)-16)
		}
		popoverShadow(glassPanel(panel.Margin(8, 0, 0, 0).MaxHeight(room).Width(340).Padding(14).Radius(k.radius(radiusXL)), k).Border(k.borderW(), k.panelBorder), k)
		ui.Scroll(c).MinHeight(0).Children(func() {
			a.inboxList(c, k, items, sum, popoverInboxSurface)
		})
	})
}

func (a *App) inboxSectionCollapsed(state string) bool {
	return a.inboxCollapsed != nil && a.inboxCollapsed[state]
}

func (a *App) toggleInboxSection(state string) {
	if a.inboxCollapsed == nil {
		a.inboxCollapsed = map[string]bool{}
	}
	a.inboxCollapsed[state] = !a.inboxCollapsed[state]
}

// inboxStatusLabel returns the compact semantic status label and color for the
// top-right slot of an Inbox row, matching T3 Code's thread status pills.
func inboxStatusLabel(k *colors, s *rex.ProgramStatus) (string, ui.Color) {
	if s == nil {
		return "", ui.Color{}
	}
	switch s.State {
	case "blocked":
		return locales.StatusBlocked(), k.attention
	case "error":
		return locales.StatusError(), k.danger
	}
	return "", ui.Color{}
}

// inboxShelfHeader renders a quiet collapsible shelf header (T3 Code style):
// muted label, hairline rule, trailing count, and disclosure chevron.
func (a *App) inboxShelfHeader(c *ui.Context, k *colors, key, title string, count int, surf inboxSurface) bool {
	collapsed := a.inboxSectionCollapsed(key)
	hdr := ui.Row(c.Key("inbox-sec-"+key)).Height(28).Padding(0, 8).Gap(6).Radius(k.radius(radiusS)).
		AlignItems(ui.Center).Cursor(ui.CursorPointer).Role(ui.RoleDisclosure).Expanded(!collapsed).Label(title)
	hk := k
	if hdr.Hovered() && surf.hover != nil {
		hk = surf.hover(hdr, k)
	}
	if motion(c) != nil {
		hdr.Transition(hoverFade)
	}
	hdr.Children(func() {
		ui.Text(c, title).FontSize(fontCaption).FontWeight(500).TextColor(hk.textMuted).SingleLine()
		ui.Box(c).Height(1).Grow(1).MinWidth(8).Background(hk.panelBorder.Alpha(0.7))
		ui.Text(c, fmt.Sprint(count)).FontSize(fontCaption).TextColor(hk.textMuted).SingleLine()
		chev := "chevron-down"
		if collapsed {
			chev = "chevron-right"
		}
		glyphIcon(c, chev, 12, hk.textMuted).Shrink(0)
	})
	if hdr.Clicked() {
		a.toggleInboxSection(key)
	}
	return collapsed
}

// inboxList renders the desktop Inbox in a calm, flat two-tier layout inspired
// by T3 Code's inbox sidebar: a flat active queue of actionable items (blocked,
// error, unseen done) at the top, followed by collapsible Working and Away
// shelves below.
func (a *App) inboxList(c *ui.Context, k *colors, items []inboxItem, sum inboxSummary, surf inboxSurface) {
	attention, working := groupInbox(items)
	away := a.awayHosts()
	multiHost := len(a.hosts) > 0

	var actionable []inboxItem
	for _, g := range attention {
		actionable = append(actionable, g.items...)
	}

	ui.Column(c).Gap(4).Children(func() {
		// Quiet header row with title and muted count.
		ui.Row(c).Height(24).Padding(0, 8).Gap(6).AlignItems(ui.Center).Children(func() {
			ui.Text(c, locales.InboxTitle()).FontSize(fontCaption).FontWeight(600).TextColor(k.textMuted).SingleLine()
			if sum.attentionCount > 0 {
				ui.Text(c, fmt.Sprint(sum.attentionCount)).FontSize(fontCaption).TextColor(k.textMuted).SingleLine()
			}
			ui.Spacer(c)
		})

		if len(actionable) == 0 && len(working) == 0 && len(away) == 0 {
			ui.Column(c).Padding(24, 12).Gap(8).AlignItems(ui.Center).Children(func() {
				glyphIcon(c, "circle-check", 20, k.textMuted)
				ui.Text(c, locales.NeedsNothing()).FontSize(fontSubhead).FontWeight(500).TextColor(k.textMuted).SingleLine()
			})
			return
		}

		if len(actionable) == 0 && len(working) > 0 {
			ui.Row(c).Padding(6, 8).Gap(6).AlignItems(ui.Center).Children(func() {
				glyphIcon(c, "circle-check", 14, k.textMuted).Shrink(0)
				ui.Text(c, locales.NeedsNothing()).FontSize(fontSubhead).TextColor(k.textMuted).SingleLine().Ellipsis("…").Grow(1).MinWidth(0)
			})
		}

		if len(actionable) > 0 {
			ui.Column(c).Gap(2).Children(func() {
				for _, it := range actionable {
					a.inboxRow(c, k, it, multiHost, false, surf)
				}
			})
		}

		if len(working) > 0 {
			ui.Column(c).Margin(6, 0, 0, 0).Gap(2).Children(func() {
				if !a.inboxShelfHeader(c, k, "working", locales.StatusWorking(), len(working), surf) {
					for _, it := range working {
						a.inboxRow(c, k, it, multiHost, true, surf)
					}
				}
			})
		}

		if len(away) > 0 {
			ui.Column(c).Margin(6, 0, 0, 0).Gap(2).Children(func() {
				if !a.inboxShelfHeader(c, k, "away", locales.InboxAwayHosts(), len(away), surf) {
					for _, h := range away {
						status, _, _ := hostStatus(h)
						ui.Row(c.Key("inbox-away-"+h.ID)).Height(28).Padding(0, 8).Gap(8).AlignItems(ui.Center).Children(func() {
							glyphIcon(c, h.remoteGlyph(), 13, k.textMuted).Shrink(0)
							ui.Text(c, a.hostName(h)).FontSize(fontFootnote).TextColor(k.textMuted).SingleLine().Ellipsis("…").Grow(1).MinWidth(0)
							ui.Text(c, status).FontSize(fontCaption).TextColor(k.textMuted).SingleLine().Shrink(0)
						})
					}
				}
			})
		}
	})
}

func (a *App) inboxRow(c *ui.Context, k *colors, it inboxItem, multiHost, quiet bool, surf inboxSurface) {
	active := !surf.closePopover && it.target.app == a && it.target.tab != nil && it.target.tab == a.tab() &&
		(it.target.pane == nil || it.target.pane == it.target.tab.Focus)
	row := ui.Column(c.Key("inbox-row-"+it.id)).Padding(6, 8).Gap(2).Radius(k.radius(radiusM)).
		Cursor(ui.CursorPointer).Role(ui.RoleButton).Label(it.heading)
	ck := k
	if active && surf.active != nil {
		ck = surf.active(row, k)
	} else if !active && row.Hovered() && surf.hover != nil {
		ck = surf.hover(row, k)
	}
	if motion(c) != nil {
		row.Transition(hoverFade)
	}

	m := tileStill
	if motion(c) != nil && !c.WindowHidden() {
		m = tileMotionForState(it.state)
	}
	done := it.state == "done"
	var age string
	if !it.updated.IsZero() {
		text, next := ago(it.updated, c.Now())
		c.After(next)
		age = text
	}
	statusText, statusCol := inboxStatusLabel(ck, it.status)
	line1HasStatus := statusText != "" || it.state == "working"

	subLeft := it.detail
	if multiHost && it.hostName != "" {
		if subLeft != "" {
			subLeft = it.hostName + " · " + subLeft
		} else {
			subLeft = it.hostName
		}
	}
	subRight := ""
	if line1HasStatus {
		subRight = age
	}
	hasLine2 := subLeft != "" || subRight != ""

	row.Children(func() {
		// Line 1: program tile + title + right-aligned status pill / working dots / relative time.
		ui.Row(c).Height(20).Gap(8).AlignItems(ui.Center).Children(func() {
			tile := ui.Box(c).Size(tileSlot, tileH+4).Shrink(0)
			tile.Draw(func(p *ui.Painter, r ui.Rect) {
				fr := ui.Rect{X: r.X + 1, Y: r.Y + 2, W: tileW, H: tileH}
				paintFront := func() {
					drawTile(p, ck, fr, it.prog, true)
					if it.scheduled {
						drawScheduleTileMark(p, fr, ck)
					} else if done {
						drawDoneDotOffset(p, fr, ck, 0)
					}
				}
				if m == tileStill {
					paintFront()
				} else {
					p.AnimationFrameRate(ambientFPS(30))
					dy, sx, sy := tileBounceAt(m, p.Now())
					p.Transform(ui.Scaling(sx, sy).Then(ui.Translation(0, dy)), fr.X+fr.W/2, fr.Y+fr.H, paintFront)
				}
			})
			headCol := ck.text
			headWeight := 500
			if quiet && !active {
				headCol = ck.textMuted
				headWeight = 400
			}
			ui.Text(c, it.heading).FontSize(fontBody).FontWeight(headWeight).TextColor(headCol).SingleLine().Ellipsis("…").Grow(1).MinWidth(0)
			switch {
			case it.state == "working":
				workingDots(c, ck.accent).Tooltip(statusTip(it.status))
			case statusText != "":
				ui.Text(c, statusText).FontSize(fontCaption).FontWeight(500).TextColor(statusCol).SingleLine().Shrink(0)
			case age != "":
				ui.Text(c, age).FontSize(fontCaption).TextColor(ck.textMuted).SingleLine().Shrink(0)
			}
		})
		// Line 2: subtle subtitle/detail + right-aligned relative time, aligned under title.
		if hasLine2 {
			ui.Row(c).Height(16).Padding(0, 0, 0, tileSlot+8).Gap(8).AlignItems(ui.Center).Children(func() {
				if subLeft != "" {
					ui.Text(c, subLeft).FontSize(fontFootnote).TextColor(ck.textMuted).SingleLine().Ellipsis("…").Grow(1).MinWidth(0)
				} else {
					ui.Spacer(c)
				}
				if subRight != "" {
					ui.Text(c, subRight).FontSize(fontCaption).TextColor(ck.textMuted).SingleLine().Shrink(0)
				}
			})
		}
	})
	if row.Clicked() {
		target := it.target
		closePopover := surf.closePopover
		a.later(c, func() {
			if closePopover {
				a.inboxOpen = false
			}
			if a.focusNeedy(target) != nil {
				a.syncBadge()
			}
		})
	}
}
