package main

import (
	"fmt"
	"runtime"
	"slices"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"gorex/internal/rex"
	"gorex/locales"
)

const (
	tabH     = 28
	tabMaxW  = 214
	tabMinW  = 120
	tileW    = 21
	tileH    = 16
	tileStep = 5 // how far each tile behind peeks out
	// tileSlot is the room of one tile: its width and a point of air each
	// side, which the sidebar's marks (a folder tile, a tab's tiles) share.
	tileSlot = tileW + 2
)

// tabStrip draws the tabs, in a track as wide as they are, which shrinks
// with them when the title bar has no room for them all. The track is part
// of the title bar: its edges and the gaps between tabs drag the window.
func (a *App) tabStrip(k *colors) {
	c := ui.Current()
	widths := make([]float32, len(a.tabs))
	total := float32(4 + max(len(a.tabs)-1, 0)) // the padding and separators
	for i, t := range a.tabs {
		widths[i] = tabWidth(t)
		total += widths[i]
	}
	track := ui.Row().Style(ui.Style{MinWidth: style.Px(0), Height: style.Px(tabH + 4), Padding: style.Pad(2), Radius: (tabH + 4) / 2, BorderWidth: 0.5, BorderColor: k.trackBorder, Align: style.Center, Overflow: style.Clip, Width: style.Px(total)}).
		DragWindow().Role(ui.RoleTabList).Label(locales.TabListLabel())
	paintFace(track, k, roleTrackBackground, k.track)
	anim := motion()
	squeeze := true
	tabs := slices.Clone(a.tabs)
	track.Children(func() {
		var activeEl ui.Element
		var hasActive bool
		for i, t := range tabs {
			if i > 0 {
				// The separator before a tab goes with it.
				sepStyle := ui.Style{Width: 1, Height: 16, NoShrink: true}
				if i != a.active && i-1 != a.active {
					sepStyle.Background = k.tabSep
				}
				if anim != nil {
					tr := exitIn(ui.Transition{Animation: *anim, Position: true, Colors: true, Opacity: true}, durExitMove)
					sepStyle.Transition = &tr
					sepStyle.Enter = tabMotion
					sepStyle.Exit = tabMotion
				}
				ui.Box().Key(tabSepKey(t.ID)).Style(sepStyle)
			}
			el := a.tabItem(k, i, t, widths[i], squeeze)
			if i == a.active {
				activeEl = el
				hasActive = true
			}
		}
		if hasActive {
			trackB := track.LayoutBounds()
			activeB := activeEl.LayoutBounds()
			if activeB.W > 0 && trackB.W > 0 {
				targetX := activeB.X - trackB.X
				targetW := activeB.W
				pillStyle := ui.Style{Position: style.Absolute, Top: 2, Left: style.Px(targetX), Width: style.Px(targetW), Height: style.Px(tabH), ZIndex: -1}
				if anim != nil {
					tr := ui.Transition{Animation: *anim, Position: true, Size: true}
					pillStyle.Transition = &tr
				}
				pill := ui.Box().Key("tab-active-pill").Style(pillStyle)
				glassPill(pill, k, tabH)
				a.tabPill = pill.Bounds()
			} else {
				c.After(0, func() { a.invalidate() })
			}
		}
	})
}

// activeTabColors returns the palette of the active tab's content: its
// text reads on its pill, not on the title bar, as a dark title bar's
// light text would vanish on a light pill. Without glass the pill is
// tabActive; with it, where the system draws no glass, its fallback face
// pillFace over the track over the title bar (pillColors).
func activeTabColors(k *colors) *colors {
	if !glassOn() {
		return surface(k, roleTabActiveBackground).on(k)
	}
	return pillColors(k, k.pillFace, k.titleBarFace, k.track)
}

// tabSepKey is the key of the separator before a tab in the title bar.
type tabSepKey int

// tabWidth returns the width a tab takes when the title bar has room: its
// tiles and its label, the label faded out past tabMaxW, and room for its
// close button or its dot.
func tabWidth(t *Tab) float32 {
	name, detail := t.label()
	w := ui.ShapeRichText(tabLabel(name, detail, style.Color{}, style.Color{}), ui.Style{}, 0).Width
	tiles := float32(tileW + tileStep*min(len(t.panes())-1, 2) + 2)
	// A host's badge takes room of its own, past the label's widest.
	badge := float32(0)
	if h := t.host(); h != nil {
		bw := ui.ShapeText(h.label(), ui.Style{FontSize: badgeSize, FontWeight: 600}, 0).Width
		badge = min(bw, badgeMaxW) + 12 + 6
	}
	return min(max(9+tiles+6+w+6+18+10, tabMinW), tabMaxW) + badge
}

