package main

import (
	"errors"
	"fmt"
	"os"
	rtmetrics "runtime/metrics"
	"strings"
	"sync"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/i18n"
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"gorex/internal/procmem"
	"gorex/internal/rex"
	"gorex/locales"
)

// Developer Mode (docs/DSK-020-developer-mode.md): a pill over the panes
// that opens to a card of each tab's memory, each host's latency and each
// pane's input latency. While the switch is off nothing here samples, and
// no request goes to a server.

// How often the panel samples: slower while it is a pill, faster while it
// is a card, which also pings the hosts. A request to a host waits at most
// devStatsTimeout, and a value the last request did not refresh shows
// dimmed once it is devStale old.
const (
	devEveryCollapsed = 5 * time.Second
	devEveryExpanded  = 2 * time.Second
	devPingEvery      = 5 * time.Second
	devStatsTimeout   = 2 * time.Second
	devStale          = 10 * time.Second
)

// devPosted runs in a sample's goroutine once its answer is posted to the
// main thread; tests wait on it.
var devPosted = func() {}

// devStats asks a host's server for the memory of sessions ids; tests
// replace it.
var devStats = func(c *rex.Client, ids []string, timeout time.Duration) ([]rex.SessionStats, error) {
	return c.Stats(ids, timeout)
}

// devSession is what the last request that answered said of a session.
type devSession struct {
	stats rex.SessionStats
	at    time.Time
}

// devState is a window's panel. The main thread owns it: a sample's
// goroutine hands its answer over through the window's updater.
type devState struct {
	// on tells that the panel has been showing since the switch turned
	// on; gen counts the switch-offs, so that an answer of a sample begun
	// before one is dropped.
	on       bool
	gen      int
	expanded bool
	// focusCard asks the card, as it opens, for the keyboard focus.
	focusCard bool
	// open are the tab rows that show their three parts, by tab key.
	open map[string]bool
	// running tells that a sample is under way, last is when one began.
	running bool
	last    time.Time
	// The app's own process, as the last sample read it; appOK is false
	// while it could not be read.
	appRSS uint64
	appOK  bool
	goHeap uint64
	// localPing is the round trip to this machine's server, once
	// localPingOK, and localPingAt when it was asked last.
	localPing   int
	localPingOK bool
	localPingAt time.Time
	session     map[string]devSession
	// noStats are the hosts whose server does not report stats, by host
	// key: "" for this machine's server, else the host's id.
	noStats map[string]bool
}

// devUnit is one request of a sample: the sessions of the window's tabs
// on one host.
type devUnit struct {
	key    string
	client *rex.Client
	ids    []string
}

// devLocal is what a sample read besides the hosts' answers: the app's own
// process, and this machine's ping, -1 when it was not asked.
type devLocal struct {
	rss   uint64
	rssOK bool
	heap  uint64
	ping  int
}

// devAnswer is a unit's answer.
type devAnswer struct {
	devUnit
	stats []rex.SessionStats
	err   error
}

// setDeveloperMode turns Developer Mode on or off, keeps it, and shows it
// in every window.
func (a *App) setDeveloperMode(on bool) {
	a.setWindowPref(func(s *settings) { s.DeveloperMode = on })
	a.devSettingChanged()
}

// devSettingChanged takes the switch as prefs have it: with it off, every
// window drops its panel's samples at once, drawn or not (Settings may be
// all that shows). Call it on the main thread.
func (a *App) devSettingChanged() {
	syncDevMode()
	if prefs.DeveloperMode {
		return
	}
	for _, o := range a.peers() {
		if o.dev.on {
			o.dev.stop(o)
		}
	}
}

// stop drops what the panel measured, as the switch turning off does.
func (d *devState) stop(a *App) {
	*d = devState{gen: d.gen + 1}
	for _, p := range a.devPanes() {
		if s := p.pstream(); s != nil {
			s.lat.reset()
		}
	}
}

