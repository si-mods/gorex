package cli

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"testing"

	"gorex/internal/rex"
)

func TestUnderTempDir(t *testing.T) {
	temp := os.TempDir()
	cases := []struct {
		name string
		path string
		want bool
	}{
		{"the temporary directory itself", temp, true},
		{"below the temporary directory", filepath.Join(temp, "gx", "data"), true},
		{"a sibling of the temporary directory", filepath.Join(filepath.Dir(filepath.Clean(temp)), "gorex-guard-not-temp"), false},
	}
	for _, c := range cases {
		if got := underTempDir(c.path); got != c.want {
			t.Errorf("%s: underTempDir(%q) = %v, want %v", c.name, c.path, got, c.want)
		}
	}
	if runtime.GOOS != "windows" {
		if !underTempDir(filepath.Join("/tmp", "gx")) {
			t.Error("/tmp/gx is not under the temporary directory")
		}
		if underTempDir("/tmpfoo") {
			t.Error("/tmpfoo counted as under /tmp")
		}
		if underTempDir("/tmpfoo/gx") {
			t.Error("/tmpfoo/gx counted as under /tmp")
		}
	}
}

// A directory that links into the temporary directory counts as under it,
// as a GOREX_DIR spelling /tmp on macOS does.
func TestUnderTempDirFollowsSymlinks(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("needs symbolic links")
	}
	base, target := nonTempDir(t), t.TempDir()
	link := filepath.Join(base, "link")
	if err := os.Symlink(target, link); err != nil {
		t.Skipf("symlink: %v", err)
	}
	if !underTempDir(filepath.Join(link, "gx")) {
		t.Errorf("%s, a link to %s, is not under the temporary directory", link, target)
	}
}

// The guard refuses every command that would create or change sessions on
// a temporary server, and leaves read-only commands working.
func TestEphemeralGuardRefusesMutations(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("uses unix sockets")
	}
	c := startServer(t)
	info, err := c.Create(rex.CreateOptions{Dir: os.TempDir(), Cols: 80, Rows: 24})
	if err != nil {
		t.Fatal(err)
	}
	dir := rex.Dir()
	t.Setenv(AllowEphemeralEnv, "")

	want := fmt.Sprintf("refusing to change sessions on the temporary server at %s; run with %s=1 for an isolated test\n", dir, AllowEphemeralEnv)
	for _, args := range [][]string{
		{"new", "--", "sh"},
		{"split", "-s", info.ID, "--", "sh"},
		{"close", "-s", info.ID},
		{"delegate", "--", "hi"},
	} {
		code, handled, out, errOut := runMain(t, args...)
		if code != ExitUsage || !handled {
			t.Errorf("%v: code=%d handled=%v out=%q err=%q", args, code, handled, out, errOut)
		}
		if errOut != want {
			t.Errorf("%v: err=%q, want %q", args, errOut, want)
		}
	}
	infos, err := c.List()
	if err != nil {
		t.Fatal(err)
	}
	found := false
	for _, in := range infos {
		found = found || in.ID == info.ID
	}
	if !found {
		t.Fatalf("session %s is gone after the refusals", info.ID)
	}

	for _, args := range [][]string{
		{"ls", "--json"},
		{"layout", "--json"},
		{"projects", "--json"},
		{"capture", "-s", info.ID},
		{"version", "--json"},
	} {
		if code, _, out, errOut := runMain(t, args...); code != ExitOK {
			t.Errorf("%v: code=%d out=%q err=%q", args, code, out, errOut)
		}
	}
}

// The opt-in lets an isolated test create and change sessions.
func TestEphemeralGuardAllowsWithEnv(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("uses sh and unix sockets")
	}
	startServer(t)
	t.Setenv(AllowEphemeralEnv, "1")
	if code, _, _, errOut := runMain(t, "project", "new", "work", "--dir", t.TempDir()); code != ExitOK {
		t.Fatalf("project new: %d %s", code, errOut)
	}
	code, _, out, errOut := runMain(t, "new", "--json", "--", "sh")
	if code != ExitOK {
		t.Fatalf("new: %d %s", code, errOut)
	}
	var created struct {
		ID string `json:"id"`
	}
	if err := json.Unmarshal([]byte(out), &created); err != nil || created.ID == "" {
		t.Fatalf("new JSON %q: %v", out, err)
	}
	if code, _, out, errOut := runMain(t, "split", "-s", created.ID, "--json", "--", "sh"); code != ExitOK {
		t.Fatalf("split: %d %s %s", code, out, errOut)
	}
	if code, _, _, errOut := runMain(t, "close", "-s", created.ID); code != ExitOK {
		t.Fatalf("close: %d %s", code, errOut)
	}
}

// A home directory is not temporary, so the guard leaves it alone.
func TestEphemeralGuardLeavesHome(t *testing.T) {
	dir := nonTempDir(t)
	t.Setenv("GOREX_DIR", dir)
	t.Setenv(AllowEphemeralEnv, "")
	if got, ok := ephemeralDir(); ok {
		t.Fatalf("%s counted as temporary (rex.Dir %q)", dir, got)
	}
	var errOut bytes.Buffer
	if code, stop := guardEphemeral(&errOut); stop || code != 0 || errOut.Len() != 0 {
		t.Fatalf("guard: code=%d stop=%v err=%q", code, stop, errOut.String())
	}
}

// nonTempDir makes a directory that is not under the system temporary
// directory, under home; it skips a machine whose home is temporary.
func nonTempDir(t *testing.T) string {
	t.Helper()
	home, err := os.UserHomeDir()
	if err != nil || home == "" {
		t.Skip("no home directory")
	}
	if underTempDir(home) {
		t.Skip("the home directory is under the temporary directory")
	}
	dir, err := os.MkdirTemp(home, "gorex-guard-")
	if err != nil {
		t.Skipf("a directory under home: %v", err)
	}
	t.Cleanup(func() { os.RemoveAll(dir) })
	if underTempDir(dir) {
		t.Skip("the new directory is under the temporary directory")
	}
	return dir
}
