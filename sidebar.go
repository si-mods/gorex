package main

import (
	"cmp"
	"encoding/json"
	"log"
	"strings"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"gorex/internal/layout"
	"gorex/internal/rex"
	"gorex/internal/theme"
	"gorex/locales"
)

// The sidebar of vertical tabs, as Rex's: at the left or the right of the
// window, as wide as the user drags it, and collapsible.
const (
	sidebarMinW     = 180
	sidebarMaxW     = 400
	sidebarDefaultW = 236
	sideRowH        = 32
	// panesMinW is the room the panes keep beside the sidebar.
	panesMinW = 320
)

const (
	placementAbove = "above"
	placementLeft  = "left"
	placementRight = "right"
	placementBelow = "below"
)

// placements are the values of TabPlacement, in the order of the settings'
// control: above, the left side, the right side, below.
var placements = []string{placementAbove, placementLeft, placementRight, placementBelow}

// isSidebarPlacement reports whether p puts the tabs in a vertical sidebar
// ("" defaults to the left sidebar).
func isSidebarPlacement(p string) bool {
	return p == "" || p == placementLeft || p == placementRight
}

// tabPlacement returns where the tabs go, defaulting "" to the left sidebar.
func tabPlacement() string {
	if prefs.TabPlacement == "" {
		return placementLeft
	}
	return prefs.TabPlacement
}

// sidebarRowH, sidebarLead, sidebarFont and sidebarGroupPad are the
// sidebar's metrics: the user's sidebar.* settings over the theme's over
// the constants (docs/DSK-007-sidebar-style.md, docs/DSK-008-theme.md).
func sidebarRowH() float32 {
	return cmp.Or(prefs.SidebarRowHeight, themeSidebar.RowHeight, sideRowH)
}

func sidebarLead() float32 {
	return cmp.Or(prefs.SidebarIndent, themeSidebar.Indent, sideLead)
}

// sidebarTabLead is a tab-level row's start padding: sidebarLead plus the
// sidebar.tabIndent of the user or the theme, so a project's tabs read
// under it.
func sidebarTabLead() float32 {
	return sidebarLead() + cmp.Or(prefs.SidebarTabIndent, themeSidebar.TabIndent)
}

func sidebarFont(def float32) float32 {
	return cmp.Or(prefs.SidebarFontSize, themeSidebar.FontSize, def)
}

func sidebarGroupPad() float32 {
	return cmp.Or(prefs.SidebarGroupPad, themeSidebar.GroupPad, groupPad)
}

// sidebarGrouping is sidebar.groupBy, "host" when the user and the theme
// leave it.
func sidebarGrouping() string { return cmp.Or(prefs.SidebarGroupBy, themeSidebar.GroupBy, "host") }

// sidebarIconsText tells whether sidebar.icons is "text": the rows' names
// with no program tiles, the folder glyph alone for a project.
func sidebarIconsText() bool { return cmp.Or(prefs.SidebarIcons, themeSidebar.Icons) == "text" }

// sidebarGroupFaced tells whether the current project's group draws its
// face: sidebar.groupBackground "none" leaves the group's rows on the
// sidebar's face, as every other project's.
func sidebarGroupFaced() bool {
	return cmp.Or(prefs.SidebarGroupFace, themeSidebar.GroupFace, "face") != "none"
}

// sidebarFillSel tells whether sidebar.selection is "fill": a quiet face
// fill on the chosen row instead of the glass pill.
func sidebarFillSel() bool { return cmp.Or(prefs.SidebarSelection, themeSidebar.Selection) == "fill" }

// sidebarChosen paints a sidebar row's chosen state: the glass pill as
// the other surfaces' chosen control, or the fill of sidebar.selection
// "fill", the row's face at tabActive with a radiusM corner.
func sidebarChosen(e ui.Element, k *colors, h float32, lifted bool) {
	if sidebarFillSel() {
		// TODO(mygo 1.0): .Radius(k.radius(radiusM)) became a field of a ui.Style made once, as the view runs once: if it changes, give Style a function, .Style(func() ui.Style { return ui.Style{…} }), reading signals
		paintFace(e, k, roleTabActiveBackground, k.tabActive).Style(ui.Style{Radius: k.radius(radiusM)})
		return
	}
	if lifted {
		liftedPill(e, k, h)
		return
	}
	glassPill(e, k, h)
}

func sidebarGroupEdge() float32 {
	return (sidebarGroupPad() + rowGap - groupGap) / 2
}

