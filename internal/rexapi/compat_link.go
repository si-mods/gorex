package rexapi

import (
	"errors"
	"os"
	"path/filepath"
	"runtime"

	"gorex/internal/rex"
)

// rexCompatSocketPath returns the upstream Rex default Unix socket path for
// home on Unix platforms, or "" on Windows (which uses named pipes).
func rexCompatSocketPath(goos, home string) string {
	if goos == "windows" || home == "" {
		return ""
	}
	if goos == "darwin" {
		return filepath.Join(home, "Library", "Application Support", "rex", "server.sock")
	}
	return filepath.Join(home, ".local", "share", "rex", "server.sock")
}

// syncRexCompatLink maintains a non-destructive symlink from the upstream Rex
// default socket path (~/.local/share/rex/server.sock on Linux,
// ~/Library/Application Support/rex/server.sock on macOS) to socket when the
// gateway is running on the default non-isolated GoRex home. This lets older
// Rex Go builds and upstream Rex clients discover ~/.gorex/rexapi.sock without
// manual configuration.
//
// It never runs when GOREX_DIR or GOREX_REXAPI_SOCKET is set (so tests and
// isolated/dev servers never touch the user's real home), and never overwrites
// a real socket, regular file, or symlink owned by upstream Rex. The returned
// cleanup func removes the symlink only if it still points to socket.
func syncRexCompatLink(socket string) func() {
	if runtime.GOOS == "windows" {
		return nil
	}
	if os.Getenv("GOREX_DIR") != "" || os.Getenv("GOREX_REXAPI_SOCKET") != "" {
		return nil
	}
	if filepath.Clean(socket) != filepath.Join(rex.Dir(), "rexapi.sock") {
		return nil
	}
	home, err := os.UserHomeDir()
	if err != nil || home == "" {
		return nil
	}
	linkPath := rexCompatSocketPath(runtime.GOOS, home)
	if linkPath == "" || filepath.Clean(linkPath) == filepath.Clean(socket) {
		return nil
	}
	cleanup, err := ensureCompatSymlink(linkPath, socket)
	if err != nil {
		logf("compat socket link %s: %v", linkPath, err)
		return nil
	}
	return cleanup
}

// ensureCompatSymlink creates or refreshes linkPath -> target without touching
// non-GoRex entries. A returned cleanup func removes linkPath only when it
// still points to target.
func ensureCompatSymlink(linkPath, target string) (func(), error) {
	fi, err := os.Lstat(linkPath)
	switch {
	case errors.Is(err, os.ErrNotExist):
		if err := os.MkdirAll(filepath.Dir(linkPath), 0o700); err != nil {
			return nil, err
		}
		if err := os.Symlink(target, linkPath); err != nil {
			return nil, err
		}
	case err != nil:
		return nil, err
	case fi.Mode()&os.ModeSymlink == 0:
		// Real socket, file, or directory (for example, upstream Rex): never touch.
		return nil, nil
	default:
		existing, err := os.Readlink(linkPath)
		if err != nil {
			return nil, err
		}
		if existing != target {
			if filepath.Base(existing) != "rexapi.sock" {
				// User-managed symlink to something other than GoRex: never touch.
				return nil, nil
			}
			if err := os.Remove(linkPath); err != nil && !errors.Is(err, os.ErrNotExist) {
				return nil, err
			}
			if err := os.Symlink(target, linkPath); err != nil {
				return nil, err
			}
		}
	}
	return func() {
		if got, err := os.Readlink(linkPath); err == nil && got == target {
			_ = os.Remove(linkPath)
		}
	}, nil
}
