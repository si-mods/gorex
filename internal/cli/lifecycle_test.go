package cli

import (
	"bytes"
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

func TestLifecycleUsage(t *testing.T) {
	startServer(t)
	if code, _, _, _ := runMain(t, "lifecycle"); code != ExitUsage {
		t.Fatalf("lifecycle without a command: %d, want %d", code, ExitUsage)
	}
	if code, _, _, _ := runMain(t, "lifecycle", "get"); code != ExitUsage {
		t.Fatalf("lifecycle get without an id: %d, want %d", code, ExitUsage)
	}
	if code, _, _, _ := runMain(t, "lifecycle", "close"); code != ExitUsage {
		t.Fatalf("lifecycle close without an id: %d, want %d", code, ExitUsage)
	}
	code, _, out, _ := runMain(t, "lifecycle", "list", "--json")
	if code != ExitOK {
		t.Fatalf("lifecycle list: %d", code)
	}
	var list struct {
		Lifecycles []*rex.Lifecycle `json:"lifecycles"`
	}
	if err := json.Unmarshal([]byte(out), &list); err != nil || list.Lifecycles == nil || len(list.Lifecycles) != 0 {
		t.Fatalf("empty list = %q: %v", out, err)
	}
	if code, _, _, errOut := runMain(t, "lifecycle", "get", "nope"); code != ExitFailed ||
		!strings.Contains(errOut, "lifecycle_not_found") {
		t.Fatalf("get miss = %d %q", code, errOut)
	}
	// A spawn is not a lifecycle command: delegate spawns.
	if code, _, _, _ := runMain(t, "lifecycle", "spawn"); code != ExitUsage {
		t.Fatalf("lifecycle spawn = %d, want %d", code, ExitUsage)
	}
}

// fakeClaudeScript writes the test's fake interactive Claude: it records the
// turns in CLAUDE_CONFIG_DIR and waits for FAKE_CLAUDE_SIG before answering,
// so a waiter can be woken by the turn's end, not by its start.
func fakeClaudeScript(t *testing.T, cfgDir, workDir string) {
	t.Helper()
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
  i=0
  while [ ! -f "$FAKE_CLAUDE_SIG" ]; do
    sleep 0.05
    i=$((i+1))
    [ $i -gt 600 ] && break
  done
  printf '{"type":"assistant","sessionId":"%%s","message":{"model":"claude-sonnet","content":[{"type":"text","text":"cli:%%s"}]}}\n' "$sid" "$clean" >> "$out"
  printf '{"type":"system","subtype":"turn_duration"}\n' >> "$out"
  printf 'cli:%%s\n> ' "$clean"
done
`, cfgDir, slug, cfgDir, slug)
	binDir := t.TempDir()
	if err := os.WriteFile(filepath.Join(binDir, "claude"), []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", binDir+":"+os.Getenv("PATH"))
	t.Setenv("SHELL", "/bin/sh")
	t.Setenv("HOME", t.TempDir())
	t.Setenv("ENV", "")
	t.Setenv("BASH_ENV", "")
	t.Setenv("ZDOTDIR", t.TempDir())
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	rex.ResetAgentsCacheForTest()
	t.Cleanup(rex.ResetAgentsCacheForTest)
}

func TestLifecycleWaitAndClose(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("fake POSIX TUI script")
	}
	startServer(t)
	cfgDir := t.TempDir()
	sig := filepath.Join(t.TempDir(), "turn-done")
	t.Setenv("CLAUDE_CONFIG_DIR", cfgDir)
	t.Setenv("FAKE_CLAUDE_SIG", sig)
	work := filepath.Join(t.TempDir(), "work")
	if err := os.MkdirAll(work, 0o755); err != nil {
		t.Fatal(err)
	}
	fakeClaudeScript(t, cfgDir, work)

	c, err := rex.Connect()
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	spawned, err := c.LifecycleSpawn(rex.LifecycleSpawnOptions{
		ID: "cli-e2e", Owner: "cli-test", Kind: "agent", Dir: work,
		Agent: rex.LifecycleAgentSpec{ID: "claude"}, Prompt: "wait for the signal",
		Keep: true, WaitUntil: "ready",
	})
	if err != nil {
		t.Fatalf("spawn: %v", err)
	}
	if spawned.Lifecycle.State != rex.LifecycleBusy {
		t.Fatalf("spawn state = %s, want busy", spawned.Lifecycle.State)
	}

	// The waiter subscribes first, then reads the record: the turn ends
	// while it waits, so only the event stream can wake it.
	wc, err := rex.Connect()
	if err != nil {
		t.Fatal(err)
	}
	defer wc.Close()
	type result struct {
		code int
		out  string
		err  string
	}
	done := make(chan result, 1)
	var out, errOut bytes.Buffer
	go func() {
		code, _ := waitLifecycleCmd(wc, "cli-e2e", "cli-test", "idle", 60*time.Second, true, &out, &errOut)
		done <- result{code: code, out: out.String(), err: errOut.String()}
	}()
	select {
	case r := <-done:
		t.Fatalf("wait returned before the turn ended: %+v", r)
	case <-time.After(700 * time.Millisecond):
	}
	if err := os.WriteFile(sig, []byte("done"), 0o644); err != nil {
		t.Fatal(err)
	}
	var got result
	select {
	case got = <-done:
	case <-time.After(30 * time.Second):
		t.Fatal("wait was not woken by the lifecycle event")
	}
	if got.code != ExitOK {
		t.Fatalf("wait = %d %q %q", got.code, got.out, got.err)
	}
	var rec rex.Lifecycle
	if err := json.Unmarshal([]byte(got.out), &rec); err != nil || rec.State != rex.LifecycleIdle {
		t.Fatalf("wait record = %q: %v", got.out, err)
	}

	// The CLI reads the same record and closes it, keeping the branch.
	code, _, out2, errOut2 := runMain(t, "lifecycle", "get", "cli-e2e", "--owner", "cli-test", "--json")
	if code != ExitOK {
		t.Fatalf("get: %d %s", code, errOut2)
	}
	var got2 rex.Lifecycle
	if err := json.Unmarshal([]byte(out2), &got2); err != nil || got2.State != rex.LifecycleIdle || got2.TabID == "" {
		t.Fatalf("get = %q: %v", out2, err)
	}
	code, _, _, errOut3 := runMain(t, "lifecycle", "close", "cli-e2e", "--owner", "cli-test", "--keep-branch")
	if code != ExitOK {
		t.Fatalf("close: %d %s", code, errOut3)
	}
	code, _, out4, _ := runMain(t, "lifecycle", "list", "--owner", "cli-test", "--state", "closed", "--json")
	if code != ExitOK {
		t.Fatalf("list closed: %d", code)
	}
	var list struct {
		Lifecycles []*rex.Lifecycle `json:"lifecycles"`
	}
	if err := json.Unmarshal([]byte(out4), &list); err != nil || len(list.Lifecycles) != 1 ||
		list.Lifecycles[0].State != rex.LifecycleClosed {
		t.Fatalf("list closed = %q: %v", out4, err)
	}
}
