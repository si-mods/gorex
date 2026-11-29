package cli

import (
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"gorex/internal/rex"
)

// AllowEphemeralEnv lets a command change sessions on a temporary server.
// An end-to-end test sets it explicitly; a shell that inherited GOREX_DIR
// from one does not, so it cannot lose the work of a temporary server.
const AllowEphemeralEnv = "GOREX_ALLOW_EPHEMERAL"

// ephemeralDir returns the server directory when it lies under the
// system temporary directory: the server and its sessions go away with
// the test that started them. A GOREX_DIR set by such a test leaks into
// the shell, which then sends its own commands to that server.
func ephemeralDir() (string, bool) {
	dir := rex.Dir()
	if dir == "" {
		return "", false
	}
	return dir, underTempDir(dir)
}

// guardEphemeral refuses a command that would create or change sessions
// on a temporary server, unless AllowEphemeralEnv allows it. It returns
// ExitUsage for the caller to stop.
func guardEphemeral(errOut io.Writer) (int, bool) {
	if os.Getenv(AllowEphemeralEnv) == "1" {
		return 0, false
	}
	dir, ok := ephemeralDir()
	if !ok {
		return 0, false
	}
	fmt.Fprintf(errOut, "refusing to change sessions on the temporary server at %s; run with %s=1 for an isolated test\n", dir, AllowEphemeralEnv)
	return ExitUsage, true
}

// underTempDir reports whether path is the temporary directory or below
// it, for any of its spellings: os.TempDir (TMPDIR) and /tmp, which on
// macOS is a link to the same place.
func underTempDir(path string) bool {
	path = canonicalPath(path)
	if path == "" {
		return false
	}
	for _, root := range tempRoots() {
		if within(root, path) {
			return true
		}
	}
	return false
}

// tempRoots returns the temporary directories, canonical, without repeats.
func tempRoots() []string {
	var roots []string
	seen := map[string]struct{}{}
	add := func(p string) {
		p = strings.TrimSpace(p)
		if p == "" {
			return
		}
		p = canonicalPath(p)
		if p == "" {
			return
		}
		if _, ok := seen[p]; ok {
			return
		}
		seen[p] = struct{}{}
		roots = append(roots, p)
	}
	add(os.TempDir())
	add("/tmp")
	return roots
}

// within reports whether path is root or below it. filepath.Rel keeps a
// sibling such as /tmpfoo out of /tmp; the separator keeps the check off
// a prefix of a name.
func within(root, path string) bool {
	rel, err := filepath.Rel(root, path)
	if err != nil || filepath.IsAbs(rel) {
		return false
	}
	return rel == "." || rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator))
}

// canonicalPath makes path absolute and resolves the links of the part
// that exists; a path not made yet keeps its missing tail, joined to the
// resolved directory above it.
func canonicalPath(path string) string {
	path = filepath.Clean(path)
	if !filepath.IsAbs(path) {
		abs, err := filepath.Abs(path)
		if err != nil {
			return path
		}
		path = abs
	}
	if real, err := filepath.EvalSymlinks(path); err == nil {
		return real
	}
	parent, tail := path, []string{}
	for {
		next := filepath.Dir(parent)
		if next == parent {
			return path
		}
		tail = append(tail, filepath.Base(parent))
		parent = next
		if real, err := filepath.EvalSymlinks(parent); err == nil {
			for i := len(tail) - 1; i >= 0; i-- {
				real = filepath.Join(real, tail[i])
			}
			return real
		}
	}
}
