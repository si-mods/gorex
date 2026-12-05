package main

import (
	"fmt"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/transfer"
	"github.com/egoist/mygo/ui"

	"gorex/internal/rex"
	"gorex/internal/rexapi"
	"gorex/internal/tailnode"
	"gorex/locales"
)

// The Remote page of the settings window: the server's remote access, as
// the server tells it, inbound only; the hosts this machine connects to
// have a page of their own.
// Every call to the server runs off the UI thread.

// remoteUI is the page's state; the main thread owns it.
var remoteUI struct {
	stop        chan struct{} // closed to stop the refresh; non-nil while it runs
	st          rex.RemoteStatus
	loaded      bool          // st is what the server said
	unreachable bool          // the last ask failed
	myKey       string        // this machine's public key
	busy        bool          // a change is on its way
	err         func() string // what went wrong with the last change, said when drawn
	// reveal is that the address is shown. The address is a secret: st
	// holds it only while reveal is on, and the page asks for it again
	// to copy it.
	reveal bool
	// revealDirect is the same for the second address, of Reachable at.
	revealDirect bool
	confirm      bool   // regenerate asks to be sure
	copied       string // what was copied just now
	name, key    string // the client to add
	addErr       bool   // the client to add is not valid: its reason shows
	// lan is the gateway's listener on the local network, as its files
	// say (rexapi.LoadLAN, LoadLANStatus); lanListen and lanAdd are what
	// is typed in its fields, and lanErr what was wrong with the last.
	lan       rexapi.LANConfig
	lanStatus rexapi.LANStatus
	lanListen string
	lanEdited bool
	lanAdd    string
	lanErr    string
	focusLAN  bool
	// ts is the gateway's built-in Tailscale settings, as its files say
	// (rexapi.LoadTailscale); tsURL is what is typed in its field, and
	// tsErr what was wrong with the last save.
	ts       rexapi.TailscaleConfig
	tsURL    string
	tsEdited bool
	tsErr    string
	// relay is what is typed in the relay field, relayErr what was wrong
	// with it.
	relay       string
	relayEdited bool
	relayErr    string
	pairQR      *hostPairQR
	// reach is what is typed in the Reachable at field, reachErr what was
	// wrong with it.
	reach       string
	reachEdited bool
	reachErr    string
	// fwFailed tells that Allow did not change Windows Firewall.
	fwFailed bool
	// addingKey shows the form that adds a client by its key, in place
	// of the button that opens it.
	addingKey bool
	// signing is that Sign in waits for the built-in node's link; signErr
	// is what was wrong with the last.
	signing bool
	signErr string
	// details shows this machine's key and address under the devices.
	details bool
}

// showSection chooses a settings section and refreshes its Rex listener
// status while shown.
func (a *App) showSection(id string) {
	if id != "keyboard" && shortcutsUI.recording != nil {
		a.stopRecording()
	}
	if settingsUI.section == id {
		return
	}
	stopRemotePoll()
	remoteUI.pairQR = nil
	settingsUI.section = id
	stopServerInfoPoll()
	if id == "server" {
		fetchLAN()
		a.startRemotePoll()
		startServerInfoPoll()
	}
	if id == "integrations" {
		refreshIntegrationsStatus()
	}
	if id == "file" {
		// The file may have changed while the page was away.
		syncSettingsJSONEditor()
	}
}

func stopRemotePoll() {
	if remoteUI.stop != nil {
		close(remoteUI.stop)
	}
	page := &remoteUI
	page.stop, page.st, page.loaded, page.busy = nil, rex.RemoteStatus{}, false, false
	page.reveal, page.confirm, page.err, page.addErr, page.name, page.key = false, false, nil, false, "", ""
	page.revealDirect = false
	page.addingKey, page.details = false, false
	page.focusLAN = false
	page.ts, page.tsURL, page.tsEdited, page.tsErr = rexapi.TailscaleConfig{}, "", false, ""
	page.relay, page.relayEdited, page.relayErr = "", false, ""
	page.reach, page.reachEdited, page.reachErr, page.fwFailed = "", false, "", false
}

// firewallAllow adds Windows Firewall's rules for Reachable at, as
// administrator; tests fake it.
var firewallAllow = rex.AllowFirewall

// remoteAsk runs work off the UI thread, with the app's client of the
// moment, which a restarted server replaces; the function work returns
// runs on the UI thread afterwards, unless the page has gone. It reports
// whether work was started. Call it from the UI thread.
func (a *App) remoteAsk(work func(srv *rex.Client) (apply func())) bool {
	win, srv, stop := settingsUI.win, a.client, remoteUI.stop
	if srv == nil || stop == nil {
		return false
	}
	update := a.post // no window in tests: the app's posts
	if win != nil {
		update = func(fn func()) {
			win.Update(func() {
				fn()
				settingsInvalidate()
			})
		}
	}
	go func() {
		apply := work(srv)
		update(func() {
			select {
			case <-stop:
				return // the page is gone
			default:
			}
			if apply != nil {
				apply()
			}
		})
	}()
	return true
}

