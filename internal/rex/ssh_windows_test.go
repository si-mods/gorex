//go:build windows

package rex

import (
	"bufio"
	"bytes"
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"encoding/json"
	"encoding/pem"
	"errors"
	"fmt"
	"io"
	"net"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"golang.org/x/crypto/ssh"
	"golang.org/x/crypto/ssh/agent"
	"golang.org/x/crypto/ssh/knownhosts"
)

type fakeSSHServer struct {
	addr       string
	host       string
	port       int
	hostSigner ssh.Signer
	allowedPub ssh.PublicKey
	socketPath string
	// tcpJSON is what the ssh-tcp.json probe prints, and tcpToken what a
	// direct-tcpip client must send first; no socket when socketPath is "".
	tcpJSON  string
	tcpToken string
	rexAddr  string
	ln       net.Listener
}

func startFakeSSHServer(t *testing.T, allowedPub ssh.PublicKey, socketPath string, rexAddr string) *fakeSSHServer {
	t.Helper()
	_, hostPriv, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	hostSigner, err := ssh.NewSignerFromKey(hostPriv)
	if err != nil {
		t.Fatal(err)
	}

	cfg := &ssh.ServerConfig{
		PublicKeyCallback: func(_ ssh.ConnMetadata, key ssh.PublicKey) (*ssh.Permissions, error) {
			if allowedPub != nil && bytes.Equal(key.Marshal(), allowedPub.Marshal()) {
				return &ssh.Permissions{}, nil
			}
			return nil, errors.New("unauthorized")
		},
	}
	cfg.AddHostKey(hostSigner)

	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	host, portStr, _ := net.SplitHostPort(ln.Addr().String())
	port, _ := strconv.Atoi(portStr)
	s := &fakeSSHServer{
		addr:       ln.Addr().String(),
		host:       host,
		port:       port,
		hostSigner: hostSigner,
		allowedPub: allowedPub,
		socketPath: socketPath,
		rexAddr:    rexAddr,
		ln:         ln,
	}
	t.Cleanup(func() { _ = ln.Close() })

	go func() {
		for {
			c, err := ln.Accept()
			if err != nil {
				return
			}
			go s.serveConn(c, cfg)
		}
	}()
	return s
}

func (s *fakeSSHServer) serveConn(raw net.Conn, cfg *ssh.ServerConfig) {
	defer raw.Close()
	sc, chans, reqs, err := ssh.NewServerConn(raw, cfg)
	if err != nil {
		return
	}
	defer sc.Close()
	go ssh.DiscardRequests(reqs)

	for newCh := range chans {
		switch newCh.ChannelType() {
		case "session":
			ch, requests, err := newCh.Accept()
			if err != nil {
				continue
			}
			go s.handleSession(ch, requests)
		case "direct-tcpip":
			var msg directTCPIPMsg
			if err := ssh.Unmarshal(newCh.ExtraData(), &msg); err != nil {
				_ = newCh.Reject(ssh.Prohibited, "bad tcpip payload")
				continue
			}
			ch, requests, err := newCh.Accept()
			if err != nil {
				continue
			}
			go ssh.DiscardRequests(requests)
			go s.bridgeTCP(ch)
		case "direct-streamlocal@openssh.com":
			var msg streamLocalMsg
			if err := ssh.Unmarshal(newCh.ExtraData(), &msg); err != nil {
				_ = newCh.Reject(ssh.Prohibited, "bad streamlocal payload")
				continue
			}
			if msg.SocketPath != s.socketPath {
				_ = newCh.Reject(ssh.ConnectionFailed, "socket not found")
				continue
			}
			ch, requests, err := newCh.Accept()
			if err != nil {
				continue
			}
			go ssh.DiscardRequests(requests)
			go s.bridgeRex(ch)
		default:
			_ = newCh.Reject(ssh.UnknownChannelType, "unsupported channel")
		}
	}
}

func (s *fakeSSHServer) handleSession(ch ssh.Channel, reqs <-chan *ssh.Request) {
	defer ch.Close()
	for req := range reqs {
		if req.Type != "exec" {
			if req.WantReply {
				_ = req.Reply(false, nil)
			}
			continue
		}
		if req.WantReply {
			_ = req.Reply(true, nil)
		}
		var payload struct{ Command string }
		_ = ssh.Unmarshal(req.Payload, &payload)
		command := payload.Command
		exitStatus := uint32(1)
		switch {
		case strings.Contains(command, "ssh-tcp.json"):
			if s.tcpJSON != "" {
				_, _ = io.WriteString(ch, s.tcpJSON+"\n")
				exitStatus = 0
			}
		case s.socketPath != "":
			_, _ = io.WriteString(ch, s.socketPath+"\n")
			exitStatus = 0
		}
		_, _ = ch.SendRequest("exit-status", false, ssh.Marshal(struct{ Status uint32 }{exitStatus}))
		return
	}
}

