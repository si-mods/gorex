package main

import (
	"errors"
	"log"
	"os"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"sync/atomic"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/i18n"
	"github.com/egoist/mygo/plugins/terminal"
	mygostyle "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/editor"

	"gorex/internal/atomicfile"
	"gorex/internal/duotone"
	"gorex/internal/rex"
	"gorex/internal/rexapi"
	"gorex/locales"
)

// The settings window: a sidebar of sections and the one chosen beside it,
// as Rex's.
var settingsUI struct {
	win     *mygo.Window
	section string
	// themeQuery narrows the list of themes; fonts are the monospaced
	// families of the font picker, listed once, and themes the themes read
	// so far.
	themeQuery string
	fonts      []string
	themes     map[string]*terminal.Theme
	// fontOptions are the font picker's options, the first being the
	// choice that sets nothing, whose label follows the language; langTags
	// and langNames are the language control's, "" and its label first.
	// All are made once the window opens.
	fontOptions, langTags, langNames []string
	// apiInfo is the Rex API gateway's version and listeners, for the
	// server page's Local API group, fetched while that page shows:
	// apiLoaded when it has been asked once, apiErr when no gateway
	// answered.
	apiStop   chan struct{}
	apiInfo   rexapi.GatewayInfo
	apiErr    string
	apiLoaded bool
	// json is the settings.json page's editor, made on its first draw.
	json *jsonEditorState
	// toast is the window's toast (toast.go), as the failure of a reset
	// of the shortcuts shows.
	toast toastSlot
}

// startServerInfoPoll asks the Rex API gateway every ten seconds while the
// server page shows. Each ask is a control connection that every Rex
// client hears of, and the build cannot change while the gateway runs:
// only whether it runs, and what it listens on, is worth asking about.
func startServerInfoPoll() {
	win := settingsUI.win
	if settingsUI.apiStop != nil || win == nil {
		return
	}
	stop := make(chan struct{})
	settingsUI.apiStop = stop
	go func() {
		t := time.NewTicker(10 * time.Second)
		defer t.Stop()
		for {
			info, err := rexapi.GatewayStatus()
			win.Update(func() {
				if settingsUI.apiStop != stop {
					return
				}
				settingsUI.apiInfo, settingsUI.apiLoaded = info, true
				settingsUI.apiErr = ""
				if err != nil {
					settingsUI.apiErr = err.Error()
				}
			})
			select {
			case <-stop:
				return
			case <-t.C:
			}
		}
	}()
}

// stopServerInfoPoll stops asking the gateway, dropping what it said.
func stopServerInfoPoll() {
	if settingsUI.apiStop != nil {
		close(settingsUI.apiStop)
	}
	settingsUI.apiStop = nil
	settingsUI.apiInfo, settingsUI.apiErr, settingsUI.apiLoaded = rexapi.GatewayInfo{}, "", false
}

// openSettings opens the settings window, or shows it when open. It is a
// window of its own, which MyGo allows.
func (a *App) openSettings() {
	if w := settingsUI.win; w != nil {
		w.Show()
		w.Focus()
		return
	}
	settingsUI.section, settingsUI.themeQuery = "appearance", ""
	resetIconPacksUI()
	resetIntegrationsUI()
	settingsUI.themes = map[string]*terminal.Theme{}
	settingsUI.json = nil
	settingsUI.fonts, settingsUI.fontOptions, settingsUI.langTags = nil, nil, nil
	for _, f := range ui.FontFamilies() {
		if f.Monospaced {
			settingsUI.fonts = append(settingsUI.fonts, f.Name)
		}
	}
	opts := baseWindowOptions(locales.SettingsTitle(), "settings", 780, 540, 620, 400, mygo.Point{X: 18, Y: 19}, a.settingsView)
	// No wider than the sidebar and the settings column need.
	opts.MaxWidth = settingsSidebarW + 2*settingsPad + settingsMaxW + 4
	win := mygo.NewWindow(opts)
	settingsUI.win = win
	win.SetMenu(mygo.NewMenu(nil)) // not the terminal window's menus
	win.OnClosed(func() {
		stopRemotePoll()
		stopServerInfoPoll()
		closeAddHost()
		closeHostRename()
		remoteUI.pairQR = nil
		shortcutsUI = shortcutsState{}
		if a.st != nil && a.st.recording {
			a.st.recording = false
			doRebuildMenu(a.st)
		}
		settingsUI.win = nil
		settingsUI.toast = toastSlot{}
	})
}

// sections are the sidebar's items, each with a Kubai two-tone icon and a
// semantic primary hue for light and dark surfaces (DSK-014).
var sections = []struct {
	id, icon    string
	light, dark mygostyle.Color
	label       func(locales.Messages) string
}{
	{"appearance", "sun", mygostyle.Hex("#007AFF"), mygostyle.Hex("#3B9EFF"), locales.Messages.SettingsAppearance},          // blue
	{"terminal", "terminal", mygostyle.Hex("#3A3A3C"), mygostyle.Hex("#AEAEB2"), locales.Messages.SettingsTerminal},         // graphite
	{"theme", "sparkles", mygostyle.Hex("#AF52DE"), mygostyle.Hex("#BF6AF0"), locales.Messages.SettingsTheme},               // purple
	{"icons", "layers", mygostyle.Hex("#FF9500"), mygostyle.Hex("#FFA426"), locales.Messages.SettingsIconPacks},             // orange
	{"keyboard", "keyboard", mygostyle.Hex("#636366"), mygostyle.Hex("#98989D"), locales.Messages.SettingsKeyboard},         // gray
	{"hosts", "monitor", mygostyle.Hex("#28A745"), mygostyle.Hex("#3DD664"), locales.Messages.SettingsHosts},                // green
	{"integrations", "sparkles", mygostyle.Hex("#5856D6"), mygostyle.Hex("#7D7AFF"), locales.Messages.SettingsIntegrations}, // indigo
	{"file", "file-code", mygostyle.Hex("#1FA0B8"), mygostyle.Hex("#40C4DC"), locales.Messages.SettingsJSON},                // teal
	{"about", "info", mygostyle.Hex("#636366"), mygostyle.Hex("#98989D"), locales.Messages.SettingsAbout},                   // gray
}

// The settings window's layout: the sidebar's width, the height of the
// header rows at the top of the sidebar and of the page, the room around
// a page and between its groups, and the width hints wrap at.
const (
	settingsSidebarW = 220
	settingsHeaderH  = 52
	settingsPad      = 28
	settingsGroupGap = 20
	settingsHintW    = 560
	settingsMaxW     = 720 // the settings column, at most
)

// settingsSidebarTop is the room above the sidebar's items: the traffic
// lights' row, which the card starts under. Windows draws its controls in
// the page's header instead, and there the card takes that room.
func settingsSidebarTop() float32 {
	if ownControls {
		return 14
	}
	return settingsHeaderH
}

// settingsTheme is the widgets' theme in the settings window: the app's,
// with capsule controls, as macOS's settings have. It is the settings
// window's alone; the terminal window keeps its own.
func settingsTheme(base *ui.Theme, k *colors) *ui.Theme {
	t := widgetTheme(base, k)
	t.Radius = k.radius(radiusXL)
	return t
}

func (a *App) settingsView() {
	c := ui.Current()
	a.runPosted() // the hosts' changes, without a terminal window
	// The settings window has no workspace of its own: as the commands it
	// sends do (appOf), it shows the colors of the window focused last, so
	// a space's tint paints it as it paints the window under it.
	k := colorsOf()
	if a.st != nil {
		if o := a.st.appOf(settingsUI.win); o != nil {
			k = o.colors()
		}
	}
	c.SetTheme(settingsTheme(c.Theme(), k))
	setupMenus()
	rootBackground(k.bgBottom)
	wash, dark, moves := backgroundAlpha(), c.Theme().Dark, themeShaderMoves()
	root := ui.Row().Style(ui.Style{Width: mygostyle.Fill, Height: mygostyle.Fill, Align: mygostyle.Stretch})
	sw := windowShader(root)
	root.Draw(func(p *ui.Painter, r ui.Rect) { paintBackground(p, r, k, wash, dark, moves, sw) }).Children(func() {
		// The sidebar paints no face: the window's glass shows through it,
		// and the traffic lights sit at its top on macOS.
		ui.Column().Style(ui.Style{Width: mygostyle.Px(settingsSidebarW), NoShrink: true}).Children(func() {
			// TODO(mygo 1.0): .Height(settingsSidebarTop()) became a field of a ui.Style made once, as the view runs once: if it changes, give Style a function, .Style(func() ui.Style { return ui.Style{…} }), reading signals
			ui.Box().Style(ui.Style{Height: mygostyle.Px(settingsSidebarTop()), NoShrink: true}).DragWindow()
			ui.Column().Style(ui.Style{Grow: 1, MinHeight: mygostyle.Px(0), Padding: mygostyle.Pad(0, 10, 10, 10), Gap: 2}).Children(func() {
				a.serverCard(k)
				ui.Box().Style(ui.Style{Height: 8, NoShrink: true})
				for _, s := range sections {
					primary := s.light
					if dark {
						primary = s.dark
					}
					a.sidebarItem(k, s.id, s.icon, primary, dark, say(s.label))
				}
			})
		})
		// TODO(mygo 1.0): .Background(k.tabSep.Alpha(0.6)) became a field of a ui.Style made once, as the view runs once: if it changes, give Style a function, .Style(func() ui.Style { return ui.Style{…} }), reading signals
		ui.Box().Style(ui.Style{Width: 1, NoShrink: true, Background: k.tabSep.Alpha(0.6)})
		ui.Column().Style(ui.Style{Grow: 1, MinWidth: mygostyle.Px(0)}).Children(func() {
			a.settingsTitleBar(k)
			// The settings.json page is a code editor, which scrolls
			// itself: it takes the scroll column's place.
			if settingsUI.section == "file" {
				a.jsonSettings(k)
				return
			}
			ui.ScrollView().Style(ui.Style{Grow: 1, MinHeight: mygostyle.Px(0), Padding: mygostyle.Pad(4, settingsPad, settingsPad, settingsPad)}).Children(func() {
				ui.Column().Style(ui.Style{Gap: settingsGroupGap, MaxWidth: mygostyle.Px(settingsMaxW)}).Children(func() {
					switch settingsUI.section {
					case "server":
						a.serverSettings(k)
					case "terminal":
						a.terminalSettings(k)
					case "theme":
						a.themeSettings(k)
					case "icons":
						a.iconPacksSettings(k)
					case "keyboard":
						a.keyboardSettings(k)
					case "hosts":
						a.hostsSettings(k)
					case "integrations":
						a.integrationsSettings(k)
					case "about":
						a.aboutSettings(k)
					default:
						a.appearanceSettings(k)
					}
				})
			})
		})
	})
	settingsUI.toast.build(k, 0)
	if page := remoteUI.pairQR; page != nil {
		// A code of this machine closes once its address no longer works.
		if tailnet, lan := localRexPairs(); page.local && page.address != tailnet && page.address != lan ||
			page.rexGo && !remoteUI.st.Running {
			remoteUI.pairQR = nil
		} else {
			a.hostPairQRSheet(k, page)
		}
	}
}

