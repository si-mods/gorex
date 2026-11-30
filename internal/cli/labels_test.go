package cli

import (
	"encoding/json"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"gorex/internal/rex"
)

func TestLabelsCLI(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("uses POSIX sh")
	}
	_ = startServer(t)

	if code, _, _, errOut := runMain(t, "project", "new", "work", "--dir", t.TempDir()); code != ExitOK {
		t.Fatalf("project new: %d %s", code, errOut)
	}

	// Usage validation errors.
	if code, _, _, _ := runMain(t, "label"); code != ExitUsage {
		t.Fatalf("label without args: got %d, want %d", code, ExitUsage)
	}
	if code, _, _, _ := runMain(t, "label", "-s", "x", "no-equals"); code != ExitUsage {
		t.Fatalf("label malformed pair: got %d, want %d", code, ExitUsage)
	}
	if code, _, _, _ := runMain(t, "new", "--label", "bad=key=val"); code != ExitOK {
		// Note: "bad=key=val" splits on first '=' -> key "bad", value "key=val" (valid).
		t.Fatalf("new with '=' in value should succeed: got %d", code)
	}
	if code, _, _, _ := runMain(t, "new", "--label", "=val"); code != ExitUsage {
		t.Fatalf("new with empty key: got %d, want %d", code, ExitUsage)
	}
	if code, _, _, _ := runMain(t, "ls", "--label", "malformed"); code != ExitUsage {
		t.Fatalf("ls malformed label: got %d, want %d", code, ExitUsage)
	}

	// 1. `gorex new --label`
	code, _, out, errOut := runMain(t, "new", "--label", "owner=ci", "--label", "batch=b1", "--json")
	if code != ExitOK {
		t.Fatalf("new --label: %d %s", code, errOut)
	}
	var newInfo rex.SessionInfo
	if err := json.Unmarshal([]byte(out), &newInfo); err != nil || newInfo.ID == "" {
		t.Fatalf("new JSON %q: %v", out, err)
	}
	if !maps.Equal(newInfo.Labels, map[string]string{"owner": "ci", "batch": "b1"}) {
		t.Fatalf("new labels = %+v", newInfo.Labels)
	}

	// 2. `gorex tab new --label`
	code, _, out, errOut = runMain(t, "tab", "new", "--project", "work", "--label", "owner=ci", "--label", "batch=b2", "--json")
	if code != ExitOK {
		t.Fatalf("tab new --label: %d %s", code, errOut)
	}
	var tabOut tabNewJSON
	if err := json.Unmarshal([]byte(out), &tabOut); err != nil || tabOut.Session == "" {
		t.Fatalf("tab new JSON %q: %v", out, err)
	}

	// 3. `gorex split --label`
	code, _, out, errOut = runMain(t, "split", "-s", newInfo.ID, "--label", "owner=dev", "--label", "batch=b1", "--json")
	if code != ExitOK {
		t.Fatalf("split --label: %d %s", code, errOut)
	}
	var splitOut rex.LayoutCommand
	if err := json.Unmarshal([]byte(out), &splitOut); err != nil || splitOut.New == "" {
		t.Fatalf("split JSON %q: %v", out, err)
	}

	// 4. `gorex ls --label` AND filtering
	listIDs := func(args ...string) []string {
		t.Helper()
		code, _, out, errOut := runMain(t, append([]string{"ls", "--json"}, args...)...)
		if code != ExitOK {
			t.Fatalf("ls %v: %d %s", args, code, errOut)
		}
		var list []rex.SessionInfo
		if err := json.Unmarshal([]byte(out), &list); err != nil {
			t.Fatalf("ls JSON %q: %v", out, err)
		}
		ids := make([]string, 0, len(list))
		for _, in := range list {
			ids = append(ids, in.ID)
		}
		return ids
	}

	if ids := listIDs("--label", "owner=ci"); len(ids) != 2 {
		t.Fatalf("ls --label owner=ci: got %v, want 2 sessions", ids)
	}
	if ids := listIDs("--label", "owner=ci", "--label", "batch=b1"); len(ids) != 1 || ids[0] != newInfo.ID {
		t.Fatalf("ls --label owner=ci --label batch=b1: got %v, want [%s]", ids, newInfo.ID)
	}
	if ids := listIDs("--label", "owner=dev", "--label", "batch=b1"); len(ids) != 1 || ids[0] != splitOut.New {
		t.Fatalf("ls --label owner=dev --label batch=b1: got %v, want [%s]", ids, splitOut.New)
	}
	if ids := listIDs("--label", "owner=ci", "--label", "batch=none"); len(ids) != 0 {
		t.Fatalf("ls unmatched filter: got %v, want empty", ids)
	}

	// 5. `gorex label` update and delete (empty value)
	code, _, out, errOut = runMain(t, "label", "-s", newInfo.ID, "--json", "batch=", "stage=done")
	if code != ExitOK {
		t.Fatalf("label update/delete: %d %s", code, errOut)
	}
	var labelOut struct {
		Session string            `json:"session"`
		Labels  map[string]string `json:"labels"`
	}
	if err := json.Unmarshal([]byte(out), &labelOut); err != nil {
		t.Fatalf("label JSON %q: %v", out, err)
	}
	wantAfter := map[string]string{"owner": "ci", "stage": "done"}
	if labelOut.Session != newInfo.ID || !maps.Equal(labelOut.Labels, wantAfter) {
		t.Fatalf("label output = %+v, want %+v", labelOut, wantAfter)
	}
	if ids := listIDs("--label", "batch=b1"); len(ids) != 1 || ids[0] != splitOut.New {
		t.Fatalf("after deleting batch on %s, ls --label batch=b1 = %v, want [%s]", newInfo.ID, ids, splitOut.New)
	}
	if ids := listIDs("--label", "owner=ci", "--label", "stage=done"); len(ids) != 1 || ids[0] != newInfo.ID {
		t.Fatalf("ls --label owner=ci --label stage=done = %v, want [%s]", ids, newInfo.ID)
	}

	// 6. `gorex delegate --label`
	claudeCfg := t.TempDir()
	t.Setenv("CLAUDE_CONFIG_DIR", claudeCfg)
	workDir := filepath.Join(t.TempDir(), "delwork")
	if err := os.MkdirAll(workDir, 0o755); err != nil {
		t.Fatal(err)
	}
	binDir := t.TempDir()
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
  printf '{"type":"assistant","sessionId":"%%s","message":{"model":"claude-sonnet","content":[{"type":"text","text":"ok:%%s"}]}}\n' "$sid" "$clean" >> "$out"
  printf '{"type":"system","subtype":"turn_duration"}\n' >> "$out"
  printf 'ok:%%s\n> ' "$clean"
done
`, claudeCfg, slug, claudeCfg, slug)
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

	code, _, out, errOut = runMain(t, "delegate", "--agent", "claude", "--dir", workDir, "--keep", "--label", "owner=swarm", "--label", "wave=1", "--timeout", "10s", "--json", "--", "hello")
	if code != ExitOK {
		t.Fatalf("delegate --label: %d out=%q err=%q", code, out, errOut)
	}
	var delOut delegateOutput
	if err := json.Unmarshal([]byte(out), &delOut); err != nil || delOut.Session == "" {
		t.Fatalf("delegate JSON %q: %v", out, err)
	}
	if ids := listIDs("--label", "owner=swarm", "--label", "wave=1"); len(ids) != 1 || ids[0] != delOut.Session {
		t.Fatalf("ls --label owner=swarm --label wave=1 = %v, want [%s]", ids, delOut.Session)
	}
}