// The badge of a remote host's tab: its text's size, and its widest.
const (
	badgeSize = fontCaption
	badgeMaxW = 90
)

// hostBadge names a tab's host, above, where tabs of every host mix.
func hostBadge(k *colors, h *hostConn) {
	// TODO(mygo 1.0): .TextColor(k.textMuted) became a field of a ui.Style made once, as the view runs once: if it changes, give Style a function, .Style(func() ui.Style { return ui.Style{…} }), reading signals
	// TODO(mygo 1.0): .Radius(k.radius(radiusS)) became a field of a ui.Style made once, as the view runs once: if it changes, give Style a function, .Style(func() ui.Style { return ui.Style{…} }), reading signals
	// TODO(mygo 1.0): .Background(k.hover) became a field of a ui.Style made once, as the view runs once: if it changes, give Style a function, .Style(func() ui.Style { return ui.Style{…} }), reading signals
	ui.Text(h.label()).Style(ui.Style{FontSize: badgeSize, FontWeight: 600, TextColor: k.textMuted, Padding: style.Pad(2, 6), Radius: k.radius(radiusS), Background: k.hover, MaxLines: 1, Ellipsis: "…", MaxWidth: style.Px(
		badgeMaxW + 12), NoShrink: true})
}

// tabLabel is the label of a tab: the name and, fainter, the detail.
func tabLabel(name, detail string, nameColor, detailColor style.Color) []ui.Span {
	return append(
		titleSpans(name, 13.5, 500, nameColor),
		titleSpans(" "+detail, 13.5, 400, detailColor)...,
	)
}

// titleSpans lays out a title programs set, as a tab's name or a pane
// header shows it: a title's icons, which programs head their titles
// with, as omp names its sessions with a Nerd Font glyph, draw in the
// terminals' font, where alone they have glyphs, and its text in the
// window's, which draws a box where the font of the terminals is absent.
func titleSpans(text string, size float32, weight int, col style.Color) []ui.Span {
	var spans []ui.Span
	start, private, first := 0, false, true
	for i := 0; i < len(text); {
		r, w := utf8.DecodeRuneInString(text[i:])
		if first {
			private, first, i = privateUse(r), false, i+w
			continue
		}
		p := privateUse(r)
		if p == private {
			i += w
			continue
		}
		// The layout drops a space that heads a span: the spaces after
		// a run of glyphs stay in its span, in the font that draws it.
		j := i
		for j < len(text) && text[j] == ' ' {
			j++
		}
		spans = append(spans, titleSpan(text[start:j], size, weight, col, private))
		start, private, i = j, p, j
	}
	return append(spans, titleSpan(text[start:], size, weight, col, private))
}

// titleSpan is a span of a title, drawn in the terminals' font when its
// text is a glyph of a private use area.
func titleSpan(text string, size float32, weight int, col style.Color, private bool) ui.Span {
	sp := ui.Span{Text: text, Style: ui.Style{FontSize: size, FontWeight: style.Weight(weight), TextColor: col}}
	if private {
		sp.Style.Font = termFont.Family
	}
	return sp
}

// privateUse reports a rune of a private use area: where icon fonts,
// as the Nerd Fonts that head titles, keep their glyphs.
func privateUse(r rune) bool {
	return r >= 0xE000 && r <= 0xF8FF || r >= 0xF0000 && r <= 0xFFFFD || r >= 0x100000 && r <= 0x10FFFD
}

// titleFree is how much of the title bar the tabs leave free, after
// them, to drag the window by.
const titleFree = 56