func (a *App) startRemotePoll() {
	win := settingsUI.win
	if remoteUI.stop != nil || win == nil {
		return
	}
	stop := make(chan struct{})
	remoteUI.stop = stop
	refresh := a.fetchRemote
	go func() {
		pub := rex.ClientPublicKey()
		win.Update(func() {
			remoteUI.myKey = pub
			settingsInvalidate()
		})
		t := time.NewTicker(2 * time.Second)
		defer t.Stop()
		for {
			win.Update(func() {
				select {
				case <-stop:
					return
				default:
					refresh()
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

// fetchTailscale reads built-in Tailscale's settings, which the gateway
// keeps and follows when it next turns the device on.
func fetchTailscale() {
	if c, err := rexapi.LoadTailscale(rexapi.TailnetDir()); err == nil {
		remoteUI.ts = c
		if !remoteUI.tsEdited {
			remoteUI.tsURL = c.ControlURL
		}
	}
}

// fetchLAN reads the local network listener's settings and state, which
// the server's gateway follows.
func fetchLAN() {
	dir := rexapi.TailnetDir()
	c, _ := rexapi.LoadLAN(dir)
	remoteUI.lan = c
	if !remoteUI.lanEdited {
		remoteUI.lanListen = c.Listen
	}
	remoteUI.lanStatus = rexapi.LoadLANStatus(dir)
}

// saveLAN writes the listener's settings, which the server's gateway
// applies within a second. The page owns only the switch, the address
// and the networks: the token and the legacy list are taken from the
// file as it is now, never from the page's copy, which a gorex rexapi lan
// token rotate or legacy add may have left behind.
func saveLAN(c rexapi.LANConfig) bool {
	dir := rexapi.TailnetDir()
	if cur, err := rexapi.LoadLAN(dir); err == nil {
		cur.Enabled, cur.Listen, cur.Allow = c.Enabled, c.Listen, c.Allow
		c = cur
	} else {
		c.Token = "" // SaveLAN keeps the one on disk, or makes one
	}
	if err := rexapi.SaveLAN(dir, c); err != nil {
		remoteUI.lanErr = err.Error()
		return false
	}
	remoteUI.lanErr = ""
	// Read back: SaveLAN gives the settings their pairing token.
	if saved, err := rexapi.LoadLAN(dir); err == nil {
		c = saved
	}
	remoteUI.lan = c
	return true
}

// localAPI is the server page's group of Rex's Local API: the gateway's
// revisions and version, the primary endpoint's URL to copy, each other
// listener's address and whom it lets in, then the listener of Rex's apps on the local network with its
// controls, which shows off too and is not listed again among the others.
func (a *App) localAPI(k *colors) {
	info, lan := settingsUI.apiInfo, remoteUI.lan
	settingsGroup(k, locales.RemoteApiTitle(), "", locales.RemoteApiNote(), func() {
		// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		if settingsUI.apiErr != "" {
			apiRow(k, locales.RemoteApiUrl(), false, func() {
				// TODO(mygo 1.0): .TextColor(k.textFaint) became a field of a ui.Style made once, as the view runs once: if it changes, give Style a function, .Style(func() ui.Style { return ui.Style{…} }), reading signals
				ui.Text(locales.HostApiOff()).Style(style.FontSize(fontFootnote), style.TextColor(k.textFaint))
			}, nil)
		} else if settingsUI.apiLoaded {
			factRow(k, locales.HostApiTitle(), locales.HostApiRevisions(info.APIRevision, info.ServerRevision, info.MinRevision))
			factRow(k, locales.HostApiVersion(), info.RexVersion)
		}
		// TODO(mygo 1.0): this loop runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		for _, l := range info.Listeners {
			if lanListener(l, lan) {
				continue
			}
			if l.Primary {
				apiRow(k, locales.RemoteApiUrl(), false, func() {
					// TODO(mygo 1.0): .Font(monoFamily()) became a field of a ui.Style made once, as the view runs once: if it changes, give Style a function, .Style(func() ui.Style { return ui.Style{…} }), reading signals
					// TODO(mygo 1.0): .TextColor(k.textFaint) became a field of a ui.Style made once, as the view runs once: if it changes, give Style a function, .Style(func() ui.Style { return ui.Style{…} }), reading signals
					ui.Text(l.Endpoint).Style(style.Font(monoFamily()), style.FontSize(fontFootnote), style.TextColor(k.textFaint), style.MaxLines(1), style.Ellipsis("…")).
						Tooltip(l.Endpoint).Selectable()
				}, func() {
					// TODO(mygo 1.0): iconButton no longer takes a context: give the key to the element it makes with .Key
					iconButton(k, "copy", copyLabel("api"), 26, 15).Tooltip(copyLabel("api")).OnClick(func() {
						copyText("api", l.Endpoint)
					})
				})
				continue
			}
			addr := l.Endpoint
			if len(l.Addresses) > 0 {
				addr = l.Addresses[0]
			}
			label, open := admissionLabel(l)
			apiRow(k, addr, true, func() {
				switch {
				case open:
					statusLine(k, k.attention, label)
				case label != "":
					// TODO(mygo 1.0): .TextColor(k.textFaint) became a field of a ui.Style made once, as the view runs once: if it changes, give Style a function, .Style(func() ui.Style { return ui.Style{…} }), reading signals
					ui.Text(label).Style(style.FontSize(fontFootnote), style.TextColor(k.textFaint))
				}
			}, nil)
		}
		a.lanRow(k)
	})
}

// lanRow is the Local API group's row of Rex's apps on the local network:
// the switch and its state, the address it listens on and the networks
// let in.
func (a *App) lanRow(k *colors) {
	page := &remoteUI
	conf, st := page.lan, page.lanStatus
	label, dot := locales.RemoteLanOff(), k.exited
	switch {
	case conf.Enabled && st.Error != "":
		label, dot = locales.RemoteLanError(st.Error), k.danger
	case conf.Enabled && st.Listening != "":
		label, dot = locales.RemoteLanListening("http://"+st.Listening), k.busy
	case conf.Enabled:
		label, dot = locales.RemoteLanWaiting(), k.attention
	}
	on := conf.Enabled
	row := groupRow(k, "lan").Style(style.Gap(10))
	if page.focusLAN {
		page.focusLAN = false
		row.ScrollIntoView(ui.ScrollIntoViewOptions{})
	}
	row.Children(func() {
		apiLine(k, locales.RemoteLanSwitch(), false, func() {
			statusLine(k, dot, label).Selectable()
		}, func() {
			ui.Switch(boolSig(&on, func() {
				next := conf
				next.Enabled = on
				if on {
					next = next.WithDefaults()
					if next.Listen == "" {
						page.lanErr = locales.RemoteLanNoAddress()
						settingsInvalidate()
						return
					}
					page.lanListen, page.lanEdited = next.Listen, false
				}
				saveLAN(next)
				settingsInvalidate()
			}), "").Key("lan").Label(locales.RemoteLanSwitch())
		})
		// Not dimmed: its color is its meaning.
		if page.lanErr != "" {
			rowError(k, page.lanErr)
		}
		// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		if tailnet, lan := localRexPairs(); tailnet != "" || lan != "" {
			ui.Row().Children(func() {
				ui.Button(locales.HostsRexQR()).Key("local-rex-qr").OnClick(func() {
					a.openLocalPairQR()
				})
			})
		} else if conf.Enabled && st.Running && st.Error == "" && st.Listening != "" && len(conf.Allow) != 0 {
			rowHint(k, locales.RemoteLanPairAddress())
		}
		more := ui.Column().Style(style.Gap(10))
		if !conf.Enabled {
			dimmed(more, 0.5)
		}
		more.Children(func() {
			rowLine(k, locales.RemoteLanListenOn(), func() {
				settingsTextField(k, &page.lanListen, fieldRegular, func() {
					page.lanEdited = true
					settingsInvalidate()
				}).Placeholder("192.168.1.20:7297").
					Label(locales.RemoteLanAddress()).Style(style.Font(monoFamily()), style.Width(200))
				ui.Button(locales.RemoteLanSave()).Key("lan-save").Disabled(!page.lanEdited).OnClick(func() {
					next := conf
					next.Listen = strings.TrimSpace(page.lanListen)
					if saveLAN(next) {
						page.lanEdited = false
					}
					settingsInvalidate()
				})
			})
			// TODO(mygo 1.0): .TextColor(k.text) became a field of a ui.Style made once, as the view runs once: if it changes, give Style a function, .Style(func() ui.Style { return ui.Style{…} }), reading signals
			ui.Text(locales.RemoteLanNetworks()).Style(style.FontSize(fontBody), style.FontWeight(500), style.TextColor(k.text))
			if len(conf.Allow) == 0 {
				rowHint(k, locales.RemoteLanNoNetworks())
			}
			// TODO(mygo 1.0): this loop runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
			for _, n := range conf.Allow {
				ui.Row().Key("net-"+n).Style(style.Gap(10), style.Align(style.Center)).Children(func() {
					// TODO(mygo 1.0): .Font(monoFamily()) became a field of a ui.Style made once, as the view runs once: if it changes, give Style a function, .Style(func() ui.Style { return ui.Style{…} }), reading signals
					// TODO(mygo 1.0): .TextColor(k.text) became a field of a ui.Style made once, as the view runs once: if it changes, give Style a function, .Style(func() ui.Style { return ui.Style{…} }), reading signals
					ui.Text(n).Style(style.Font(monoFamily()), style.FontSize(fontCallout), style.TextColor(k.text), style.Grow(1), style.MinWidth(0))
					ui.Button(locales.RemoteLanRemove()).Key("rm").OnClick(func() {
						next := conf
						next.Allow = slices.DeleteFunc(slices.Clone(conf.Allow), func(x string) bool { return x == n })
						saveLAN(next)
					})
				})
			}
			ui.Row().Style(style.Gap(10), style.Align(style.Center)).Children(func() {
				settingsTextField(k, &page.lanAdd, fieldRegular, settingsInvalidate).Placeholder(locales.RemoteLanAddPlaceholder()).Style(style.Grow(1))
				ui.Button(locales.RemoteLanAdd()).Key("lan-add-btn").Disabled(strings.TrimSpace(page.lanAdd) == "").OnClick(func() {
					p, err := rexapi.ParseNetwork(page.lanAdd)
					if err != nil {
						page.lanErr = err.Error()
						settingsInvalidate()
						return
					}
					next := conf
					if !slices.Contains(next.Allow, p.String()) {
						next.Allow = append(slices.Clone(next.Allow), p.String())
					}
					if saveLAN(next) {
						page.lanAdd = ""
					}
					settingsInvalidate()
				})
			})
		})
		rowHint(k, locales.RemoteLanNote())
	})
}

// apiRow is a row of the Local API group: its line, as apiLine draws it.
func apiRow(k *colors, title string, mono bool, under, control func()) {
	groupRow(k, title).Children(func() { apiLine(k, title, mono, under, control) })
}

// apiLine is a Local API row's first line: its title, in the terminal's
// font when mono, what under shows below it, and control at the right.
func apiLine(k *colors, title string, mono bool, under, control func()) {
	ui.Row().Style(style.Gap(12), style.Align(style.Center)).Children(func() {
		ui.Column().Style(style.Grow(1), style.MinWidth(0), style.Gap(2)).Children(func() {
			st := style.Of(style.FontSize(fontBody), style.FontWeight(500), style.TextColor(k.text), style.MaxLines(1), style.Ellipsis("…"))
			if mono {
				st = style.Of(st, style.Font(monoFamily()))
			}
			t := ui.Text(title).Style(st)
			if mono {
				t.Selectable()
			}
			under()
		})
		// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		if control != nil {
			ui.Row().Style(style.Gap(8), style.Align(style.Center), style.NoShrink(true)).Children(control)
		}
	})
}

// lanListener is that l is the local network's listener, which lanRow
// shows. An anonymous one at its address while it is off is --listen's.
func lanListener(l rexapi.Listener, lan rexapi.LANConfig) bool {
	return l.Transport == "tcp" && l.Admission == rexapi.AdmissionAnonymous && lan.Enabled && l.Endpoint == lan.Listen
}

// admissionLabel says whom a listener lets in, "" when the gateway does
// not say, and a value it does not know as it is. open is an anonymous
// TCP listener: one that lets in anyone who reaches it.
func admissionLabel(l rexapi.Listener) (label string, open bool) {
	switch l.Admission {
	case rexapi.AdmissionPeer:
		return locales.RemoteApiPeer(), false
	case rexapi.AdmissionAnonymous:
		return locales.RemoteApiAnyone(), l.Transport == "tcp"
	}
	return l.Admission, false
}

// fetchRemote asks the server for its status; the address comes only
// while it is shown.
func (a *App) fetchRemote() {
	fetchLAN()
	fetchTailscale()
	withAddress, withDirect := remoteUI.reveal, remoteUI.revealDirect
	a.remoteAsk(func(srv *rex.Client) func() {
		st, err := srv.RemoteStatus()
		if !withAddress {
			st.Address = ""
		}
		if !withDirect {
			st.ReachableAddress = ""
		}
		return func() {
			remoteUI.unreachable = err != nil
			if err == nil {
				if !remoteUI.reveal {
					st.Address = "" // hidden since the ask
				}
				if !remoteUI.revealDirect {
					st.ReachableAddress = ""
				}
				remoteUI.st, remoteUI.loaded = st, true
				if !remoteUI.relayEdited {
					remoteUI.relay = st.Relay
				}
				if !remoteUI.reachEdited {
					remoteUI.reach = st.ReachableAt
				}
			}
		}
	})
}

// remoteDo makes a change on the server, then asks for the status; ok runs
// on the UI thread when it worked.
func (a *App) remoteDo(change func(srv *rex.Client) error, ok func()) {
	if remoteUI.busy {
		return
	}
	remoteUI.busy, remoteUI.err = true, nil
	started := a.remoteAsk(func(srv *rex.Client) func() {
		err := change(srv)
		return func() {
			remoteUI.busy = false
			if err != nil {
				msg := serverMessage(err)
				remoteUI.err = func() string { return msg }
			} else if ok != nil {
				ok()
			}
			a.fetchRemote()
		}
	})
	if !started {
		remoteUI.busy, remoteUI.err = false, locales.RemoteNotConnected
	}
}

// serverMessage is an error of the server without its package prefix.
func serverMessage(err error) string {
	s := strings.TrimPrefix(err.Error(), "rex: ")
	if s == "" {
		return locales.RemoteSomethingWrong()
	}
	return strings.ToUpper(s[:1]) + s[1:]
}

type remoteKind int

const (
	remoteOff remoteKind = iota
	remoteStarting
	remoteListening
	remoteError
	remoteDown
)

// remoteState tells what the status line says: its label, the detail
// under it and its kind. unreachable is that the server did not answer.
func remoteState(st rex.RemoteStatus, unreachable bool) (label, detail string, kind remoteKind) {
	switch {
	case unreachable:
		return locales.RemoteUnreachable(), locales.RemoteUnreachableHint(), remoteDown
	case st.Running:
		return locales.RemoteListening(), "", remoteListening
	case st.LastError != "" && st.Enabled:
		return locales.RemoteError(), locales.RemoteErrorRetry(st.LastError), remoteError
	case st.LastError != "":
		return locales.RemoteError(), st.LastError, remoteError
	case st.Enabled:
		return locales.RemoteStarting(), "", remoteStarting
	}
	return locales.RemoteOff(), "", remoteOff
}

// validateClientKey returns what is wrong with a public key, "" when the
// server takes it.
func validateClientKey(s string) string {
	if strings.TrimSpace(s) == "" {
		return locales.RemotePasteKey()
	}
	if _, err := rex.NormalizePublicKey(s); err != nil {
		return locales.RemoteBadKey()
	}
	return ""
}

// validateNewClient returns what is wrong with a client to add, "" if none.
func validateNewClient(name, pub string, allowed []rex.RemoteClient) string {
	if strings.TrimSpace(name) == "" {
		return locales.RemoteNameClient()
	}
	if m := validateClientKey(pub); m != "" {
		return m
	}
	want, _ := rex.NormalizePublicKey(pub)
	for _, c := range allowed {
		if have, _ := rex.NormalizePublicKey(c.PublicKey); have == want {
			return locales.RemoteAlreadyAllowed(c.Name)
		}
	}
	return ""
}

// shortKey shortens a public key to its first and last digits.
func shortKey(k string) string {
	prefix, digits, ok := strings.Cut(strings.TrimSpace(k), ":")
	if !ok || len(digits) < 16 {
		return k
	}
	return prefix + ":" + digits[:6] + "…" + digits[len(digits)-6:]
}

// maskedAddress is the dots in place of a hidden address.
var maskedAddress = strings.Repeat("•", 28)

// monoFamily is the font of keys and addresses: the terminal's.
func monoFamily() string {
	if len(ghostty.Families) > 0 {
		return ghostty.Families[0]
	}
	return "JetBrains Mono"
}

// copyText copies s, and says so on the button named by what for a while.
// It does not clear the clipboard afterwards.
func copyText(what, s string) { copyWith(what, s, mygo.ClipboardOptions{}) }

// copySecret is copyText for a secret, as the remote access address, which
// the page shows masked. The clipboard managers that read the platform's
// mark for it keep it out of their histories, and macOS keeps it off
// Universal Clipboard.
func copySecret(what, s string) { copyWith(what, s, mygo.ClipboardOptions{Concealed: true}) }

func copyWith(what, s string, opts mygo.ClipboardOptions) {
	if err := mygo.Clipboard.Write(transfer.TextData(s), opts); err != nil {
		msg := err.Error()
		remoteUI.err = func() string { return locales.RemoteCopyFailed(msg) }
		settingsInvalidate()
		return
	}
	remoteUI.copied = what
	settingsInvalidate()
	win := settingsUI.win
	if win == nil {
		return
	}
	go func() {
		time.Sleep(1500 * time.Millisecond)
		win.Update(func() {
			if remoteUI.copied == what {
				remoteUI.copied = ""
				settingsInvalidate()
			}
		})
	}()
}

// copyLabel is a copy button's label.
func copyLabel(what string) string {
	if remoteUI.copied == what {
		return locales.RemoteCopied()
	}
	return locales.RemoteCopy()
}

// copyAddress asks the server for the address, or the direct one, and
// copies it, keeping it nowhere.
func (a *App) copyAddress(direct bool) {
	a.remoteAsk(func(srv *rex.Client) func() {
		st, err := srv.RemoteStatus()
		addr, what := st.Address, "addr"
		if direct {
			addr, what = st.ReachableAddress, "direct"
		}
		return func() {
			if err != nil || addr == "" {
				remoteUI.err = locales.RemoteNoAddress
				return
			}
			copySecret(what, addr)
		}
	})
}

// rowError says what went wrong, under a row's first line.
func rowError(k *colors, msg string) {
	// TODO(mygo 1.0): .TextColor(k.danger) became a field of a ui.Style made once, as the view runs once: if it changes, give Style a function, .Style(func() ui.Style { return ui.Style{…} }), reading signals
	ui.Text(msg).Style(style.FontSize(fontFootnote), style.TextColor(k.danger), style.LineHeight(1.4), style.MaxWidth(settingsHintW))
}

// remoteTile is the small grey tile of a row of the Remote page, with
// its glyph.
func remoteTile(k *colors, glyph string) {
	// TODO(mygo 1.0): .Radius(k.radius(radiusM)) became a field of a ui.Style made once, as the view runs once: if it changes, give Style a function, .Style(func() ui.Style { return ui.Style{…} }), reading signals
	// TODO(mygo 1.0): .Background(k.hover) became a field of a ui.Style made once, as the view runs once: if it changes, give Style a function, .Style(func() ui.Style { return ui.Style{…} }), reading signals
	ui.Box().Style(style.Width(30), style.Height(30), style.Radius(k.radius(radiusM)), style.Background(k.hover), style.Align(style.Center), style.Justify(style.Center), style.NoShrink(true)).Children(func() {
		glyphIcon(glyph, 16, k.iconMuted)
	})
}

// statusLine is a dot of a state's color and its label.
func statusLine(k *colors, dot style.Color, label string) ui.Element {
	var text ui.Element
	ui.Row().Style(style.Gap(6), style.Align(style.Center)).Children(func() {
		// TODO(mygo 1.0): .Radius(k.capsule(7)) became a field of a ui.Style made once, as the view runs once: if it changes, give Style a function, .Style(func() ui.Style { return ui.Style{…} }), reading signals
		ui.Box().Style(style.Width(7), style.Height(7), style.Radius(k.capsule(7)), style.Background(dot), style.NoShrink(true))
		// TODO(mygo 1.0): .TextColor(k.textMuted) became a field of a ui.Style made once, as the view runs once: if it changes, give Style a function, .Style(func() ui.Style { return ui.Style{…} }), reading signals
		text = ui.Text(label).Style(style.FontSize(fontFootnote), style.FontWeight(500), style.TextColor(k.textMuted), style.MinWidth(0))
	})
	return text
}

// tileLine is a row's first line with a tile: the tile, the title and what
// under shows below it, and the controls at the right. under and control
// may be nil.
func tileLine(k *colors, glyph, title string, under, control func()) {
	ui.Row().Style(style.Gap(12), style.Align(style.Center)).Children(func() {
		remoteTile(k, glyph)
		ui.Column().Style(style.Grow(1), style.MinWidth(0), style.Gap(2)).Children(func() {
			// TODO(mygo 1.0): .TextColor(k.text) became a field of a ui.Style made once, as the view runs once: if it changes, give Style a function, .Style(func() ui.Style { return ui.Style{…} }), reading signals
			ui.Text(title).Style(style.FontSize(fontBody), style.FontWeight(500), style.TextColor(k.text), style.MaxLines(1), style.Ellipsis("…"))
			if under != nil {
				under()
			}
		})
		// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		if control != nil {
			ui.Row().Style(style.Gap(8), style.Align(style.Center), style.NoShrink(true)).Children(control)
		}
	})
}

// remoteSwitch is a row of the Remote page's first group: a switch of the
// server's, its title, and its hint under them.
func remoteSwitch(k *colors, key, title, hint string, on *bool, disabled bool, onChange func()) {
	groupRow(k, nil).Children(func() {
		rowLine(k, title, func() {
			ui.Switch(boolSig(on, onChange), "").Key(key).Label(title).Disabled(disabled)
		})
		rowHint(k, hint)
	})
}

func (a *App) remoteSettings(k *colors) {
	page := &remoteUI
	// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
	if !page.loaded {
		label := locales.RemoteAsking()
		if page.unreachable {
			label, _, _ = remoteState(rex.RemoteStatus{}, true)
		}
		// TODO(mygo 1.0): .TextColor(k.textFaint) became a field of a ui.Style made once, as the view runs once: if it changes, give Style a function, .Style(func() ui.Style { return ui.Style{…} }), reading signals
		ui.Text(label).Style(style.FontSize(fontCallout), style.TextColor(k.textFaint), style.Padding(0, 0, 0, 14))
		// The control server is the gateway's file, not the server's: it
		// can be set, a bad one fixed, while the server does not answer.
		settingsGroup(k, "", "", "", func() { a.remoteControlServer(k) })
		return
	}
	a.remoteHeader(k, page.st)
	a.remoteDevices(k, page.st)
	settingsGroup(k, "", "", "", func() { a.remoteDetails(k, page.st) })
}

// remoteServes is that remote clients can reach this machine: Tailcat's
// remote access is on, or Tailscale's discovery runs. Off, the Remote
// page shows its switches alone.
func remoteServes(st rex.RemoteStatus) bool {
	return st.Enabled || st.Tailnet != nil && st.Tailnet.Running
}

// remoteControlServer is the row of built-in Tailscale's control server,
// under its switch: the field that sets it, saved to the gateway's
// settings, as the Tailscale the switch turns on registers with it.
func (a *App) remoteControlServer(k *colors) {
	page := &remoteUI
	conf := page.ts
	groupRow(k, nil).Children(func() {
		rowLine(k, locales.RemoteTailscaleControl(), func() {
			settingsTextField(k, &page.tsURL, fieldRegular, func() {
				page.tsEdited, page.tsErr = true, ""
				settingsInvalidate()
			}).Placeholder(locales.RemoteTailscalePlaceholder()).
				Label(locales.RemoteTailscaleControl()).Style(style.Font(monoFamily()), style.Width(260))
			ui.Button(locales.RemoteLanSave()).Key("ts-save").Disabled(!page.tsEdited).OnClick(func() {
				url := strings.TrimSpace(page.tsURL)
				if url != "" && !tailnode.ValidControlURL(url) {
					page.tsErr = locales.RemoteTailscaleInvalid()
					settingsInvalidate()
					return
				}
				next := conf
				next.ControlURL = url
				if err := rexapi.SaveTailscale(rexapi.TailnetDir(), next); err != nil {
					page.tsErr = err.Error()
					settingsInvalidate()
					return
				}
				page.ts, page.tsErr, page.tsEdited = next, "", false
				settingsInvalidate()
			})
		})
		rowHint(k, locales.RemoteTailscaleNote())
		// A saved control server this version refuses, such as a
		// cleartext one from before it, keeps the device off.
		if page.tsErr != "" {
			rowError(k, page.tsErr)
		} else if !page.tsEdited && conf.ControlURL != "" && !tailnode.ValidControlURL(conf.ControlURL) {
			rowError(k, locales.RemoteTailscaleInvalid())
		}
	})
}

// remoteHeader is the Server page's first group: the switch that lets
// other devices connect, and its state.
func (a *App) remoteHeader(k *colors, st rex.RemoteStatus) {
	page := &remoteUI
	label, detail, kind := remoteState(st, page.unreachable)
	if kind == remoteOff {
		detail = locales.RemoteOffNote()
	}
	dot := map[remoteKind]style.Color{
		remoteOff: k.exited, remoteStarting: k.attention, remoteListening: k.busy, remoteError: k.danger, remoteDown: k.danger,
	}[kind]
	settingsGroup(k, "", "", "", func() {
		// The switch and the state.
		on := st.Enabled && !page.unreachable
		groupRow(k, nil).Children(func() {
			ui.Row().Style(style.Gap(12), style.Align(style.Center)).Children(func() {
				// TODO(mygo 1.0): .Radius(k.radius(radiusM)) became a field of a ui.Style made once, as the view runs once: if it changes, give Style a function, .Style(func() ui.Style { return ui.Style{…} }), reading signals
				// TODO(mygo 1.0): .Background(k.accent) became a field of a ui.Style made once, as the view runs once: if it changes, give Style a function, .Style(func() ui.Style { return ui.Style{…} }), reading signals
				ui.Box().Style(style.Width(40), style.Height(40), style.Radius(k.radius(radiusM)), style.Background(k.accent), style.Align(style.Center), style.Justify(style.Center), style.NoShrink(true)).Children(func() {
					glyphIcon("globe", 22, k.accentText)
				})
				ui.Column().Style(style.Grow(1), style.MinWidth(0), style.Gap(4)).Children(func() {
					// TODO(mygo 1.0): .TextColor(k.text) became a field of a ui.Style made once, as the view runs once: if it changes, give Style a function, .Style(func() ui.Style { return ui.Style{…} }), reading signals
					ui.Text(locales.RemoteConnect()).Style(style.FontSize(fontTitle), style.FontWeight(600), style.TextColor(k.text))
					statusLine(k, dot, label)
				})
				ui.Switch(boolSig(&on, func() {
					if on {
						a.remoteDo((*rex.Client).EnableRemote, nil)
					} else {
						a.remoteDo((*rex.Client).DisableRemote, nil)
					}
					settingsInvalidate()
				}), "").Key("allow").Label(locales.RemoteConnect()).Disabled(page.unreachable || page.busy)
			})
			rowHint(k, detail)
			if page.err != nil {
				rowError(k, page.err())
			}
		})
	})
}

// remoteReachable is the LAN reachable switch: on, the machine is its
// own relay at its private IPv4 address, and devices on that network
// reach it directly; the address it picked can be set to another, and
// the relay's and the firewall's errors show under it.
func (a *App) remoteReachable(k *colors, st rex.RemoteStatus) {
	page := &remoteUI
	on := st.ReachableAt != ""
	remoteSwitch(k, "reachable", locales.RemoteReachableTitle(), locales.RemoteReachableNote(strconv.Itoa(rex.RemotePort)), &on, page.busy, func() {
		ip := ""
		if on {
			ip = "auto"
		}
		a.remoteDo(func(srv *rex.Client) error { return srv.SetReachable(ip) },
			func() {
				if !on {
					page.reach, page.reachEdited, page.reachErr = "", false, ""
				}
				settingsInvalidate()
			})
	})
	groupRow(k, "reachable-address").Children(func() {
		if st.ReachableAt != "" {
			rowLine(k, locales.RemoteReachableAddress(), func() {
				settingsTextField(k, &page.reach, fieldRegular, func() {
					page.reachEdited, page.reachErr = true, ""
					settingsInvalidate()
				}).Placeholder("192.0.2.10").
					Label(locales.RemoteReachableAddress()).Style(style.Font(monoFamily()), style.Width(160))
				ui.Button(locales.RemoteLanSave()).Key("reach-save").Label(locales.RemoteReachableAddress() + ": " + locales.RemoteLanSave()).Disabled(!page.reachEdited || page.busy).OnClick(func() {
					ip, err := rex.NormalizeReachable(strings.TrimSpace(page.reach))
					if err != nil || ip == "" {
						page.reachErr = locales.RemoteReachableInvalid()
						settingsInvalidate()
						return
					}
					a.remoteDo(func(srv *rex.Client) error { return srv.SetReachable(ip) },
						func() {
							page.reach, page.reachEdited = ip, false
							settingsInvalidate()
						})
				})
			})
		}
		if page.reachErr != "" {
			rowError(k, page.reachErr)
		}
		if st.ReachableError != "" {
			rowError(k, st.ReachableError)
		}
		a.remoteFirewall(k, st)
	})
}

// remoteFirewall is the line under LAN reachable while Windows Firewall
// blocks its port, with Allow, which adds a rule as administrator and asks
// the server to check again; or, when a rule blocks GoRex, where to
// remove it.
func (a *App) remoteFirewall(k *colors, st rex.RemoteStatus) {
	page := &remoteUI
	// TODO(mygo 1.0): this switch runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
	switch st.ReachableFirewall {
	case "blockRule":
		rowError(k, locales.RemoteFirewallBlockRule())
	case "blocked":
		ui.Row().Style(style.Gap(16), style.Align(style.Center)).Children(func() {
			// TODO(mygo 1.0): .TextColor(k.danger) became a field of a ui.Style made once, as the view runs once: if it changes, give Style a function, .Style(func() ui.Style { return ui.Style{…} }), reading signals
			ui.Text(locales.RemoteFirewallBlocked(strconv.Itoa(rex.RemotePort))).Style(style.FontSize(fontFootnote), style.TextColor(k.danger), style.LineHeight(1.4), style.Grow(1), style.MinWidth(0))
			ui.Button(locales.RemoteFirewallAllow()).Key("firewall-allow").
				Label(locales.RemoteReachableTitle() + ": " + locales.RemoteFirewallAllow()).Disabled(page.busy).OnClick(func() {
				failed := false
				a.remoteDo(func(srv *rex.Client) error {
					if err := firewallAllow(); err != nil {
						failed = true
						return nil
					}
					return srv.CheckFirewall()
				}, func() { page.fwFailed = failed })
			})
		})
		if page.fwFailed {
			rowHint(k, locales.RemoteFirewallNotChanged())
		}
	}
}

// pairingLeft is the time left in the pairing window, as m:ss.
func pairingLeft(until, now time.Time) string {
	d := max(until.Sub(now).Round(time.Second), 0)
	return fmt.Sprintf("%d:%02d", int(d.Minutes()), int(d.Seconds())%60)
}

// remoteDevices is the Devices group, the clients allowed, then the Add a
// device group: the pairing window and the requests made in it to approve
// or reject, and the buttons that pair a new device or show its QR code.
// While remote access serves no one, only requests still waiting show.
func (a *App) remoteDevices(k *colors, st rex.RemoteStatus) {
	c := ui.Current()
	page := &remoteUI
	on := remoteServes(st)
	if !on && len(st.Pending) == 0 && len(st.PendingByAddress) == 0 {
		return
	}
	if on {
		settingsGroup(k, locales.RemoteDevices(), locales.RemoteClientsNote(), "", func() { a.remoteClients(k, st) })
	}
	settingsGroup(k, locales.RemoteAddDevice(), "", locales.RemotePairNote(), func() {
		// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		if st.Enabled && st.Pairing.Open {
			groupRow(k, nil).Children(func() {
				tileLine(k, "plus", locales.RemotePairTitle(), func() {
					statusLine(k, k.attention, locales.RemotePairWaiting(pairingLeft(st.Pairing.ExpiresAt, c.Now())))
					c.After(time.Second, settingsInvalidate)
				}, func() {
					ui.Button(locales.RemotePairStop()).Key("pair-stop").Disabled(page.busy).OnClick(func() {
						a.remoteDo((*rex.Client).StopPairing, nil)
					})
				})
				if len(st.Pending) == 0 && len(st.PendingByAddress) == 0 {
					rowHint(k, locales.RemotePairNoRequest())
				}
			})
		}
		// TODO(mygo 1.0): this loop runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		for _, p := range st.Pending {
			groupRow(k, "pending:"+p.PublicKey).Children(func() {
				tileLine(k, "laptop", p.Name, func() {
					// TODO(mygo 1.0): .Font(monoFamily()) became a field of a ui.Style made once, as the view runs once: if it changes, give Style a function, .Style(func() ui.Style { return ui.Style{…} }), reading signals
					// TODO(mygo 1.0): .TextColor(k.textMuted) became a field of a ui.Style made once, as the view runs once: if it changes, give Style a function, .Style(func() ui.Style { return ui.Style{…} }), reading signals
					ui.Text(rex.Fingerprint(p.PublicKey)).Style(style.Font(monoFamily()), style.FontSize(fontFootnote), style.TextColor(k.textMuted), style.MaxLines(1), style.Ellipsis("…")).Tooltip(p.PublicKey)
				}, func() {
					ui.Button(locales.RemoteReject()).Key("r").Disabled(page.busy).OnClick(func() {
						a.remoteDo(func(srv *rex.Client) error { return srv.RejectPairing(p.PublicKey) }, nil)
					})
					ui.PrimaryButton(locales.RemoteApprove()).Key("a").Disabled(page.busy).OnClick(func() {
						a.remoteDo(func(srv *rex.Client) error { return srv.ApprovePairing(p.PublicKey) }, nil)
					})
				})
			})
		}
		for _, p := range st.PendingByAddress {
			a.pendingByAddress(k, p, len(st.PendingByAddress) > 1)
		}
		if !on {
			return
		}
		groupRow(k, nil).Children(func() {
			ui.Row().Style(style.Gap(8), style.Align(style.Center)).Children(func() {
				// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
				if !st.Enabled {
					// TODO(mygo 1.0): .TextColor(k.textFaint) became a field of a ui.Style made once, as the view runs once: if it changes, give Style a function, .Style(func() ui.Style { return ui.Style{…} }), reading signals
					ui.Text(locales.RemotePairTurnOn()).Style(style.FontSize(fontBody), style.TextColor(k.textFaint), style.Grow(1), style.MinWidth(0))
				} else {
					ui.Spacer()
				}
				// Rex Go QR is the primary pairing entry when listening;
				// Pair New Device… stays beside it for desktop/IP pairing.
				// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
				if st.Enabled && !st.Pairing.Open {
					if st.Running {
						ui.Button(locales.RemotePairNew()).Key("pair-start").Disabled(page.busy).OnClick(func() {
							a.remoteDo((*rex.Client).StartPairing, nil)
						})
					} else {
						ui.PrimaryButton(locales.RemotePairNew()).Key("pair-start").Disabled(page.busy).OnClick(func() {
							a.remoteDo((*rex.Client).StartPairing, nil)
						})
					}
				}
				if st.Running {
					ui.PrimaryButton(locales.RemoteRexGoQR()).Key("rexgo-qr").Disabled(page.busy).OnClick(func() {
						a.openRexGoQR()
					})
				}
			})
		})
	})
}

