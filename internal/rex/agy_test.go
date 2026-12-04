package rex

import (
	"os"
	"path/filepath"
	"slices"
	"testing"
)

func TestAgyArgAndConvPath(t *testing.T) {
	id := "1f622cf7-559a-4698-8db0-d18e215903f4"
	for _, tc := range []struct {
		args []string
		want string
	}{
		{[]string{"agy", "--resume", id}, id},
		{[]string{"agy", "--conversation=" + id}, id},
		{[]string{"agy", "-r", id}, id},
		{[]string{"agy", "--resume=not-a-uuid"}, ""},
		{[]string{"agy"}, ""},
	} {
		if got := agyArgSession(tc.args); got != tc.want {
			t.Errorf("agyArgSession(%v) = %q, want %q", tc.args, got, tc.want)
		}
	}

	convDir := filepath.Join("/home/alice", ".gemini", "antigravity-cli", "conversations")
	for _, tc := range []struct {
		path string
		want string
	}{
		{filepath.Join(convDir, id+".db"), id},
		{filepath.Join(convDir, id+".db-wal"), id},
		{filepath.Join(convDir, id+".db-shm"), id},
		{filepath.Join(convDir, "not-a-uuid.db"), ""},
		{filepath.Join(convDir, "sub", id+".db"), ""},
		{filepath.Join("/tmp", id+".db"), ""},
	} {
		if got := agyConvPathID(tc.path, convDir); got != tc.want {
			t.Errorf("agyConvPathID(%q) = %q, want %q", tc.path, got, tc.want)
		}
	}
}

func TestAgySessionOpenFile(t *testing.T) {
	home := t.TempDir()
	id := "1f622cf7-559a-4698-8db0-d18e215903f4"
	convDir := filepath.Join(home, ".gemini", "antigravity-cli", "conversations")
	if err := os.MkdirAll(convDir, 0o755); err != nil {
		t.Fatal(err)
	}
	dbPath := filepath.Join(convDir, id+".db")
	f, err := os.Create(dbPath)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()

	paths := openFilePaths(os.Getpid())
	if !slices.ContainsFunc(paths, func(p string) bool { return agyConvPathID(p, convDir) == id }) {
		t.Skipf("openFilePaths did not return %q on this platform/sandbox", dbPath)
	}
	gotID, gotData := agySession(os.Getpid(), []string{"agy"}, home)
	if gotID != id || gotData != filepath.Join(home, ".gemini", "antigravity-cli") {
		t.Errorf("agySession() = (%q, %q), want (%q, ...)", gotID, gotData, id)
	}
}

func TestCommandSessionForegroundNotIdle(t *testing.T) {
	restoreInspect := inspect
	defer func() { inspect = restoreInspect }()
	inspect = func(int) procInfo {
		return procInfo{name: "agy", args: []string{"agy"}, dir: "/tmp"}
	}
	s := &session{command: true, shell: "zsh", p: &pty{}}
	in := SessionInfo{PID: 42}
	s.foreground(&in)
	if in.Idle {
		t.Fatal("command-launched session marked Idle")
	}
	if in.Program != "agy" {
		t.Fatalf("Program = %q, want agy", in.Program)
	}
}