// sidebarChosenColors returns the palette that the content of a chosen
// sidebar row draws with: the ladder of the row's face when the row is
// painted at tabActive (sidebar.selection "fill", or the glass setting off).
// Under glass the pill is the system's material, which no setting colors.
func sidebarChosenColors(k *colors) *colors {
	if sidebarFillSel() || !glassOn() {
		return surface(k, roleTabActiveBackground).on(k)
	}
	return pillColors(k, k.pillFace, k.sideBarFace)
}

// sidebarHoverColors returns the palette that the content of a hovered
// sidebar row draws with: the ladder of tabHover, the face under glass.
func sidebarHoverColors(k *colors) *colors {
	if glassOn() {
		return surface(k, roleTabHoverBackground).on(k)
	}
	return k
}

// sidebarPalette is the palette with the user's sidebar colors applied:
// the last layer of the resolution (docs/DSK-008-theme.md). It returns a
// copy: the palettes are shared. The role names are internal/theme's
// allowlist; tokenRenames in settings.go migrates the names
// docs/DSK-007-sidebar-style.md first had.
func sidebarPalette(k *colors, dark bool) *colors {
	if len(prefs.SidebarColors) == 0 {
		return k
	}
	out := *k
	for token, raw := range prefs.SidebarColors {
		role, ok := sidebarRole(token)
		if !ok {
			continue
		}
		if col, ok := theme.ColorFor(raw, dark); ok {
			*roleField(&out, role) = col
		}
	}
	return &out
}

// sidebarRole returns the role a sidebar.colorCustomizations key names: a
// sideBar.* role of internal/theme's allowlist. The other roles are a
// theme's alone.
func sidebarRole(token string) (theme.Role, bool) {
	if !strings.HasPrefix(token, "sideBar.") {
		return 0, false
	}
	return theme.RoleByName(token)
}

// checkSidebarColors drops invalid sidebar.colorCustomizations entries of
// s at load and says why, once.
func checkSidebarColors(s *settings) {
	for token, raw := range s.SidebarColors {
		if _, ok := sidebarRole(token); !ok {
			log.Printf("gorex settings: sidebar.colorCustomizations: unknown token %q", token)
			delete(s.SidebarColors, token)
			continue
		}
		if !validStyleColor(raw) {
			log.Printf("gorex settings: sidebar.colorCustomizations: bad color for %q", token)
			delete(s.SidebarColors, token)
		}
	}
}

// validStyleColor reports whether raw is a value
// sidebar.colorCustomizations may hold: a hex color string, or an object
// whose "light" and "dark", where present, are hex color strings. A side
// that is absent overrides nothing of its appearance.
func validStyleColor(raw json.RawMessage) bool {
	var s string
	if json.Unmarshal(raw, &s) == nil {
		_, ok := theme.Hex(s)
		return ok
	}
	var pair struct {
		Light json.RawMessage `json:"light"`
		Dark  json.RawMessage `json:"dark"`
	}
	if json.Unmarshal(raw, &pair) != nil {
		return false
	}
	for _, side := range []json.RawMessage{pair.Light, pair.Dark} {
		if len(side) == 0 {
			continue
		}
		var v string
		if json.Unmarshal(side, &v) != nil {
			return false
		}
		if _, ok := theme.Hex(v); !ok {
			return false
		}
	}
	return true
}

func sidebarWidth() float32 {
	if w := prefs.SidebarWidth; w != 0 {
		return w
	}
	return sidebarDefaultW
}

// sidebarMax is how wide the sidebar may be in a window winW wide.
func sidebarMax(winW float32) float32 {
	return max(min(sidebarMaxW, winW-panesMinW), sidebarMinW)
}

// sidebarWidthIn is the sidebar's width in a window winW wide: the user's,
// unless the panes would lack room.
func sidebarWidthIn(winW float32) float32 {
	return min(sidebarWidth(), sidebarMax(winW))
}

// setTabPlacement places the tabs. A sidebar the user hid shows again when
// the tabs come back to it from a horizontal bar, lest the choice seem to
// do nothing.
func setTabPlacement(s *settings, place string) {
	if !isSidebarPlacement(s.TabPlacement) && isSidebarPlacement(place) {
		s.SidebarHidden = false
	}
	s.TabPlacement = place
}

// paneHeaders tells whether the panes show their headers: always, but
// when the user hid them and a sidebar at the left names the tabs.
func paneHeaders() bool {
	return !prefs.HidePaneHeaders || tabPlacement() != placementLeft || prefs.SidebarHidden
}

func (a *App) toggleSidebar() {
	if !isSidebarPlacement(tabPlacement()) {
		return
	}
	prefs.SidebarHidden = !prefs.SidebarHidden
	saveSettings()
	for _, o := range a.peers() {
		o.do(func() {})
	}
}

// sidebarMenuItem is the menu's Toggle Sidebar.
var sidebarMenuItem *mygo.MenuItem