// remoteClients is the rows of the clients allowed, each with its name and
// key, when it was last seen, Copy and Remove.
func (a *App) remoteClients(k *colors, st rex.RemoteStatus) {
	c := ui.Current()
	page := &remoteUI
	// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
	if len(st.Allowed) == 0 {
		groupRow(k, nil).Children(func() {
			// TODO(mygo 1.0): .TextColor(k.textFaint) became a field of a ui.Style made once, as the view runs once: if it changes, give Style a function, .Style(func() ui.Style { return ui.Style{…} }), reading signals
			ui.Text(locales.RemoteNoClients()).Style(style.FontSize(fontBody), style.TextColor(k.textFaint))
		})
	}
	// TODO(mygo 1.0): this loop runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
	for _, client := range st.Allowed {
		row := groupRow(k, "client:"+client.PublicKey)
		if !st.Enabled {
			dimmed(row, 0.5)
		}
		row.Children(func() {
			tileLine(k, "laptop", client.Name, func() {
				// TODO(mygo 1.0): .Font(monoFamily()) became a field of a ui.Style made once, as the view runs once: if it changes, give Style a function, .Style(func() ui.Style { return ui.Style{…} }), reading signals
				// TODO(mygo 1.0): .TextColor(k.textFaint) became a field of a ui.Style made once, as the view runs once: if it changes, give Style a function, .Style(func() ui.Style { return ui.Style{…} }), reading signals
				ui.Text(shortKey(client.PublicKey)).Style(style.Font(monoFamily()), style.FontSize(fontFootnote), style.TextColor(k.textFaint), style.MaxLines(1)).
					Tooltip(client.PublicKey)
				if !client.LastSeen.IsZero() {
					when, _ := ago(client.LastSeen, c.Now())
					// TODO(mygo 1.0): .TextColor(k.textFaint) became a field of a ui.Style made once, as the view runs once: if it changes, give Style a function, .Style(func() ui.Style { return ui.Style{…} }), reading signals
					ui.Text(locales.RemoteLastSeen(when)).Style(style.FontSize(fontFootnote), style.TextColor(k.textFaint), style.MaxLines(1))
				}
			}, func() {
				// TODO(mygo 1.0): iconButton no longer takes a context: give the key to the element it makes with .Key
				iconButton(k, "copy", locales.RemoteCopyKey(), 26, 15).Tooltip(locales.RemoteCopyKeyTip()).OnClick(func() {
					copyText(client.PublicKey, client.PublicKey)
				})
				ui.Button(locales.RemoteRevoke()).Key("r").Disabled(page.busy).OnClick(func() {
					a.remoteDo(func(srv *rex.Client) error { return srv.RevokeRemote(client.PublicKey) }, nil)
				})
			})
		})
	}
}

