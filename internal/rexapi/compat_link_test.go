package rexapi

import (
	"errors"
	"net"
	"os"
	"path/filepath"
	"runtime"
	"testing"
)

func TestRexCompatSocketPath(t *testing.T) {
	if got := rexCompatSocketPath("linux", "/home/alice"); got != filepath.Join("/home/alice", ".local", "share", "rex", "server.sock") {
		t.Errorf("linux path = %q", got)
	}
	if got := rexCompatSocketPath("darwin", "/Users/alice"); got != filepath.Join("/Users/alice", "Library", "Application Support", "rex", "server.sock") {
		t.Errorf("darwin path = %q", got)
	}
	if got := rexCompatSocketPath("windows", `C:\Users\alice`); got != "" {
		t.Errorf("windows path = %q, want empty", got)
	}
}

func TestSyncRexCompatLink(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("unix symlinks")
	}

	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("GOREX_DIR", "")
	t.Setenv("GOREX_REXAPI_SOCKET", "")

	target := filepath.Join(home, ".gorex", "rexapi.sock")
	if err := os.MkdirAll(filepath.Dir(target), 0o700); err != nil {
		t.Fatal(err)
	}
	ln, err := net.Listen("unix", target)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { ln.Close() })

	linkPath := rexCompatSocketPath(runtime.GOOS, home)

	// 1. Creates the compat symlink when absent and removes it on cleanup.
	cleanup := syncRexCompatLink(target)
	if cleanup == nil {
		t.Fatal("syncRexCompatLink returned nil cleanup")
	}
	got, err := os.Readlink(linkPath)
	if err != nil || got != target {
		t.Fatalf("symlink target = %q, %v; want %q", got, err, target)
	}
	cleanup()
	if _, err := os.Lstat(linkPath); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("symlink remained after cleanup: err=%v", err)
	}

	// 2. Replaces a stale symlink pointing to an older GoRex rexapi.sock path.
	if err := os.MkdirAll(filepath.Dir(linkPath), 0o700); err != nil {
		t.Fatal(err)
	}
	stale := filepath.Join(home, ".config", "GoRex", "rexapi.sock")
	if err := os.Symlink(stale, linkPath); err != nil {
		t.Fatal(err)
	}
	cleanup = syncRexCompatLink(target)
	if cleanup == nil {
		t.Fatal("syncRexCompatLink did not refresh stale GoRex symlink")
	}
	if got, err := os.Readlink(linkPath); err != nil || got != target {
		t.Fatalf("refreshed symlink = %q, %v; want %q", got, err, target)
	}
	cleanup()

	// 3. Never touches a user-managed symlink pointing to upstream rex.
	upstreamTarget := filepath.Join(home, "custom", "server.sock")
	if err := os.Symlink(upstreamTarget, linkPath); err != nil {
		t.Fatal(err)
	}
	if cleanup := syncRexCompatLink(target); cleanup != nil {
		t.Fatal("syncRexCompatLink returned cleanup for non-GoRex symlink")
	}
	if got, err := os.Readlink(linkPath); err != nil || got != upstreamTarget {
		t.Fatalf("non-GoRex symlink modified to %q, %v", got, err)
	}
	_ = os.Remove(linkPath)

	// 4. Never touches a real upstream rex socket.
	realLn, err := net.Listen("unix", linkPath)
	if err != nil {
		t.Fatal(err)
	}
	if cleanup := syncRexCompatLink(target); cleanup != nil {
		realLn.Close()
		t.Fatal("syncRexCompatLink returned cleanup for real socket")
	}
	fi, err := os.Lstat(linkPath)
	if err != nil || fi.Mode()&os.ModeSymlink != 0 {
		realLn.Close()
		t.Fatalf("real socket was replaced: fi=%v err=%v", fi, err)
	}
	realLn.Close()
	_ = os.Remove(linkPath)

	// 5. Skips entirely when GOREX_DIR or GOREX_REXAPI_SOCKET is set (isolation).
	t.Setenv("GOREX_DIR", filepath.Join(home, "isolated"))
	if cleanup := syncRexCompatLink(target); cleanup != nil {
		t.Fatal("syncRexCompatLink ran despite GOREX_DIR")
	}
	if _, err := os.Lstat(linkPath); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("symlink created despite GOREX_DIR: err=%v", err)
	}
	t.Setenv("GOREX_DIR", "")
	t.Setenv("GOREX_REXAPI_SOCKET", target)
	if cleanup := syncRexCompatLink(target); cleanup != nil {
		t.Fatal("syncRexCompatLink ran despite GOREX_REXAPI_SOCKET")
	}
	if _, err := os.Lstat(linkPath); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("symlink created despite GOREX_REXAPI_SOCKET: err=%v", err)
	}
}
