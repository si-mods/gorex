package main

import (
	"context"
	"errors"
	"net/netip"
	"os"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"gorex/internal/rex"
	"gorex/locales"
)

// The Remote Hosts page of the settings window: the hosts this machine
// connects to, their state, and the sheet that adds one, pairing this
// machine with it when the host does not allow it yet.

// hostsUI is the page's state; the main thread owns it.
var hostsUI struct {
	adding bool // the sheet shows
	// mode selects Address (0) or structured SSH fields (1) in the Add Host sheet.
	mode int
	// The sheet's fields. The address is a secret: its field hides it,
	// and it is forgotten once the host is saved or the sheet closes.
	address, name, pairAs string
	// Structured SSH fields when mode == addModeSSH.
	sshHost, sshPort, sshUser, sshSocket string
	sshAliases                           []rex.SSHConfigHost // concrete Host aliases from ~/.ssh/config
	sshSubmitted                         bool                // Add was clicked in SSH mode
	refocus                              bool                // move keyboard focus back to the primary field
	formErr                              func() string       // what is wrong, said when drawn
	note                                 func() string       // why the host is not reached while it is asked to approve
	stage                                addStage
	fingerprint                          string             // this machine's, while the host is asked to approve it
	code                                 string             // the pairing code of an IP address, to compare with the host's
	codeAnswer                           func(match bool)   // the user's word on the code, while it shows
	cancel                               context.CancelFunc // stops the attempt under way
	removing                             string             // the id of the host Remove asks about
	renaming                             string             // the id of the host whose alias is edited
	alias                                string             // the alias as it is typed
	aliasFocus                           bool               // the alias field had the focus
	aliasTaken                           string             // the alias refused, another host's
}

type addStage int

const (
	addModeAddress = 0
	addModeSSH     = 1
)

const (
	addForm       addStage = iota // the fields
	addConnecting                 // trying the address
	addWaiting                    // the host's user is asked to approve
	addCode                       // pairing by IP address: the code to compare
	addApproving                  // pairing by IP address: the codes match, the host's user approves
)

// addrPairing is a pairing by IP address under way, as rex.AddressPairing.
type addrPairing interface {
	Confirm(ctx context.Context) ([]string, error)
	Mismatch() error
	Close() error
}

// pairByAddress starts pairing with the machine at an IP address, and
// returns the code both sides show; tests replace it.
var pairByAddress = func(ctx context.Context, addr, name string) (string, addrPairing, error) {
	p, err := rex.PairByAddress(ctx, addr, name)
	if err != nil {
		return "", nil, err
	}
	return p.Code, p, nil
}

// isIPAddress is that s is an IP address, with a port or not: a host to
// pair with by its code, in place of a pasted tailcat address.
func isIPAddress(s string) bool {
	s = strings.TrimSpace(s)
	if _, err := netip.ParseAddr(s); err == nil {
		return true
	}
	_, err := netip.ParseAddrPort(s)
	return err == nil
}

// pairPoll is how often the sheet tries again while the host is asked to
// approve this machine.
var pairPoll = 3 * time.Second

// localName names this machine for the hosts it pairs with: its name, as
// the server tells it.
func (a *App) localName() string {
	if n := a.hello.Host.Name; n != "" {
		return n
	}
	n, _ := os.Hostname()
	return strings.TrimSuffix(n, ".local")
}

// openSettingsAt opens the settings window at a section.
func (a *App) openSettingsAt(id string) {
	a.openSettings()
	a.showSection(id)
	if w := settingsUI.win; w != nil {
		w.Update(func() {})
	}
}

// scanSSHConfigHosts reads concrete Host aliases from ~/.ssh/config; tests
// replace it.
var scanSSHConfigHosts = rex.ScanSSHConfigHosts

// openAddHost opens the sheet that adds a host, its fields empty, and the
// hosts the tailnet shows.
func (a *App) openAddHost() {
	cancelAddHost()
	page := &hostsUI
	page.adding, page.mode = true, addModeAddress
	page.address, page.name, page.pairAs = "", "", a.localName()
	page.sshHost, page.sshPort, page.sshUser, page.sshSocket, page.sshSubmitted = "", "", "", "", false
	page.sshAliases = scanSSHConfigHosts()
	page.refocus = false
	page.formErr, page.fingerprint = nil, ""
	a.refreshTailnetFound()
	settingsInvalidate()
}

// refreshTailnetFound reads the hosts the tailnet shows now, as the sheet
// opens, rather than as the window's poll of the server comes around.
func (a *App) refreshTailnetFound() {
	c := a.client
	if c == nil {
		return
	}
	update := a.settingsUpdate()
	go func() {
		s, err := c.RemoteStatus()
		if err != nil || s.Tailnet == nil {
			return
		}
		update(func() { a.reconcileTailnet(s.Tailnet) })
	}()
}

// cancelAddHost stops an attempt under way and goes back to the fields.
func cancelAddHost() {
	page := &hostsUI
	if page.cancel != nil {
		page.cancel()
		page.cancel = nil
	}
	page.stage, page.fingerprint, page.note = addForm, "", nil
	page.code, page.codeAnswer = "", nil
}

// closeAddHost closes the sheet, forgetting the address.
func closeAddHost() {
	cancelAddHost()
	page := &hostsUI
	page.adding, page.mode, page.address, page.name, page.formErr = false, addModeAddress, "", "", nil
	page.sshHost, page.sshPort, page.sshUser, page.sshSocket, page.sshSubmitted, page.refocus = "", "", "", "", false, false
	page.sshAliases = nil
	settingsInvalidate()
}

// addHostDefaultName returns the suggested host name derived from the entered
// SSH target (user@host or host), or "" when none applies.
func addHostDefaultName() string {
	page := &hostsUI
	if page.mode == addModeSSH {
		if addr, err := rex.BuildSSHAddress(page.sshUser, page.sshHost, page.sshPort, page.sshSocket); err == nil {
			return addr.Target()
		}
		if h, err := rex.ValidateSSHHost(page.sshHost); err == nil {
			if u, err := rex.ValidateSSHUser(page.sshUser); err == nil && u != "" {
				return u + "@" + h
			}
			return h
		}
		return ""
	}
	if rex.IsSSHAddress(page.address) {
		if addr, err := rex.ParseSSHAddress(page.address); err == nil {
			return addr.Target()
		}
	}
	return ""
}

// sshHostSubtitle formats an ssh:// host's display target (without exposing
// non-SSH secret addresses).
func sshHostSubtitle(address string) string {
	if !rex.IsSSHAddress(address) {
		return ""
	}
	addr, err := rex.ParseSSHAddress(address)
	if err != nil {
		return ""
	}
	return addr.Canonical()
}

// sshHostError returns the inline validation message for the Hostname field.
func sshHostError() string {
	page := &hostsUI
	if strings.TrimSpace(page.sshHost) == "" {
		if page.sshSubmitted {
			return locales.HostsSSHHostRequired()
		}
		return ""
	}
	if _, err := rex.ValidateSSHHost(page.sshHost); err != nil {
		return locales.HostsSSHHostInvalid()
	}
	return ""
}