// terminalFace gives e the face of the main window's unfocused tiled
// terminal pane, as paneCard draws it: the system's glass tinted by it
// under the glass setting, else the face whole. A configured theme's
// background is not taken: the settings' text is set for the window's
// colors, and could not be read over a theme of the other appearance.
func terminalFace(k *colors, e ui.Element) {
	if termOpaque {
		e.Background(k.card)
		return
	}
	bg := cardFace(k, false, false)
	if glassOn() {
		// TODO(mygo 1.0): ui.SystemGlass is not in 1.0: see docs/ui/migration.md
		e.Material(ui.SystemGlass{Tint: glassTint(k, false), Fallback: faceMaterial{bg}})
		return
	}
	e.Background(bg)
}

// sectionTitle is the title of a settings section, as the page's header
// shows it.
func sectionTitle(id string) string {
	switch id {
	case "server":
		return locales.HostServer()
	}
	for _, s := range sections {
		if s.id == id {
			return say(s.label)
		}
	}
	return locales.SettingsAppearance()
}

// settingsTitleBar is the page's header: the section's title, and the
// window's controls where the app draws them. It moves the window.
func (a *App) settingsTitleBar(k *colors) {
	c := ui.Current()
	// TODO(mygo 1.0): c.TitleBar() returns a ui.Reader[ui.TitleBar] in 1.0: read it with Get in a binding to follow it
	bar := c.TitleBar()
	// TODO(mygo 1.0): .Padding(max(bar.Right, 10)) became a field of a ui.Style made once, as the view runs once: if it changes, give Style a function, .Style(func() ui.Style { return ui.Style{…} }), reading signals
	ui.Row().Style(ui.Style{Height: mygostyle.Px(settingsHeaderH), NoShrink: true, Padding: mygostyle.Pad(0, max(bar.Right, 10), 0, settingsPad), Gap: 14, Align: mygostyle.Center}).DragWindow().Children(func() {
		// TODO(mygo 1.0): .TextColor(k.text) became a field of a ui.Style made once, as the view runs once: if it changes, give Style a function, .Style(func() ui.Style { return ui.Style{…} }), reading signals
		ui.Text(sectionTitle(settingsUI.section)).Style(ui.Style{FontSize: fontTitle, FontWeight: 700, TextColor: k.text, Grow: 1, MaxLines: 1, Ellipsis: "…"})
		windowControls(k, settingsUI.win)
	})
}

// sidebarItemH is the height of a sidebar item.
const sidebarItemH = 32

// sidebarItem is a section's chip, as a tab's: the chosen one has the
// active tab's face, and keeps its two-tone icon and its label's color.
func (a *App) sidebarItem(k *colors, id, iconName string, primary mygostyle.Color, dark bool, label string) {
	active := settingsUI.section == id
	// TODO(mygo 1.0): .Radius(pillRadius(k, sidebarItemH, k.radius(radiusM))) became a field of a ui.Style made once, as the view runs once: if it changes, give Style a function, .Style(func() ui.Style { return ui.Style{…} }), reading signals
	// TODO(mygo 1.0): Selected is gone: .AccessSelected(v) tells assistive technology, and a Checked style (with .Checked(v)) shows it
	e := ui.Row().Key(id).Style(ui.Style{Height: mygostyle.Px(sidebarItemH), Padding: mygostyle.Pad(0, 10), Gap: 10, Align: mygostyle.Center, Radius: pillRadius(k, sidebarItemH, k.radius(radiusM)), Cursor: mygostyle.CursorPointer}).Role(ui.RoleTab).Selected(active).Label(label)
	// TODO(mygo 1.0): Hovered() is gone: style the hover with Style's Hover, or follow it with .OnHover(func(in bool) { … })
	hovered := e.Hovered()
	if active {
		glassPill(e, k, sidebarItemH)
	} else if hovered {
		// TODO(mygo 1.0): .Background is a field of ui.Style now: put it in the element's Style where it is made, or give Style a function of the state
		e.Background(hoverFace(k))
	}
	// TODO(mygo 1.0): transitions are Style's Transition (a *ui.Transition), Enter and Exit in 1.0
	e.Transition(hoverFade)
	e.OnClick(func() {
		a.showSection(id)
	})
	e.Children(func() {
		// Bare Kubai two-tone icon driven by the row's hover state (DSK-014).
		duotone.Must(iconName).View(duotone.Options{
			Size:     20,
			Primary:  primary,
			Dark:     dark,
			Hovered:  hovered,
			Still:    true,
			NoMotion: prefs.NoIconMotion || prefs.Animation == "off",
		})
		// TODO(mygo 1.0): .TextColor(k.text) became a field of a ui.Style made once, as the view runs once: if it changes, give Style a function, .Style(func() ui.Style { return ui.Style{…} }), reading signals
		ui.Text(label).Style(ui.Style{FontSize: fontBody, FontWeight: 500, TextColor: k.text, MaxLines: 1})
	})
}

// serverState is the session server's state as the app knows it from its
// connection: its label and the color of its dot. It asks nothing.
func (a *App) serverState(k *colors) (label string, dot mygostyle.Color, up bool) {
	switch {
	case a.client == nil:
		return locales.RemoteUnreachable(), k.danger, false
	case clientClosed(a.client):
		return locales.RemoteStarting(), k.attention, false // connecting again
	case a.hello.PID == 0:
		return locales.RemoteStarting(), k.attention, false
	}
	return locales.HostsConnected(), k.busy, true
}

// clientClosed tells that the connection c has closed.
func clientClosed(c *rex.Client) bool {
	select {
	case <-c.Closed():
		return true
	default:
		return false
	}
}

// serverCard is the session server's card at the top of the sidebar: its
// state, and a click shows more of it.
func (a *App) serverCard(k *colors) {
	label, dot, _ := a.serverState(k)
	active := settingsUI.section == "server"
	// TODO(mygo 1.0): .Radius(k.radius(radiusXL)) became a field of a ui.Style made once, as the view runs once: if it changes, give Style a function, .Style(func() ui.Style { return ui.Style{…} }), reading signals
	// TODO(mygo 1.0): .Background(k.card) became a field of a ui.Style made once, as the view runs once: if it changes, give Style a function, .Style(func() ui.Style { return ui.Style{…} }), reading signals
	// TODO(mygo 1.0): .Border(k.cardBorder) became a field of a ui.Style made once, as the view runs once: if it changes, give Style a function, .Style(func() ui.Style { return ui.Style{…} }), reading signals
	// TODO(mygo 1.0): Selected is gone: .AccessSelected(v) tells assistive technology, and a Checked style (with .Checked(v)) shows it
	e := ui.Row().Key("server").Style(ui.Style{Gap: 10, Padding: mygostyle.Pad(8, 10), Radius: k.radius(radiusXL), Align: mygostyle.Center, NoShrink: true, Cursor: mygostyle.CursorPointer, Background: k.card, BorderWidth: 1, BorderColor: k.cardBorder}).Role(ui.RoleTab).Selected(active).Label(locales.SettingsServerCard() + ", " + label)

	// TODO(mygo 1.0): Hovered() is gone: style the hover with Style's Hover, or follow it with .OnHover(func(in bool) { … })
	if active || e.Hovered() {
		// TODO(mygo 1.0): .Background is a field of ui.Style now: put it in the element's Style where it is made, or give Style a function of the state
		e.Background(k.cardFocused)
	}
	if active {
		// TODO(mygo 1.0): .Border is a field of ui.Style now: put it in the element's Style where it is made, or give Style a function of the state
		e.Border(1, k.accent.Alpha(0.55))
	}
	// TODO(mygo 1.0): transitions are Style's Transition (a *ui.Transition), Enter and Exit in 1.0
	e.Transition(hoverFade)
	e.OnClick(func() {
		a.showSection("server")
	})
	e.Children(func() {
		ui.Image(appIcon()).Style(ui.Style{Width: 34, Height: 34, NoShrink: true})
		ui.Column().Style(ui.Style{Grow: 1, MinWidth: mygostyle.Px(0), Gap: 2}).Children(func() {
			// TODO(mygo 1.0): .TextColor(k.text) became a field of a ui.Style made once, as the view runs once: if it changes, give Style a function, .Style(func() ui.Style { return ui.Style{…} }), reading signals
			ui.Text(locales.SettingsServerCard()).Style(ui.Style{FontSize: fontBody, FontWeight: 600, TextColor: k.text, MaxLines: 1, Ellipsis: "…"})
			ui.Row().Style(ui.Style{Gap: 6, Align: mygostyle.Center}).Children(func() {
				// TODO(mygo 1.0): .Radius(k.capsule(7)) became a field of a ui.Style made once, as the view runs once: if it changes, give Style a function, .Style(func() ui.Style { return ui.Style{…} }), reading signals
				// TODO(mygo 1.0): .Background(dot) became a field of a ui.Style made once, as the view runs once: if it changes, give Style a function, .Style(func() ui.Style { return ui.Style{…} }), reading signals
				ui.Box().Style(ui.Style{Width: 7, Height: 7, Radius: k.capsule(7), Background: dot, NoShrink: true})
				// TODO(mygo 1.0): .TextColor(k.textFaint) became a field of a ui.Style made once, as the view runs once: if it changes, give Style a function, .Style(func() ui.Style { return ui.Style{…} }), reading signals
				ui.Text(label).Style(ui.Style{FontSize: fontFootnote, TextColor: k.textFaint, MaxLines: 1, Ellipsis: "…", MinWidth: mygostyle.Px(0)})
			})
		})
	})
}