// tabItem draws a tab: the tiles of its panes' programs and its label. It
// shrinks to fit the title bar while squeeze.
func (a *App) tabItem(k *colors, i int, t *Tab, width float32, squeeze bool) ui.Element {
	c := ui.Current()
	active := i == a.active
	if active {
		k = activeTabColors(k)
	}
	eStyle := ui.Style{
		Height:   style.Px(tabH),
		Width:    style.Px(width),
		MinWidth: style.Px(64),
		Padding:  style.Pad(0, 10, 0, 10),
		Gap:      6,
		Align:    style.Center,
		Radius:   tabH / 2,
		NoShrink: !squeeze,
	}
	if !active {
		eStyle.Hover = &ui.Style{Background: hoverFace(k)}
	}
	e := ui.Row().Key(t.ID).Style(eStyle).
		Role(ui.RoleTab).AccessSelected(active)
	name, detail := t.label()
	_, _, _, agActive := t.agentBadgeAt(c.Now())
	e.Label(tabAccessLabel(name, detail, agActive))
	a.tabEvents(e, k, i, t)
	hovered := ui.NewSignal(false)
	e.OnHover(func(in bool) { hovered.Set(in) })
	e.Children(func() {
		a.tiles(k, t)
		if h := t.host(); h != nil {
			hostBadge(k, h)
		}
		ui.Dynamic(func() {
			a.tabRest(k, t, active, hovered.Get())
		})
	})
	return e
}

// tabRest draws a tab after its tiles: its label and its end, or the field
// that renames it.
func (a *App) tabRest(k *colors, t *Tab, active, hovered bool) {
	name, detail := t.label()
	if a.renaming == t {
		a.renameField(k, t, name)
		return
	}
	nameColor, detailColor := k.text, k.textFaint
	if !active {
		nameColor = k.textMuted
	}
	dragOver := ui.NewSignal(false)
	label := ui.Box().Style(ui.Style{Grow: 1, MinWidth: style.Px(0), Height: 18}).Style(func() ui.Style {
		if dragOver.Get() {
			return ui.Style{BorderWidth: 1.5, BorderColor: k.busy.Alpha(0.6)}
		}
		return ui.Style{}
	})
	label.Draw(func(p *ui.Painter, r ui.Rect) {
		fadeText(p, r, tabLabel(name, detail, nameColor, detailColor))
	})
	label.OnDrop(func(dragged *Pane, _ ui.Point) {
		a.movePaneToTab(dragged, t)
	})
	label.OnDragOver(func(dragged *Pane, over bool) {
		dragOver.Set(over && (t.Root == nil || dragged.host == t.host()))
	})
	a.tabEnd(k, t, hovered)
}

// tabMotion is where a tab comes from as it opens, and goes as it closes.
var tabMotion = &ui.Style{Opacity: style.Frac(0)}

// tabEvents makes a tab's element do what tabs do: a click selects it, a
// double click renames it, it drags to another tab's place, and it has the
// tab's menu. With a style of animation it springs to its place, opens and
// closes; without, only its colors fade.
func (a *App) tabEvents(e ui.Element, k *colors, i int, t *Tab) {
	if anim := motion(); anim != nil {
		tr := exitIn(ui.Transition{Animation: *anim, Colors: true, Position: true, Opacity: true}, durExitMove)
		e.Style(ui.Style{Transition: &tr, Enter: tabMotion, Exit: tabMotion})
	} else {
		tr := hoverFade
		e.Style(ui.Style{Transition: &tr})
	}
	e.Drag(t)
	dragging := ui.NewSignal(false)
	e.OnDragging(func(on bool) { dragging.Set(on) })
	e.Style(func() ui.Style {
		if dragging.Get() {
			return ui.Style{Opacity: style.Frac(0.4)}
		}
		return ui.Style{}
	})
	// A tab of another host's takes a tab dropped on it to that host: it
	// asks to teleport it.
	away := func(dragged *Tab) bool { return len(t.allPanes()) > 0 && teleportsTo(dragged, t.host()) }
	e.OnDrop(func(dragged *Tab, at ui.Point) {
		if dragged == t {
			return
		}
		merge, _, _ := tabDropZoneAt(e, at, tabPlacement())
		switch {
		case away(dragged):
			a.askTeleport(dragged, t.host())
		case merge && tabsCanMerge(dragged, t):
			a.mergeTab(dragged, t)
		default:
			a.moveTab(dragged, i)
		}
	})
	dragOverTab := ui.NewSignal[*Tab](nil)
	e.OnDragOver(func(dragged *Tab, over bool) {
		if over && dragged != t {
			dragOverTab.Set(dragged)
		} else {
			dragOverTab.Set(nil)
		}
	})
	e.DrawOver(func(p *ui.Painter, r ui.Rect) {
		dragged := dragOverTab.Get()
		if dragged == nil || dragged == t {
			return
		}
		px, py, _, _ := p.Pointer()
		placement := tabPlacement()
		var merge bool
		if placement == "left" || placement == "right" {
			merge, _ = tabDropZone(py-r.Y, r.H)
		} else {
			merge, _ = tabDropZone(px-r.X, r.W)
		}
		merge = merge && tabsCanMerge(dragged, t) || away(dragged)
		if merge {
			p.Border(r, k.busy.Alpha(0.6), 1.5, tabH/2)
			return
		}
		const inset, thickness = float32(7), float32(2)
		before := slices.Index(a.tabs, dragged) > i
		if placement == "left" || placement == "right" {
			y := r.Y + r.H - thickness
			if before {
				y = r.Y
			}
			p.Fill(ui.Rect{X: r.X + inset, Y: y, W: max(r.W-2*inset, 0), H: thickness}, k.busy, thickness/2)
		} else {
			x := r.X + r.W - thickness
			if before {
				x = r.X
			}
			p.Fill(ui.Rect{X: x, Y: r.Y + inset, W: thickness, H: max(r.H-2*inset, 0)}, k.busy, thickness/2)
		}
	})
	e.OnClick(func() {
		if i != a.active {
			a.selectTab(i)
		}
	})
	e.OnPointer(func(ev ui.PointerEvent) {
		if ev.Kind == ui.PointerPress && ev.Button == 0 && ev.Clicks >= 2 {
			a.selectTab(i)
			a.startRename()
		}
	})
	e.ContextMenu(func(m *ui.Menu) { a.tabMenu(m, t) })
}

