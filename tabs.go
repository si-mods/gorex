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
	// TODO(mygo 1.0): .Border(k.trackBorder) became a field of a ui.Style made once, as the view runs once: if it changes, give Style a function, .Style(func() ui.Style { return ui.Style{…} }), reading signals
	// TODO(mygo 1.0): ClipX is gone: Style's Overflow clips both axes (s.Clip)
	// TODO(mygo 1.0): .Shrink is a field of ui.Style now: put it in the element's Style where it is made, or give Style a function of the state
	track := ui.Row().Shrink(1).Style(ui.Style{MinWidth: style.Px(0), Height: style.Px(tabH + 4), Padding: style.Pad(2), Radius: (tabH + 4) / 2, BorderWidth: 0.5, BorderColor: k.trackBorder, Align: style.Center}).ClipX().
		DragWindow().Role(ui.RoleTabList).Label(locales.TabListLabel())
	paintFace(track, k, roleTrackBackground, k.track)
	// With a style of animation the track's width follows its tabs as
	// they open, close and slide, on their spring: a tab after one that
	// closes slides in whole, and one opening unfolds into the room the
	// track makes. Growing, it is narrower than its tabs, which overflow
	// it then rather than all shrinking for a moment.
	anim := motion()
	shown, squeeze := total, true
	if anim != nil {
		// TODO(mygo 1.0): animations keyed on an element are gone: make an animated value once (ui.AnimateTo, ui.Spring) or set Style.Transition
		shown = track.AnimateTo("width", total, *anim)
		squeeze = shown >= total-0.5
	}
	// TODO(mygo 1.0): Basis is gone: set Width (in a row) or Height (in a column), with Grow
	track.Basis(shown)
	tabs := slices.Clone(a.tabs)
	track.Children(func() {
		var activeEl ui.Element
		var hasActive bool
		// TODO(mygo 1.0): this loop runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		for i, t := range tabs {
			if i > 0 {
				// The separator before a tab goes with it.
				sep := ui.Box().Key(tabSepKey(t.ID)).Style(ui.Style{Width: 1, Height: 16, NoShrink: true})
				if i != a.active && i-1 != a.active {
					// TODO(mygo 1.0): .Background is a field of ui.Style now: put it in the element's Style where it is made, or give Style a function of the state
					sep.Background(k.tabSep)
				}
				if anim != nil {
					// TODO(mygo 1.0): transitions are Style's Transition (a *ui.Transition), Enter and Exit in 1.0
					// TODO(mygo 1.0): an element's transition is Style's Transition (&ui.Transition{…}, naming what animates: Colors, Opacity, Pose…), Enter and Exit in 1.0; a zero Animation is ui.Smooth's spring (see docs/ui/migration.md#animation)
					sep.Transition(exitIn(ui.ElementTransition{Animation: anim, Position: true, Colors: true, Enter: tabMotion, Exit: tabMotion}, durExitMove))
				}
			}
			el := a.tabItem(k, i, t, widths[i], squeeze)
			if i == a.active {
				activeEl = el
				hasActive = true
			}
		}
		// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		if hasActive {
			trackB := track.LayoutBounds()
			activeB := activeEl.LayoutBounds()
			if activeB.W > 0 && trackB.W > 0 {
				targetX := activeB.X - trackB.X
				targetW := activeB.W
				pill := ui.Box().Key("tab-active-pill").Style(ui.Style{Position: style.Absolute, Top: 2, Height: style.Px(tabH), ZIndex: -1})
				glassPill(pill, k, tabH)
				if anim != nil {
					// TODO(mygo 1.0): .Left is a field of ui.Style now: put it in the element's Style where it is made, or give Style a function of the state
					pill.Left(pill.AnimateTo("x", targetX, *anim))
					// TODO(mygo 1.0): .Width is a field of ui.Style now: put it in the element's Style where it is made, or give Style a function of the state
					pill.Width(pill.AnimateTo("w", targetW, *anim))
				} else {
					// TODO(mygo 1.0): .Left is a field of ui.Style now: put it in the element's Style where it is made, or give Style a function of the state
					// TODO(mygo 1.0): animations keyed on an element are gone: Jump, Velocity and Settled are methods of the *ui.Animated made once (see docs/ui/migration.md#animation)
					pill.Left(pill.Jump("x", targetX))
					// TODO(mygo 1.0): .Width is a field of ui.Style now: put it in the element's Style where it is made, or give Style a function of the state
					pill.Width(pill.Jump("w", targetW))
				}
				a.tabPill = pill.Bounds()
			} else {
				// TODO(mygo 1.0): c.Invalidate is gone: change a signal, and what reads it updates (from a goroutine, in c.Post)
				c.Invalidate()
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
	c := ui.Current()
	name, detail := t.label()
	// TODO(mygo 1.0): c.MeasureText is gone: lay the text out with ui.ShapeText and read its Width and Height
	w, _ := c.MeasureText(0, tabLabel(name, detail, style.Color{}, style.Color{})...)
	tiles := float32(tileW + tileStep*min(len(t.panes())-1, 2) + 2)
	// A host's badge takes room of its own, past the label's widest.
	badge := float32(0)
	if h := t.host(); h != nil {
		bw, _ := c.MeasureText(0, ui.Span{Text: h.label(), Style: ui.Style{FontSize: badgeSize, FontWeight: 600}})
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
		sp.Font = termFont.Family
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
	shrink := float32(0)
	if squeeze {
		shrink = 1
	}
	// TODO(mygo 1.0): .Shrink is a field of ui.Style now: put it in the element's Style where it is made, or give Style a function of the state
	// TODO(mygo 1.0): Basis is gone: set Width (in a row) or Height (in a column), with Grow
	e := ui.Row().Key(t.ID).Style(ui.Style{Height: style.Px(tabH), MinWidth: 64, Padding: style.Pad(
		0, 10, 0, 10), Gap: 6, Align: style.Center, Radius: tabH / 2}).Basis(width).Shrink(shrink).
		Role(ui.RoleTab).AccessSelected(active)
	name, detail := t.label()
	_, _, _, agActive := t.agentBadgeAt(c.Now())
	e.Label(tabAccessLabel(name, detail, agActive))
	// TODO(mygo 1.0): Hovered() is gone: style the hover with Style's Hover, or follow it with .OnHover(func(in bool) { … })
	if !active && e.Hovered() {
		paintFace(e, k, roleTabHoverBackground, hoverFace(k))
	}
	a.tabEvents(e, k, i, t)
	// The tab stays hovered while its close button is pressed, which it
	// shows then.
	// TODO(mygo 1.0): Hovered() is gone: style the hover with Style's Hover, or follow it with .OnHover(func(in bool) { … })
	hovered := e.Hovered()
	e.Children(func() {
		a.tiles(k, t)
		if h := t.host(); h != nil {
			hostBadge(k, h)
		}
		a.tabRest(k, t, active, hovered)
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
	label := ui.Box().Style(ui.Style{Grow: 1, MinWidth: style.Px(0), Height: 18})
	label.Draw(func(p *ui.Painter, r ui.Rect) {
		fadeText(p, r, tabLabel(name, detail, nameColor, detailColor))
	})
	// TODO(mygo 1.0): ui.Drop is gone: use el.OnDrop(func(v T, at ui.Point) { … })
	// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
	if dragged, ok := ui.Drop[*Pane](label); ok {
		a.movePaneToTab(dragged, t)
	}
	// TODO(mygo 1.0): ui.DragOver is gone: use el.OnDragOver(func(v T, over bool) { … })
	// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
	if dragged, over := ui.DragOver[*Pane](label); over && (t.Root == nil || dragged.host == t.host()) {
		// TODO(mygo 1.0): .Border is a field of ui.Style now: put it in the element's Style where it is made, or give Style a function of the state
		label.Border(1.5, k.busy.Alpha(0.6))
	}
	a.tabEnd(k, t, hovered)
}

// TODO(mygo 1.0): ui.Motion is gone: an element enters and exits with Style's Enter and Exit, *ui.Style values, animated by its Transition (see docs/ui/migration.md#animation)
// tabMotion is where a tab comes from as it opens, and goes as it closes:
// folded to nothing along the tabs, so that those after it slide over.
var tabMotion = &ui.Motion{Collapse: true, Opacity: 0}

// tabEvents makes a tab's element do what tabs do: a click selects it, a
// double click renames it, it drags to another tab's place, and it has the
// tab's menu. With a style of animation it springs to its place, opens and
// closes; without, only its colors fade.
func (a *App) tabEvents(e ui.Element, k *colors, i int, t *Tab) {
	if anim := motion(); anim != nil {
		// TODO(mygo 1.0): an element's transition is Style's Transition (&ui.Transition{…}, naming what animates: Colors, Opacity, Pose…), Enter and Exit in 1.0; a zero Animation is ui.Smooth's spring (see docs/ui/migration.md#animation)
		e.Transition(exitIn(ui.ElementTransition{Animation: anim, Colors: true, Position: true, Enter: tabMotion, Exit: tabMotion}, durExitMove))
	} else {
		e.Transition(hoverFade)
	}
	e.Drag(t)
	// A tab of another host's takes a tab dropped on it to that host: it
	// asks to teleport it.
	away := func(dragged *Tab) bool { return len(t.allPanes()) > 0 && teleportsTo(dragged, t.host()) }
	// TODO(mygo 1.0): ui.Drop is gone: use el.OnDrop(func(v T, at ui.Point) { … })
	// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
	if dragged, ok := ui.Drop[*Tab](e); ok && dragged != t {
		merge, _, _ := tabDropZoneAt(e, tabPlacement())
		switch {
		case away(dragged):
			a.askTeleport(dragged, t.host())
		case merge && tabsCanMerge(dragged, t):
			a.mergeTab(dragged, t)
		default:
			a.moveTab(dragged, i)
		}
	}
	// TODO(mygo 1.0): ui.DragOver is gone: use el.OnDragOver(func(v T, over bool) { … })
	// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
	if dragged, over := ui.DragOver[*Tab](e); over && dragged != t {
		merge, _, inside := tabDropZoneAt(e, tabPlacement())
		merge = merge && tabsCanMerge(dragged, t) || away(dragged)
		if inside && merge {
			e.Border(1.5, k.busy.Alpha(0.6))
		} else if inside {
			drawTabInsertion(e, k, tabPlacement(), slices.Index(a.tabs, dragged) > i)
		}
	}
	if e.Dragging() {
		dimmed(e, 0.4)
	}
	if e.Clicked() && i != a.active {
		a.selectTab(i)
	}
	if e.DoubleClicked() {
		a.selectTab(i)
		a.startRename()
	}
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

// tabDropZoneAt uses the pointer's position in a tab and its previous-frame
// bounds, along the list axis.
func tabDropZoneAt(e ui.Element, placement string) (merge, before, over bool) {
	x, y, over := e.PointerPosition()
	if !over {
		return false, false, false
	}
	bounds := e.LayoutBounds()
	if placement == "left" || placement == "right" {
		merge, before = tabDropZone(y, bounds.H)
	} else {
		merge, before = tabDropZone(x, bounds.W)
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
			// TODO(mygo 1.0): .Margin is a field of ui.Style now: put it in the element's Style where it is made, or give Style a function of the state
			dot.Margin(0, 6, 0, 0)
		}
	}
}

// renameField edits the name of a tab in place: Enter or moving the focus
// away keeps it, Escape goes back, and an empty name follows the panes
// again.
func (a *App) renameField(k *colors, t *Tab, name string) {
	in := textField(k, &a.renameText, fieldCompact).Placeholder(name).Style(ui.Style{Grow: 1, MinWidth: style.Px(0)}).AutoFocus()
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
	if m.Item(locales.CmdRenameTab()).Chosen() {
		a.selectTab(slices.Index(a.tabs, t))
		a.startRename()
	}
	if t.Name != "" && m.Item(locales.TabResetName()).Chosen() {
		a.setTabName(t, "")
	}
	m.Separator()
	i := slices.Index(a.tabs, t)
	back, forth := locales.TabMoveLeft(), locales.TabMoveRight()
	if isSidebarPlacement(tabPlacement()) {
		back, forth = locales.TabMoveUp(), locales.TabMoveDown()
	}
	if m.Item(back).Disabled(i <= 0).Chosen() {
		a.moveTab(t, i-1)
	}
	if m.Item(forth).Disabled(i >= len(a.tabs)-1).Chosen() {
		a.moveTab(t, i+1)
	}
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
				name := w.Name
				if w.Dir == "" {
					name = locales.ProjectsNoProject()
				}
				if sm.Item(name).Chosen() {
					a.laterService(func() { a.moveTabToSpace(t, w) })
				}
			}
		})
	}
	m.Separator()
	mods, key := ui.Cmd, ui.KeyT
	if runtime.GOOS != "darwin" {
		mods, key = cmdNewTab.Other.Mods, cmdNewTab.Other.Key
	}
	if m.Item(locales.CmdNewTab()).Shortcut(mods, key).Disabled(cmdNewTab.hostAway(a) != nil).Chosen() {
		a.newProjectTab()
	}
	if m.Item(locales.CmdCloseTab()).Chosen() {
		a.laterService(func() { a.askCloseTab(t) })
	}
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
	// TODO(mygo 1.0): c.WindowHidden() returns a ui.Reader[bool] in 1.0: read it with Get in a binding to follow it
	if motion() != nil && !c.WindowHidden() {
		m = t.tileMotion()
	}
	done := false
	if s := t.status(); s != nil && s.State == "done" {
		done = true
	}
	agLabel, _, agRem, agOK := t.agentBadgeAt(c.Now())
	if agOK && agRem > 0 {
		// TODO(mygo 1.0): c.After(d) asked for a frame later; c.After(d, fn) runs fn then (returning a cancel func): change state in fn
		c.After(agRem + 20*time.Millisecond)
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
		p.RichText(r.X, r.Y+(r.H-f.h)/2, 0, f.spans...)
	})
}

// fades caches the spans of faded texts, by their width and spans.
var (
	fadesMu sync.Mutex
	fades   = map[string]fadeLayout{}
)

type fadeLayout struct {
	spans []ui.Span
	h     float32
}

// fadeSentinel keeps the advance of a rune that measures alone as
// nothing, as a space does: the layout trims trailing whitespace, not
// whitespace before a letter.
const fadeSentinel = "H"

func layoutFade(p *ui.Painter, width float32, spans []ui.Span) fadeLayout {
	w, h := p.MeasureText(0, spans...)
	if w <= width {
		return fadeLayout{spans, h}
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
			cw, _ := p.MeasureText(0, ch)
			if cw == 0 {
				// A rune alone loses the advance of a space, which the
				// layout trims at the end of the text: measure it before
				// a letter instead.
				if sentinel < 0 {
					probe := s
					probe.Text = fadeSentinel
					sentinel, _ = p.MeasureText(0, probe)
				}
				probe := s
				probe.Text = ch.Text + fadeSentinel
				adv, _ := p.MeasureText(0, probe)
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
				ch.Color = ch.Color.Alpha(max(f, 0) * max(f, 0))
				if ch.Color.A < 4 {
					return fadeLayout{out, h}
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
	return fadeLayout{out, h}
}