// serverSettings is the server's page: the machine and the session
// server, as the host's panel tells them.
func (a *App) serverSettings(k *colors) {
	name, _, glyph := a.hostIdentity()
	label, dot, up := a.serverState(k)
	h := a.hello.Host
	sub := thisMachine()
	if up {
		sub = locales.HostConnected(sub)
	}
	a.serverGroup(k, name, glyph, sub, label, dot, h)
	// Where this machine's programs reach the server's API, then who may
	// connect to it from elsewhere.
	a.remoteSettings(k)
	a.localAPI(k)
}

// serverGroup is the server page's card: the machine and its state, and
// the server's and the machine's facts.
func (a *App) serverGroup(k *colors, name, glyph, sub, label string, dot mygostyle.Color, h rex.HostInfo) {
	settingsGroup(k, "", "", "", func() {
		groupRow(k, nil).Children(func() {
			ui.Row().Style(ui.Style{Gap: 12, Align: mygostyle.Center}).Children(func() {
				// TODO(mygo 1.0): .Radius(k.radius(radiusL)) became a field of a ui.Style made once, as the view runs once: if it changes, give Style a function, .Style(func() ui.Style { return ui.Style{…} }), reading signals
				// TODO(mygo 1.0): .Background(k.hover) became a field of a ui.Style made once, as the view runs once: if it changes, give Style a function, .Style(func() ui.Style { return ui.Style{…} }), reading signals
				ui.Box().Style(ui.Style{Width: 44, Height: 44, Radius: k.radius(radiusL), Background: k.hover, Align: mygostyle.Center, Justify: mygostyle.Center, NoShrink: true}).Children(func() {
					glyphIcon(glyph, 26, k.text)
				})
				ui.Column().Style(ui.Style{Grow: 1, MinWidth: mygostyle.Px(0), Gap: 2}).Children(func() {
					// TODO(mygo 1.0): .TextColor(k.text) became a field of a ui.Style made once, as the view runs once: if it changes, give Style a function, .Style(func() ui.Style { return ui.Style{…} }), reading signals
					ui.Text(name).Style(ui.Style{FontSize: fontTitle, FontWeight: 700, TextColor: k.text, MaxLines: 1, Ellipsis: "…"})
					// TODO(mygo 1.0): .TextColor(k.textFaint) became a field of a ui.Style made once, as the view runs once: if it changes, give Style a function, .Style(func() ui.Style { return ui.Style{…} }), reading signals
					ui.Text(sub).Style(ui.Style{FontSize: fontSubhead, TextColor: k.textFaint, MaxLines: 1, Ellipsis: "…"})
				})
				// TODO(mygo 1.0): .Radius(k.radius(radiusL)) became a field of a ui.Style made once, as the view runs once: if it changes, give Style a function, .Style(func() ui.Style { return ui.Style{…} }), reading signals
				// TODO(mygo 1.0): .Background(dot.Alpha(0.14)) became a field of a ui.Style made once, as the view runs once: if it changes, give Style a function, .Style(func() ui.Style { return ui.Style{…} }), reading signals
				ui.Row().Style(ui.Style{Gap: 6, Padding: mygostyle.Pad(4, 10), Radius: k.radius(radiusL), Align: mygostyle.Center, NoShrink: true, Background: dot.Alpha(0.14)}).Children(func() {
					// TODO(mygo 1.0): .Radius(k.capsule(7)) became a field of a ui.Style made once, as the view runs once: if it changes, give Style a function, .Style(func() ui.Style { return ui.Style{…} }), reading signals
					ui.Box().Style(ui.Style{Width: 7, Height: 7, Radius: k.capsule(7), Background: dot})
					// TODO(mygo 1.0): .TextColor(k.text) became a field of a ui.Style made once, as the view runs once: if it changes, give Style a function, .Style(func() ui.Style { return ui.Style{…} }), reading signals
					ui.Text(label).Style(ui.Style{FontSize: fontSubhead, FontWeight: 600, TextColor: k.text, MaxLines: 1})
				})
			})
		})
		row := func(label, value string) { factRow(k, label, value) }
		if a.hello.PID > 0 {
			row(locales.HostServer(), a.serverUp())
		}
		sessions, running := a.sessionCounts()
		row(locales.HostSessions(), locales.HostSessionCount(sessions, running))
		hostFacts(h, row)
	})
}

// factRow is a group's row of a fact: its label, and its value at the
// right; none when the value is "".
func factRow(k *colors, label, value string) {
	if value == "" {
		return
	}
	groupRow(k, label).Children(func() {
		ui.Row().Style(ui.Style{Gap: 16, Align: mygostyle.Center}).Children(func() {
			// TODO(mygo 1.0): .TextColor(k.text) became a field of a ui.Style made once, as the view runs once: if it changes, give Style a function, .Style(func() ui.Style { return ui.Style{…} }), reading signals
			ui.Text(label).Style(ui.Style{FontSize: fontBody, FontWeight: 500, TextColor: k.text, NoShrink: true})
			// TODO(mygo 1.0): .TextColor(k.textFaint) became a field of a ui.Style made once, as the view runs once: if it changes, give Style a function, .Style(func() ui.Style { return ui.Style{…} }), reading signals
			ui.Text(value).Style(ui.Style{FontSize: fontBody, TextColor: k.textFaint, Grow: 1, MinWidth: mygostyle.Px(0), TextAlign: mygostyle.End, MaxLines: 1, Ellipsis: "…"}).Selectable()
		})
	})
}

// groupRows counts the rows of the group being built: each after the
// first has a hairline above it.
var groupRows atomic.Int32

// settingsGroup is a group of rows on one card, with an optional label
// and note above it, and an optional footnote under it.
func settingsGroup(k *colors, label, note, foot string, body func()) {
	ui.Column().Style(ui.Style{Gap: 6}).Children(func() {
		// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		if label != "" || note != "" {
			ui.Column().Style(ui.Style{Gap: 2, Padding: mygostyle.Pad(0, 14)}).Children(func() {
				if label != "" {
					// TODO(mygo 1.0): .TextColor(k.text) became a field of a ui.Style made once, as the view runs once: if it changes, give Style a function, .Style(func() ui.Style { return ui.Style{…} }), reading signals
					ui.Text(label).Style(ui.Style{FontSize: fontSubhead, FontWeight: 600, TextColor: k.text})
				}
				if note != "" {
					rowHint(k, note)
				}
			})
		}
		saved := groupRows.Swap(0)
		defer groupRows.Store(saved)
		ui.Column().Style(ui.Style{Gap: 2}).Children(func() {
			// A group has the face of the main window's terminals.
			// TODO(mygo 1.0): .Radius(k.radius(radiusXL)) became a field of a ui.Style made once, as the view runs once: if it changes, give Style a function, .Style(func() ui.Style { return ui.Style{…} }), reading signals
			// TODO(mygo 1.0): .Border(k.cardBorder) became a field of a ui.Style made once, as the view runs once: if it changes, give Style a function, .Style(func() ui.Style { return ui.Style{…} }), reading signals
			group := raisedShadow(ui.Column().Style(ui.Style{Radius: k.radius(radiusXL), Overflow: mygostyle.Clip, BorderWidth: 1, BorderColor: k.cardBorder}), k)
			terminalFace(k, group)
			group.Children(body)
			// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
			if foot != "" {
				// TODO(mygo 1.0): .TextColor(k.textFaint) became a field of a ui.Style made once, as the view runs once: if it changes, give Style a function, .Style(func() ui.Style { return ui.Style{…} }), reading signals
				ui.Text(foot).Style(ui.Style{FontSize: fontFootnote, TextColor: k.textFaint, LineHeight: 1.4, MaxWidth: mygostyle.Px(settingsHintW), Padding: mygostyle.Pad(0, 14)})
			}
		})
	})
}

// groupRow is a row of a group, keyed by key unless nil: a hairline
// above it but the first, and its content laid out by the caller.
func groupRow(k *colors, key any) ui.Element {
	c := ui.Current()
	// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
	if groupRows.Add(1) > 1 {
		// TODO(mygo 1.0): .Background(k.tabSep) became a field of a ui.Style made once, as the view runs once: if it changes, give Style a function, .Style(func() ui.Style { return ui.Style{…} }), reading signals
		ui.Box().Style(ui.Style{Height: 0.5, Margin: mygostyle.Pad(0, 0, 0, 14), NoShrink: true, Background: k.tabSep})
	}
	if key != nil {
		// TODO(mygo 1.0): c.Key is gone: give an element its key with .Key(k), and keyed rows with ui.For
		c = c.Key(key)
	}
	return ui.Column().Style(ui.Style{MinHeight: 44, Padding: mygostyle.Pad(12, 14), Gap: 4, Justify: mygostyle.Center})
}

// rowHint is the hint under a row's first line, across the row; nothing
// when hint is "".
func rowHint(k *colors, hint string) {
	// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
	if hint != "" {
		// TODO(mygo 1.0): .TextColor(k.textFaint) became a field of a ui.Style made once, as the view runs once: if it changes, give Style a function, .Style(func() ui.Style { return ui.Style{…} }), reading signals
		ui.Text(hint).Style(ui.Style{FontSize: fontFootnote, TextColor: k.textFaint, LineHeight: 1.4, MaxWidth: mygostyle.Px(settingsHintW)})
	}
}