// pendingByAddress is a request made by address: its code, large, to
// compare with the one the device shows, its name and where it came from,
// and Reject and Approve, which is no default button. With several
// waiting, none can be approved: the server refuses it too.
func (a *App) pendingByAddress(k *colors, p rex.RemoteAddrPending, many bool) {
	page := &remoteUI
	groupRow(k, "pending-addr:"+p.Code).Style(style.Gap(8)).Children(func() {
		tileLine(k, "laptop", p.Name, func() {
			// TODO(mygo 1.0): .Font(monoFamily()) became a field of a ui.Style made once, as the view runs once: if it changes, give Style a function, .Style(func() ui.Style { return ui.Style{…} }), reading signals
			// TODO(mygo 1.0): .TextColor(k.textMuted) became a field of a ui.Style made once, as the view runs once: if it changes, give Style a function, .Style(func() ui.Style { return ui.Style{…} }), reading signals
			ui.Text(locales.RemotePairAddrFrom(p.Source)).Style(style.Font(monoFamily()), style.FontSize(fontFootnote), style.TextColor(k.textMuted), style.MaxLines(1), style.Ellipsis("…"))
		}, func() {
			ui.Button(locales.RemoteReject()).Key("r").Disabled(page.busy).OnClick(func() {
				a.remoteDo(func(srv *rex.Client) error { return srv.RejectPairingCode(p.Code) }, nil)
			})
			ui.Button(locales.RemoteApprove()).Key("a").Disabled(page.busy || many).OnClick(func() {
				a.remoteDo(func(srv *rex.Client) error { return srv.ApprovePairingCode(p.Code) }, nil)
			})
		})
		// TODO(mygo 1.0): .Font(monoFamily()) became a field of a ui.Style made once, as the view runs once: if it changes, give Style a function, .Style(func() ui.Style { return ui.Style{…} }), reading signals
		// TODO(mygo 1.0): .TextColor(k.text) became a field of a ui.Style made once, as the view runs once: if it changes, give Style a function, .Style(func() ui.Style { return ui.Style{…} }), reading signals
		ui.Text(p.Code).Style(style.Font(monoFamily()), style.FontSize(fontCode), style.FontWeight(700), style.TextColor(k.text)).Label(p.Code)
		if many {
			rowHint(k, locales.RemotePairAddrMany())
		} else {
			rowHint(k, locales.RemotePairAddrCompare())
		}
	})
}

