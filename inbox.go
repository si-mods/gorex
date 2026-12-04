package main

import (
	"cmp"
	"fmt"
	"slices"
	"time"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"gorex/internal/rex"
	"gorex/locales"
)

// inboxActionableStates are the program states that count toward the Inbox
// badge and appear in the active queue, in urgency order.
var inboxActionableStates = []string{"blocked", "error", "done"}

// inboxItem is one program status entry shown in the desktop Inbox.
type inboxItem struct {
	id       string
	state    string
	status   *rex.ProgramStatus
	prog     program
	heading  string
	detail   string
	hostName string
	updated  time.Time
	target   needy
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
					id:       fmt.Sprintf("pane:%d:%s:%s", p.ID, hostKey(p.host), p.SID),
					state:    s.State,
					status:   s,
					prog:     p.program(),
					heading:  name,
					detail:   detail,
					hostName: a.hostName(p.host),
					updated:  s.Updated,
					target:   needy{app: o, tab: t, pane: p, rank: rex.StatusRank(s.State)},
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
					id:       fmt.Sprintf("hidden:%s:%s:%s", hostKey(h), w.ID, sid),
					state:    s.State,
					status:   s,
					prog:     p.program(),
					heading:  name,
					detail:   detail,
					hostName: a.hostName(h),
					updated:  s.Updated,
					target:   needy{ws: w, sid: sid, host: h, rank: rex.StatusRank(s.State)},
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
func inboxBadgeColors(k *colors, hasError bool) (bg, fg style.Color) {
	bg = k.attention
	if hasError {
		bg = k.danger
	}
	return bg, inkOnFill(bg)
}

// inboxButton renders the badged Inbox toggle button, scanning items on demand.
func (a *App) inboxButton(k *colors, popover bool) {
	items := a.inboxItems()
	a.inboxButtonWith(k, popover, items, summarizeInbox(items))
}

// inboxButtonWith renders the badged Inbox toggle button using precomputed
// items and summary. When popover is false it toggles sidebar Inbox mode and
// clears any lingering popover state; when popover is true it opens the Inbox
// popover.
func (a *App) inboxButtonWith(k *colors, popover bool, items []inboxItem, sum inboxSummary) {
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
	b := iconButtonWith(k, "inbox", label, 30, 16, active, func() {
		if badge == "" {
			return
		}
		bg, fg := inboxBadgeColors(k, sum.hasError)
		// TODO(mygo 1.0): .Radius(k.capsule(14)) became a field of a ui.Style made once, as the view runs once: if it changes, give Style a function, .Style(func() ui.Style { return ui.Style{…} }), reading signals
		// TODO(mygo 1.0): .Background(bg) became a field of a ui.Style made once, as the view runs once: if it changes, give Style a function, .Style(func() ui.Style { return ui.Style{…} }), reading signals
		ui.Row().Style(ui.Style{Position: style.Absolute, Top: style.Px(0), Right: style.Px(0), Height: 14, MinWidth: 14, Padding: style.Pad(0, 4), Radius: k.capsule(14), Background: bg, Align: style.Center, Justify: style.Center}).Children(func() {
			// TODO(mygo 1.0): .TextColor(fg) became a field of a ui.Style made once, as the view runs once: if it changes, give Style a function, .Style(func() ui.Style { return ui.Style{…} }), reading signals
			ui.Text(badge).Style(ui.Style{FontSize: fontCaption, FontWeight: 700, TextColor: fg, MaxLines: 1})
		})
	}).Tooltip(tip(label, &cmdInbox))
	// TODO(mygo 1.0): this handler changes a.inboxOpen, a.inboxMode, which the view now reads once: keep it in a signal (ui.NewSignal) and give the elements showing it the signal or a function
	b.OnClick(func() {
		if popover {
			a.inboxOpen = !a.inboxOpen
		} else {
			a.inboxMode = !a.inboxMode
		}
	})
	if popover {
		a.inboxPopover(k, b, items, sum)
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
func (a *App) inboxPopover(k *colors, anchor ui.Element, items []inboxItem, sum inboxSummary) {
	c := ui.Current()
	popoverBase(anchor, &a.inboxOpen, func(panel ui.Element, _ bool) {
		k := k.window()
		// TODO(mygo 1.0): c.Size() returns a ui.Reader[ui.Size] (.Get().Width, .Get().Height) in 1.0: read it with Get in a binding to follow it
		_, winH := c.Size()
		room := winH - 24
		if r := anchor.Bounds(); r.H > 0 {
			room = min(room, max(r.Y, winH-r.Y-r.H)-16)
		}
		// TODO(mygo 1.0): .Border(k.borderW()) became a field of a ui.Style made once, as the view runs once: if it changes, give Style a function, .Style(func() ui.Style { return ui.Style{…} }), reading signals
		popoverShadow(glassPanel(panel.Margin(8, 0, 0, 0).MaxHeight(room).Width(340).Padding(14).Radius(k.radius(radiusXL)), k).Style(ui.Style{BorderWidth: k.borderW(), BorderColor: k.panelBorder}), k)
		ui.ScrollView().Style(ui.Style{MinHeight: style.Px(0)}).Children(func() {
			a.inboxList(k, items, sum, popoverInboxSurface)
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
func inboxStatusLabel(k *colors, s *rex.ProgramStatus) (string, style.Color) {
	if s == nil {
		return "", style.Color{}
	}
	switch s.State {
	case "blocked":
		return locales.StatusBlocked(), k.attention
	case "error":
		return locales.StatusError(), k.danger
	}
	return "", style.Color{}
}

// inboxShelfHeader renders a quiet collapsible shelf header (T3 Code style):
// muted label, hairline rule, trailing count, and disclosure chevron.
func (a *App) inboxShelfHeader(k *colors, key, title string, count int, surf inboxSurface) bool {
	collapsed := a.inboxSectionCollapsed(key)
	// TODO(mygo 1.0): .Radius(k.radius(radiusS)) became a field of a ui.Style made once, as the view runs once: if it changes, give Style a function, .Style(func() ui.Style { return ui.Style{…} }), reading signals
	hdr := ui.Row().Key("inbox-sec-" + key).Style(ui.Style{Height: 28, Padding: style.Pad(0, 8), Gap: 6, Radius: k.radius(radiusS), Align: style.Center, Cursor: style.CursorPointer}).Role(ui.RoleDisclosure).Expanded(!collapsed).Label(title)
	hk := k
	// TODO(mygo 1.0): Hovered() is gone: style the hover with Style's Hover, or follow it with .OnHover(func(in bool) { … })
	if hdr.Hovered() && surf.hover != nil {
		hk = surf.hover(hdr, k)
	}
	if motion() != nil {
		// TODO(mygo 1.0): transitions are Style's Transition (a *ui.Transition), Enter and Exit in 1.0
		hdr.Transition(hoverFade)
	}
	hdr.Children(func() {
		// TODO(mygo 1.0): .TextColor(hk.textMuted) became a field of a ui.Style made once, as the view runs once: if it changes, give Style a function, .Style(func() ui.Style { return ui.Style{…} }), reading signals
		ui.Text(title).Style(ui.Style{FontSize: fontCaption, FontWeight: 500, TextColor: hk.textMuted, MaxLines: 1})
		// TODO(mygo 1.0): .Background(hk.panelBorder.Alpha(0.7)) became a field of a ui.Style made once, as the view runs once: if it changes, give Style a function, .Style(func() ui.Style { return ui.Style{…} }), reading signals
		ui.Box().Style(ui.Style{Height: 1, Grow: 1, MinWidth: 8, Background: hk.panelBorder.Alpha(0.7)})
		// TODO(mygo 1.0): .TextColor(hk.textMuted) became a field of a ui.Style made once, as the view runs once: if it changes, give Style a function, .Style(func() ui.Style { return ui.Style{…} }), reading signals
		ui.Text(fmt.Sprint(count)).Style(ui.Style{FontSize: fontCaption, TextColor: hk.textMuted, MaxLines: 1})
		chev := "chevron-down"
		if collapsed {
			chev = "chevron-right"
		}
		glyphIcon(chev, 12, hk.textMuted).Style(ui.Style{NoShrink: true})
	})
	hdr.OnClick(func() {
		a.toggleInboxSection(key)
	})
	return collapsed
}

// inboxList renders the desktop Inbox in a calm, flat two-tier layout inspired
// by T3 Code's inbox sidebar: a flat active queue of actionable items (blocked,
// error, unseen done) at the top, followed by collapsible Working and Away
// shelves below.
func (a *App) inboxList(k *colors, items []inboxItem, sum inboxSummary, surf inboxSurface) {
	attention, working := groupInbox(items)
	away := a.awayHosts()
	multiHost := len(a.hosts) > 0

	var actionable []inboxItem
	for _, g := range attention {
		actionable = append(actionable, g.items...)
	}

	ui.Column().Style(ui.Style{Gap: 4}).Children(func() {
		// Quiet header row with title and muted count.
		ui.Row().Style(ui.Style{Height: 24, Padding: style.Pad(0, 8), Gap: 6, Align: style.Center}).Children(func() {
			// TODO(mygo 1.0): .TextColor(k.textMuted) became a field of a ui.Style made once, as the view runs once: if it changes, give Style a function, .Style(func() ui.Style { return ui.Style{…} }), reading signals
			ui.Text(locales.InboxTitle()).Style(ui.Style{FontSize: fontCaption, FontWeight: 600, TextColor: k.textMuted, MaxLines: 1})
			// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
			if sum.attentionCount > 0 {
				// TODO(mygo 1.0): .TextColor(k.textMuted) became a field of a ui.Style made once, as the view runs once: if it changes, give Style a function, .Style(func() ui.Style { return ui.Style{…} }), reading signals
				ui.Text(fmt.Sprint(sum.attentionCount)).Style(ui.Style{FontSize: fontCaption, TextColor: k.textMuted, MaxLines: 1})
			}
			ui.Spacer()
		})

		// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		if len(actionable) == 0 && len(working) == 0 && len(away) == 0 {
			ui.Column().Style(ui.Style{Padding: style.Pad(24, 12), Gap: 8, Align: style.Center}).Children(func() {
				glyphIcon("circle-check", 20, k.textMuted)
				// TODO(mygo 1.0): .TextColor(k.textMuted) became a field of a ui.Style made once, as the view runs once: if it changes, give Style a function, .Style(func() ui.Style { return ui.Style{…} }), reading signals
				ui.Text(locales.NeedsNothing()).Style(ui.Style{FontSize: fontSubhead, FontWeight: 500, TextColor: k.textMuted, MaxLines: 1})
			})
			return
		}

		// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		if len(actionable) == 0 && len(working) > 0 {
			ui.Row().Style(ui.Style{Padding: style.Pad(6, 8), Gap: 6, Align: style.Center}).Children(func() {
				glyphIcon("circle-check", 14, k.textMuted).Style(ui.Style{NoShrink: true})
				// TODO(mygo 1.0): .TextColor(k.textMuted) became a field of a ui.Style made once, as the view runs once: if it changes, give Style a function, .Style(func() ui.Style { return ui.Style{…} }), reading signals
				ui.Text(locales.NeedsNothing()).Style(ui.Style{FontSize: fontSubhead, TextColor: k.textMuted, MaxLines: 1, Ellipsis: "…", Grow: 1, MinWidth: style.Px(0)})
			})
		}

		// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		if len(actionable) > 0 {
			ui.Column().Style(ui.Style{Gap: 2}).Children(func() {
				for _, it := range actionable {
					a.inboxRow(k, it, multiHost, false, surf)
				}
			})
		}

		// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		if len(working) > 0 {
			ui.Column().Style(ui.Style{Margin: style.Pad(6, 0, 0, 0), Gap: 2}).Children(func() {
				if !a.inboxShelfHeader(k, "working", locales.StatusWorking(), len(working), surf) {
					for _, it := range working {
						a.inboxRow(k, it, multiHost, true, surf)
					}
				}
			})
		}

		// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		if len(away) > 0 {
			ui.Column().Style(ui.Style{Margin: style.Pad(6, 0, 0, 0), Gap: 2}).Children(func() {
				if !a.inboxShelfHeader(k, "away", locales.InboxAwayHosts(), len(away), surf) {
					for _, h := range away {
						status, _, _ := hostStatus(h)
						ui.Row().Key("inbox-away-" + h.ID).Style(ui.Style{Height: 28, Padding: style.Pad(0, 8), Gap: 8, Align: style.Center}).Children(func() {
							glyphIcon(h.remoteGlyph(), 13, k.textMuted).Style(ui.Style{NoShrink: true})
							// TODO(mygo 1.0): .TextColor(k.textMuted) became a field of a ui.Style made once, as the view runs once: if it changes, give Style a function, .Style(func() ui.Style { return ui.Style{…} }), reading signals
							ui.Text(a.hostName(h)).Style(ui.Style{FontSize: fontFootnote, TextColor: k.textMuted, MaxLines: 1, Ellipsis: "…", Grow: 1, MinWidth: style.Px(0)})
							// TODO(mygo 1.0): .TextColor(k.textMuted) became a field of a ui.Style made once, as the view runs once: if it changes, give Style a function, .Style(func() ui.Style { return ui.Style{…} }), reading signals
							ui.Text(status).Style(ui.Style{FontSize: fontCaption, TextColor: k.textMuted, MaxLines: 1, NoShrink: true})
						})
					}
				}
			})
		}
	})
}

func (a *App) inboxRow(k *colors, it inboxItem, multiHost, quiet bool, surf inboxSurface) {
	c := ui.Current()
	active := !surf.closePopover && it.target.app == a && it.target.tab != nil && it.target.tab == a.tab() &&
		(it.target.pane == nil || it.target.pane == it.target.tab.Focus)
	// TODO(mygo 1.0): .Radius(k.radius(radiusM)) became a field of a ui.Style made once, as the view runs once: if it changes, give Style a function, .Style(func() ui.Style { return ui.Style{…} }), reading signals
	row := ui.Column().Key("inbox-row-" + it.id).Style(ui.Style{Padding: style.Pad(6, 8), Gap: 2, Radius: k.radius(radiusM), Cursor: style.CursorPointer}).Role(ui.RoleButton).Label(it.heading)
	ck := k
	// TODO(mygo 1.0): Hovered() is gone: style the hover with Style's Hover, or follow it with .OnHover(func(in bool) { … })
	if active && surf.active != nil {
		ck = surf.active(row, k)
	} else if !active && row.Hovered() && surf.hover != nil {
		ck = surf.hover(row, k)
	}
	if motion() != nil {
		// TODO(mygo 1.0): transitions are Style's Transition (a *ui.Transition), Enter and Exit in 1.0
		row.Transition(hoverFade)
	}

	// TODO(mygo 1.0): c.WindowHidden() returns a ui.Reader[bool] in 1.0: read it with Get in a binding to follow it
	bounces := motion() != nil && !c.WindowHidden() && (it.state == "blocked" || it.state == "error")
	done := it.state == "done"
	var age string
	if !it.updated.IsZero() {
		text, next := ago(it.updated, c.Now())
		// TODO(mygo 1.0): c.After(d) asked for a frame later; c.After(d, fn) runs fn then (returning a cancel func): change state in fn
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
		ui.Row().Style(ui.Style{Height: 20, Gap: 8, Align: style.Center}).Children(func() {
			tile := ui.Box().Style(ui.Style{Width: style.Px(tileSlot), Height: style.Px(tileH + 4), NoShrink: true})
			tile.Draw(func(p *ui.Painter, r ui.Rect) {
				fr := ui.Rect{X: r.X + 1, Y: r.Y + 2, W: tileW, H: tileH}
				paintFront := func() {
					drawTile(p, ck, fr, it.prog, true)
					if done {
						drawDoneDotOffset(p, fr, ck, 0)
					}
				}
				// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
				if !bounces {
					paintFront()
				} else {
					p.AnimationFrameRate(ambientFPS(30))
					dy, sx, sy := tileBounceAt(tileAttention, p.Now())
					p.Transform(ui.Scaling(sx, sy).Then(ui.Translation(0, dy)).Around(fr.X+fr.W/2, fr.Y+fr.H), paintFront)
				}
			})
			headCol := ck.text
			headWeight := 500
			if quiet && !active {
				headCol = ck.textMuted
				headWeight = 400
			}
			// TODO(mygo 1.0): .TextColor(headCol) became a field of a ui.Style made once, as the view runs once: if it changes, give Style a function, .Style(func() ui.Style { return ui.Style{…} }), reading signals
			ui.Text(it.heading).Style(ui.Style{FontSize: fontBody, FontWeight: style.Weight(headWeight), TextColor: headCol, MaxLines: 1, Ellipsis: "…", Grow: 1, MinWidth: style.Px(0)})
			// TODO(mygo 1.0): this switch runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
			switch {
			case it.state == "working":
				workingDots(ck.accent).Tooltip(statusTip(it.status))
			case statusText != "":
				// TODO(mygo 1.0): .TextColor(statusCol) became a field of a ui.Style made once, as the view runs once: if it changes, give Style a function, .Style(func() ui.Style { return ui.Style{…} }), reading signals
				ui.Text(statusText).Style(ui.Style{FontSize: fontCaption, FontWeight: 500, TextColor: statusCol, MaxLines: 1, NoShrink: true})
			case age != "":
				// TODO(mygo 1.0): .TextColor(ck.textMuted) became a field of a ui.Style made once, as the view runs once: if it changes, give Style a function, .Style(func() ui.Style { return ui.Style{…} }), reading signals
				ui.Text(age).Style(ui.Style{FontSize: fontCaption, TextColor: ck.textMuted, MaxLines: 1, NoShrink: true})
			}
		})
		// Line 2: subtle subtitle/detail + right-aligned relative time, aligned under title.
		// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		if hasLine2 {
			ui.Row().Style(ui.Style{Height: 16, Padding: style.Pad(0, 0, 0, tileSlot+8), Gap: 8, Align: style.Center}).Children(func() {
				if subLeft != "" {
					// TODO(mygo 1.0): .TextColor(ck.textMuted) became a field of a ui.Style made once, as the view runs once: if it changes, give Style a function, .Style(func() ui.Style { return ui.Style{…} }), reading signals
					ui.Text(subLeft).Style(ui.Style{FontSize: fontFootnote, TextColor: ck.textMuted, MaxLines: 1, Ellipsis: "…", Grow: 1, MinWidth: style.Px(0)})
				} else {
					ui.Spacer()
				}
				if subRight != "" {
					// TODO(mygo 1.0): .TextColor(ck.textMuted) became a field of a ui.Style made once, as the view runs once: if it changes, give Style a function, .Style(func() ui.Style { return ui.Style{…} }), reading signals
					ui.Text(subRight).Style(ui.Style{FontSize: fontCaption, TextColor: ck.textMuted, MaxLines: 1, NoShrink: true})
				}
			})
		}
	})
	row.OnClick(func() {
		target := it.target
		closePopover := surf.closePopover
		a.later(func() {
			if closePopover {
				a.inboxOpen = false
			}
			if a.focusNeedy(target) != nil {
				a.syncBadge()
			}
		})
	})
}