// rowLine is a row's first line: its title at the left and its controls
// at the right, centered on one line.
func rowLine(k *colors, label string, control func()) {
	ui.Row().Style(ui.Style{Gap: 16, Align: mygostyle.Center}).Children(func() {
		// TODO(mygo 1.0): .TextColor(k.text) became a field of a ui.Style made once, as the view runs once: if it changes, give Style a function, .Style(func() ui.Style { return ui.Style{…} }), reading signals
		ui.Text(label).Style(ui.Style{FontSize: fontBody, FontWeight: 500, TextColor: k.text, Grow: 1, MinWidth: mygostyle.Px(0)})
		// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		if control != nil {
			ui.Row().Style(ui.Style{Gap: 8, Align: mygostyle.Center, NoShrink: true}).Children(control)
		}
	})
}

// settingRow lays out a setting in its group: its label and control on
// one line, and its hint under them.
func settingRow(k *colors, label, hint string, control func()) {
	groupRow(k, nil).Children(func() {
		rowLine(k, label, control)
		rowHint(k, hint)
	})
}

// appearances are the values of the appearance control, in order.
var appearances = []string{"", "light", "dark"}

type segmentedOption struct {
	icon  string
	label string
}

// iconSegmented builds a segmented control whose segments pair an icon with
// a label, styled identically to ui.Segmented via the active theme's
// SegmentedStyle (including custom theme shaders).
func iconSegmented(k *colors, selected *int, label string, opts ...segmentedOption) ui.Element {
	c := ui.Current()
	t := c.Theme()
	parts := ui.SegmentedBase(selected)
	track := parts.Track.AlignItems(mygostyle.Stretch).Padding(2).Gap(2).Radius(t.Radius).Background(mygostyle.Palette.Surface).Border(k.borderW(), mygostyle.Palette.Border).Label(label)
	if t.Segmented != nil && t.Segmented.Track != nil {
		t.Segmented.Track(track)
	}
	segRadius := max(t.Radius-2, 0)
	var customFG mygostyle.Color
	if k.segmentedFace.A > 0 {
		flat := k.segmentedFace.Over(k.panel)
		customFG = faceLadder(k, flat, ladderOf(k, isDark(flat))).text
	}
	track.Children(func() {
		// TODO(mygo 1.0): this loop runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		for i, opt := range opts {
			chosen := i == *selected
			// TODO(mygo 1.0): .Segment() takes no index in 1.0: the first call makes segment 0, the next segment 1, so call it in their order (it was i)
			// TODO(mygo 1.0): .AlignItems is a field of ui.Style now: put it in the element's Style where it is made, or give Style a function of the state
			// TODO(mygo 1.0): .Radius is a field of ui.Style now: put it in the element's Style where it is made, or give Style a function of the state
			// TODO(mygo 1.0): .Gap is a field of ui.Style now: put it in the element's Style where it is made, or give Style a function of the state
			// TODO(mygo 1.0): .Padding is a field of ui.Style now: put it in the element's Style where it is made, or give Style a function of the state
			s := parts.Segment().Padding(4, 10).Gap(4).Radius(segRadius).AlignItems(mygostyle.Center).Label(opt.label)
			if chosen {
				s.Background(mygostyle.Palette.SurfacePressed)
				raisedShadow(s, k)
			} else if s.Hovered() {
				s.Background(mygostyle.Palette.SurfaceHover)
			}
			if t.Segmented != nil && t.Segmented.Segment != nil {
				t.Segmented.Segment(s, chosen)
			}
			fg := k.textMuted
			if customFG.A > 0 {
				fg = customFG
			} else if chosen {
				fg = k.text
			}
			s.Children(func() {
				glyphIconWith(opt.icon, 15, fg, true).Style(ui.Style{NoShrink: true})
				ui.Text(opt.label).Style(ui.Style{MaxLines: 1})
			})
		}
	})
	return track
}

func (a *App) appearanceSettings(k *colors) {
	settingsGroup(k, "", "", "", func() { a.appearanceWindow(k) })
	settingsGroup(k, locales.SettingsToolbar(), "", "", func() { a.appearanceToolbar(k) })
	settingsGroup(k, "", "", "", func() { a.appearanceText(k) })
	settingsGroup(k, "", "", "", func() { a.appearanceGlass(k) })
	settingsGroup(k, locales.SettingsExperimental(), "", "", func() {
		on := prefs.Canvas
		settingRow(k, locales.SettingsCanvas(), locales.SettingsCanvasHint(), func() {
			// TODO(mygo 1.0): ui.Switch takes a signal in 1.0, not a pointer: keep on in a *ui.Signal and pass it
			// TODO(mygo 1.0): ui.Switch takes a label in 1.0, as Checkbox does: ui.Switch(on, "Label")
			// TODO(mygo 1.0): Changed() is gone: the widget writes its signal; follow it with ui.Effect, ui.Watch or a binding
			// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
			if ui.Switch(&on).Label(locales.SettingsCanvas()).Changed() {
				a.setCanvas(on)
			}
		})
	})
}

// appearanceWindow is the Appearance page's first group: the window and the
// animations.
func (a *App) appearanceWindow(k *colors) {
	i := max(slices.Index(appearances, prefs.Appearance), 0)
	settingRow(k, locales.SettingsWindow(), locales.SettingsWindowHint(), func() {
		// TODO(mygo 1.0): ui.Segmented takes a signal in 1.0, not a pointer: keep i in a *ui.Signal and pass it
		// TODO(mygo 1.0): Changed() is gone: the widget writes its signal; follow it with ui.Effect, ui.Watch or a binding
		// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		if ui.Segmented(&i, locales.AppearanceSystem(), locales.AppearanceLight(), locales.AppearanceDark()).Label(locales.MenuAppearance()).Changed() {
			a.setAppearance(appearances[i])
		}
	})
	anim := max(slices.Index(animations, prefs.Animation), 0)
	settingRow(k, locales.SettingsAnimation(), locales.SettingsAnimationHint(), func() {
		// TODO(mygo 1.0): ui.Segmented takes a signal in 1.0, not a pointer: keep anim in a *ui.Signal and pass it
		// TODO(mygo 1.0): Changed() is gone: the widget writes its signal; follow it with ui.Effect, ui.Watch or a binding
		// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		if ui.Segmented(&anim, locales.AnimationSnappy(), locales.AnimationNatural(), locales.AnimationOff()).Label(locales.SettingsAnimation()).Changed() {
			a.setWindowPref(func(s *settings) { s.Animation = animations[anim] })
		}
	})
	iconMotion := !prefs.NoIconMotion
	settingRow(k, locales.SettingsIconMotion(), locales.SettingsIconMotionHint(), func() {
		// TODO(mygo 1.0): ui.Switch takes a signal in 1.0, not a pointer: keep iconMotion in a *ui.Signal and pass it
		// TODO(mygo 1.0): ui.Switch takes a label in 1.0, as Checkbox does: ui.Switch(on, "Label")
		// TODO(mygo 1.0): Changed() is gone: the widget writes its signal; follow it with ui.Effect, ui.Watch or a binding
		// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		if ui.Switch(&iconMotion).Label(locales.SettingsIconMotion()).Changed() {
			a.setWindowPref(func(s *settings) { s.NoIconMotion = !iconMotion })
		}
	})
}

// appearanceToolbar is the Appearance page's Toolbar group: where the
// toolbar sits and whether panes show their headers.
func (a *App) appearanceToolbar(k *colors) {
	place := max(slices.Index(placements, tabPlacement()), 0)
	settingRow(k, locales.SettingsTabPlacement(), locales.SettingsTabPlacementHint(), func() {
		// TODO(mygo 1.0): Changed() is gone: the widget writes its signal; follow it with ui.Effect, ui.Watch or a binding
		if iconSegmented(k, &place, locales.SettingsTabPlacement(),
			segmentedOption{"panel-top", locales.SettingsPlacementAbove()},
			segmentedOption{"panel-left", locales.SettingsPlacementLeft()},
			segmentedOption{"panel-right", locales.SettingsPlacementRight()},
			segmentedOption{"panel-bottom", locales.SettingsPlacementBelow()},
		).Changed() {
			a.setWindowPref(func(s *settings) { setTabPlacement(s, placements[place]) })
		}
	})
	headers := !prefs.HidePaneHeaders
	settingRow(k, locales.SettingsPaneHeaders(), locales.SettingsPaneHeadersHint(), func() {
		// TODO(mygo 1.0): ui.Switch takes a signal in 1.0, not a pointer: keep headers in a *ui.Signal and pass it
		// TODO(mygo 1.0): ui.Switch takes a label in 1.0, as Checkbox does: ui.Switch(on, "Label")
		// TODO(mygo 1.0): Changed() is gone: the widget writes its signal; follow it with ui.Effect, ui.Watch or a binding
		// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		if ui.Switch(&headers).Label(locales.SettingsPaneHeaders()).Changed() {
			a.setWindowPref(func(s *settings) { s.HidePaneHeaders = !headers })
		}
	})
}