// syncSidebarItem enables the menu's Toggle Sidebar while the tabs are in
// a sidebar.
func (a *App) syncSidebarItem() {
	if sidebarMenuItem != nil {
		sidebarMenuItem.SetEnabled(isSidebarPlacement(tabPlacement()))
	}
}

// sidebarLayout lays out the window with its tabs in a sidebar: the
// sidebar, the edge that resizes it, and the panes, under a title bar
// when the sidebar does not hold the window's controls: not when they are
// on its side, as the traffic lights on macOS are.
func (a *App) sidebarLayout(k *colors, right bool) {
	c := ui.Current()
	shown := !prefs.SidebarHidden
	row := ui.Row().Key("sidebar-layout").Style(ui.Style{Grow: 1, MinHeight: style.Px(0), Align: style.Stretch})
	// How open the sidebar is, from 0 to 1, as it shows and hides; and how
	// tall the bar over the panes, which the sidebar hides when it has the
	// window's controls; the controls on the right, as on Linux with a left
	// sidebar, keep it, as the panes' buttons would lie under them.
	var open float32
	if shown {
		open = 1
	}
	open = max(animated(row, "sidebar", open), 0)
	bar := !shown || right || ownControls || c.TitleBar().Right > 0
	barH := float32(gap)
	if bar {
		barH = titleH
	}
	barH = animated(row, "pane-bar", barH)
	// The panes' room changes as the sidebar and the bar move: their
	// terminals hold their size until both rest.
	// TODO(mygo 1.0): animations keyed on an element are gone: Jump, Velocity and Settled are methods of the *ui.Animated made once (see docs/ui/migration.md#animation)
	a.sidebarMoving = !row.Settled("sidebar") || !row.Settled("pane-bar")
	row.Children(func() {
		if !right {
			a.sidebarDrawer(k, false, open)
		}
		ui.Column().Style(ui.Style{Grow: 1, MinWidth: style.Px(0)}).Children(func() {
			ui.Column().Style(ui.Style{Height: style.Px(max(barH, 0)), NoShrink: true, Overflow: style.Clip}).Children(func() {
				// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
				if bar {
					a.paneBar(k, right, shown)
				} else {
					// The panes come up to the top, as the window's controls
					// are the sidebar's; the gap over them drags the window.
					ui.Box().Style(ui.Style{Height: style.Px(gap), NoShrink: true}).DragWindow()
				}
			})
			// The panes' gap on the sidebar's side is its edge's.
			side := gap * (1 - min(open, 1))
			left, end := float32(gap), float32(gap)
			if right {
				end = side
			} else {
				left = side
			}
			a.panes(k, left, end)
		})
		if right {
			a.sidebarDrawer(k, true, open)
		}
	})
}

// sidebarDrawer holds the sidebar and its edge, as open as open says: the
// sidebar slides out of sight under the window's side as it closes.
func (a *App) sidebarDrawer(k *colors, right bool, open float32) {
	c := ui.Current()
	if open <= 0.001 {
		return
	}
	// TODO(mygo 1.0): c.Size() returns a ui.Reader[ui.Size] (.Get().Width, .Get().Height) in 1.0: read it with Get in a binding to follow it
	winW, _ := c.Size()
	full := sidebarWidthIn(winW) + gap
	// TODO(mygo 1.0): .Width(full * min(open, 1)) became a field of a ui.Style made once, as the view runs once: if it changes, give Style a function, .Style(func() ui.Style { return ui.Style{…} }), reading signals
	drawer := ui.Row().Key("sidebar-drawer").Style(ui.Style{Width: style.Px(full * min(open, 1)), NoShrink: true})
	if open < 1 {
		// TODO(mygo 1.0): .Clip is a field of ui.Style now: put it in the element's Style where it is made, or give Style a function of the state
		drawer.Clip()
	}
	drawer.Children(func() {
		// TODO(mygo 1.0): .Width(full) became a field of a ui.Style made once, as the view runs once: if it changes, give Style a function, .Style(func() ui.Style { return ui.Style{…} }), reading signals
		in := ui.Row().Style(ui.Style{Position: style.Absolute, Top: style.Px(0), Bottom: style.Px(0), Width: style.Px(full), Align: style.Stretch})
		if right {
			// TODO(mygo 1.0): .Left is a field of ui.Style now: put it in the element's Style where it is made, or give Style a function of the state
			in.Left(0)
		} else {
			// TODO(mygo 1.0): .Right is a field of ui.Style now: put it in the element's Style where it is made, or give Style a function of the state
			in.Right(0)
		}
		in.Children(func() { a.sidebarParts(k, right) })
	})
}

