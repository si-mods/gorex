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
// badge and render in the actionable section, in display order.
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

// formatInboxAgo formats a non-negative age for an Inbox row.
func formatInboxAgo(d time.Duration) string {
	if d < time.Minute {
		return locales.AgoNow()
	}
	return locales.Ago(roundDur(d))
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
		return
	}
	a.inboxOpen = !a.inboxOpen
}

// inboxBadgeColors returns the background and text ink for an Inbox count
// badge: danger red with white text when any item failed, else attention
// orange with dark ink.
func inboxBadgeColors(k *colors, hasError bool) (bg, fg ui.Color) {
	if hasError {
		return k.danger, ui.Hex("#ffffff")
	}
	return k.attention, ui.Hex("#10151c")
}

// inboxButton renders the badged Inbox toggle button. When popover is false it
// toggles sidebar Inbox mode; when popover is true it opens the Inbox popover.
func (a *App) inboxButton(c *ui.Context, k *colors, popover bool) {
	items := a.inboxItems()
	sum := summarizeInbox(items)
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
			a.inboxList(c, k, items, sum, true)
		})
	})
}

func inboxStateTitle(state string) string {
	switch state {
	case "blocked":
		return locales.StatusBlocked()
	case "error":
		return locales.StatusError()
	case "done":
		return locales.StatusDone()
	case "working":
		return locales.StatusWorking()
	}
	return state
}

