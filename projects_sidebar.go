package main

import (
	"cmp"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"gorex/internal/layout"
	"gorex/internal/rex"
	"gorex/locales"
)

// The sidebar of projects (docs/MOD-002-projects.md, "Sidebar"): the space picker
// atop, then each host the user added, with its PROJECTS of the space
// shown, in order of last use, those older than olderAfter under a folded
// Older, and its tabs with no project, which every space shows. A project
// expands to its tabs; the window's project lists the window's own tabs,
// which are chosen, dragged and renamed as tabs are.

// olderAfter is how long a project goes unused before it goes under
// Older.
const olderAfter = 30 * 24 * time.Hour

// projectRowH() is the height of a project's row: a tab's, so that a
// project and its tabs are rows of one rhythm, and their pills, and the
// current project's face, share one radius.
func projectRowH() float32 { return sidebarRowH() }

// openKey names a row of the sidebar that opens and closes, in
// settings.Open.
func openKey(h *hostConn, id string) string { return hostKey(h) + "/" + id }

// rowOpen tells whether the row of key is open: as the user left it, else
// as def says.
func rowOpen(key string, def bool) bool {
	if open, ok := prefs.Open[key]; ok {
		return open
	}
	return def
}

// hasRowOpen tells whether the user, or a project left, set key's row.
func hasRowOpen(key string) bool { _, ok := prefs.Open[key]; return ok }

// setRowOpen opens or closes the row of key, for this client.
func setRowOpen(key string, open bool) {
	if prefs.Open == nil {
		prefs.Open = map[string]bool{}
	}
	prefs.Open[key] = open
	saveSettings()
}

// hostShown tells whether host h, nil for this machine, shows in the
// sidebar for space: hidden hosts never show; otherwise this machine
// always shows, and another host shows while it is connected or keeps a
// project of the space, or waits for an adoption.
func (a *App) hostShown(h *hostConn, space string) bool {
	if a.st != nil && a.st.hostHiddenInSpace(h, space) {
		return false
	}
	if h == nil || h.current() != nil || a.st == nil {
		return true
	}
	for _, w := range a.st.hostWorkspaces(h) {
		if w.Dir != "" && w.Space == space {
			return true
		}
	}
	return len(a.st.waitingOn(h)) > 0
}

// projectsOf are host h's projects of space, in order of last use, and
// apart those not used for olderAfter.
func (a *App) projectsOf(h *hostConn, space string) (recent, older []*Workspace) {
	if a.st == nil {
		return nil, nil
	}
	for _, w := range sortedWorkspaces(a.st.hostWorkspaces(h)) {
		if w.Dir == "" || w.Space != space {
			continue
		}
		if !w.Used.IsZero() && time.Since(w.Used) > olderAfter && w != a.ws {
			older = append(older, w)
		} else {
			recent = append(recent, w)
		}
	}
	return recent, older
}

// projectsList is the sidebar's list (docs/MOD-002-projects.md, "Sidebar"): each
// host shown, as a section header, then its projects of the space, flush
// with it, those not used for olderAfter under Older, the adoptions that
// wait for it, and its tabs with no project, as a group like a project.
func (a *App) projectsList(k *colors) {
	if a.st == nil {
		tabs := slices.Clone(a.tabs)
		reserve := tilesReserve(tabs)
		for i, t := range tabs {
			a.sidebarTab(k, i, t, reserve, false)
		}
		return
	}
	space := shownSpace()
	reserve := tilesReserve(a.tabs)
	shown := 0
	// TODO(mygo 1.0): this loop runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
	for _, h := range a.allHosts() {
		if !a.hostShown(h, space) {
			continue
		}
		shown++
		items := func() {
			recent, older := a.projectsOf(h, space)
			np := a.st.noProjectOf(h)
			npShown := np != nil && (np.tabCount() > 0 || np == a.ws)
			for _, w := range recent {
				a.projectGroup(k, w, reserve)
			}
			if len(older) > 0 {
				key := openKey(h, "older")
				open := rowOpen(key, false)
				a.foldRow(k, key, locales.ProjectsOlder(), fmt.Sprint(len(older)), open, reserve).OnClick(func() {
					setRowOpen(key, !open)
					a.invalidate()
				})
				if open {
					for _, w := range older {
						a.projectGroup(k, w, reserve)
					}
				}
			}
			for _, ad := range a.st.waitingOn(h) {
				a.waitingRow(k, h, ad, reserve)
			}
			// Tabs with no project shows while it has a tab, or the
			// window shows it.
			if npShown {
				a.projectGroup(k, np, reserve)
			}
		}
		// sidebar.groupBy "flat" lists every host's items without the
		// host's section header and body (docs/DSK-007-sidebar-style.md).
		if sidebarGrouping() == "flat" {
			items()
			continue
		}
		ui.Column().Key("host-body-"+hostKey(h)).Style(style.Gap(rowGap), style.Padding(0, 0, 10, 0)).Children(func() {
			a.hostHeader(k, h)
			items()
		})
	}
	// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
	if shown == 0 {
		ui.Column().Key("space-no-hosts").Style(style.Gap(8), style.Padding(20, 12), style.Align(style.Center)).Children(func() {
			// TODO(mygo 1.0): .TextColor(k.textMuted) became a field of a ui.Style made once, as the view runs once: if it changes, give Style a function, .Style(func() ui.Style { return ui.Style{…} }), reading signals
			ui.Text(locales.SpaceNoHosts()).Style(style.FontSize(fontFootnote), style.TextColor(k.textMuted))
			// TODO(mygo 1.0): linkButton no longer takes a context: give the key to the element it makes with .Key
			linkButton(k, locales.SpaceEdit()).OnClick(func() {
				a.later(func() {
					a.spaces.dialog, a.spaces.names = "edit", map[string]string{}
					a.spaces.editHosts, a.spaces.editHostsOpen = space, true
				})
			})
		})
	}
}