// sidebarParts are the sidebar and its edge, the edge inside.
func (a *App) sidebarParts(k *colors, right bool) {
	if right {
		a.sidebarEdge(k, true)
		a.sidebar(k, true)
		return
	}
	a.sidebar(k, false)
	a.sidebarEdge(k, false)
}

// paneBar is the title bar over the panes beside a sidebar: the sidebar's
// buttons while it is hidden, and the room for the window's controls when
// the sidebar does not have them. Beside a shown left sidebar under own
// controls, it holds the title buttons too, as the sidebar's head has the
// space chip.
func (a *App) paneBar(k *colors, right, shown bool) {
	c := ui.Current()
	unified := shown && !right && ownControls
	// TODO(mygo 1.0): c.TitleBar() returns a ui.Reader[ui.TitleBar] in 1.0: read it with Get in a binding to follow it
	bar := c.TitleBar()
	left := float32(gap)
	if right || !shown {
		left = bar.Left
		if left == 0 {
			left = 12 // in full screen, or beside no controls
		} else {
			left += 14
		}
	}
	end := max(bar.Right, 10)
	if right && shown {
		end = 0
	}
	// TODO(mygo 1.0): .Padding(end) became a field of a ui.Style made once, as the view runs once: if it changes, give Style a function, .Style(func() ui.Style { return ui.Style{…} }), reading signals
	row := ui.Row().Style(ui.Style{Height: style.Px(titleH), NoShrink: true, Padding: style.Pad(0, end, 0, left), Gap: 14, Align: style.Center}).DragWindow()
	k, face, ok := themedFace(k, roleTitleBarBackground)
	if ok {
		paintFace(row, k, roleTitleBarBackground, face)
	}
	row.Children(func() {
		if !shown && !right {
			a.sidebarButton(k, false)
		}
		if !shown {
			a.spacePicker(k, false)
			a.projectPicker(k)
		}
		ui.Spacer()
		if !shown || unified {
			a.titleButtons(k, true, func() {
				if !shown {
					a.inboxButton(k, true)
				}
				if right {
					a.sidebarButton(k, true)
				}
			})
		}
		if !right || !shown {
			a.windowControls(k)
		}
	})
}

// sidebarButton shows and hides the sidebar.
func (a *App) sidebarButton(k *colors, right bool) {
	glyph := "panel-left"
	if right {
		glyph = "panel-right"
	}
	label := locales.SidebarHide()
	if prefs.SidebarHidden {
		label = locales.SidebarShow()
	}
	naturalIconButton(k, glyph, label, 30, 18).Tooltip(tip(label, &cmdSidebar)).OnClick(func() {
		a.toggleSidebar()
	})
}

