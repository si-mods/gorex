package main

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"net"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"gorex/internal/rex"
	"gorex/locales"
)

// recordingServer is a server on a Unix socket that answers every request
// with an empty result and keeps what it was asked.
type recordingServer struct {
	mu     sync.Mutex
	reqs   []rex.Request
	status rex.RemoteStatus // what remote.status answers
}

// show makes st what the server says and the page shows.
func (s *recordingServer) show(tt *ui.Tester, change func(*rex.RemoteStatus)) {
	time.Sleep(150 * time.Millisecond) // an ask on its way lands first
	tt.Frame()
	s.mu.Lock()
	change(&s.status)
	remoteUI.st = s.status
	s.mu.Unlock()
	tt.Frame()
}

func (s *recordingServer) asked(op string) (out []rex.Request) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, r := range s.reqs {
		if r.Op == op {
			out = append(out, r)
		}
	}
	return out
}

// serverPage shows the Server page of an app connected to a recording
// server, with st as the server's status.
func serverPage(t *testing.T, st rex.RemoteStatus) (*App, *ui.Tester, *recordingServer) {
	t.Helper()
	isolateSettings(t, "")
	registerFonts()
	dir := testDir(t)
	path := filepath.Join(dir, "s.sock")
	ln, err := net.Listen("unix", path)
	if err != nil {
		t.Fatal(err)
	}
	rs := &recordingServer{status: st}
	go func() {
		for {
			c, err := ln.Accept()
			if err != nil {
				return
			}
			go func() {
				defer c.Close()
				r := bufio.NewReader(c)
				for {
					line, err := r.ReadBytes('\n')
					if err != nil {
						return
					}
					var req rex.Request
					json.Unmarshal(line, &req)
					rs.mu.Lock()
					rs.reqs = append(rs.reqs, req)
					rs.mu.Unlock()
					data := json.RawMessage("{}")
					if req.Op == "remote.status" {
						rs.mu.Lock()
						data, _ = json.Marshal(rs.status)
						rs.mu.Unlock()
					}
					b, _ := json.Marshal(rex.Response{ID: req.ID, Data: data})
					c.Write(append(b, '\n'))
				}
			}()
		}
	}()
	client, err := rex.ConnectSocket(path)
	if err != nil {
		t.Fatal(err)
	}
	a := &App{client: client}
	t.Cleanup(func() {
		stopRemotePoll()
		client.Close()
		ln.Close()
		os.RemoveAll(dir)
	})
	settingsUI.section = "server"
	remoteUI.stop = make(chan struct{}) // the page is shown; no poll runs
	remoteUI.loaded, remoteUI.st, remoteUI.err = true, st, nil
	tt := ui.NewTester(a.settingsViewRoot, 780, 1600)
	tt.Frame()
	return a, tt, rs
}

// waitAsked waits until the server was asked op, and returns the asks.
func waitAsked(t *testing.T, tt *ui.Tester, rs *recordingServer, op string) []rex.Request {
	t.Helper()
	waitFor(t, tt, op, func() bool { return len(rs.asked(op)) > 0 })
	return rs.asked(op)
}

// clickSwitch clicks a switch of a row by its title, and waits for done
// to tell that it changed: the switch sits at the right of the title's
// line, and a test has no handle on the control itself.
func clickSwitch(t *testing.T, tt *ui.Tester, title string, done func() bool) {
	t.Helper()
	at, ok := tt.Find(title)
	if !ok {
		t.Fatalf("no %q in %q", title, tt.Texts())
	}
	for y := at.Y + at.H/2; y < at.Y+at.H+24; y += 6 {
		for _, x := range []float32{760, 748, 736, 724, 712, 700, 688} {
			tt.ClickAt(ui.Point{X: x, Y: y})
			tt.Frame()
			for i := 0; i < 30; i++ {
				if done() {
					return
				}
				time.Sleep(10 * time.Millisecond)
				tt.Frame()
			}
		}
	}
	t.Fatalf("the switch of %q did not change; texts %q", title, tt.Texts())
}

