//go:build darwin || linux

package rex

import (
	"bufio"
	"crypto/ed25519"
	"crypto/rand"
	"encoding/json"
	"net"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"golang.org/x/crypto/ssh"
	"golang.org/x/crypto/ssh/agent"
)

func startTestServer(t *testing.T) (dir, sock string) {
	t.Helper()
	var err error
	dir, err = os.MkdirTemp("/tmp", "rex-test-")
	if err != nil {
		t.Fatal(err)
	}
	t.Setenv("GOREX_DIR", dir)
	sock = filepath.Join(dir, "server.sock")
	done := make(chan struct{})
	go func() {
		defer close(done)
		_ = Serve()
	}()
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		if _, err := os.Stat(sock); err == nil {
			break
		}
		time.Sleep(15 * time.Millisecond)
	}
	if _, err := os.Stat(sock); err != nil {
		t.Fatalf("test server did not create %s", sock)
	}
	t.Cleanup(func() {
		if c, err := ConnectSocket(sock); err == nil {
			_ = c.Shutdown()
			c.Close()
		}
		select {
		case <-done:
		case <-time.After(3 * time.Second):
		}
		_ = os.RemoveAll(dir)
	})
	return dir, sock
}

func startLocalTestAgent(t *testing.T) (sockPath string, pub ssh.PublicKey) {
	t.Helper()
	_, priv, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	kr := agent.NewKeyring()
	if err := kr.Add(agent.AddedKey{PrivateKey: priv, Comment: "test-key"}); err != nil {
		t.Fatal(err)
	}
	signer, err := ssh.NewSignerFromKey(priv)
	if err != nil {
		t.Fatal(err)
	}

	dir, err := os.MkdirTemp("/tmp", "gorex-agtest-")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.RemoveAll(dir) })
	sockPath = filepath.Join(dir, "local.sock")
	ln, err := net.Listen("unix", sockPath)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { ln.Close() })
	go func() {
		for {
			c, err := ln.Accept()
			if err != nil {
				return
			}
			go func(conn net.Conn) {
				defer conn.Close()
				_ = agent.ServeAgent(kr, conn)
			}(c)
		}
	}()
	return sockPath, signer.PublicKey()
}

func TestSSHAgentForwardingEndToEnd(t *testing.T) {
	// Plant a fake server-side SSH_AUTH_SOCK to prove it never leaks into
	// remote panes when forwarding is off, and is replaced when on.
	t.Setenv("SSH_AUTH_SOCK", "/tmp/server-own-agent.sock")
	_, sock := startTestServer(t)
	localAgentSock, pub := startLocalTestAgent(t)

	// Connect as a remote client (as ConnectRemote does for tailcat and ssh://).
	c, err := ConnectSocketKeepalive(sock)
	if err != nil {
		t.Fatal(err)
	}
	c.remote = true
	defer c.Close()

	hello, err := c.Hello()
	if err != nil {
		t.Fatal(err)
	}
	if !hello.Can(CapabilitySSHAgent) {
		t.Fatalf("expected server to advertise %q, got %v", CapabilitySSHAgent, hello.Capabilities)
	}

	// 1. With forwarding OFF, a remote session has SSH_AUTH_SOCK unset.
	offSess, err := c.Create(CreateOptions{
		Command: []string{"/bin/sh", "-c", `printf 'OFF=[%s]\n' "${SSH_AUTH_SOCK:-UNSET}"`},
		Cols:    80,
		Rows:    24,
	})
	if err != nil {
		t.Fatal(err)
	}
	waitSessionExit(t, c, offSess.ID)
	capOff, err := c.Capture(offSess.ID, 0)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(capOff.Screen), "OFF=[UNSET]") {
		t.Fatalf("expected SSH_AUTH_SOCK unset when forwarding is off, got screen:\n%s", string(capOff.Screen))
	}

	// 2. Turn forwarding ON.
	fwd, err := c.StartSSHAgentForward(func() string { return localAgentSock })
	if err != nil {
		t.Fatalf("StartSSHAgentForward: %v", err)
	}
	remoteSock := fwd.Socket()
	st, err := os.Stat(filepath.Dir(remoteSock))
	if err != nil {
		t.Fatalf("stat agent dir: %v", err)
	}
	if st.Mode().Perm() != 0o700 {
		t.Fatalf("agent dir perm = %o, want 0700", st.Mode().Perm())
	}

	// 3. Connect an ssh-agent client to the server-side socket: List & Sign work, Add is refused.
	ac, err := net.DialTimeout("unix", remoteSock, 5*time.Second)
	if err != nil {
		t.Fatalf("dial server-side agent socket: %v", err)
	}
	defer ac.Close()
	ag := agent.NewClient(ac)
	keys, err := ag.List()
	if err != nil {
		t.Fatalf("agent.List: %v", err)
	}
	if len(keys) != 1 || keys[0].Comment != "test-key" {
		t.Fatalf("agent.List = %+v, want 1 key named test-key", keys)
	}
	data := []byte("sign-me-over-host-link")
	sig, err := ag.Sign(pub, data)
	if err != nil {
		t.Fatalf("agent.Sign: %v", err)
	}
	if err := pub.Verify(data, sig); err != nil {
		t.Fatalf("signature verify failed: %v", err)
	}
	// Key-mutating ops must be refused.
	_, extraPriv, _ := ed25519.GenerateKey(rand.Reader)
	if err := ag.Add(agent.AddedKey{PrivateKey: extraPriv}); err == nil {
		t.Fatal("expected agent.Add to be refused by forwarding proxy")
	}

	// 4. With forwarding ON, a new remote session receives SSH_AUTH_SOCK=<remoteSock>.
	onSess, err := c.Create(CreateOptions{
		Command: []string{"/bin/sh", "-c", `printf 'ON=[%s]\n' "${SSH_AUTH_SOCK:-UNSET}"`},
		Cols:    120,
		Rows:    24,
	})
	if err != nil {
		t.Fatal(err)
	}
	waitSessionExit(t, c, onSess.ID)
	capOn, err := c.Capture(onSess.ID, 0)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(capOn.Screen), "ON=["+remoteSock+"]") {
		t.Fatalf("expected SSH_AUTH_SOCK=%s when forwarding is on, got screen:\n%s", remoteSock, string(capOn.Screen))
	}

	// 5. Closing the forward removes the server-side socket and its 0700 directory.
	fwd.Close()
	deadline := time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) {
		if _, err := os.Stat(remoteSock); os.IsNotExist(err) {
			return
		}
		time.Sleep(20 * time.Millisecond)
	}
	t.Fatalf("expected server-side agent socket %s to be removed on disconnect", remoteSock)
}

