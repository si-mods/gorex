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

func (a *App) hostsSettings(c *ui.Context, k *colors) {
	page := &hostsUI
	settingsGroup(c, k, "", locales.HostsNote(), "", func() {
		if len(a.hosts) == 0 {
			groupRow(c, k, nil).Children(func() {
				ui.Text(c, locales.HostsNone()).FontSize(fontBody).TextColor(k.textFaint)
			})
		}
		for _, h := range a.hosts {
			a.hostRow(c, k, h)
		}
	})
	ui.Row(c).Children(func() {
		if ui.Button(c, locales.HostsAdd()).Clicked() {
			a.openAddHost()
		}
	})
	a.sshAgentSettings(c, k)
	if page.adding {
		a.addHostSheet(c, k)
	}
}

// sshAgentSettings draws the global SSH agent forwarding switch and local
// agent socket override (for example 1Password or Secretive).
func (a *App) sshAgentSettings(c *ui.Context, k *colors) {
	settingsGroup(c, k, locales.HostsSSHAgentTitle(), locales.HostsSSHAgentNote(), "", func() {
		groupRow(c, k, "ssh-agent-global").Children(func() {
			on := prefs.SSHAgentForward
			ui.Row(c).Gap(12).AlignItems(ui.Center).Children(func() {
				ui.Text(c, locales.HostsSSHAgentGlobal()).FontSize(fontBody).FontWeight(500).TextColor(k.text).Grow(1)
				if ui.Switch(c.Key("ssh-agent-global-sw"), &on).Label(locales.HostsSSHAgentGlobal()).Changed() {
					prefs.SSHAgentForward = on
					saveSettings()
					a.syncAllAgentForwards()
				}
			})
		})
		if !prefs.SSHAgentForward {
			return
		}
		groupRow(c, k, "ssh-agent-socket").Gap(8).Children(func() {
			ui.Text(c, locales.HostsSSHAgentSocket()).FontSize(fontSubhead).FontWeight(600).TextColor(k.textMuted)
			sock := prefs.SSHAgentSocket
			if textField(c.Key("ssh-agent-socket-in"), k, &sock, fieldRegular).
				Placeholder(locales.HostsSSHAgentSocketPlaceholder()).Label(locales.HostsSSHAgentSocket()).Changed() {
				prefs.SSHAgentSocket = sock
				saveSettings()
			}
			presets := rex.KnownSSHAgentPresets()
			if len(presets) > 1 {
				ui.Row(c).Gap(6).Children(func() {
					for _, p := range presets {
						if ui.Button(c.Key("preset-"+p.ID), p.Name).Clicked() {
							prefs.SSHAgentSocket = p.Path
							saveSettings()
						}
					}
				})
			}
		})
	})
}

