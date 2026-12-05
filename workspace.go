package main

import (
	"bytes"
	"fmt"
	"log"
	"slices"
	"sync"
	"sync/atomic"
	"time"

	"github.com/egoist/mygo"

	"gorex/internal/layout"
	"gorex/internal/rex"
	"gorex/locales"
)

// Workspace is what Rex and the interface call a session: tabs of their
// own, shown in one window at a time, named with a random label as
// "icy-ridge". The code calls it a workspace, as a session there is a
// terminal of the session server (Pane.SID).
type Workspace struct {
	ID   string
	Name string
	// Color is the space's color: a preset id from layout.Palette, a custom
	// "#rrggbb", or "" for the default look.
	Color string
	// Icon is an optional built-in glyph name for this project ("" = folder).
	Icon string
	// Dir is the project's folder on its host, "" for the host's tabs with
	// no project (docs/MOD-002-projects.md). Space is the space the project shows
	// in, "" for Default, and Used when a tab of it last took input or was
	// made: the host keeps them.
	Dir, Space string
	Used       time.Time
	// Launchers are the pinned agent CLI IDs for this project's quick
	// launcher row (nil = all detected, non-nil empty = none).
	Launchers *[]string
	// Prompts are reusable prompt snippets saved on this project.
	Prompts []layout.PromptSnippet
	// host is the host whose layout keeps the workspace, nil for this
	// machine's: its tabs and panes live there (hostlayout.go).
	host *hostConn
	// layout is its tabs while no window shows it; app is the window that
	// shows it, whose tabs are then its own.
	layout savedLayout
	app    *App
	// kept are the live tabs of the window that last showed it, which
	// shows them again as they were; nil when none.
	kept *keptTabs
}

// keptTabs are a window's tabs of a space it went away from.
type keptTabs struct {
	app    *App
	tabs   []*Tab
	active int
}

// unkeep closes the panes a window kept of the space, which then shows
// from its layout.
func (w *Workspace) unkeep() {
	if k := w.kept; k != nil {
		w.kept = nil
		k.app.closePanes(k.tabs)
	}
}

// unkeepAll closes the panes window a keeps of the spaces it went away
// from: their callbacks are a's.
func (st *store) unkeepAll(a *App) {
	for _, w := range st.workspaces {
		if w.kept != nil && w.kept.app == a {
			w.unkeep()
		}
	}
}

// status is the most urgent status of the workspace's sessions, from the
// window that shows it or, hidden, from the last session list.
func (st *store) status(w *Workspace) *rex.ProgramStatus {
	if w == nil {
		return nil
	}
	if w.app != nil {
		var all []rex.ProgramStatus
		for _, t := range w.app.tabs {
			for _, p := range t.allPanes() {
				if s := p.status(); s != nil {
					all = append(all, *s)
				}
			}
		}
		return rex.MostUrgent(all, time.Time{})
	}
	var all []rex.ProgramStatus
	st.eachHost(func(h *hostConn) {
		if s := st.hiddenStatus(w, h); s != nil {
			all = append(all, *s)
		}
	})
	return rex.MostUrgent(all, time.Time{})
}

// eachHost calls fn with this machine, nil, then each host.
func (st *store) eachHost(fn func(h *hostConn)) {
	fn(nil)
	for _, h := range st.hosts {
		fn(h)
	}
}

// hiddenStatus is the most urgent status of the sessions of host h, nil
// for this machine, in the layout of a workspace no window shows: from
// the machine's last session list, none while a host is not connected.
func (st *store) hiddenStatus(w *Workspace, h *hostConn) *rex.ProgramStatus {
	infos, id, ok := st.listOf(h)
	if !ok {
		return nil
	}
	var all []rex.ProgramStatus
	st.visitSIDs(w, id, func(sid string) {
		if s := rex.MostUrgent(infos[sid].Statuses, st.seenOf(sid, infos[sid])); s != nil {
			all = append(all, *s)
		}
	})
	return rex.MostUrgent(all, time.Time{})
}