// TestReachableRow: the LAN reachable switch picks this machine's
// address on the server, the address it picked can be set to another,
// checked first, and the switch off clears it; the relay's error shows.
func TestReachableRow(t *testing.T) {
	_, tt, rs := serverPage(t, rex.RemoteStatus{Enabled: true, Running: true})
	if err := tt.Click(locales.RemoteShowDetails()); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	for _, s := range []string{locales.RemoteReachableTitle(), locales.RemoteReachableNote("7464")} {
		if !tt.HasText(s) {
			t.Fatalf("no %q in %q", s, tt.Texts())
		}
	}
	if tt.HasText(locales.RemoteReachableAddress() + ": " + locales.RemoteLanSave()) {
		t.Errorf("an address shows while it is off; texts %q", tt.Texts())
	}
	// On: the server picks this machine's address.
	clickSwitch(t, tt, locales.RemoteReachableTitle(), func() bool { return len(rs.asked("remote.reachableSet")) > 0 })
	reqs := waitAsked(t, tt, rs, "remote.reachableSet")
	if reqs[0].ReachableAt != "auto" {
		t.Errorf("the switch asked %q, want auto", reqs[0].ReachableAt)
	}
	waitFor(t, tt, "the page to apply it", func() bool { return !remoteUI.busy })

	// It picked one: the address shows, and can be set to another.
	rs.show(tt, func(st *rex.RemoteStatus) { st.ReachableAt = "192.0.2.10" })
	if !tt.HasText(locales.RemoteReachableAddress() + ": " + locales.RemoteLanSave()) {
		t.Fatalf("no address field while it is on; texts %q", tt.Texts())
	}
	// A bad address is refused here.
	remoteUI.reach, remoteUI.reachEdited = "not an ip", true
	tt.Frame()
	if err := tt.Click(locales.RemoteReachableAddress() + ": " + locales.RemoteLanSave()); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if !tt.HasText(locales.RemoteReachableInvalid()) || len(rs.asked("remote.reachableSet")) != 1 {
		t.Fatalf("a bad address went through; texts %q", tt.Texts())
	}
	// A good one is saved, as it is normalized.
	remoteUI.reach = " 192.0.2.10 "
	tt.Frame()
	if err := tt.Click(locales.RemoteReachableAddress() + ": " + locales.RemoteLanSave()); err != nil {
		t.Fatal(err)
	}
	reqs = waitAsked(t, tt, rs, "remote.reachableSet")
	if len(reqs) != 2 || reqs[1].ReachableAt != "192.0.2.10" {
		t.Errorf("asked %+v", reqs)
	}
	waitFor(t, tt, "the page to apply it", func() bool { return !remoteUI.busy })

	// On, with an error: the error shows, and off clears the address.
	rs.show(tt, func(st *rex.RemoteStatus) {
		st.ReachableAt, st.ReachableError = "192.0.2.10", "listen tcp 192.0.2.10:7464: bind: cannot assign"
	})
	if !tt.HasText(remoteUI.st.ReachableError) {
		t.Fatalf("no error in %q", tt.Texts())
	}
	clickSwitch(t, tt, locales.RemoteReachableTitle(), func() bool { return len(rs.asked("remote.reachableSet")) > 2 })
	reqs = rs.asked("remote.reachableSet")
	if got := reqs[len(reqs)-1].ReachableAt; got != "" {
		t.Errorf("the switch off asked %q", got)
	}
}