// sshPortError returns the inline validation message for the Port field.
func sshPortError() string {
	if _, err := rex.ValidateSSHPort(hostsUI.sshPort); err != nil {
		return locales.HostsSSHPortInvalid()
	}
	return ""
}

// sshUserError returns the inline validation message for the Username field.
func sshUserError() string {
	if _, err := rex.ValidateSSHUser(hostsUI.sshUser); err != nil {
		return locales.HostsSSHUserInvalid()
	}
	return ""
}

// sshSocketError returns the inline validation message for the Socket field.
func sshSocketError() string {
	if _, err := rex.ValidateSSHSocket(hostsUI.sshSocket); err != nil {
		return locales.HostsSSHSocketInvalid()
	}
	return ""
}

// splitPastedSSHURL populates the structured SSH fields if the user pasted an
// ssh:// URL into the Hostname input.
func splitPastedSSHURL() {
	page := &hostsUI
	if !rex.IsSSHAddress(page.sshHost) {
		return
	}
	parsed, err := rex.ParseSSHAddress(page.sshHost)
	if err != nil {
		return
	}
	page.sshHost = parsed.Host
	if parsed.Port > 0 {
		page.sshPort = strconv.Itoa(parsed.Port)
	} else {
		page.sshPort = ""
	}
	page.sshUser = parsed.User
	page.sshSocket = parsed.Socket
}

// validateHost returns what is wrong with a host to add, "" if nothing.
func validateHost(address, name, pairAs string, hosts []*hostConn) string {
	address, name = strings.TrimSpace(address), strings.TrimSpace(name)
	isSSH := rex.IsSSHAddress(address)
	if isSSH {
		parsed, err := rex.ParseSSHAddress(address)
		if err != nil {
			return locales.HostsBadSSHAddress()
		}
		address = parsed.Canonical()
		if name == "" {
			name = parsed.Target()
		}
	}
	switch {
	case name == "":
		return locales.HostsEnterName()
	case address == "":
		return locales.HostsEnterAddress()
	case isSSH:
	case !validAddress(address) && !isIPAddress(address):
		return locales.HostsBadAddress()
	case strings.TrimSpace(pairAs) == "":
		return locales.HostsEnterPairName()
	}
	for _, h := range hosts {
		if h.Address == address {
			return locales.HostsAlreadySaved()
		}
	}
	if nameTaken(name, nil, hosts) {
		return locales.HostsNameTaken()
	}
	return ""
}

// nameTaken tells whether a host of hosts but h goes by name, as its name
// or its alias.
func nameTaken(name string, h *hostConn, hosts []*hostConn) bool {
	return slices.ContainsFunc(hosts, func(o *hostConn) bool {
		return o != h && (strings.EqualFold(o.Name, name) || o.Alias != "" && strings.EqualFold(o.Alias, name))
	})
}

// submitHost checks the sheet's fields, and tries the host: it is saved
// once it answers, after this machine is paired with it if need be.
func (a *App) submitHost() {
	page := &hostsUI
	if page.stage != addForm {
		return
	}
	hosts := a.hosts
	var address, name, pairAs string
	if page.mode == addModeSSH {
		page.sshSubmitted = true
		addr, err := rex.BuildSSHAddress(page.sshUser, page.sshHost, page.sshPort, page.sshSocket)
		if err != nil {
			page.formErr = nil
			page.refocus = true
			return
		}
		address = addr.Canonical()
		name = strings.TrimSpace(page.name)
		if name == "" {
			name = addr.Target()
		}
	} else {
		address, name, pairAs = strings.TrimSpace(page.address), strings.TrimSpace(page.name), page.pairAs
		if rex.IsSSHAddress(address) {
			if parsed, err := rex.ParseSSHAddress(address); err == nil {
				address = parsed.Canonical()
				if name == "" {
					name = parsed.Target()
				}
			}
		}
	}
	if validateHost(address, name, pairAs, hosts) != "" {
		page.formErr = func() string { return validateHost(address, name, pairAs, hosts) }
		page.refocus = true
		return
	}
	s := savedHost{ID: newHostID(), Name: name, Address: address}
	ctx, cancel := context.WithCancel(context.Background())
	page.stage, page.cancel, page.formErr, page.note = addConnecting, cancel, nil, nil
	// The pairing is the settings window's: it goes on, and saves the host,
	// though the terminal window closes. Its reports apply while it is the
	// attempt under way.
	update := a.settingsUpdate()
	report := func(fn func()) {
		update(func() {
			if ctx.Err() == nil {
				fn()
			}
		})
	}
	if isIPAddress(address) {
		go a.pairHostByAddress(ctx, cancel, s, strings.TrimSpace(pairAs), update)
		return
	}
	go pairHost(ctx, s, strings.TrimSpace(pairAs), report, func() {
		page.cancel = nil
		cancel()
		closeAddHost()
		a.addHost(s)
	})
}

// pairHostByAddress pairs with the machine at an IP address: it shows the
// code, then, once the user says the codes match, waits for the machine's
// user to approve, and saves the host by the first address it returns. A
// "they differ", or any error, saves nothing and shows the message, which
// warns that the machine may have let in an unknown device. Canceling
// closes the request. update runs a change on the main thread.
func (a *App) pairHostByAddress(ctx context.Context, cancel context.CancelFunc, s savedHost, pairAs string, update func(func())) {
	page := &hostsUI
	// fail goes back to the fields with msg; on the main thread.
	fail := func(msg string) {
		if ctx.Err() != nil {
			return
		}
		cancel()
		page.stage, page.formErr, page.cancel, page.code, page.codeAnswer = addForm, func() string { return msg }, nil, "", nil
	}
	code, p, err := pairByAddress(ctx, s.Address, pairAs)
	if err != nil {
		update(func() { fail(serverMessage(err)) })
		return
	}
	context.AfterFunc(ctx, func() { p.Close() })
	update(func() {
		if ctx.Err() != nil {
			return
		}
		page.stage, page.code = addCode, code
		page.codeAnswer = func(match bool) {
			if !match {
				fail(serverMessage(p.Mismatch()))
				return
			}
			page.stage, page.codeAnswer = addApproving, nil
			go func() {
				addrs, err := p.Confirm(ctx)
				update(func() {
					if err == nil && len(addrs) == 0 {
						err = errors.New("rex: the machine sent no address")
					}
					switch {
					case ctx.Err() != nil:
					case err != nil:
						fail(serverMessage(err))
					case slices.ContainsFunc(a.hosts, func(h *hostConn) bool { return h.Address == addrs[0] }):
						fail(locales.HostsAlreadySaved())
					default:
						// shortcut: a host holds one address; the others wait for
						// hosts that hold several.
						s.Address = addrs[0]
						page.cancel = nil
						cancel()
						closeAddHost()
						a.addHost(s)
					}
				})
			}()
		}
	})
}

// settingsUpdate returns how the settings window's work changes the state:
// on the main thread, through the settings window, drawing the terminal
// window too when it is open. Call it on the main thread.
func (a *App) settingsUpdate() func(func()) {
	set := settingsUI.win
	return func(fn func()) {
		if set == nil {
			a.post(fn) // tests: no window
			return
		}
		set.Update(func() {
			fn()
			if w := a.win; w != nil {
				w.Update(func() {})
			}
		})
	}
}

