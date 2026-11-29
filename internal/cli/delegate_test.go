package cli

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"gorex/internal/rex"
)

func TestDelegateCLI(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("fake POSIX TUI script")
	}
	_ = startServer(t)

	// Usage validation errors.
	if code, _, _, _ := runMain(t, "delegate"); code != ExitUsage {
		t.Fatalf("delegate without prompt: got %d, want %d", code, ExitUsage)
	}
	if code, _, _, _ := runMain(t, "delegate", "--mode", "bogus", "--", "hi"); code != ExitUsage {
		t.Fatalf("delegate bad mode: got %d, want %d", code, ExitUsage)
	}

	claudeCfg := t.TempDir()
	t.Setenv("CLAUDE_CONFIG_DIR", claudeCfg)
	workDir := filepath.Join(t.TempDir(), "work")
	if err := os.MkdirAll(workDir, 0o755); err != nil {
		t.Fatal(err)
	}

	binDir := t.TempDir()
	// Compute Claude's project slug (replace non-alnum with '-').
	slug := strings.Map(func(r rune) rune {
		if (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') || (r >= '0' && r <= '9') {
			return r
		}
		return '-'
	}, workDir)
	script := fmt.Sprintf(`#!/bin/sh
sid=""
while [ $# -gt 0 ]; do
  case "$1" in
    --session-id|--resume) sid="$2"; shift 2 ;;
    *) shift ;;
  esac
done
mkdir -p "%s/projects/%s"
out="%s/projects/%s/${sid}.jsonl"
printf '> '
while IFS= read -r line; do
  clean=$(printf '%%s' "$line" | tr -d '\r' | sed 's/\x1b\[200~//g; s/\x1b\[201~//g')
  [ -z "$clean" ] && continue
  printf '{"type":"user","sessionId":"%%s","message":{"role":"user","content":"%%s"}}\n' "$sid" "$clean" >> "$out"
  printf '{"type":"assistant","sessionId":"%%s","message":{"model":"claude-sonnet","content":[{"type":"text","text":"cli:%%s"}]}}\n' "$sid" "$clean" >> "$out"
  printf '{"type":"system","subtype":"turn_duration"}\n' >> "$out"
  printf 'cli:%%s\n> ' "$clean"
done
`, claudeCfg, slug, claudeCfg, slug)
	if err := os.WriteFile(filepath.Join(binDir, "claude"), []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", binDir+":"+os.Getenv("PATH"))
	t.Setenv("SHELL", "/bin/sh")
	// The server finds the agent through a login shell (sh -l), which reads
	// the user's profile. An empty HOME keeps a real claude that the profile
	// puts first in PATH from replacing the fake one (as #1266 did for
	// internal/rex).
	t.Setenv("HOME", t.TempDir())
	t.Setenv("ENV", "")
	t.Setenv("BASH_ENV", "")
	t.Setenv("ZDOTDIR", t.TempDir())
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	rex.ResetAgentsCacheForTest()
	t.Cleanup(rex.ResetAgentsCacheForTest)

	// 1. Sync delegate with --keep --json.
	code, handled, out, errOut := runMain(t, "delegate", "--agent", "claude", "--dir", workDir, "--keep", "--timeout", "10s", "--json", "--", "ping one")
	if code != ExitOK || !handled {
		t.Fatalf("delegate: code=%d handled=%v out=%q err=%q", code, handled, out, errOut)
	}
	var got delegateOutput
	if err := json.Unmarshal([]byte(out), &got); err != nil {
		t.Fatalf("unmarshal %q: %v", out, err)
	}
	if got.Status != "completed" || got.Result != "cli:ping one" || got.Session == "" || !rex.IsUUID(got.AgentSession) {
		t.Fatalf("delegate output = %+v", got)
	}
	if got.ServerDir != rex.Dir() {
		t.Fatalf("delegate serverDir = %q, want %q", got.ServerDir, rex.Dir())
	}
	if got.Lifecycle == nil || got.Lifecycle.ID == "" || got.Lifecycle.Owner != "delegate" {
		t.Fatalf("delegate output lifecycle = %+v, want the managed instance", got.Lifecycle)
	}
	// --keep leaves the tab the turn ran in open.
	if rec := lifecycleRecordOf(t, "lifecycle", "get", got.Lifecycle.ID, "--owner", got.Lifecycle.Owner, "--json"); rec["state"] != "idle" {
		t.Fatalf("kept record = %v, want state idle", rec)
	}

	// A clean synchronous exit without --keep closes its tab, as before.
	code, _, outClosed, errOutClosed := runMain(t, "delegate", "--agent", "claude", "--dir", workDir,
		"--timeout", "10s", "--json", "--", "ping close")
	if code != ExitOK {
		t.Fatalf("delegate close-exit: code=%d out=%q err=%q", code, outClosed, errOutClosed)
	}
	var gotClosed delegateOutput
	if err := json.Unmarshal([]byte(outClosed), &gotClosed); err != nil || gotClosed.Lifecycle == nil {
		t.Fatalf("delegate close-exit output = %q (%v)", outClosed, err)
	}
	if rec := lifecycleRecordOf(t, "lifecycle", "get", gotClosed.Lifecycle.ID, "--owner", gotClosed.Lifecycle.Owner, "--json"); rec["state"] != "closed" {
		t.Fatalf("record after a clean exit = %v, want state closed", rec)
	}

	// 2. Warm follow-up with --session.
	code, _, out2, errOut2 := runMain(t, "delegate", "--session", got.Session, "--timeout", "10s", "--json", "--", "ping two")
	if code != ExitOK {
		t.Fatalf("delegate --session: code=%d out=%q err=%q", code, out2, errOut2)
	}
	var got2 delegateOutput
	if err := json.Unmarshal([]byte(out2), &got2); err != nil || got2.Result != "cli:ping two" {
		t.Fatalf("delegate --session output = %q (%v)", out2, err)
	}

	// 3. Fetch result with --result.
	code, _, out3, errOut3 := runMain(t, "delegate", "--result", got.Session, "--json")
	if code != ExitOK {
		t.Fatalf("delegate --result: code=%d out=%q err=%q", code, out3, errOut3)
	}
	var got3 delegateOutput
	if err := json.Unmarshal([]byte(out3), &got3); err != nil || got3.Result != "cli:ping two" {
		t.Fatalf("delegate --result output = %q (%v)", out3, err)
	}

	// Clean up kept session.
	_, _, _, _ = runMain(t, "close", "-s", got.Session)

	// 4. Async delegate must NOT kill the session even if the turn finishes quickly.
	code, _, out4, errOut4 := runMain(t, "delegate", "--agent", "claude", "--dir", workDir, "--async", "--json", "--", "async ping")
	if code != ExitOK {
		t.Fatalf("delegate --async: code=%d out=%q err=%q", code, out4, errOut4)
	}
	var got4 delegateOutput
	if err := json.Unmarshal([]byte(out4), &got4); err != nil || got4.Session == "" {
		t.Fatalf("delegate --async output = %q (%v)", out4, err)
	}
	code, _, resOut, resErr := runMain(t, "delegate", "--result", got4.Session, "--json")
	if code != ExitOK {
		t.Fatalf("delegate --result after --async: code=%d out=%q err=%q", code, resOut, resErr)
	}
	_, _, _, _ = runMain(t, "close", "-s", got4.Session)

	// 5. When the agent TUI swallows every prompt attempt (input box stays
	// empty), delegate --async must exit non-zero with status="failed" instead
	// of falsely returning status="running" (#1285).
	dropScript := `#!/bin/sh
stty raw -echo
printf '\033[?2004h> '
while :; do dd bs=256 count=1 >/dev/null 2>&1; done
`
	if err := os.WriteFile(filepath.Join(binDir, "claude"), []byte(dropScript), 0o755); err != nil {
		t.Fatal(err)
	}
	code, _, out5, errOut5 := runMain(t, "delegate", "--agent", "claude", "--dir", workDir, "--async", "--json", "--", "swallowed prompt")
	if code != ExitFailed {
		t.Fatalf("delegate --async swallowed: code=%d, want %d (out=%q err=%q)", code, ExitFailed, out5, errOut5)
	}
	var got5 delegateOutput
	if err := json.Unmarshal([]byte(out5), &got5); err != nil {
		t.Fatalf("unmarshal failed output %q: %v", out5, err)
	}
	if got5.Status != "failed" || got5.Error == "" {
		t.Fatalf("delegate --async swallowed output = %+v, want status=failed and non-empty error", got5)
	}
	if got5.Session != "" {
		_, _, _, _ = runMain(t, "close", "-s", got5.Session)
	}

	// 6. The lifecycle protocol carries --id and --owner: a repeat call with
	// the same (owner, id) returns the instance that is already there.
	if err := os.WriteFile(filepath.Join(binDir, "claude"), []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	taskArgs := []string{"delegate", "--agent", "claude", "--dir", workDir, "--keep",
		"--id", "task-6", "--owner", "coord", "--ttl", "1h", "--timeout", "10s", "--json", "--", "ping six"}
	code, _, out6, errOut6 := runMain(t, taskArgs...)
	if code != ExitOK {
		t.Fatalf("delegate --id: code=%d out=%q err=%q", code, out6, errOut6)
	}
	var got6 delegateOutput
	if err := json.Unmarshal([]byte(out6), &got6); err != nil {
		t.Fatalf("unmarshal %q: %v", out6, err)
	}
	if got6.Status != "completed" || got6.Result != "cli:ping six" || got6.Lifecycle == nil ||
		got6.Lifecycle.ID != "task-6" || got6.Lifecycle.Owner != "coord" {
		t.Fatalf("delegate --id output = %+v", got6)
	}
	rec6 := lifecycleRecordOf(t, "lifecycle", "get", "task-6", "--owner", "coord", "--json")
	if rec6["state"] != "idle" || rec6["ttl_ms"] != float64(time.Hour.Milliseconds()) {
		t.Fatalf("kept record = %v, want idle with its --ttl", rec6)
	}

	// A repeat returns that tab: same session, same tab, no second spawn.
	code, _, out7, errOut7 := runMain(t, taskArgs...)
	if code != ExitOK {
		t.Fatalf("delegate --id repeat: code=%d out=%q err=%q", code, out7, errOut7)
	}
	var got7 delegateOutput
	if err := json.Unmarshal([]byte(out7), &got7); err != nil {
		t.Fatalf("unmarshal %q: %v", out7, err)
	}
	rec7 := lifecycleRecordOf(t, "lifecycle", "get", "task-6", "--owner", "coord", "--json")
	if got7.Session != got6.Session || got7.Lifecycle == nil || got7.Lifecycle.ID != "task-6" ||
		rec7["tab_id"] != rec6["tab_id"] {
		t.Fatalf("repeat spawn = %+v (tab %v), want the same tab %v", got7, rec7["tab_id"], rec6["tab_id"])
	}

	// A different spec under the same (owner, id) conflicts.
	code, _, out8, errOut8 := runMain(t, "delegate", "--agent", "claude", "--dir", workDir, "--keep",
		"--id", "task-6", "--owner", "coord", "--json", "--", "different prompt")
	if code != ExitFailed || !strings.Contains(out8+errOut8, "different options") {
		t.Fatalf("conflicting repeat: code=%d out=%q err=%q, want the conflict", code, out8, errOut8)
	}
	_, _, _, _ = runMain(t, "close", "-s", got6.Session)
}

// lifecycleRecordOf runs "gorex lifecycle ..." and returns its JSON record.
func lifecycleRecordOf(t *testing.T, args ...string) map[string]any {
	t.Helper()
	code, _, out, errOut := runMain(t, args...)
	if code != ExitOK {
		t.Fatalf("%v: code=%d out=%q err=%q", args, code, out, errOut)
	}
	var rec map[string]any
	if err := json.Unmarshal([]byte(out), &rec); err != nil {
		t.Fatalf("%v output %q: %v", args, out, err)
	}
	return rec
}