// appearanceText is the Appearance page's group of the text: its size and
// the language.
func (a *App) appearanceText(k *colors) {
	size := float64(termFont.Size)
	hint := locales.SettingsTextSizeHint(float64(ghosttyRaw.fontSize(0)), float64(defaultFontSize))
	settingRow(k, locales.SettingsTextSize(), hint, func() {
		// TODO(mygo 1.0): .TextColor(k.textMuted) became a field of a ui.Style made once, as the view runs once: if it changes, give Style a function, .Style(func() ui.Style { return ui.Style{…} }), reading signals
		ui.Text(locales.SettingsTextSizeValue(size)).Style(ui.Style{FontSize: fontBody, TextColor: k.textMuted})
		// TODO(mygo 1.0): ui.Stepper takes a signal in 1.0, not a pointer: keep size in a *ui.Signal and pass it
		// TODO(mygo 1.0): Changed() is gone: the widget writes its signal; follow it with ui.Effect, ui.Watch or a binding
		// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		if ui.Stepper(&size, 8, 32, 1).Label(locales.SettingsTextSize()).Changed() {
			a.setFontSize(float32(size))
		}
		ui.Button(locales.SettingsReset()).Disabled(prefs.FontSize == 0).OnClick(func() {
			a.setFontSize(0)
		})
	})
	if settingsUI.langTags == nil {
		settingsUI.langTags = append([]string{""}, mygo.App.Languages()...)
		settingsUI.langNames = []string{""}
		for _, tag := range settingsUI.langTags[1:] {
			settingsUI.langNames = append(settingsUI.langNames, i18n.Autonym(tag))
		}
	}
	tags, names := settingsUI.langTags, settingsUI.langNames
	names[0] = locales.SettingsLanguageSystem()
	lang := names[max(slices.Index(tags, prefs.Language), 0)]
	settingRow(k, locales.SettingsLanguage(), locales.SettingsLanguageHint(), func() {
		// TODO(mygo 1.0): ui.Select takes a signal in 1.0, not a pointer: keep lang in a *ui.Signal and pass it
		// TODO(mygo 1.0): Changed() is gone: the widget writes its signal; follow it with ui.Effect, ui.Watch or a binding
		// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		if ui.Select(&lang, names).Label(locales.SettingsLanguage()).Style(ui.Style{Width: 160}).Changed() {
			a.setLanguage(tags[slices.Index(names, lang)])
		}
	})
}

// appearanceGlass is the Appearance page's group of the glass, the
// terminals' opacity over it and the Dock badge.
func (a *App) appearanceGlass(k *colors) {
	glassy := glassOn()
	// While the theme's glass key decides, the switch shows its value and
	// takes no change (docs/DSK-012-theme-shaders.md, Glass).
	hint, byTheme := locales.SettingsGlassHint(), themeGlass() != nil
	if byTheme {
		hint = locales.SettingsGlassByTheme(palettes.Load().name)
	}
	settingRow(k, locales.SettingsGlass(), hint, func() {
		// TODO(mygo 1.0): ui.Switch takes a signal in 1.0, not a pointer: keep glassy in a *ui.Signal and pass it
		// TODO(mygo 1.0): ui.Switch takes a label in 1.0, as Checkbox does: ui.Switch(on, "Label")
		// TODO(mygo 1.0): Changed() is gone: the widget writes its signal; follow it with ui.Effect, ui.Watch or a binding
		// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		if ui.Switch(&glassy).Label(locales.SettingsGlass()).Disabled(byTheme).Changed() && !byTheme {
			a.setGlass(glassy)
		}
	})
	opacity := float64(termOpacity())
	settingRow(k, locales.SettingsTermOpacity(), locales.SettingsTermOpacityHint(), func() {
		// TODO(mygo 1.0): .TextColor(k.textMuted) became a field of a ui.Style made once, as the view runs once: if it changes, give Style a function, .Style(func() ui.Style { return ui.Style{…} }), reading signals
		ui.Text(locales.SettingsTermOpacityValue(opacity)).Style(ui.Style{FontSize: fontBody, TextColor: k.textMuted})
		// TODO(mygo 1.0): ui.StepSlider takes a signal in 1.0, not a pointer: keep opacity in a *ui.Signal and pass it
		// TODO(mygo 1.0): Changed() is gone: the widget writes its signal; follow it with ui.Effect, ui.Watch or a binding
		// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		if ui.StepSlider(&opacity, minTermOpacity, maxTermOpacity, 0.1).Label(locales.SettingsTermOpacity()).Style(ui.Style{Width: 160}).Disabled(!glassy).Changed() {
			a.setWindowPref(func(s *settings) { s.TermOpacity = float32(opacity) })
		}
	})
	badge := !prefs.HideDockBadge
	// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
	if badgeSupported {
		settingRow(k, locales.SettingsDockBadge(), locales.SettingsDockBadgeHint(), func() {
			// TODO(mygo 1.0): ui.Switch takes a signal in 1.0, not a pointer: keep badge in a *ui.Signal and pass it
			// TODO(mygo 1.0): ui.Switch takes a label in 1.0, as Checkbox does: ui.Switch(on, "Label")
			// TODO(mygo 1.0): Changed() is gone: the widget writes its signal; follow it with ui.Effect, ui.Watch or a binding
			if ui.Switch(&badge).Label(locales.SettingsDockBadge()).Changed() {
				a.setWindowPref(func(s *settings) { s.HideDockBadge = !badge })
			}
		})
	}
	a.notificationsOff(k)
}

// notificationShown takes what came of showing a notification, off the
// main thread: main has the store record it (store.notified).
var notificationShown = func(error) {}

// notified records what came of showing a notification: macOS refused it,
// as the user turned GoRex's notifications off, or showed it, which
// clears the refusal. Settings says so (notificationsOff). Call it on the
// main thread.
func (st *store) notified(err error) {
	switch {
	case errors.Is(err, mygo.ErrNotificationsDenied):
		st.notifyOff = true
	case err == nil:
		st.notifyOff = false
	default:
		return
	}
	st.redraw()
}

// notificationSettingsURL opens the Notifications page of macOS's System
// Settings.
const notificationSettingsURL = "x-apple.systempreferences:com.apple.Notifications-Settings.extension"

// notificationsOff is the row that says macOS refuses GoRex's
// notifications, with a button to the system's setting; nothing while it
// does not. Only macOS refuses them (mygo.ErrNotificationsDenied).
func (a *App) notificationsOff(k *colors) {
	c := ui.Current()
	if a.st == nil || !a.st.notifyOff {
		return
	}
	settingRow(k, locales.SettingsNotificationsOff(), locales.SettingsNotificationsOffHint(), func() {
		ui.Button(locales.SettingsNotificationsOpen()).OnClick(func() {
			c.OpenURL(notificationSettingsURL)
		})
	})
}

// jsonEditorState is the settings.json page's editor (settingsUI.json):
// its state, the buffer version it last saved or loaded, and the marks
// the bar shows.
type jsonEditorState struct {
	st       *editor.State
	saved    uint64    // the buffer's version at its last load or save
	conflict bool      // the file changed on disk while the buffer is dirty
	invalid  bool      // the last Save did not decode
	savedAt  time.Time // of the last save, for the brief "Saved"
}

// settingsFileText is the text of settings.json, "" when it cannot be read.
func settingsFileText() string {
	b, _ := os.ReadFile(settingsPath())
	return string(b)
}

// settingsFileStale marks a write of settings.json the watcher skipped —
// the app's own saves — for the settings.json page to resync on its next
// draw, on the main thread.
var settingsFileStale atomic.Bool

// jsonEditor is the settings.json page's editor state, made on its first
// draw: the file's text, JSON colors, and its saved version.
func jsonEditor() *jsonEditorState {
	if settingsUI.json == nil {
		st := &editor.State{
			Buffer: editor.NewBuffer(settingsFileText()),
			Label:  locales.SettingsJSON(),
		}
		st.Buffer.SetLanguage(editor.LanguageFor("settings.json"))
		settingsUI.json = &jsonEditorState{st: st, saved: st.Buffer.Version()}
	}
	return settingsUI.json
}

// syncSettingsJSONEditor refreshes the settings.json page's buffer with
// the file, as an apply may have changed it: a clean buffer takes the
// file's new text, a dirty one keeps its text and marks the conflict. It
// runs on the main thread, as the state it reads is.
func syncSettingsJSONEditor() {
	settingsFileStale.Store(false)
	j := settingsUI.json
	if j == nil || j.st == nil {
		return
	}
	text := settingsFileText()
	buf := j.st.Buffer
	if buf.String() == text {
		// Same bytes already: a Set would only bump the version and look
		// dirty.
		j.saved, j.conflict = buf.Version(), false
		return
	}
	if buf.Version() != j.saved {
		j.conflict = true
		return
	}
	buf.Set(text)
	j.saved, j.conflict = buf.Version(), false
}

// saveSettingsJSON writes the editor's text as settings.json: a text that
// decodes writes the file and applies it, as an outside edit does; one
// that does not writes nothing and marks the bar
// (docs/DSK-011-live-settings.md).
func (a *App) saveSettingsJSON() {
	j := settingsUI.json
	if j == nil || j.st == nil {
		return
	}
	text := j.st.Buffer.String()
	next, ok := decodeSettings([]byte(text))
	if !ok {
		j.invalid = true
		return
	}
	j.invalid = false
	// Recorded before the write, so the watcher's event of it is skipped,
	// as a write of saveSettings is.
	recordSettingsWritten([]byte(text))
	if err := atomicfile.Write(settingsPath(), []byte(text), 0o600); err != nil {
		log.Printf("gorex settings: %v", err)
		return
	}
	if a.st != nil {
		a.st.applySettingsFile(next)
	}
	j.saved, j.conflict, j.savedAt = j.st.Buffer.Version(), false, time.Now()
}

// revertSettingsJSON reads the file into the editor's buffer and clears
// its dirty and conflict marks.
func (a *App) revertSettingsJSON() {
	j := settingsUI.json
	if j == nil || j.st == nil {
		return
	}
	j.st.Buffer.Set(settingsFileText())
	j.saved, j.conflict, j.invalid, j.savedAt = j.st.Buffer.Version(), false, false, time.Time{}
}

