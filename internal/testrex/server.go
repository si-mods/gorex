package testrex

import (
	"fmt"
	"net"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"
)

// defaultDir is rex.Dir with GOREX_DIR unset, recorded by RunMain inside the
// temporary home. Every test server has a directory of its own, so this one
// must stay empty; a server that writes here resolved the default directory
// after its test ended (#719, #725).
var defaultDir string

// DefaultDir returns the default GoRex directory recorded by RunMain, or ""
// if RunMain has not run.
func DefaultDir() string { return defaultDir }

// CheckDefaultDir fails when anything is in the default directory recorded by
// RunMain.
func CheckDefaultDir() error {
	if defaultDir == "" {
		return nil
	}
	entries, err := os.ReadDir(defaultDir)
	if len(entries) == 0 || err != nil {
		return nil
	}
	var names []string
	for _, e := range entries {
		names = append(names, e.Name())
	}
	return fmt.Errorf("a server resolved the default directory %s: it holds %v", defaultDir, names)
}

// RunMain points HOME, USERPROFILE, XDG_CONFIG_HOME and APPDATA at a temporary
// directory, unsets GOREX_DIR, records dir() as the default directory (which
// must lie inside that temporary home), runs m.Run(), and fails the run if
// anything wrote into the default directory.
func RunMain(m *testing.M, dir func() string) int {
	root, err := os.MkdirTemp("", "gorex-test-home")
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 1
	}
	defer os.RemoveAll(root)
	for _, k := range []string{"HOME", "USERPROFILE", "XDG_CONFIG_HOME", "APPDATA"} {
		d := filepath.Join(root, strings.ToLower(k))
		if err := os.MkdirAll(d, 0o700); err != nil {
			fmt.Fprintln(os.Stderr, err)
			return 1
		}
		os.Setenv(k, d)
	}
	os.Unsetenv("GOREX_DIR")
	defaultDir = dir()
	if !strings.HasPrefix(defaultDir, root) {
		fmt.Fprintf(os.Stderr, "the default directory %s is not in the temporary home\n", defaultDir)
		return 1
	}
	code := m.Run()
	if err := CheckDefaultDir(); err != nil {
		fmt.Fprintln(os.Stderr, "FAIL:", err)
		code = 1
	}
	return code
}

// ShortTempDir returns a temporary directory whose path is short enough for a
// Unix socket on macOS, where t.TempDir under /var/folders can exceed the
// socket path limit. On Windows it uses t.TempDir so its cleanup is registered
// before Serve's Stop cleanup and any subsequent t.TempDir calls in the test
// are removed only after the server and its shells have exited.
func ShortTempDir(t testing.TB) string {
	t.Helper()
	if runtime.GOOS == "windows" {
		return t.TempDir()
	}
	dir, err := os.MkdirTemp("/tmp", "gx-")
	if err != nil {
		return t.TempDir()
	}
	t.Cleanup(func() { _ = os.RemoveAll(dir) })
	return dir
}

// Serve runs serve in a goroutine, registers a t.Cleanup immediately so the
// server is stopped before t.Setenv restores GOREX_DIR (however the test ends),
// and waits until a Unix-socket dial to sock succeeds. It returns a channel
// that closes when serve returns.
func Serve(t testing.TB, sock string, serve func() error, shutdown func(sock string) error) <-chan struct{} {
	t.Helper()
	done := make(chan struct{})
	var serveErr error
	go func() {
		defer close(done)
		serveErr = serve()
	}()
	t.Cleanup(func() {
		Stop(t, sock, done, shutdown)
		if err := CheckDefaultDir(); err != nil {
			t.Error(err)
		}
	})
	// The socket file exists from bind, before the server listens: a dial in
	// between is refused (#719). The server is ready once a dial gets through.
	deadline := time.Now().Add(5 * time.Second)
	for {
		c, err := net.Dial("unix", sock)
		if err == nil {
			c.Close()
			return done
		}
		select {
		case <-done:
			t.Fatalf("the server stopped before it accepted: %v (%v)", serveErr, err)
		default:
		}
		if time.Now().After(deadline) {
			t.Fatalf("the server does not accept: %v", err)
		}
		time.Sleep(10 * time.Millisecond)
	}
}

// Stop shuts down the server on sock if it is still running and waits until
// done closes.
func Stop(t testing.TB, sock string, done <-chan struct{}, shutdown func(sock string) error) {
	t.Helper()
	deadline := time.After(10 * time.Second)
	for stopping := false; ; {
		select {
		case <-done:
			return
		case <-deadline:
			t.Errorf("the server on %s did not stop", sock)
			return
		default:
		}
		if !stopping {
			if err := shutdown(sock); err == nil {
				stopping = true
			}
		}
		select {
		case <-done:
		case <-deadline:
		case <-time.After(10 * time.Millisecond):
		}
	}
}
