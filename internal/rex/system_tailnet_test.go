package rex

import (
	"bufio"
	"context"
	"encoding/json"
	"io"
	"net"
	"net/netip"
	"testing"
	"time"

	"tailscale.com/client/tailscale/apitype"
	"tailscale.com/ipn/ipnstate"
	"tailscale.com/tailcfg"
	"tailscale.com/types/key"
)

type tailnetTestAPI struct {
	who *apitype.WhoIsResponse
}

func (a tailnetTestAPI) WhoIs(context.Context, string) (*apitype.WhoIsResponse, error) {
	return a.who, nil
}

func (tailnetTestAPI) Status(context.Context) (*ipnstate.Status, error) {
	panic("unexpected Status call")
}

func TestSystemTailnetRequiresLiveVerifiedIdentity(t *testing.T) {
	for _, test := range []struct {
		name    string
		user    tailcfg.UserID
		node    tailcfg.StableNodeID
		tags    []string
		expired bool
		want    bool
	}{
		{name: "same account", user: 42, node: "node-a", want: true},
		{name: "another account", user: 43, node: "node-a"},
		{name: "reassigned IP", user: 42, node: "node-b"},
		{name: "tagged device", user: 42, node: "node-a", tags: []string{"tag:server"}},
		{name: "expired discovery state", user: 42, node: "node-a", expired: true},
	} {
		t.Run(test.name, func(t *testing.T) {
			ip := netip.MustParseAddr("100.100.100.42")
			p := tailnetPeer{id: "node-a", ip: ip}
			snap := &tailnetSnapshot{scope: "net", user: 42, byIP: map[netip.Addr]tailnetPeer{ip: p}, expires: time.Now().Add(time.Minute)}
			if test.expired {
				snap.expires = time.Now().Add(-time.Second)
			}
			who := &apitype.WhoIsResponse{
				Node:        &tailcfg.Node{User: test.user, StableID: test.node, Tags: test.tags, Addresses: []netip.Prefix{netip.PrefixFrom(ip, 32)}},
				UserProfile: &tailcfg.UserProfile{ID: test.user},
			}
			remote, client := net.Pipe()
			defer client.Close()
			client.SetDeadline(time.Now().Add(time.Second))
			tailnet := &systemTailnet{api: tailnetTestAPI{who}, ctx: context.Background(), snap: snap, slots: make(chan struct{}, 1)}
			tailnet.slots <- struct{}{}
			go tailnet.admit(nil, snap, nil, remote, p, "100.100.100.42:12345")
			if _, err := io.WriteString(client, tailnetProbe); err != nil {
				t.Fatal(err)
			}
			got := make([]byte, len(tailnetGreeting()))
			_, err := io.ReadFull(client, got)
			if test.want {
				if err != nil || string(got) != tailnetGreeting() {
					t.Fatalf("probe = %q, %v", got, err)
				}
			} else if err != io.EOF {
				t.Fatalf("unauthorized probe = %q, %v; want closed connection", got, err)
			}
		})
	}
}

func TestSystemTailnetRevokesBothSidesOfBroker(t *testing.T) {
	remote, rp := net.Pipe()
	defer rp.Close()
	local, lp := net.Pipe()
	defer lp.Close()
	tailnet := &systemTailnet{links: map[net.Conn]tailnetLink{remote: {local: local}}}
	tailnet.replace(nil, nil)
	for _, c := range []net.Conn{rp, lp} {
		c.SetReadDeadline(time.Now().Add(time.Second))
		if _, err := c.Read(make([]byte, 1)); err != io.EOF {
			t.Fatalf("read after revocation: %v; want EOF", err)
		}
	}
}

// TestSystemTailnetKeepsLinksOnFailedRead keeps a slow or failed status
// read from ending sessions: only a run of failures means the tailnet is
// gone.
func TestSystemTailnetKeepsLinksOnFailedRead(t *testing.T) {
	remote, rp := net.Pipe()
	defer rp.Close()
	defer remote.Close()
	tailnet := &systemTailnet{links: map[net.Conn]tailnetLink{remote: {}}}
	tailnet.noteFailure()
	if _, ok := tailnet.links[remote]; !ok {
		t.Fatal("one failed read closed the link")
	}
	for range tailnetFailures - 1 {
		tailnet.noteFailure()
	}
	if _, ok := tailnet.links[remote]; ok {
		t.Fatal("a run of failed reads left the link")
	}
}

// TestRemoteEnabledIgnoresAnIdleBroker keeps the server's idle exit: the
// broker listening on the tailnet is not a remote client.
func TestRemoteEnabledIgnoresAnIdleBroker(t *testing.T) {
	s := &Server{}
	s.rem.tailnet = &systemTailnet{links: map[net.Conn]tailnetLink{}}
	if s.remoteEnabled() {
		t.Fatal("an idle tailnet broker kept the server from exiting when idle")
	}
	remote, rp := net.Pipe()
	defer rp.Close()
	defer remote.Close()
	s.rem.tailnet.links[remote] = tailnetLink{}
	if !s.remoteEnabled() {
		t.Fatal("an attached tailnet client did not keep the server")
	}
}

