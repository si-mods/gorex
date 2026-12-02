package rexapi

import (
	"net"
	"os"
	"path/filepath"
	"runtime"
	"testing"

	"gorex/internal/rex"
)

// newTunnelBlock creates a tunnel block and returns its ID and, for a
// failure, the error.
func newTunnelBlock(t *testing.T, c *testConn, sid, flavor string, options map[string]any) (string, map[string]any) {
	t.Helper()
	res := result(t, c.request("tb", "session.new_block", map[string]any{
		"session_id": sid, "flavor": flavor, "options": options,
	}))
	return res["block_id"].(string), nil
}

func tunnelErr(t *testing.T, m map[string]any) map[string]any {
	t.Helper()
	e, ok := m["error"].(map[string]any)
	if !ok {
		t.Fatalf("no error in %v", m)
	}
	return e
}

func tunnelInfo(t *testing.T, c *testConn, sid, block string) map[string]any {
	t.Helper()
	return result(t, c.request("ti", "com.superlogical.tunnel.info", map[string]any{
		"session_id": sid, "block_id": block, "args": map[string]any{},
	}))
}

// TestTunnelUnixSocket: a tunnel dials and listens on Unix sockets, with
// the permissions the protocol asks for, and info reports the path.
func TestTunnelUnixSocket(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("Unix sockets are not supported on Windows")
	}
	f := startFixture(t)
	c, sid, _ := f.sessionWith(t, rex.CreateOptions{})
	dir := t.TempDir()

	dialPath := filepath.Join(dir, "dial.sock")
	block, _ := newTunnelBlock(t, c, sid, tunnelFlavorDial, map[string]any{"path": dialPath})
	info := tunnelInfo(t, c, sid, block)
	if info["target"] != dialPath || info["requested_path"] != dialPath {
		t.Errorf("dial info = %v", info)
	}

	listenPath := filepath.Join(dir, "sub", "listen.sock")
	block, _ = newTunnelBlock(t, c, sid, tunnelFlavorListen, map[string]any{
		"path": listenPath, "client_target": "/tmp/client.sock",
	})
	info = tunnelInfo(t, c, sid, block)
	if info["address"] != listenPath || info["requested_path"] != listenPath {
		t.Errorf("listen info = %v", info)
	}
	st, err := os.Stat(listenPath)
	if err != nil {
		t.Fatalf("socket: %v", err)
	}
	if st.Mode().Perm() != 0o600 {
		t.Errorf("socket mode = %v, want 0600", st.Mode().Perm())
	}
	if dst, err := os.Stat(filepath.Dir(listenPath)); err != nil || dst.Mode().Perm() != 0o700 {
		t.Errorf("parent dir = %v, %v, want 0700", dst, err)
	}
	conn, err := net.Dial("unix", listenPath)
	if err != nil {
		t.Fatalf("dialing the tunnel's socket: %v", err)
	}
	conn.Close()

	// A second tunnel on the same socket conflicts.
	errRes := tunnelErr(t, c.request("tb2", "session.new_block", map[string]any{
		"session_id": sid, "flavor": tunnelFlavorListen,
		"options": map[string]any{"path": listenPath, "client_target": "/tmp/client.sock"},
	}))
	if errRes["code"] != "conflict" {
		t.Errorf("second listen = %v, want conflict", errRes)
	}

	// A regular file at the path is refused and left alone.
	plain := filepath.Join(dir, "plain")
	if err := os.WriteFile(plain, []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	errRes = tunnelErr(t, c.request("tb3", "session.new_block", map[string]any{
		"session_id": sid, "flavor": tunnelFlavorListen,
		"options": map[string]any{"path": plain, "client_target": "/tmp/client.sock"},
	}))
	if errRes["code"] != "bad_request" {
		t.Errorf("plain file listen = %v, want bad_request", errRes)
	}
	if b, err := os.ReadFile(plain); err != nil || string(b) != "x" {
		t.Errorf("plain file changed: %q %v", b, err)
	}

	// path cannot be combined with host and port, and must be absolute.
	errRes = tunnelErr(t, c.request("tb4", "session.new_block", map[string]any{
		"session_id": sid, "flavor": tunnelFlavorDial,
		"options": map[string]any{"host": "127.0.0.1", "port": 1, "path": dialPath},
	}))
	if errRes["code"] != "bad_request" {
		t.Errorf("host and path = %v, want bad_request", errRes)
	}
	errRes = tunnelErr(t, c.request("tb5", "session.new_block", map[string]any{
		"session_id": sid, "flavor": tunnelFlavorDial,
		"options": map[string]any{"path": "relative.sock"},
	}))
	if errRes["code"] != "bad_request" {
		t.Errorf("relative path = %v, want bad_request", errRes)
	}
}