// jsonSettings is the settings.json page: a bar over a code editor of the
// file, which fills the page's room where the other pages' scroll column
// is (docs/DSK-011-live-settings.md).
func (a *App) jsonSettings(k *colors) {
	j := jsonEditor()
	// A save of the app's own skipped the watcher: resync the buffer.
	if settingsFileStale.Swap(false) {
		syncSettingsJSONEditor()
	}
	ui.Column().Style(ui.Style{Grow: 1, MinHeight: mygostyle.Px(0)}).Children(func() {
		ui.Row().Style(ui.Style{NoShrink: true, Padding: mygostyle.Pad(10, settingsPad), Gap: 10, Align: mygostyle.Center}).Children(func() {
			// TODO(mygo 1.0): .TextColor(k.textFaint) became a field of a ui.Style made once, as the view runs once: if it changes, give Style a function, .Style(func() ui.Style { return ui.Style{…} }), reading signals
			ui.Text(locales.SettingsJSONHint()).Style(ui.Style{FontSize: fontFootnote, TextColor: k.textFaint, Grow: 1, MinWidth: mygostyle.Px(0), MaxLines: 1})
			status, statusColor := "", k.textFaint
			switch {
			case j.conflict:
				status, statusColor = locales.SettingsJSONChanged(), k.attention
			case j.invalid:
				status, statusColor = locales.SettingsJSONInvalid(), k.danger
			case j.st.Buffer.Version() != j.saved:
				status = locales.SettingsJSONUnsaved()
			case !j.savedAt.IsZero() && time.Since(j.savedAt) < 2*time.Second:
				status = locales.SettingsJSONSaved()
			}
			// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
			if status != "" {
				// TODO(mygo 1.0): .TextColor(statusColor) became a field of a ui.Style made once, as the view runs once: if it changes, give Style a function, .Style(func() ui.Style { return ui.Style{…} }), reading signals
				ui.Text(status).Style(ui.Style{FontSize: fontSubhead, TextColor: statusColor, NoShrink: true, MaxLines: 1})
			}
			ui.Button(locales.SettingsJSONRevert()).OnClick(func() {
				a.revertSettingsJSON()
			})
			ui.Button(locales.SettingsJSONSave()).OnClick(func() {
				a.saveSettingsJSON()
			})
		})
		// TODO(mygo 1.0): .Background(k.tabSep) became a field of a ui.Style made once, as the view runs once: if it changes, give Style a function, .Style(func() ui.Style { return ui.Style{…} }), reading signals
		ui.Box().Style(ui.Style{Height: 0.5, NoShrink: true, Background: k.tabSep})
		editor.View(j.st).Grow(1).MinHeight(0).Fill()
	})
}

func (a *App) terminalSettings(k *colors) {
	family := prefs.TermFont
	if settingsUI.fontOptions == nil {
		settingsUI.fontOptions = append([]string{""}, settingsUI.fonts...)
	}
	// The first option sets nothing: it is told by its place, not its label.
	fonts := settingsUI.fontOptions
	fonts[0] = locales.SettingsFollowGhostty()
	if family == "" {
		family = fonts[0]
	} else if !slices.Contains(fonts, family) {
		fonts = append(slices.Clone(fonts), family)
	}
	settingsGroup(k, "", "", "", func() {
		settingRow(k, locales.SettingsFont(), locales.SettingsFontHint(), func() {
			// TODO(mygo 1.0): ui.Select takes a signal in 1.0, not a pointer: keep family in a *ui.Signal and pass it
			// TODO(mygo 1.0): Changed() is gone: the widget writes its signal; follow it with ui.Effect, ui.Watch or a binding
			// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
			if ui.Select(&family, fonts).Label(locales.SettingsFont()).Style(ui.Style{Width: 220}).Changed() {
				a.setPref(func(s *settings) {
					s.TermFont = family
					if slices.Index(fonts, family) == 0 {
						s.TermFont = ""
					}
				})
			}
		})
		groupRow(k, nil).Children(func() { a.fontPreview(k) })
	})
	settingsGroup(k, "", "", "", func() { a.cursorSettings(k) })
	settingsGroup(k, "", "", "", func() { a.contrastSettings(k) })
}

// cursorSettings is the Terminal page's group of the cursor and the
// selection.
func (a *App) cursorSettings(k *colors) {
	style := int(ghostty.Cursor)
	settingRow(k, locales.SettingsCursorStyle(), "", func() {
		// TODO(mygo 1.0): ui.Segmented takes a signal in 1.0, not a pointer: keep style in a *ui.Signal and pass it
		// TODO(mygo 1.0): Changed() is gone: the widget writes its signal; follow it with ui.Effect, ui.Watch or a binding
		// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		if ui.Segmented(&style, locales.SettingsCursorBlock(), locales.SettingsCursorBar(), locales.SettingsCursorUnderline()).Label(locales.SettingsCursorStyle()).Changed() {
			a.setCursor(func(s *settings) { s.TermCursor = cursorNames[style] })
		}
	})
	blink := !ghostty.NoBlink
	settingRow(k, locales.SettingsCursorBlink(), "", func() {
		// TODO(mygo 1.0): ui.Switch takes a signal in 1.0, not a pointer: keep blink in a *ui.Signal and pass it
		// TODO(mygo 1.0): ui.Switch takes a label in 1.0, as Checkbox does: ui.Switch(on, "Label")
		// TODO(mygo 1.0): Changed() is gone: the widget writes its signal; follow it with ui.Effect, ui.Watch or a binding
		// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		if ui.Switch(&blink).Label(locales.SettingsCursorBlink()).Changed() {
			a.setCursor(func(s *settings) { s.TermCursorBlink = &blink })
		}
	})
	copyOn := ghostty.CopyOnSelect == terminal.CopyOnSelectClipboard
	settingRow(k, locales.SettingsCopyOnSelect(), locales.SettingsCopyOnSelectHint(), func() {
		// TODO(mygo 1.0): ui.Switch takes a signal in 1.0, not a pointer: keep copyOn in a *ui.Signal and pass it
		// TODO(mygo 1.0): ui.Switch takes a label in 1.0, as Checkbox does: ui.Switch(on, "Label")
		// TODO(mygo 1.0): Changed() is gone: the widget writes its signal; follow it with ui.Effect, ui.Watch or a binding
		// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		if ui.Switch(&copyOn).Label(locales.SettingsCopyOnSelect()).Changed() {
			a.setPref(func(s *settings) { s.TermCopyOnSelect = &copyOn })
		}
	})
}

// contrastChoices are the minimum contrast picker's values: 0 follows
// Ghostty, 1 turns the correction off.
var contrastChoices = []float32{0, 1, 2, 3, 4.5, 7}

// contrastName names a minimum contrast in the picker.
func contrastName(v float32) string {
	switch v {
	case 1:
		return locales.SettingsContrastOff()
	case 4.5:
		return "4.5 (WCAG AA)"
	case 7:
		return "7 (WCAG AAA)"
	}
	return strconv.FormatFloat(float64(v), 'f', -1, 32)
}

// contrastSettings is the Terminal page's group of the minimum contrast:
// Ghostty's (else GoRex's default), off, or a ratio. A ratio of
// settings.json that the picker lacks is added to it, as a font is.
func (a *App) contrastSettings(k *colors) {
	follow := ghosttyRaw.withPrefs(settings{}).MinimumContrast
	values := contrastChoices
	if !slices.Contains(values, prefs.TermMinContrast) {
		values = append(slices.Clone(values), prefs.TermMinContrast)
	}
	names := make([]string, len(values))
	for i, v := range values {
		names[i] = contrastName(v)
	}
	plain := locales.SettingsContrastOff()
	if follow != 1 {
		plain = strconv.FormatFloat(float64(follow), 'f', -1, 32)
	}
	names[0] = locales.SettingsFollowGhosttyValue(plain)
	name := names[slices.Index(values, prefs.TermMinContrast)]
	settingRow(k, locales.SettingsMinContrast(), locales.SettingsMinContrastHint(), func() {
		// TODO(mygo 1.0): ui.Select takes a signal in 1.0, not a pointer: keep name in a *ui.Signal and pass it
		// TODO(mygo 1.0): Changed() is gone: the widget writes its signal; follow it with ui.Effect, ui.Watch or a binding
		// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		if ui.Select(&name, names).Label(locales.SettingsMinContrast()).Style(ui.Style{Width: 220}).Changed() {
			v := values[slices.Index(names, name)]
			a.setPref(func(s *settings) { s.TermMinContrast = v })
		}
	})
}

// cursorNames are the cursor styles' names, in the order of terminal's.
var cursorNames = []string{"block", "bar", "underline"}

// fontPreview shows text in the terminal's font, on the theme's colors.
func (a *App) fontPreview(k *colors) {
	c := ui.Current()
	th := termLight
	if c.Theme().Dark {
		th = termDark
	}
	family := "JetBrains Mono"
	if len(ghostty.Families) > 0 {
		family = ghostty.Families[0]
	}
	// TODO(mygo 1.0): .Radius(k.radius(radiusM)) became a field of a ui.Style made once, as the view runs once: if it changes, give Style a function, .Style(func() ui.Style { return ui.Style{…} }), reading signals
	// TODO(mygo 1.0): .Background(th.Background) became a field of a ui.Style made once, as the view runs once: if it changes, give Style a function, .Style(func() ui.Style { return ui.Style{…} }), reading signals
	// TODO(mygo 1.0): .Border(k.cardBorder) became a field of a ui.Style made once, as the view runs once: if it changes, give Style a function, .Style(func() ui.Style { return ui.Style{…} }), reading signals
	ui.Column().Style(ui.Style{Padding: mygostyle.Pad(12, 14), Radius: k.radius(radiusM), Gap: 2, Background: th.Background, BorderWidth: 1, BorderColor: k.cardBorder}).Children(func() {
		// TODO(mygo 1.0): this loop runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		for _, line := range []string{"The quick brown fox jumps over the lazy dog", "0123456789 {}[]() => != <= ~/gorex $"} {
			// TODO(mygo 1.0): .TextColor(th.Foreground) became a field of a ui.Style made once, as the view runs once: if it changes, give Style a function, .Style(func() ui.Style { return ui.Style{…} }), reading signals
			ui.Text(line).Style(ui.Style{Font: family, FontSize: termFont.Size, TextColor: th.Foreground})
		}
	})
}

