//go:build windows

package rex

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"os"
	"os/user"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/tailscale/go-winio"
	"golang.org/x/crypto/ssh"
	"golang.org/x/crypto/ssh/agent"
	"golang.org/x/crypto/ssh/knownhosts"
)

const winSSHAgentPipe = `\\.\pipe\openssh-ssh-agent`

// Test hooks for deterministic unit tests without touching the host's ~/.ssh.
var (
	winInspectSSHConfig = InspectSSHConfig
	winDialAgentPipe    = func(ctx context.Context) (net.Conn, error) {
		dctx, cancel := context.WithTimeout(ctx, 2*time.Second)
		defer cancel()
		return winio.DialPipeContext(dctx, winSSHAgentPipe)
	}
)

// streamLocalMsg is the payload of an OpenSSH direct-streamlocal@openssh.com
// channel open (matching ios/tailnet/ssh.go and OpenSSH PROTOCOL §2.4).
type streamLocalMsg struct {
	SocketPath string
	Reserved0  string
	Reserved1  uint32
}

type winSSHTunnel struct {
	mu     sync.Mutex
	addr   SSHAddress
	client *ssh.Client
}

type winSSHPool struct {
	mu      sync.Mutex
	tunnels map[string]*winSSHTunnel
}

var defaultWinSSHPool = &winSSHPool{tunnels: map[string]*winSSHTunnel{}}

// CloseSSHHost closes the pooled SSH connection for rawAddr, if any.
func CloseSSHHost(rawAddr string) {
	addr, err := ParseSSHAddress(rawAddr)
	if err != nil {
		return
	}
	key := addr.Canonical()
	defaultWinSSHPool.mu.Lock()
	t := defaultWinSSHPool.tunnels[key]
	delete(defaultWinSSHPool.tunnels, key)
	defaultWinSSHPool.mu.Unlock()
	if t != nil {
		t.close()
	}
}

// CloseAllSSHHosts closes every pooled Windows SSH connection.
func CloseAllSSHHosts() {
	defaultWinSSHPool.mu.Lock()
	tunnels := make([]*winSSHTunnel, 0, len(defaultWinSSHPool.tunnels))
	for k, t := range defaultWinSSHPool.tunnels {
		tunnels = append(tunnels, t)
		delete(defaultWinSSHPool.tunnels, k)
	}
	defaultWinSSHPool.mu.Unlock()
	for _, t := range tunnels {
		t.close()
	}
}

func (p *winSSHPool) get(addr SSHAddress) *winSSHTunnel {
	key := addr.Canonical()
	p.mu.Lock()
	defer p.mu.Unlock()
	if t, ok := p.tunnels[key]; ok {
		return t
	}
	t := &winSSHTunnel{addr: addr}
	p.tunnels[key] = t
	return t
}

// connectSSH connects to a remote GoRex server over ssh:// on Windows using
// an in-process golang.org/x/crypto/ssh client and OpenSSH's
// direct-streamlocal@openssh.com channel.
func connectSSH(ctx context.Context, rawAddr string) (*Client, error) {
	addr, err := ParseSSHAddress(rawAddr)
	if err != nil {
		return nil, err
	}
	t := defaultWinSSHPool.get(addr)
	conn, err := t.openStream(ctx)
	if err != nil {
		return nil, err
	}
	c := newClient(conn, func() (net.Conn, error) {
		dctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
		defer cancel()
		return t.openStream(dctx)
	})
	c.keepalive = true
	c.remote = true
	return c, nil
}

func (t *winSSHTunnel) openStream(ctx context.Context) (net.Conn, error) {
	client, err := t.ensure(ctx)
	if err != nil {
		return nil, err
	}
	conn, err := t.dial(ctx, client)
	if err == nil {
		return conn, nil
	}
	// Stale SSH connection or endpoint; reset and retry once.
	t.resetIf(client)
	client, err = t.ensure(ctx)
	if err != nil {
		return nil, err
	}
	conn, err = t.dial(ctx, client)
	if err != nil {
		t.resetIf(client)
		return nil, err
	}
	return conn, nil
}

