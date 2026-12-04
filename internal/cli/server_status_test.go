package cli

import (
	"encoding/json"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

// TestServerStatus verifies `gorex server status` and `gorex server status --json`:
// reports status from the local rexapi gateway, fails non-zero when no gateway
// runs, and refuses unexpected arguments.
func TestServerStatus(t *testing.T) {
	c := startServer(t)
	startGateway(t, c)

	code, _, out, errOut := runMain(t, "server", "status", "--json")
	if code != ExitOK {
		t.Fatalf("server status --json: code=%d err=%q", code, errOut)
	}
	var st struct {
		PID          int `json:"pid"`
		APIRevision  int `json:"api_revision"`
		SessionCount int `json:"session_count"`
	}
	if err := json.Unmarshal([]byte(out), &st); err != nil {
		t.Fatalf("server status --json output %q: %v", out, err)
	}
	if st.PID <= 0 || st.APIRevision <= 0 {
		t.Fatalf("server status --json = %+v, want positive pid and api_revision", st)
	}

	code, _, out, errOut = runMain(t, "server", "status")
	if code != ExitOK {
		t.Fatalf("server status: code=%d err=%q", code, errOut)
	}
	if !strings.Contains(out, "pid") {
		t.Fatalf("server status output = %q, want pid summary", out)
	}

	// Unexpected argument is a usage error.
	if code, _, _, _ := runMain(t, "server", "status", "extra"); code != ExitUsage {
		t.Fatalf("server status extra: code=%d, want ExitUsage", code)
	}

	// When no gateway runs, status exits non-zero (ExitServer).
	t.Setenv("GOREX_REXAPI_SOCKET", filepath.Join(t.TempDir(), "missing.sock"))
	if code, _, _, _ := runMain(t, "server", "status", "--json"); code != ExitServer {
		t.Fatalf("server status without gateway: code=%d, want ExitServer", code)
	}
}

// TestRexImportRefusesSelfGatewaySymlink ensures rex-import does not dial
// GoRex's own rexapi gateway when ~/.local/share/rex/server.sock is a
// compatibility symlink to ~/.gorex/rexapi.sock.
func TestRexImportRefusesSelfGatewaySymlink(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("unix symlinks")
	}
	c := startServer(t)
	startGateway(t, c)
	selfSock := os.Getenv("GOREX_REXAPI_SOCKET")
	linkPath := filepath.Join(t.TempDir(), "server.sock")
	if err := os.Symlink(selfSock, linkPath); err != nil {
		t.Fatal(err)
	}
	code, _, _, errOut := runMain(t, "rex-import", "--rex", linkPath)
	if code != ExitFailed || !strings.Contains(errOut, "GoRex's own gateway") {
		t.Fatalf("rex-import on self symlink: code=%d err=%q", code, errOut)
	}
}