// addByKey is the row that allows a client by its key: its name and key,
// Add, and Cancel, which hides it.
func (a *App) addByKey(k *colors, st rex.RemoteStatus) {
	page := &remoteUI
	groupRow(k, nil).Style(style.Gap(8)).Children(func() {
		// TODO(mygo 1.0): .TextColor(k.text) became a field of a ui.Style made once, as the view runs once: if it changes, give Style a function, .Style(func() ui.Style { return ui.Style{…} }), reading signals
		ui.Text(locales.RemoteAddByKey()).Style(style.FontSize(fontBody), style.FontWeight(500), style.TextColor(k.text))
		ui.Row().Style(style.Gap(8), style.Align(style.Center)).Children(func() {
			clearAddErr := func() {
				page.addErr = false
				settingsInvalidate()
			}
			settingsTextField(k, &page.name, fieldRegular, clearAddErr).Placeholder(locales.RemoteNamePlaceholder()).Label(locales.RemoteNameLabel()).Style(style.Width(150), style.NoShrink(true))
			settingsTextField(k, &page.key, fieldRegular, clearAddErr).Placeholder("nodekey:…").Label(locales.RemoteKeyLabel()).Style(style.Grow(1), style.MinWidth(0))
			ui.Button(locales.RemoteCancel()).Key("add-cancel").OnClick(func() {
				page.addingKey, page.addErr = false, false
				settingsInvalidate()
			})
			ui.Button(locales.RemoteAdd()).Disabled(page.busy).OnClick(func() {
				if page.addErr = validateNewClient(page.name, page.key, st.Allowed) != ""; !page.addErr {
					name, pub := strings.TrimSpace(page.name), strings.TrimSpace(page.key)
					a.remoteDo(func(srv *rex.Client) error { return srv.AllowRemote(name, pub) },
						func() {
							page.name, page.key = "", ""
							settingsInvalidate()
						})
				} else {
					settingsInvalidate()
				}
			})
		})
		if page.addErr {
			rowError(k, validateNewClient(page.name, page.key, st.Allowed))
		}
	})
}