// themeNames are the names that hold the query, in order.
func themeNames(all []string, query string) []string {
	q := strings.ToLower(strings.TrimSpace(query))
	var out []string
	for _, n := range all {
		if q == "" || strings.Contains(strings.ToLower(n), q) {
			out = append(out, n)
		}
	}
	return out
}

// maxThemes is how many themes the picker lists at once.
const maxThemes = 60

// themeColumns is how many themes a row of the picker shows.
const themeColumns = 3

func (a *App) themeSettings(k *colors) {
	_, in := searchField(k, &settingsUI.themeQuery, fieldRegular, nil)
	in.Placeholder(locales.SettingsSearchThemes()).Label(locales.SettingsSearchThemes())
	// pick is a theme's card: a swatch of its colors, its name, and the
	// ring of the chosen one.
	pick := func(id, name, sub string, th *terminal.Theme, chosen bool, set string) {
		// TODO(mygo 1.0): .Radius(k.radius(radiusXL)) became a field of a ui.Style made once, as the view runs once: if it changes, give Style a function, .Style(func() ui.Style { return ui.Style{…} }), reading signals
		// TODO(mygo 1.0): .Background(k.card) became a field of a ui.Style made once, as the view runs once: if it changes, give Style a function, .Style(func() ui.Style { return ui.Style{…} }), reading signals
		// TODO(mygo 1.0): Selected is gone: .AccessSelected(v) tells assistive technology, and a Checked style (with .Checked(v)) shows it
		// TODO(mygo 1.0): Basis is gone: set Width (in a row) or Height (in a column), with Grow
		card := ui.Column().Key(id).Style(ui.Style{Grow: 1, MinWidth: mygostyle.Px(0), Gap: 6, Padding: mygostyle.Pad(6, 6, 8, 6), Radius: k.radius(radiusXL), Cursor: mygostyle.CursorPointer, Background: k.card, BorderWidth: 2, BorderColor: mygostyle.Transparent}).Basis(0).
			Role(ui.RoleButton).Selected(chosen).Label(name)

		// TODO(mygo 1.0): Hovered() is gone: style the hover with Style's Hover, or follow it with .OnHover(func(in bool) { … })
		if chosen {
			// TODO(mygo 1.0): .Border is a field of ui.Style now: put it in the element's Style where it is made, or give Style a function of the state
			card.Border(2, k.accent)
		} else if card.Hovered() {
			// TODO(mygo 1.0): .Background is a field of ui.Style now: put it in the element's Style where it is made, or give Style a function of the state
			card.Background(k.cardFocused)
		}
		card.OnClick(func() {
			a.setPref(func(s *settings) { s.TermTheme = set })
		})
		card.Children(func() {
			// TODO(mygo 1.0): .Radius(concentric(k.radius(radiusXL), 2+6)) became a field of a ui.Style made once, as the view runs once: if it changes, give Style a function, .Style(func() ui.Style { return ui.Style{…} }), reading signals
			// TODO(mygo 1.0): .Background(th.Background) became a field of a ui.Style made once, as the view runs once: if it changes, give Style a function, .Style(func() ui.Style { return ui.Style{…} }), reading signals
			// TODO(mygo 1.0): .Border(k.cardBorder) became a field of a ui.Style made once, as the view runs once: if it changes, give Style a function, .Style(func() ui.Style { return ui.Style{…} }), reading signals
			ui.Column().Style(ui.Style{Height: 76, Padding: mygostyle.Pad(10, 12), Gap: 8, Radius: concentric(k.radius(radiusXL), 2+6), Background: th.Background, BorderWidth: 1, BorderColor: k.cardBorder}).Children(func() {
				ui.Row().Style(ui.Style{Align: mygostyle.Center}).Children(func() {
					// TODO(mygo 1.0): .TextColor(th.Foreground) became a field of a ui.Style made once, as the view runs once: if it changes, give Style a function, .Style(func() ui.Style { return ui.Style{…} }), reading signals
					ui.Text("Aa").Style(ui.Style{Font: monoFamily(), FontSize: fontTitle, FontWeight: 700, TextColor: th.Foreground, Grow: 1})
					if chosen {
						glyphIcon("check", 15, k.accent)
					}
				})
				ui.Row().Style(ui.Style{Gap: 6}).Children(func() {
					for _, i := range []int{1, 2, 4, 5} {
						// TODO(mygo 1.0): .Radius(k.capsule(12)) became a field of a ui.Style made once, as the view runs once: if it changes, give Style a function, .Style(func() ui.Style { return ui.Style{…} }), reading signals
						// TODO(mygo 1.0): .Background(th.Palette[i]) became a field of a ui.Style made once, as the view runs once: if it changes, give Style a function, .Style(func() ui.Style { return ui.Style{…} }), reading signals
						ui.Box().Style(ui.Style{Width: 12, Height: 12, Radius: k.capsule(12), Background: th.Palette[i]})
					}
				})
			})
			ui.Column().Style(ui.Style{Padding: mygostyle.Pad(0, 4), Gap: 2}).Children(func() {
				// TODO(mygo 1.0): .TextColor(k.text) became a field of a ui.Style made once, as the view runs once: if it changes, give Style a function, .Style(func() ui.Style { return ui.Style{…} }), reading signals
				ui.Text(name).Style(ui.Style{FontSize: fontCallout, FontWeight: 600, TextColor: k.text, MaxLines: 1, Ellipsis: "…"})
				if sub != "" {
					// TODO(mygo 1.0): .TextColor(k.textFaint) became a field of a ui.Style made once, as the view runs once: if it changes, give Style a function, .Style(func() ui.Style { return ui.Style{…} }), reading signals
					ui.Text(sub).Style(ui.Style{FontSize: fontCaption, TextColor: k.textFaint, MaxLines: 1, Ellipsis: "…"})
				}
			})
		})
	}
	themeOf := func(name string) *terminal.Theme {
		th, ok := settingsUI.themes[name]
		if !ok {
			th, _ = terminal.GhosttyTheme(name)
			settingsUI.themes[name] = th
		}
		if th == nil {
			return termLight
		}
		return th
	}
	sub := locales.SettingsGorexColors()
	if ghosttyRaw.Theme != "" {
		sub = ghosttyRaw.Theme
	}
	if themeTerm != [2]string{} {
		sub = strings.Join(slices.DeleteFunc(slices.Clone(themeTerm[:]), func(s string) bool { return s == "" }), " · ")
	}
	names := themeNames(terminal.GhosttyThemes(), settingsUI.themeQuery)
	if len(names) == 0 && settingsUI.themeQuery != "" {
		emptyMenu(k, "themes-empty", locales.SettingsThemeNoMatch(settingsUI.themeQuery))
	}
	shown := append([]string{""}, names[:min(len(names), maxThemes)]...)
	ui.Column().Style(ui.Style{Gap: 10}).Children(func() {
		// TODO(mygo 1.0): this loop runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		for row := 0; row < len(shown); row += themeColumns {
			ui.Row().Key(row).Style(ui.Style{Gap: 10, Align: mygostyle.Stretch}).Children(func() {
				for i := row; i < row+themeColumns; i++ {
					switch {
					case i >= len(shown):
						ui.Box().Style(ui.Style{Grow: 1, MinWidth: mygostyle.Px(0)}).Basis(0) // the row's empty places
					case i == 0:
						pick("follow", locales.SettingsFollowGhostty(), sub, termLight, prefs.TermTheme == "", "")
					default:
						n := shown[i]
						pick(n, n, "", themeOf(n), prefs.TermTheme == n, n)
					}
				}
			})
		}
	})
	// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
	if len(names) > maxThemes {
		// TODO(mygo 1.0): .TextColor(k.textFaint) became a field of a ui.Style made once, as the view runs once: if it changes, give Style a function, .Style(func() ui.Style { return ui.Style{…} }), reading signals
		ui.Text(locales.SettingsMoreThemes(len(names) - maxThemes)).Style(ui.Style{FontSize: fontFootnote, TextColor: k.textFaint, Padding: mygostyle.Pad(0, 14)})
	}
}

// shortcutRow is a shortcut of GoRex's, for the keyboard section.
type shortcutRow struct {
	Title, Keys string
	Command     *command
	Overridden  bool
}

// shortcutGroup is a named section of keyboard shortcuts, rendered as one card.
type shortcutGroup struct {
	Title string
	Rows  []shortcutRow
}

// shortcutCategory classifies a command ID into its keyboard settings section.
func shortcutCategory(id string) string {
	switch {
	case strings.HasPrefix(id, "tab."):
		return "tabs"
	case strings.HasPrefix(id, "pane."), strings.HasPrefix(id, "float."):
		return "panes"
	case strings.HasPrefix(id, "project."), strings.HasPrefix(id, "session."):
		return "projects"
	case strings.HasPrefix(id, "find."), strings.HasPrefix(id, "screen."),
		strings.HasPrefix(id, "font."), strings.HasPrefix(id, "sidebar."):
		return "terminal"
	case strings.HasPrefix(id, "window."):
		return "window"
	default:
		return "app"
	}
}