// tabDropZone divides a tab along the tabs' list axis: the outer quarters
// reorder, and the middle half merges. before tells which edge is nearer.
func tabDropZone(pos, size float32) (merge, before bool) {
	if size <= 0 {
		return false, true
	}
	before = pos < size/2
	switch {
	case pos < size/4:
		return false, true
	case pos >= size*3/4:
		return false, false
	default:
		return true, before
	}
}

// tabDropZoneAt uses the drop position at (in window coordinates) and the
// tab's layout bounds along the list axis.
func tabDropZoneAt(e ui.Element, at ui.Point, placement string) (merge, before, over bool) {
	bounds := e.LayoutBounds()
	if bounds.W <= 0 || bounds.H <= 0 {
		return false, false, false
	}
	if placement == "left" || placement == "right" {
		merge, before = tabDropZone(at.Y-bounds.Y, bounds.H)
	} else {
		merge, before = tabDropZone(at.X-bounds.X, bounds.W)
	}
	return merge, before, true
}

// drawTabInsertion shows the edge where a reordered tab goes.
func drawTabInsertion(e ui.Element, k *colors, placement string, before bool) {
	e.DrawOver(func(p *ui.Painter, r ui.Rect) {
		const inset, thickness = float32(7), float32(2)
		if placement == "left" || placement == "right" {
			y := r.Y + r.H - thickness
			if before {
				y = r.Y
			}
			p.Fill(ui.Rect{X: r.X + inset, Y: y, W: max(r.W-2*inset, 0), H: thickness}, k.busy, thickness/2)
		} else {
			x := r.X + r.W - thickness
			if before {
				x = r.X
			}
			p.Fill(ui.Rect{X: x, Y: r.Y + inset, W: thickness, H: max(r.H-2*inset, 0)}, k.busy, thickness/2)
		}
	})
}

// tabsCanMerge reports whether src's panes can join dst's panes.
func tabsCanMerge(src, dst *Tab) bool {
	if src == nil || dst == nil || src == dst || len(src.panes()) == 0 {
		return false
	}
	return len(dst.panes()) == 0 || src.host() == dst.host()
}

// tabEnd draws the end of a tab: its close button while hovered, else the
// working dots or error dot of its record.
func (a *App) tabEnd(k *colors, t *Tab, hovered bool) {
	// The button stays while it asks before closing, which it anchors.
	if asking := a.asking(t, nil); hovered && len(a.tabs) > 1 || asking {
		x := iconButton(k, "x", locales.CmdCloseTab(), 18, 12).Tooltip(locales.CmdCloseTab())
		x.OnClick(func() {
			a.later(func() { a.askCloseTab(t) })
		})
		a.closeConfirm(k, x, t, nil)
	} else if s := t.status(); hasTrailingStatusDot(s) {
		dot := statusDot(k, s, 5.5)
		if s.State == "error" {
			dot.Style(ui.Style{Margin: style.Pad(0, 6, 0, 0)})
		}
	}
}

