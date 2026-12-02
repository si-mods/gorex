package main

import (
	"log"
	"slices"
	"strings"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
)

// start opens the windows open when the app quit, with their workspaces;
// one at least, of the first workspace or a new one. Sessions of this
// machine no workspace names get tabs in the first.
func (st *store) start() {
	if st.started {
		return
	}
	st.started = true
	// Edits of settings.json made outside apply while the app runs
	// (docs/DSK-011-live-settings.md).
	st.watchSettings()
	st.watchOmarchy()
	if !st.connect() {
		return
	}
	open := slices.DeleteFunc(st.load(), func(w *Workspace) bool { return w == nil })
	if len(open) == 0 {
		if len(st.workspaces) > 0 {
			open = st.workspaces[:1]
		} else {
			open = []*Workspace{st.addWorkspace()}
		}
	}
	for _, w := range open {
		st.openWindow(w)
	}
	st.loadHostCache()
	for _, a := range st.apps {
		a.wantShown()
	}
	st.takeShow()
	st.save()
}

// reopen opens a window when none is: of the workspace of the last one,
// else of one no window shows, else of a new one. Before the app started,
// the start, which opens one at least, serves it.
func (st *store) reopen() {
	if !st.started || len(st.apps) > 0 || !st.connect() {
		return
	}
	if err := st.reload(); err != nil {
		log.Printf("gorex: reading the layout: %v", err)
		return
	}
	w := st.lastClosed
	if w == nil || !slices.Contains(st.workspaces, w) {
		w = st.hiddenAfter(nil)
	}
	if w == nil {
		w = st.addWorkspace()
	}
	st.openWindow(w)
	st.takeShow()
	st.save()
}

// openNew opens a window of a new workspace, as New Window and New
// Space do without windows; before the app started, the start serves it.
func (st *store) openNew() {
	if st.started && st.connect() {
		if len(st.apps) == 0 {
			if err := st.reload(); err != nil {
				log.Printf("gorex: reading the layout: %v", err)
				return
			}
		}
		w := st.addWorkspace()
		if w.app != nil {
			// This machine's tabs with no project show already: another
			// workspace no window shows, else none.
			i := slices.IndexFunc(st.workspaces, func(o *Workspace) bool { return o.app == nil && !o.offline() })
			if i < 0 {
				return
			}
			w = st.workspaces[i]
		}
		st.openWindow(w)
		st.takeShow()
		st.save()
	}
}

// secondInstance is a launch of the app while it runs: it shows the
// window focused last, or opens one.
func (st *store) secondInstance() {
	if len(st.apps) > 0 {
		st.apps[0].front()
		return
	}
	st.reopen()
}

// baseWindowOptions builds GoRex's standard hidden-titlebar, glass-backed
// window options shared by workspace and settings windows.
func baseWindowOptions(title, stateKey string, width, height, minW, minH int, trafficLight mygo.Point, viewFn func(*ui.Context)) mygo.WindowOptions {
	opts := mygo.WindowOptions{
		Title:                title,
		Width:                width,
		Height:               height,
		MinWidth:             minW,
		MinHeight:            minH,
		StateKey:             stateKey,
		TitleBarStyle:        mygo.TitleBarHidden,
		CornerRadius:         windowCorner,
		TrafficLightPosition: &trafficLight,
		BackgroundColor:      "light-dark(#efe1e6, #231e27)",
		Vibrancy:             glassVibrancy(),
		Transparent:          glassTransparent(),
		Content:              ui.View(viewFn),
		// A click that brings the window to the front only does that; see
		// DESIGN.md, Decisions.
		ConsumeActivationClick: true,
	}
	if ownControls {
		// The title bar draws the window's controls (windowControls); the
		// hidden title bar keeps the window's top edge, which resizes it.
		opts.HideWindowButtons = true
	}
	return opts
}

// newWindow overrides window creation in headless tests; nil creates a real
// native window via baseWindowOptions.
var newWindow func(a *App) *mygo.Window

func createWorkspaceWindow(a *App) *mygo.Window {
	if newWindow != nil {
		return newWindow(a)
	}
	return mygo.NewWindow(baseWindowOptions("GoRex", stateKey(a.slot), 1000, 620, 560, 340, mygo.Point{X: 16, Y: 15}, a.view))
}

// openWindow opens a window that shows w.
func (st *store) openWindow(w *Workspace) *App {
	a := &App{st: st, client: st.client, hello: st.hello, errMsg: st.errMsg, slot: st.freeSlot(), keys: newKeyDispatcher()}
	a.win = createWorkspaceWindow(a)
	if err := a.loadLuaConfig(); err != nil {
		a.err = err.Error()
	}
	st.apps = slices.Insert(st.apps, 0, a)
	if !st.hostsUp {
		a.loadHosts()
	} else {
		a.hosts = st.hosts
	}
	a.show(w)
	if win := a.win; win != nil {
		if st.polling == nil {
			st.repoll()
		}
		win.OnFocus(func() { st.raise(a) })
		win.OnClosed(func() { st.closed(a) })
		if !st.debugging {
			st.debugging = true
			st.debugHook(a)
		}
	}
	return a
}