// savedTabStatus is the most urgent record of a tab of a workspace no
// window shows, from its panes' sessions of host id in the host's last
// list, as Tab.status picks a shown tab's and visitSIDs picks a
// workspace's. Offline, or a session not listed yet, has none.
func (st *store) savedTabStatus(t savedTab, id string, infos map[string]rex.SessionInfo) *rex.ProgramStatus {
	var all []rex.ProgramStatus
	for _, root := range t.Roots() {
		for _, n := range layout.Leaves(root) {
			if n.SID == "" || n.Host != id {
				continue
			}
			in, ok := infos[n.SID]
			if !ok {
				continue
			}
			if s := rex.MostUrgent(in.Statuses, st.seenOf(n.SID, in)); s != nil {
				all = append(all, *s)
			}
		}
	}
	return rex.MostUrgent(all, time.Time{})
}

// savedTabScheduled reports whether any live session inside a saved tab carries
// a non-empty "schedule" label (MOD-028).
func savedTabScheduled(t savedTab, id string, infos map[string]rex.SessionInfo) bool {
	for _, root := range t.Roots() {
		for _, n := range layout.Leaves(root) {
			if n.SID == "" || n.Host != id {
				continue
			}
			if in, ok := infos[n.SID]; ok && sessionScheduled(in) {
				return true
			}
		}
	}
	return false
}

// listOf is the last session list of host h, nil for this machine, and
// the id the layouts name the host by; not ok while a host is not
// connected, whose list is old.
func (st *store) listOf(h *hostConn) (infos map[string]rex.SessionInfo, id string, ok bool) {
	if h == nil {
		return st.infos, "", true
	}
	if h.state != hostConnected {
		return nil, "", false
	}
	return h.infos, h.ID, true
}

// recordSeen notes that a session's status was seen, for a server that
// does not keep it (seenOf).
func (st *store) recordSeen(sid string, at time.Time) {
	if sid == "" || at.IsZero() {
		return
	}
	if st.seen == nil {
		st.seen = map[string]time.Time{}
	}
	if at.After(st.seen[sid]) {
		st.seen[sid] = at
	}
}

// seenOf is when session sid's done and error records were seen till: the
// later of what its server keeps, in its info in, and what this app's
// panes saw, for a server that keeps none.
func (st *store) seenOf(sid string, in rex.SessionInfo) time.Time {
	if t := st.seen[sid]; t.After(in.StatusSeen) {
		return t
	}
	return in.StatusSeen
}

// tabCount is how many tabs the workspace has.
func (w *Workspace) tabCount() int {
	if w.app != nil {
		return len(w.app.tabs)
	}
	return len(w.layout.Tabs)
}

// store owns the workspaces of the app, the one process GoRex runs as, and
// its windows, each of which shows one: it saves them all, one layout at a
// time, so that no window writes over another's.
type store struct {
	client *rex.Client
	hello  rex.Hello
	agents []rex.AgentInfo
	errMsg func(locales.Messages) string
	hosts  []*hostConn
	// tailnetHosts are the GoRex hosts the tailnet showed, as its last
	// status read them: the windows' sheet that adds a host offers each,
	// and none of them is a host until the user adds it
	// (reconcileTailnet, addFoundHost).
	tailnetHosts []rex.TailnetHost
	// hostsUp tells that the hosts were read and are connected to;
	// hostsLost that hosts.json would not read.
	hostsUp, hostsLost bool
	// killsTaken are the kills of the server's layout the app took, until
	// the layout no longer has them (takeKills).
	killsTaken map[layout.Kill]bool
	// upgradeFailed is the PID of the server whose upgrade from the running
	// app failed (upgradeServer): adopt does not try it again, and offers
	// the restart.
	upgradeFailed int
	// refreshMenus rebuilds the menu bar after the packs' commands changed
	// (reloadExtPacks); a field so its call site escapes the init-order
	// graph — the menu build reaches newWindow.
	refreshMenus func()

	workspaces []*Workspace
	// notifyOff tells that macOS refused the last notification: the user
	// turned GoRex's notifications off (notified).
	notifyOff bool
	// placed is, while reconcile takes a layout, the space of each tab ID
	// the layout has once: a tab another client moved to another space
	// keeps its ID there, though the window it leaves still has it
	// (tabUIDTaken).
	placed map[string]string
	// badge is the count the app icon shows.
	badge int
	// jumped is the pane the jump to the pane that needs you went to last.
	jumped jumpMark
	// infos are this machine's sessions, as the windows last polled them,
	// for the status of workspaces no window shows; seen is when each
	// session's done or error record was seen by a pane of this app
	// (seenOf).
	infos map[string]rex.SessionInfo
	seen  map[string]time.Time
	// pollPoke wakes st.poll immediately when the server's subscribe stream
	// reports a session, takeover or port change; pollSubscribed lets poll
	// relax its fallback timer while the event stream is active.
	pollPokeMu     sync.Mutex
	pollPoke       chan struct{}
	pollSubscribed atomic.Int32
	// shown close the notifications shown of each session, by notifyKey,
	// till its pane is seen; clicked is the ID of the notification the
	// user clicked last that found no pane yet, as of clickedAt.
	shown     map[string][]func()
	clicked   string
	clickedAt time.Time
	// apps are the open windows, the most recently focused first.
	apps []*App
	// polling stops the poll of this machine's server, which runs while
	// a window is open; nil while none runs.
	polling chan struct{}
	// lastClosed is the workspace of the last window, once it closed: it
	// opens again with the app, or as the app is activated (macOS).
	lastClosed *Workspace

	started, quitting, debugging bool
	// debugWin is the window, from 1 by place, the debug hook's lines
	// target; 0 for the one focused last.
	debugWin int
	// noAccel are the menu shortcuts a keymap binding takes over, and
	// recording takes every accelerator while the keyboard records.
	noAccel   map[string]bool
	recording bool
	// base is the server's layout, as the app knows it: the one it took
	// last, with the changes it sent since (out). The app sends what it
	// changes of it, and nothing while readOnly, its server one of before
	// the server made the layout's changes (rex.CapabilityLayoutServer).
	base     savedStore
	out      outbox
	readOnly bool
	// adopting are the adoptions on their way to their hosts, by ID
	// (sendAdoptions).
	adopting map[string]bool
	// adoptRefused are the adoptions a host refused, by ID: they go to it
	// again once it connects anew (retryAdoptions).
	adoptRefused map[string]*hostConn
}