// sidebar draws the sidebar: under the window's controls its buttons and
// the space picker, then the hosts, their projects and tabs
// (projectsList); the settings' button, New Project and the host's at its
// foot. With own controls on the left, its head holds the space picker
// beside the button, and the pane bar has the title buttons.
func (a *App) sidebar(k *colors, right bool) {
	c := ui.Current()
	k = sidebarPalette(k, c.Theme().Dark)
	// TODO(mygo 1.0): c.TitleBar() returns a ui.Reader[ui.TitleBar] in 1.0: read it with Get in a binding to follow it
	bar := c.TitleBar()
	picker := a.st != nil
	unified := !right && ownControls
	// TODO(mygo 1.0): c.Size() returns a ui.Reader[ui.Size] (.Get().Width, .Get().Height) in 1.0: read it with Get in a binding to follow it
	winW, _ := c.Size()
	// A theme's sideBar.background is the column's face under its rows,
	// and titleBar.background the face of its head, each with the text
	// of its lightness (docs/DSK-012-theme-shaders.md, New roles).
	// TODO(mygo 1.0): .Width(sidebarWidthIn(winW)) became a field of a ui.Style made once, as the view runs once: if it changes, give Style a function, .Style(func() ui.Style { return ui.Style{…} }), reading signals
	col := ui.Column().Style(ui.Style{Width: style.Px(sidebarWidthIn(winW)), NoShrink: true, MinHeight: style.Px(0)})
	k, face, ok := themedFace(k, roleSideBarBackground)
	if ok {
		paintFace(col, k, roleSideBarBackground, face)
	}
	col.Children(func() {
		head := ui.Row().Style(ui.Style{Height: style.Px(titleH), NoShrink: true, Gap: 2, Align: style.Center}).DragWindow()
		hk, face, ok := themedFace(k, roleTitleBarBackground)
		if ok {
			paintFace(head, hk, roleTitleBarBackground, face)
		}
		if right {
			// TODO(mygo 1.0): .Padding is a field of ui.Style now: put it in the element's Style where it is made, or give Style a function of the state
			head.Padding(0, max(bar.Right, 6), 0, 6)
		} else {
			left := bar.Left
			if left == 0 {
				left = 6
			} else {
				left += 14 // where the title bar has it when the sidebar hides
			}
			// TODO(mygo 1.0): .Padding is a field of ui.Style now: put it in the element's Style where it is made, or give Style a function of the state
			head.Padding(0, 6, 0, left)
		}
		head.Children(func() {
			k := hk
			a.sidebarButton(k, right)
			if unified {
				if picker {
					a.spacePicker(k, true)
				}
				return
			}
			ui.Spacer()
			a.titleButtons(k, false, nil)
			if right {
				a.windowControls(k)
			}
		})
		padR, padL := sideInsets(right)
		// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		if picker && !unified {
			// TODO(mygo 1.0): .Padding(padR) became a field of a ui.Style made once, as the view runs once: if it changes, give Style a function, .Style(func() ui.Style { return ui.Style{…} }), reading signals
			ui.Row().Style(ui.Style{NoShrink: true, Padding: style.Pad(0, padR, 4, padL)}).Children(func() { a.spacePicker(k, true) })
		}
		var inboxItems []inboxItem
		var inboxSum inboxSummary
		if a.inboxMode {
			inboxItems = a.inboxItems()
			inboxSum = summarizeInbox(inboxItems)
		}
		reachR, reachL := listReach(right)
		// TODO(mygo 1.0): .Margin(-reachR) became a field of a ui.Style made once, as the view runs once: if it changes, give Style a function, .Style(func() ui.Style { return ui.Style{…} }), reading signals
		// TODO(mygo 1.0): .Padding(padR + reachR) became a field of a ui.Style made once, as the view runs once: if it changes, give Style a function, .Style(func() ui.Style { return ui.Style{…} }), reading signals
		list := ui.ScrollView().Style(ui.Style{Grow: 1, MinHeight: style.Px(0), Margin: style.Pad(0, -reachR, 0, -reachL), Padding: style.Pad(2, padR+reachR, 6, padL+reachL)})
		a.sideList = list.Bounds()
		list.Children(func() {
			// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
			if a.inboxMode {
				a.inboxList(k, inboxItems, inboxSum, sidebarInboxSurface)
			} else {
				ui.Column().Style(ui.Style{Gap: 2}).Role(ui.RoleTabList).Label(locales.TabListLabel()).Children(func() {
					a.projectsList(k)
				})
			}
		})
		// TODO(mygo 1.0): .Padding(padR) became a field of a ui.Style made once, as the view runs once: if it changes, give Style a function, .Style(func() ui.Style { return ui.Style{…} }), reading signals
		ui.Row().Style(ui.Style{NoShrink: true, Padding: style.Pad(4, padR, 8, padL), Gap: 2, Align: style.Center}).Children(func() {
			if !unified {
				iconButton(k, "settings", locales.SidebarSettings(), 30, 16).Tooltip(tip(locales.SidebarSettings(), &cmdSettings)).OnClick(func() {
					a.openSettings()
				})
			}
			// New Project is an icon as the settings' is, its name in its
			// tooltip: a host's header has its + too, and ⇧⌘N.
			iconButton(k, "folder-plus", cmdNewProject.Title(), 30, 16).Tooltip(tip(cmdNewProject.Title(), &cmdNewProject)).OnClick(func() {
				a.later(a.openNewProject)
			})
			if a.inboxMode {
				a.inboxButtonWith(k, false, inboxItems, inboxSum)
			} else {
				a.inboxButton(k, false)
			}
			ui.Spacer()
			a.hostButton(k)
		})
	})
}

// sideInsets are the sidebar list's paddings on its right and its left:
// the side the panes are on, inner, has the gap of the sidebar's edge
// beyond it, so the list's rows, and the current project's face, keep as
// far from the panes as from the window's edge.
func sideInsets(right bool) (r, l float32) {
	const window, panes = 10, 10 - gap
	if right {
		return window, panes
	}
	return panes, window
}

// listReach is how far the sidebar list's box reaches past its insets on its
// right and its left, so that the scroll's clip holds the current project's
// face (the group pad past the rows) on the panes' side, where the inset
// is short of it. The list's padding grows by the same amount, so no row
// moves; the reach lies over the sidebar's edge, which has no content.
func listReach(right bool) (r, l float32) {
	pr, pl := sideInsets(right)
	return max(sidebarGroupPad()-pr, 0), max(sidebarGroupPad()-pl, 0)
}

