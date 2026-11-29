package main

import (
	"log"
	"runtime"
	"slices"
	"time"

	"github.com/egoist/mygo"

	"gorex/internal/layout"
	"gorex/internal/rex"
	"gorex/locales"
)

// connect connects to the session server once, which a build of before
// this one runs in its place; it reports whether it did.
func (st *store) connect() bool {
	if c := st.client; c != nil {
		select {
		case <-c.Closed():
		default:
			return true
		}
	}
	client, err := rex.Connect()
	if err != nil {
		log.Print(err)
		mygo.Dialog.Error(locales.ErrorServerStart(), err.Error())
		mygo.App.Quit()
		return false
	}
	return st.adopt(client)
}

// adopt takes client as the app's connection: the hello, a server a build of
// before this one runs made to run this build's in its place, its layout
// commands, and the windows open shown again on it, attached to their
// sessions.
func (st *store) adopt(client *rex.Client) bool {
	var err error
	st.client, st.errMsg = client, nil
	// This window shows the questions a config action asks, and answers
	// them, as every client that can (docs/MOD-009-client-prompts.md).
	client.DeclareCapabilities(rex.CapabilityPrompts)
	st.hello, err = client.Hello()
	if err == nil && staleServer(st.hello) {
		// A server a build before this one started runs that build's
		// code: it runs this build's in its place, keeping its sessions.
		// Only for a newer build: two copies of the app would take the
		// server from each other at every launch. One that cannot upgrade
		// is under mygo dev restarted, and on Windows, as one that failed
		// to, by a newer build once the user agrees (serverBehind): the
		// next server starts its sessions again.
		// Otherwise it is kept.
		var next *rex.Client
		if st.hello.Upgrade && st.hello.PID != st.upgradeFailed {
			if exe, at := rex.ServerExecutable(); at.After(st.hello.ExeTime) {
				if next, err = client.Upgrade(exe); err != nil {
					log.Print(err)
					client.Close()
					if next, err = rex.Connect(); err == nil && st.serverBehind() {
						st.client = next
						if r, rerr := st.askRestart(); r != nil || rerr != nil {
							next, err = r, rerr
						}
					}
				}
			}
		} else if mygo.IsDev() {
			// A restart stops the server so that the next one starts the
			// sessions of the layout again (Restart sends restart:true).
			next, err = client.Restart(st.hello.PID)
		} else if st.serverBehind() {
			next, err = st.askRestart()
		}
		if err != nil {
			log.Print(err)
			mygo.Dialog.Error(locales.ErrorServerRestart(), err.Error())
			mygo.App.Quit()
			return false
		}
		if next != nil {
			st.client = next
			// The connection after an upgrade or a restart is a client
			// too, and says what this one does before it says hello.
			next.DeclareCapabilities(rex.CapabilityPrompts)
			st.hello, err = next.Hello()
		}
	}
	// A server of before the server made the layout's changes, as one the
	// user did not restart yet on Windows, shows the layout but takes no
	// change of the app's.
	st.readOnly = err == nil && !st.hello.Can(rex.CapabilityLayoutServer)
	switch {
	case err == nil && st.hello.Version != rex.ProtocolVersion:
		st.errMsg = locales.Messages.ErrorServerVersion
	case st.readOnly:
		st.errMsg = locales.Messages.ServerLayoutReadOnly
	}
	update := func(fn func()) { go mygo.RunOnMain(fn) }
	st.use(st.client, update)
	if err == nil && st.hello.Can(rex.CapabilityAgents) {
		go func(cl *rex.Client) {
			if res, err := cl.AgentsList(); err == nil {
				update(func() {
					if st.client == cl {
						st.agents = res.Agents
						st.redraw()
					}
				})
			}
		}(st.client)
	}
	go st.takeCommands(st.client, update)
	go st.follow(st.client)
	// The windows open take the new connection, attached again to their
	// sessions, as the old one closed, and show the layout of the server,
	// which may have changed meanwhile.
	shown := map[*App]*Workspace{}
	for _, a := range st.apps {
		a.client, a.hello, a.errMsg = st.client, st.hello, st.errMsg
		// Kept panes' streams were the old connection's.
		st.unkeepAll(a)
		if w := a.ws; w != nil {
			shown[a] = w
			a.detach()
		}
	}
	st.repoll()
	// A server with no layout, as one that stopped for good, lost it:
	// the windows keep theirs.
	// takeShow acts on the layout read here, never the last connection's.
	read := false
	if len(shown) > 0 {
		if raw, err := st.read(); err != nil {
			log.Printf("gorex: reading the layout: %v", err)
		} else if len(raw) > 0 && string(raw) != "null" {
			st.reconcile(layout.Parse(raw))
			read = true
		}
	}
	// Each window shows its space again; those whose space the server
	// closed meanwhile take another once every other window has its own.
	var homeless []*App
	for _, a := range st.apps {
		if w, ok := shown[a]; ok {
			if slices.Contains(st.workspaces, w) {
				a.show(w)
			} else {
				homeless = append(homeless, a)
			}
		}
	}
	st.rehome(homeless, true)
	if read {
		st.takeShow()
	}
	go st.watch(st.client)
	return true
}

