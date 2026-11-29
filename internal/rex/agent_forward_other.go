//go:build !darwin && !linux

package rex

import (
	"bufio"
	"encoding/json"
	"net"
)

const sshAgentSupported = false

func (s *Server) sweepStaleAgentDirs() {}

func (s *Server) serveSSHAgent(conn net.Conn, _ *bufio.Reader, _ []byte, _ string) {
	defer conn.Close()
	b, _ := json.Marshal(sshAgentResp{Error: "rex: ssh agent forwarding is not supported on this OS"})
	_, _ = conn.Write(append(b, '\n'))
}