// renameField edits the name of a tab in place: Enter or moving the focus
// away keeps it, Escape goes back, and an empty name follows the panes
// again.
func (a *App) renameField(k *colors, t *Tab, name string) {
	in := textField(k, &a.renameText, fieldCompact).Placeholder(name)
	in.Style(ui.Style{Grow: 1, MinWidth: style.Px(0)}).AutoFocus()
	done := func(keep bool) {
		if keep {
			a.setTabName(t, strings.TrimSpace(a.renameText))
		}
		a.renaming, a.renameFocus = nil, false
		a.focusReq = t.Focus
	}
	renameKeys(in, a.renameText, &a.renameFocus, done)
}

// status is the record of its panes' programs that most needs the user,
// nil for none.
func (t *Tab) status() *rex.ProgramStatus {
	var best *rex.ProgramStatus
	for _, p := range t.allPanes() {
		if s := p.status(); s != nil && (best == nil || rex.StatusRank(s.State) > rex.StatusRank(best.State)) {
			best = s
		}
	}
	return best
}

func (a *App) moveTab(t *Tab, to int) {
	from := slices.Index(a.tabs, t)
	if from < 0 || to == from {
		return
	}
	activeTab := a.tab()
	a.tabs = slices.Delete(a.tabs, from, from+1)
	a.tabs = slices.Insert(a.tabs, min(to, len(a.tabs)), t)
	a.active = slices.Index(a.tabs, activeTab)
	a.groupTabs()
	a.changed()
}

func (a *App) tabMenu(m *ui.Menu, t *Tab) {
	m.Item(locales.CmdRenameTab()).OnClick(func() {
		a.selectTab(slices.Index(a.tabs, t))
		a.startRename()
	})
	if t.Name != "" {
		m.Item(locales.TabResetName()).OnClick(func() {
			a.setTabName(t, "")
		})
	}
	m.Separator()
	i := slices.Index(a.tabs, t)
	back, forth := locales.TabMoveLeft(), locales.TabMoveRight()
	if isSidebarPlacement(tabPlacement()) {
		back, forth = locales.TabMoveUp(), locales.TabMoveDown()
	}
	m.Item(back).Disabled(i <= 0).OnClick(func() {
		a.moveTab(t, i-1)
	})
	m.Item(forth).Disabled(i >= len(a.tabs)-1).OnClick(func() {
		a.moveTab(t, i+1)
	})
	// Move to Project lists the other workspaces of the tab's host, which
	// keeps its panes' sessions (docs/MOD-002-projects.md): a tab lives on one host.
	// Only the host's canonical No Project workspace (noProjectOf) is offered for
	// Dir == "", matching the sidebar and project picker so duplicate Dir == ""
	// workspaces never appear as repeated "No Project" items.
	var to []*Workspace
	if a.st != nil && a.ws != nil {
		np := a.st.noProjectOf(a.ws.host)
		to = slices.DeleteFunc(slices.Clone(a.st.workspaces), func(w *Workspace) bool {
			return !a.canMoveTab(t, w) || (w.Dir == "" && w != np)
		})
	}
	if len(to) > 0 {
		m.Submenu(locales.TabMoveSpace(), func(sm *ui.Menu) {
			for _, w := range to {
				ws := w
				name := ws.Name
				if ws.Dir == "" {
					name = locales.ProjectsNoProject()
				}
				sm.Item(name).OnClick(func() {
					a.laterService(func() { a.moveTabToSpace(t, ws) })
				})
			}
		})
	}
	m.Separator()
	mods, key := ui.Cmd, ui.KeyT
	if runtime.GOOS != "darwin" {
		mods, key = cmdNewTab.Other.Mods, cmdNewTab.Other.Key
	}
	m.Item(locales.CmdNewTab()).Shortcut(mods, key).Disabled(cmdNewTab.hostAway(a) != nil).OnClick(func() {
		a.newProjectTab()
	})
	m.Item(locales.CmdCloseTab()).OnClick(func() {
		a.laterService(func() { a.askCloseTab(t) })
	})
}