// pairHost connects to a host to add: when it allows this machine, done
// runs; else it asks to pair, shows the fingerprint, and tries again while
// the request waits, until the host's user approves (done runs), rejects
// it or lets the window close (the sheet says so), or the attempt is
// canceled. A host not reached meanwhile is tried less often, and the
// sheet says why. report runs a change on the main thread.
func pairHost(ctx context.Context, s savedHost, pairAs string, report func(func()), done func()) {
	var logged failureLog
	fail := func(msg func() string) {
		logged.log(s.Name, msg)
		report(func() {
			hostsUI.stage, hostsUI.formErr, hostsUI.cancel, hostsUI.note = addForm, msg, nil, nil
		})
	}
	c, _, why, failed := connectHost(ctx, s.Address)
	switch {
	case c != nil:
		c.Close()
		report(done)
		return
	case ctx.Err() != nil:
		return
	case failed != failRefused && failed != failPending:
		// Only a host that refuses this machine is asked to pair.
		fail(why)
		return
	}
	c, err := dialHost(ctx, s.Address)
	if err != nil {
		fail(locales.HostsUnreachable)
		return
	}
	fp, err := c.RequestPairing(pairAs)
	c.Close()
	if err != nil {
		if strings.Contains(err.Error(), "not pairing") {
			name := s.Name
			fail(func() string { return locales.HostsNotPairing(name) })
			return
		}
		msg := serverMessage(errors.New(rex.Scrub(err.Error(), s.Address)))
		fail(func() string { return msg })
		return
	}
	report(func() { hostsUI.stage, hostsUI.fingerprint = addWaiting, fp })
	wait := pairPoll
	for {
		select {
		case <-ctx.Done():
			return
		case <-time.After(wait):
		}
		c, _, why, failed := connectHost(ctx, s.Address)
		switch {
		case c != nil:
			c.Close()
			report(done)
			return
		case ctx.Err() != nil:
			return
		case failed == failPending:
			wait = pairPoll
			logged.log(s.Name, nil)
			report(func() { hostsUI.note = nil })
		case failed == failRefused:
			// Rejected, or the window closed: a new request is the user's
			// to make.
			name := s.Name
			fail(func() string { return locales.HostsPairRejected(name) })
			return
		default:
			wait = min(wait*2, 30*time.Second)
			logged.log(s.Name, why)
			report(func() { hostsUI.note = why })
		}
	}
}

func (a *App) hostsSettings(k *colors) {
	page := &hostsUI
	settingsGroup(k, "", locales.HostsNote(), "", func() {
		// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		if len(a.hosts) == 0 {
			groupRow(k, nil).Children(func() {
				// TODO(mygo 1.0): .TextColor(k.textFaint) became a field of a ui.Style made once, as the view runs once: if it changes, give Style a function, .Style(func() ui.Style { return ui.Style{…} }), reading signals
				ui.Text(locales.HostsNone()).Style(style.FontSize(fontBody), style.TextColor(k.textFaint))
			})
		}
		for _, h := range a.hosts {
			a.hostRow(k, h)
		}
	})
	ui.Row().Children(func() {
		ui.Button(locales.HostsAdd()).OnClick(func() {
			a.openAddHost()
		})
	})
	a.sshAgentSettings(k)
	if page.adding {
		a.addHostSheet(k)
	}
}

// sshAgentSettings draws the global SSH agent forwarding switch and local
// agent socket override (for example 1Password or Secretive).
func (a *App) sshAgentSettings(k *colors) {
	settingsGroup(k, locales.HostsSSHAgentTitle(), locales.HostsSSHAgentNote(), "", func() {
		groupRow(k, "ssh-agent-global").Children(func() {
			on := prefs.SSHAgentForward
			ui.Row().Style(style.Gap(12), style.Align(style.Center)).Children(func() {
				// TODO(mygo 1.0): .TextColor(k.text) became a field of a ui.Style made once, as the view runs once: if it changes, give Style a function, .Style(func() ui.Style { return ui.Style{…} }), reading signals
				ui.Text(locales.HostsSSHAgentGlobal()).Style(style.FontSize(fontBody), style.FontWeight(500), style.TextColor(k.text), style.Grow(1))
				ui.Switch(boolSig(&on, func() {
					prefs.SSHAgentForward = on
					saveSettings()
					a.syncAllAgentForwards()
					settingsInvalidate()
				}), "").Key("ssh-agent-global-sw").Label(locales.HostsSSHAgentGlobal())
			})
		})
		if !prefs.SSHAgentForward {
			return
		}
		groupRow(k, "ssh-agent-socket").Style(style.Gap(8)).Children(func() {
			ui.Text(locales.HostsSSHAgentSocket()).Style(style.FontSize(fontSubhead), style.FontWeight(600), style.TextColor(k.textMuted))
			sock := prefs.SSHAgentSocket
			settingsTextField(k, &sock, fieldRegular, func() {
				prefs.SSHAgentSocket = sock
				saveSettings()
			}).Placeholder(locales.HostsSSHAgentSocketPlaceholder()).Label(locales.HostsSSHAgentSocket())
			presets := rex.KnownSSHAgentPresets()
			if len(presets) > 1 {
				ui.Row().Style(style.Gap(6)).Children(func() {
					for _, p := range presets {
						p := p
						ui.Button(p.Name).Key("preset-" + p.ID).OnClick(func() {
							prefs.SSHAgentSocket = p.Path
							saveSettings()
							settingsInvalidate()
						})
					}
				})
			}
		})
	})
}