// pstream is the stream of the pane's session, whether it is this
// machine's or a host's; nil for a pane with none.
func (p *Pane) pstream() *paneStream {
	if p.stream != nil {
		return p.stream
	}
	return p.remote
}

// devTabs are the tabs the window has: those it shows, then those it keeps
// live for the other projects it went away from (park).
func (a *App) devTabs() (tabs []*Tab, parked []*Tab) {
	tabs = a.tabs
	if a.st != nil {
		for _, w := range a.st.workspaces {
			if k := w.kept; k != nil && k.app == a {
				parked = append(parked, k.tabs...)
			}
		}
	}
	return tabs, parked
}

// devPanes are the terminal panes of devTabs: a pane of an extension, as a
// browser, has no session to ask about.
func (a *App) devPanes() []*Pane {
	var out []*Pane
	tabs, parked := a.devTabs()
	for _, t := range append(append([]*Tab(nil), tabs...), parked...) {
		for _, p := range t.allPanes() {
			if p.ext == nil {
				out = append(out, p)
			}
		}
	}
	return out
}

// devUnits groups the sessions of devPanes by the host they live on: one
// request for each host that is connected and has any.
func (a *App) devUnits() []devUnit {
	var units []devUnit
	at := map[string]int{}
	for _, p := range a.devPanes() {
		key, client := "", a.client
		if p.host != nil {
			key, client = p.host.ID, p.host.current()
		}
		if client == nil || p.SID == "" {
			continue
		}
		i, ok := at[key]
		if !ok {
			i = len(units)
			at[key] = i
			units = append(units, devUnit{key: key, client: client})
		}
		units[i].ids = append(units[i].ids, p.SID)
	}
	return units
}

// devPanel draws the panel over the panes of the window, and sees to its
// samples. Call it on the main thread, in the panes' column.
func (a *App) devPanel(k *colors) {
	syncDevMode()
	d := &a.dev
	if !prefs.DeveloperMode {
		if d.on {
			d.stop(a)
		}
		return
	}
	d.on = true
	a.devSample()
	for _, h := range a.hosts {
		if h.state != hostConnected {
			continue
		}
		if d.expanded {
			a.refreshHostPathEvery(h, devPingEvery)
		} else {
			a.refreshHostPath(h)
		}
	}
	m := a.devModel(time.Now())
	ui.Row().Key("dev-panel").Style(style.Position(style.Absolute), style.Top(8), style.Left(0), style.Right(0), style.Justify(style.Center), style.Align(style.Start)).PassThrough(true).Children(func() {
		if d.expanded {
			a.devCard(k, m)
		} else {
			a.devPill(k, m)
		}
	})
}

// devSample begins a sample when one is due: this machine's process, and
// one request to each host. It runs off the main thread.
func (a *App) devSample() {
	d := &a.dev
	every := devEveryCollapsed
	if d.expanded {
		every = devEveryExpanded
	}
	if d.running || time.Since(d.last) < every {
		return
	}
	d.running, d.last = true, time.Now()
	gen, units, update := d.gen, a.devUnits(), a.updater()
	pingLocal := d.expanded && a.client != nil && time.Since(d.localPingAt) >= devPingEvery
	if pingLocal {
		d.localPingAt = time.Now()
	}
	// Read on the main thread: the debug hook replaces them there.
	stats, ping, client := devStats, hostPing, a.client
	go func() {
		answers := make([]devAnswer, len(units))
		var wg sync.WaitGroup
		for i, u := range units {
			wg.Add(1)
			go func() {
				defer wg.Done()
				st, err := stats(u.client, u.ids, devStatsTimeout)
				answers[i] = devAnswer{u, st, err}
			}()
		}
		rss, err := procmem.RSS(os.Getpid())
		loc := devLocal{rss: rss, rssOK: err == nil, heap: goHeapBytes(), ping: -1}
		if pingLocal {
			if rtt, err := ping(client, devStatsTimeout); err == nil {
				loc.ping = int(rtt.Milliseconds())
			}
		}
		wg.Wait()
		update(func() { a.devApply(gen, answers, loc, every) })
		devPosted()
	}()
}