// TestReachableFirewall: while Windows Firewall blocks the relay's port,
// a line and Allow show under Reachable at; Allow adds the rule, faked
// here, and asks the server to check again; declined, the line says so.
// Allowed or unknown, nothing shows.
func TestReachableFirewall(t *testing.T) {
	var allows atomic.Int32
	var fail atomic.Bool
	was := firewallAllow
	firewallAllow = func() error {
		allows.Add(1)
		if fail.Load() {
			return errors.New("declined")
		}
		return nil
	}
	t.Cleanup(func() { firewallAllow = was })
	_, tt, rs := serverPage(t, rex.RemoteStatus{Enabled: true, Running: true, ReachableAt: "192.0.2.10"})
	if err := tt.Click(locales.RemoteShowDetails()); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	line, allow := locales.RemoteFirewallBlocked("7464"), locales.RemoteReachableTitle()+": "+locales.RemoteFirewallAllow()
	if tt.HasText(line) || tt.HasText(allow) || tt.HasText(locales.RemoteFirewallBlockRule()) {
		t.Fatalf("a firewall line shows while not blocked; texts %q", tt.Texts())
	}
	rs.show(tt, func(st *rex.RemoteStatus) { st.ReachableFirewall = "blocked" })
	if !tt.HasText(line) || !tt.HasText(allow) {
		t.Fatalf("no firewall line; texts %q", tt.Texts())
	}
	if err := tt.Click(allow); err != nil {
		t.Fatal(err)
	}
	waitAsked(t, tt, rs, "remote.firewallCheck")
	waitFor(t, tt, "Allow to end", func() bool { return !remoteUI.busy })
	if allows.Load() != 1 || tt.HasText(locales.RemoteFirewallNotChanged()) {
		t.Errorf("allowed %d times; texts %q", allows.Load(), tt.Texts())
	}
	// Declined: no check, and the line says so.
	fail.Store(true)
	if err := tt.Click(allow); err != nil {
		t.Fatal(err)
	}
	waitFor(t, tt, "the decline to show", func() bool { tt.Frame(); return tt.HasText(locales.RemoteFirewallNotChanged()) })
	if n := len(rs.asked("remote.firewallCheck")); n != 1 || allows.Load() != 2 {
		t.Errorf("checked %d times, allowed %d", n, allows.Load())
	}
	// A rule that blocks GoRex: where to remove it, and no Allow.
	rs.show(tt, func(st *rex.RemoteStatus) { st.ReachableFirewall = "blockRule" })
	if !tt.HasText(locales.RemoteFirewallBlockRule()) || tt.HasText(allow) {
		t.Errorf("block rule; texts %q", tt.Texts())
	}
	rs.show(tt, func(st *rex.RemoteStatus) { st.ReachableFirewall = "" })
	if tt.HasText(line) || tt.HasText(locales.RemoteFirewallBlockRule()) {
		t.Errorf("a firewall line shows once allowed; texts %q", tt.Texts())
	}
}

// TestDirectAddress: while Reachable at runs, the second address is
// offered in Show Details, hidden as the first is; off, it is not.
// Devices keeps one Rex Go QR button instead of a separate Direct QR one.
func TestDirectAddress(t *testing.T) {
	_, tt, rs := serverPage(t, rex.RemoteStatus{Enabled: true, Running: true})
	remoteUI.details = true
	tt.Frame()
	if tt.HasText(locales.RemoteDirectAddress()) || tt.HasText("Direct QR…") {
		t.Fatalf("the direct address shows with Reachable at off; texts %q", tt.Texts())
	}
	rs.show(tt, func(st *rex.RemoteStatus) { st.ReachableAt = "192.0.2.10" })
	for _, s := range []string{locales.RemoteDirectAddress(), locales.RemoteDirectAddressNote(), locales.RemoteRexGoQR()} {
		if !tt.HasText(s) {
			t.Errorf("no %q in %q", s, tt.Texts())
		}
	}
	if tt.HasText("Direct QR…") {
		t.Errorf("separate Direct QR button still shows: %q", tt.Texts())
	}
	// Each address is shown by its own button: the first one's leaves the
	// direct one hidden.
	remoteUI.reveal = true
	rs.show(tt, func(st *rex.RemoteStatus) { st.Address, st.ReachableAddress = "tcFIRSTSECRET", "tcDIRECTSECRET" })
	waitFor(t, tt, "the first address", func() bool { tt.Frame(); return tt.HasText("tcFIRSTSECRET") })
	if tt.HasText("tcDIRECTSECRET") {
		t.Error("showing the first address shows the direct one")
	}
	remoteUI.reveal = false
	// A failed relay offers none.
	rs.show(tt, func(st *rex.RemoteStatus) { st.ReachableError = "it failed" })
	if tt.HasText(locales.RemoteDirectAddress()) {
		t.Errorf("the direct address shows with the relay down; texts %q", tt.Texts())
	}
}