// remoteDetails is the last group, as Rex's Show Details: opened, Tailscale,
// Reachable at, the relay, what the clients share, adding a device by its
// key, this machine's address, while the server listens, and its key, which
// a device to pair with asks for. Closing it hides the address. Off, it
// stays: the key and the relay serve the other way, this machine
// connecting to hosts.
func (a *App) remoteDetails(k *colors, st rex.RemoteStatus) {
	page := &remoteUI
	label := locales.RemoteShowDetails()
	if page.details {
		label = locales.RemoteHideDetails()
	}
	row := groupRow(k, "details").Style(style.Cursor(style.CursorPointer)).Role(ui.RoleDisclosure).Expanded(page.details).Label(label)
	row.OnClick(func() {
		page.details = !page.details
		page.reveal, page.confirm, page.st.Address, page.st.ReachableAddress = false, false, "", ""
		page.revealDirect = false
		settingsInvalidate()
	})
	row.Children(func() {
		ui.Row().Style(style.Gap(6), style.Align(style.Center)).Children(func() {
			ui.Text(label).Style(style.FontSize(fontBody), style.FontWeight(500), style.TextColor(k.accent))
			chevron := glyphIcon("chevron-down", 11, k.accent).Style(style.NoShrink(true))
			turn := float32(-90)
			if page.details {
				turn = 0
			}
			chevron.Style(style.Rotate(animated(chevron, "fold", turn)))
		})
	})
	if !page.details {
		return
	}
	if st.Running {
		a.remoteAddress(k, false)
		if st.ReachableAt != "" && st.ReachableError == "" {
			a.remoteAddress(k, true)
		}
	}
	if st.Enabled {
		a.remoteHostKey(k, st)
	}
	if st.Tailnet != nil {
		tailnet := st.Tailnet.Enabled
		note := locales.TailnetModeNote()
		if st.Tailnet.Side == rex.TailnetBuiltin {
			note = locales.TailnetModeNoteBuiltin()
		}
		remoteSwitch(k, "system-tailscale", locales.TailnetMode(), note, &tailnet, page.unreachable || page.busy, func() {
			a.remoteDo(func(srv *rex.Client) error { return srv.SetTailnet(tailnet) }, nil)
			settingsInvalidate()
		})
		a.remoteTailnet(k, st.Tailnet)
	}
	a.remoteControlServer(k)
	if st.Enabled {
		a.remoteReachable(k, st)
	}
	a.remoteRelay(k)
	// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
	if remoteServes(st) {
		if page.addingKey {
			a.addByKey(k, st)
		} else {
			groupRow(k, nil).Children(func() {
				rowLine(k, locales.RemoteAddByKey(), func() {
					ui.Button(locales.RemoteAddByKeyAsk()).Key("add-key").OnClick(func() {
						page.addingKey = true
						settingsInvalidate()
					})
				})
			})
		}
	}
	groupRow(k, nil).Children(func() {
		ui.Row().Style(style.Gap(16), style.Align(style.Center)).Children(func() {
			ui.Column().Style(style.Grow(1), style.MinWidth(0), style.Gap(2)).Children(func() {
				// TODO(mygo 1.0): .TextColor(k.text) became a field of a ui.Style made once, as the view runs once: if it changes, give Style a function, .Style(func() ui.Style { return ui.Style{…} }), reading signals
				ui.Text(locales.RemoteMyKey()).Style(style.FontSize(fontBody), style.FontWeight(500), style.TextColor(k.text))
				// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
				if page.myKey == "" {
					// TODO(mygo 1.0): .TextColor(k.textFaint) became a field of a ui.Style made once, as the view runs once: if it changes, give Style a function, .Style(func() ui.Style { return ui.Style{…} }), reading signals
					ui.Text(locales.RemoteNoKey()).Style(style.FontSize(fontFootnote), style.TextColor(k.textFaint))
					return
				}
				// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
				if fp := rex.Fingerprint(page.myKey); fp != "" {
					// TODO(mygo 1.0): .Font(monoFamily()) became a field of a ui.Style made once, as the view runs once: if it changes, give Style a function, .Style(func() ui.Style { return ui.Style{…} }), reading signals
					// TODO(mygo 1.0): .TextColor(k.textMuted) became a field of a ui.Style made once, as the view runs once: if it changes, give Style a function, .Style(func() ui.Style { return ui.Style{…} }), reading signals
					ui.Text(locales.RemoteFingerprint(fp)).Style(style.Font(monoFamily()), style.FontSize(fontSubhead), style.TextColor(k.textMuted))
				}
				// TODO(mygo 1.0): .Font(monoFamily()) became a field of a ui.Style made once, as the view runs once: if it changes, give Style a function, .Style(func() ui.Style { return ui.Style{…} }), reading signals
				// TODO(mygo 1.0): .TextColor(k.textFaint) became a field of a ui.Style made once, as the view runs once: if it changes, give Style a function, .Style(func() ui.Style { return ui.Style{…} }), reading signals
				ui.Text(page.myKey).Style(style.Font(monoFamily()), style.FontSize(fontCaption), style.TextColor(k.textFaint), style.LineHeight(1.4)).Selectable()
			})
			ui.Row().Style(style.Gap(8), style.NoShrink(true)).Children(func() {
				// Rex pairs by this machine's QR code; until an address
				// serves it, the way to set it up is the local network's
				// listener, in the Local API group above.
				if tailnet, lan := localRexPairs(); tailnet != "" || lan != "" {
					ui.Button(locales.HostsRexQR()).Key("local-rex-qr").OnClick(func() {
						a.openLocalPairQR()
						settingsInvalidate()
					})
				} else {
					ui.Button(locales.HostsSetUpRex()).Key("setup-rex").OnClick(func() {
						remoteUI.focusLAN = true
						settingsInvalidate()
					})
				}
				ui.Button(copyLabel("mine")).Key("copy-mine").Disabled(page.myKey == "").OnClick(func() {
					copyText("mine", page.myKey)
				})
			})
		})
		rowHint(k, locales.RemoteMyKeyNote())
	})
}