// hostRow is a saved host: its icon, a menu that chooses it, its state,
// Retry while it is not connected, and Remove, which asks first.
func (a *App) hostRow(k *colors, h *hostConn) {
	page := &hostsUI
	label, detail, up := hostStatus(h)
	groupRow(k, h.ID).Style(style.Gap(8)).Children(func() {
		ui.Row().Style(style.Gap(10), style.Align(style.Center)).Children(func() {
			// Its icon is the menu that chooses it.
			// TODO(mygo 1.0): iconButton no longer takes a context: give the key to the element it makes with .Key
			iconButton(k, h.remoteGlyph(), locales.HostsIcon()+", "+h.label(), 28, 18).Style(style.NoShrink(true)).Tooltip(locales.HostsIcon()).
				Menu(func(m *ui.Menu) { a.hostIconMenu(m, h) })
			ui.Column().Style(style.Grow(1), style.MinWidth(0), style.Gap(2)).Children(func() {
				// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
				if page.renaming == h.ID {
					a.hostAliasField(k, h)
				} else {
					// TODO(mygo 1.0): .TextColor(k.text) became a field of a ui.Style made once, as the view runs once: if it changes, give Style a function, .Style(func() ui.Style { return ui.Style{…} }), reading signals
					ui.Text(h.label()).Style(style.FontSize(fontBody), style.FontWeight(600), style.TextColor(k.text), style.MaxLines(1), style.Ellipsis("…"))
				}
				ui.Row().Style(style.Gap(6), style.Align(style.Center)).Children(func() {
					// TODO(mygo 1.0): .Radius(k.capsule(7)) became a field of a ui.Style made once, as the view runs once: if it changes, give Style a function, .Style(func() ui.Style { return ui.Style{…} }), reading signals
					// TODO(mygo 1.0): .Background(hostDot(k, h)) became a field of a ui.Style made once, as the view runs once: if it changes, give Style a function, .Style(func() ui.Style { return ui.Style{…} }), reading signals
					ui.Box().Style(style.Width(7), style.Height(7), style.Radius(k.capsule(7)), style.Background(hostDot(k, h)), style.NoShrink(true))
					// TODO(mygo 1.0): .TextColor(k.textMuted) became a field of a ui.Style made once, as the view runs once: if it changes, give Style a function, .Style(func() ui.Style { return ui.Style{…} }), reading signals
					ui.Text(label).Style(style.FontSize(fontFootnote), style.FontWeight(500), style.TextColor(k.textMuted))
					// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
					if up && h.hello.Host.Model != "" {
						// TODO(mygo 1.0): .TextColor(k.textFaint) became a field of a ui.Style made once, as the view runs once: if it changes, give Style a function, .Style(func() ui.Style { return ui.Style{…} }), reading signals
						ui.Text(h.hello.Host.Model).Style(style.FontSize(fontFootnote), style.TextColor(k.textFaint), style.MaxLines(1), style.Ellipsis("…"), style.MinWidth(0))
					} else if sshSub := sshHostSubtitle(h.Address); sshSub != "" {
						// TODO(mygo 1.0): .TextColor(k.textFaint) became a field of a ui.Style made once, as the view runs once: if it changes, give Style a function, .Style(func() ui.Style { return ui.Style{…} }), reading signals
						ui.Text(sshSub).Style(style.Font(monoFamily()), style.FontSize(fontFootnote), style.TextColor(k.textFaint), style.MaxLines(1), style.Ellipsis("…"), style.MinWidth(0))
					}
				})
			})
			tailnet := rex.IsTailnetTarget(h.Address)
			if tailnet && up {
				ui.Button(locales.HostsRexQR()).Key("rex-qr").OnClick(func() {
					openHostPairQR(h)
					settingsInvalidate()
				})
			}
			if !up {
				ui.Button(locales.HostsRetry()).Key("retry").OnClick(func() {
					h.poke()
				})
			}
			// Another host's alias, being edited, is kept first, as
			// moving the focus away keeps it.
			ui.Button(locales.HostsRename()).Key("rename").Disabled(page.renaming == h.ID).OnClick(func() {
				if page.renaming == "" || a.commitHostRename() {
					page.renaming, page.alias = h.ID, h.label()
					settingsInvalidate()
				}
			})
			ui.Button(locales.HostsRemove()).Key("remove").Disabled(page.removing == h.ID).OnClick(func() {
				page.removing = h.ID
				settingsInvalidate()
			})
		})
		// Said until the alias is typed again.
		// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		if page.renaming == h.ID && page.aliasTaken != "" && page.alias == page.aliasTaken {
			// TODO(mygo 1.0): .TextColor(k.danger) became a field of a ui.Style made once, as the view runs once: if it changes, give Style a function, .Style(func() ui.Style { return ui.Style{…} }), reading signals
			ui.Text(locales.HostsNameTaken()).Style(style.FontSize(fontSubhead), style.TextColor(k.danger), style.LineHeight(1.3))
		}
		rowHint(k, detail)
		if up {
			// How the link runs goes under the state, once measured;
			// asking starts here, off the UI thread, while the row shows.
			a.hostDiag(k, h)
		}
		// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		if prefs.SSHAgentForward {
			ui.Row().Style(style.Gap(8), style.Align(style.Center)).Children(func() {
				fwd := h.ForwardAgent
				// TODO(mygo 1.0): .TextColor(k.textMuted) became a field of a ui.Style made once, as the view runs once: if it changes, give Style a function, .Style(func() ui.Style { return ui.Style{…} }), reading signals
				ui.Text(locales.HostsSSHAgentHostToggle()).Style(style.FontSize(fontSubhead), style.TextColor(k.textMuted), style.Grow(1))
				ui.Switch(boolSig(&fwd, func() {
					h.mu.Lock()
					h.ForwardAgent = fwd
					h.mu.Unlock()
					a.saveHosts()
					h.syncAgentForward(prefs.SSHAgentForward, func() string {
						return rex.ResolveSSHAgentSocket(prefs.SSHAgentSocket)
					}, h.update)
					settingsInvalidate()
				}), "").Key("fwd-agent").Label(locales.HostsSSHAgentHostToggle() + ", " + h.label())
			})
		}
		if page.removing != h.ID {
			return
		}
		// TODO(mygo 1.0): .Radius(k.radius(radiusM)) became a field of a ui.Style made once, as the view runs once: if it changes, give Style a function, .Style(func() ui.Style { return ui.Style{…} }), reading signals
		// TODO(mygo 1.0): .Background(k.hover) became a field of a ui.Style made once, as the view runs once: if it changes, give Style a function, .Style(func() ui.Style { return ui.Style{…} }), reading signals
		ui.Column().Style(style.Gap(8), style.Padding(8, 10), style.Radius(k.radius(radiusM)), style.Background(k.hover)).Children(func() {
			// TODO(mygo 1.0): .TextColor(k.text) became a field of a ui.Style made once, as the view runs once: if it changes, give Style a function, .Style(func() ui.Style { return ui.Style{…} }), reading signals
			ui.Text(locales.HostsRemoveAsk(h.label())).Style(style.FontSize(fontSubhead), style.TextColor(k.text), style.LineHeight(1.4))
			ui.Row().Style(style.Gap(8)).Children(func() {
				ui.Button(locales.HostsRemove()).Key("remove-yes").OnClick(func() {
					page.removing = ""
					a.removeHost(h)
					settingsInvalidate()
				})
				ui.Button(locales.RemoteCancel()).Key("remove-no").OnClick(func() {
					page.removing = ""
					settingsInvalidate()
				})
			})
		})
	})
}