// serverBehind reports whether the server runs an older build than the
// app's executable and can restart on it, on Windows, for one that cannot
// or failed to upgrade in place: one that brings its sessions back, as a
// newer build starts it, which speaks this app's protocol. An update
// replaces the executable while the app runs.
func (st *store) serverBehind() bool {
	if runtime.GOOS != "windows" || st.client == nil || !st.hello.Can(rex.CapabilityShutdownRestart) {
		return false
	}
	exe, at := rex.ServerExecutable()
	return at.After(st.hello.ExeTime) && rex.SpeaksProtocol(exe)
}

// askRestart restarts the server on the app's executable once the user
// agrees to end the programs in its panes, and returns the next server's
// client; nil when they chose later.
func (st *store) askRestart() (*rex.Client, error) {
	res, err := mygo.Dialog.Message(mygo.MessageOptions{
		Type:          mygo.MessageWarning,
		Message:       locales.ServerRestartAskTitle(),
		Detail:        locales.ServerRestartAskDetail(),
		Buttons:       []string{locales.ServerRestartAskRestart(), locales.ServerRestartAskLater()},
		DefaultButton: 0,
		CancelButton:  1,
	})
	if err != nil || res.Button != 0 {
		return nil, nil
	}
	return st.client.Restart(st.hello.PID)
}

// upgradeServer has a server behind the app's executable, on Windows, as
// after an update, run it in its place, keeping its sessions, and takes
// the next one; false when it cannot upgrade. One that failed to detached
// the panes: the connection closes, and watch connects again, adopt
// attaching them and offering the restart.
func (st *store) upgradeServer() bool {
	exe, at := rex.ServerExecutable()
	if runtime.GOOS != "windows" || st.client == nil || !st.hello.Upgrade || st.hello.PID == st.upgradeFailed || !at.After(st.hello.ExeTime) {
		return false
	}
	next, err := st.client.Upgrade(exe)
	if err != nil {
		log.Print(err)
		st.upgradeFailed = st.hello.PID
		st.client.Close()
		return true
	}
	st.adopt(next)
	return true
}

func (st *store) restartServer() {
	next, err := st.askRestart()
	if err != nil {
		log.Print(err)
		mygo.Dialog.Error(locales.ErrorServerRestart(), err.Error())
		return
	}
	if next != nil {
		st.adopt(next)
	}
}

// watch connects again when the connection to c closes. A server that goes
// away — a crash, a kill, a restart — ends every stream it had, and the
// server that comes next starts the sessions of the run before it again; the
// windows attach to theirs, as they were.
func (st *store) watch(c *rex.Client) {
	if c == nil {
		return
	}
	go func() {
		<-c.Closed()
		for i := range 40 {
			time.Sleep(min(time.Duration(i+1)*250*time.Millisecond, 3*time.Second))
			var stop bool
			mygo.RunOnMain(func() { stop = !st.started || st.quitting || st.client != c })
			if stop {
				return
			}
			// Dialing waits, and a window that waits does not draw.
			client, err := rex.Connect()
			if err != nil {
				log.Print(err)
				continue
			}
			mygo.RunOnMain(func() {
				if st.client != c {
					client.Close()
					stop = true
					return
				}
				stop = st.adopt(client)
			})
			if stop {
				return
			}
		}
	}()
}