// hostHeaderH is the height of a host's section header.
const hostHeaderH = 24

// hostHeader is a host's section header over its projects, as the
// sidebar's other section labels: its name, small and in capitals, its
// state's dot, "offline" while it is away, and the + that makes a project
// there (the folder sheet on that host). Its menu renames it (its alias)
// and opens a tab with no project there. A host away is greyed.
func (a *App) hostHeader(k *colors, h *hostConn) {
	name, key := a.hostName(h), hostKey(h)
	away := h != nil && h.current() == nil
	rowStyle := style.Of(style.Height(hostHeaderH), style.NoShrink(true), style.Padding(4, 4, 0, 8), style.Gap(6), style.Align(style.Center))
	if anim := motion(); anim != nil {
		tr := ui.Transition{Animation: *anim, Position: true}
		rowStyle = style.Of(rowStyle, ui.Animate(&tr))
	}
	dragOver := ui.NewSignal(false)
	row := ui.Row().Key("host-" + key).Style(rowStyle).Style(style.Dynamic(func() style.Attr {
		if dragOver.Get() {
			return style.Of(style.Radius(pillRadius(k, hostHeaderH, k.radius(radiusM))), style.BorderWidth(1.5), style.BorderColor(k.busy.Alpha(0.6)))
		}
		return style.Attr{}
	})).Role(ui.RoleHeading).Label(name)
	// A tab of another host's dropped on it asks to teleport there.
	row.OnDrop(func(dragged *Tab, _ ui.Point) {
		if teleportsTo(dragged, h) {
			a.askTeleport(dragged, h)
		}
	})
	row.OnDragOver(func(dragged *Tab, over bool) {
		dragOver.Set(over && teleportsTo(dragged, h))
	})
	row.ContextMenu(func(m *ui.Menu) { a.hostMenu(m, h) })
	row.Children(func() {
		ui.Text(strings.ToUpper(name)).Style(style.FontSize(sidebarFont(fontCaption)), style.FontWeight(700), style.TextColor(k.textFaint), style.MaxLines(1), style.Ellipsis("…"), style.MinWidth(0))
		dotStyle := style.Of(style.Width(6), style.Height(6), style.Radius(k.capsule(6)), style.NoShrink(true))
		switch {
		case !away:
			dotStyle = style.Of(dotStyle, style.Background(k.textFaint))
		case h.state == hostConnecting:
			dotStyle = style.Of(dotStyle, style.BorderWidth(1))
			dotStyle = style.Of(dotStyle, style.BorderColor(k.textFaint))
		default:
			dotStyle = style.Of(dotStyle, style.BorderWidth(1))
			dotStyle = style.Of(dotStyle, style.BorderColor(hostDot(k, h)))
		}
		dot := ui.Box().Style(dotStyle)
		if h != nil {
			label, _, _ := hostStatus(h)
			dot.Role(ui.RoleImage).Label(label).Tooltip(label)
		}
		// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		if away {
			// TODO(mygo 1.0): .TextColor(k.textFaint) became a field of a ui.Style made once, as the view runs once: if it changes, give Style a function, .Style(func() ui.Style { return ui.Style{…} }), reading signals
			ui.Text(locales.ProjectsOfflineLabel()).Style(style.FontSize(sidebarFont(fontCaption)), style.TextColor(k.textFaint), style.MaxLines(1), style.NoShrink(true))
		}
		ui.Spacer()
		// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		if away {
			ui.Box().Style(style.Width(20), style.Height(20), style.NoShrink(true))
			return
		}
		label := locales.ProjectsNewOn(name)
		iconButton(k, "plus", label, 20, 13).Tooltip(label).OnClick(func() {
			a.later(func() { a.openNewProjectOn(h) })
		})
	})
	if away {
		dimmed(row, 0.55)
	}
}

// hostMenu is a host's menu: Rename… (its alias, a remote host's) and New
// Tab with No Project.
func (a *App) hostMenu(m *ui.Menu, h *hostConn) {
	if h != nil {
		m.Item(locales.HostRename()).OnClick(func() {
			a.laterService(func() { a.renameHostAlias(h) })
		})
	}
	m.Item(cmdNewSession.Title()).Disabled(h != nil && h.current() == nil).OnClick(func() {
		a.laterService(func() { a.newNoProjectTab(h) })
	})
	if h != nil {
		m.Submenu(locales.HostsIcon(), func(m *ui.Menu) { a.hostIconMenu(m, h) })
	}
}

// renameHostAlias opens the field that renames host h's alias, on the
// Hosts page of Settings, which keeps it.
func (a *App) renameHostAlias(h *hostConn) {
	a.openSettingsAt("hosts")
	hostsUI.renaming, hostsUI.alias, hostsUI.aliasFocus = h.ID, h.label(), false
}

// newNoProjectTab opens a tab with no project on host h, at its home.
func (a *App) newNoProjectTab(h *hostConn) {
	dir := ""
	if h == nil {
		dir = a.homeOf(nil)
	}
	a.newTabOn(h, dir)
}

