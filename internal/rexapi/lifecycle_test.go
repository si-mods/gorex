package rexapi

import (
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"
	"time"

	"gorex/internal/rex"
)

// lifecycleSpawnArgs is a shell lifecycle's spawn, quick to reach idle.
func lifecycleSpawnArgs(id, owner, dir string) map[string]any {
	return map[string]any{"id": id, "owner": owner, "kind": "shell", "dir": dir}
}

// lifecycleRecord returns a result's lifecycle object.
func lifecycleRecord(t *testing.T, res map[string]any) map[string]any {
	t.Helper()
	rec, ok := res["lifecycle"].(map[string]any)
	if !ok {
		t.Fatalf("no lifecycle in %v", res)
	}
	return rec
}

// stringOf reads a string a payload may omit.
func stringOf(v any) string {
	s, _ := v.(string)
	return s
}

// readLifecycleEvent reads control events until one of the lifecycle's.
func readLifecycleEvent(t *testing.T, c *testConn, id string) map[string]any {
	t.Helper()
	for {
		m := c.next()
		if m["type"] != "event" {
			continue
		}
		payload, _ := m["payload"].(map[string]any)
		if payload["type"] != "session_event" {
			continue
		}
		body, _ := payload["payload"].(map[string]any)
		ev, _ := body["event"].(map[string]any)
		if ev["type"] != "gorex.lifecycle_changed" {
			continue
		}
		rec, _ := ev["payload"].(map[string]any)
		if rec["id"] == id {
			return rec
		}
	}
}

func TestLifecycleMethods(t *testing.T) {
	f := startFixture(t)
	c := f.dialControl()
	wel := c.hello(apiRevision)
	if fs, _ := wel["features"].([]any); !slices.Contains(fs, any(featureLifecycle)) {
		t.Fatalf("welcome features %v lack %s", fs, featureLifecycle)
	}
	if vs, _ := wel["feature_versions"].(map[string]any); vs[featureLifecycle] != float64(featureLifecycleVersion) {
		t.Fatalf("welcome feature_versions %v lack %s", wel["feature_versions"], featureLifecycle)
	}
	callChecked(t, c, "session.attach_all", map[string]any{"event_scope": "all"})

	dir1 := realDir(t, t.TempDir())
	dir2 := realDir(t, t.TempDir())

	spawned := callChecked(t, c, "gorex.lifecycle.spawn", lifecycleSpawnArgs("L-1", "test", dir1))
	if spawned["created"] != true {
		t.Fatalf("spawn created = %v", spawned["created"])
	}
	rec := lifecycleRecord(t, spawned)
	if rec["state"] != "idle" || rec["owner"] != "test" || rec["kind"] != "shell" {
		t.Fatalf("spawn lifecycle = %v", rec)
	}
	tab, _ := rec["tab_id"].(string)
	if tab == "" || tab[:7] != "window:" {
		t.Fatalf("spawn tab_id = %q", rec["tab_id"])
	}
	panes, _ := rec["pane_ids"].([]any)
	if len(panes) != 1 || panes[0].(string)[:6] != "block:" {
		t.Fatalf("spawn pane_ids = %v", rec["pane_ids"])
	}
	tabID := tab

	// The same (owner, id) and options return the same lifecycle.
	again := callChecked(t, c, "gorex.lifecycle.spawn", lifecycleSpawnArgs("L-1", "test", dir1))
	if again["created"] != false {
		t.Fatalf("second spawn created = %v", again["created"])
	}
	rec2 := lifecycleRecord(t, again)
	if rec2["tab_id"] != tabID || rec2["seq"] != rec["seq"] {
		t.Fatalf("second spawn = %v, first %v", rec2, rec)
	}
	// Another spec under the same key is a conflict.
	if e := failure(t, c.request("c1", "gorex.lifecycle.spawn", lifecycleSpawnArgs("L-1", "test", dir2))); e["code"] != "conflict" {
		t.Fatalf("changed spec code = %v, want conflict", e["code"])
	}

	// get by (owner, id), by tab, and a miss.
	got := lifecycleRecord(t, callChecked(t, c, "gorex.lifecycle.get", map[string]any{"id": "L-1", "owner": "test"}))
	if got["tab_id"] != tabID {
		t.Fatalf("get by id = %v", got)
	}
	if byTab := lifecycleRecord(t, callChecked(t, c, "gorex.lifecycle.get", map[string]any{"tab_id": tabID})); byTab["id"] != "L-1" {
		t.Fatalf("get by tab = %v", byTab)
	}
	if e := failure(t, c.request("g0", "gorex.lifecycle.get", map[string]any{"id": "nope", "owner": "test"})); e["code"] != "not_found" {
		t.Fatalf("get miss code = %v, want not_found", e["code"])
	}
	if e := failure(t, c.request("g1", "gorex.lifecycle.get", map[string]any{})); e["code"] != "bad_request" {
		t.Fatalf("get no key code = %v, want bad_request", e["code"])
	}
	// get by the Rex session of the project.
	project, _ := got["project_id"].(string)
	if project == "" {
		t.Fatalf("lifecycle has no project: %v", got)
	}
	if bySession := lifecycleRecord(t, callChecked(t, c, "gorex.lifecycle.get", map[string]any{"session_id": project})); bySession["id"] != "L-1" {
		t.Fatalf("get by session = %v", bySession)
	}

	// list filters.
	if l := callChecked(t, c, "gorex.lifecycle.list", map[string]any{"owner": "test"}); len(l["lifecycles"].([]any)) != 1 {
		t.Fatalf("list owner = %v", l)
	}
	if l := callChecked(t, c, "gorex.lifecycle.list", map[string]any{"owner": "test", "state": "idle"}); len(l["lifecycles"].([]any)) != 1 {
		t.Fatalf("list state idle = %v", l)
	}
	if l := callChecked(t, c, "gorex.lifecycle.list", map[string]any{"owner": "test", "state": "busy"}); len(l["lifecycles"].([]any)) != 0 {
		t.Fatalf("list state busy = %v", l)
	}
	if l := callChecked(t, c, "gorex.lifecycle.list", map[string]any{"owner": "test", "prefix": "other-"}); len(l["lifecycles"].([]any)) != 0 {
		t.Fatalf("list prefix = %v", l)
	}
	if e := failure(t, c.request("l0", "gorex.lifecycle.list", map[string]any{"state": "nope"})); e["code"] != "bad_request" {
		t.Fatalf("list bad state code = %v", e["code"])
	}

	// close is idempotent: the second call returns the closed record.
	closed := lifecycleRecord(t, callChecked(t, c, "gorex.lifecycle.close", map[string]any{"id": "L-1", "owner": "test"}))
	if closed["state"] != "closed" {
		t.Fatalf("close = %v", closed)
	}
	closedAgain := lifecycleRecord(t, callChecked(t, c, "gorex.lifecycle.close", map[string]any{"id": "L-1", "owner": "test"}))
	if closedAgain["state"] != "closed" || closedAgain["seq"] != closed["seq"] {
		t.Fatalf("second close = %v, first %v", closedAgain, closed)
	}
	// A late retry sees the tombstone, not a new tab.
	if late := callChecked(t, c, "gorex.lifecycle.spawn", lifecycleSpawnArgs("L-1", "test", dir1)); late["created"] != false ||
		lifecycleRecord(t, late)["state"] != "closed" {
		t.Fatalf("spawn after close = %v", late)
	}
}

