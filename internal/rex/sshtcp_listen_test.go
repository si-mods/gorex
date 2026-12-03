//go:build darwin || linux

package rex

import (
	"encoding/json"
	"net"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"
)

// TestSSHTCPListener: the server serves ssh clients on the loopback with
// the token it wrote to ssh-tcp.json, and refuses another.
func TestSSHTCPListener(t *testing.T) {
	dir, _ := startTestServer(t)
	b, err := os.ReadFile(filepath.Join(dir, sshTCPFile))
	if err != nil {
		t.Fatal(err)
	}
	info, ok := parseSSHTCP(b)
	if !ok {
		t.Fatalf("%s is not valid: %q", sshTCPFile, b)
	}
	addr := net.JoinHostPort("127.0.0.1", strconv.Itoa(info.Port))

	// Another token: the connection closes without an answer.
	c, err := net.Dial("tcp", addr)
	if err != nil {
		t.Fatal(err)
	}
	c.SetDeadline(time.Now().Add(5 * time.Second))
	if _, err := c.Write([]byte("not-the-token\n")); err != nil {
		t.Fatal(err)
	}
	if n, err := c.Read(make([]byte, 64)); err == nil {
		t.Fatalf("a wrong token got %d bytes", n)
	}
	c.Close()

	// The token: hello is served as on the socket.
	c2, err := net.Dial("tcp", addr)
	if err != nil {
		t.Fatal(err)
	}
	defer c2.Close()
	c2.SetDeadline(time.Now().Add(5 * time.Second))
	if _, err := c2.Write([]byte(info.Token + "\n")); err != nil {
		t.Fatal(err)
	}
	if _, err := c2.Write([]byte(`{"id":1,"op":"hello"}` + "\n")); err != nil {
		t.Fatal(err)
	}
	var resp Response
	if err := json.NewDecoder(c2).Decode(&resp); err != nil {
		t.Fatalf("hello: %v", err)
	}
	if resp.ID != 1 || resp.Error != "" || !strings.Contains(string(resp.Data), `"host"`) {
		t.Fatalf("hello answered %+v", resp)
	}
}