// projectRow is a project's row, and the header of a host's No Project
// group (named so, open at first), flush with the host's header: its folder
// tile, its name and the chevron of its state (none with no tab and no
// quick-launcher row); under the pointer and while it is shown, the + that
// opens a tab in it, after the chevron. Its folder shows in the title bar
// while it is shown. A click shows it, and on the project shown opens or
// closes its rows. A host's offline copy shows greyed, and opens nothing.
func (a *App) projectRow(k *colors, w *Workspace, reserve float32) {
	key := openKey(w.host, w.ID)
	shown := w == a.ws
	open := rowOpen(key, shown || w.Dir == "")
	name := projectDisplayName(w)
	n := w.tabCount()
	offline := w.offline()
	agents := a.projectLaunchers(w)
	hasChildren := n > 0 || len(agents) > 0
	chosen := shown && (!open || n == 0)
	rowStyle := style.Of(
		style.Height(projectRowH()),
		style.NoShrink(true),
		style.Padding(0, 4, 0, sidebarLead()),
		style.Gap(sideGap),
		style.Align(style.Center),
		style.Radius(pillRadius(k, projectRowH(), k.radius(radiusM))),
		style.Cursor(style.CursorPointer),
	)
	if anim := motion(); anim != nil {
		tr := exitIn(ui.Transition{Animation: *anim, Position: true, Opacity: true}, durExitMove)
		rowStyle = style.Of(rowStyle, ui.Animate(&tr))
		rowStyle = style.Of(rowStyle, style.Enter(tabMotion))
		rowStyle = style.Of(rowStyle, style.Exit(tabMotion))
	}
	if !chosen && !offline {
		rowStyle = style.Of(rowStyle, style.Hover(style.Background(hoverFace(k))))
	}
	dragOver := ui.NewSignal(false)
	hovered := ui.NewSignal(false)
	row := ui.Row().Key("project-" + key).Style(rowStyle).Style(style.Dynamic(func() style.Attr {
		if dragOver.Get() {
			return style.Of(style.BorderWidth(1.5), style.BorderColor(k.busy.Alpha(0.6)))
		}
		return style.Attr{}
	})).Role(ui.RoleButton).Expanded(open).Label(name + spacedComma(workspaceDetail(w, a, n)))
	row.OnHover(func(in bool) { hovered.Set(in) })
	// One row is filled, as chosen: the active tab, under the project that
	// holds it, which shows as current by its weight and dot alone; the
	// project's own row while its tabs are closed or it has none. Hover is
	// the lighter face (DESIGN.md).
	ck := k // the palette of the row's content, paired with its face
	if chosen {
		sidebarChosen(row, k, projectRowH(), open && hasChildren && sidebarGroupFaced())
		ck = sidebarChosenColors(k)
	}
	// A tab of the window's dropped on a project of its host moves there,
	// with its panes and their processes.
	row.OnDrop(func(dragged *Tab, _ ui.Point) {
		if a.canMoveTab(dragged, w) {
			a.later(func() { a.moveTabToSpace(dragged, w) })
		}
	})
	row.OnDragOver(func(dragged *Tab, over bool) {
		dragOver.Set(over && a.canMoveTab(dragged, w))
	})
	if !offline {
		row.ContextMenu(func(m *ui.Menu) { a.projectMenu(m, w) })
	}
	row.Children(func() {
		// The project's folder tile stands over its tabs' tiles, and its name
		// over their titles.
		leadRoom(reserve, projectRowH()).Children(func() { projectFolderTile(ck, w.Color, w.Icon) })
		renaming := shown && a.wsRenaming && w.Dir != ""
		if renaming {
			a.workspaceRenameField(ck, w.Name)
		} else {
			weight := 500
			if shown {
				weight = 600
			}
			ui.Text(name).Style(style.FontSize(sidebarFont(fontBody)), style.FontWeight(style.Weight(weight)), style.TextColor(ck.text.Alpha(0.85)), style.MaxLines(1), style.Ellipsis("…"), style.Grow(1), style.MinWidth(0))
			if s := a.st.status(w); s != nil && s.State == "error" {
				statusDot(ck, s, 7).Label(statusTip(s))
			}
		}
		// The chevron, at the end of the row before the +, opens and closes
		// the rows under any project, as a click on the row of the one shown
		// does. A project with no tabs and no quick-launcher row has none:
		// there is nothing to open.
		if hasChildren {
			fold := disclosureChevron(ck, open, projectRowH()).
				Style(style.Cursor(style.CursorPointer)).Role(ui.RoleDisclosure).Expanded(open).Label(locales.ProjectsTabsOf(name))
			fold.OnClick(func() {
				setRowOpen(key, !open)
				a.invalidate()
			})
		}
		if renaming {
			return
		}
		homeActive := a.homeProject == w && w.Dir != ""
		if !offline && w.Dir != "" {
			ui.Show(func() bool { return hovered.Get() || shown || homeActive }, func() {
				homeLabel := locales.ProjectHome()
				drawIconButton(ck, "house", homeLabel, 20, 12, homeActive, false, nil).Tooltip(homeLabel).OnClick(func() {
					a.later(func() { a.openProjectHome(w) })
				})
			})
		}
		if !offline {
			ui.Show(func() bool { return hovered.Get() || shown }, func() {
				label := locales.ProjectsNewTabIn(name)
				iconButton(ck, "plus", label, 20, 13).Tooltip(tip(label, &cmdNewTab)).OnClick(func() {
					a.later(func() { a.newTabIn(w) })
				})
			})
		}
	})
	if offline {
		dimmed(row, 0.5)
		row.Tooltip(locales.ProjectsOffline(a.hostName(w.host)))
	}
	row.OnClick(func() {
		if !offline && !shown {
			// The click opens the project's tabs, and no other project's
			// closes.
			setRowOpen(key, true)
			a.later(func() { a.showWorkspace(w) })
		} else if shown {
			setRowOpen(key, !open)
			a.invalidate()
		}
	})
	if !open || !hasChildren {
		return
	}
	// The tabs come under their project with their tiles where its folder
	// is, not one step in. The list folds open and shut as a whole, as a
	// tab does: its rows' own motion runs only in a list that stays.
	listStyle := style.Gap(rowGap)
	if anim := motion(); anim != nil {
		tr := exitIn(ui.Transition{Animation: *anim, Position: true, Opacity: true}, durExitMove)
		listStyle = style.Of(listStyle, ui.Animate(&tr))
		listStyle = style.Of(listStyle, style.Enter(tabMotion))
		listStyle = style.Of(listStyle, style.Exit(tabMotion))
	}
	list := ui.Column().Key("project-tabs-" + key).Style(listStyle)
	if offline {
		dimmed(list, 0.5)
	}
	list.Children(func() {
		if shown {
			for i, t := range slices.Clone(a.tabs) {
				a.sidebarTab(k, i, t, reserve, true)
			}
		} else {
			a.workspaceTabs(k, w, reserve, offline)
		}
		// The New Tab row only under the shown project's rows; the others'
		// new tabs come from the + of their rows.
		if len(agents) > 0 {
			a.projectNewTabRow(k, w, agents, reserve)
		}
	})
}