func inboxStateColor(k *colors, state string) ui.Color {
	switch state {
	case "blocked":
		return k.attention
	case "error":
		return k.danger
	case "done":
		return k.done
	default:
		return k.accent
	}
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

// inboxList renders the Inbox hierarchy: header with count pill, empty or
// caught-up state, collapsible actionable groups, quieter working section, and
// away/offline hosts footer.
func (a *App) inboxList(c *ui.Context, k *colors, items []inboxItem, sum inboxSummary, closePopover bool) {
	attention, working := groupInbox(items)
	away := a.awayHosts()
	multiHost := len(a.hosts) > 0

	ui.Column(c).Gap(8).Children(func() {
		// Header with "Needs You" title and count pill.
		ui.Row(c).Padding(2, 4).Gap(8).AlignItems(ui.Center).Children(func() {
			ui.Text(c, locales.InboxTitle()).FontSize(fontSubhead).FontWeight(600).TextColor(k.text).SingleLine()
			ui.Spacer(c)
			if badge := inboxBadgeText(sum.attentionCount); badge != "" {
				bg, fg := inboxBadgeColors(k, sum.hasError)
				ui.Row(c).Height(16).MinWidth(16).Padding(0, 6).Radius(k.capsule(16)).Background(bg).
					AlignItems(ui.Center).Justify(ui.Center).Shrink(0).Children(func() {
					ui.Text(c, badge).FontSize(fontCaption).FontWeight(700).TextColor(fg).SingleLine()
				})
			}
		})

		if len(attention) == 0 && len(working) == 0 && len(away) == 0 {
			ui.Column(c).Padding(24, 12).Gap(8).AlignItems(ui.Center).Children(func() {
				glyphIcon(c, "circle-check", 24, k.done)
				ui.Text(c, locales.NeedsNothing()).FontSize(fontBody).FontWeight(500).TextColor(k.textMuted).SingleLine()
			})
			return
		}

		if len(attention) == 0 && len(working) > 0 {
			ui.Row(c).Padding(8, 10).Gap(8).Radius(k.radius(radiusM)).Background(k.hover).AlignItems(ui.Center).Children(func() {
				glyphIcon(c, "circle-check", 15, k.done).Shrink(0)
				ui.Text(c, locales.NeedsNothing()).FontSize(fontSubhead).FontWeight(500).TextColor(k.textMuted).SingleLine().Ellipsis("…").Grow(1).MinWidth(0)
			})
		}

		for _, g := range attention {
			a.inboxGroupSection(c, k, g.state, g.items, multiHost, false, closePopover)
		}

		if len(working) > 0 {
			if len(attention) > 0 {
				ui.Box(c).Height(1).Margin(2, 0).Background(k.panelBorder)
			}
			a.inboxGroupSection(c, k, "working", working, multiHost, true, closePopover)
		}

		if len(away) > 0 {
			ui.Box(c).Height(1).Margin(2, 0).Background(k.panelBorder)
			ui.Column(c).Gap(4).Padding(2, 4).Children(func() {
				ui.Text(c, locales.InboxAwayHosts()).FontSize(fontCaption).FontWeight(600).TextColor(k.textMuted).SingleLine()
				for _, h := range away {
					status, _, _ := hostStatus(h)
					ui.Row(c.Key("inbox-away-"+h.ID)).Padding(4, 6).Gap(6).AlignItems(ui.Center).Children(func() {
						glyphIcon(c, h.remoteGlyph(), 13, k.textMuted).Shrink(0)
						ui.Text(c, a.hostName(h)).FontSize(fontFootnote).TextColor(k.textMuted).SingleLine().Ellipsis("…").Grow(1).MinWidth(0)
						ui.Text(c, status).FontSize(fontCaption).TextColor(k.textMuted).SingleLine().Shrink(0)
					})
				}
			})
		}
	})
}

func (a *App) inboxGroupSection(c *ui.Context, k *colors, state string, items []inboxItem, multiHost, quiet, closePopover bool) {
	collapsed := a.inboxSectionCollapsed(state)
	title := inboxStateTitle(state)
	hdr := ui.Row(c.Key("inbox-sec-"+state)).Padding(4, 6).Gap(6).Radius(k.radius(radiusS)).
		AlignItems(ui.Center).Cursor(ui.CursorPointer).Role(ui.RoleDisclosure).Expanded(!collapsed).Label(title)
	if hdr.Hovered() {
		hdr.Background(k.hover)
	}
	hdr.Children(func() {
		ui.Box(c).Size(8, 8).Radius(k.capsule(8)).Background(inboxStateColor(k, state)).Shrink(0)
		titleSize := float32(fontSubhead)
		titleCol := k.text
		if quiet {
			titleSize = fontCaption
			titleCol = k.textMuted
		}
		ui.Text(c, title).FontSize(titleSize).FontWeight(600).TextColor(titleCol).SingleLine()
		ui.Text(c, fmt.Sprint(len(items))).FontSize(fontCaption).TextColor(k.textMuted).SingleLine()
		ui.Spacer(c)
		chev := "chevron-down"
		if collapsed {
			chev = "chevron-right"
		}
		glyphIcon(c, chev, 12, k.textMuted).Shrink(0)
	})
	if hdr.Clicked() {
		a.toggleInboxSection(state)
	}
	if collapsed {
		return
	}
	ui.Column(c).Gap(4).Children(func() {
		for _, it := range items {
			a.inboxRow(c, k, it, multiHost, quiet, closePopover)
		}
	})
}

func (a *App) inboxRow(c *ui.Context, k *colors, it inboxItem, multiHost, quiet, closePopover bool) {
	row := ui.Row(c.Key("inbox-row-"+it.id)).Padding(8, 10).Gap(8).Radius(k.radius(radiusM)).
		AlignItems(ui.Center).Cursor(ui.CursorPointer).Role(ui.RoleButton).Label(it.heading)
	if row.Hovered() {
		row.Background(k.hover)
	}
	switch it.state {
	case "blocked":
		row.Border(k.borderW(), k.attention.Alpha(0.35))
	case "error":
		row.Border(k.borderW(), k.danger.Alpha(0.35))
	}
	bounces := motion(c) != nil && !c.WindowHidden() && (it.state == "blocked" || it.state == "error")
	done := it.state == "done"
	now := c.Now()
	var meta string
	if !it.updated.IsZero() {
		d := max(now.Sub(it.updated), 0)
		c.After(time.Minute - d%time.Minute)
		meta = formatInboxAgo(d)
	}
	if multiHost && it.hostName != "" {
		if meta != "" {
			meta += " · " + it.hostName
		} else {
			meta = it.hostName
		}
	}
	row.Children(func() {
		tile := ui.Box(c).Size(tileSlot, tileH+4).Shrink(0)
		tile.Draw(func(p *ui.Painter, r ui.Rect) {
			fr := ui.Rect{X: r.X + 1, Y: r.Y + 2, W: tileW, H: tileH}
			paintFront := func() {
				drawTile(p, k, fr, it.prog, true)
				if done {
					drawDoneDotOffset(p, fr, k, 0)
				}
			}
			if !bounces {
				paintFront()
			} else {
				p.AnimationFrameRate(ambientFPS(30))
				dy, sx, sy := tileBounceAt(tileAttention, p.Now())
				p.Transform(ui.Scaling(sx, sy).Then(ui.Translation(0, dy)), fr.X+fr.W/2, fr.Y+fr.H, paintFront)
			}
		})
		ui.Column(c).Grow(1).MinWidth(0).Gap(2).Children(func() {
			headCol := k.text
			if quiet {
				headCol = k.textMuted
			}
			ui.Text(c, it.heading).FontSize(fontBody).FontWeight(500).TextColor(headCol).SingleLine().Ellipsis("…")
			if it.detail != "" {
				ui.Text(c, it.detail).FontSize(fontFootnote).TextColor(k.textMuted).SingleLine().Ellipsis("…")
			}
			if meta != "" {
				ui.Text(c, meta).FontSize(fontCaption).TextColor(k.textMuted).SingleLine().Ellipsis("…")
			}
		})
		inboxStatusDot(c, k, it.status)
	})
	if row.Clicked() {
		target := it.target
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