// hostDiag draws how the link to a connected host runs: the transport
// as a tag, then the path it took and the link's numbers, each once
// measured. Asking starts here, off the UI thread, while the row shows.
// Call it on the main thread.
func (a *App) hostDiag(k *colors, h *hostConn) {
	a.refreshHostPath(h)
	tag := locales.HostsDiagTagTailcat()
	var segs []string
	switch {
	case rex.IsSSHAddress(h.Address):
		tag = locales.HostsDiagTagSSH()
		if sub := sshHostSubtitle(h.Address); sub != "" {
			segs = append(segs, sub)
		}
	case rex.IsTailnetTarget(h.Address):
		tag = locales.HostsDiagTagTailnet()
	case h.path != nil:
		if s := hostPathLine(h.path); s != "" {
			segs = append(segs, s)
		}
	}
	if h.connectMs > 0 {
		segs = append(segs, locales.HostsDiagConnect(h.connectMs))
	}
	if h.pingMs >= 0 {
		segs = append(segs, locales.HostsDiagPing(h.pingMs))
	}
	if h.agentActive() {
		segs = append(segs, locales.HostsSSHAgentActive())
	}
	ui.Row().Style(style.Gap(8), style.Align(style.Center)).Children(func() {
		// TODO(mygo 1.0): .Radius(k.capsule(9)) became a field of a ui.Style made once, as the view runs once: if it changes, give Style a function, .Style(func() ui.Style { return ui.Style{…} }), reading signals
		// TODO(mygo 1.0): .Background(k.panelSel) became a field of a ui.Style made once, as the view runs once: if it changes, give Style a function, .Style(func() ui.Style { return ui.Style{…} }), reading signals
		ui.Box().Style(style.Radius(k.capsule(9)), style.Background(k.panelSel), style.Padding(2, 6)).Children(func() {
			// TODO(mygo 1.0): .TextColor(k.accent) became a field of a ui.Style made once, as the view runs once: if it changes, give Style a function, .Style(func() ui.Style { return ui.Style{…} }), reading signals
			ui.Text(tag).Style(style.FontSize(fontCaption), style.FontWeight(600), style.TextColor(k.accent))
		})
		// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		if len(segs) > 0 {
			// TODO(mygo 1.0): .TextColor(k.textFaint) became a field of a ui.Style made once, as the view runs once: if it changes, give Style a function, .Style(func() ui.Style { return ui.Style{…} }), reading signals
			ui.Text(strings.Join(segs, " · ")).Style(style.FontSize(fontFootnote), style.TextColor(k.textFaint), style.MaxLines(1), style.Ellipsis("…"))
		}
	})
}

// hostPathLine is the row's line of a measured link: the direct
// endpoint, or the relay the link goes through. A pong that names
// neither says nothing.
func hostPathLine(st *rex.TailcatStatus) string {
	switch {
	case st.Direct:
		return locales.HostsPathDirect(st.Endpoint)
	case st.Relay != "":
		return locales.HostsPathRelay(st.Relay)
	}
	return ""
}

// hostPathFresh is how long a host's measured link keeps; an older one,
// or none, is asked again while the row shows.
var hostPathFresh = 30 * time.Second

// hostDiagTimeout bounds a measure's asks, as tailcatStatus's own does.
const hostDiagTimeout = 8 * time.Second

// tailcatStatus asks the local server how the link to a host's address
// runs; tests replace it.
var tailcatStatus = func(srv *rex.Client, addr string) (rex.TailcatStatus, error) {
	return srv.TailcatStatus(addr)
}

// hostPing measures the control round trip to the host; tests replace it.
var hostPing = func(c *rex.Client, timeout time.Duration) (time.Duration, error) {
	return c.Ping(timeout)
}

// refreshHostPath asks the server how the link to h runs and pings its
// control connection, not while the last measure is fresh nor while an
// ask is under way; the answers land on the main thread. Call it on the
// main thread.
func (a *App) refreshHostPath(h *hostConn) { a.refreshHostPathEvery(h, hostPathFresh) }

// refreshHostPathEvery is refreshHostPath for a measure that keeps for
// fresh: the Developer Mode card asks for a shorter one than the host rows
// (docs/DSK-020-developer-mode.md).
func (a *App) refreshHostPathEvery(h *hostConn, fresh time.Duration) {
	srv := a.client
	if srv == nil || h.pathAsking || time.Since(h.pathAt) < fresh {
		return
	}
	h.pathAsking = true
	addr := h.Address
	cl := h.current()
	tailnet := rex.IsTailnetTarget(addr)
	isSSH := rex.IsSSHAddress(addr)
	update := a.settingsUpdate()
	go func() {
		var st *rex.TailcatStatus
		if !tailnet && !isSSH {
			if s, err := tailcatStatus(srv, addr); err == nil {
				st = &s
			}
		}
		ping := -1
		if cl != nil {
			if d, err := hostPing(cl, hostDiagTimeout); err == nil {
				ping = int(d.Milliseconds())
			}
		}
		update(func() {
			h.pathAsking = false
			// Asked, answered or not: another comes once this is stale.
			h.pathAt = time.Now()
			if h.current() != cl {
				return // the answer is of a connection gone since
			}
			if st != nil {
				h.path = st
			}
			if ping >= 0 {
				h.pingMs = ping
			}
		})
	}()
}

// hostAliasField edits the name h shows by here, as tabs are renamed:
// Enter or moving the focus away keeps it, Escape goes back, and an empty
// alias, or the host's own name, shows that name again. An alias another
// host goes by keeps the field open, and says so.
func (a *App) hostAliasField(k *colors, h *hostConn) {
	page := &hostsUI
	in := textField(k, &page.alias, fieldCompact)
	in.Placeholder(h.Name).Style(style.Width(style.Percent(100))).AutoFocus()
	renameKeys(in, page.alias, &page.aliasFocus, func(keep bool) {
		if keep {
			a.commitHostRename()
		} else {
			closeHostRename()
		}
		settingsInvalidate()
	})
}

// commitHostRename keeps the alias being edited, and closes its field;
// one another host goes by keeps the field open, and is false.
func (a *App) commitHostRename() bool {
	page := &hostsUI
	if h := a.hostByID(page.renaming); h != nil && !a.setHostAlias(h, page.alias) {
		page.aliasTaken, page.aliasFocus = page.alias, false
		return false
	}
	closeHostRename()
	return true
}

// closeHostRename closes the alias field, keeping nothing of it.
func closeHostRename() {
	page := &hostsUI
	page.renaming, page.alias, page.aliasFocus, page.aliasTaken = "", "", false, ""
}

// setHostAlias gives h the alias it shows by in every window; its
// connection and its terminals stay. An alias another host goes by is
// refused, and false.
func (a *App) setHostAlias(h *hostConn, alias string) bool {
	alias = strings.TrimSpace(alias)
	if alias == h.Name {
		alias = ""
	}
	if alias == h.Alias {
		return true
	}
	if alias != "" && nameTaken(alias, h, a.hosts) {
		return false
	}
	h.mu.Lock()
	h.Alias = alias
	h.mu.Unlock()
	a.saveHosts()
	if a.st != nil {
		a.st.redraw()
	}
	return true
}

// hostDot is the color of a host's state.
func hostDot(k *colors, h *hostConn) style.Color {
	switch h.state {
	case hostConnected:
		return k.busy
	case hostFailed:
		return k.danger
	}
	return k.attention
}