// remoteAddress is the address row, or with direct the second address's,
// for devices that dial this machine directly: the address, hidden until
// shown, and the buttons to show, copy and regenerate it (the second one
// changes with the first, so it has no Regenerate).
func (a *App) remoteAddress(k *colors, direct bool) {
	page := &remoteUI
	title, note, addr, copyKey := locales.RemoteAddress(), locales.RemoteAddressNote(), &page.st.Address, "addr"
	reveal := &page.reveal // each address is shown by its own button
	if direct {
		title, note, addr, copyKey = locales.RemoteDirectAddress(), locales.RemoteDirectAddressNote(), &page.st.ReachableAddress, "direct"
		reveal = &page.revealDirect
	}
	asking := page.confirm && !direct // Regenerate asks to be sure
	groupRow(k, copyKey).Style(style.Gap(8)).Children(func() {
		shown := maskedAddress
		if *reveal && *addr != "" {
			shown = *addr
		}
		ui.Row().Style(style.Gap(16), style.Align(style.Center)).Children(func() {
			ui.Column().Style(style.Grow(1), style.MinWidth(0), style.Gap(2)).Children(func() {
				// TODO(mygo 1.0): .TextColor(k.text) became a field of a ui.Style made once, as the view runs once: if it changes, give Style a function, .Style(func() ui.Style { return ui.Style{…} }), reading signals
				ui.Text(title).Style(style.FontSize(fontBody), style.FontWeight(500), style.TextColor(k.text))
				// TODO(mygo 1.0): .Font(monoFamily()) became a field of a ui.Style made once, as the view runs once: if it changes, give Style a function, .Style(func() ui.Style { return ui.Style{…} }), reading signals
				// TODO(mygo 1.0): .TextColor(k.textMuted) became a field of a ui.Style made once, as the view runs once: if it changes, give Style a function, .Style(func() ui.Style { return ui.Style{…} }), reading signals
				ui.Text(shown).Style(style.Font(monoFamily()), style.FontSize(fontSubhead), style.TextColor(k.textMuted), style.LineHeight(1.4))
			})
			if asking {
				return
			}
			ui.Row().Style(style.Gap(8), style.Align(style.Center), style.NoShrink(true)).Children(func() {
				if *reveal {
					ui.Button(locales.RemoteHide()).Key("hide-" + copyKey).OnClick(func() {
						*reveal, *addr = false, ""
						settingsInvalidate()
					})
				} else {
					ui.Button(locales.RemoteShow()).Key("show-" + copyKey).OnClick(func() {
						*reveal = true
						a.fetchRemote()
						settingsInvalidate()
					})
				}
				ui.Button(copyLabel(copyKey)).Key("copy-" + copyKey).OnClick(func() {
					a.copyAddress(direct)
				})
				if !direct {
					ui.Button(locales.RemoteRegenerateAsk()).OnClick(func() {
						page.confirm = true
						settingsInvalidate()
					})
				}
			})
		})
		if !asking {
			rowHint(k, note)
			return
		}
		// TODO(mygo 1.0): .TextColor(k.text) became a field of a ui.Style made once, as the view runs once: if it changes, give Style a function, .Style(func() ui.Style { return ui.Style{…} }), reading signals
		ui.Text(locales.RemoteRegenerateNote()).
			Style(style.FontSize(fontSubhead), style.TextColor(k.text), style.LineHeight(1.4), style.MaxWidth(settingsHintW))
		ui.Row().Style(style.Gap(8), style.Align(style.Center)).Children(func() {
			// TODO(mygo 1.0): this handler changes page.confirm, page.reveal, page.st.Address, page.st.ReachableAddress, page.revealDirect, which the view now reads once: keep it in a signal (ui.NewSignal) and give the elements showing it the signal or a function
			ui.Button(locales.RemoteRegenerate()).Disabled(page.busy).OnClick(func() {
				page.confirm, page.reveal, page.st.Address, page.st.ReachableAddress = false, false, "", ""
				page.revealDirect = false
				a.remoteDo((*rex.Client).RegenerateRemote, nil)
			})
			ui.Button(locales.RemoteCancel()).OnClick(func() {
				page.confirm = false
				settingsInvalidate()
			})
		})
	})
}