// repoll has one poll of this machine's server, st.client's, run for the
// windows, in place of the one that ran: none without a window.
func (st *store) repoll() {
	if st.polling != nil {
		close(st.polling)
		st.polling = nil
	}
	if slices.ContainsFunc(st.apps, func(a *App) bool { return a.win != nil }) {
		st.polling = make(chan struct{})
		go st.poll(st.client, st.polling, mygo.RunOnMain)
	}
}

// closed forgets a window that closed; its workspace goes on, its
// terminals detached. The hosts stay connected for the next window, as
// the app stays without windows on macOS.
func (st *store) closed(a *App) {
	a.quitting = true
	w := a.ws
	a.detach()
	st.unkeepAll(a)
	a.win = nil
	st.apps = slices.DeleteFunc(st.apps, func(o *App) bool { return o == a })
	if len(st.apps) == 0 {
		st.repoll()
		clearHostItems()
	}
	if len(st.apps) == 0 && w != nil {
		st.lastClosed = w
	}
	if !st.quitting {
		st.saveNow()
	}
}

// show shows w in the window: the tabs of its layout, attached to the
// sessions the server has. A project with no tab opens none, and the
// tabs with no project open one in the home directory. A space this
// window showed before shows its kept tabs again, as they were; another
// window's kept tabs close, and the space shows from its layout.
func (a *App) show(w *Workspace) {
	if old := a.ws; old != nil && old != w {
		a.park()
	}
	// A note about another project is not this one's.
	a.dropProjectNote(w.ID)
	a.ws, w.app, a.want = w, a, ""
	a.noteShown(w)
	if k := w.kept; k != nil && k.app == a {
		w.kept = nil
		a.tabs, a.active, a.focusReq, a.renaming = k.tabs, k.active, nil, nil
		// The panes' infos are from when they left: take the latest, or
		// the next poll reads what happened away as news.
		for _, t := range k.tabs {
			for _, p := range t.allPanes() {
				in, ok := a.st.infos[p.SID]
				if p.host != nil {
					in, ok = p.host.listed(p.SID)
				}
				if ok {
					p.info = in
				}
			}
		}
		if t := a.tab(); t != nil {
			a.focusReq = t.Focus
		}
		a.changed()
		return
	}
	w.unkeep()
	a.tabs, a.active, a.focusReq, a.renaming = nil, 0, nil, nil
	switch {
	case a.reconcile(w.layout):
	case w.offline():
		// A host's copy, while it is away: nothing opens there.
	case w.Dir == "":
		// The tabs with no project open one at home.
		a.newTabOn(w.host, a.homeOf(w.host))
	}
	a.changed()
}

// detach closes the window's terminals, keeping their sessions, and its
// tabs in its workspace's layout.
func (a *App) detach() { a.closePanes(a.leave()) }

// park takes the window off its workspace as detach does, but keeps its
// tabs live in the workspace, terminals attached and pages loaded, for the
// window to show them again (showTabs).
func (a *App) park() {
	w, active := a.ws, a.active
	tabs := a.leave()
	if w == nil || len(tabs) == 0 {
		a.closePanes(tabs)
		return
	}
	for _, t := range tabs {
		for _, p := range t.allPanes() {
			p.setFocused(false)
		}
	}
	w.kept = &keptTabs{app: a, tabs: tabs, active: active}
}

// leave takes the window off its workspace, whose layout keeps its tabs,
// and returns them.
func (a *App) leave() []*Tab {
	tabs := a.tabs
	if a.findPane != nil {
		a.closeFind()
	}
	if w := a.ws; w != nil {
		// A project is open by default only while it is shown: leaving
		// it keeps it as it was, so that no project closes by another's
		// being chosen.
		if key := openKey(w.host, w.ID); !hasRowOpen(key) {
			setRowOpen(key, true)
		}
		w.layout = a.snapshot()
		w.app = nil
	}
	if a.homeProject == a.ws {
		a.homeProject = nil
		a.homeIconPicker = false
		a.promptEdit = promptEditor{}
	}
	a.ws, a.tabs, a.active, a.focusReq, a.renaming = nil, nil, 0, nil, nil
	a.wsRenaming, a.wsConfirm = false, false
	a.paneRenaming, a.paneNameFocus = nil, false
	return tabs
}

// closePanes closes the tabs' terminals and web views, keeping their
// sessions.
func (a *App) closePanes(tabs []*Tab) {
	for _, t := range tabs {
		for _, p := range t.allPanes() {
			a.disposePane(p, false)
		}
	}
}