// devApply takes the answer of a sample, on the main thread, and asks for
// the frame that starts the next. An answer of a sample begun before the
// switch turned off is dropped.
func (a *App) devApply(gen int, answers []devAnswer, loc devLocal, every time.Duration) {
	d := &a.dev
	if gen != d.gen {
		return
	}
	d.running = false
	if !prefs.DeveloperMode {
		return
	}
	now := time.Now()
	d.appRSS, d.appOK, d.goHeap = loc.rss, loc.rssOK, loc.heap
	if loc.ping >= 0 {
		d.localPing, d.localPingOK = loc.ping, true
	}
	if d.session == nil {
		d.session, d.noStats = map[string]devSession{}, map[string]bool{}
	}
	for _, an := range answers {
		switch {
		case errors.Is(an.err, rex.ErrNoStats):
			d.noStats[an.key] = true
			for _, id := range an.ids {
				delete(d.session, id)
			}
		case an.err != nil:
			// The host is away or slow: its rows keep their last values,
			// which age.
		default:
			d.noStats[an.key] = false
			got := map[string]bool{}
			for _, s := range an.stats {
				d.session[s.ID], got[s.ID] = devSession{s, now}, true
			}
			for _, id := range an.ids {
				if !got[id] {
					delete(d.session, id)
				}
			}
		}
	}
	a.devWake(every)
}

// devWake draws the window again after wait, which starts the sample then
// due.
func (a *App) devWake(wait time.Duration) {
	update := a.updater()
	time.AfterFunc(wait, func() { update(func() {}) })
}

// goHeapBytes is the Go heap's live objects, from runtime/metrics.
func goHeapBytes() uint64 {
	s := []rtmetrics.Sample{{Name: "/memory/classes/heap/objects:bytes"}}
	rtmetrics.Read(s)
	if s[0].Value.Kind() != rtmetrics.KindUint64 {
		return 0
	}
	return s[0].Value.Uint64()
}

// devVal is a number of bytes the panel shows. unknown tells that some
// part of it could not be read: with n 0 it shows as "—", else as "at
// least n".
type devVal struct {
	n int64
	// set tells that the value was read or is known to be absent: the sum
	// of none takes the first value as it is.
	set     bool
	unknown bool
	// none tells that there is nothing to count, as for the program of a
	// shell at its prompt; it adds no "at least".
	none bool
	// procs is how many processes a Program value counts, and age how old
	// a value is that the last request did not refresh, 0 when it is
	// current.
	procs int
	age   time.Duration
}

func (v devVal) plus(o devVal) devVal {
	switch {
	case !v.set:
		return o
	case !o.set:
		return v
	}
	return devVal{n: v.n + o.n, set: true, unknown: v.unknown || o.unknown, none: v.none && o.none, procs: v.procs + o.procs, age: max(v.age, o.age)}
}

// text is v as the panel writes it.
func (v devVal) text() string {
	switch {
	case v.unknown && v.n == 0:
		return "—"
	case v.unknown:
		return "≥ " + byteSize(v.n)
	}
	return byteSize(v.n)
}

// devTabRow is a tab of the card: its two parts, and its name.
type devTabRow struct {
	key, name string
	parked    bool
	session   devVal
	program   devVal
}

// total is the sum of the two parts, unknown as one of them is.
func (r devTabRow) total() devVal {
	t := r.session.plus(r.program)
	t.procs, t.none = 0, false
	if !t.set {
		t = devVal{set: true}
	}
	return t
}

// devHostRow is a connected host of the card, by its alias.
type devHostRow struct {
	name              string
	connectMs, pingMs int
	path, pathKind    string
}

