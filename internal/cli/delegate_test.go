package cli

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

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
	if code, _, _, _ := runMain(t, "delegate", "--session", "s1", "--model", "m1", "--", "hi"); code != ExitUsage {
		t.Fatalf("delegate --model with --session: got %d, want %d", code, ExitUsage)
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
model=""
while [ $# -gt 0 ]; do
  case "$1" in
    --session-id|--resume) sid="$2"; shift 2 ;;
    --model) model="$2"; shift 2 ;;
    *) shift ;;
  esac
done
mkdir -p "%s/projects/%s"
out="%s/projects/%s/${sid}.jsonl"
printf '> '
while IFS= read -r line; do
  clean=$(printf '%%s' "$line" | tr -d '\r' | sed 's/\x1b\[200~//g; s/\x1b\[201~//g')
  [ -z "$clean" ] && continue
  prefix="cli"
  [ -n "$model" ] && prefix="cli:$model"
  printf '{"type":"user","sessionId":"%%s","message":{"role":"user","content":"%%s"}}\n' "$sid" "$clean" >> "$out"
  printf '{"type":"assistant","sessionId":"%%s","message":{"model":"claude-sonnet","content":[{"type":"text","text":"%%s:%%s"}]}}\n' "$sid" "$prefix" "$clean" >> "$out"
  printf '{"type":"system","subtype":"turn_duration"}\n' >> "$out"
  printf '%%s:%%s\n> ' "$prefix" "$clean"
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

	// 1b. Sync delegate with --model passes --model through to the agent binary.
	codeM, handledM, outM, errOutM := runMain(t, "delegate", "--agent", "claude", "--model", "acme/fast-model", "--dir", workDir, "--timeout", "10s", "--json", "--", "ping model")
	if codeM != ExitOK || !handledM {
		t.Fatalf("delegate --model: code=%d handled=%v out=%q err=%q", codeM, handledM, outM, errOutM)
	}
	var gotM delegateOutput
	if err := json.Unmarshal([]byte(outM), &gotM); err != nil {
		t.Fatalf("unmarshal --model %q: %v", outM, err)
	}
	if gotM.Status != "completed" || gotM.Result != "cli:acme/fast-model:ping model" {
		t.Fatalf("delegate --model output = %+v", gotM)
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
}

func TestEmitDelegateResultTakenOver(t *testing.T) {
	res := rex.DelegateResult{
		Session:    "s-1",
		Agent:      "claude",
		Status:     "taken_over",
		RawCapture: "partial output before human typed",
	}

	var out, errOut strings.Builder
	code := emitDelegateResult(&out, &errOut, "local", res, true)
	if code != ExitOK {
		t.Fatalf("emitDelegateResult(json, taken_over) code = %d, want %d", code, ExitOK)
	}
	var got delegateOutput
	if err := json.Unmarshal([]byte(out.String()), &got); err != nil {
		t.Fatalf("unmarshal %q: %v", out.String(), err)
	}
	if got.Status != "taken_over" || got.RawCapture != "partial output before human typed" {
		t.Fatalf("json output = %+v", got)
	}

	out.Reset()
	errOut.Reset()
	code = emitDelegateResult(&out, &errOut, "local", res, false)
	if code != ExitOK {
		t.Fatalf("emitDelegateResult(human, taken_over) code = %d, want %d", code, ExitOK)
	}
	if !strings.Contains(out.String(), "partial output before human typed") {
		t.Fatalf("human stdout = %q", out.String())
	}
	if !strings.Contains(errOut.String(), "taken over by user") {
		t.Fatalf("human stderr = %q, want taken over notice", errOut.String())
	}
}