// remoteHostKey is the host key row, beside the address in the details:
// the node public key of this machine's remote access, which the relay's
// operator lets it on by (docs/NET-004-public-relay.md). It copies, as
// This machine's key does.
func (a *App) remoteHostKey(k *colors, st rex.RemoteStatus) {
	groupRow(k, "hostkey").Children(func() {
		ui.Row().Style(style.Gap(16), style.Align(style.Center)).Children(func() {
			ui.Column().Style(style.Grow(1), style.MinWidth(0), style.Gap(2)).Children(func() {
				// TODO(mygo 1.0): .TextColor(k.text) became a field of a ui.Style made once, as the view runs once: if it changes, give Style a function, .Style(func() ui.Style { return ui.Style{…} }), reading signals
				ui.Text(locales.RemoteHostKey()).Style(style.FontSize(fontBody), style.FontWeight(500), style.TextColor(k.text))
				// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
				if st.PublicKey == "" {
					// TODO(mygo 1.0): .TextColor(k.textFaint) became a field of a ui.Style made once, as the view runs once: if it changes, give Style a function, .Style(func() ui.Style { return ui.Style{…} }), reading signals
					ui.Text(locales.RemoteNoKey()).Style(style.FontSize(fontFootnote), style.TextColor(k.textFaint))
					return
				}
				// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
				if fp := rex.Fingerprint(st.PublicKey); fp != "" {
					// TODO(mygo 1.0): .Font(monoFamily()) became a field of a ui.Style made once, as the view runs once: if it changes, give Style a function, .Style(func() ui.Style { return ui.Style{…} }), reading signals
					// TODO(mygo 1.0): .TextColor(k.textMuted) became a field of a ui.Style made once, as the view runs once: if it changes, give Style a function, .Style(func() ui.Style { return ui.Style{…} }), reading signals
					ui.Text(locales.RemoteFingerprint(fp)).Style(style.Font(monoFamily()), style.FontSize(fontSubhead), style.TextColor(k.textMuted))
				}
				// TODO(mygo 1.0): .Font(monoFamily()) became a field of a ui.Style made once, as the view runs once: if it changes, give Style a function, .Style(func() ui.Style { return ui.Style{…} }), reading signals
				// TODO(mygo 1.0): .TextColor(k.textFaint) became a field of a ui.Style made once, as the view runs once: if it changes, give Style a function, .Style(func() ui.Style { return ui.Style{…} }), reading signals
				ui.Text(st.PublicKey).Style(style.Font(monoFamily()), style.FontSize(fontCaption), style.TextColor(k.textFaint), style.LineHeight(1.4)).Selectable()
			})
			ui.Row().Style(style.Gap(8), style.NoShrink(true)).Children(func() {
				ui.Button(copyLabel("host")).Key("copy-host").Disabled(st.PublicKey == "").OnClick(func() {
					copyText("host", st.PublicKey)
				})
			})
		})
		rowHint(k, locales.RemoteHostKeyNote())
	})
}

// remoteRelay is the relay row: the DERP relay the address names,
// tailcat's unless one of one's own is saved.
func (a *App) remoteRelay(k *colors) {
	page := &remoteUI
	groupRow(k, nil).Children(func() {
		rowLine(k, locales.RemoteRelay(), func() {
			settingsTextField(k, &page.relay, fieldRegular, func() {
				page.relayEdited, page.relayErr = true, ""
				settingsInvalidate()
			}).Placeholder(locales.RemoteRelayPlaceholder()).
				Label(locales.RemoteRelay()).Style(style.Font(monoFamily()), style.Width(220))
			ui.Button(locales.RemoteLanSave()).Key("relay-save").Disabled(!page.relayEdited || page.busy).OnClick(func() {
				relay, err := rex.NormalizeRelay(page.relay)
				if err != nil {
					page.relayErr = locales.RemoteRelayInvalid()
					settingsInvalidate()
					return
				}
				a.saveRelay(relay)
				settingsInvalidate()
			})
		})
		if page.relayErr != "" {
			rowError(k, page.relayErr)
		}
		rowHint(k, locales.RemoteRelayNote())
	})
}

// saveRelay sets the server's relay, saying under the field what went
// wrong, as the field keeps what was typed.
func (a *App) saveRelay(relay string) {
	page := &remoteUI
	if page.busy {
		return
	}
	page.busy, page.relayErr = true, ""
	started := a.remoteAsk(func(srv *rex.Client) func() {
		err := srv.SetRelay(relay)
		return func() {
			page.busy = false
			if err != nil {
				page.relayErr = serverMessage(err)
			} else {
				page.relay, page.relayEdited = relay, false
			}
			a.fetchRemote()
		}
	})
	if !started {
		page.busy, page.relayErr = false, locales.RemoteNotConnected()
	}
}