// projectDisplayName returns w's sidebar display name, using the localized
// No Project label when w is not backed by a folder.
func projectDisplayName(w *Workspace) string {
	if w.Dir == "" {
		return locales.ProjectsNoProject()
	}
	return w.Name
}

// projectLaunchers returns the installed agent CLIs to offer on workspace
// w's New Tab row: only for the shown workspace (project or No Project)
// when online.
func (a *App) projectLaunchers(w *Workspace) []rex.AgentInfo {
	if w != a.ws || w.offline() {
		return nil
	}
	return a.agentsOf(w.host)
}

// projectGroup draws project w's row and its tabs. The project shown with
// its rows open has a face of its own behind them, its active tab's pill
// lifted over it (liftedPill): it tells where the window is, and which
// tabs are that project's. The face reaches groupPad past the rows on every
// side, so nothing in it moves as it comes and goes, and its corners are the pills' plus that
// pad, so that both share one centre. With Animation off the face comes and
// goes at once.
func (a *App) projectGroup(k *colors, w *Workspace, reserve float32) {
	// Every project has the room of the face, so that choosing another moves
	// nothing: only the face's color comes and goes, fading.
	gStyle := style.Of(style.Gap(rowGap), style.Radius(pillRadius(k, sidebarRowH(), k.radius(radiusM))+sidebarGroupPad()), style.Padding(sidebarGroupPad()), style.Margin(-sidebarGroupEdge(), -sidebarGroupPad(), -sidebarGroupEdge(), -sidebarGroupPad()))
	if anim := motion(); anim != nil {
		tr := ui.Transition{Animation: *anim, Colors: true}
		gStyle = style.Of(gStyle, ui.Animate(&tr))
	}
	g := ui.Column().Key("group-" + openKey(w.host, w.ID)).Style(gStyle)
	if w == a.ws && rowOpen(openKey(w.host, w.ID), true) && (w.tabCount() > 0 || len(a.projectLaunchers(w)) > 0) && sidebarGroupFaced() {
		paintFace(g, k, roleActiveGroupBackground, k.groupFace)
		k = surface(k, roleActiveGroupBackground).on(k) // what the group holds reads on its face
	} else {
		g.Style(style.Background(k.groupFace.Alpha(0)))
	}
	g.Children(func() { a.projectRow(k, w, reserve) })
}

// groupPad is the room between the current project's face and its rows,
// the user's sidebar.groupPadding over it (sidebarGroupPad); groupEdge the
// face's reach above and below them in the layout, short of the pad by
// enough that groupGap stays between the face and the rows of the projects
// next to it (sidebarGroupEdge).
const (
	groupPad = 4
	groupGap = 2
)

// rowGap is the room between the sidebar's rows, so that two filled
// ones, a hovered and the chosen, never touch.
const rowGap = 4

// The rows of the sidebar under a host's header, its projects', Older's
// and their tabs', start at one leading edge: sideLead in, then the room
// of the tabs' tiles (tilesReserve), where a project's folder tile shows,
// then sideGap, then the name or title. So a project's folder tile is over
// its tabs' tiles, and its name over their titles, open or closed. The
// user's sidebar.tabIndent shifts the tab-level rows (sidebarTabLead)
// right of the edge, so a project's tabs read under it.
const (
	sideLead = 9
	sideGap  = 6
)

// folderTileAlpha is the strength of the neutral face of a project's folder
// tile; chevronRoom the width of a disclosure chevron's room; foldRowH the
// height of a fold row, as Older.
const (
	folderTileAlpha = 0.09
	chevronRoom     = 16
	foldRowH        = 26
)

// paintFolderTile paints a project's folder tile surface: a tight downward
// shadow, a vertical neutral gradient, and a hairline rim.
func paintFolderTile(p *ui.Painter, k *colors, r ui.Rect, rad float32) {
	y, blur := k.shadowAt(1, 2)
	p.Shadow(r, rad, 0, y, blur, 0, k.folderTileShadow)
	p.FillGradient(r, ui.LinearGradient{
		From:  k.folderTileTop,
		To:    k.folderTileBottom,
		Angle: 180,
	}, rad)
	p.Border(r, k.folderTileBorder, 1, rad)
}

