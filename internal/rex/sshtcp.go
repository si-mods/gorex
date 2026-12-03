package rex

import (
	"bufio"
	"cmp"
	"crypto/rand"
	"crypto/subtle"
	"encoding/hex"
	"encoding/json"
	"log"
	"net"
	"os"
	"path/filepath"
	"strings"
	"time"

	"gorex/internal/atomicfile"
)

// SSH TCP: the control protocol on the loopback, for ssh:// hosts whose
// sshd cannot open a Unix socket, as Win32-OpenSSH's cannot
// (PowerShell/Win32-OpenSSH#2321). The client reads ssh-tcp.json over
// its ssh session, reaches 127.0.0.1:port through that session, and sends
// the token first. The token keeps out every other local process: the
// file is 0600, as the socket is.
const (
	sshTCPFile    = "ssh-tcp.json"
	sshTCPToken   = 32 // bytes, 64 hex digits
	sshTCPTimeout = 10 * time.Second
)

// sshTCPInfo is ssh-tcp.json: the listener's port, and the token a
// client sends first.
type sshTCPInfo struct {
	Port  int    `json:"port"`
	Token string `json:"token"`
}

// parseSSHTCP reads what the probe printed: ssh-tcp.json, nothing around
// it.
func parseSSHTCP(b []byte) (sshTCPInfo, bool) {
	var info sshTCPInfo
	if json.Unmarshal([]byte(strings.TrimSpace(string(b))), &info) != nil {
		return sshTCPInfo{}, false
	}
	if info.Port < 1 || info.Port > 65535 || info.Token == "" {
		return sshTCPInfo{}, false
	}
	return info, true
}

// sshTCPStart listens on the loopback for ssh:// clients of this server
// and writes the port and a new token to ssh-tcp.json. A failure is
// logged: Unix sockets still serve, and so does every other client.
func (s *Server) sshTCPStart() {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		log.Printf("rex: listening for ssh clients: %v", err)
		return
	}
	var raw [sshTCPToken]byte
	if _, err := rand.Read(raw[:]); err != nil {
		ln.Close()
		log.Printf("rex: the ssh token: %v", err)
		return
	}
	info := sshTCPInfo{Port: ln.Addr().(*net.TCPAddr).Port, Token: hex.EncodeToString(raw[:])}
	path := filepath.Join(cmp.Or(s.dir, Dir()), sshTCPFile)
	if err := atomicfile.WriteJSON(path, info, 0o600); err != nil {
		ln.Close()
		log.Printf("rex: writing %s: %v", sshTCPFile, err)
		return
	}
	s.sshTCPMu.Lock()
	if s.sshTCPLn != nil {
		s.sshTCPMu.Unlock()
		ln.Close()
		return
	}
	s.sshTCPLn, s.sshTCPInfo = ln, info
	s.sshTCPMu.Unlock()
	go s.sshTCPAccept(ln, info)
}

// sshTCPStop closes the listener and removes ssh-tcp.json when it is
// still this server's: an upgrade's new server may have written its own.
func (s *Server) sshTCPStop() {
	s.sshTCPMu.Lock()
	ln, info := s.sshTCPLn, s.sshTCPInfo
	s.sshTCPLn, s.sshTCPInfo = nil, sshTCPInfo{}
	s.sshTCPMu.Unlock()
	if ln == nil {
		return
	}
	ln.Close()
	path := filepath.Join(cmp.Or(s.dir, Dir()), sshTCPFile)
	if b, err := os.ReadFile(path); err == nil {
		if cur, ok := parseSSHTCP(b); ok && cur.Token == info.Token {
			os.Remove(path)
		}
	}
}

func (s *Server) sshTCPAccept(ln net.Listener, info sshTCPInfo) {
	for {
		conn, err := ln.Accept()
		if err != nil {
			return
		}
		go s.sshTCPServe(conn, info.Token)
	}
}

// sshTCPServe takes the token line, then serves the connection as a
// local one.
func (s *Server) sshTCPServe(conn net.Conn, token string) {
	conn.SetDeadline(time.Now().Add(sshTCPTimeout))
	r := bufio.NewReaderSize(conn, 4096)
	line, err := readLine(r)
	if err != nil {
		conn.Close()
		return
	}
	conn.SetDeadline(time.Time{})
	if subtle.ConstantTimeCompare([]byte(strings.TrimSpace(string(line))), []byte(token)) != 1 {
		conn.Close()
		return
	}
	s.handle(&sshTCPConn{Conn: conn, r: r}, "")
}

// sshTCPConn reads the bytes that came with the token line from the
// buffer, then the connection itself.
type sshTCPConn struct {
	net.Conn
	r *bufio.Reader
}

func (c *sshTCPConn) Read(p []byte) (int, error) { return c.r.Read(p) }
