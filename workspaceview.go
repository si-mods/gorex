package main

import (
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"gorex/locales"
)

// workspaceRenameField renames the workspace in place, as tabs are: Enter
// or moving the focus away keeps the name, Escape goes back.
func (a *App) workspaceRenameField(k *colors, name string) {
	in := textField(k, &a.wsRenameText, fieldCompact).Placeholder(name)
	in.Style(ui.Style{Grow: 1, MinWidth: s.Px(60)}).AutoFocus()
	done := func(keep bool) {
		if keep {
			a.renameWorkspace(a.wsRenameText)
		}
		a.wsRenaming, a.wsRenameFocus = false, false
		if t := a.tab(); t != nil {
			a.focusReq = t.Focus
		}
		a.invalidate()
	}
	renameKeys(in, a.wsRenameText, &a.wsRenameFocus, done)
}

// startWorkspaceRename opens the field that renames the workspace.
func (a *App) startWorkspaceRename() {
	// The tabs with no project have no name to change: layout.RepairHostPanes
	// finds them by it.
	if a.ws != nil && a.ws.Dir != "" {
		a.wsRenaming, a.wsRenameText, a.wsRenameFocus = true, a.ws.Name, false
		a.focusReq = nil // the field takes the focus
	}
}

// askCloseWorkspace asks before closing the workspace.
func (a *App) askCloseWorkspace() {
	if a.ws != nil {
		a.wsConfirm = true
		a.focusReq = nil
	}
}

// workspaceDetail says of a workspace its n tabs, and when another window
// than a's shows it.
func workspaceDetail(w *Workspace, a *App, n int) string {
	if w.app != nil && w.app != a {
		return locales.SessionTabsElsewhere(n)
	}
	return locales.SessionTabs(n)
}

// sessionItems are the rows of the palette listing the projects of the
// space shown and the hosts' tabs with no project: the window's first,
// then the others in the sidebar's order, and New Project. A host's copy,
// while it is away, is not listed.
func (a *App) sessionItems(match func(string) bool) []paletteItem {
	var items []paletteItem
	if a.st == nil {
		return nil
	}
	for _, w := range a.pickerWorkspaces() {
		name := w.Name
		if w.Dir == "" {
			name = locales.ProjectsNoProject()
		}
		if w.offline() || !match(name) {
			continue
		}
		glyph := "folder"
		switch {
		case w == a.ws:
			glyph = "check"
		case w.app != nil:
			glyph = "app-window"
		case w.Dir == "":
			glyph = "layers"
		}
		detail := a.hostName(w.host) + " · " + workspaceDetail(w, a, w.tabCount())
		it := paletteItem{title: name, detail: detail, glyph: glyph, status: a.st.status(w), run: func() { a.showWorkspace(w) }}
		if hex, ok := spaceColorHex(w.Color); ok {
			it.dot, it.hasDot = s.Hex(hex), true
		}
		if w == a.ws {
			items = append([]paletteItem{it}, items...)
		} else {
			items = append(items, it)
		}
	}
	if title := cmdNewProject.Title(); match(title) || match(cmdNewProject.English()) {
		items = append(items, paletteItem{title: title, keys: cmdNewProject.Keys, glyph: "folder-plus", run: a.openNewProject})
	}
	if title := cmdNewSession.Title(); match(title) || match(cmdNewSession.English()) {
		items = append(items, paletteItem{title: title, keys: cmdNewSession.Keys, glyph: "plus", run: func() { a.newNoProjectTab(a.currentHost()) }})
	}
	return items
}

// workspaceConfirm asks before Close Space ends the workspace's
// terminals.
func (a *App) workspaceConfirm(k *colors) {
	if !a.wsConfirm || a.ws == nil {
		a.wsConfirm = false
		return
	}
	n := 0
	for _, t := range a.tabs {
		n += len(t.allPanes())
	}
	name := a.ws.Name
	was := a.wsConfirm
	ui.DialogBase(boolSig(&a.wsConfirm, a.invalidate), func(backdrop, panel ui.Element) {
		dialogEnter(backdrop, panel)
		backdrop.Style(ui.Style{Background: k.backdrop})
		dialogPanel(panel, k, 380).Role(ui.RoleDialog).Label(locales.SessionCloseTitle(name))
		ui.Column().Style(ui.Style{Gap: 10}).Children(func() {
			ui.Text(locales.SessionCloseTitle(name)).Style(ui.Style{FontSize: fontTitle, FontWeight: 700, TextColor: k.text})
			ui.Text(locales.SessionCloseBody(n)).Style(ui.Style{FontSize: fontBody, TextColor: k.textMuted, LineHeight: 1.35})
			ui.Row().Style(ui.Style{Gap: 8, Justify: s.End, Margin: s.Pad(8, 0, 0, 0)}).Children(func() {
				cancelButton(locales.SessionCancel()).OnClick(func() {
					a.wsConfirm = false
					a.invalidate()
				})
				dangerButton(k, cmdCloseSession.Title()).OnClick(func() {
					a.wsConfirm = false
					a.later(a.userCloseWorkspace)
				})
			})
		})
	})
	if was && !a.wsConfirm {
		if t := a.tab(); t != nil && a.focusReq == nil {
			a.focusReq = t.Focus
		}
	}
}

// cancelButton is the button that backs out of a question beside a
// dangerButton: the stock button in dangerButton's height and radius, so
// that the two match.
func cancelButton(label string) ui.Element {
	k := colorsOf()
	// TODO(mygo 1.0): .Radius(k.radius(radiusM)) became a field of a ui.Style made once, as the view runs once: if it changes, give Style a function, .Style(func() ui.Style { return ui.Style{…} }), reading signals
	return ui.Button(label).Style(ui.Style{Height: 32, Radius: k.radius(radiusM)})
}

// dangerButton is a button that destroys: contrasting ink on k.danger, darker
// under the pointer and pressed.
func dangerButton(k *colors, label string) ui.Element {
	bg := k.danger
	tr := hoverFade
	b := ui.Row().Style(ui.Style{
		Height:     s.Px(32),
		Padding:    s.Pad(0, 14),
		Radius:     k.radius(radiusM),
		Align:      s.Center,
		Cursor:     s.CursorPointer,
		Background: bg,
		Transition: &tr,
		Hover:      &ui.Style{Background: bg.Mix(s.Hex("#000000"), 0.12)},
		Pressed:    &ui.Style{Background: bg.Mix(s.Hex("#000000"), 0.25)},
	}).Role(ui.RoleButton).Label(label)
	b.Children(func() {
		ui.Text(label).Style(ui.Style{FontSize: fontBody, FontWeight: 600, TextColor: inkOnFill(bg)})
	})
	return b
}

// windowTitle is the title of the window, which the Window menu and the
// taskbar show: the workspace's name and the active tab's, or the
// workspace's alone while it has no tab.
func (a *App) windowTitle() string {
	title := ""
	if t := a.tab(); t != nil {
		name, detail := t.label()
		title = strings.TrimSpace(name + " " + detail)
	}
	if a.ws != nil {
		if title == "" {
			return a.ws.Name
		}
		title = locales.WindowTitle(a.ws.Name, title)
	}
	return title
}