// keeper is the space whose kept tabs hold t, nil for a tab the window
// shows.
func (a *App) keeper(t *Tab) *Workspace {
	if a.st == nil || slices.Contains(a.tabs, t) {
		return nil
	}
	for _, w := range a.st.workspaces {
		if k := w.kept; k != nil && k.app == a && slices.Contains(k.tabs, t) {
			return w
		}
	}
	return nil
}

// front shows the window over the others, and gives it the keyboard.
func (a *App) front() {
	if a.st != nil {
		a.st.raise(a)
	}
	if w := a.win; w != nil {
		if w.IsMinimized() {
			w.Restore()
		}
		w.Show()
		w.Focus()
	}
}

// showWorkspace shows w in the window, or focuses the window that shows
// it already.
func (a *App) showWorkspace(w *Workspace) {
	if a.st == nil || w == nil || w == a.ws {
		return
	}
	if w.app != nil {
		w.app.front()
		return
	}
	a.park()
	a.show(w)
	a.st.save()
}

// showSpace shows the nth space, from 1; 9 is the last, as showTab's
// numbers the tabs. A number no space has does nothing.
func (a *App) showSpace(n int) {
	if a.st == nil || n < 1 || n > 9 {
		return
	}
	a.showProjectN(n)
}

// newWindowCmd opens a window of a new workspace.
func (a *App) newWindowCmd() {
	if a.st != nil {
		a.st.openNew()
	}
}

// cycleWorkspace shows the next workspace that no other window shows,
// toward d.
func (a *App) cycleWorkspace(d int) {
	if a.st == nil {
		return
	}
	ws := a.st.workspaces
	i, n := slices.Index(ws, a.ws), len(ws)
	for k := 1; k < n; k++ {
		if o := ws[((i+d*k)%n+n)%n]; o.app == nil {
			a.showWorkspace(o)
			return
		}
	}
}

// renameWorkspace names the window's workspace; an empty name keeps the
// one it has.
func (a *App) renameWorkspace(name string) {
	if name = strings.TrimSpace(name); name != "" && a.ws != nil {
		a.ws.Name = name
		a.changed()
	}
}

// closeWorkspace ends the sessions of the window's workspace and forgets
// it; the window shows another, which no window shows, or a new one.
func (a *App) closeWorkspace() {
	st, w := a.st, a.ws
	if st == nil || w == nil {
		return
	}
	for _, t := range a.tabs {
		for _, p := range t.allPanes() {
			a.disposePane(p, true)
		}
	}
	a.tabs = nil
	next := st.freeAfter(w)
	st.remove(w)
	a.detach()
	if next == nil {
		next = st.freeWorkspace()
	}
	if next == nil {
		if a.win != nil {
			a.win.Close()
		}
		st.save()
		return
	}
	a.show(next)
	st.save()
}

// emptied follows the close of the last tab of the window's workspace,
// which goes: the window shows another that no window shows, or closes.
// It reports whether the window stays.
func (a *App) emptied() bool {
	st, w := a.st, a.ws
	if st == nil || w == nil {
		return false
	}
	// A project stays with no tab, as its host keeps it (docs/MOD-002-projects.md),
	// and so do a host's tabs with no project: the window shows another.
	next := st.freeAfter(w)
	if next == nil {
		st.save()
		return false
	}
	a.show(next)
	st.save()
	return true
}

// freeAfter is the first workspace no window shows, with a tab, of a host
// connected, after w in their order, else before it; nil for none.
func (st *store) freeAfter(w *Workspace) *Workspace {
	i := slices.Index(st.workspaces, w)
	n := len(st.workspaces)
	for d := 1; d <= n; d++ {
		o := st.workspaces[((i+d)%n+n)%n]
		if o != w && o.app == nil && !o.offline() && o.tabCount() > 0 {
			return o
		}
	}
	return nil
}

// moveTabToSpace moves a tab to the end of space w, its sessions going
// on: into the window that shows w, or into w's layout. The tab is in w
// before it leaves the window, so that the layout the window's last tab
// leaves with, as a closed last tab does, has it there.
func (a *App) moveTabToSpace(t *Tab, w *Workspace) {
	st := a.st
	if st == nil || !slices.Contains(st.workspaces, w) || !a.canMoveTab(t, w) {
		// Another host's workspace would end the tab's sessions here and
		// take none of them there: a tab lives on one host.
		return
	}
	s := a.savedTab(t)
	a.closePanes([]*Tab{t})
	if o := w.app; o != nil {
		l := o.snapshot()
		l.Tabs = append(l.Tabs, s)
		// The tab keeps its ID there: this window's no longer has it.
		tabs := a.tabs
		a.tabs = slices.DeleteFunc(slices.Clone(tabs), func(x *Tab) bool { return x == t })
		o.reconcile(l)
		a.tabs = tabs
		o.changed()
	} else {
		w.unkeep()
		w.layout.Tabs = append(w.layout.Tabs, s)
	}
	a.removeTab(t)
	st.save()
}