// hostRow is a saved host: its icon, a menu that chooses it, its state,
// Retry while it is not connected, and Remove, which asks first.
func (a *App) hostRow(c *ui.Context, k *colors, h *hostConn) {
	page := &hostsUI
	label, detail, up := hostStatus(h)
	groupRow(c, k, h.ID).Gap(8).Children(func() {
		ui.Row(c).Gap(10).AlignItems(ui.Center).Children(func() {
			// Its icon is the menu that chooses it.
			iconButton(c.Key("icon"), k, h.remoteGlyph(), locales.HostsIcon()+", "+h.label(), 28, 18).Shrink(0).Tooltip(locales.HostsIcon()).
				Menu(func(m *ui.Menu) { a.hostIconMenu(m, h) })
			ui.Column(c).Grow(1).MinWidth(0).Gap(2).Children(func() {
				if page.renaming == h.ID {
					a.hostAliasField(c, k, h)
				} else {
					ui.Text(c, h.label()).FontSize(fontBody).FontWeight(600).TextColor(k.text).SingleLine().Ellipsis("…")
				}
				ui.Row(c).Gap(6).AlignItems(ui.Center).Children(func() {
					ui.Box(c).Size(7, 7).Radius(k.capsule(7)).Background(hostDot(k, h)).Shrink(0)
					ui.Text(c, label).FontSize(fontFootnote).FontWeight(500).TextColor(k.textMuted)
					if up && h.hello.Host.Model != "" {
						ui.Text(c, h.hello.Host.Model).FontSize(fontFootnote).TextColor(k.textFaint).SingleLine().Ellipsis("…").MinWidth(0)
					} else if sshSub := sshHostSubtitle(h.Address); sshSub != "" {
						ui.Text(c, sshSub).Font(monoFamily()).FontSize(fontFootnote).TextColor(k.textFaint).SingleLine().Ellipsis("…").MinWidth(0)
					}
				})
			})
			tailnet := rex.IsTailnetTarget(h.Address)
			if tailnet && up && ui.Button(c.Key("rex-qr"), locales.HostsRexQR()).Clicked() {
				openHostPairQR(h)
			}
			if !up && ui.Button(c.Key("retry"), locales.HostsRetry()).Clicked() {
				h.poke()
			}
			// Another host's alias, being edited, is kept first, as
			// moving the focus away keeps it.
			if ui.Button(c.Key("rename"), locales.HostsRename()).Disabled(page.renaming == h.ID).Clicked() &&
				(page.renaming == "" || a.commitHostRename()) {
				page.renaming, page.alias = h.ID, h.label()
			}
			if ui.Button(c.Key("remove"), locales.HostsRemove()).Disabled(page.removing == h.ID).Clicked() {
				page.removing = h.ID
			}
		})
		// Said until the alias is typed again.
		if page.renaming == h.ID && page.aliasTaken != "" && page.alias == page.aliasTaken {
			ui.Text(c, locales.HostsNameTaken()).FontSize(fontSubhead).TextColor(k.danger).LineHeight(1.3)
		}
		rowHint(c, k, detail)
		if up {
			// How the link runs goes under the state, once measured;
			// asking starts here, off the UI thread, while the row shows.
			a.hostDiag(c, k, h)
		}
		if prefs.SSHAgentForward {
			ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
				fwd := h.ForwardAgent
				ui.Text(c, locales.HostsSSHAgentHostToggle()).FontSize(fontSubhead).TextColor(k.textMuted).Grow(1)
				if ui.Switch(c.Key("fwd-agent"), &fwd).Label(locales.HostsSSHAgentHostToggle() + ", " + h.label()).Changed() {
					h.mu.Lock()
					h.ForwardAgent = fwd
					h.mu.Unlock()
					a.saveHosts()
					h.syncAgentForward(prefs.SSHAgentForward, func() string {
						return rex.ResolveSSHAgentSocket(prefs.SSHAgentSocket)
					}, h.update)
				}
			})
		}
		if page.removing != h.ID {
			return
		}
		ui.Column(c).Gap(8).Padding(8, 10).Radius(k.radius(radiusM)).Background(k.hover).Children(func() {
			ui.Text(c, locales.HostsRemoveAsk(h.label())).FontSize(fontSubhead).TextColor(k.text).LineHeight(1.4)
			ui.Row(c).Gap(8).Children(func() {
				if ui.Button(c.Key("remove-yes"), locales.HostsRemove()).Clicked() {
					page.removing = ""
					a.removeHost(h)
				}
				if ui.Button(c.Key("remove-no"), locales.RemoteCancel()).Clicked() {
					page.removing = ""
				}
			})
		})
	})
}

