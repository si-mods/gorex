package tailnet

// What iOS asks of the device that tsnet can't do itself: follow the
// phone's network, and open its sockets again after a suspension. After
// rootshell (kitknox/trzsz-ssh-rootshell, iosbridge/tailnet.go and
// vpntunnel/tsengine/sockets.go, MIT). Both reach into tsnet's
// subsystems (Server.Sys), and into a tailcat client's (tailcatSystem),
// which are not a stable API; the tests catch a change.

import (
	"context"
	"errors"
	"net/netip"
	"reflect"
	"sync"
	"sync/atomic"
	"time"
	"unsafe"

	"gorex/internal/tailcatpool"
	"gorex/internal/tailnode"

	"github.com/tailscale/tailcat"
	"github.com/tailscale/wireguard-go/device"
	"tailscale.com/ipn"
	"tailscale.com/ipn/ipnstate"
	"tailscale.com/tsd"
	"tailscale.com/types/key"
	"tailscale.com/wgengine"
	"tailscale.com/wgengine/magicsock"
)

// noInterface names no interface. netmon ignores "", so this is how a
// lost network clears the one before.
const noInterface = "rexgo-none"

// DefaultInterfaceChanged tells the device the interface that carries
// the default route now, such as "en0" or "pdp_ip0"; "" for none. iOS
// lets no app watch the routes, so without it the device keeps using a
// network that is gone.
func DefaultInterfaceChanged(name string) {
	setDefaultInterface(ifName(name))
	systems := tailcatSystems()
	if n, err := running(); err == nil {
		systems = append(systems, systemPeers{sys: n.Sys()})
	}
	for _, s := range systems {
		if m, ok := s.sys.NetMon.GetOK(); ok {
			m.InjectEvent()
		}
	}
}

func ifName(name string) string {
	if name == "" {
		return noInterface
	}
	return name
}

var (
	// resetWait bounds each step of a reset.
	resetWait = 10 * time.Second
	// unstickEvery is how often a close that waits is helped along.
	unstickEvery = 250 * time.Millisecond
)

// ResetTailcat opens the UDP sockets of each started tailcat client anew
// and warms its relay/disco path in the background, without waiting for
// the built-in Tailscale device.
func ResetTailcat() {
	resetTailcat()()
}

// ResetTailnet opens the UDP sockets of the built-in Tailscale device
// anew and warms online peers' disco paths in the background, without
// waiting for tailcat clients. A device that doesn't run yet is left
// alone. It fails when the device runs and its reset didn't finish in
// time; the device then needs a new start.
func ResetTailnet() error {
	n, err := running()
	if err != nil {
		return nil // no device to reset
	}
	ctx, done := context.WithTimeout(context.Background(), 5*time.Second)
	st, _ := n.StatusWithPeers(ctx)
	done()
	if st != nil && st.BackendState != ipn.Running.String() {
		return nil
	}
	var peers []key.NodePublic
	if st != nil {
		peers = st.Peers()
	}
	err = resetSockets(n.Sys(), peers)
	if errors.Is(err, errStuck) {
		mu.Lock()
		if node == n {
			stuck = true
		}
		mu.Unlock()
		return err
	}
	if err == nil && st != nil {
		go warmTailnetPeers(n, st)
	}
	return err
}

// warmTailnetPeers starts disco path discovery to online tailnet peers
// after a socket reset so the first dial finds a live path sooner.
func warmTailnetPeers(n *tailnode.Node, st *ipnstate.Status) {
	const maxWarm = 4
	warmed := 0
	for _, p := range st.Peer {
		if warmed >= maxWarm {
			return
		}
		if p == nil || !p.Online || len(p.TailscaleIPs) == 0 {
			continue
		}
		var ip netip.Addr
		for _, a := range p.TailscaleIPs {
			if a.Is4() {
				ip = a
				break
			}
		}
		if !ip.IsValid() {
			ip = p.TailscaleIPs[0]
		}
		warmed++
		go func(dst netip.Addr) {
			ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
			defer cancel()
			_, _ = n.Ping(ctx, dst, 0)
		}(ip)
	}
}

// ResetSockets opens the UDP sockets of the device and of the tailcat
// clients anew, side by side.
func ResetSockets() error {
	tailcatDone := resetTailcat()
	defer tailcatDone()
	return ResetTailnet()
}

// errStuck is a reset that didn't finish: a goroutine still waits on
// WireGuard's bind, holding its lock, and closing the device would wait
// for it too.
var errStuck = errors.New("socket reset is stuck")

// resetSockets closes WireGuard's bind, has magicsock open new sockets and
// opens the bind on them, which starts new receive loops; an update alone
// would read the old sockets. Only the bind restarts: the peers keep their
// sessions. Staged packets for peers may be dropped.
func resetSockets(sys *tsd.System, peers []key.NodePublic) error {
	mc, ok := sys.MagicSock.GetOK()
	e, ok2 := sys.Engine.GetOK()
	if !ok || !ok2 {
		return errors.New("tailnet not running")
	}
	dev, err := wireguardDevice(e)
	if err != nil {
		return err
	}
	var staged []*device.Peer
	for _, k := range peers {
		if p := dev.LookupPeer(device.NoisePublicKey(k.Raw32())); p != nil {
			staged = append(staged, p)
		}
	}
	// Close the old UDP sockets and flush staged packets right away so
	// receive loops exit without waiting for the first unstickEvery tick.
	// Keep unstick on the ticker in case a racing rebind hands out a new
	// socket while BindClose waits.
	unstick := func() {
		closeSockets(mc)
		for _, p := range staged {
			p.FlushStagedPackets()
		}
	}
	unstick()
	if err := await(func() error { dev.BindClose(); return nil }, unstick); err != nil {
		return err
	}
	mc.Rebind()
	if err := await(dev.BindUpdate, nil); err != nil {
		return err
	}
	mc.ReSTUN("rexgo-foreground")
	return nil
}