// devPaneRow is a terminal pane of the card and its input latency.
type devPaneRow struct {
	name         string
	last, median time.Duration
	ok           bool
}

// devModel is what the panel shows, made from the window and the last
// sample.
type devModel struct {
	appRSS, goHeap uint64
	appOK          bool
	tabs           []devTabRow
	hosts          []devHostRow
	panes          []devPaneRow
	slowestPing    int // -1 for none
}

// devModel reads the window and the last sample into what the panel shows.
func (a *App) devModel(now time.Time) devModel {
	d := &a.dev
	m := devModel{appRSS: d.appRSS, appOK: d.appOK, goHeap: d.goHeap, slowestPing: -1}
	tabs, parked := a.devTabs()
	add := func(t *Tab, isParked bool) {
		row := devTabRow{key: devTabKey(t), name: devName(t.label), parked: isParked}
		for _, p := range t.allPanes() {
			sess, prog := a.devPaneParts(p, now)
			row.session, row.program = row.session.plus(sess), row.program.plus(prog)
			if p.ext != nil {
				continue
			}
			pr := devPaneRow{name: row.name + " / " + devName(p.label)}
			if s := p.pstream(); s != nil {
				pr.last, pr.median, pr.ok = s.lat.summary()
			}
			m.panes = append(m.panes, pr)
		}
		m.tabs = append(m.tabs, row)
	}
	for _, t := range tabs {
		add(t, false)
	}
	for _, t := range parked {
		add(t, true)
	}
	if a.client != nil {
		r := devHostRow{name: thisMachine(), pingMs: -1}
		if d.localPingOK {
			r.pingMs = d.localPing
		}
		m.hosts = append(m.hosts, r)
	}
	for _, h := range a.hosts {
		if h.state != hostConnected {
			continue
		}
		r := devHostRow{name: h.label(), connectMs: h.connectMs, pingMs: h.pingMs}
		if h.path != nil {
			r.path = hostPathLine(h.path)
			switch {
			case h.path.Direct:
				r.pathKind = "direct"
			case h.path.Relay != "":
				r.pathKind = "relay"
			}
		}
		m.slowestPing = max(m.slowestPing, h.pingMs)
		m.hosts = append(m.hosts, r)
	}
	return m
}

// devTabKey names a tab for the rows that are open.
func devTabKey(t *Tab) string {
	if t.UID != "" {
		return t.UID
	}
	return fmt.Sprint(t.ID)
}

// devName is a tab's or a pane's name for a report: its program's title
// may hold a path of the user's home, which shows as "~".
func devName(label func() (string, string)) string {
	name, _ := label()
	if home, err := os.UserHomeDir(); err == nil && home != "" && home != "/" {
		name = strings.ReplaceAll(name, home, "~")
	}
	return name
}

// devPaneParts are the two parts of a pane's memory that a server reports.
// A shell at its prompt has no program: its Program is none, not unknown.
func (a *App) devPaneParts(p *Pane, now time.Time) (session, program devVal) {
	unknown := devVal{set: true, unknown: true}
	if p.ext != nil {
		// A web or extension pane has no session memory to show, and the
		// panel shows no per-pane memory of the app (DSK-020): no part.
		return devVal{set: true, none: true}, devVal{set: true, none: true}
	}
	key := ""
	if p.host != nil {
		key = p.host.ID
	}
	s, ok := a.dev.session[p.SID]
	if a.dev.noStats[key] || !ok {
		return unknown, unknown
	}
	age := now.Sub(s.at)
	if age <= devStale {
		age = 0
	}
	session = devVal{n: s.stats.ScrollbackBytes + s.stats.GraphicsBytes, set: true, age: age}
	switch pr := s.stats.Program; {
	case pr != nil:
		program = devVal{n: int64(pr.TreeRSS), set: true, unknown: pr.Truncated, procs: pr.Processes, age: age}
	case !p.info.Command && (p.info.Idle || p.info.Foreground == 0):
		// A shell at its prompt. A command session is Idle while its
		// command runs, so a missing program there is unreadable.
		program = devVal{set: true, none: true, age: age}
	default:
		// A program runs, and the server could not read its process.
		program = unknown
	}
	return session, program
}