// The layout the server keeps, opaque to it: every workspace, and which
// of them the windows showed, in the order of their places.
type savedStore = layout.Store

// savedWorkspace is a workspace as the layout keeps it.
type savedWorkspace = layout.Workspace

// saved is the layout of every workspace, and of the windows.
func (st *store) saved() savedStore {
	s := savedStore{Version: layout.Version, Sessions: []savedWorkspace{}, Windows: st.windowIDs(), Spaces: st.base.Spaces, HiddenSpaces: st.base.HiddenSpaces}
	for _, w := range st.workspaces {
		if w.host != nil {
			continue
		}
		l := w.savedLayout()
		s.Sessions = append(s.Sessions, savedWorkspace{ID: w.ID, Name: w.Name, Color: w.Color, Icon: w.Icon, Dir: w.Dir, Space: w.Space, Used: w.Used, Launchers: cloneStringSlicePtr(w.Launchers), Prompts: slices.Clone(w.Prompts), Layout: l})
		if len(s.Windows) > 0 && w.ID == s.Windows[0] {
			s.Layout = l
		}
	}
	return s
}

// savedLayout is the workspace's layout: its window's tabs, when one
// shows it.
func (w *Workspace) savedLayout() savedLayout {
	if w.app != nil {
		return w.app.snapshot()
	}
	return w.layout
}

// windowIDs are the workspaces of the windows, in the order of their
// places; that of the last window once it closed.
func (st *store) windowIDs() []string {
	apps := slices.Clone(st.apps)
	slices.SortFunc(apps, func(x, y *App) int { return x.slot - y.slot })
	ids := []string{}
	for _, a := range apps {
		// A window that shows another host's project names none of this
		// machine's: settings keep what it shows (shownKey).
		if a.ws != nil && a.ws.host == nil {
			ids = append(ids, a.ws.ID)
		}
	}
	if len(ids) == 0 && st.lastClosed != nil && st.lastClosed.host == nil && slices.Contains(st.workspaces, st.lastClosed) {
		ids = append(ids, st.lastClosed.ID)
	}
	return ids
}

// save sends the server what the app changed of the layout since the
// server's (base), as commands (diffLayout), after those it sent before.
func (st *store) save() {
	st.queue()
	st.out.kick()
}