func TestLifecycleReap(t *testing.T) {
	f := startFixture(t)
	c := f.dialControl()
	c.hello(apiRevision)
	callChecked(t, c, "session.attach_all", map[string]any{"event_scope": "all"})

	args := lifecycleSpawnArgs("R-1", "reaper", realDir(t, t.TempDir()))
	args["ttl_ms"] = 1
	callChecked(t, c, "gorex.lifecycle.spawn", args)

	// The TTL of an idle lifecycle expires at once.
	time.Sleep(5 * time.Millisecond)
	dried := callChecked(t, c, "gorex.lifecycle.reap", map[string]any{"owner": "reaper", "dry_run": true})
	if ids, _ := dried["reaped"].([]any); len(ids) != 1 || ids[0] != "R-1" {
		t.Fatalf("dry reap = %v", dried)
	}
	if got := lifecycleRecord(t, callChecked(t, c, "gorex.lifecycle.get", map[string]any{"id": "R-1", "owner": "reaper"})); got["state"] != "idle" {
		t.Fatalf("dry run closed the lifecycle: %v", got)
	}
	res := callChecked(t, c, "gorex.lifecycle.reap", map[string]any{"owner": "reaper"})
	if ids, _ := res["reaped"].([]any); len(ids) != 1 || ids[0] != "R-1" {
		t.Fatalf("reap = %v", res)
	}
	if ids, _ := res["skipped_taken_over"].([]any); len(ids) != 0 {
		t.Fatalf("reap skipped = %v", res["skipped_taken_over"])
	}
	if got := lifecycleRecord(t, callChecked(t, c, "gorex.lifecycle.get", map[string]any{"id": "R-1", "owner": "reaper"})); got["state"] != "closed" {
		t.Fatalf("reaped lifecycle = %v", got)
	}
}