// directTCPIPMsg is the payload of a direct-tcpip channel open.
type directTCPIPMsg struct {
	Host       string
	Port       uint32
	OriginHost string
	OriginPort uint32
}

// bridgeTCP takes the token a client sends first, then bridges to the
// fake rex server's TCP address.
func (s *fakeSSHServer) bridgeTCP(ch ssh.Channel) {
	defer ch.Close()
	var r io.Reader = ch
	if s.tcpToken != "" {
		br := bufio.NewReader(ch)
		line, err := br.ReadString('\n')
		if err != nil || strings.TrimSpace(line) != s.tcpToken {
			return
		}
		r = br
	}
	up, err := net.Dial("tcp", s.rexAddr)
	if err != nil {
		return
	}
	defer up.Close()
	go func() {
		_, _ = io.Copy(up, r)
		_ = up.Close()
	}()
	_, _ = io.Copy(ch, up)
}

func (s *fakeSSHServer) bridgeRex(ch ssh.Channel) {
	defer ch.Close()
	up, err := net.Dial("tcp", s.rexAddr)
	if err != nil {
		return
	}
	defer up.Close()
	go func() {
		_, _ = io.Copy(up, ch)
		_ = up.Close()
	}()
	_, _ = io.Copy(ch, up)
}

// startFakeRexHelloServer accepts one JSON line ("hello") and responds with a
// valid rex.Response containing a Hello payload.
func startFakeRexHelloServer(t *testing.T, hostName string) string {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = ln.Close() })
	go func() {
		for {
			c, err := ln.Accept()
			if err != nil {
				return
			}
			go func(conn net.Conn) {
				defer conn.Close()
				dec := json.NewDecoder(conn)
				enc := json.NewEncoder(conn)
				for {
					var req Request
					if err := dec.Decode(&req); err != nil {
						return
					}
					if req.Op == "hello" {
						data, _ := json.Marshal(Hello{
							Version: ProtocolVersion,
							Host:    HostInfo{Name: hostName, OS: "Darwin"},
						})
						_ = enc.Encode(Response{ID: req.ID, Data: data})
					} else {
						_ = enc.Encode(Response{ID: req.ID})
					}
				}
			}(c)
		}
	}()
	return ln.Addr().String()
}

func generateTestClientKey(t *testing.T) (ed25519.PrivateKey, ssh.PublicKey, string) {
	t.Helper()
	_, priv, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	signer, err := ssh.NewSignerFromKey(priv)
	if err != nil {
		t.Fatal(err)
	}
	block, err := ssh.MarshalPrivateKey(priv, "")
	if err != nil {
		t.Fatal(err)
	}
	keyFile := filepath.Join(t.TempDir(), "id_ed25519")
	if err := os.WriteFile(keyFile, pem.EncodeToMemory(block), 0o600); err != nil {
		t.Fatal(err)
	}
	return priv, signer.PublicKey(), keyFile
}

