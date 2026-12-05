//go:build darwin || linux || windows

package rex

import (
	"path/filepath"
	"slices"
	"testing"
	"time"
)

func TestOSC7577AgentSession(t *testing.T) {
	id := convID
	ompPath := "/Users/alice/.omp/agent/sessions/-repos-proj/2026-12-05T00-00-00-000Z_" + id + ".jsonl"
	piPath := "/Users/alice/.pi/agent/sessions/--Users-alice-proj--/2026-12-05T00-00-00-000Z_" + id + ".jsonl"

	for _, tc := range []struct {
		program  string
		cmd      []string
		cwd      string
		wantID   string
		wantFile string
	}{
		{"claude", []string{"/usr/local/bin/claude", "--resume", id}, "", id, ""},
		{"claude", []string{"claude.exe", "-r=" + id}, "", id, ""},
		{"codex", []string{`C:\Users\alice\AppData\Roaming\npm\codex.cmd`, "resume", id}, "", id, ""},
		{"omp", []string{"/Users/alice/.local/bin/omp", "--restore", ompPath}, "", id, ompPath},
		{"omp", []string{"omp", "--resume", id}, "", id, ""},
		{"pi", []string{"pi", "--session", piPath}, "", id, piPath},
		{"pi", []string{"pi", "--session", id}, "", id, ""},
		{"codex", []string{"codex", "resume", id}, "", id, ""},
		{"agy", []string{`C:\Users\alice\AppData\Local\agy\bin\agy.exe`, "--resume", id}, "", id, ""},
		// Mismatched executable is ignored.
		{"claude", []string{"omp", "--resume", id}, "", "", ""},
		// Invalid UUID is ignored.
		{"agy", []string{"agy", "--resume", "not-a-uuid"}, "", "", ""},
	} {
		rec := &ProgramResumeRecord{Command: tc.cmd, Cwd: tc.cwd, Chosen: true}
		gotID, gotFile := osc7577AgentSession(tc.program, rec)
		if gotID != tc.wantID || gotFile != tc.wantFile {
			t.Errorf("osc7577AgentSession(%q, %v) = (%q, %q), want (%q, %q)", tc.program, tc.cmd, gotID, gotFile, tc.wantID, tc.wantFile)
		}
	}
}