// TestConnectTailnetTakesAnyVersion takes a greeting of another protocol
// version, which the Hello that follows tells, and refuses what is none.
// Its own stays the one that servers up to 0.21 take.
func TestConnectTailnetTakesAnyVersion(t *testing.T) {
	if g := tailnetGreeting(); g != "gorex-tailnet/1 ok 3\n" {
		t.Fatalf("greeting %q: servers up to 0.21 refuse it", g)
	}
	t.Setenv("GOREX_DIR", t.TempDir())
	ln, err := net.Listen("unix", SocketPath())
	if err != nil {
		t.Fatal(err)
	}
	defer ln.Close()
	for greeting, want := range map[string]bool{
		tailnetReady + "3\n":            true,
		tailnetReady + "4\n":            true,
		"gorex-tailnet/1 no 3\n":        false,
		`{"error":"unknown op"}` + "\n": false,
	} {
		go func() {
			c, err := ln.Accept()
			if err != nil {
				return
			}
			defer c.Close()
			bufio.NewReader(c).ReadString('\n')
			io.WriteString(c, greeting)
			io.Copy(io.Discard, c)
		}()
		ctx, cancel := context.WithTimeout(context.Background(), time.Second)
		c, err := connectTailnet(ctx, "node")
		cancel()
		if (err == nil) != want {
			t.Errorf("greeting %q: %v; want accepted %v", greeting, err, want)
		}
		if c != nil {
			c.Close()
		}
	}
}

func TestSystemTailnetIntroduce(t *testing.T) {
	t.Setenv("GOREX_DIR", t.TempDir())
	clientKey := key.NewNode().Public().String()
	const serverAddr = "tc-example-server-addr-123"

	makeServer := func() *Server {
		s := &Server{}
		s.rem.cfg.Enabled = true
		s.rem.addr = serverAddr
		return s
	}

	run := func(t *testing.T, s *Server, user tailcfg.UserID, tags []string, req tailnetIntroRequest) (tailnetIntroResponse, error) {
		t.Helper()
		ip := netip.MustParseAddr("100.100.100.42")
		p := tailnetPeer{id: "node-a", ip: ip, name: "alice-ipad"}
		snap := &tailnetSnapshot{scope: "net", user: 42, byIP: map[netip.Addr]tailnetPeer{ip: p}, expires: time.Now().Add(time.Minute)}
		who := &apitype.WhoIsResponse{
			Node:        &tailcfg.Node{User: user, StableID: "node-a", Tags: tags, Addresses: []netip.Prefix{netip.PrefixFrom(ip, 32)}},
			UserProfile: &tailcfg.UserProfile{ID: user},
		}
		remote, client := net.Pipe()
		defer client.Close()
		client.SetDeadline(time.Now().Add(time.Second))
		tailnet := &systemTailnet{api: tailnetTestAPI{who}, ctx: context.Background(), snap: snap, slots: make(chan struct{}, 1)}
		tailnet.slots <- struct{}{}
		go tailnet.admit(s, snap, nil, remote, p, "100.100.100.42:12345")
		payload, _ := json.Marshal(req)
		if _, err := io.WriteString(client, tailnetIntroduce); err != nil {
			return tailnetIntroResponse{}, err
		}
		_, _ = io.WriteString(client, string(payload)+"\n")
		br := bufio.NewReader(client)
		greeting, err := br.ReadString('\n')
		if err != nil {
			return tailnetIntroResponse{}, err
		}
		if greeting != tailnetGreeting() {
			t.Fatalf("greeting = %q, want %q", greeting, tailnetGreeting())
		}
		line, err := br.ReadBytes('\n')
		if err != nil {
			return tailnetIntroResponse{}, err
		}
		var resp tailnetIntroResponse
		if err := json.Unmarshal(line, &resp); err != nil {
			t.Fatalf("unmarshal resp %q: %v", line, err)
		}
		return resp, nil
	}

	t.Run("same user matching address admits key", func(t *testing.T) {
		s := makeServer()
		resp, err := run(t, s, 42, nil, tailnetIntroRequest{Key: clientKey, Name: "Alice iPad", Address: serverAddr})
		if err != nil {
			t.Fatalf("introduce failed: %v", err)
		}
		if !resp.Match || resp.Address != serverAddr {
			t.Fatalf("resp = %+v, want match with %q", resp, serverAddr)
		}
		if !s.rem.allowedLocked(clientKey) {
			t.Fatalf("clientKey was not added to allowlist")
		}
	})

	t.Run("mismatched address does not admit key", func(t *testing.T) {
		s := makeServer()
		resp, err := run(t, s, 42, nil, tailnetIntroRequest{Key: clientKey, Name: "Alice iPad", Address: "tc-other-server"})
		if err != nil {
			t.Fatalf("introduce failed: %v", err)
		}
		if resp.Match {
			t.Fatalf("resp.Match = true, want false")
		}
		if s.rem.allowedLocked(clientKey) {
			t.Fatalf("clientKey should not be added for mismatched address")
		}
	})

	t.Run("other account or tagged device rejected", func(t *testing.T) {
		for _, tc := range []struct {
			name string
			user tailcfg.UserID
			tags []string
		}{
			{"other user", 99, nil},
			{"tagged", 42, []string{"tag:ci"}},
		} {
			t.Run(tc.name, func(t *testing.T) {
				s := makeServer()
				_, err := run(t, s, tc.user, tc.tags, tailnetIntroRequest{Key: clientKey, Name: "Alice iPad", Address: serverAddr})
				if err != io.EOF {
					t.Fatalf("err = %v, want io.EOF", err)
				}
				if s.rem.allowedLocked(clientKey) {
					t.Fatalf("unauthorized peer added to allowlist")
				}
			})
		}
	})
}
