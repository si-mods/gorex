package main

import (
	"cmp"
	"fmt"
	"log"
	"os"
	"runtime"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/egoist/mygo"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"gorex/internal/rex"
	"gorex/locales"
)

// hostButton is the host chip as an icon, for the sidebar's foot: the
// same panel opens from it. A remote host that is not connected shows as
// a dot on the icon and in the button's label and tooltip; one making
// its first attempt, as every launch does, is not flagged: it shows
// once that attempt failed.
func (a *App) hostButton(k *colors) {
	name, _, glyph := a.hostIdentity()
	label := locales.HostLabel(name)
	var bad *hostConn
	away := a.awayHosts()
	for _, h := range away {
		if bad == nil || (h.state == hostFailed && bad.state != hostFailed) {
			bad = h
		}
	}
	if bad != nil {
		status, _, _ := hostStatus(bad)
		label = locales.HostLabelIssue(name, a.hostName(bad), status, len(away)-1)
	}
	b := iconButtonWith(k, glyph, label, 30, 16, a.hostOpen, func() {
		// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		if bad != nil {
			// TODO(mygo 1.0): .Radius(k.capsule(7)) became a field of a ui.Style made once, as the view runs once: if it changes, give Style a function, .Style(func() ui.Style { return ui.Style{…} }), reading signals
			// TODO(mygo 1.0): .Background(hostDot(k, bad)) became a field of a ui.Style made once, as the view runs once: if it changes, give Style a function, .Style(func() ui.Style { return ui.Style{…} }), reading signals
			ui.Box().Style(ui.Style{Position: s.Absolute, Top: 5, Right: 5, Width: 7, Height: 7, Radius: k.capsule(7), Background: hostDot(k, bad)})
		}
	}).Tooltip(label)
	// TODO(mygo 1.0): this handler changes a.hostOpen, which the view now reads once: keep it in a signal (ui.NewSignal) and give the elements showing it the signal or a function
	b.OnClick(func() {
		a.hostOpen = !a.hostOpen
	})
	a.hostPopover(k, b, name, glyph)
}

// awayHosts is the remote hosts that are not connected, but for those
// making their first attempt.
func (a *App) awayHosts() (away []*hostConn) {
	for _, h := range a.hosts {
		if h.state != hostConnected && h.state != hostConnecting {
			away = append(away, h)
		}
	}
	return
}

// hostIdentity is this machine's name, model, and the icon that stands
// for it.
func (a *App) hostIdentity() (name, model, glyph string) {
	h := a.hello.Host
	name, model = h.Name, h.Model
	if name == "" {
		name, _ = os.Hostname()
		name = strings.TrimSuffix(name, ".local")
	}
	return name, model, hostGlyph(h, runtime.GOOS == "windows")
}

// hostGlyph is the icon that stands for a machine the server described,
// windows telling that it runs Windows.
func hostGlyph(h rex.HostInfo, windows bool) string {
	switch {
	case strings.Contains(h.Model, "MacBook"), h.Portable:
		return "laptop"
	case strings.Contains(h.Model, "iMac"), windows:
		return "monitor"
	case strings.Contains(h.Model, "Mac mini"):
		return "mac-mini"
	case h.Model == "Linux":
		return "server"
	}
	return "mac-studio"
}

// remoteGlyph is the icon of a remote host: the one the user chose, else
// as its last hello described it, kept while it is away; a server, before
// it ever connected or when it said nothing of its machine.
func (h *hostConn) remoteGlyph() string {
	return cmp.Or(knownGlyph(h.Icon), knownGlyph(h.Glyph), "server")
}

// knownGlyph is g if it is one of hostIcons, else "": hosts.json may name
// an icon this build lacks, from a newer one or a hand's edit.
func knownGlyph(g string) string {
	if slices.ContainsFunc(hostIcons, func(i hostIcon) bool { return i.glyph == g }) {
		return g
	}
	return ""
}

type hostIcon struct {
	glyph string
	name  func() string
}