func waitSessionExit(t *testing.T, c *Client, sid string) {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		list, err := c.List()
		if err != nil {
			t.Fatal(err)
		}
		for _, in := range list {
			if in.ID == sid && in.Exited {
				return
			}
		}
		time.Sleep(20 * time.Millisecond)
	}
	t.Fatalf("session %s did not exit in time", sid)
}

func TestSSHAgentBackwardCompatibility(t *testing.T) {
	// 1. Old server (no CapabilitySSHAgent, ignores Request.SSHAgent) + new client.
	dir, err := os.MkdirTemp("/tmp", "gorex-old srv-")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.RemoveAll(dir) })
	oldSock := filepath.Join(dir, "old.sock")
	ln, err := net.Listen("unix", oldSock)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { ln.Close() })

	go func() {
		for {
			conn, err := ln.Accept()
			if err != nil {
				return
			}
			go func(nc net.Conn) {
				defer nc.Close()
				r := bufio.NewReader(nc)
				for {
					line, err := r.ReadBytes('\n')
					if err != nil {
						return
					}
					var req struct {
						ID int64  `json:"id"`
						Op string `json:"op"`
					}
					if json.Unmarshal(line, &req) != nil {
						return
					}
					var res Response
					res.ID = req.ID
					switch req.Op {
					case "hello":
						res.Data, _ = json.Marshal(Hello{Version: ProtocolVersion, Capabilities: []string{"layout.revision"}})
					case "list":
						res.Data = json.RawMessage("[]")
					default:
						res.Error = "unknown op"
					}
					b, _ := json.Marshal(res)
					_, _ = nc.Write(append(b, '\n'))
				}
			}(conn)
		}
	}()

	c, err := ConnectSocketKeepalive(oldSock)
	if err != nil {
		t.Fatal(err)
	}
	c.remote = true
	defer c.Close()
	hello, err := c.Hello()
	if err != nil {
		t.Fatalf("new client Hello against old server: %v", err)
	}
	if hello.Can(CapabilitySSHAgent) {
		t.Fatal("old server should not advertise ssh.agent")
	}
	if _, err := c.List(); err != nil {
		t.Fatalf("new client List against old server: %v", err)
	}

	// 2. New server + old client (sends no sshAgent field and no ssh.agent stream).
	_, newSock := startTestServer(t)
	rawConn, err := net.Dial("unix", newSock)
	if err != nil {
		t.Fatal(err)
	}
	defer rawConn.Close()
	_, _ = rawConn.Write([]byte(`{"id":1,"op":"hello","keepalive":true}` + "\n"))
	r := bufio.NewReader(rawConn)
	line, err := r.ReadBytes('\n')
	if err != nil {
		t.Fatal(err)
	}
	var resp Response
	if err := json.Unmarshal(line, &resp); err != nil || resp.Error != "" {
		t.Fatalf("old client hello against new server failed: %q err=%v", string(line), err)
	}
}