// TestPendingByAddress: a request by address shows its code, name and
// source; Approve and Reject ask the server by the code; with two waiting
// Approve is off and a line says to reject them all; with none the page
// is the closed one.
func TestPendingByAddress(t *testing.T) {
	now := time.Now()
	one := rex.RemoteAddrPending{Code: "123456", Name: "alice-laptop", Source: "192.0.2.20:51000", RequestedAt: now}
	_, tt, rs := serverPage(t, rex.RemoteStatus{
		Enabled: true, Running: true, Pairing: rex.RemotePairing{Open: true, ExpiresAt: now.Add(time.Minute)},
		PendingByAddress: []rex.RemoteAddrPending{one},
	})
	for _, s := range []string{"123456", "alice-laptop", locales.RemotePairAddrFrom("192.0.2.20:51000"), locales.RemotePairAddrCompare()} {
		if !tt.HasText(s) {
			t.Fatalf("no %q in %q", s, tt.Texts())
		}
	}
	if err := tt.Click(locales.RemoteApprove()); err != nil {
		t.Fatal(err)
	}
	if got := waitAsked(t, tt, rs, "remote.approve"); got[0].Code != "123456" {
		t.Errorf("approved %+v", got[0])
	}
	waitFor(t, tt, "the change to end", func() bool { return !remoteUI.busy })
	if err := tt.Click(locales.RemoteReject()); err != nil {
		t.Fatal(err)
	}
	if got := waitAsked(t, tt, rs, "remote.reject"); got[0].Code != "123456" {
		t.Errorf("rejected %+v", got[0])
	}
	waitFor(t, tt, "the change to end", func() bool { return !remoteUI.busy })

	// Two: none can be approved.
	two := one
	two.Code, two.Name = "654321", "mallory"
	rs.show(tt, func(st *rex.RemoteStatus) { st.PendingByAddress = []rex.RemoteAddrPending{one, two} })
	if !tt.HasText(locales.RemotePairAddrMany()) || tt.HasText(locales.RemotePairAddrCompare()) {
		t.Fatalf("two waiting; texts %q", tt.Texts())
	}
	n := len(rs.asked("remote.approve"))
	for i := 0; i < 2; i++ {
		_ = tt.Click(locales.RemoteApprove())
		tt.Frame()
	}
	time.Sleep(100 * time.Millisecond)
	if len(rs.asked("remote.approve")) != n {
		t.Error("Approve asked the server with two requests waiting")
	}

	// The window closed after a request ended: the normal closed state.
	rs.show(tt, func(st *rex.RemoteStatus) { st.PendingByAddress, st.Pairing = nil, rex.RemotePairing{} })
	if tt.HasText("123456") || tt.HasText(locales.RemotePairAddrMany()) || !tt.HasText(locales.RemotePairNew()) {
		t.Errorf("closed state; texts %q", tt.Texts())
	}
}

// fakeAddrPairing is a pairing by address whose answers the test gives.
type fakeAddrPairing struct {
	confirm  chan struct{} // closed to let Confirm answer
	addrs    []string
	err      error
	mismatch atomic.Int32
	closed   atomic.Int32
}

func (f *fakeAddrPairing) Confirm(ctx context.Context) ([]string, error) {
	select {
	case <-f.confirm:
		return f.addrs, f.err
	case <-ctx.Done():
		return nil, ctx.Err()
	}
}
func (f *fakeAddrPairing) Mismatch() error {
	f.mismatch.Add(1)
	return errors.New("rex: the machine may have let in an unknown device")
}
func (f *fakeAddrPairing) Close() error { f.closed.Add(1); return nil }

func fakeByAddress(t *testing.T, f *fakeAddrPairing, asked *[]string) {
	t.Helper()
	old := pairByAddress
	pairByAddress = func(ctx context.Context, addr, name string) (string, addrPairing, error) {
		*asked = append(*asked, addr+"|"+name)
		return "482913", f, nil
	}
	t.Cleanup(func() { pairByAddress = old })
}

// addByIP opens the sheet and submits an IP address.
func addByIP(t *testing.T) (*App, *ui.Tester) {
	a, tt := hostsPage(t)
	a.openAddHost()
	hostsUI.address, hostsUI.name, hostsUI.pairAs = "192.0.2.30", "office-mac", "alice-laptop"
	tt.Frame()
	if err := tt.Click("Add"); err != nil {
		t.Fatal(err)
	}
	return a, tt
}