func TestPortableResumeArgvAndRefusal(t *testing.T) {
	quiet := time.Now().Add(-time.Minute)
	cloudDevin := SessionInfo{
		Program:    "devin",
		Dir:        "/src/proj",
		LastOutput: quiet,
		Resume: []ProgramResumeRecord{{
			Command: []string{"/usr/local/bin/devin", "--cloud", "-r", "sess-123"},
			Chosen:  true,
		}},
	}
	argv, ok := portableResumeArgv(cloudDevin, "/src/proj")
	if !ok || !slices.Equal(argv, []string{"devin", "--cloud", "-r", "sess-123"}) {
		t.Fatalf("portableResumeArgv(cloudDevin) = (%v, %v)", argv, ok)
	}
	if why := TeleportRefusal(cloudDevin); why != "" {
		t.Fatalf("TeleportRefusal(cloudDevin) = %q, want empty", why)
	}

	// Local Devin (no --cloud) is refused.
	localDevin := cloudDevin
	localDevin.Resume = []ProgramResumeRecord{{
		Command: []string{"devin", "-r", "whip-meteor"},
		Chosen:  true,
	}}
	if _, ok := portableResumeArgv(localDevin, "/src/proj"); ok {
		t.Error("local devin should not be portable")
	}
	if why := TeleportRefusal(localDevin); why != TeleportProgram {
		t.Errorf("TeleportRefusal(localDevin) = %q, want %q", why, TeleportProgram)
	}

	// External absolute path outside work tree is refused.
	extPath := cloudDevin
	extPath.Resume = []ProgramResumeRecord{{
		Command: []string{"/usr/bin/mytool", "--config", "/etc/secret.conf"},
		Chosen:  true,
	}}
	if _, ok := portableResumeArgv(extPath, "/src/proj"); ok {
		t.Error("external absolute path should be refused")
	}
	if why := TeleportRefusal(extPath); why != TeleportProgram {
		t.Errorf("TeleportRefusal(extPath) = %q, want %q", why, TeleportProgram)
	}

	// External absolute path in --flag=/abs/path form is also refused.
	extFlag := cloudDevin
	extFlag.Resume = []ProgramResumeRecord{{
		Command: []string{"/usr/bin/mytool", "--config=/etc/secret.conf"},
		Chosen:  true,
	}}
	if _, ok := portableResumeArgv(extFlag, "/src/proj"); ok {
		t.Error("external absolute path in --flag= form should be refused")
	}

	// Path inside work tree (both standalone and --flag= form) is allowed and rewritten on target.
	inTree := cloudDevin
	inTree.Program = "mytool"
	inTree.Resume = []ProgramResumeRecord{{
		Command: []string{`C:\tools\mytool.cmd`, "/src/proj/sub/file.txt", "--out=/src/proj/sub/out.txt"},
		Chosen:  true,
	}}
	argv, ok = portableResumeArgv(inTree, "/src/proj")
	if !ok || !slices.Equal(argv, []string{"mytool", "/src/proj/sub/file.txt", "--out=/src/proj/sub/out.txt"}) {
		t.Fatalf("portableResumeArgv(inTree) = (%v, %v)", argv, ok)
	}
	targetTree := filepath.Join(string(filepath.Separator)+"dst", "wt")
	rewritten, ok := rewriteResumeArgv(argv, "/src/proj", targetTree)
	wantPath := filepath.Join(targetTree, "sub", "file.txt")
	wantOut := "--out=" + filepath.Join(targetTree, "sub", "out.txt")
	if !ok || !slices.Equal(rewritten, []string{"mytool", wantPath, wantOut}) {
		t.Fatalf("rewriteResumeArgv = (%v, %v), want [mytool %s %s]", rewritten, ok, wantPath, wantOut)
	}
}

func TestManifestCheckResume(t *testing.T) {
	base := TeleportManifest{
		Version: teleportVersion,
		Program: "resume",
		Head:    "0123456789abcdef0123456789abcdef01234567",
		Remotes: []string{"https://example.com/a/b.git"},
		Link:    "0123456789ab",
	}
	okM := base
	okM.ResumeArgv = []string{"devin", "--cloud", "-r", "sess-123"}
	if err := okM.check(); err != nil {
		t.Fatalf("valid resume manifest failed: %v", err)
	}
	badPath := base
	badPath.ResumeArgv = []string{"/usr/bin/devin", "--cloud"}
	if err := badPath.check(); err == nil {
		t.Error("manifest with absolute argv[0] should fail check")
	}
	badEmpty := base
	if err := badEmpty.check(); err == nil {
		t.Error("manifest with empty ResumeArgv should fail check")
	}
	badExt := base
	badExt.Root = "/src/proj"
	badExt.ResumeArgv = []string{"mytool", "--config=/etc/secret.conf"}
	if err := badExt.check(); err == nil {
		t.Error("manifest with external --flag=/path should fail check")
	}
}

func TestValidAgentFile(t *testing.T) {
	cfg := t.TempDir()
	inCfg := filepath.Join(cfg, "sessions", "a.jsonl")
	writeFile(t, inCfg, "{}\n")
	if got := validAgentFile(inCfg, cfg); got != inCfg {
		t.Fatalf("validAgentFile(inCfg) = %q, want %q", got, inCfg)
	}
	if got := validAgentFile(filepath.Join(cfg, "sessions", "missing.jsonl"), cfg); got != "" {
		t.Fatalf("validAgentFile(missing) = %q, want empty", got)
	}
	outside := filepath.Join(t.TempDir(), "a.jsonl")
	writeFile(t, outside, "{}\n")
	if got := validAgentFile(outside, cfg); got != "" {
		t.Fatalf("validAgentFile(outside) = %q, want empty", got)
	}
}