// sidebarEdge is the sidebar's inner edge, which drags its width; a double
// click gives it its default width back.
func (a *App) sidebarEdge(k *colors, right bool) {
	c := ui.Current()
	e := ui.Column().Key("sidebar-edge").Style(ui.Style{Width: style.Px(gap), NoShrink: true, Cursor: style.CursorResizeColumn, ZIndex:
	// Over the list, whose box reaches over the edge (listReach), so the
	// edge keeps its whole width for the pointer.
	1}).Role(ui.RoleSplitter).Label(locales.SidebarEdge())

	// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
	if prefs.SidebarHidden || right || ownControls || c.TitleBar().Right > 0 {
		if tk, face, ok := themedFace(k, roleTitleBarBackground); ok {
			e.Children(func() {
				top := ui.Box().Style(ui.Style{Height: style.Px(titleH), NoShrink: true})
				paintFace(top, tk, roleTitleBarBackground, face)
			})
		}
	}
	// The width follows the pointer from where the drag began, so that the
	// edge comes back under it after a bound stopped it.
	// TODO(mygo 1.0): c.Size() returns a ui.Reader[ui.Size] (.Get().Width, .Get().Height) in 1.0: read it with Get in a binding to follow it
	winW, _ := c.Size()
	// TODO(mygo 1.0): Dragged is gone: .Draggable(offset, ui.DraggableOptions{…}) with a *ui.Signal[ui.Point], .OnDragging(fn)
	if dx, _, ok := e.Dragged(); ok {
		if !a.edgeDrag {
			a.edgeDrag, a.edgeFrom, a.edgeMoved = true, sidebarWidthIn(winW), 0
		}
		if right {
			dx = -dx
		}
		a.edgeMoved += dx
		if a.edgeMoved != 0 {
			prefs.SidebarWidth = min(max(a.edgeFrom+a.edgeMoved, sidebarMinW), sidebarMax(winW))
		}
	} else {
		a.edgeDrag = false
	}
	// TODO(mygo 1.0): DragEnded() is gone: use .OnDragging(func(bool) { … })
	if _, _, ok := e.DragEnded(); ok {
		saveSettings()
	}
	// TODO(mygo 1.0): DoubleClicked() is gone: use .OnPointer and the event's click count
	if e.DoubleClicked() {
		prefs.SidebarWidth = 0
		saveSettings()
	}
	// TODO(mygo 1.0): Hovered() is gone: style the hover with Style's Hover, or follow it with .OnHover(func(in bool) { … })
	// TODO(mygo 1.0): Dragging() is gone: use .OnDragging(func(bool) { … })
	// TODO(mygo 1.0): Pressed() is gone: style the press with Style's Pressed, or use .OnPointer
	if e.Hovered() || e.Dragging() || e.Pressed() {
		e.Draw(func(p *ui.Painter, r ui.Rect) {
			p.Fill(ui.Rect{X: r.X + r.W/2 - 1.5, Y: r.Y + r.H/2 - 18, W: 3, H: 36}, k.iconMuted.Alpha(0.6), 1.5)
		})
	}
}

