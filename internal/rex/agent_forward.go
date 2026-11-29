package rex

import (
	"bufio"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"time"
)

// CapabilitySSHAgent is what a server that forwards a client's local SSH agent
// into remote sessions over the host link says it does
// (docs/NET-005-desktop-ssh-and-agent.md).
const CapabilitySSHAgent = "ssh.agent"

// SSH agent protocol v1 message types (draft-miller-ssh-agent).
const (
	sshAgentFailure           byte = 5
	sshAgentRequestIdentities byte = 11
	sshAgentSignRequest       byte = 13
	sshAgentExtension         byte = 27
)

// maxAgentFrame caps a single ssh-agent protocol v1 message payload.
const maxAgentFrame = 256 << 10

// maxAgentInflight caps concurrent local-agent proxy requests per forwarding
// tunnel so a remote host cannot pile up goroutines or file descriptors.
var maxAgentInflight = 8

// AllowedAgentRequest reports whether msgType is permitted through the SSH
// agent forwarding proxy. Key-mutating operations (add, remove, lock, unlock)
// are refused so a remote host cannot alter the user's local agent.
func AllowedAgentRequest(msgType byte) bool {
	switch msgType {
	case sshAgentRequestIdentities, sshAgentSignRequest, sshAgentExtension:
		return true
	default:
		return false
	}
}

// sshAgentReq is the JSON header line of an "ssh.agent" reverse-stream
// connection.
type sshAgentReq struct {
	Op   string `json:"op"`
	Conn string `json:"conn,omitempty"`
}

// sshAgentResp is the server's single JSON reply line to an "ssh.agent"
// request.
type sshAgentResp struct {
	Socket string `json:"socket,omitempty"`
	Error  string `json:"error,omitempty"`
}

// ResolveSSHAgentSocket returns the local SSH agent Unix socket path to dial:
// configured (with leading ~/ expanded) when non-empty, otherwise
// $SSH_AUTH_SOCK.
func ResolveSSHAgentSocket(configured string) string {
	s := strings.TrimSpace(configured)
	if s == "" {
		return strings.TrimSpace(os.Getenv("SSH_AUTH_SOCK"))
	}
	if s == "~" || strings.HasPrefix(s, "~/") {
		if home, err := os.UserHomeDir(); err == nil && home != "" {
			if s == "~" {
				return home
			}
			return filepath.Join(home, s[2:])
		}
	}
	return s
}

// SSHAgentPreset describes a well-known local SSH agent socket path for UI
// presets (system agent, 1Password, Secretive).
type SSHAgentPreset struct {
	ID   string
	Name string
	Path string
}

// KnownSSHAgentPresets returns well-known local SSH agent socket locations for
// the current OS.
func KnownSSHAgentPresets() []SSHAgentPreset {
	switch runtime.GOOS {
	case "darwin":
		return []SSHAgentPreset{
			{ID: "system", Name: "System ($SSH_AUTH_SOCK)", Path: ""},
			{ID: "1password", Name: "1Password", Path: "~/Library/Group Containers/2BUA8C4S2C.com.1password/t/agent.sock"},
			{ID: "secretive", Name: "Secretive", Path: "~/Library/Containers/com.maxgoedjen.Secretive.SecretAgent/Data/socket.ssh"},
		}
	case "linux":
		return []SSHAgentPreset{
			{ID: "system", Name: "System ($SSH_AUTH_SOCK)", Path: ""},
			{ID: "1password", Name: "1Password", Path: "~/.1password/agent.sock"},
		}
	default:
		return []SSHAgentPreset{
			{ID: "system", Name: "System ($SSH_AUTH_SOCK)", Path: ""},
		}
	}
}

// writeAgentTunnelFrame writes [uint32be reqID][uint32be len][payload] to w.
func writeAgentTunnelFrame(w io.Writer, reqID uint32, payload []byte) error {
	if len(payload) > maxAgentFrame {
		return errors.New("ssh agent frame too large")
	}
	var hdr [8]byte
	binary.BigEndian.PutUint32(hdr[0:4], reqID)
	binary.BigEndian.PutUint32(hdr[4:8], uint32(len(payload)))
	if _, err := w.Write(hdr[:]); err != nil {
		return err
	}
	if len(payload) > 0 {
		if _, err := w.Write(payload); err != nil {
			return err
		}
	}
	return nil
}

// readAgentTunnelFrame reads [uint32be reqID][uint32be len][payload] from r.
func readAgentTunnelFrame(r io.Reader) (uint32, []byte, error) {
	var hdr [8]byte
	if _, err := io.ReadFull(r, hdr[:]); err != nil {
		return 0, nil, err
	}
	reqID := binary.BigEndian.Uint32(hdr[0:4])
	n := binary.BigEndian.Uint32(hdr[4:8])
	if n > maxAgentFrame {
		return 0, nil, fmt.Errorf("ssh agent frame too large (%d bytes)", n)
	}
	payload := make([]byte, n)
	if n > 0 {
		if _, err := io.ReadFull(r, payload); err != nil {
			return 0, nil, err
		}
	}
	return reqID, payload, nil
}

// readAgentProtoFrame reads one ssh-agent protocol v1 frame:
// [uint32be len][payload].
func readAgentProtoFrame(r io.Reader) ([]byte, error) {
	var hdr [4]byte
	if _, err := io.ReadFull(r, hdr[:]); err != nil {
		return nil, err
	}
	n := binary.BigEndian.Uint32(hdr[:])
	if n == 0 || n > maxAgentFrame {
		return nil, fmt.Errorf("invalid ssh-agent message length %d", n)
	}
	payload := make([]byte, n)
	if _, err := io.ReadFull(r, payload); err != nil {
		return nil, err
	}
	return payload, nil
}