// dial opens a stream to the server: its Unix socket, or the loopback TCP
// listener in ssh-tcp.json when its sshd cannot open a socket, as
// Win32-OpenSSH's cannot. The endpoint is asked for each time, so a
// restarted server's new port and token are picked up.
func (t *winSSHTunnel) dial(ctx context.Context, client *ssh.Client) (net.Conn, error) {
	sock := t.addr.Socket
	if sock == "" {
		cfg, _ := winInspectSSHConfig(ctx, t.addr)
		ep, err := discoverWinEndpoint(ctx, client, cfg, t.addr)
		if err != nil {
			return nil, err
		}
		if sock = ep.unix; sock == "" {
			return dialSSHTCP(client, ep)
		}
	}
	conn, err := dialStreamLocal(ctx, client, sock)
	if err != nil {
		return nil, fmt.Errorf("rex: opening ssh streamlocal %s on %s: %w", sock, t.addr.Host, err)
	}
	return conn, nil
}

func (t *winSSHTunnel) ensure(ctx context.Context) (*ssh.Client, error) {
	t.mu.Lock()
	defer t.mu.Unlock()

	if t.client != nil {
		return t.client, nil
	}
	t.closeLocked()

	cfg, _ := winInspectSSHConfig(ctx, t.addr)
	host := cfg.Hostname
	if host == "" {
		host = t.addr.Host
	}
	port := t.addr.Port
	if port == 0 {
		port = cfg.Port
	}
	if port == 0 {
		port = 22
	}
	username := t.addr.User
	if username == "" {
		username = cfg.User
	}
	if username == "" {
		username = currentOSUser()
	}

	hostKeyCB, err := winHostKeyCallback(cfg.UserKnownHostsFiles)
	if err != nil {
		return nil, err
	}

	authMethods, closeAgent := winSSHAuthMethods(ctx, cfg.IdentityFiles)
	defer closeAgent()
	if len(authMethods) == 0 {
		return nil, fmt.Errorf("%w (no keys in ssh-agent or ~/.ssh)", ErrSSHAuthUnsupported)
	}

	targetAddr := net.JoinHostPort(host, strconv.Itoa(port))
	rawConn, err := (&net.Dialer{Timeout: 10 * time.Second}).DialContext(ctx, "tcp", targetAddr)
	if err != nil {
		return nil, fmt.Errorf("rex: dialing ssh %s: %w", targetAddr, err)
	}
	stop := context.AfterFunc(ctx, func() { _ = rawConn.Close() })
	sshCfg := &ssh.ClientConfig{
		User:            username,
		Auth:            authMethods,
		HostKeyCallback: hostKeyCB,
		Timeout:         15 * time.Second,
	}
	cc, chans, reqs, err := ssh.NewClientConn(rawConn, targetAddr, sshCfg)
	stop()
	if err != nil {
		_ = rawConn.Close()
		if errors.Is(err, ErrSSHHostKeyChanged) || errors.Is(err, ErrSSHHostKeyUnknown) {
			return nil, err
		}
		if strings.Contains(err.Error(), "unable to authenticate") {
			return nil, fmt.Errorf("%w: %v", ErrSSHAuthUnsupported, err)
		}
		return nil, fmt.Errorf("rex: ssh handshake %s: %w", targetAddr, err)
	}
	client := ssh.NewClient(cc, chans, reqs)
	t.client = client
	return client, nil
}

func (t *winSSHTunnel) resetIf(c *ssh.Client) {
	t.mu.Lock()
	defer t.mu.Unlock()
	if t.client == c {
		t.closeLocked()
	}
}

func (t *winSSHTunnel) close() {
	t.mu.Lock()
	defer t.mu.Unlock()
	t.closeLocked()
}

func (t *winSSHTunnel) closeLocked() {
	if t.client != nil {
		_ = t.client.Close()
		t.client = nil
	}
}

func currentOSUser() string {
	u, err := user.Current()
	if err != nil || u.Username == "" {
		return ""
	}
	// Strip Windows DOMAIN\ prefix when present.
	if idx := strings.LastIndexByte(u.Username, '\\'); idx >= 0 {
		return u.Username[idx+1:]
	}
	return u.Username
}