// sidebarTab draws a tab in the sidebar: the tiles of its panes' programs,
// its name and detail, and its close button or activity.
// lifted draws the active tab's pill over its project's group face.
func (a *App) sidebarTab(k *colors, i int, t *Tab, reserve float32, lifted bool) {
	c := ui.Current()
	active := i == a.active
	// Keyed by the tab's lasting ID, as spaceTab keys it: as the window
	// goes to show another space, the rows of both stay, not close and
	// open again.
	// TODO(mygo 1.0): .Height(sidebarRowH()) became a field of a ui.Style made once, as the view runs once: if it changes, give Style a function, .Style(func() ui.Style { return ui.Style{…} }), reading signals
	// TODO(mygo 1.0): .Padding(sidebarTabLead()) became a field of a ui.Style made once, as the view runs once: if it changes, give Style a function, .Style(func() ui.Style { return ui.Style{…} }), reading signals
	// TODO(mygo 1.0): .Radius(pillRadius(k, sidebarRowH(), k.radius(radiusM))) became a field of a ui.Style made once, as the view runs once: if it changes, give Style a function, .Style(func() ui.Style { return ui.Style{…} }), reading signals
	// TODO(mygo 1.0): Selected is gone: .AccessSelected(v) tells assistive technology, and a Checked style (with .Checked(v)) shows it
	e := ui.Row().Key("tab-" + t.UID).Style(ui.Style{Height: style.Px(sidebarRowH()), NoShrink: true, Padding: style.Pad(0, 6, 0, sidebarTabLead()), Gap: sideGap, Align: style.Center, Radius: pillRadius(k, sidebarRowH(), k.radius(radiusM))}).
		Role(ui.RoleTab).Selected(active)
	name, detail := t.label()
	_, _, _, agActive := t.agentBadgeAt(c.Now())
	e.Label(tabAccessLabel(name, detail, agActive))
	ck := k // the palette of the row's content, paired with its face
	// TODO(mygo 1.0): Hovered() is gone: style the hover with Style's Hover, or follow it with .OnHover(func(in bool) { … })
	if active {
		sidebarChosen(e, k, sidebarRowH(), lifted)
		ck = sidebarChosenColors(k)
		// A tab chosen otherwise than in the list, as by its keys, scrolls
		// into view, once: the list scrolls freely after.
		if a.revealed != t {
			a.revealed = t
			// TODO(mygo 1.0): .ScrollIntoView takes ui.ScrollIntoViewOptions{Align: …} in 1.0 (zero: as little as shows it) and returns nothing
			e.ScrollIntoView()
		}
	} else if e.Hovered() {
		paintFace(e, k, roleTabHoverBackground, hoverFace(k))
		ck = sidebarHoverColors(k)
	}
	a.tabEvents(e, k, i, t)
	// TODO(mygo 1.0): Hovered() is gone: style the hover with Style's Hover, or follow it with .OnHover(func(in bool) { … })
	hovered := e.Hovered()
	e.Children(func() {
		// The tiles take the room of the widest tab's, so that the names
		// line up; sidebar.icons "text" leaves the room bare.
		// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		if !sidebarIconsText() {
			ui.Box().Style(ui.Style{Width: style.Px(reserve), NoShrink: true}).Children(func() { a.tiles(ck, t) })
		} else {
			ui.Box().Style(ui.Style{Width: style.Px(reserve), NoShrink: true})
		}
		a.tabRest(ck, t, active, hovered)
	})
}

// tilesReserve is the room the tiles of a sidebar row take: that of the
// tab with the most panes, each tile past the first peeking out by
// tileStep, so that the names of every row line up. sidebar.icons "text"
// draws no tiles, so the room shrinks to a tile's, under the projects'
// folder glyphs.
func tilesReserve(tabs []*Tab) float32 {
	if sidebarIconsText() {
		return tileSlot
	}
	most := 1
	for _, t := range tabs {
		most = max(most, min(len(t.panes()), 3))
	}
	return float32(tileSlot + tileStep*(most-1))
}

// hostSectionIcon is the icon of a host's machine before its name in the
// sidebar, as the iOS app's spaces show it. A remote host that is not
// connected has a dot of its state on it, as on the host's button: not
// while it makes its first attempt, as every launch does.
func (a *App) hostSectionIcon(k *colors, h *hostConn) {
	glyph := ""
	if h == nil {
		_, _, glyph = a.hostIdentity()
	} else {
		glyph = h.remoteGlyph()
	}
	box := ui.Box().Style(ui.Style{Width: 15, Height: 15, NoShrink: true}).Children(func() {
		glyphIcon(glyph, 15, k.textMuted)
		// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		if h != nil && h.state != hostConnected && h.state != hostConnecting {
			// TODO(mygo 1.0): .Radius(k.capsule(7)) became a field of a ui.Style made once, as the view runs once: if it changes, give Style a function, .Style(func() ui.Style { return ui.Style{…} }), reading signals
			ui.Box().Style(ui.Style{Position: style.Absolute, Right: -2, Bottom: -2, Width: 7, Height: 7, Radius: k.capsule(7), Background: hostDot(k, h)})
		}
	})
	if h != nil {
		label, _, _ := hostStatus(h)
		box.Tooltip(label)
	}
}