// writeAgentProtoFrame writes one ssh-agent protocol v1 frame:
// [uint32be len][payload].
func writeAgentProtoFrame(w io.Writer, payload []byte) error {
	if len(payload) == 0 || len(payload) > maxAgentFrame {
		return fmt.Errorf("invalid ssh-agent reply length %d", len(payload))
	}
	var hdr [4]byte
	binary.BigEndian.PutUint32(hdr[:], uint32(len(payload)))
	if _, err := w.Write(hdr[:]); err != nil {
		return err
	}
	_, err := w.Write(payload)
	return err
}

// SSHAgentForward is an active client-side SSH agent forwarding tunnel to a
// remote GoRex server. Closing it closes the server-side socket and removes it.
type SSHAgentForward struct {
	client *Client
	conn   net.Conn
	socket string
	done   chan struct{}
	once   sync.Once
}

// Socket returns the server-side SSH_AUTH_SOCK path created for this forward.
func (f *SSHAgentForward) Socket() string { return f.socket }

// Done is closed when the forwarding tunnel ends.
func (f *SSHAgentForward) Done() <-chan struct{} { return f.done }

// Close stops forwarding and closes the tunnel, causing the server to remove
// its server-side socket.
func (f *SSHAgentForward) Close() error {
	var err error
	f.once.Do(func() {
		f.client.untrack(f.conn)
		err = f.conn.Close()
	})
	return err
}

// StartSSHAgentForward opens an "ssh.agent" reverse-stream tunnel over c's
// existing host link (tailcat or ssh://) and proxies incoming ssh-agent
// protocol v1 requests to the local agent socket returned by localSockFn.
// The server must advertise CapabilitySSHAgent; older servers return an error.
func (c *Client) StartSSHAgentForward(localSockFn func() string) (*SSHAgentForward, error) {
	if localSockFn == nil {
		localSockFn = func() string { return ResolveSSHAgentSocket("") }
	}
	conn, err := c.dial()
	if err != nil {
		return nil, err
	}
	connID, ok := c.track(conn)
	if !ok {
		conn.Close()
		return nil, errors.New("rex: connection to the server lost")
	}
	reqBytes, err := json.Marshal(sshAgentReq{Op: "ssh.agent", Conn: connID})
	if err != nil {
		c.untrack(conn)
		conn.Close()
		return nil, err
	}
	_ = conn.SetDeadline(time.Now().Add(15 * time.Second))
	if _, err := conn.Write(append(reqBytes, '\n')); err != nil {
		c.untrack(conn)
		conn.Close()
		return nil, err
	}
	r := bufio.NewReaderSize(conn, 64<<10)
	line, err := readLine(r)
	if err != nil {
		c.untrack(conn)
		conn.Close()
		return nil, err
	}
	_ = conn.SetDeadline(time.Time{})
	var resp sshAgentResp
	if err := json.Unmarshal(line, &resp); err != nil {
		c.untrack(conn)
		conn.Close()
		return nil, fmt.Errorf("rex: ssh.agent bad response: %w", err)
	}
	if resp.Error != "" {
		c.untrack(conn)
		conn.Close()
		return nil, errors.New(resp.Error)
	}
	if resp.Socket == "" {
		c.untrack(conn)
		conn.Close()
		return nil, errors.New("rex: ssh.agent returned no socket")
	}

	f := &SSHAgentForward{
		client: c,
		conn:   conn,
		socket: resp.Socket,
		done:   make(chan struct{}),
	}
	go f.serve(r, localSockFn)
	return f, nil
}

func (f *SSHAgentForward) serve(r *bufio.Reader, localSockFn func() string) {
	defer close(f.done)
	defer f.Close()
	var wmu sync.Mutex
	sendReply := func(reqID uint32, reply []byte) {
		wmu.Lock()
		_ = f.conn.SetWriteDeadline(time.Now().Add(writeTimeout.get()))
		err := writeAgentTunnelFrame(f.conn, reqID, reply)
		_ = f.conn.SetWriteDeadline(time.Time{})
		wmu.Unlock()
		if err != nil {
			_ = f.conn.Close()
		}
	}

	sem := make(chan struct{}, max(maxAgentInflight, 1))
	for {
		reqID, payload, err := readAgentTunnelFrame(r)
		if err != nil {
			return
		}
		select {
		case sem <- struct{}{}:
			go func(id uint32, req []byte) {
				defer func() { <-sem }()
				reply := proxyLocalAgentRequest(localSockFn(), req)
				sendReply(id, reply)
			}(reqID, payload)
		default:
			sendReply(reqID, []byte{sshAgentFailure})
		}
	}
}

func proxyLocalAgentRequest(localSock string, req []byte) []byte {
	if len(req) == 0 || !AllowedAgentRequest(req[0]) {
		return []byte{sshAgentFailure}
	}
	if localSock == "" {
		return []byte{sshAgentFailure}
	}
	c, err := net.DialTimeout("unix", localSock, 5*time.Second)
	if err != nil {
		return []byte{sshAgentFailure}
	}
	defer c.Close()
	_ = c.SetDeadline(time.Now().Add(30 * time.Second))
	if err := writeAgentProtoFrame(c, req); err != nil {
		return []byte{sshAgentFailure}
	}
	reply, err := readAgentProtoFrame(c)
	if err != nil {
		return []byte{sshAgentFailure}
	}
	return reply
}