// foundHostRows lists the GoRex hosts the tailnet showed, each with the
// button that adds it. One saved here already, by its target, says so, and
// one whose name another host goes by: adding it would name two alike.
func (a *App) foundHostRows(k *colors) {
	found := a.tailnetFound()
	if len(found) == 0 {
		return
	}
	ui.Column().Style(style.Gap(6)).Children(func() {
		// TODO(mygo 1.0): .TextColor(k.textMuted) became a field of a ui.Style made once, as the view runs once: if it changes, give Style a function, .Style(func() ui.Style { return ui.Style{…} }), reading signals
		ui.Text(locales.HostsFound()).Style(style.FontSize(fontSubhead), style.FontWeight(600), style.TextColor(k.textMuted))
		// TODO(mygo 1.0): this loop runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		for _, peer := range slices.Clone(found) {
			saved := slices.ContainsFunc(a.hosts, func(h *hostConn) bool { return h.Address == peer.Target })
			taken := !saved && nameTaken(peer.Name, nil, a.hosts)
			ui.Row().Key("found-"+peer.Target).Style(style.Gap(8), style.Align(style.Center)).Children(func() {
				ui.Box().Style(style.Width(16), style.Height(16), style.NoShrink(true)).Children(func() { glyphIcon("server", 16, k.textMuted) })
				ui.Column().Style(style.Grow(1), style.MinWidth(0)).Children(func() {
					// TODO(mygo 1.0): .TextColor(k.text) became a field of a ui.Style made once, as the view runs once: if it changes, give Style a function, .Style(func() ui.Style { return ui.Style{…} }), reading signals
					ui.Text(peer.Name).Style(style.FontSize(fontCallout), style.FontWeight(500), style.TextColor(k.text), style.MaxLines(1), style.Ellipsis("…"))
					switch {
					case saved:
						// TODO(mygo 1.0): .TextColor(k.textMuted) became a field of a ui.Style made once, as the view runs once: if it changes, give Style a function, .Style(func() ui.Style { return ui.Style{…} }), reading signals
						ui.Text(locales.HostsAlreadySaved()).Style(style.FontSize(fontFootnote), style.TextColor(k.textMuted))
					case taken:
						// TODO(mygo 1.0): .TextColor(k.textMuted) became a field of a ui.Style made once, as the view runs once: if it changes, give Style a function, .Style(func() ui.Style { return ui.Style{…} }), reading signals
						ui.Text(locales.HostsNameTaken()).Style(style.FontSize(fontFootnote), style.TextColor(k.textMuted))
					}
				})
				if saved || taken {
					return
				}
				ui.Button(locales.HostsAddFound()).Key("found-add").OnClick(func() {
					a.addFoundHost(peer)
					closeAddHost()
				})
			})
		}
	})
}

// sshConfigHostRows lists concrete Host aliases discovered from ~/.ssh/config
// in SSH mode so the user can connect with one click.
func (a *App) sshConfigHostRows(k *colors) {
	page := &hostsUI
	if len(page.sshAliases) == 0 {
		return
	}
	ui.Column().Style(style.Gap(6)).Children(func() {
		// TODO(mygo 1.0): .TextColor(k.textMuted) became a field of a ui.Style made once, as the view runs once: if it changes, give Style a function, .Style(func() ui.Style { return ui.Style{…} }), reading signals
		ui.Text(locales.HostsSSHConfigFound()).Style(style.FontSize(fontSubhead), style.FontWeight(600), style.TextColor(k.textMuted))
		drawRows := func() {
			ui.Column().Style(style.Gap(6)).Children(func() {
				for _, alias := range page.sshAliases {
					targetURL := alias.SSHURL()
					saved := slices.ContainsFunc(a.hosts, func(h *hostConn) bool { return h.Address == targetURL })
					taken := !saved && nameTaken(alias.Alias, nil, a.hosts)
					ui.Row().Key("ssh-alias-"+alias.Alias).Style(style.Gap(8), style.Align(style.Center)).Children(func() {
						ui.Box().Style(style.Width(16), style.Height(16), style.NoShrink(true)).Children(func() { glyphIcon("server", 16, k.textMuted) })
						ui.Column().Style(style.Grow(1), style.MinWidth(0)).Children(func() {
							// TODO(mygo 1.0): .TextColor(k.text) became a field of a ui.Style made once, as the view runs once: if it changes, give Style a function, .Style(func() ui.Style { return ui.Style{…} }), reading signals
							ui.Text(alias.Alias).Style(style.FontSize(fontCallout), style.FontWeight(500), style.TextColor(k.text), style.MaxLines(1), style.Ellipsis("…"))
							switch {
							case saved:
								// TODO(mygo 1.0): .TextColor(k.textMuted) became a field of a ui.Style made once, as the view runs once: if it changes, give Style a function, .Style(func() ui.Style { return ui.Style{…} }), reading signals
								ui.Text(locales.HostsAlreadySaved()).Style(style.FontSize(fontFootnote), style.TextColor(k.textMuted))
							case taken:
								// TODO(mygo 1.0): .TextColor(k.textMuted) became a field of a ui.Style made once, as the view runs once: if it changes, give Style a function, .Style(func() ui.Style { return ui.Style{…} }), reading signals
								ui.Text(locales.HostsNameTaken()).Style(style.FontSize(fontFootnote), style.TextColor(k.textMuted))
							default:
								if detail := alias.Detail(); detail != "" {
									// TODO(mygo 1.0): .TextColor(k.textMuted) became a field of a ui.Style made once, as the view runs once: if it changes, give Style a function, .Style(func() ui.Style { return ui.Style{…} }), reading signals
									ui.Text(detail).Style(style.FontSize(fontFootnote), style.TextColor(k.textMuted), style.MaxLines(1), style.Ellipsis("…"))
								}
							}
						})
						if saved || taken {
							return
						}
						// TODO(mygo 1.0): this handler changes page.sshHost, page.sshUser, page.sshPort, page.sshSocket, page.name, which the view now reads once: keep it in a signal (ui.NewSignal) and give the elements showing it the signal or a function
						ui.Button(locales.HostsAddFound()).Key("ssh-alias-add").OnClick(func() {
							page.sshHost = alias.Alias
							page.sshUser = alias.User
							if alias.Port > 0 && alias.Port != 22 {
								page.sshPort = strconv.Itoa(alias.Port)
							} else {
								page.sshPort = ""
							}
							page.sshSocket = ""
							page.name = alias.Alias
							a.submitHost()
						})
					})
				}
			})
		}
		// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		if len(page.sshAliases) > 3 {
			ui.ScrollView().Style(style.MaxHeight(140)).Children(drawRows)
		} else {
			drawRows()
		}
	})
}