// tileMotion is how a tab's front tile moves for what its panes need, as
// a Dock icon's bounce: only attention (blocked, error, or a bell)
// bounces; done shows a corner dot instead and stays still.
type tileMotion int

const (
	tileStill tileMotion = iota
	tileAttention
)

// tileMotion returns how the tab's front tile bounces: only when a pane
// needs the user (blocked, error, or a bell/unseen end asking for
// attention); done stays still and shows a blue corner dot instead.
func (t *Tab) tileMotion() tileMotion {
	rank := 0
	for _, p := range t.allPanes() {
		rank = max(rank, p.needsYou())
	}
	if rank >= rex.StatusRank("error") || rank == 1 {
		return tileAttention
	}
	return tileStill
}

// tileBounce is a tileMotion's keyframe tracks and their cycle, at the
// timings of iOS's TileBounceModifier, its offsets two thirds of iOS's
// for the smaller tile. EaseInOut stands for iOS's CubicKeyframe, the
// closest of MyGo's easings; the tail holds the rest, as iOS's
// LinearKeyframe does.
type tileBounce struct {
	cycle      time.Duration
	dy, sx, sy []ui.Keyframe
}

var tileBounces = map[tileMotion]tileBounce{
	tileAttention: {
		cycle: 1600 * time.Millisecond,
		dy: []ui.Keyframe{
			{At: 0, Value: 0},
			{At: 160 * time.Millisecond, Value: -4.333, Ease: ui.EaseInOut},
			{At: 300 * time.Millisecond, Value: 0, Ease: ui.EaseInOut},
			{At: 420 * time.Millisecond, Value: -1.733, Ease: ui.EaseInOut},
			{At: 540 * time.Millisecond, Value: 0, Ease: ui.EaseInOut},
			{At: 1600 * time.Millisecond, Value: 0, Ease: ui.Linear},
		},
		sx: []ui.Keyframe{
			{At: 0, Value: 1},
			{At: 60 * time.Millisecond, Value: 0.96, Ease: ui.EaseInOut},
			{At: 160 * time.Millisecond, Value: 1, Ease: ui.EaseInOut},
			{At: 300 * time.Millisecond, Value: 1.05, Ease: ui.EaseInOut},
			{At: 420 * time.Millisecond, Value: 1, Ease: ui.EaseInOut},
			{At: 540 * time.Millisecond, Value: 1.02, Ease: ui.EaseInOut},
			{At: 620 * time.Millisecond, Value: 1, Ease: ui.EaseInOut},
			{At: 1600 * time.Millisecond, Value: 1, Ease: ui.Linear},
		},
		sy: []ui.Keyframe{
			{At: 0, Value: 1},
			{At: 60 * time.Millisecond, Value: 1.05, Ease: ui.EaseInOut},
			{At: 160 * time.Millisecond, Value: 1, Ease: ui.EaseInOut},
			{At: 300 * time.Millisecond, Value: 0.94, Ease: ui.EaseInOut},
			{At: 420 * time.Millisecond, Value: 1, Ease: ui.EaseInOut},
			{At: 540 * time.Millisecond, Value: 0.97, Ease: ui.EaseInOut},
			{At: 620 * time.Millisecond, Value: 1, Ease: ui.EaseInOut},
			{At: 1600 * time.Millisecond, Value: 1, Ease: ui.Linear},
		},
	},
}

// tileBounceAt is where motion's bounce puts the front tile at now: how
// far it is up, and its squash and stretch. The phase is now's share of
// the cycle, so every needy tab hops together, as Dock icons do.
func tileBounceAt(m tileMotion, now time.Time) (dy, sx, sy float32) {
	b, ok := tileBounces[m]
	if !ok {
		return 0, 1, 1
	}
	d := time.Duration(now.UnixMilli()%int64(b.cycle/time.Millisecond)) * time.Millisecond
	return keyframeAt(b.dy, d), keyframeAt(b.sx, d), keyframeAt(b.sy, d)
}