func expandSSHPath(p string) string {
	p = strings.TrimSpace(p)
	if p == "" {
		return ""
	}
	if p == "~" || strings.HasPrefix(p, "~/") || strings.HasPrefix(p, `~\`) {
		if home, err := os.UserHomeDir(); err == nil && home != "" {
			if p == "~" {
				return home
			}
			return filepath.Join(home, p[2:])
		}
	}
	return p
}

func winHostKeyCallback(configFiles []string) (ssh.HostKeyCallback, error) {
	candidates := make([]string, 0, len(configFiles)+2)
	for _, f := range configFiles {
		lower := strings.ToLower(strings.TrimSpace(f))
		if lower == "" || lower == "none" || lower == "/dev/null" {
			continue
		}
		candidates = append(candidates, expandSSHPath(f))
	}
	if len(candidates) == 0 {
		if home, err := os.UserHomeDir(); err == nil && home != "" {
			candidates = append(candidates, filepath.Join(home, ".ssh", "known_hosts"))
		}
	}
	if pd := os.Getenv("ProgramData"); pd != "" {
		candidates = append(candidates, filepath.Join(pd, "ssh", "ssh_known_hosts"))
	}

	var existing []string
	seen := map[string]bool{}
	for _, f := range candidates {
		if f == "" || seen[f] {
			continue
		}
		seen[f] = true
		if info, err := os.Stat(f); err == nil && !info.IsDir() {
			existing = append(existing, f)
		}
	}
	if len(existing) == 0 {
		return func(hostname string, _ net.Addr, _ ssh.PublicKey) error {
			return fmt.Errorf("%w: %s (no known_hosts file found)", ErrSSHHostKeyUnknown, hostname)
		}, nil
	}

	cb, err := knownhosts.New(existing...)
	if err != nil {
		return nil, fmt.Errorf("rex: reading known_hosts: %w", err)
	}
	return func(hostname string, remote net.Addr, key ssh.PublicKey) error {
		err := cb(hostname, remote, key)
		if err == nil {
			return nil
		}
		var ke *knownhosts.KeyError
		if errors.As(err, &ke) {
			if len(ke.Want) > 0 {
				return fmt.Errorf("%w: %s", ErrSSHHostKeyChanged, hostname)
			}
			return fmt.Errorf("%w: %s", ErrSSHHostKeyUnknown, hostname)
		}
		return err
	}, nil
}

func winSSHAuthMethods(ctx context.Context, identityFiles []string) ([]ssh.AuthMethod, func()) {
	var agentConn net.Conn
	closeAgent := func() {
		if agentConn != nil {
			_ = agentConn.Close()
		}
	}

	var signers []ssh.Signer
	seenKeys := map[string]bool{}
	addSigner := func(s ssh.Signer) {
		if s == nil {
			return
		}
		k := string(s.PublicKey().Marshal())
		if seenKeys[k] {
			return
		}
		seenKeys[k] = true
		signers = append(signers, s)
	}

	if conn, err := winDialAgentPipe(ctx); err == nil {
		agentConn = conn
		ag := agent.NewClient(conn)
		if agSigners, err := ag.Signers(); err == nil {
			for _, s := range agSigners {
				addSigner(s)
			}
		}
	}

	paths := make([]string, 0, len(identityFiles)+3)
	for _, f := range identityFiles {
		paths = append(paths, expandSSHPath(f))
	}
	if len(paths) == 0 {
		if home, err := os.UserHomeDir(); err == nil && home != "" {
			paths = append(paths,
				filepath.Join(home, ".ssh", "id_ed25519"),
				filepath.Join(home, ".ssh", "id_ecdsa"),
				filepath.Join(home, ".ssh", "id_rsa"),
			)
		}
	}

	seenPaths := map[string]bool{}
	for _, p := range paths {
		if p == "" || seenPaths[p] {
			continue
		}
		seenPaths[p] = true
		data, err := os.ReadFile(p)
		if err != nil {
			continue
		}
		signer, err := ssh.ParsePrivateKey(data)
		if err != nil {
			// Passphrase-protected or unreadable key: skip non-interactively.
			continue
		}
		addSigner(signer)
	}

	// golang.org/x/crypto/ssh tries at most one AuthMethod per method name
	// ("publickey"), so agent and IdentityFile signers must be combined here.
	if len(signers) == 0 {
		return nil, closeAgent
	}
	return []ssh.AuthMethod{ssh.PublicKeys(signers...)}, closeAgent
}

// sshEndpoint is where the server of an ssh:// host listens: its Unix
// socket, or the loopback TCP listener of ssh-tcp.json.
type sshEndpoint struct {
	unix  string
	port  int
	token string
}

// discoverWinEndpoint asks for a Unix socket first, and for the TCP
// listener the server writes when its sshd cannot open one.
func discoverWinEndpoint(ctx context.Context, client *ssh.Client, cfg SSHConfig, addr SSHAddress) (sshEndpoint, error) {
	if sock, err := discoverWinRemoteSocket(ctx, client, cfg, addr); err == nil && sock != "" {
		return sshEndpoint{unix: sock}, nil
	}
	if info, err := discoverWinSSHTCP(ctx, client); err == nil {
		return sshEndpoint{port: info.Port, token: info.Token}, nil
	}
	return sshEndpoint{}, fmt.Errorf("%w on %s (start GoRex on the host, or give /path/to/server.sock in the ssh:// address)", ErrSSHNoSocket, cfg.effectiveTarget(addr))
}

func discoverWinSSHTCP(ctx context.Context, client *ssh.Client) (sshTCPInfo, error) {
	for _, command := range []string{sshTCPWinProbe, sshTCPUnixProbe} {
		out, err := runSSHCommand(ctx, client, command)
		if err != nil {
			continue
		}
		if info, ok := parseSSHTCP(out); ok {
			return info, nil
		}
	}
	return sshTCPInfo{}, ErrSSHNoSocket
}

// dialSSHTCP reaches the server's loopback listener through the SSH
// session (OpenSSH's direct-tcpip channel, as ssh -L forwards) and sends
// the token it demands first.
func dialSSHTCP(client *ssh.Client, ep sshEndpoint) (net.Conn, error) {
	conn, err := client.Dial("tcp", net.JoinHostPort("127.0.0.1", strconv.Itoa(ep.port)))
	if err != nil {
		return nil, fmt.Errorf("rex: opening ssh tcp 127.0.0.1:%d: %w", ep.port, err)
	}
	if _, err := io.WriteString(conn, ep.token+"\n"); err != nil {
		conn.Close()
		return nil, fmt.Errorf("rex: sending the ssh token: %w", err)
	}
	return conn, nil
}

// discoverWinRemoteSocket finds the first GoRex or Rex Unix socket on the
// host, by the shell probe. A host whose sshd opens no socket, or whose
// GoRex is newer than the socket, has none.
func discoverWinRemoteSocket(ctx context.Context, client *ssh.Client, cfg SSHConfig, addr SSHAddress) (string, error) {
	out, err := runSSHCommand(ctx, client, remoteSocketProbe)
	if err != nil {
		return "", fmt.Errorf("%w on %s (start GoRex on the host or specify /path/to/server.sock in the ssh:// address)", ErrSSHNoSocket, cfg.effectiveTarget(addr))
	}
	sock := strings.TrimSpace(string(out))
	if sock == "" || !strings.HasPrefix(sock, "/") {
		return "", fmt.Errorf("%w on %s", ErrSSHNoSocket, cfg.effectiveTarget(addr))
	}
	return sock, nil
}

// runSSHCommand runs a command on the host and returns its output.
func runSSHCommand(ctx context.Context, client *ssh.Client, command string) ([]byte, error) {
	sess, err := client.NewSession()
	if err != nil {
		return nil, fmt.Errorf("rex: starting ssh discovery session: %w", err)
	}
	defer sess.Close()
	stop := context.AfterFunc(ctx, func() { _ = sess.Close() })
	defer stop()
	var out bytes.Buffer
	sess.Stdout = &out
	if err := sess.Run(command); err != nil {
		return nil, err
	}
	return out.Bytes(), nil
}

func dialStreamLocal(ctx context.Context, client *ssh.Client, socket string) (net.Conn, error) {
	type res struct {
		ch  ssh.Channel
		err error
	}
	done := make(chan res, 1)
	go func() {
		ch, reqs, err := client.OpenChannel("direct-streamlocal@openssh.com", ssh.Marshal(&streamLocalMsg{SocketPath: socket}))
		if err == nil {
			go ssh.DiscardRequests(reqs)
			go func() { _, _ = io.Copy(io.Discard, ch.Stderr()) }()
		}
		done <- res{ch: ch, err: err}
	}()
	select {
	case r := <-done:
		if r.err != nil {
			return nil, r.err
		}
		return &sshChanConn{
			Channel: r.ch,
			laddr:   client.LocalAddr(),
			raddr:   client.RemoteAddr(),
		}, nil
	case <-ctx.Done():
		go func() {
			if r := <-done; r.err == nil {
				_ = r.ch.Close()
			}
		}()
		return nil, ctx.Err()
	}
}

type sshChanConn struct {
	ssh.Channel
	laddr, raddr net.Addr
}

func (c *sshChanConn) LocalAddr() net.Addr              { return c.laddr }
func (c *sshChanConn) RemoteAddr() net.Addr             { return c.raddr }
func (c *sshChanConn) SetDeadline(time.Time) error      { return nil }
func (c *sshChanConn) SetReadDeadline(time.Time) error  { return nil }
func (c *sshChanConn) SetWriteDeadline(time.Time) error { return nil }