// hostIcons are the icons the user can give a remote host, as the iOS app
// offers them, with their names.
var hostIcons = []hostIcon{
	{"globe", locales.HostIconGlobe},
	{"server", locales.HostIconServer},
	{"cloud", locales.HostIconCloud},
	{"laptop", func() string { return "MacBook" }},
	{"mac-mini", func() string { return "Mac mini" }},
	{"mac-studio", func() string { return "Mac Studio" }},
	{"monitor", locales.HostIconDesktop},
}

// hostIconMenu fills a menu with the icons h can take, the one it has
// checked: Automatic, which follows its machine, and those of hostIcons.
func (a *App) hostIconMenu(m *ui.Menu, h *hostConn) {
	if m.Item(locales.HostIconAutomatic()).Icon(menuIcon(cmp.Or(knownGlyph(h.Glyph), "server"))).Checked(knownGlyph(h.Icon) == "").Chosen() {
		a.setHostIcon(h, "")
	}
	m.Separator()
	for _, it := range hostIcons {
		if m.Item(it.name()).Icon(menuIcon(it.glyph)).Checked(h.Icon == it.glyph).Chosen() {
			a.setHostIcon(h, it.glyph)
		}
	}
}

// setHostIcon gives h the icon it shows by in every window, "" for its
// machine's.
func (a *App) setHostIcon(h *hostConn, glyph string) {
	h.mu.Lock()
	h.Icon = glyph
	h.mu.Unlock()
	a.saveHosts()
	if a.st != nil {
		a.st.redraw()
	}
}

// menuIcons are the icons of menu items, by glyph, each made once.
var (
	menuIconsMu sync.Mutex
	menuIcons   = map[string]*mygo.MenuIcon{}
)

// menuIcon is the menu items' icon of the SVG named name, in the color of
// their text.
func menuIcon(name string) *mygo.MenuIcon {
	menuIconsMu.Lock()
	defer menuIconsMu.Unlock()
	if m, ok := menuIcons[name]; ok {
		return m
	}
	svg := icon(name)
	if svg == nil {
		if len(menuIcons) < 512 {
			menuIcons[name] = nil
		}
		return nil
	}
	m, err := mygo.NewMenuIconSVG(svg, true)
	if err != nil {
		log.Printf("gorex: menu icon %q: %v", name, err)
		if len(menuIcons) < 512 {
			menuIcons[name] = nil
		}
		return nil
	}
	menuIcons[name] = m
	return m
}

// hostPopover opens the host's panel from its anchor, a margin below it,
// or above where there is no room below.
func (a *App) hostPopover(k *colors, anchor ui.Element, name, glyph string) {
	c := ui.Current()
	popoverBase(anchor, &a.hostOpen, func(panel ui.Element, _ bool) {
		k := k.window() // the panel is the window's, not the sidebar's face
		// TODO(mygo 1.0): c.Size() returns a ui.Reader[ui.Size] (.Get().Width, .Get().Height) in 1.0: read it with Get in a binding to follow it
		_, winH := c.Size()
		// No higher than the room on the side it opens on, the larger:
		// above the button at the sidebar's foot, it would otherwise cover
		// the button or go past the window's top.
		room := winH - 24
		if r := anchor.Bounds(); r.H > 0 {
			room = min(room, max(r.Y, winH-r.Y-r.H)-16)
		}
		// TODO(mygo 1.0): .Border(k.borderW()) became a field of a ui.Style made once, as the view runs once: if it changes, give Style a function, .Style(func() ui.Style { return ui.Style{…} }), reading signals
		popoverShadow(glassPanel(panel.Margin(8, 0, 0, 0).MaxHeight(room).Width(300).Padding(14).Radius(k.radius(radiusXL)), k).Style(ui.Style{BorderWidth: k.borderW(), BorderColor: k.panelBorder}), k)
		// A short window scrolls the panel's body.
		ui.ScrollView().Style(ui.Style{MinHeight: s.Px(0)}).Children(func() {
			ui.Column().Style(ui.Style{Gap: 12}).Children(func() { a.hostPanel(k, name, glyph) })
		})
	})
}