func TestLifecycleEvents(t *testing.T) {
	f := startFixture(t)
	c := f.dialControl()
	c.hello(apiRevision)
	callChecked(t, c, "session.attach_all", map[string]any{"event_scope": "all"})

	callChecked(t, c, "gorex.lifecycle.spawn", lifecycleSpawnArgs("E-1", "events", realDir(t, t.TempDir())))
	var states []string
	var previous []string
	for {
		rec := readLifecycleEvent(t, c, "E-1")
		states = append(states, rec["state"].(string))
		previous = append(previous, stringOf(rec["previous_state"]))
		if rec["state"] == "idle" {
			break
		}
	}
	want := []string{"pending", "spawning", "ready", "idle"}
	if !slices.Equal(states, want) {
		t.Fatalf("event states = %v, want %v", states, want)
	}
	if previous[0] != "" || previous[1] != "pending" || previous[3] != "ready" {
		t.Fatalf("event previous states = %v", previous)
	}
	// close reports its transitions too.
	callChecked(t, c, "gorex.lifecycle.close", map[string]any{"id": "E-1", "owner": "events"})
	for {
		rec := readLifecycleEvent(t, c, "E-1")
		if rec["state"] == "closed" {
			if stringOf(rec["previous_state"]) != "closing" {
				t.Fatalf("close previous state = %v", rec["previous_state"])
			}
			break
		}
	}
}

func TestLifecycleNotSupported(t *testing.T) {
	f := startFixture(t)
	f.g.hello.Capabilities = slices.DeleteFunc(slices.Clone(f.g.hello.Capabilities), func(s string) bool {
		return s == rex.CapabilityLifecycle
	})
	c := f.dialControl()
	wel := c.hello(apiRevision)
	if fs, _ := wel["features"].([]any); slices.Contains(fs, any(featureLifecycle)) {
		t.Errorf("welcome lists %s without capability", featureLifecycle)
	}
	if vs, _ := wel["feature_versions"].(map[string]any); vs != nil && vs[featureLifecycle] != nil {
		t.Errorf("welcome feature_versions %v lists %s", vs, featureLifecycle)
	}
	for _, method := range []string{"gorex.lifecycle.spawn", "gorex.lifecycle.get", "gorex.lifecycle.list",
		"gorex.lifecycle.send", "gorex.lifecycle.close", "gorex.lifecycle.reap"} {
		payload := map[string]any{"id": "x", "owner": "o", "prompt": "p", "session_id": "s", "tab_id": "t"}
		if e := failure(t, c.request(method, method, payload)); e["code"] != "not_supported" {
			t.Errorf("%s on old server = %v, want not_supported", method, e)
		}
	}
}

// fakeClaudePath puts a shell script named claude on PATH: it answers each
// turn in a Claude transcript, so a real agent never runs in a test.
func fakeClaudePath(t *testing.T, workDir string) {
	t.Helper()
	slug := strings.Map(func(r rune) rune {
		if (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') || (r >= '0' && r <= '9') {
			return r
		}
		return '-'
	}, workDir)
	cfg := t.TempDir()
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
`, cfg, slug, cfg, slug)
	binDir := t.TempDir()
	if err := os.WriteFile(filepath.Join(binDir, "claude"), []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", binDir+":"+os.Getenv("PATH"))
	t.Setenv("SHELL", "/bin/sh")
	t.Setenv("CLAUDE_CONFIG_DIR", cfg)
	t.Setenv("HOME", t.TempDir())
	t.Setenv("ENV", "")
	t.Setenv("BASH_ENV", "")
	t.Setenv("ZDOTDIR", t.TempDir())
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	rex.ResetAgentsCacheForTest()
	t.Cleanup(rex.ResetAgentsCacheForTest)
}

func TestLifecycleSend(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("fake POSIX TUI script")
	}
	f := startFixture(t)
	c := f.dialControl()
	c.hello(apiRevision)
	work := realDir(t, t.TempDir())
	fakeClaudePath(t, work)

	spawned := callChecked(t, c, "gorex.lifecycle.spawn", map[string]any{
		"id": "S-1", "owner": "sender", "kind": "agent", "dir": work,
		"agent": map[string]any{"id": "claude"}, "prompt": "one", "wait_until": "ready",
	})
	rec := lifecycleRecord(t, spawned)
	if rec["state"] != "busy" && rec["state"] != "idle" {
		t.Fatalf("agent spawn = %v", rec)
	}
	sent := callChecked(t, c, "gorex.lifecycle.send", map[string]any{
		"id": "S-1", "owner": "sender", "prompt": "two", "turn": 2, "timeout_ms": 60000,
	})
	if got := lifecycleRecord(t, sent)["turn"]; got != float64(2) {
		t.Fatalf("send turn = %v", got)
	}
	turn, _ := sent["turn"].(map[string]any)
	if turn["status"] != "completed" || turn["result"] != "cli:two" {
		t.Fatalf("send turn = %v", turn)
	}
	// The same turn again returns its result without pasting twice.
	again := callChecked(t, c, "gorex.lifecycle.send", map[string]any{
		"id": "S-1", "owner": "sender", "prompt": "two", "turn": 2, "timeout_ms": 60000,
	})
	if got := lifecycleRecord(t, again)["turn"]; got != float64(2) {
		t.Fatalf("repeated send turn = %v", got)
	}
	callChecked(t, c, "gorex.lifecycle.close", map[string]any{"id": "S-1", "owner": "sender"})
}