// addHostSheet is the sheet that adds a host: its fields, then the
// connection's progress and the fingerprint to approve.
func (a *App) addHostSheet(k *colors) {
	page := &hostsUI
	ui.DialogBase(boolSig(&page.adding, func() {
		if !page.adding {
			closeAddHost()
		}
		settingsInvalidate()
	}), func(backdrop, panel ui.Element) {
		dialogEnter(backdrop, panel)
		backdrop.Style(style.Align(style.Center), style.Justify(style.Center), style.Background(k.backdrop))
		dialogPanel(panel, k, 440).Style(style.Gap(12)).Role(ui.RoleDialog).Label(locales.HostsAddTitle())
		ui.Row().Style(style.Gap(12), style.Align(style.Center)).Children(func() {
			ui.Text(locales.HostsAddTitle()).Style(style.FontSize(fontTitle), style.FontWeight(700), style.TextColor(k.text), style.Grow(1))
			if page.stage == addForm {
				ui.Segmented(intSig(&page.mode, func() {
					page.formErr = nil
					page.sshSubmitted = false
					page.refocus = true
					settingsInvalidate()
				}), locales.HostsAddModeAddress(), locales.HostsAddModeSSH()).Key("add-mode").Label(locales.HostsAddMode())
			}
		})
		// TODO(mygo 1.0): this switch runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		switch page.stage {
		case addConnecting:
			targetName := strings.TrimSpace(page.name)
			if targetName == "" {
				targetName = addHostDefaultName()
			}
			ui.Row().Style(style.Gap(8), style.Align(style.Center)).Children(func() {
				// TODO(mygo 1.0): .Radius(k.capsule(7)) became a field of a ui.Style made once, as the view runs once: if it changes, give Style a function, .Style(func() ui.Style { return ui.Style{…} }), reading signals
				// TODO(mygo 1.0): .Background(k.attention) became a field of a ui.Style made once, as the view runs once: if it changes, give Style a function, .Style(func() ui.Style { return ui.Style{…} }), reading signals
				ui.Box().Style(style.Width(7), style.Height(7), style.Radius(k.capsule(7)), style.Background(k.attention))
				// TODO(mygo 1.0): .TextColor(k.textMuted) became a field of a ui.Style made once, as the view runs once: if it changes, give Style a function, .Style(func() ui.Style { return ui.Style{…} }), reading signals
				ui.Text(locales.HostsConnectingTo(targetName)).Style(style.FontSize(fontBody), style.TextColor(k.textMuted))
			})
		case addCode, addApproving:
			host := strings.TrimSpace(page.name)
			// TODO(mygo 1.0): .TextColor(k.text) became a field of a ui.Style made once, as the view runs once: if it changes, give Style a function, .Style(func() ui.Style { return ui.Style{…} }), reading signals
			ui.Text(locales.HostsCodeIntro(host)).Style(style.FontSize(fontBody), style.TextColor(k.text), style.LineHeight(1.35))
			// TODO(mygo 1.0): .Radius(k.radius(radiusM)) became a field of a ui.Style made once, as the view runs once: if it changes, give Style a function, .Style(func() ui.Style { return ui.Style{…} }), reading signals
			// TODO(mygo 1.0): .Background(k.hover) became a field of a ui.Style made once, as the view runs once: if it changes, give Style a function, .Style(func() ui.Style { return ui.Style{…} }), reading signals
			ui.Column().Style(style.Gap(4), style.Padding(12), style.Radius(k.radius(radiusM)), style.Background(k.hover), style.Align(style.Center)).Children(func() {
				// TODO(mygo 1.0): .TextColor(k.textMuted) became a field of a ui.Style made once, as the view runs once: if it changes, give Style a function, .Style(func() ui.Style { return ui.Style{…} }), reading signals
				ui.Text(locales.HostsCode()).Style(style.FontSize(fontFootnote), style.FontWeight(600), style.TextColor(k.textMuted))
				// TODO(mygo 1.0): .TextColor(k.text) became a field of a ui.Style made once, as the view runs once: if it changes, give Style a function, .Style(func() ui.Style { return ui.Style{…} }), reading signals
				ui.Text(page.code).Style(style.Font(monoFamily()), style.FontSize(fontCode), style.FontWeight(700), style.TextColor(k.text)).Label(page.code)
			})
			if page.stage == addApproving {
				ui.Row().Style(style.Gap(8), style.Align(style.Center)).Children(func() {
					// TODO(mygo 1.0): .Radius(k.capsule(7)) became a field of a ui.Style made once, as the view runs once: if it changes, give Style a function, .Style(func() ui.Style { return ui.Style{…} }), reading signals
					// TODO(mygo 1.0): .Background(k.attention) became a field of a ui.Style made once, as the view runs once: if it changes, give Style a function, .Style(func() ui.Style { return ui.Style{…} }), reading signals
					ui.Box().Style(style.Width(7), style.Height(7), style.Radius(k.capsule(7)), style.Background(k.attention))
					// TODO(mygo 1.0): .TextColor(k.textMuted) became a field of a ui.Style made once, as the view runs once: if it changes, give Style a function, .Style(func() ui.Style { return ui.Style{…} }), reading signals
					ui.Text(locales.HostsWaiting()).Style(style.FontSize(fontCallout), style.FontWeight(500), style.TextColor(k.textMuted))
				})
				// TODO(mygo 1.0): .TextColor(k.textMuted) became a field of a ui.Style made once, as the view runs once: if it changes, give Style a function, .Style(func() ui.Style { return ui.Style{…} }), reading signals
				ui.Text(locales.HostsCodeApprove(host)).Style(style.FontSize(fontSubhead), style.TextColor(k.textMuted), style.LineHeight(1.3))
			}
		case addWaiting:
			// TODO(mygo 1.0): .TextColor(k.text) became a field of a ui.Style made once, as the view runs once: if it changes, give Style a function, .Style(func() ui.Style { return ui.Style{…} }), reading signals
			ui.Text(locales.HostsApprove(strings.TrimSpace(page.name))).Style(style.FontSize(fontBody), style.TextColor(k.text), style.LineHeight(1.35))
			// TODO(mygo 1.0): .Radius(k.radius(radiusM)) became a field of a ui.Style made once, as the view runs once: if it changes, give Style a function, .Style(func() ui.Style { return ui.Style{…} }), reading signals
			// TODO(mygo 1.0): .Background(k.hover) became a field of a ui.Style made once, as the view runs once: if it changes, give Style a function, .Style(func() ui.Style { return ui.Style{…} }), reading signals
			ui.Column().Style(style.Gap(4), style.Padding(12), style.Radius(k.radius(radiusM)), style.Background(k.hover), style.Align(style.Center)).Children(func() {
				// TODO(mygo 1.0): .TextColor(k.textMuted) became a field of a ui.Style made once, as the view runs once: if it changes, give Style a function, .Style(func() ui.Style { return ui.Style{…} }), reading signals
				ui.Text(locales.HostsFingerprint()).Style(style.FontSize(fontFootnote), style.FontWeight(600), style.TextColor(k.textMuted))
				// TODO(mygo 1.0): .TextColor(k.text) became a field of a ui.Style made once, as the view runs once: if it changes, give Style a function, .Style(func() ui.Style { return ui.Style{…} }), reading signals
				ui.Text(page.fingerprint).Style(style.Font(monoFamily()), style.FontSize(fontCodeSmall), style.FontWeight(700), style.TextColor(k.text)).
					Label(locales.RemoteFingerprint(page.fingerprint))
			})
			ui.Row().Style(style.Gap(8), style.Align(style.Center)).Children(func() {
				// TODO(mygo 1.0): .Radius(k.capsule(7)) became a field of a ui.Style made once, as the view runs once: if it changes, give Style a function, .Style(func() ui.Style { return ui.Style{…} }), reading signals
				// TODO(mygo 1.0): .Background(k.attention) became a field of a ui.Style made once, as the view runs once: if it changes, give Style a function, .Style(func() ui.Style { return ui.Style{…} }), reading signals
				ui.Box().Style(style.Width(7), style.Height(7), style.Radius(k.capsule(7)), style.Background(k.attention))
				// TODO(mygo 1.0): .TextColor(k.textMuted) became a field of a ui.Style made once, as the view runs once: if it changes, give Style a function, .Style(func() ui.Style { return ui.Style{…} }), reading signals
				ui.Text(locales.HostsWaiting()).Style(style.FontSize(fontCallout), style.FontWeight(500), style.TextColor(k.textMuted))
			})
			// TODO(mygo 1.0): .TextColor(k.textMuted) became a field of a ui.Style made once, as the view runs once: if it changes, give Style a function, .Style(func() ui.Style { return ui.Style{…} }), reading signals
			ui.Text(locales.HostsApproveWhere()).Style(style.FontSize(fontSubhead), style.TextColor(k.textMuted), style.LineHeight(1.3))
			if page.note != nil {
				// TODO(mygo 1.0): .TextColor(k.danger) became a field of a ui.Style made once, as the view runs once: if it changes, give Style a function, .Style(func() ui.Style { return ui.Style{…} }), reading signals
				ui.Text(page.note()).Style(style.FontSize(fontSubhead), style.TextColor(k.danger), style.LineHeight(1.3))
			}
		default:
			isSSHMode := page.mode == addModeSSH
			isSSHAddr := !isSSHMode && rex.IsSSHAddress(page.address)
			note := locales.HostsAddNote()
			if isSSHMode || isSSHAddr {
				note = locales.HostsAddSSHNote()
			}
			// TODO(mygo 1.0): .TextColor(k.textMuted) became a field of a ui.Style made once, as the view runs once: if it changes, give Style a function, .Style(func() ui.Style { return ui.Style{…} }), reading signals
			ui.Text(note).Style(style.FontSize(fontSubhead), style.TextColor(k.textMuted), style.LineHeight(1.3))
			field := func(label string, input func()) {
				ui.Column().Style(style.Gap(4)).Children(func() {
					ui.Text(label).Style(style.FontSize(fontSubhead), style.FontWeight(600), style.TextColor(k.textMuted))
					input()
				})
			}
			clearErr := func() {
				page.formErr = nil
				settingsInvalidate()
			}
			namePlaceholder := addHostDefaultName()
			if namePlaceholder == "" {
				namePlaceholder = locales.HostsNamePlaceholder()
			}
			if isSSHMode {
				a.sshConfigHostRows(k)
				ui.Row().Style(style.Gap(8), style.Align(style.Start)).Children(func() {
					ui.Column().Style(style.Gap(4), style.Grow(1), style.MinWidth(0)).Children(func() {
						ui.Text(locales.HostsSSHHost()).Style(style.FontSize(fontSubhead), style.FontWeight(600), style.TextColor(k.textMuted))
						in := settingsTextField(k, &page.sshHost, fieldRegular, func() {
							splitPastedSSHURL()
							page.formErr = nil
							settingsInvalidate()
						})
						in.Placeholder(locales.HostsSSHHostPlaceholder()).Label(locales.HostsSSHHost()).AutoFocus()
						if page.refocus {
							in.Focus()
							page.refocus = false
						}
					})
					ui.Column().Style(style.Gap(4), style.Width(96), style.NoShrink(true)).Children(func() {
						ui.Text(locales.HostsSSHPort()).Style(style.FontSize(fontSubhead), style.FontWeight(600), style.TextColor(k.textMuted))
						settingsTextField(k, &page.sshPort, fieldRegular, clearErr).
							Placeholder(locales.HostsSSHPortPlaceholder()).Label(locales.HostsSSHPort())
					})
				})
				if msg := sshHostError(); msg != "" {
					ui.Text(msg).Style(style.FontSize(fontFootnote), style.TextColor(k.danger), style.LineHeight(1.3), style.Margin(-6, 0, 0, 0))
				}
				if msg := sshPortError(); msg != "" {
					ui.Text(msg).Style(style.FontSize(fontFootnote), style.TextColor(k.danger), style.LineHeight(1.3), style.Margin(-6, 0, 0, 0))
				}
				field(locales.HostsSSHUser(), func() {
					settingsTextField(k, &page.sshUser, fieldRegular, clearErr).
						Placeholder(locales.HostsSSHUserPlaceholder()).Label(locales.HostsSSHUser())
				})
				if msg := sshUserError(); msg != "" {
					ui.Text(msg).Style(style.FontSize(fontFootnote), style.TextColor(k.danger), style.LineHeight(1.3), style.Margin(-6, 0, 0, 0))
				}
				field(locales.HostsSSHSocket(), func() {
					settingsTextField(k, &page.sshSocket, fieldRegular, clearErr).
						Placeholder(locales.HostsSSHSocketPlaceholder()).Label(locales.HostsSSHSocket())
				})
				if msg := sshSocketError(); msg != "" {
					ui.Text(msg).Style(style.FontSize(fontFootnote), style.TextColor(k.danger), style.LineHeight(1.3), style.Margin(-6, 0, 0, 0))
				}
				field(locales.HostsName(), func() {
					settingsTextField(k, &page.name, fieldRegular, clearErr).Placeholder(namePlaceholder).Label(locales.HostsName())
				})
				ui.Row().Style(style.Gap(8), style.Align(style.Center)).Children(func() {
					ui.Text(locales.HostsSSHAuthLabel()).Style(style.FontSize(fontFootnote), style.FontWeight(600), style.TextColor(k.textMuted))
					ui.Text(locales.HostsSSHAuthValue()).Style(style.FontSize(fontFootnote), style.TextColor(k.textMuted), style.Grow(1))
				})
			} else {
				a.foundHostRows(k)
				field(locales.HostsAddress(), func() {
					in := settingsTextField(k, &page.address, fieldRegular, clearErr)
					in.Placeholder(locales.HostsAddressPlaceholder())
					if !isSSHAddr {
						in.Password(true)
					}
					in.Label(locales.HostsAddress()).AutoFocus()
					if page.refocus {
						in.Focus()
						page.refocus = false
					}
				})
				field(locales.HostsName(), func() {
					settingsTextField(k, &page.name, fieldRegular, clearErr).Placeholder(namePlaceholder).Label(locales.HostsName())
				})
				if !isSSHAddr {
					field(locales.HostsPairAs(), func() {
						settingsTextField(k, &page.pairAs, fieldRegular, clearErr).Label(locales.HostsPairAs())
					})
					ui.Text(locales.HostsPairAsHint()).Style(style.FontSize(fontSubhead), style.TextColor(k.textMuted), style.Margin(-6, 0, 0, 0))
				}
			}
			if page.formErr != nil {
				ui.Text(page.formErr()).Style(style.FontSize(fontSubhead), style.TextColor(k.danger), style.LineHeight(1.3))
			}
		}
		ui.Row().Style(style.Gap(8), style.Justify(style.End), style.Padding(4, 0, 0, 0)).Children(func() {
			ui.Button(locales.RemoteCancel()).Key("cancel").OnClick(func() {
				closeAddHost()
				settingsInvalidate()
			})
			if page.stage == addForm {
				ui.Button(locales.RemoteAdd()).Key("add").OnClick(func() {
					a.submitHost()
					settingsInvalidate()
				})
			}
			// Neither is the default: the user says what the screens show.
			if page.stage == addCode {
				ui.Button(locales.HostsCodeDiffer()).Key("differ").OnClick(func() {
					page.codeAnswer(false)
					settingsInvalidate()
				})
				ui.Button(locales.HostsCodeMatch()).Key("match").OnClick(func() {
					page.codeAnswer(true)
					settingsInvalidate()
				})
			}
		})
	})
}