// projectFolderTile is a project's mark: a tile of a tab's size and corners
// (drawTile), in a raised neutral gradient face, with a folder in it in the
// project's color (muted with none), so that a project and its tabs are marks
// of one kind, told apart by the folder and the colors of the programs.
func projectFolderTile(k *colors, color, iconName string) {
	col := k.textMuted
	if hex, ok := spaceColorHex(color); ok {
		col = style.Hex(hex)
	}
	glyph := projectIconGlyph(iconName)
	ui.Row().Style(style.Width(tileSlot), style.Align(style.Center), style.Justify(style.Center), style.NoShrink(true)).Children(func() {
		// sidebar.icons "text" draws the glyph alone, no tile face.
		if sidebarIconsText() {
			glyphIcon(glyph, 11, col).Style(style.NoShrink(true))
			return
		}
		rad := k.radius(radiusTile)
		// TODO(mygo 1.0): .Radius(rad) became a field of a ui.Style made once, as the view runs once: if it changes, give Style a function, .Style(func() ui.Style { return ui.Style{…} }), reading signals
		ui.Row().Style(style.Width(tileW), style.Height(tileH), style.Radius(rad), style.Align(style.Center), style.Justify(style.Center)).Draw(func(p *ui.Painter, r ui.Rect) {
			paintFolderTile(p, k, r, rad)
		}).Children(func() {
			glyphIcon(glyph, 11, col).Style(style.NoShrink(true))
		})
	})
}

// disclosureChevron is the chevron of a row that opens and closes what is
// under it, near the row's end: down while open, right while closed,
// turning with the sidebar's motion. h is the row's height.
func disclosureChevron(k *colors, open bool, h float32) ui.Element {
	room := ui.Row().Style(style.Width(chevronRoom), style.Height(h), style.Align(style.Center), style.Justify(style.Center), style.NoShrink(true))
	room.Children(func() {
		chevron := glyphIcon("chevron-down", 11, k.textFaint).Style(style.NoShrink(true))
		turn := float32(-90)
		if open {
			turn = 0
		}
		chevron.Style(style.Rotate(animated(chevron, "fold", turn)))
	})
	return room
}

// leadRoom is the room before a row's name: as wide as the tabs' tiles,
// what it holds at its start.
func leadRoom(reserve, h float32) ui.Element {
	return ui.Row().Style(style.Width(reserve), style.Height(h), style.Align(style.Center), style.NoShrink(true))
}

