//go:build darwin || linux

package rex

import (
	"bufio"
	"cmp"
	"encoding/json"
	"io"
	"net"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"time"
)

const sshAgentSupported = true

// makeAgentSocketDir creates a fresh 0700 directory for one agent.sock.
// When sessUser is set, the server's own GOREX_DIR is owned by root (0700) and
// untraversable by the session user, so we create an atomic private temp dir
// under os.TempDir() and chown it to sessUser. When serverDir is too long for
// Unix sun_path (96-byte budget), we likewise use an atomic os.MkdirTemp dir
// instead of a predictable shared path in /tmp.
func makeAgentSocketDir(serverDir string, sessUser *sessionUser) (string, error) {
	if sessUser != nil {
		dir, err := os.MkdirTemp("", "gorex-ag-")
		if err != nil {
			return "", err
		}
		if err := os.Chmod(dir, 0o700); err != nil {
			_ = os.RemoveAll(dir)
			return "", err
		}
		if err := os.Chown(dir, int(sessUser.uid), int(sessUser.gid)); err != nil {
			_ = os.RemoveAll(dir)
			return "", err
		}
		return dir, nil
	}
	base := filepath.Join(cmp.Or(serverDir, Dir()), "agent")
	// Keep full path < 96 bytes for macOS/Linux sun_path limits.
	if len(filepath.Join(base, "ag-0123456789abcdef", "agent.sock")) > 96 {
		dir, err := os.MkdirTemp("", "gorex-ag-")
		if err != nil {
			return "", err
		}
		if err := os.Chmod(dir, 0o700); err != nil {
			_ = os.RemoveAll(dir)
			return "", err
		}
		return dir, nil
	}
	if err := os.MkdirAll(base, 0o700); err != nil {
		return "", err
	}
	if err := os.Chmod(base, 0o700); err != nil {
		return "", err
	}
	dir, err := os.MkdirTemp(base, "ag-")
	if err != nil {
		return "", err
	}
	if err := os.Chmod(dir, 0o700); err != nil {
		_ = os.RemoveAll(dir)
		return "", err
	}
	return dir, nil
}

// sweepStaleAgentDirs removes leftover ag-* directories from a crashed server.
func (s *Server) sweepStaleAgentDirs() {
	base := filepath.Join(cmp.Or(s.dir, Dir()), "agent")
	entries, err := os.ReadDir(base)
	if err != nil {
		return
	}
	for _, e := range entries {
		if e.IsDir() && strings.HasPrefix(e.Name(), "ag-") {
			_ = os.RemoveAll(filepath.Join(base, e.Name()))
		}
	}
}

// serveSSHAgent handles an "ssh.agent" reverse-stream connection on the server:
// creates a 0700 directory with agent.sock, binds it to the client's keptConn,
// forwards ssh-agent protocol v1 requests over conn to the client, and removes
// the socket and directory on disconnect.
func (s *Server) serveSSHAgent(conn net.Conn, r *bufio.Reader, first []byte, peer string) {
	defer conn.Close()
	var req sshAgentReq
	if err := json.Unmarshal(first, &req); err != nil {
		writeSSHAgentResp(conn, sshAgentResp{Error: "rex: bad ssh.agent request"})
		return
	}
	var kept *keptConn
	if req.Conn != "" {
		var ok bool
		kept, ok = s.bind(req.Conn, conn, peer)
		if !ok {
			writeSSHAgentResp(conn, sshAgentResp{Error: errConnGone})
			return
		}
		defer kept.unbind(conn)
	}

	dir, err := makeAgentSocketDir(s.dir, s.sessUser)
	if err != nil {
		writeSSHAgentResp(conn, sshAgentResp{Error: "rex: creating agent socket dir: " + err.Error()})
		return
	}
	defer os.RemoveAll(dir)

	sockPath := filepath.Join(dir, "agent.sock")
	ln, err := net.Listen("unix", sockPath)
	if err != nil {
		writeSSHAgentResp(conn, sshAgentResp{Error: "rex: listening on agent socket: " + err.Error()})
		return
	}
	defer ln.Close()
	if err := os.Chmod(sockPath, 0o600); err != nil {
		writeSSHAgentResp(conn, sshAgentResp{Error: "rex: securing agent socket: " + err.Error()})
		return
	}

	if u := s.sessUser; u != nil {
		if err := os.Chown(sockPath, int(u.uid), int(u.gid)); err != nil {
			writeSSHAgentResp(conn, sshAgentResp{Error: "rex: chowning agent socket: " + err.Error()})
			return
		}
	}

	if kept != nil {
		kept.setAgentSocket(sockPath)
		defer kept.clearAgentSocket(sockPath)
	}

	if err := writeSSHAgentResp(conn, sshAgentResp{Socket: sockPath}); err != nil {
		return
	}

	tunnelDone := make(chan struct{})
	var wmu sync.Mutex
	var pmu sync.Mutex
	pending := map[uint32]chan []byte{}
	var nextID atomic.Uint32

	sendReq := func(payload []byte) ([]byte, bool) {
		id := nextID.Add(1)
		ch := make(chan []byte, 1)
		pmu.Lock()
		select {
		case <-tunnelDone:
			pmu.Unlock()
			return nil, false
		default:
			pending[id] = ch
		}
		pmu.Unlock()

		defer func() {
			pmu.Lock()
			delete(pending, id)
			pmu.Unlock()
		}()

		wmu.Lock()
		_ = conn.SetWriteDeadline(time.Now().Add(writeTimeout.get()))
		err := writeAgentTunnelFrame(conn, id, payload)
		_ = conn.SetWriteDeadline(time.Time{})
		wmu.Unlock()
		if err != nil {
			_ = conn.Close()
			return nil, false
		}

		select {
		case reply, ok := <-ch:
			return reply, ok
		case <-tunnelDone:
			return nil, false
		case <-time.After(30 * time.Second):
			return []byte{sshAgentFailure}, true
		}
	}

	// Accept local connections on agent.sock from remote session processes.
	go func() {
		for {
			ac, err := ln.Accept()
			if err != nil {
				return
			}
			go func(local net.Conn) {
				defer local.Close()
				for {
					payload, err := readAgentProtoFrame(local)
					if err != nil {
						return
					}
					reply, ok := sendReq(payload)
					if !ok || len(reply) == 0 {
						reply = []byte{sshAgentFailure}
					}
					if err := writeAgentProtoFrame(local, reply); err != nil {
						return
					}
				}
			}(ac)
		}
	}()

	// Read replies from the client over the reverse stream.
	for {
		reqID, reply, err := readAgentTunnelFrame(r)
		if err != nil {
			break
		}
		pmu.Lock()
		ch := pending[reqID]
		pmu.Unlock()
		if ch != nil {
			select {
			case ch <- reply:
			default:
			}
		}
	}

	close(tunnelDone)
	pmu.Lock()
	for id, ch := range pending {
		close(ch)
		delete(pending, id)
	}
	pmu.Unlock()
}

func writeSSHAgentResp(w io.Writer, resp sshAgentResp) error {
	b, _ := json.Marshal(resp)
	_, err := w.Write(append(b, '\n'))
	return err
}