func (a *App) hostPanel(k *colors, name, glyph string) {
	h := a.hello.Host
	ui.Row().Style(ui.Style{Gap: 10, Align: s.Center}).Children(func() {
		// TODO(mygo 1.0): .Radius(k.radius(radiusM)) became a field of a ui.Style made once, as the view runs once: if it changes, give Style a function, .Style(func() ui.Style { return ui.Style{…} }), reading signals
		// TODO(mygo 1.0): .Background(k.hover) became a field of a ui.Style made once, as the view runs once: if it changes, give Style a function, .Style(func() ui.Style { return ui.Style{…} }), reading signals
		ui.Box().Style(ui.Style{Width: 38, Height: 38, Radius: k.radius(radiusM), Background: k.hover, Align: s.Center, Justify: s.Center}).Children(func() {
			glyphIcon(glyph, 24, k.text)
		})
		ui.Column().Style(ui.Style{Grow: 1, MinWidth: s.Px(0)}).Children(func() {
			// TODO(mygo 1.0): .TextColor(k.text) became a field of a ui.Style made once, as the view runs once: if it changes, give Style a function, .Style(func() ui.Style { return ui.Style{…} }), reading signals
			ui.Text(name).Style(ui.Style{FontSize: fontTitle, FontWeight: 700, TextColor: k.text, MaxLines: 1, Ellipsis: "…"})
			ui.Row().Style(ui.Style{Gap: 6, Align: s.Center}).Children(func() {
				// TODO(mygo 1.0): .Radius(k.capsule(7)) became a field of a ui.Style made once, as the view runs once: if it changes, give Style a function, .Style(func() ui.Style { return ui.Style{…} }), reading signals
				// TODO(mygo 1.0): .Background(k.busy) became a field of a ui.Style made once, as the view runs once: if it changes, give Style a function, .Style(func() ui.Style { return ui.Style{…} }), reading signals
				ui.Box().Style(ui.Style{Width: 7, Height: 7, Radius: k.capsule(7), Background: k.busy})
				// TODO(mygo 1.0): .TextColor(k.textMuted) became a field of a ui.Style made once, as the view runs once: if it changes, give Style a function, .Style(func() ui.Style { return ui.Style{…} }), reading signals
				ui.Text(locales.HostConnected(thisMachine())).Style(ui.Style{FontSize: fontSubhead, TextColor: k.textMuted})
			})
		})
	})
	ui.Divider()
	row := func(label, value string) {
		if value == "" {
			return
		}
		ui.Row().Style(ui.Style{Gap: 12}).Children(func() {
			// TODO(mygo 1.0): .TextColor(k.textMuted) became a field of a ui.Style made once, as the view runs once: if it changes, give Style a function, .Style(func() ui.Style { return ui.Style{…} }), reading signals
			ui.Text(label).Style(ui.Style{FontSize: fontCallout, TextColor: k.textMuted, Width: 78})
			// TODO(mygo 1.0): .TextColor(k.text) became a field of a ui.Style made once, as the view runs once: if it changes, give Style a function, .Style(func() ui.Style { return ui.Style{…} }), reading signals
			ui.Text(value).Style(ui.Style{FontSize: fontCallout, TextColor: k.text, Grow: 1, MinWidth: s.Px(0), MaxLines: 1, Ellipsis: "…"})
		})
	}
	ui.Column().Style(ui.Style{Gap: 8}).Children(func() { hostFacts(h, row) })
	ui.Divider()
	sessions, running := a.sessionCounts()
	ui.Column().Style(ui.Style{Gap: 8}).Children(func() {
		row(locales.HostServer(), a.serverUp())
		row(locales.HostSessions(), locales.HostSessionCount(sessions, running))
	})
	ui.Divider()
	a.hostsInPanel(k)
}