// await runs fn and returns its error, or errStuck when it doesn't return
// within resetWait, calling unstick, when given, every unstickEvery
// meanwhile.
func await(fn func() error, unstick func()) error {
	done := make(chan error, 1)
	go func() { done <- fn() }()
	tick := time.NewTicker(unstickEvery)
	defer tick.Stop()
	deadline := time.After(resetWait)
	for {
		select {
		case err := <-done:
			return err
		case <-tick.C:
			if unstick != nil {
				unstick()
			}
		case <-deadline:
			return errStuck
		}
	}
}

// wireguardDevice is the engine's WireGuard device, an unexported field.
func wireguardDevice(e wgengine.Engine) (*device.Device, error) {
	v := reflect.ValueOf(e)
	if v.Kind() != reflect.Pointer || v.Elem().Kind() != reflect.Struct {
		return nil, errors.New("no WireGuard device")
	}
	f := v.Elem().FieldByName("wgdev")
	if !f.IsValid() || f.Type() != reflect.TypeFor[*device.Device]() {
		return nil, errors.New("no WireGuard device")
	}
	dev := *(**device.Device)(unsafe.Pointer(f.UnsafeAddr()))
	if dev == nil {
		return nil, errors.New("no WireGuard device")
	}
	return dev, nil
}

// closeSockets closes magicsock's UDP sockets, unexported fields, without
// replacing them, which ends a receive loop reading them.
func closeSockets(mc *magicsock.Conn) {
	v := reflect.ValueOf(mc).Elem()
	for _, name := range []string{"pconn4", "pconn6"} {
		f := v.FieldByName(name)
		if f.IsValid() && f.Type() == reflect.TypeFor[magicsock.RebindingUDPConn]() {
			(*magicsock.RebindingUDPConn)(unsafe.Pointer(f.UnsafeAddr())).Close()
		}
	}
}

// systemPeers is an engine's subsystems and its peers.
type systemPeers struct {
	addr  string
	p     *tailcatpool.Entry
	sys   *tsd.System
	peers []key.NodePublic
}

// resetTailcat starts resetting the sockets of each started tailcat
// client, each on its own, and returns a function that waits for them.
// One stuck leaves the pool and closes by itself; the next dial makes
// another. A client whose sockets come back is cold again: its next
// dial gets the full bound, as a fresh client's, not the three seconds
// a try gets — a try tells a restarted server, and a suspension is not
// one. And warm starts it back to a path, so the dial that comes finds
// the relay connection and the handshake already made.
func resetTailcat() (wait func()) {
	var wg sync.WaitGroup
	for _, s := range tailcatSystems() {
		wg.Go(func() {
			tcPool.MarkCold(s.addr, s.p)
			if errors.Is(resetSockets(s.sys, s.peers), errStuck) {
				tcPool.Evict(s.addr, s.p)
				return
			}
			tailcatWarms.Add(1)
			go warm(s.p)
		})
	}
	return wg.Wait
}

// tailcatWarms counts the clients a socket reset started to warm; a test
// reads it.
var tailcatWarms atomic.Int64

// warm starts a reset client back to a path, ahead of the dial that asks
// for it: the meow ping opens the relay connection anew and has the
// server add the client as a peer again, as it must for a server
// restarted in the suspension, and the disco ping finds a path and
// shakes hands. The dial that follows only sends.
func warm(p *tailcatpool.Entry) {
	ctx, cancel := context.WithTimeout(context.Background(), tailcatDial)
	defer cancel()
	if _, err := p.Client().Ping(ctx); err != nil {
		return
	}
	_, _ = p.Client().DiscoPing(ctx)
}

// tailcatSystems is the subsystems of each started tailcat client, with
// its server as its peer.
func tailcatSystems() []systemPeers {
	clients := tcPool.Snapshot()
	var systems []systemPeers
	for addr, p := range clients {
		sys := tailcatSystem(p.Client())
		if sys == nil {
			continue
		}
		s := systemPeers{addr: addr, p: p, sys: sys}
		if ci, err := tailcat.ParseAddr(tailcat.Addr(addr)); err == nil {
			s.peers = []key.NodePublic{ci.ServerPublic.NodePublic}
		}
		systems = append(systems, s)
	}
	return systems
}

// tailcatSystem is a started tailcat client's subsystems, unexported:
// Client.lb.sys, read once Client.started says Client.lb is set. nil for a
// client not started, or starting now, whose sockets are new.
func tailcatSystem(c *tailcat.Client) *tsd.System {
	v := reflect.ValueOf(c).Elem()
	mu, started, lb := v.FieldByName("startMu"), v.FieldByName("started"), v.FieldByName("lb")
	if !mu.IsValid() || mu.Type() != reflect.TypeFor[sync.Mutex]() ||
		!started.IsValid() || started.Kind() != reflect.Bool ||
		!lb.IsValid() || lb.Kind() != reflect.Pointer || lb.Type().Elem().Kind() != reflect.Struct {
		return nil
	}
	sf, ok := lb.Type().Elem().FieldByName("sys")
	if !ok || sf.Type != reflect.TypeFor[tsd.System]() {
		return nil
	}
	m := (*sync.Mutex)(unsafe.Pointer(mu.UnsafeAddr()))
	if !m.TryLock() {
		return nil
	}
	on := *(*bool)(unsafe.Pointer(started.UnsafeAddr()))
	p := *(*unsafe.Pointer)(unsafe.Pointer(lb.UnsafeAddr()))
	m.Unlock()
	if !on || p == nil {
		return nil
	}
	return (*tsd.System)(unsafe.Add(p, sf.Offset))
}