// queue queues what the app changed of the layout, to send.
func (st *store) queue() {
	for _, a := range st.apps {
		a.saveDue, a.lastSave = false, time.Now()
	}
	if st.client == nil {
		return
	}
	now := st.saved()
	st.queueHosts()
	if st.readOnly {
		// The server takes no change of the app's: the window shows the
		// server's layout again, and says why.
		if !sameArrangement(now, st.base) {
			for _, a := range st.apps {
				a.err, a.errMsg = "", locales.Messages.ServerLayoutReadOnly
			}
			st.out.refresh()
		}
		return
	}
	if batch := diffLayout(st.base, now); len(batch) > 0 {
		for _, c := range batch {
			if c.TabLayout != nil {
				logFocus(st.base, *c.TabLayout)
			}
		}
		st.out.add(rex.LayoutCommand{Op: "layout.apply", Batch: batch}, nil)
	}
	st.base = now
	// What the extension panes show the server has now.
	for _, a := range st.apps {
		for _, t := range a.tabs {
			for _, p := range t.allPanes() {
				if p.ext != nil {
					p.ext.layoutSaved(p)
				}
			}
		}
	}
}

// logFocus logs a change of a tab's focus the app sends, for the focus
// that moved by itself, once a second, in a window left alone (P3's e2e).
func logFocus(base savedStore, t layout.Tab) {
	for _, w := range base.Sessions {
		for _, b := range w.Tabs {
			if b.ID == t.ID && (b.Focus != t.Focus || b.FocusFloat != t.FocusFloat) {
				log.Printf("gorex: tab %s focus %d/%d to %d/%d", t.ID, b.Focus, b.FocusFloat, t.Focus, t.FocusFloat)
			}
		}
	}
}

// saveNow saves, and waits a second at most for the server to make it.
func (st *store) saveNow() {
	st.save()
	st.out.wait(time.Second)
}

// send asks the server for a change it makes, as a new session, after the
// app's own changes; done runs on the main thread with its answer, once
// the windows show the server's layout after it.
func (st *store) send(c rex.LayoutCommand, done func(rex.LayoutCommand)) {
	if st.readOnly || st.client == nil {
		if done != nil {
			res := rex.LayoutCommand{Code: "read_only", Error: locales.ServerLayoutReadOnly()}
			if st.client == nil {
				res = rex.LayoutCommand{Code: "failed", Error: "rex: connection to the server lost"}
			}
			done(res)
		}
		return
	}
	st.queue()
	st.out.add(c, done)
	st.out.kick()
}

// use makes c the connection the app sends its changes through, and
// follows the layout of, a server whose revisions are its own; update
// runs a change on the main thread, nil to run it at once, as tests do.
func (st *store) use(c *rex.Client, update func(func())) {
	st.out.use(c, update, st.takeLayout)
}

func (st *store) pollWakeChan() chan struct{} {
	st.pollPokeMu.Lock()
	defer st.pollPokeMu.Unlock()
	if st.pollPoke == nil {
		st.pollPoke = make(chan struct{}, 1)
	}
	return st.pollPoke
}

func (st *store) pokePoll() {
	ch := st.pollWakeChan()
	select {
	case ch <- struct{}{}:
	default:
	}
}

// follow has the app follow the layout of c's server: on each change, the
// app's own as the server made it and another client's alike, the
// workspaces take it, and the windows show it (takeLayout).
func (st *store) follow(c *rex.Client) {
	if err := c.Subscribe(); err != nil {
		log.Printf("gorex: following the layout: %v", err)
		return
	}
	st.pollSubscribed.Add(1)
	defer func() {
		st.pollSubscribed.Add(-1)
		st.pokePoll()
	}()
	st.out.follow(c)
	for ev := range c.Events() {
		switch ev.Kind {
		case "layout":
			st.out.tell(c, ev.Revision)
		case "sessions", "takeover", "ports":
			st.pokePoll()
		case "prompt":
			if ev.Prompt == nil {
				continue
			}
			p := ev.Prompt
			// The first window shows it; a question asked by an action of
			// this app waits for the answer meanwhile.
			done := make(chan struct{})
			go mygo.RunOnMain(func() {
				if a := st.commandApp(); a != nil {
					a.promptEvent(p)
				}
				close(done)
			})
			<-done
		}
	}
}