// hostsInPanel leads, from the host's panel, to the remote hosts: it
// names those the host button flags, with a button to the Remote Hosts
// settings, or, with no hosts saved, a button that adds one.
func (a *App) hostsInPanel(k *colors) {
	away := a.awayHosts()
	// TODO(mygo 1.0): this loop runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
	for _, h := range away {
		status, _, _ := hostStatus(h)
		ui.Row().Key(hostKey(h)).Style(ui.Style{Gap: 8, Align: s.Center}).Children(func() {
			// TODO(mygo 1.0): .Radius(k.capsule(7)) became a field of a ui.Style made once, as the view runs once: if it changes, give Style a function, .Style(func() ui.Style { return ui.Style{…} }), reading signals
			// TODO(mygo 1.0): .Background(hostDot(k, h)) became a field of a ui.Style made once, as the view runs once: if it changes, give Style a function, .Style(func() ui.Style { return ui.Style{…} }), reading signals
			ui.Box().Style(ui.Style{Width: 7, Height: 7, Radius: k.capsule(7), Background: hostDot(k, h), NoShrink: true})
			// TODO(mygo 1.0): .TextColor(k.text) became a field of a ui.Style made once, as the view runs once: if it changes, give Style a function, .Style(func() ui.Style { return ui.Style{…} }), reading signals
			ui.Text(a.hostName(h)).Style(ui.Style{FontSize: fontCallout, FontWeight: 600, TextColor: k.text, MinWidth: s.Px(0), MaxLines: 1, Ellipsis: "…"})
			// TODO(mygo 1.0): .TextColor(k.textMuted) became a field of a ui.Style made once, as the view runs once: if it changes, give Style a function, .Style(func() ui.Style { return ui.Style{…} }), reading signals
			ui.Text(status).Style(ui.Style{FontSize: fontCallout, TextColor: k.textMuted, NoShrink: true})
		})
	}
	label := locales.HostsManage()
	switch {
	case len(a.hosts) == 0:
		label = locales.HostsAdd()
	case len(away) == 0:
		return
	}
	// TODO(mygo 1.0): this handler changes a.hostOpen, which the view now reads once: keep it in a signal (ui.NewSignal) and give the elements showing it the signal or a function
	ui.Button(label).OnClick(func() {
		a.hostOpen = false
		a.openSettingsAt("hosts")
		if len(a.hosts) == 0 {
			a.openAddHost()
		}
	})
}

// hostFacts tells the machine h's facts to row, each as its label and
// value: its model, chip, memory, system and user.
func hostFacts(h rex.HostInfo, row func(label, value string)) {
	row(locales.HostModel(), h.Model)
	row(locales.HostChip(), h.Chip)
	if h.Memory > 0 {
		row(locales.HostMemory(), fmt.Sprintf("%d GB", h.Memory>>30))
	}
	row(locales.HostSystem(), h.OS)
	row(locales.HostUser(), h.User)
}

// sessionCounts is how many sessions the window has open, and how many of
// them run a program.
func (a *App) sessionCounts() (sessions, running int) {
	for _, t := range a.tabs {
		for _, p := range t.allPanes() {
			sessions++
			if !p.info.Idle && p.info.Program != "" {
				running++
			}
		}
	}
	return
}

// serverUp says how long this machine's server has run, as of the frame,
// which comes again in a second.
func (a *App) serverUp() string {
	c := ui.Current()
	// TODO(mygo 1.0): c.After(d) asked for a frame later; c.After(d, fn) runs fn then (returning a cancel func): change state in fn
	c.After(time.Second)
	return locales.HostServerUp(a.hello.PID, roundDur(c.Now().Sub(a.hello.Started)))
}

func roundDur(d time.Duration) string {
	switch {
	case d < time.Minute:
		return locales.HostDurSeconds(int(d.Seconds()))
	case d < time.Hour:
		return locales.HostDurMinutes(int(d.Minutes()))
	case d < 48*time.Hour:
		return locales.HostDurHoursMinutes(int(d.Hours()), int(d.Minutes())%60)
	}
	return locales.HostDurDays(int(d.Hours() / 24))
}

// thisMachine names the machine the app runs on, as its system does.
func thisMachine() string { return locales.HostThisMachine(runtime.GOOS) }