// uiMsgs are the messages in the language the app shows.
func uiMsgs() locales.Messages { return locales.In(i18n.Locale()) }

// devPill is the collapsed panel: the app's memory and the slowest host's
// ping. A click opens the card.
func (a *App) devPill(k *colors, m devModel) {
	size := "—"
	if m.appOK {
		size = byteSize(int64(m.appRSS))
	}
	text := locales.DevPillNoPing(size)
	if m.slowestPing >= 0 {
		text = locales.DevPill(size, m.slowestPing)
	}
	// TODO(mygo 1.0): chipButton no longer takes a context: give the key to the element it makes with .Key
	pill := frostPanel(chipButton(k, text, k.capsule(26), style.Transparent).Style(style.Padding(6, 12)).Tooltip(locales.DevPanelLabel()), k, k.capsule(26))
	toastShadow(pill, k)
	// TODO(mygo 1.0): this handler changes a.dev.expanded, a.dev.focusCard, which the view now reads once: keep it in a signal (ui.NewSignal) and give the elements showing it the signal or a function
	pill.OnClick(func() {
		a.dev.expanded, a.dev.focusCard = true, true
		a.devWake(devEveryExpanded)
		a.invalidate()
	})
	pill.Children(func() {
		// TODO(mygo 1.0): .TextColor(k.text) became a field of a ui.Style made once, as the view runs once: if it changes, give Style a function, .Style(func() ui.Style { return ui.Style{…} }), reading signals
		ui.Text(text).Style(style.FontSize(fontFootnote), style.FontWeight(500), style.TextColor(k.text), style.MaxLines(1))
	})
}