func writeKnownHostsFile(t *testing.T, host string, port int, pub ssh.PublicKey) string {
	t.Helper()
	kh := filepath.Join(t.TempDir(), "known_hosts")
	line := knownhosts.Line([]string{knownhosts.Normalize(net.JoinHostPort(host, strconv.Itoa(port)))}, pub)
	if err := os.WriteFile(kh, []byte(line+"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	return kh
}

func TestConnectSSHWindowsEndToEndAndErrors(t *testing.T) {
	origInspect := winInspectSSHConfig
	origDialAgent := winDialAgentPipe
	t.Cleanup(func() {
		winInspectSSHConfig = origInspect
		winDialAgentPipe = origDialAgent
		CloseAllSSHHosts()
	})

	rexAddr := startFakeRexHelloServer(t, "alice-macbook")
	clientPriv, clientPub, keyFile := generateTestClientKey(t)
	srv := startFakeSSHServer(t, clientPub, "/Users/alice/Library/Application Support/GoRex/server.sock", rexAddr)
	khFile := writeKnownHostsFile(t, srv.host, srv.port, srv.hostSigner.PublicKey())

	// 1. Key file auth + socket discovery (no /socket in ssh:// URL).
	winDialAgentPipe = func(context.Context) (net.Conn, error) { return nil, errors.New("no agent") }
	winInspectSSHConfig = func(_ context.Context, addr SSHAddress) (SSHConfig, error) {
		return SSHConfig{
			Hostname:            srv.host,
			Port:                srv.port,
			User:                "alice",
			IdentityFiles:       []string{keyFile},
			UserKnownHostsFiles: []string{khFile},
		}, nil
	}

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	sshURL := fmt.Sprintf("ssh://alice@%s:%d", srv.host, srv.port)
	c, err := connectSSH(ctx, sshURL)
	if err != nil {
		t.Fatalf("connectSSH discovery failed: %v", err)
	}
	h, err := c.Hello()
	if err != nil {
		t.Fatalf("Hello() over Windows SSH failed: %v", err)
	}
	if h.Host.Name != "alice-macbook" {
		t.Fatalf("Hello().Host.Name = %q, want alice-macbook", h.Host.Name)
	}
	c.Close()
	CloseSSHHost(sshURL)

	// 2. Agent pipe auth + explicit socket path.
	ring := agent.NewKeyring()
	if err := ring.Add(agent.AddedKey{PrivateKey: clientPriv}); err != nil {
		t.Fatal(err)
	}
	winDialAgentPipe = func(context.Context) (net.Conn, error) {
		a, b := net.Pipe()
		go func() {
			defer b.Close()
			_ = agent.ServeAgent(ring, b)
		}()
		return a, nil
	}
	winInspectSSHConfig = func(_ context.Context, _ SSHAddress) (SSHConfig, error) {
		return SSHConfig{
			Hostname:            srv.host,
			Port:                srv.port,
			User:                "alice",
			UserKnownHostsFiles: []string{khFile},
		}, nil
	}
	explicitURL := fmt.Sprintf("ssh://alice@%s:%d/Users/alice/Library/Application%%20Support/GoRex/server.sock", srv.host, srv.port)
	c2, err := connectSSH(ctx, explicitURL)
	if err != nil {
		t.Fatalf("connectSSH via agent pipe failed: %v", err)
	}
	h2, err := c2.Hello()
	if err != nil || h2.Host.Name != "alice-macbook" {
		t.Fatalf("Hello() via agent pipe = (%+v, %v)", h2, err)
	}
	c2.Close()
	CloseSSHHost(explicitURL)

	// 3. Unknown host key -> ErrSSHHostKeyUnknown.
	emptyKH := filepath.Join(t.TempDir(), "known_hosts")
	if err := os.WriteFile(emptyKH, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	winInspectSSHConfig = func(_ context.Context, _ SSHAddress) (SSHConfig, error) {
		return SSHConfig{
			Hostname:            srv.host,
			Port:                srv.port,
			User:                "alice",
			IdentityFiles:       []string{keyFile},
			UserKnownHostsFiles: []string{emptyKH},
		}, nil
	}
	if _, err := connectSSH(ctx, sshURL); !errors.Is(err, ErrSSHHostKeyUnknown) {
		t.Fatalf("unknown host key err = %v, want ErrSSHHostKeyUnknown", err)
	}

	// 4. Changed host key -> ErrSSHHostKeyChanged.
	_, otherPub, _ := generateTestClientKey(t)
	wrongKH := writeKnownHostsFile(t, srv.host, srv.port, otherPub)
	winInspectSSHConfig = func(_ context.Context, _ SSHAddress) (SSHConfig, error) {
		return SSHConfig{
			Hostname:            srv.host,
			Port:                srv.port,
			User:                "alice",
			IdentityFiles:       []string{keyFile},
			UserKnownHostsFiles: []string{wrongKH},
		}, nil
	}
	if _, err := connectSSH(ctx, sshURL); !errors.Is(err, ErrSSHHostKeyChanged) {
		t.Fatalf("changed host key err = %v, want ErrSSHHostKeyChanged", err)
	}

	// 5. Unauthorized key -> ErrSSHAuthUnsupported.
	_, _, wrongKeyFile := generateTestClientKey(t)
	winDialAgentPipe = func(context.Context) (net.Conn, error) { return nil, errors.New("no agent") }
	winInspectSSHConfig = func(_ context.Context, _ SSHAddress) (SSHConfig, error) {
		return SSHConfig{
			Hostname:            srv.host,
			Port:                srv.port,
			User:                "alice",
			IdentityFiles:       []string{wrongKeyFile},
			UserKnownHostsFiles: []string{khFile},
		}, nil
	}
	if _, err := connectSSH(ctx, sshURL); !errors.Is(err, ErrSSHAuthUnsupported) {
		t.Fatalf("unauthorized key err = %v, want ErrSSHAuthUnsupported", err)
	}

	// 6. No remote socket found -> ErrSSHNoSocket.
	srvNoSock := startFakeSSHServer(t, clientPub, "", rexAddr)
	khNoSock := writeKnownHostsFile(t, srvNoSock.host, srvNoSock.port, srvNoSock.hostSigner.PublicKey())
	winInspectSSHConfig = func(_ context.Context, _ SSHAddress) (SSHConfig, error) {
		return SSHConfig{
			Hostname:            srvNoSock.host,
			Port:                srvNoSock.port,
			User:                "alice",
			IdentityFiles:       []string{keyFile},
			UserKnownHostsFiles: []string{khNoSock},
		}, nil
	}
	noSockURL := fmt.Sprintf("ssh://alice@%s:%d", srvNoSock.host, srvNoSock.port)
	if _, err := connectSSH(ctx, noSockURL); !errors.Is(err, ErrSSHNoSocket) {
		t.Fatalf("missing remote socket err = %v, want ErrSSHNoSocket", err)
	}
}

func TestConnectSSHWindowsEmptyAgentFallsBackToIdentityFile(t *testing.T) {
	origInspect := winInspectSSHConfig
	origDialAgent := winDialAgentPipe
	t.Cleanup(func() {
		winInspectSSHConfig = origInspect
		winDialAgentPipe = origDialAgent
		CloseAllSSHHosts()
	})

	rexAddr := startFakeRexHelloServer(t, "alice-macbook")
	_, clientPub, keyFile := generateTestClientKey(t)
	srv := startFakeSSHServer(t, clientPub, "/Users/alice/Library/Application Support/GoRex/server.sock", rexAddr)
	khFile := writeKnownHostsFile(t, srv.host, srv.port, srv.hostSigner.PublicKey())

	// Agent pipe is reachable (like Windows openssh-ssh-agent service) but has
	// zero identities; authentication must still try IdentityFile signers.
	emptyRing := agent.NewKeyring()
	winDialAgentPipe = func(context.Context) (net.Conn, error) {
		a, b := net.Pipe()
		go func() {
			defer b.Close()
			_ = agent.ServeAgent(emptyRing, b)
		}()
		return a, nil
	}
	winInspectSSHConfig = func(_ context.Context, _ SSHAddress) (SSHConfig, error) {
		return SSHConfig{
			Hostname:            srv.host,
			Port:                srv.port,
			User:                "alice",
			IdentityFiles:       []string{keyFile},
			UserKnownHostsFiles: []string{khFile},
		}, nil
	}

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	sshURL := fmt.Sprintf("ssh://alice@%s:%d", srv.host, srv.port)
	c, err := connectSSH(ctx, sshURL)
	if err != nil {
		t.Fatalf("connectSSH with empty agent + valid IdentityFile failed: %v", err)
	}
	defer c.Close()
	h, err := c.Hello()
	if err != nil || h.Host.Name != "alice-macbook" {
		t.Fatalf("Hello() = (%+v, %v), want alice-macbook", h, err)
	}
}

// TestWindowsSSHTCPFallback: the server writes ssh-tcp.json where its
// sshd cannot open a Unix socket, and the client reaches the loopback
// listener through direct-tcpip, sending the token first.
func TestWindowsSSHTCPFallback(t *testing.T) {
	origInspect := winInspectSSHConfig
	origDialAgent := winDialAgentPipe
	t.Cleanup(func() {
		winInspectSSHConfig = origInspect
		winDialAgentPipe = origDialAgent
		CloseAllSSHHosts()
	})

	rexAddr := startFakeRexHelloServer(t, "alice-pc")
	_, portStr, _ := net.SplitHostPort(rexAddr)
	_, clientPub, keyFile := generateTestClientKey(t)
	srv := startFakeSSHServer(t, clientPub, "", rexAddr)
	srv.tcpJSON = fmt.Sprintf(`{"port":%s,"token":"test-token"}`, portStr)
	srv.tcpToken = "test-token"
	khFile := writeKnownHostsFile(t, srv.host, srv.port, srv.hostSigner.PublicKey())

	winDialAgentPipe = func(context.Context) (net.Conn, error) { return nil, errors.New("no agent") }
	winInspectSSHConfig = func(_ context.Context, _ SSHAddress) (SSHConfig, error) {
		return SSHConfig{
			Hostname:            srv.host,
			Port:                srv.port,
			User:                "alice",
			IdentityFiles:       []string{keyFile},
			UserKnownHostsFiles: []string{khFile},
		}, nil
	}

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	sshURL := fmt.Sprintf("ssh://alice@%s:%d", srv.host, srv.port)
	c, err := connectSSH(ctx, sshURL)
	if err != nil {
		t.Fatalf("connectSSH over tcp fallback: %v", err)
	}
	h, err := c.Hello()
	if err != nil || h.Host.Name != "alice-pc" {
		t.Fatalf("Hello() over tcp fallback = (%+v, %v)", h, err)
	}
	c.Close()
	CloseSSHHost(sshURL)

	// A wrong token is refused: the channel closes and hello fails.
	srv.tcpToken = "not-the-token"
	c2, err := connectSSH(ctx, sshURL)
	if err == nil {
		if _, err := c2.Hello(); err == nil {
			t.Error("a wrong token served hello")
		}
		c2.Close()
	}
	CloseSSHHost(sshURL)
}