// workspaceTabs lists the tabs of workspace w no window here shows, from
// the window that shows it, else its layout: a click shows w on that tab;
// none of an offline host's copy opens.
func (a *App) workspaceTabs(k *colors, w *Workspace, reserve float32, offline bool) {
	c := ui.Current()
	pick := func(i int) {
		if offline {
			return
		}
		a.later(func() { a.showWorkspaceTab(w, i) })
	}
	if o := w.app; o != nil {
		now := c.Now()
		for i, t := range o.tabs {
			idx := i
			name, detail := t.label()
			ag, _, rem, _ := t.agentBadgeAt(now)
			spaceTabWithAgent(k, t.UID, name, detail, ag, rem, t.status(), reserve, func() { a.tiles(k, t) }, a.invalidate).OnClick(func() {
				pick(idx)
			})
		}
		return
	}
	// Each tab names itself from what its host's last session list says
	// of its session, as a window's tab does; no pane attaches for it.
	infos, id, _ := a.st.listOf(w.host)
	now := c.Now()
	for i, t := range w.layout.Tabs {
		idx := i
		name, detail, prog := savedTabFace(t, infos)
		s := a.st.savedTabStatus(t, id, infos)
		ag, _, rem, agOK := savedTabAgentBadgeAt(now, t, id, infos)
		bounces := motion() != nil && !c.WindowHidden().Get() && s != nil && (s.State == "blocked" || s.State == "error")
		spaceTabWithAgent(k, cmp.Or(t.ID, fmt.Sprint(i)), name, detail, ag, rem, s, reserve, func() {
			box := ui.Box().Style(style.Width(tileSlot), style.Height(tileH+4), style.NoShrink(true))
			if agOK {
				box.Tooltip(locales.TabAgentTooltip(ag))
			}
			box.Draw(func(p *ui.Painter, r ui.Rect) {
				fr := ui.Rect{X: r.X + 1, Y: r.Y + 2, W: tileW, H: tileH}
				_, curFade, _, stillAgent := savedTabAgentBadgeAt(p.Now(), t, id, infos)
				paintFront := func() {
					drawTile(p, k, fr, prog, true)
					if s != nil && s.State == "done" {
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
				if !bounces {
					paintFront()
				} else {
					p.AnimationFrameRate(ambientFPS(30))
					dy, sx, sy := tileBounceAt(tileAttention, p.Now())
					p.Transform(ui.Scaling(sx, sy).Then(ui.Translation(0, dy)).Around(fr.X+fr.W/2, fr.Y+fr.H), paintFront)
				}
			})
		}, a.invalidate).OnClick(func() {
			pick(idx)
		})
	}
}

// showWorkspaceTab shows w, here or in the window that shows it, on its
// ith tab.
func (a *App) showWorkspaceTab(w *Workspace, i int) {
	a.showWorkspace(w)
	o := w.app
	if o == nil {
		return
	}
	pick := func() {
		if i >= 0 && i < len(o.tabs) {
			o.selectTab(i)
		}
	}
	if o == a {
		pick()
	} else {
		o.do(pick)
	}
}

// foldRow is a row at the projects' level that opens and closes what is
// under it, as Older: its chevron, its label and a count. It reports
// whether it was clicked.
func (a *App) foldRow(k *colors, key, label, count string, open bool, reserve float32) ui.Element {
	row := ui.Row().Key("fold-"+key).Style(
		style.Height(foldRowH),
		style.NoShrink(true),
		style.Padding(0, 10, 0, sidebarLead()),
		style.Gap(sideGap),
		style.Align(style.Center),
		style.Radius(pillRadius(k, foldRowH, k.radius(radiusM))),
		style.Cursor(style.CursorPointer),
		style.Hover(style.Background(hoverFace(k))),
	).Role(ui.RoleDisclosure).Expanded(open).Label(label)
	row.Children(func() {
		leadRoom(reserve, foldRowH)
		ui.Text(label).Style(style.FontSize(sidebarFont(fontCallout)), style.TextColor(k.textMuted), style.MaxLines(1), style.Grow(1), style.MinWidth(0))
		disclosureChevron(k, open, foldRowH)
		ui.Text(count).Style(style.FontSize(sidebarFont(fontFootnote)), style.TextColor(k.textFaint), style.NoShrink(true))
	})
	return row
}

// waitingRow is a project, or No Project, that an adoption keeps for host h
// until it connects (docs/MOD-002-projects.md, Migration): at the projects'
// level, greyed, with a project's folder tile and name, and "Waiting for
// <host>".
func (a *App) waitingRow(k *colors, h *hostConn, ad layout.Adoption, reserve float32) {
	name, detail := locales.ProjectsNoProject(), ""
	if p := ad.Project; p != nil {
		name, detail = p.Name, a.tildeOn(h, p.Dir)
	}
	note := locales.ProjectsWaitingFor(a.hostName(h))
	tipText := note
	if detail != "" {
		tipText = detail + " · " + note
	}
	// TODO(mygo 1.0): .Height(projectRowH()) became a field of a ui.Style made once, as the view runs once: if it changes, give Style a function, .Style(func() ui.Style { return ui.Style{…} }), reading signals
	row := ui.Row().Key("waiting-"+ad.ID).Style(style.Height(projectRowH()), style.NoShrink(true), style.Padding(0, 10, 0, sidebarLead()), style.Gap(sideGap), style.Align(style.Center)).
		Role(ui.RoleText).Label(name + ", " + note).Tooltip(tipText)
	row.Children(func() {
		// A project or No Project, the folder tile and name of a project's row.
		leadRoom(reserve, projectRowH()).Children(func() { projectFolderTile(k, "", "") })
		ui.Text(name).Style(style.FontSize(sidebarFont(fontBody)), style.TextColor(k.text.Alpha(0.85)), style.MaxLines(1), style.Ellipsis("…"), style.MinWidth(0))
		// TODO(mygo 1.0): .TextColor(k.textFaint) became a field of a ui.Style made once, as the view runs once: if it changes, give Style a function, .Style(func() ui.Style { return ui.Style{…} }), reading signals
		ui.Text(note).Style(style.FontSize(sidebarFont(fontCaption)), style.TextColor(k.textFaint), style.MaxLines(1), style.Ellipsis("…"), style.Grow(1), style.MinWidth(0), style.Padding(0, 0, 0, 6))
	})
	dimmed(row, 0.5)
}

// projectMenu is a project's menu (docs/MOD-002-projects.md): New Tab, Rename…,
// Color, Move to Space, Reveal Folder (this machine's), Close Project….
func (a *App) projectMenu(m *ui.Menu, w *Workspace) {
	m.Item(locales.CmdNewTab()).Disabled(w.offline()).OnClick(func() {
		a.laterService(func() { a.newTabIn(w) })
	})
	if w.Dir == "" {
		if agents := a.agentsOf(w.host); len(agents) > 0 {
			m.Separator()
			m.Submenu(locales.ProjectQuickLaunchers(), func(sm *ui.Menu) { a.projectLaunchersMenu(sm, w, agents) })
		}
		return
	}
	m.Separator()
	m.Item(locales.ProjectHomeOpen()).Icon(menuIcon("house")).OnClick(func() {
		a.laterService(func() { a.openProjectHome(w) })
	})
	m.Separator()
	m.Item(cmdRenameSession.Title()).OnClick(func() {
		a.laterService(func() {
			a.showWorkspace(w)
			if a.ws == w {
				a.startWorkspaceRename()
			}
		})
	})
	m.Submenu(locales.SpaceColor(), func(sm *ui.Menu) {
		for _, ch := range colorChoices(w.Color) {
			choice := ch
			sm.Item(choice.label).Icon(colorDot(choice.id, choice.checked)).OnClick(func() {
				a.laterService(func() { a.setProjectColor(w, choice.id) })
			})
		}
	})
	m.Submenu(locales.ProjectIcon(), func(sm *ui.Menu) {
		a.projectIconMenu(sm, w)
	})
	m.Submenu(locales.ProjectMoveToSpace(), func(sm *ui.Menu) {
		for _, n := range a.st.spaceNames() {
			spaceName := n
			if spaceName != w.Space {
				sm.Item(spaceLabel(spaceName)).OnClick(func() {
					a.laterService(func() { a.moveProjectToSpace(w, spaceName) })
				})
			}
		}
	})
	if agents := a.agentsOf(w.host); len(agents) > 0 {
		m.Submenu(locales.ProjectQuickLaunchers(), func(sm *ui.Menu) { a.projectLaunchersMenu(sm, w, agents) })
	}
	if w.host == nil {
		m.Item(cmdRevealFolder.Title()).OnClick(func() {
			a.revealProject(w)
		})
	}
	m.Separator()
	m.Item(locales.ProjectCloseAsk()).OnClick(func() {
		a.laterService(func() {
			a.showWorkspace(w)
			if a.ws == w {
				a.askCloseWorkspace()
			}
		})
	})
}

// paletteLabel is the name of a preset color, as menus list it.
func paletteLabel(id string) string {
	if id == "" {
		return ""
	}
	return string(id[0]-'a'+'A') + id[1:]
}

// setProjectColor gives project w a color, which its host keeps.
func (a *App) setProjectColor(w *Workspace, color string) {
	if w.Color == color || w.offline() || a.st == nil {
		return
	}
	w.Color = color
	a.st.save()
}

// revealProject shows the folder of project w, this machine's, in the
// system's file manager.
func (a *App) revealProject(w *Workspace) {
	if w == nil || w.host != nil || w.Dir == "" {
		return
	}
	a.ctx.OpenURL(fileURL(w.Dir))
}

// cloneStringSlicePtr returns a deep copy of a *[]string (preserving nil vs empty).
func cloneStringSlicePtr(p *[]string) *[]string {
	if p == nil {
		return nil
	}
	cp := slices.Clone(*p)
	if cp == nil {
		cp = []string{}
	}
	return &cp
}

// agentsOf returns the installed agent CLIs detected on host h (nil for
// this machine).
func (a *App) agentsOf(h *hostConn) []rex.AgentInfo {
	if h != nil {
		return h.agents
	}
	if a.st != nil {
		return a.st.agents
	}
	return nil
}

// launcherGlyphCap is the most pinned agent CLIs a project's New Tab row
// shows as glyph buttons; its chevron menu lists the remaining installed ones
// (docs/MOD-010-agent-launchers.md).
const launcherGlyphCap = 3

// pinnedAgents returns the host's installed agent CLIs filtered by project
// w's pinned launchers (nil means all detected; empty means none).
func (a *App) pinnedAgents(w *Workspace) []rex.AgentInfo {
	all := a.agentsOf(w.host)
	if w.Launchers == nil {
		return all
	}
	out := make([]rex.AgentInfo, 0, len(all))
	for _, ag := range all {
		if slices.Contains(*w.Launchers, ag.ID) {
			out = append(out, ag)
		}
	}
	return out
}

// launcherGlyphs returns the pinned agent CLIs shown as glyph buttons on
// project w's New Tab row, at most launcherGlyphCap in display order.
func (a *App) launcherGlyphs(w *Workspace) []rex.AgentInfo {
	pinned := a.pinnedAgents(w)
	return pinned[:min(launcherGlyphCap, len(pinned))]
}

// launcherMenuAgents returns the installed agent CLIs listed in project w's
// New Tab chevron menu: those not already shown as glyph buttons on the row,
// in display order (docs/MOD-010-agent-launchers.md).
func (a *App) launcherMenuAgents(w *Workspace, agents []rex.AgentInfo) []rex.AgentInfo {
	glyphs := a.launcherGlyphs(w)
	shown := make(map[string]bool, len(glyphs))
	for _, ag := range glyphs {
		shown[ag.ID] = true
	}
	out := make([]rex.AgentInfo, 0, len(agents))
	for _, ag := range agents {
		if !shown[ag.ID] {
			out = append(out, ag)
		}
	}
	return out
}

// setProjectLaunchers updates project w's pinned quick launchers and saves.
func (a *App) setProjectLaunchers(w *Workspace, launchers *[]string) {
	if w == nil || w.offline() || a.st == nil {
		return
	}
	w.Launchers = cloneStringSlicePtr(launchers)
	a.st.save()
}

// toggleProjectLauncher toggles agent id in project w's pinned quick launchers.
func (a *App) toggleProjectLauncher(w *Workspace, id string) {
	all := a.agentsOf(w.host)
	var ids []string
	if w.Launchers == nil {
		for _, ag := range all {
			if ag.ID != id {
				ids = append(ids, ag.ID)
			}
		}
	} else {
		cur := *w.Launchers
		if slices.Contains(cur, id) {
			for _, x := range cur {
				if x != id {
					ids = append(ids, x)
				}
			}
		} else {
			for _, ag := range all {
				if ag.ID == id || slices.Contains(cur, ag.ID) {
					ids = append(ids, ag.ID)
				}
			}
		}
	}
	allIDs := make([]string, len(all))
	for i, ag := range all {
		allIDs[i] = ag.ID
	}
	if slices.Equal(ids, allIDs) {
		a.setProjectLaunchers(w, nil)
		return
	}
	if ids == nil {
		ids = []string{}
	}
	a.setProjectLaunchers(w, &ids)
}

// projectLaunchersMenu fills m with a project's pin toggles for its agent
// launchers (docs/MOD-010-agent-launchers.md): each installed agent CLI
// checked while the project pins it, and Show All Installed while a pick
// is kept. The project menu's Quick Launchers submenu and the New Tab
// row's menu share it.
func (a *App) projectLaunchersMenu(m *ui.Menu, w *Workspace, agents []rex.AgentInfo) {
	for _, ag := range agents {
		agent := ag
		pinned := w.Launchers == nil || slices.Contains(*w.Launchers, agent.ID)
		m.Item(agent.Name).Checked(pinned).OnClick(func() {
			a.laterService(func() { a.toggleProjectLauncher(w, agent.ID) })
		})
	}
	if w.Launchers != nil {
		m.Separator()
		m.Item(locales.ProjectLaunchersShowAll()).OnClick(func() {
			a.laterService(func() { a.setProjectLaunchers(w, nil) })
		})
	}
}

// projectAgentMenu is the menu of a New Tab row's chevron (docs/MOD-010):
// the installed agent CLIs not already shown as glyph buttons on the row —
// chosen, one opens a tab that runs it — then the project's pin toggles,
// the project menu's own (omitting the separator when no agent remains).
func (a *App) projectAgentMenu(m *ui.Menu, w *Workspace, agents []rex.AgentInfo) {
	remaining := a.launcherMenuAgents(w, agents)
	for _, ag := range remaining {
		agent := ag
		m.Item(agent.Name).Icon(menuIcon(programOf(agent.ID).Glyph)).OnClick(func() {
			a.later(func() { a.newTabInWithCommand(w, agent.Command) })
		})
	}
	if len(remaining) > 0 {
		m.Separator()
	}
	m.Submenu(locales.ProjectQuickLaunchers(), func(sm *ui.Menu) { a.projectLaunchersMenu(sm, w, agents) })
}

// projectNewTabRow is the New Tab row under an open project's or No Project
// group's tabs, on a host with agent CLIs (docs/MOD-010-agent-launchers.md):
// the + where the tabs' tiles stand and the words where their titles are
// open a plain shell tab in the project's folder (or the current directory for
// No Project). At the row's end a cluster holds the first three of the
// workspace's pinned agents as monochrome brand glyphs at the +'s and
// chevron's weight — the tiles' colors stay the tabs' — each opening a tab
// that runs it, and the chevron of the menu of the remaining installed ones.
// With none pinned the cluster is the chevron alone.
func (a *App) projectNewTabRow(k *colors, w *Workspace, agents []rex.AgentInfo, reserve float32) {
	row := ui.Row().Key("new-tab-"+openKey(w.host, w.ID)).Style(style.Height(sidebarRowH()), style.NoShrink(true), style.Padding(0, 4, 0, 0), style.Gap(sideGap), style.Align(style.Center))
	row.Children(func() {
		// The shell's part starts at the row's leading edge so its hover
		// capsule lines up with the tabs above and stays concentric with
		// the project group, while the cluster's buttons keep their own
		// hovers at its end.
		label := locales.ProjectsNewTabIn(projectDisplayName(w))
		addStyle := style.Of(
			style.Grow(1),
			style.MinWidth(0),
			style.Height(sidebarRowH()),
			style.Padding(0, 6, 0, sidebarTabLead()),
			style.Gap(sideGap),
			style.Align(style.Center),
			style.Radius(pillRadius(k, sidebarRowH(), k.radius(radiusM))),
			style.Cursor(style.CursorPointer),
			style.Hover(style.Background(hoverFace(k))),
		)
		if fadeColorsEnabled() {
			tr := hoverFade
			addStyle = style.Of(addStyle, ui.Animate(&tr))
		}
		add := ui.Row().Key("add").Style(addStyle).Role(ui.RoleButton).Label(label).Tooltip(label)
		col := k.textMuted
		add.Children(func() {
			leadRoom(reserve, sidebarRowH()).Children(func() {
				ui.Row().Style(style.Width(tileSlot), style.Align(style.Center), style.Justify(style.Center)).Children(func() {
					glyphIcon("plus", 13, col).Style(style.NoShrink(true))
				})
			})
			ui.Text(locales.CmdNewTab()).Style(style.FontSize(sidebarFont(fontBody)), style.TextColor(col), style.MaxLines(1), style.Ellipsis("…"), style.MinWidth(0))
		})
		add.OnClick(func() {
			a.later(func() { a.newTabIn(w) })
		})
		ui.Row().Key("cluster").Style(style.Gap(2), style.Align(style.Center), style.NoShrink(true)).Children(func() {
			for _, ag := range a.launcherGlyphs(w) {
				agent := ag
				// TODO(mygo 1.0): svgIconButton no longer takes a context: give the key to the element it makes with .Key
				svgIconButton(k, icon(programOf(agent.ID).Glyph), agent.Name, 20, 13).Tooltip(agent.Name).OnClick(func() {
					a.later(func() { a.newTabInWithCommand(w, agent.Command) })
				})
			}
			more := iconButton(k, "chevron-down", locales.ProjectQuickLaunchers(), 20, 11).Tooltip(locales.ProjectQuickLaunchers())
			more.Menu(func(m *ui.Menu) { a.projectAgentMenu(m, w, agents) })
		})
	})
}

// newTabIn opens a tab in workspace w, shown then: in its folder for a
// project (New Tab of its row, and ⌘T while it is shown).
func (a *App) newTabIn(w *Workspace) {
	a.newTabInWithCommand(w, nil)
}

// newTabInWithCommand opens a tab in workspace w running command (nil for
// the login shell).
func (a *App) newTabInWithCommand(w *Workspace, command []string) {
	if w == nil || w.offline() {
		return
	}
	a.closeProjectHome()
	if w != a.ws {
		a.showWorkspace(w)
		if w.app != a {
			return
		}
	}
	a.newProjectTabWithCommand(command)
}

// canMoveTab tells whether tab t of the window may move to workspace w:
// another workspace of its host (docs/MOD-002-projects.md: a tab moves between
// workspaces of one host, with its panes).
func (a *App) canMoveTab(t *Tab, w *Workspace) bool {
	return t != nil && w != nil && w != a.ws && a.ws != nil && w.host == a.ws.host && !w.offline() && serverMade(w.host) && slices.Contains(a.tabs, t)
}

// spacedComma is ", " and d, or "" for none.
func spacedComma(d string) string {
	if d == "" {
		return ""
	}
	return ", " + d
}