// devCard is the expanded panel: the three groups, the app's own process,
// and the buttons that copy the report and fold the card.
func (a *App) devCard(k *colors, m devModel) {
	c := ui.Current()
	// TODO(mygo 1.0): c.Size() returns a ui.Reader[ui.Size] (.Get().Width, .Get().Height) in 1.0: read it with Get in a binding to follow it
	h := c.Size().Peek().Height
	radius := k.radius(radiusL)
	// TODO(mygo 1.0): .MaxHeight(max(160, min(520, h-110))) became a field of a ui.Style made once, as the view runs once: if it changes, give Style a function, .Style(func() ui.Style { return ui.Style{…} }), reading signals
	// TODO(mygo 1.0): .Radius(radius) became a field of a ui.Style made once, as the view runs once: if it changes, give Style a function, .Style(func() ui.Style { return ui.Style{…} }), reading signals
	card := frostPanel(ui.Column().Key("dev-card").Style(style.Width(380), style.MaxHeight(max(160, min(520, h-110))), style.Padding(10, 12), style.Gap(8), style.Radius(radius)).Role(ui.RoleGroup).Label(locales.DevPanelLabel()), k, radius)
	toastShadow(card, k)
	// The card takes the focus as it opens, so that Escape folds it.
	card.Focusable().FocusRing(false)
	if a.dev.focusCard {
		a.dev.focusCard = false
		// TODO(mygo 1.0): .Focus() gives the focus once and returns nothing in 1.0 (called every frame, it kept it): in a view, .AutoFocus(); from a handler, el.Focus()
		card.AutoFocus()
	}
	// TODO(mygo 1.0): an element's shortcuts are .OnKey(func(ev ui.KeyEvent) bool { … }) in 1.0, returning whether it took the key; window-wide, ui.Shortcut(mods, key, fn)
	card.OnKey(func(ev ui.KeyEvent) bool {
		if ev.Key == ui.KeyEscape && ev.Mods == 0 {
			a.devFold()
			a.invalidate()
			return true
		}
		return false
	})
	card.Children(func() {
		ui.Row().Style(style.Gap(8), style.Align(style.Center), style.NoShrink(true)).Children(func() {
			// TODO(mygo 1.0): .TextColor(k.text) became a field of a ui.Style made once, as the view runs once: if it changes, give Style a function, .Style(func() ui.Style { return ui.Style{…} }), reading signals
			ui.Text(locales.SettingsDeveloperMode()).Style(style.FontSize(fontCallout), style.FontWeight(600), style.TextColor(k.text), style.Grow(1), style.MinWidth(0), style.MaxLines(1), style.Ellipsis("…"))
			// TODO(mygo 1.0): iconButton no longer takes a context: give the key to the element it makes with .Key
			iconButton(k, "copy", locales.DevCopy(), 22, 14).Tooltip(locales.DevCopy()).OnClick(func() {
				c.WriteClipboard(a.devReport(m, time.Now()))
				a.toast.show(&toastMsg{kind: toastStatus, text: locales.DevCopied()})
			})
			// TODO(mygo 1.0): iconButton no longer takes a context: give the key to the element it makes with .Key
			iconButton(k, "x", locales.DevCollapse(), 22, 14).Tooltip(locales.DevCollapse()).OnClick(func() {
				a.devFold()
				a.invalidate()
			})
		})
		// TODO(mygo 1.0): .TextColor(k.textMuted) became a field of a ui.Style made once, as the view runs once: if it changes, give Style a function, .Style(func() ui.Style { return ui.Style{…} }), reading signals
		ui.Text(devSelfText(uiMsgs(), m)).Style(style.FontSize(fontFootnote), style.TextColor(k.textMuted), style.NoShrink(true))
		ui.ScrollView().Style(style.Grow(1), style.MinHeight(0)).Children(func() {
			ui.Column().Style(style.Gap(10)).Children(func() {
				a.devGroup(k, locales.DevTabs(), len(m.tabs), func() {
					for _, r := range m.tabs {
						a.devTabView(k, r)
					}
				})
				a.devGroup(k, locales.DevHosts(), len(m.hosts), func() {
					for _, r := range m.hosts {
						devLine(k, r.name, devHostText(uiMsgs(), r, true), false)
					}
				})
				a.devGroup(k, locales.DevPanes(), len(m.panes), func() {
					for _, r := range m.panes {
						devLine(k, r.name, devPaneText(uiMsgs(), r), false)
					}
				})
			})
		})
	})
}

// devFold folds the card to the pill and gives the keyboard back to the
// active tab's pane, as the find bar does as it closes.
func (a *App) devFold() {
	a.dev.expanded = false
	if t := a.tab(); t != nil && t.Focus != nil && !t.Focus.closed {
		a.focusReq = t.Focus
	}
	a.changed()
}

// devGroup is a group of the card: its title, and its rows, or None.
func (a *App) devGroup(k *colors, title string, n int, rows func()) {
	ui.Column().Key("group-" + title).Style(style.Gap(2)).Children(func() {
		// TODO(mygo 1.0): .TextColor(k.text) became a field of a ui.Style made once, as the view runs once: if it changes, give Style a function, .Style(func() ui.Style { return ui.Style{…} }), reading signals
		ui.Text(title).Style(style.FontSize(fontSubhead), style.FontWeight(600), style.TextColor(k.text))
		// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		if n == 0 {
			// TODO(mygo 1.0): .TextColor(k.textMuted) became a field of a ui.Style made once, as the view runs once: if it changes, give Style a function, .Style(func() ui.Style { return ui.Style{…} }), reading signals
			ui.Text(locales.DevNone()).Style(style.FontSize(fontFootnote), style.TextColor(k.textMuted))
			return
		}
		rows()
	})
}