// TestAddHostByIP: an IP address starts pairing by address: the code shows
// with the two answers; "match" waits for the approval and saves the host
// by the first address returned.
func TestAddHostByIP(t *testing.T) {
	f := &fakeAddrPairing{confirm: make(chan struct{}), addrs: []string{"tcFIRST", "tcSECOND"}}
	var asked []string
	fakeByAddress(t, f, &asked)
	a, tt := addByIP(t)
	waitFor(t, tt, "the code", func() bool { return hostsUI.stage == addCode })
	for _, s := range []string{"482913", locales.HostsCodeIntro("office-mac"), locales.HostsCodeMatch(), locales.HostsCodeDiffer()} {
		if !tt.HasText(s) {
			t.Fatalf("no %q in %q", s, tt.Texts())
		}
	}
	if len(asked) != 1 || asked[0] != "192.0.2.30|alice-laptop" {
		t.Errorf("asked %v", asked)
	}
	if len(a.hosts) != 0 {
		t.Fatal("a host was saved before the codes matched")
	}
	if err := tt.Click(locales.HostsCodeMatch()); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if !tt.HasText(locales.HostsCodeApprove("office-mac")) || tt.HasText(locales.HostsCodeMatch()) {
		t.Fatalf("waiting for the approval; texts %q", tt.Texts())
	}
	if len(a.hosts) != 0 {
		t.Fatal("a host was saved before the approval")
	}
	close(f.confirm)
	waitFor(t, tt, "the host", func() bool { return len(a.hosts) == 1 && !hostsUI.adding })
	if a.hosts[0].Address != "tcFIRST" || a.hosts[0].Name != "office-mac" {
		t.Errorf("saved %q at %q", a.hosts[0].Name, a.hosts[0].Address)
	}
	if hs, _ := loadHosts(); len(hs) != 1 || hs[0].Address != "tcFIRST" {
		t.Errorf("hosts.json has %v", hs)
	}
}

// TestAddHostByIPDiffers: "They differ" saves nothing and shows the
// warning; so does an error of the approval; Cancel closes the request.
func TestAddHostByIPDiffers(t *testing.T) {
	f := &fakeAddrPairing{confirm: make(chan struct{})}
	var asked []string
	fakeByAddress(t, f, &asked)
	a, tt := addByIP(t)
	waitFor(t, tt, "the code", func() bool { return hostsUI.stage == addCode })
	if err := tt.Click(locales.HostsCodeDiffer()); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if f.mismatch.Load() != 1 || hostsUI.stage != addForm || len(a.hosts) != 0 {
		t.Fatalf("mismatch %d, stage %v, %d hosts", f.mismatch.Load(), hostsUI.stage, len(a.hosts))
	}
	if !tt.HasText("The machine may have let in an unknown device") {
		t.Errorf("no warning in %q", tt.Texts())
	}

	// An error of the approval.
	f2 := &fakeAddrPairing{confirm: make(chan struct{}), err: errors.New("rex: the machine rejected the request, or nobody approved it in time")}
	close(f2.confirm)
	fakeByAddress(t, f2, &asked)
	a.submitHost()
	waitFor(t, tt, "the code", func() bool { return hostsUI.stage == addCode })
	tt.Click(locales.HostsCodeMatch())
	waitFor(t, tt, "the error", func() bool { return hostsUI.stage == addForm })
	if !tt.HasText("The machine rejected the request, or nobody approved it in time") || len(a.hosts) != 0 {
		t.Errorf("texts %q, %d hosts", tt.Texts(), len(a.hosts))
	}

	// Cancel closes the request.
	f3 := &fakeAddrPairing{confirm: make(chan struct{})}
	fakeByAddress(t, f3, &asked)
	a.submitHost()
	waitFor(t, tt, "the code", func() bool { return hostsUI.stage == addCode })
	if err := tt.Click(locales.RemoteCancel()); err != nil {
		t.Fatal(err)
	}
	waitFor(t, tt, "Close", func() bool { return f3.closed.Load() > 0 })
	if len(a.hosts) != 0 {
		t.Error("a host was saved")
	}
}

// TestIsIPAddress: an IP address, with a port or not, is paired by its
// code; a pasted address is not.
func TestIsIPAddress(t *testing.T) {
	for in, want := range map[string]bool{
		"192.0.2.30": true, " 192.0.2.30:7464 ": true, "[2001:db8::1]:7464": true, "2001:db8::1": true,
		"tcAbc-_9": false, "example.com": false, "": false, "/tmp/s.sock": false,
	} {
		if got := isIPAddress(in); got != want {
			t.Errorf("isIPAddress(%q) = %v", in, got)
		}
	}
	if !strings.Contains(locales.HostsBadAddress(), "IP address") {
		t.Error("the bad address message does not mention an IP address")
	}
}
