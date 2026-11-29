package cli

import (
	"encoding/json"
	"net"
	"net/http"
	"path/filepath"
	"strings"
	"testing"

	"gorex/internal/rex"
	"gorex/internal/rexapi"
)

// startGateway serves a Rex API gateway of c on a socket of the test's own,
// which doCmd reaches as this machine's gateway.
func startGateway(t *testing.T, c *rex.Client) {
	t.Helper()
	sock := filepath.Join(t.TempDir(), "rexapi.sock")
	t.Setenv("GOREX_REXAPI_SOCKET", sock)
	gwc, err := rex.Connect()
	if err != nil {
		t.Fatal(err)
	}
	g, err := rexapi.New(rexapi.Options{Client: gwc})
	if err != nil {
		gwc.Close()
		t.Fatal(err)
	}
	ln, err := net.Listen("unix", sock)
	if err != nil {
		g.Close()
		gwc.Close()
		t.Fatal(err)
	}
	srv := &http.Server{Handler: g.Handler()}
	go srv.Serve(ln)
	t.Cleanup(func() {
		srv.Close()
		g.Close()
		gwc.Close()
	})
}

// TestDo: the command calls a gateway method, prints JSON with --json, and
// keeps the gateway's error code.
func TestDo(t *testing.T) {
	c := startServer(t)
	startGateway(t, c)

	code, _, out, errOut := runMain(t, "do", "server.version")
	if code != ExitOK {
		t.Fatalf("do server.version: %d %s", code, errOut)
	}
	if !strings.Contains(out, "rex_version") {
		t.Fatalf("do server.version: %q", out)
	}
	code, _, out, errOut = runMain(t, "do", "--json", "server.version")
	if code != ExitOK {
		t.Fatalf("do --json: %d %s", code, errOut)
	}
	var version map[string]any
	if err := json.Unmarshal([]byte(out), &version); err != nil || version["api_revision"] == nil {
		t.Fatalf("do --json: %q, %v", out, err)
	}
	// The gateway's error keeps its code, and exits failed.
	code, _, _, errOut = runMain(t, "do", "no.such.method")
	if code != ExitFailed || !strings.Contains(errOut, "method_not_found") {
		t.Fatalf("do no.such.method: %d %s", code, errOut)
	}
	// A method's arguments come as KEY=VALUE, an object as JSON, and a
	// call that needs Remote Control says it is off.
	code, _, _, errOut = runMain(t, "do", "client.perform", "action=url.open",
		`args={"url":"https://example.com"}`)
	if code != ExitFailed || !strings.Contains(errOut, "remote_control_off") {
		t.Fatalf("do client.perform: %d %s", code, errOut)
	}
	// The gateway of -S, named as a socket path, is the one called.
	code, _, _, errOut = runMain(t, "do", "-S", filepath.Join(t.TempDir(), "nope.sock"), "server.version")
	if code != ExitServer {
		t.Fatalf("do -S nope: %d %s", code, errOut)
	}
	if code, _, _, _ := runMain(t, "do"); code != ExitUsage {
		t.Fatalf("do without a method: %d", code)
	}
}