// devLine is a row of the card: a name, and a value at its end.
func devLine(k *colors, name, value string, dim bool) {
	ui.Row().Style(style.Gap(8), style.Align(style.Center)).Children(func() {
		// TODO(mygo 1.0): .TextColor(k.textMuted) became a field of a ui.Style made once, as the view runs once: if it changes, give Style a function, .Style(func() ui.Style { return ui.Style{…} }), reading signals
		ui.Text(name).Style(style.FontSize(fontFootnote), style.TextColor(k.textMuted), style.Grow(1), style.MinWidth(0), style.MaxLines(1), style.Ellipsis("…"))
		col := k.text
		if dim {
			col = k.textMuted
		}
		// TODO(mygo 1.0): .TextColor(col) became a field of a ui.Style made once, as the view runs once: if it changes, give Style a function, .Style(func() ui.Style { return ui.Style{…} }), reading signals
		ui.Text(value).Style(style.FontSize(fontFootnote), style.TextColor(col), style.MaxLines(1), style.NoShrink(true))
	})
}

// devTabView is a tab's row: its name and total, which a click opens to
// the two parts.
func (a *App) devTabView(k *colors, r devTabRow) {
	open := a.dev.open[r.key]
	ui.Column().Key("tab-" + r.key).Style(style.Gap(2)).Children(func() {
		name := r.name
		if r.parked {
			name += " (" + locales.DevParked() + ")"
		}
		// TODO(mygo 1.0): chipButton no longer takes a context: give the key to the element it makes with .Key
		// TODO(mygo 1.0): a BorderWidth of 0 sets nothing in a 1.0 ui.Style, where 0 means not set: the element's own BorderWidth stays
		row := chipButton(k, name+", "+r.total().text(), k.radius(radiusS), style.Transparent).Style(style.BorderColor(style.Transparent), style.Gap(6), style.Padding(2, 0)).Expanded(open)
		// TODO(mygo 1.0): this handler changes a.dev.open, a.dev.open[r.key], which the view now reads once: keep it in a signal (ui.NewSignal) and give the elements showing it the signal or a function
		row.OnClick(func() {
			if a.dev.open == nil {
				a.dev.open = map[string]bool{}
			}
			a.dev.open[r.key] = !open
			a.invalidate()
		})
		row.Children(func() {
			glyphIcon(map[bool]string{false: "chevron-right", true: "chevron-down"}[open], 11, k.textMuted).Style(style.NoShrink(true))
			// TODO(mygo 1.0): .TextColor(k.text) became a field of a ui.Style made once, as the view runs once: if it changes, give Style a function, .Style(func() ui.Style { return ui.Style{…} }), reading signals
			ui.Text(name).Style(style.FontSize(fontFootnote), style.TextColor(k.text), style.Grow(1), style.MinWidth(0), style.MaxLines(1), style.Ellipsis("…"))
			// TODO(mygo 1.0): .TextColor(k.text) became a field of a ui.Style made once, as the view runs once: if it changes, give Style a function, .Style(func() ui.Style { return ui.Style{…} }), reading signals
			ui.Text(r.total().text()).Style(style.FontSize(fontFootnote), style.TextColor(k.text), style.MaxLines(1), style.NoShrink(true))
		})
		if !open {
			return
		}
		msgs := uiMsgs()
		// TODO(mygo 1.0): this loop runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		for _, part := range []struct {
			label string
			v     devVal
		}{{msgs.DevSession(), r.session}, {msgs.DevProgram(), r.program}} {
			ui.Box().Style(style.Padding(0, 0, 0, 16)).Children(func() {
				devLine(k, part.label, devValText(msgs, part.label == msgs.DevProgram(), part.v), part.v.age > 0)
			})
		}
	})
}

// devValText is a part's value with its process count and age, as the
// messages msgs say them.
func devValText(msgs locales.Messages, program bool, v devVal) string {
	s := v.text()
	if v.none {
		return msgs.DevNone()
	}
	if program && v.procs > 0 && !v.unknown {
		s = msgs.DevProcesses(byteSize(v.n), v.procs)
	}
	if v.age > 0 {
		s += " (" + msgs.DevAge(int(v.age/time.Second)) + ")"
	}
	return s
}