// hostDiag draws how the link to a connected host runs: the transport
// as a tag, then the path it took and the link's numbers, each once
// measured. Asking starts here, off the UI thread, while the row shows.
// Call it on the main thread.
func (a *App) hostDiag(c *ui.Context, k *colors, h *hostConn) {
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
	ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
		ui.Box(c).Radius(k.capsule(9)).Background(k.panelSel).Padding(2, 6).Children(func() {
			ui.Text(c, tag).FontSize(fontCaption).FontWeight(600).TextColor(k.accent)
		})
		if len(segs) > 0 {
			ui.Text(c, strings.Join(segs, " · ")).FontSize(fontFootnote).TextColor(k.textFaint).SingleLine().Ellipsis("…")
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
func (a *App) hostAliasField(c *ui.Context, k *colors, h *hostConn) {
	page := &hostsUI
	in := textField(c, k, &page.alias, fieldCompact).Placeholder(h.Name).WidthPercent(100).AutoFocus()
	renameKeys(in, page.alias, &page.aliasFocus, func(keep bool) {
		if keep {
			a.commitHostRename()
		} else {
			closeHostRename()
		}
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
func hostDot(k *colors, h *hostConn) ui.Color {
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
func (a *App) foundHostRows(c *ui.Context, k *colors) {
	found := a.tailnetFound()
	if len(found) == 0 {
		return
	}
	ui.Column(c).Gap(6).Children(func() {
		ui.Text(c, locales.HostsFound()).FontSize(fontSubhead).FontWeight(600).TextColor(k.textMuted)
		for _, peer := range slices.Clone(found) {
			saved := slices.ContainsFunc(a.hosts, func(h *hostConn) bool { return h.Address == peer.Target })
			taken := !saved && nameTaken(peer.Name, nil, a.hosts)
			ui.Row(c.Key("found-" + peer.Target)).Gap(8).AlignItems(ui.Center).Children(func() {
				ui.Box(c).Size(16, 16).Shrink(0).Children(func() { glyphIcon(c, "server", 16, k.textMuted) })
				ui.Column(c).Grow(1).MinWidth(0).Children(func() {
					ui.Text(c, peer.Name).FontSize(fontCallout).FontWeight(500).TextColor(k.text).SingleLine().Ellipsis("…")
					switch {
					case saved:
						ui.Text(c, locales.HostsAlreadySaved()).FontSize(fontFootnote).TextColor(k.textMuted)
					case taken:
						ui.Text(c, locales.HostsNameTaken()).FontSize(fontFootnote).TextColor(k.textMuted)
					}
				})
				if saved || taken {
					return
				}
				if ui.Button(c.Key("found-add"), locales.HostsAddFound()).Clicked() {
					a.addFoundHost(peer)
					closeAddHost()
				}
			})
		}
	})
}

// sshConfigHostRows lists concrete Host aliases discovered from ~/.ssh/config
// in SSH mode so the user can connect with one click.
func (a *App) sshConfigHostRows(c *ui.Context, k *colors) {
	page := &hostsUI
	if len(page.sshAliases) == 0 {
		return
	}
	ui.Column(c).Gap(6).Children(func() {
		ui.Text(c, locales.HostsSSHConfigFound()).FontSize(fontSubhead).FontWeight(600).TextColor(k.textMuted)
		drawRows := func() {
			ui.Column(c).Gap(6).Children(func() {
				for _, alias := range page.sshAliases {
					targetURL := alias.SSHURL()
					saved := slices.ContainsFunc(a.hosts, func(h *hostConn) bool { return h.Address == targetURL })
					taken := !saved && nameTaken(alias.Alias, nil, a.hosts)
					ui.Row(c.Key("ssh-alias-" + alias.Alias)).Gap(8).AlignItems(ui.Center).Children(func() {
						ui.Box(c).Size(16, 16).Shrink(0).Children(func() { glyphIcon(c, "server", 16, k.textMuted) })
						ui.Column(c).Grow(1).MinWidth(0).Children(func() {
							ui.Text(c, alias.Alias).FontSize(fontCallout).FontWeight(500).TextColor(k.text).SingleLine().Ellipsis("…")
							switch {
							case saved:
								ui.Text(c, locales.HostsAlreadySaved()).FontSize(fontFootnote).TextColor(k.textMuted)
							case taken:
								ui.Text(c, locales.HostsNameTaken()).FontSize(fontFootnote).TextColor(k.textMuted)
							default:
								if detail := alias.Detail(); detail != "" {
									ui.Text(c, detail).FontSize(fontFootnote).TextColor(k.textMuted).SingleLine().Ellipsis("…")
								}
							}
						})
						if saved || taken {
							return
						}
						if ui.Button(c.Key("ssh-alias-add"), locales.HostsAddFound()).Clicked() {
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
						}
					})
				}
			})
		}
		if len(page.sshAliases) > 3 {
			ui.Scroll(c).MaxHeight(140).Children(drawRows)
		} else {
			drawRows()
		}
	})
}

// addHostSheet is the sheet that adds a host: its fields, then the
// connection's progress and the fingerprint to approve.
func (a *App) addHostSheet(c *ui.Context, k *colors) {
	page := &hostsUI
	was := page.adding
	ui.DialogBase(c, &page.adding, func(backdrop, panel ui.Element) {
		dialogEnter(c, backdrop, panel)
		backdrop.Background(k.backdrop)
		dialogPanel(panel, k, 440).Gap(12).Role(ui.RoleDialog).Label(locales.HostsAddTitle())
		ui.Row(c).Gap(12).AlignItems(ui.Center).Children(func() {
			ui.Text(c, locales.HostsAddTitle()).FontSize(fontTitle).FontWeight(700).TextColor(k.text).Grow(1)
			if page.stage == addForm {
				if ui.Segmented(c.Key("add-mode"), &page.mode, locales.HostsAddModeAddress(), locales.HostsAddModeSSH()).
					Label(locales.HostsAddMode()).Changed() {
					page.formErr = nil
					page.sshSubmitted = false
					page.refocus = true
				}
			}
		})
		switch page.stage {
		case addConnecting:
			targetName := strings.TrimSpace(page.name)
			if targetName == "" {
				targetName = addHostDefaultName()
			}
			ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
				ui.Box(c).Size(7, 7).Radius(k.capsule(7)).Background(k.attention)
				ui.Text(c, locales.HostsConnectingTo(targetName)).FontSize(fontBody).TextColor(k.textMuted)
			})
		case addCode, addApproving:
			host := strings.TrimSpace(page.name)
			ui.Text(c, locales.HostsCodeIntro(host)).FontSize(fontBody).TextColor(k.text).LineHeight(1.35)
			ui.Column(c).Gap(4).Padding(12).Radius(k.radius(radiusM)).Background(k.hover).AlignItems(ui.Center).Children(func() {
				ui.Text(c, locales.HostsCode()).FontSize(fontFootnote).FontWeight(600).TextColor(k.textMuted)
				ui.Text(c, page.code).Font(monoFamily()).FontSize(fontCode).FontWeight(700).TextColor(k.text).Label(page.code)
			})
			if page.stage == addApproving {
				ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
					ui.Box(c).Size(7, 7).Radius(k.capsule(7)).Background(k.attention)
					ui.Text(c, locales.HostsWaiting()).FontSize(fontCallout).FontWeight(500).TextColor(k.textMuted)
				})
				ui.Text(c, locales.HostsCodeApprove(host)).FontSize(fontSubhead).TextColor(k.textMuted).LineHeight(1.3)
			}
		case addWaiting:
			ui.Text(c, locales.HostsApprove(strings.TrimSpace(page.name))).FontSize(fontBody).TextColor(k.text).LineHeight(1.35)
			ui.Column(c).Gap(4).Padding(12).Radius(k.radius(radiusM)).Background(k.hover).AlignItems(ui.Center).Children(func() {
				ui.Text(c, locales.HostsFingerprint()).FontSize(fontFootnote).FontWeight(600).TextColor(k.textMuted)
				ui.Text(c, page.fingerprint).Font(monoFamily()).FontSize(fontCodeSmall).FontWeight(700).TextColor(k.text).
					Label(locales.RemoteFingerprint(page.fingerprint))
			})
			ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
				ui.Box(c).Size(7, 7).Radius(k.capsule(7)).Background(k.attention)
				ui.Text(c, locales.HostsWaiting()).FontSize(fontCallout).FontWeight(500).TextColor(k.textMuted)
			})
			ui.Text(c, locales.HostsApproveWhere()).FontSize(fontSubhead).TextColor(k.textMuted).LineHeight(1.3)
			if page.note != nil {
				ui.Text(c, page.note()).FontSize(fontSubhead).TextColor(k.danger).LineHeight(1.3)
			}
		default:
			isSSHMode := page.mode == addModeSSH
			isSSHAddr := !isSSHMode && rex.IsSSHAddress(page.address)
			note := locales.HostsAddNote()
			if isSSHMode || isSSHAddr {
				note = locales.HostsAddSSHNote()
			}
			ui.Text(c, note).FontSize(fontSubhead).TextColor(k.textMuted).LineHeight(1.3)
			field := func(label string, input func() ui.Element) {
				ui.Column(c).Gap(4).Children(func() {
					ui.Text(c, label).FontSize(fontSubhead).FontWeight(600).TextColor(k.textMuted)
					if input().Changed() {
						page.formErr = nil
					}
				})
			}
			namePlaceholder := addHostDefaultName()
			if namePlaceholder == "" {
				namePlaceholder = locales.HostsNamePlaceholder()
			}
			if isSSHMode {
				a.sshConfigHostRows(c, k)
				ui.Row(c).Gap(8).AlignItems(ui.Start).Children(func() {
					ui.Column(c).Gap(4).Grow(1).MinWidth(0).Children(func() {
						ui.Text(c, locales.HostsSSHHost()).FontSize(fontSubhead).FontWeight(600).TextColor(k.textMuted)
						in := textField(c.Key("ssh-host"), k, &page.sshHost, fieldRegular).
							Placeholder(locales.HostsSSHHostPlaceholder()).Label(locales.HostsSSHHost()).AutoFocus()
						if page.refocus {
							in.Focus()
							page.refocus = false
						}
						if in.Changed() {
							splitPastedSSHURL()
							page.formErr = nil
						}
					})
					ui.Column(c).Gap(4).Width(96).Shrink(0).Children(func() {
						ui.Text(c, locales.HostsSSHPort()).FontSize(fontSubhead).FontWeight(600).TextColor(k.textMuted)
						if textField(c.Key("ssh-port"), k, &page.sshPort, fieldRegular).
							Placeholder(locales.HostsSSHPortPlaceholder()).Label(locales.HostsSSHPort()).Changed() {
							page.formErr = nil
						}
					})
				})
				if msg := sshHostError(); msg != "" {
					ui.Text(c, msg).FontSize(fontFootnote).TextColor(k.danger).LineHeight(1.3).Margin(-6, 0, 0, 0)
				}
				if msg := sshPortError(); msg != "" {
					ui.Text(c, msg).FontSize(fontFootnote).TextColor(k.danger).LineHeight(1.3).Margin(-6, 0, 0, 0)
				}
				field(locales.HostsSSHUser(), func() ui.Element {
					return textField(c.Key("ssh-user"), k, &page.sshUser, fieldRegular).
						Placeholder(locales.HostsSSHUserPlaceholder()).Label(locales.HostsSSHUser())
				})
				if msg := sshUserError(); msg != "" {
					ui.Text(c, msg).FontSize(fontFootnote).TextColor(k.danger).LineHeight(1.3).Margin(-6, 0, 0, 0)
				}
				field(locales.HostsSSHSocket(), func() ui.Element {
					return textField(c.Key("ssh-socket"), k, &page.sshSocket, fieldRegular).
						Placeholder(locales.HostsSSHSocketPlaceholder()).Label(locales.HostsSSHSocket())
				})
				if msg := sshSocketError(); msg != "" {
					ui.Text(c, msg).FontSize(fontFootnote).TextColor(k.danger).LineHeight(1.3).Margin(-6, 0, 0, 0)
				}
				field(locales.HostsName(), func() ui.Element {
					return textField(c.Key("name"), k, &page.name, fieldRegular).Placeholder(namePlaceholder).Label(locales.HostsName())
				})
				ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
					ui.Text(c, locales.HostsSSHAuthLabel()).FontSize(fontFootnote).FontWeight(600).TextColor(k.textMuted)
					ui.Text(c, locales.HostsSSHAuthValue()).FontSize(fontFootnote).TextColor(k.textMuted).Grow(1)
				})
			} else {
				a.foundHostRows(c, k)
				field(locales.HostsAddress(), func() ui.Element {
					in := textField(c.Key("address"), k, &page.address, fieldRegular).
						Placeholder(locales.HostsAddressPlaceholder()).Label(locales.HostsAddress()).AutoFocus()
					if !isSSHAddr {
						in = in.Password()
					}
					if page.refocus {
						in.Focus()
						page.refocus = false
					}
					return in
				})
				field(locales.HostsName(), func() ui.Element {
					return textField(c.Key("name"), k, &page.name, fieldRegular).Placeholder(namePlaceholder).Label(locales.HostsName())
				})
				if !isSSHAddr {
					field(locales.HostsPairAs(), func() ui.Element {
						return textField(c.Key("pair-as"), k, &page.pairAs, fieldRegular).Label(locales.HostsPairAs())
					})
					ui.Text(c, locales.HostsPairAsHint()).FontSize(fontSubhead).TextColor(k.textMuted).Margin(-6, 0, 0, 0)
				}
			}
			if page.formErr != nil {
				ui.Text(c, page.formErr()).FontSize(fontSubhead).TextColor(k.danger).LineHeight(1.3)
			}
		}
		ui.Row(c).Gap(8).Justify(ui.End).Padding(4, 0, 0, 0).Children(func() {
			if ui.Button(c.Key("cancel"), locales.RemoteCancel()).Clicked() {
				closeAddHost()
			}
			if page.stage == addForm && ui.Button(c.Key("add"), locales.RemoteAdd()).Clicked() {
				a.submitHost()
			}
			// Neither is the default: the user says what the screens show.
			if page.stage == addCode && ui.Button(c.Key("differ"), locales.HostsCodeDiffer()).Clicked() {
				page.codeAnswer(false)
			}
			if page.stage == addCode && ui.Button(c.Key("match"), locales.HostsCodeMatch()).Clicked() {
				page.codeAnswer(true)
			}
		})
	})
	// Dismissed by Escape or the backdrop: stop trying.
	if was && !page.adding {
		closeAddHost()
	}
}