// takeLayout shows the server's layout ls: the workspaces take it, and
// the windows show their spaces' tabs of it, keeping the tabs and panes
// they have of it (App.reconcile). It does not while a gesture runs, or
// while the app has changes of its own to send, which go first: false
// then. Call it on the main thread.
func (st *store) takeLayout(ls rex.LayoutState) bool {
	for _, a := range st.apps {
		if a.gesturing() {
			a.saveDue = true // a save once it ends, and a take after it
			return false
		}
	}
	if slices.ContainsFunc(st.apps, func(a *App) bool { return a.saveDue }) {
		st.save()
	}
	// Changes queued since the read go first, built on the tabs as the
	// app knew them: the server refuses one another client's change came
	// before, and the app reads again after them.
	if st.out.pending() {
		return false
	}
	s := layout.Parse(ls.Layout)
	// What the app shows already, as its own change the server made, it
	// need not take again.
	same := sameArrangement(s, st.saved())
	st.base = s
	if !same {
		st.reconcile(s)
	}
	if len(st.apps) > 0 {
		st.takeKills(st.apps[0])
	}
	st.takeShow()
	st.sendAdoptions()
	return true
}

// takeKills ends the sessions of other hosts the server's layout names
// (layout.Store.Kills), as the app ends those its user closes (kill): it
// keeps each to end, saves the hosts once, and ends each host's through
// its client. It tells the server it took those it saved, and those of a
// host the app does not have, whose sessions go on there as a removed
// host's do, unless hosts.json would not read. A kill it took, it takes
// no more while a layout still has it, as an older one may. Call it on
// the main thread, with a window of the store.
func (st *store) takeKills(a *App) {
	kills := st.base.Kills
	for k := range st.killsTaken {
		if !slices.Contains(kills, k) {
			delete(st.killsTaken, k)
		}
	}
	if len(kills) == 0 || !st.hostsUp {
		return
	}
	var taken, kept []layout.Kill
	sids := map[*hostConn][]string{}
	for _, k := range kills {
		switch h := a.hostByID(k.Host); {
		case st.killsTaken[k]:
		case h != nil:
			sids[h] = append(sids[h], k.SID)
			kept = append(kept, k)
		case !st.hostsLost:
			taken = append(taken, k)
		}
	}
	if len(sids) > 0 {
		var run []func()
		for h, ids := range sids {
			if c := h.keepKills(ids); c != nil {
				run = append(run, func() { h.runKills(c) })
			}
		}
		if a.saveHosts() == nil {
			taken = append(taken, kept...)
		}
		for _, f := range run {
			go f()
		}
	}
	if len(taken) == 0 {
		return
	}
	if st.killsTaken == nil {
		st.killsTaken = map[layout.Kill]bool{}
	}
	for _, k := range taken {
		st.killsTaken[k] = true
	}
	st.out.add(rex.LayoutCommand{Op: "kills.taken", Kills: taken}, nil)
	st.out.kick()
}

// takeShow shows the space the server's layout asks a window to show
// (layout.Store.Show), of a client's tab.create with the focus, in the
// window focused last, and tells the server it did (show.taken). With no
// window it waits for one; one asked longer ago than showFor it drops, as
// the user moved on. Call it on the main thread.
func (st *store) takeShow() {
	id := st.base.Show
	if id == "" || len(st.apps) == 0 {
		return
	}
	if w := st.byID(id); w != nil && time.Since(st.base.ShowAt) < showFor {
		st.apps[0].showWorkspace(w)
	}
	st.out.add(rex.LayoutCommand{Op: "show.taken", Space: id}, nil)
	st.out.kick()
}

// showFor is how long a client's request to show a space stands.
const showFor = 30 * time.Second

// reconcile makes this machine's workspaces those of s (reconcileOn).
func (st *store) reconcile(s savedStore) { st.reconcileOn(nil, s) }