// devSelfText is the line about the app's own process.
func devSelfText(msgs locales.Messages, m devModel) string {
	rss := "—"
	if m.appOK {
		rss = byteSize(int64(m.appRSS))
	}
	return msgs.DevSelf(rss, byteSize(int64(m.goHeap)))
}

// devHostText is a host's connect time, ping and, on the card, its path.
func devHostText(msgs locales.Messages, r devHostRow, card bool) string {
	var segs []string
	if r.connectMs > 0 {
		segs = append(segs, msgs.HostsDiagConnect(r.connectMs))
	}
	if r.pingMs >= 0 {
		segs = append(segs, msgs.HostsDiagPing(r.pingMs))
	}
	switch {
	case card && r.path != "":
		segs = append(segs, r.path)
	case !card && r.pathKind != "":
		segs = append(segs, r.pathKind)
	}
	if len(segs) == 0 {
		return "—"
	}
	return strings.Join(segs, " · ")
}

// devPaneText is a pane's last and median input latency.
func devPaneText(msgs locales.Messages, r devPaneRow) string {
	if !r.ok {
		return msgs.DevNoLatency()
	}
	return msgs.DevLatency(int(r.last.Milliseconds()), int(r.median.Milliseconds()))
}

// devReport is the plain text the Copy button copies: the app's version,
// the time and every row of the card. It is English, not localized, for
// whoever reads a bug report, and names hosts by their alias and tabs by
// their name, with no address or path of the user's.
func (a *App) devReport(m devModel, now time.Time) string {
	msgs := locales.In("en")
	version := mygo.App.Version()
	if version == "" {
		version = "dev build"
	}
	var b strings.Builder
	fmt.Fprintf(&b, "GoRex Developer Mode report\nVersion: %s\nTime: %s\n%s\n", version, now.UTC().Format(time.RFC3339), devSelfText(msgs, m))
	fmt.Fprintf(&b, "\n%s\n", msgs.DevTabs())
	for _, r := range m.tabs {
		name := r.name
		if r.parked {
			name += " (" + msgs.DevParked() + ")"
		}
		fmt.Fprintf(&b, "  %s: %s\n", name, r.total().text())
		fmt.Fprintf(&b, "    %s: %s\n    %s: %s\n",
			msgs.DevSession(), devValText(msgs, false, r.session),
			msgs.DevProgram(), devValText(msgs, true, r.program))
	}
	fmt.Fprintf(&b, "\n%s\n", msgs.DevHosts())
	for _, r := range m.hosts {
		fmt.Fprintf(&b, "  %s: %s\n", r.name, devHostText(msgs, r, false))
	}
	fmt.Fprintf(&b, "\n%s\n", msgs.DevPanes())
	for _, r := range m.panes {
		fmt.Fprintf(&b, "  %s: %s\n", r.name, devPaneText(msgs, r))
	}
	return b.String()
}

// demoDevStats answers a stats request with made-up numbers, for the
// screenshots of the debug hook (debug.go).
func demoDevStats(_ *rex.Client, ids []string, _ time.Duration) ([]rex.SessionStats, error) {
	out := make([]rex.SessionStats, len(ids))
	for i, id := range ids {
		n := int64(i + 1)
		out[i] = rex.SessionStats{ID: id, ScrollbackBytes: 3_100_000 * n, GraphicsBytes: 800_000 * (n - 1),
			Program: &rex.ProgramStats{PID: 4242 + i, RSS: uint64(60_000_000 * n), TreeRSS: uint64(412_000_000 / n), Processes: 3 + i}}
		if i == 1 {
			out[i].Program = nil // a shell at its prompt
		}
	}
	return out, nil
}