// spaceTabWithAgent is a tab of a session the window does not show, in the
// host view: its tiles and its name, as the window's tabs show, but neither
// chosen nor dragged; s is its panes' most urgent record, whose dot ends the
// row as a shown tab's does. It reports whether it was clicked.
func spaceTabWithAgent(k *colors, key, name, detail, agent string, agentRem time.Duration, s *rex.ProgramStatus, reserve float32, tiles func()) bool {
	c := ui.Current()
	if agent != "" && agentRem > 0 {
		// TODO(mygo 1.0): c.After(d) asked for a frame later; c.After(d, fn) runs fn then (returning a cancel func): change state in fn
		c.After(agentRem + 20*time.Millisecond)
	}
	lbl := tabAccessLabel(name, detail, agent != "")
	// TODO(mygo 1.0): .Height(sidebarRowH()) became a field of a ui.Style made once, as the view runs once: if it changes, give Style a function, .Style(func() ui.Style { return ui.Style{…} }), reading signals
	// TODO(mygo 1.0): .Padding(sidebarTabLead()) became a field of a ui.Style made once, as the view runs once: if it changes, give Style a function, .Style(func() ui.Style { return ui.Style{…} }), reading signals
	// TODO(mygo 1.0): .Radius(pillRadius(k, sidebarRowH(), k.radius(radiusM))) became a field of a ui.Style made once, as the view runs once: if it changes, give Style a function, .Style(func() ui.Style { return ui.Style{…} }), reading signals
	e := ui.Row().Key("tab-" + key).Style(ui.Style{Height: style.Px(sidebarRowH()), NoShrink: true, Padding: style.Pad(0, 6, 0, sidebarTabLead()), Gap: sideGap, Align: style.Center, Radius: pillRadius(k, sidebarRowH(), k.radius(radiusM)), Cursor: style.CursorPointer}).Role(ui.RoleButton).Label(lbl)
	if anim := motion(); anim != nil {
		// TODO(mygo 1.0): transitions are Style's Transition (a *ui.Transition), Enter and Exit in 1.0
		// TODO(mygo 1.0): an element's transition is Style's Transition (&ui.Transition{…}, naming what animates: Colors, Opacity, Pose…), Enter and Exit in 1.0; a zero Animation is ui.Smooth's spring (see docs/ui/migration.md#animation)
		e.Transition(exitIn(ui.ElementTransition{Animation: anim, Position: true, Enter: tabMotion, Exit: tabMotion}, durExitMove))
	}
	// TODO(mygo 1.0): Hovered() is gone: style the hover with Style's Hover, or follow it with .OnHover(func(in bool) { … })
	if e.Hovered() {
		paintFace(e, k, roleTabHoverBackground, hoverFace(k))
		k = sidebarHoverColors(k)
	}
	e.Children(func() {
		// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		if !sidebarIconsText() {
			ui.Box().Style(ui.Style{Width: style.Px(reserve), NoShrink: true}).Children(tiles)
		} else {
			ui.Box().Style(ui.Style{Width: style.Px(reserve), NoShrink: true})
		}
		ui.Box().Style(ui.Style{Grow: 1, MinWidth: style.Px(0), Height: 18}).Draw(func(p *ui.Painter, r ui.Rect) {
			fadeText(p, r, tabLabel(name, detail, k.textMuted, k.textFaint))
		})
		if hasTrailingStatusDot(s) {
			statusDot(k, s, 5.5).Label(statusTip(s))
		}
	})
	// TODO(mygo 1.0): Clicked() is gone: run the code in .OnClick(func() { … })
	return e.Clicked()
}

// savedTabLabel is how a tab of a layout names itself, and the program
// of its tile, from what the layout keeps: its name, else its focused
// pane's, else the program that ran there, else the pane's folder.
func savedTabLabel(t savedTab) (string, program) {
	n := focusedLeaf(t)
	prog := shellTile
	if pr, ok := extProgram(n); ok {
		prog = pr
	} else if n.Prog != "" {
		prog = programOf(n.Prog)
	}
	return cmp.Or(t.Name, n.Name, prog.Name, folderName(n.Dir), "Shell"), prog
}

// savedTabFace is how a tab of a layout no window shows names itself, and
// the program of its tile, as the window's tab would: from what its
// machine's last session list (infos) says of its focused pane's session,
// the title its program set, the program and its folder; else from what
// the layout keeps (savedTabLabel). A tab its user named keeps the name
// but still takes its icon from the session. No pane attaches for it.
func savedTabFace(t savedTab, infos map[string]rex.SessionInfo) (name, detail string, prog program) {
	name, prog = savedTabLabel(t)
	n := focusedLeaf(t)
	in, ok := infos[n.SID]
	if _, isExt := extProgram(n); n.SID == "" || isExt || !ok || in.Exited {
		return name, "", prog
	}
	p := &Pane{SID: n.SID, Name: n.Name, info: in, startDir: n.Dir}
	if t.Name != "" {
		return t.Name, "", p.program()
	}
	name, detail = p.label()
	return name, detail, p.program()
}

// focusedLeaf is the pane of tab t that has the focus, as the layout
// keeps it: its focused float, else its focused tiled pane, else its
// first.
func focusedLeaf(t savedTab) savedNode {
	if f := t.FocusFloat - 1; f >= 0 && f < len(t.Floats) && t.Floats[f].Pane != nil {
		return *layout.FirstLeaf(t.Floats[f].Pane)
	}
	if t.Root != nil {
		if l := layout.Leaves(t.Root); t.Focus >= 0 && t.Focus < len(l) {
			return *l[t.Focus]
		}
	}
	if r := t.Roots(); len(r) > 0 {
		return *layout.FirstLeaf(r[0])
	}
	return savedNode{}
}