// reconcileOn makes host h's workspaces, nil for this machine's, those of
// s, in its order, keeping the workspace of each id it has: the windows
// show their spaces' tabs of s (App.reconcile), and, of this machine's,
// the spaces s.Windows says, by their places. A workspace s no longer has
// goes; a window that showed it, or whose workspace s left with no tabs,
// shows another no window does, or closes. Other hosts' workspaces stay.
func (st *store) reconcileOn(h *hostConn, s savedStore) {
	st.placed = map[string]string{}
	seen := map[string]bool{}
	for _, sw := range s.Sessions {
		for _, t := range sw.Tabs {
			switch {
			case t.ID == "":
			case seen[t.ID]:
				delete(st.placed, t.ID)
			default:
				seen[t.ID] = true
				st.placed[t.ID] = sw.ID
			}
		}
	}
	defer func() { st.placed = nil }()
	var mine, gone []*Workspace
	var homeless []*App
	for _, sw := range s.Sessions {
		w := st.byID(sw.ID)
		if w != nil && w.host != h {
			continue // an ID of another host's, which this one cannot take
		}
		if w == nil {
			w = &Workspace{ID: sw.ID, host: h}
		}
		w.Name, w.Color, w.Icon, w.Dir, w.Space, w.Used, w.Launchers, w.Prompts = sw.Name, sw.Color, sw.Icon, sw.Dir, sw.Space, sw.Used, cloneStringSlicePtr(sw.Launchers), slices.Clone(sw.Prompts)
		if a := w.app; a != nil {
			if !a.reconcile(sw.Layout) {
				// Emptied by another client: the space stays, as Rex
				// keeps a session of no windows, and the window goes on.
				a.leave()
				homeless = append(homeless, a)
			}
		} else {
			if w.kept != nil && !sameLayout(w.layout, sw.Layout) {
				w.unkeep()
			}
			w.layout = sw.Layout
		}
		mine = append(mine, w)
	}
	for _, w := range st.workspaces {
		if w.host == h && !slices.Contains(mine, w) {
			gone = append(gone, w)
		}
	}
	// This machine's first, then each host's, in the hosts' order.
	var next []*Workspace
	for _, o := range append([]*hostConn{nil}, st.hosts...) {
		if o == h {
			next = append(next, mine...)
			continue
		}
		for _, w := range st.workspaces {
			if w.host == o {
				next = append(next, w)
			}
		}
	}
	st.workspaces = next
	for _, w := range gone {
		if a := w.app; a != nil {
			a.closePanes(a.leave())
			homeless = append(homeless, a)
		}
		st.remove(w)
	}
	if h == nil {
		// The windows show the spaces the layout says, by their places;
		// not one that shows another host's project, which is the
		// window's own to show (settings).
		apps := slices.Clone(st.apps)
		slices.SortFunc(apps, func(x, y *App) int { return x.slot - y.slot })
		for i, a := range apps {
			if i >= len(s.Windows) {
				break
			}
			if w := st.byID(s.Windows[i]); w != nil && w != a.ws && w.app == nil && a.ws != nil && a.ws.host == nil {
				a.park()
				a.show(w)
				homeless = slices.DeleteFunc(homeless, func(o *App) bool { return o == a })
			}
		}
	}
	st.takeWanted()
	st.rehome(homeless, false)
}

// rehome shows in each window a space no window shows, with tabs, once
// the space it showed went or emptied; a window with none to show closes,
// or, with fresh, shows a new space.
func (st *store) rehome(apps []*App, fresh bool) {
	for _, a := range apps {
		var w *Workspace
		for _, o := range st.workspaces {
			if o.app == nil && o.tabCount() > 0 && !o.offline() {
				w = o
				break
			}
		}
		switch {
		case w != nil:
		case fresh:
			w = st.freeWorkspace()
		}
		if w == nil {
			if a.win != nil {
				a.win.Close()
			}
			continue
		}
		a.show(w)
	}
}

// sameLayout tells whether two layouts are the same arrangement, as the
// server keeps one (layout.Tab.Arrangement).
func sameLayout(x, y savedLayout) bool {
	if x.Active != y.Active || len(x.Tabs) != len(y.Tabs) {
		return false
	}
	for i := range x.Tabs {
		if !bytes.Equal(x.Tabs[i].Arrangement(), y.Tabs[i].Arrangement()) {
			return false
		}
	}
	return true
}

// load reads the workspaces the server keeps, and returns those of the
// windows open last.
func (st *store) load() []*Workspace {
	raw, err := st.read()
	if err != nil {
		log.Print(err)
	}
	return st.loaded(raw)
}

// read reads the layout the server keeps, as the one the app shows from
// now on.
func (st *store) read() ([]byte, error) {
	ls, err := st.client.LayoutState()
	if err != nil {
		return st.client.Layout() // a server of before revisions
	}
	st.out.took(ls.Revision, ls.Layout)
	st.base = layout.Parse(ls.Layout)
	return ls.Layout, nil
}

// loaded takes the workspaces of layout raw, and returns those of the
// windows open last.
func (st *store) loaded(raw []byte) []*Workspace {
	s := layout.Parse(raw)
	var mine []*Workspace
	for _, sw := range s.Sessions {
		mine = append(mine, &Workspace{ID: sw.ID, Name: sw.Name, Color: sw.Color, Icon: sw.Icon, Dir: sw.Dir, Space: sw.Space, Used: sw.Used, Launchers: cloneStringSlicePtr(sw.Launchers), Prompts: slices.Clone(sw.Prompts), layout: sw.Layout})
	}
	// The hosts' workspaces stay, after this machine's.
	st.workspaces = append(mine, slices.DeleteFunc(st.workspaces, func(w *Workspace) bool { return w.host == nil })...)
	var open []*Workspace
	for _, id := range s.Windows {
		open = append(open, st.byID(id))
	}
	return open
}