// tiles draws the tiles of a tab's programs: the focused pane's in front,
// the others peeking out behind it.
func (a *App) tiles(k *colors, t *Tab) {
	c := ui.Current()
	panes := t.panes()
	front := t.Focus
	var back []*Pane
	for _, p := range panes {
		if p != front {
			back = append(back, p)
		}
	}
	if len(back) > 2 {
		back = back[:2]
	}
	// The front tile bounces while a pane needs the user, as a Dock icon
	// does: it tells of an unfocused window too, so it keeps at it where
	// the working dots stand still.
	m := tileStill
	if motion() != nil && !c.WindowHidden().Get() {
		m = t.tileMotion()
	}
	done := false
	if s := t.status(); s != nil && s.State == "done" {
		done = true
	}
	agLabel, _, agRem, agOK := t.agentBadgeAt(c.Now())
	if agOK && agRem > 0 {
		c.After(agRem+20*time.Millisecond, func() { a.invalidate() })
	}
	w := float32(tileW + tileStep*len(back) + 2)
	// TODO(mygo 1.0): .Size(w) became a field of a ui.Style made once, as the view runs once: if it changes, give Style a function, .Style(func() ui.Style { return ui.Style{…} }), reading signals
	box := ui.Box().Style(ui.Style{Width: style.Px(w), Height: style.Px(tileH + 4), NoShrink: true})
	if agOK {
		box.Tooltip(locales.TabAgentTooltip(agLabel))
	}
	box.Draw(func(p *ui.Painter, r ui.Rect) {
		y := r.Y + 2
		for i := len(back) - 1; i >= 0; i-- {
			x := r.X + 1 + float32(tileStep*(i+1))
			inset := float32(i+1) * 0.8
			drawTile(p, k, ui.Rect{X: x, Y: y + inset, W: tileW, H: tileH - 2*inset}, back[i].program(), false)
		}
		// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		if front != nil {
			fr := ui.Rect{X: r.X + 1, Y: y, W: tileW, H: tileH}
			_, curFade, _, stillAgent := t.agentBadgeAt(p.Now())
			paintFront := func() {
				drawTile(p, k, fr, front.program(), true)
				if done {
					dx := float32(0)
					if stillAgent {
						dx = -8.5
					}
					drawDoneDotOffset(p, fr, k, dx)
				}
				if stillAgent {
					drawAgentTileMark(p, fr, k, curFade)
				}
			}
			if m == tileStill {
				paintFront()
			} else {
				p.AnimationFrameRate(ambientFPS(30))
				dy, sx, sy := tileBounceAt(m, p.Now())
				// iOS squashes about the tile's bottom edge, then lifts.
				p.Transform(ui.Scaling(sx, sy).Then(ui.Translation(0, dy)).Around(fr.X+fr.W/2, fr.Y+fr.H), paintFront)
			}
		}
	})
}

// drawDoneDotOffset draws the blue unseen-done dot at the top-right corner of
// a program tile, as iOS's DoneDot (ios/GoRex/Views/ProgramTile.swift)
// but without its rim.
func drawDoneDotOffset(p *ui.Painter, fr ui.Rect, k *colors, dx float32) {
	const dotSize = float32(6.5)
	r := ui.Rect{
		X: fr.X + fr.W + 1 - dotSize + dx,
		Y: fr.Y - 1.5,
		W: dotSize,
		H: dotSize,
	}
	p.Fill(r, k.done, dotSize/2)
	p.FillGradient(r, ui.LinearGradient{
		From:  style.RGBA(255, 255, 255, 0.3),
		To:    style.RGBA(255, 255, 255, 0),
		Angle: 180,
		End:   0.5,
	}, dotSize/2)
}

// drawTile draws a program's tile: a rounded card of its color, and its
// glyph when it is in front.
func drawTile(p *ui.Painter, k *colors, r ui.Rect, prog program, glyph bool) {
	rad := k.radius(radiusTile)
	p.Shadow(r, rad, 0, 0.5, 1.5, 0, style.RGBA(0, 0, 0, 0.18))
	if prog.TileBgGradient != nil {
		p.FillGradient(r, *prog.TileBgGradient, rad)
	} else {
		p.Fill(r, prog.TileBg, rad)
	}
	if prog.TileBorder {
		p.Border(r, style.RGBA(0, 0, 0, 0.12), 0.5, rad)
	}
	// A sheen along the top, as on the app icons of macOS.
	p.FillGradient(r, ui.LinearGradient{From: style.RGBA(255, 255, 255, 0.18), To: style.RGBA(255, 255, 255, 0), Angle: 180, End: 0.6}, rad)
	if !glyph {
		return
	}
	g := prog.TileGlyph
	if g == "" {
		g = prog.Glyph
	}
	s := float32(11)
	programIconIn(p, prog.Icon, g, ui.Rect{X: r.X + (r.W-s)/2, Y: r.Y + (r.H-s)/2, W: s, H: s}, prog.TileFg)
}