// shortcutGroups returns GoRex's shortcuts grouped by category, with any user
// overrides formatted for display and the built-in tab/project range rows.
func shortcutGroups() []shortcutGroup {
	overrides := map[string]string{}
	if b, err := loadShortcuts(); err == nil {
		for _, o := range b {
			overrides[o.Action] = o.Key
		}
	}
	buckets := map[string][]shortcutRow{}
	for _, cmd := range commands {
		if cmd.Keys == "" {
			continue
		}
		keys, over := cmd.Keys, false
		if raw, ok := overrides[cmd.ID]; ok {
			keys, over = formatShortcutKeys(raw), true
		}
		cat := shortcutCategory(cmd.ID)
		buckets[cat] = append(buckets[cat], shortcutRow{cmd.Title(), keys, cmd, over})
	}
	first, last, cycle := showTabKey(1).String(), showTabKey(9).String(), "Ctrl+Tab, Ctrl+Shift+Tab"
	if runtime.GOOS == "darwin" {
		first, last, cycle = "⌘1", "⌘9", "⌃Tab, ⇧⌃Tab"
	}
	buckets["tabs"] = append(buckets["tabs"],
		shortcutRow{Title: locales.SettingsShowTabRange(), Keys: first + " … " + last},
		shortcutRow{Title: locales.SettingsNextPrevTab(), Keys: cycle})
	buckets["projects"] = append(buckets["projects"],
		shortcutRow{Title: locales.SettingsShowSpaceRange(), Keys: showSpaceKeys(1) + " … " + showSpaceKeys(9)})

	order := []struct {
		id, title string
	}{
		{"tabs", locales.SettingsShortcutsTabs()},
		{"panes", locales.SettingsShortcutsPanes()},
		{"projects", locales.SettingsShortcutsProjects()},
		{"terminal", locales.SettingsShortcutsTerminal()},
		{"window", locales.SettingsShortcutsWindow()},
		{"app", locales.SettingsShortcutsApp()},
	}
	var groups []shortcutGroup
	for _, o := range order {
		if rows := buckets[o.id]; len(rows) > 0 {
			groups = append(groups, shortcutGroup{Title: o.title, Rows: rows})
		}
	}
	return groups
}

// shortcutRows lists GoRex's shortcuts from the commands, with the keys of
// this system, and the tab keys the commands lack.
func shortcutRows() []shortcutRow {
	var rows []shortcutRow
	for _, g := range shortcutGroups() {
		rows = append(rows, g.Rows...)
	}
	return rows
}

const (
	shortcutPillW = 160
	shortcutPillH = 28
)

func (a *App) keyboardSettings(k *colors) {
	a.recordShortcut()
	groups := shortcutGroups()
	hasOverrides := false
	for _, g := range groups {
		for _, r := range g.Rows {
			if r.Overridden {
				hasOverrides = true
				break
			}
		}
	}
	ui.Row().Style(ui.Style{Gap: 16, Align: mygostyle.Center, Padding: mygostyle.Pad(0, 0, 0, 14)}).Children(func() {
		// TODO(mygo 1.0): .TextColor(k.textFaint) became a field of a ui.Style made once, as the view runs once: if it changes, give Style a function, .Style(func() ui.Style { return ui.Style{…} }), reading signals
		ui.Text(locales.SettingsKeyboardNote()).Style(ui.Style{FontSize: fontFootnote, TextColor: k.textFaint, LineHeight: 1.4, Grow: 1, MinWidth: mygostyle.Px(0)})
		resetAllButton(a, hasOverrides)
	})
	for _, g := range groups {
		settingsGroup(k, g.Title, "", "", func() {
			for i, r := range g.Rows {
				a.shortcutSettingRow(k, i, r)
			}
		})
	}
}

func (a *App) shortcutSettingRow(k *colors, key any, r shortcutRow) {
	editable := r.Command != nil && !blockedFromClient(r.Command.ID)
	recording := editable && shortcutsUI.recording == r.Command
	groupRow(k, key).Style(ui.Style{MinHeight: 44, Padding: mygostyle.Pad(8, 14)}).Children(func() {
		ui.Row().Style(ui.Style{Gap: 12, Align: mygostyle.Center}).Children(func() {
			// TODO(mygo 1.0): .TextColor(k.text) became a field of a ui.Style made once, as the view runs once: if it changes, give Style a function, .Style(func() ui.Style { return ui.Style{…} }), reading signals
			ui.Text(r.Title).Style(ui.Style{FontSize: fontBody, FontWeight: 500, TextColor: k.text, Grow: 1, MinWidth: mygostyle.Px(0), MaxLines: 1, Ellipsis: "…"})
			if r.Command != nil && r.Overridden {
				// TODO(mygo 1.0): iconButton no longer takes a context: give the key to the element it makes with .Key
				iconButton(k, "rotate-ccw", locales.SettingsReset()+" "+r.Title, shortcutPillH, 13).Tooltip(locales.SettingsReset()).OnClick(func() {
					a.resetShortcut(r.Command)
				})
			}
			a.shortcutPill(k, r, editable, recording)
		})
		// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		if recording && shortcutsUI.err != "" {
			// TODO(mygo 1.0): .TextColor(k.danger) became a field of a ui.Style made once, as the view runs once: if it changes, give Style a function, .Style(func() ui.Style { return ui.Style{…} }), reading signals
			ui.Text(shortcutsUI.err).Style(ui.Style{FontSize: fontFootnote, TextColor: k.danger, LineHeight: 1.4})
		}
	})
}

func (a *App) shortcutPill(k *colors, r shortcutRow, editable, recording bool) {
	// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
	if !editable {
		// TODO(mygo 1.0): .Radius(k.radius(radiusS)) became a field of a ui.Style made once, as the view runs once: if it changes, give Style a function, .Style(func() ui.Style { return ui.Style{…} }), reading signals
		// TODO(mygo 1.0): .Background(k.hover) became a field of a ui.Style made once, as the view runs once: if it changes, give Style a function, .Style(func() ui.Style { return ui.Style{…} }), reading signals
		ui.Box().Key("pill").Style(ui.Style{Width: mygostyle.Px(shortcutPillW), Height: mygostyle.Px(shortcutPillH), Padding: mygostyle.Pad(0, 10), Radius: k.radius(radiusS), Align: mygostyle.Center, Justify: mygostyle.Center, NoShrink: true, Background: k.hover}).Children(func() {
			// TODO(mygo 1.0): .TextColor(k.textMuted) became a field of a ui.Style made once, as the view runs once: if it changes, give Style a function, .Style(func() ui.Style { return ui.Style{…} }), reading signals
			ui.Text(r.Keys).Style(ui.Style{FontSize: fontSubhead, FontWeight: 500, TextColor: k.textMuted, MaxLines: 1, Ellipsis: "…"})
		})
		return
	}
	label := r.Title + ", " + r.Keys
	if recording {
		label = locales.SettingsPressShortcut(r.Title)
	}
	// TODO(mygo 1.0): chipButton no longer takes a context: give the key to the element it makes with .Key
	pill := chipButton(k, label, k.radius(radiusS), k.surfacePressed).
		Style(ui.Style{Width: mygostyle.Px(shortcutPillW), Height: mygostyle.Px(shortcutPillH), Padding: mygostyle.Pad(0, 10), Justify: mygostyle.Center, NoShrink: true})
	if recording {
		// TODO(mygo 1.0): .Border is a field of ui.Style now: put it in the element's Style where it is made, or give Style a function of the state
		// TODO(mygo 1.0): .Background is a field of ui.Style now: put it in the element's Style where it is made, or give Style a function of the state
		pill.Background(k.panelSel).Border(k.borderW(), k.accent)
	} else {
		// TODO(mygo 1.0): .Border is a field of ui.Style now: put it in the element's Style where it is made, or give Style a function of the state
		pill.Border(0, mygostyle.Transparent)
		// TODO(mygo 1.0): Hovered() is gone: style the hover with Style's Hover, or follow it with .OnHover(func(in bool) { … })
		if pill.Hovered() {
			// TODO(mygo 1.0): .Background is a field of ui.Style now: put it in the element's Style where it is made, or give Style a function of the state
			pill.Background(k.fieldBorder)
		}
	}
	pill.OnClick(func() {
		if recording {
			a.stopRecording()
		} else {
			a.startRecording(r.Command)
		}
	})
	pill.Children(func() {
		// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		if recording {
			// TODO(mygo 1.0): .TextColor(k.accent) became a field of a ui.Style made once, as the view runs once: if it changes, give Style a function, .Style(func() ui.Style { return ui.Style{…} }), reading signals
			ui.Text(locales.SettingsShortcutsRecording()).Style(ui.Style{FontSize: fontSubhead, FontWeight: 600, TextColor: k.accent, MaxLines: 1, Ellipsis: "…"})
			return
		}
		// TODO(mygo 1.0): .TextColor(k.text) became a field of a ui.Style made once, as the view runs once: if it changes, give Style a function, .Style(func() ui.Style { return ui.Style{…} }), reading signals
		ui.Text(r.Keys).Style(ui.Style{FontSize: fontBody, FontWeight: 600, TextColor: k.text, MaxLines: 1, Ellipsis: "…"})
	})
}

func (a *App) aboutSettings(k *colors) {
	version := mygo.App.Version()
	if version == "" {
		version = locales.SettingsDevBuild()
	}
	settingsGroup(k, "", "", "", func() {
		settingRow(k, "GoRex", locales.SettingsVersion(version), func() {
			// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
			if mygo.Updater.Enabled() {
				ui.Button(locales.CmdCheckForUpdates()).OnClick(func() {
					a.invokeCommand(&cmdUpdates, nil)
				})
			} else {
				// TODO(mygo 1.0): .TextColor(k.textFaint) became a field of a ui.Style made once, as the view runs once: if it changes, give Style a function, .Style(func() ui.Style { return ui.Style{…} }), reading signals
				ui.Text(locales.SettingsUpdatesOff()).Style(ui.Style{FontSize: fontFootnote, TextColor: k.textFaint})
			}
		})
		settingRow(k, locales.SettingsFile(), settingsPath(), nil)
	})
	settingsGroup(k, locales.SettingsDeveloper(), "", "", func() {
		on := prefs.DeveloperMode
		settingRow(k, locales.SettingsDeveloperMode(), locales.SettingsDeveloperModeHint(), func() {
			// TODO(mygo 1.0): ui.Switch takes a signal in 1.0, not a pointer: keep on in a *ui.Signal and pass it
			// TODO(mygo 1.0): ui.Switch takes a label in 1.0, as Checkbox does: ui.Switch(on, "Label")
			// TODO(mygo 1.0): Changed() is gone: the widget writes its signal; follow it with ui.Effect, ui.Watch or a binding
			// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
			if ui.Switch(&on).Label(locales.SettingsDeveloperMode()).Changed() {
				a.setDeveloperMode(on)
			}
		})
	})
}