// reload reads the workspaces the server keeps again, for a window to
// open while none is: the server makes the clients' changes itself
// meanwhile, which the layout the app has does not show, nor must write
// over. One it cannot read leaves the workspaces as they are, and the window
// unopened, as it would save them over the server's.
func (st *store) reload() error {
	raw, err := st.read()
	if err != nil {
		return err
	}
	last := st.lastClosed
	st.loaded(raw)
	st.lastClosed = nil
	if last != nil {
		st.lastClosed = st.byID(last.ID)
	}
	return nil
}

// byID returns the workspace of an id, nil when none.
func (st *store) byID(id string) *Workspace {
	for _, w := range st.workspaces {
		if w.ID == id {
			return w
		}
	}
	return nil
}

// addWorkspace is this machine's workspace of tabs with no project, made
// when it has none, after its projects (docs/MOD-002-projects.md): a window with
// nothing else to show shows it.
func (st *store) addWorkspace() *Workspace {
	if w := st.noProjectOf(nil); w != nil {
		return w
	}
	w := &Workspace{ID: layout.NewSpaceID(), Name: layout.NoProjectName}
	i := slices.IndexFunc(st.workspaces, func(o *Workspace) bool { return o.host != nil })
	if i < 0 {
		i = len(st.workspaces)
	}
	st.workspaces = slices.Insert(st.workspaces, i, w)
	return w
}

// freeWorkspace is a workspace of this machine that no window shows: its tabs
// with no project when free, else any other free local workspace, else nil
// (every local workspace is already shown in another window, so the caller
// closes the redundant window instead of creating a duplicate No Project).
func (st *store) freeWorkspace() *Workspace {
	if w := st.addWorkspace(); w.app == nil {
		return w
	}
	for _, o := range st.workspaces {
		if o.host == nil && o.app == nil {
			return o
		}
	}
	return nil
}

// remove forgets a workspace, and the window that shows it shows none.
func (st *store) remove(w *Workspace) {
	st.workspaces = slices.DeleteFunc(st.workspaces, func(o *Workspace) bool { return o == w })
	w.unkeep()
	if w.app != nil {
		w.app.ws = nil
		w.app = nil
	}
	if st.lastClosed == w {
		st.lastClosed = nil
	}
}

// hiddenAfter returns the first workspace no window shows, after w in
// their order, else before it; nil when every one shows.
func (st *store) hiddenAfter(w *Workspace) *Workspace {
	i := slices.Index(st.workspaces, w)
	n := len(st.workspaces)
	for d := 1; d <= n; d++ {
		o := st.workspaces[((i+d)%n+n)%n]
		if o != w && o.app == nil {
			return o
		}
	}
	return nil
}

// raise puts a first among the windows, as the one focused last.
func (st *store) raise(a *App) {
	if i := slices.Index(st.apps, a); i > 0 {
		st.apps = slices.Insert(slices.Delete(st.apps, i, i+1), 0, a)
	}
}

// appOf returns the window's app, or the window focused last's for a
// window of none, as Settings; nil without windows.
func (st *store) appOf(win *mygo.Window) *App {
	for _, a := range st.apps {
		if a.win == win && win != nil {
			return a
		}
	}
	if len(st.apps) > 0 {
		return st.apps[0]
	}
	return nil
}

// freeSlot is the first place no window takes.
func (st *store) freeSlot() int {
	for i := 0; ; i++ {
		if !slices.ContainsFunc(st.apps, func(a *App) bool { return a.slot == i }) {
			return i
		}
	}
}

// stateKey names the bounds MyGo keeps of the window in a place: the first
// keeps those GoRex had of its one window.
func stateKey(slot int) string {
	if slot == 0 {
		return "main"
	}
	return fmt.Sprintf("main-%d", slot+1)
}

// redraw draws every window again.
func (st *store) redraw() {
	for _, a := range st.apps {
		a.updater()(func() {})
	}
	if w := settingsUI.win; w != nil {
		w.Update(func() {})
	}
}