// fadeText draws spans on a line, fading the end out when they do not
// fit, rather than cutting them with an ellipsis.
func fadeText(p *ui.Painter, r ui.Rect, spans []ui.Span) {
	key := fmt.Sprintf("%.0f|%v", r.W, spans)
	fadesMu.Lock()
	f, ok := fades[key]
	fadesMu.Unlock()
	if !ok {
		f = layoutFade(p, r.W, spans)
		fadesMu.Lock()
		if len(fades) > 512 {
			clear(fades)
		}
		fades[key] = f
		fadesMu.Unlock()
	}
	p.Clip(r, 0, func() {
		f.draw(p, r.X, r.Y+(r.H-f.h)/2)
	})
}

// fades caches the spans of faded texts, by their width and spans.
var (
	fadesMu sync.Mutex
	fades   = map[string]fadeLayout{}
)

type fadeLayout struct {
	draw func(p *ui.Painter, x, y float32)
	h    float32
}

func makeFadeLayout(spans []ui.Span) fadeLayout {
	l := ui.ShapeRichText(spans, ui.Style{}, 0)
	var runeColors []style.Color
	for _, sp := range spans {
		n := utf8.RuneCountInString(sp.Text)
		for range n {
			runeColors = append(runeColors, sp.Style.TextColor)
		}
	}
	return fadeLayout{
		h: l.Height,
		draw: func(p *ui.Painter, x, y float32) {
			p.TextColored(l, x, y, style.Color{}, func(r int) (style.Color, bool) {
				if r >= 0 && r < len(runeColors) {
					return runeColors[r], true
				}
				return style.Color{}, false
			})
		},
	}
}

// fadeSentinel keeps the advance of a rune that measures alone as
// nothing, as a space does: the layout trims trailing whitespace, not
// whitespace before a letter.
const fadeSentinel = "H"

func layoutFade(_ *ui.Painter, width float32, spans []ui.Span) fadeLayout {
	l := ui.ShapeRichText(spans, ui.Style{}, 0)
	if l.Width <= width {
		return makeFadeLayout(spans)
	}
	r := ui.Rect{W: width}
	const fade = 30
	// Characters are measured one by one; those past the start of the
	// fade lose their opacity as they near the edge.
	var out []ui.Span
	x := float32(0)
	for _, s := range spans {
		start := 0
		sentinel := float32(-1) // the sentinel's width, measured once
		for i := 0; i < len(s.Text); {
			_, n := utf8.DecodeRuneInString(s.Text[i:])
			ch := s
			ch.Text = s.Text[i : i+n]
			cw := ui.ShapeRichText([]ui.Span{ch}, ui.Style{}, 0).Width
			if cw == 0 {
				// A rune alone loses the advance of a space, which the
				// layout trims at the end of the text: measure it before
				// a letter instead.
				if sentinel < 0 {
					probe := s
					probe.Text = fadeSentinel
					sentinel = ui.ShapeRichText([]ui.Span{probe}, ui.Style{}, 0).Width
				}
				probe := s
				probe.Text = ch.Text + fadeSentinel
				adv := ui.ShapeRichText([]ui.Span{probe}, ui.Style{}, 0).Width
				cw = max(adv-sentinel, 0)
			}
			if x+cw > r.W-fade {
				if start < i {
					head := s
					head.Text = s.Text[start:i]
					out = append(out, head)
				}
				f := 1 - (x+cw/2-(r.W-fade))/fade
				// A color of no alpha is the text's own color: stop
				// before.
				ch.Style.TextColor = ch.Style.TextColor.Alpha(max(f, 0) * max(f, 0))
				if ch.Style.TextColor.A < 4 {
					return makeFadeLayout(out)
				}
				out = append(out, ch)
				start = i + n
			}
			x += cw
			i += n
		}
		if start < len(s.Text) {
			tail := s
			tail.Text = s.Text[start:]
			out = append(out, tail)
		}
	}
	return makeFadeLayout(out)
}
