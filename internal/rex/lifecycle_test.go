//go:build darwin || linux || windows

package rex

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"golang.org/x/term"

	"gorex/internal/layout"
)

// fakeClaudeMain runs the test binary as a deterministic fake interactive
// Claude TUI when invoked as "claude" with FAKE_CLAUDE_MODE set.
func fakeClaudeMain() bool {
	mode := os.Getenv("FAKE_CLAUDE_MODE")
	if mode == "" {
		return false
	}
	base := strings.TrimSuffix(filepath.Base(os.Args[0]), ".exe")
	if !strings.EqualFold(base, "claude") {
		return false
	}

	sid := ""
	args := os.Args[1:]
	for i := 0; i < len(args); i++ {
		if (args[i] == "--session-id" || args[i] == "--resume") && i+1 < len(args) {
			sid = args[i+1]
			i++
		}
	}
	cfgDir := os.Getenv("CLAUDE_CONFIG_DIR")
	projDir := os.Getenv("FAKE_CLAUDE_PROJ")
	if projDir == "" {
		projDir, _ = os.Getwd()
	}
	var outPath string
	if cfgDir != "" && sid != "" {
		outDir := filepath.Join(cfgDir, "projects", claudeSlug(projDir))
		_ = os.MkdirAll(outDir, 0o755)
		outPath = filepath.Join(outDir, sid+".jsonl")
	}
	appendJSONL := func(v any) {
		if outPath == "" {
			return
		}
		b, err := json.Marshal(v)
		if err != nil {
			return
		}
		f, err := os.OpenFile(outPath, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o600)
		if err != nil {
			return
		}
		_, _ = f.Write(append(b, '\n'))
		_ = f.Close()
	}

	switch mode {
	case "exit_early":
		_, _ = os.Stdout.WriteString("fatal: missing credentials\r\n")
		os.Exit(2)
	case "overlay":
		if old, err := term.MakeRaw(int(os.Stdin.Fd())); err == nil {
			defer func() { _ = term.Restore(int(os.Stdin.Fd()), old) }()
		}
		_, _ = os.Stdout.WriteString("\x1b[?2004h ┃ Introducing Gemini 4 Neon\r\n ┃ Our best balance of intelligence.\r\n ┃ esc to dismiss\r\n> ")
		_, _ = io.Copy(io.Discard, os.Stdin)
		return true
	}

	_, _ = os.Stdout.WriteString("> ")
	var lineBuf bytes.Buffer
	buf := make([]byte, 256)
	handleLine := func(raw string) {
		clean := strings.ReplaceAll(raw, "\x1b[200~", "")
		clean = strings.ReplaceAll(clean, "\x1b[201~", "")
		clean = strings.TrimSpace(clean)
		if clean == "" {
			return
		}
		appendJSONL(map[string]any{
			"type":      "user",
			"sessionId": sid,
			"message":   map[string]any{"role": "user", "content": clean},
		})
		if mode == "busy" {
			_, _ = os.Stdout.WriteString("> ")
			sig := os.Getenv("FAKE_CLAUDE_SIGNAL")
			if sig == "" {
				_, _ = io.Copy(io.Discard, os.Stdin)
				return
			}
			for {
				if _, err := os.Stat(sig); err == nil {
					break
				}
				time.Sleep(15 * time.Millisecond)
			}
		}
		reply := "reply:" + clean
		appendJSONL(map[string]any{
			"type":      "assistant",
			"sessionId": sid,
			"message": map[string]any{
				"model":   "claude-sonnet",
				"content": []map[string]any{{"type": "text", "text": reply}},
			},
		})
		appendJSONL(map[string]any{"type": "system", "subtype": "turn_duration"})
		_, _ = fmt.Fprintf(os.Stdout, "%s\n> ", reply)
	}
	for {
		n, err := os.Stdin.Read(buf)
		for _, b := range buf[:n] {
			if b == '\r' || b == '\n' {
				if lineBuf.Len() > 0 {
					s := lineBuf.String()
					lineBuf.Reset()
					handleLine(s)
				}
				continue
			}
			lineBuf.WriteByte(b)
		}
		if err != nil {
			if lineBuf.Len() > 0 {
				handleLine(lineBuf.String())
			}
			return true
		}
	}
}

// lifecycleTestServer is a server on its own directory, which stops tailers
// and ends the sessions the test's lifecycles started when the test ends.
func lifecycleTestServer(t *testing.T) *Server {
	t.Helper()
	s, _ := testServer(t)
	t.Cleanup(func() {
		s.lifecycleMu.Lock()
		entries := make([]*lifecycleEntry, 0, len(s.lifecycles))
		for _, e := range s.lifecycles {
			entries = append(entries, e)
		}
		s.lifecycleMu.Unlock()
		for _, e := range entries {
			s.forgetLifecycleRun(e)
		}
		var sids []string
		for _, ss := range s.all() {
			if ss != nil {
				sids = append(sids, ss.id)
			}
		}
		s.endAll(sids)
	})
	return s
}

// shortenDelegateTimings makes the TUI driver finish in milliseconds.
func shortenDelegateTimings(t *testing.T) {
	t.Helper()
	old := []time.Duration{delegateReadyWait, delegateReadyPoll, delegateReadyQuiet, delegateReadyFallbackQuiet, delegatePasteDelay, delegateEchoWait, delegateRetryBackoff, delegateEnterWait, delegatePollInterval}
	delegateReadyWait = 3 * time.Second
	delegateReadyPoll = 10 * time.Millisecond
	delegateReadyQuiet = 30 * time.Millisecond
	delegateReadyFallbackQuiet = 80 * time.Millisecond
	delegatePasteDelay = 30 * time.Millisecond
	delegateEchoWait = 120 * time.Millisecond
	delegateRetryBackoff = 30 * time.Millisecond
	delegateEnterWait = 250 * time.Millisecond
	delegatePollInterval = 20 * time.Millisecond
	t.Cleanup(func() {
		delegateReadyWait, delegateReadyPoll, delegateReadyQuiet, delegateReadyFallbackQuiet = old[0], old[1], old[2], old[3]
		delegatePasteDelay, delegateEchoWait, delegateRetryBackoff, delegateEnterWait, delegatePollInterval = old[4], old[5], old[6], old[7], old[8]
	})
}

// fakeClaude installs the test binary as claude in PATH with an isolated home
// so tests run identically on macOS, Linux, and Windows.
func fakeClaude(t *testing.T, mode, projDir string) {
	t.Helper()
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	binDir := t.TempDir()
	name := "claude"
	if runtime.GOOS == "windows" {
		name = "claude.exe"
		dst := filepath.Join(binDir, name)
		if err := os.Link(exe, dst); err != nil {
			if err := copyFile(exe, dst); err != nil {
				t.Fatal(err)
			}
		}
	} else {
		if err := os.Symlink(exe, filepath.Join(binDir, name)); err != nil {
			t.Fatal(err)
		}
		t.Setenv("SHELL", "/bin/sh")
	}
	t.Setenv("PATH", binDir+string(os.PathListSeparator)+os.Getenv("PATH"))
	t.Setenv("FAKE_CLAUDE_MODE", mode)
	t.Setenv("FAKE_CLAUDE_PROJ", projDir)
	t.Setenv("HOME", t.TempDir())
	t.Setenv("ENV", "")
	t.Setenv("BASH_ENV", "")
	t.Setenv("ZDOTDIR", t.TempDir())
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	t.Setenv("PI_CODING_AGENT_DIR", t.TempDir())
	ResetAgentsCacheForTest()
	t.Cleanup(ResetAgentsCacheForTest)
}

// shellLifecycle is a spawn of one shell pane, at dir, with command.
func shellLifecycle(id, owner, dir string, command []string) LifecycleSpawn {
	return LifecycleSpawn{
		ID: id, Owner: owner, Kind: "shell", Dir: dir, WaitUntil: "ready",
		Panes: &LifecyclePaneSpec{Role: "primary", Command: command},
	}
}

// waitLifecycleStates reads ch until ok holds of the states seen for id, and
// returns the events of that lifecycle.
func waitLifecycleStates(t *testing.T, ch <-chan lifecycleChange, id string, ok func([]lifecycleChange) bool) []lifecycleChange {
	t.Helper()
	var seen []lifecycleChange
	deadline := time.After(10 * time.Second)
	for {
		if ok(seen) {
			return seen
		}
		select {
		case ev := <-ch:
			if ev.Payload.ID == id {
				seen = append(seen, ev)
			}
		case <-deadline:
			var states []string
			for _, ev := range seen {
				states = append(states, string(ev.Payload.State))
			}
			t.Fatalf("timed out waiting for lifecycle %s: saw %v", id, states)
		}
	}
}

func lifecycleStates(events []lifecycleChange) []LifecycleState {
	var out []LifecycleState
	for _, ev := range events {
		out = append(out, ev.Payload.State)
	}
	return out
}

// TestLifecycleTransitions drives one agent lifecycle through its whole
// happy path, a warm turn, and a close, and checks the transitions and their
// monotonic seq.
func TestLifecycleTransitions(t *testing.T) {
	shortenDelegateTimings(t)
	s := lifecycleTestServer(t)
	projDir := t.TempDir()
	cfgDir := t.TempDir()
	t.Setenv("CLAUDE_CONFIG_DIR", cfgDir)
	fakeClaude(t, "reply", projDir)

	events, stop := s.watchLifecycles(128)
	defer stop()

	e, created, err := s.lifecycleSpawn(LifecycleSpawn{
		ID: "T-1", Owner: "test", Kind: "agent", Dir: projDir,
		Agent: LifecycleAgentSpec{ID: "claude"}, Prompt: "turn one", KeepBranch: true,
	})
	if err != nil || !created {
		t.Fatalf("spawn: created=%v err=%v", created, err)
	}
	if st := s.lifecycleStateOf(e); !st.Settled() {
		t.Fatalf("after spawn state = %s, want a settled state", st)
	}
	rec := s.lifecycleSnapshot(e)
	if rec.TabID == "" || rec.ProjectID == "" || len(rec.Panes) != 1 || rec.Panes[0].SID == "" {
		t.Fatalf("spawn record: %+v", rec)
	}
	if rec.Agent.ID != "claude" || rec.Agent.AgentSession == "" || rec.Turn != 1 {
		t.Fatalf("agent record: %+v", rec.Agent)
	}
	seen := waitLifecycleStates(t, events, "T-1", func(ev []lifecycleChange) bool {
		return len(ev) > 0 && ev[len(ev)-1].Payload.State == LifecycleIdle
	})
	want := []LifecycleState{LifecyclePending, LifecycleSpawning, LifecycleAwaitingPrompt, LifecycleReady, LifecycleBusy, LifecycleIdle}
	if got := lifecycleStates(seen); !slices.Equal(got, want) {
		t.Fatalf("spawn transitions = %v, want %v", got, want)
	}

	for i := 1; i < len(seen); i++ {
		if seen[i].Payload.LifecycleSeq != seen[i-1].Payload.LifecycleSeq+1 {
			t.Fatalf("seq %d after %d", seen[i].Payload.LifecycleSeq, seen[i-1].Payload.LifecycleSeq)
		}
		if seen[i].Payload.PreviousState != seen[i-1].Payload.State {
			t.Fatalf("previous_state %s after %s", seen[i].Payload.PreviousState, seen[i-1].Payload.State)
		}
	}

	// Warm turn with explicit turn-number idempotency.
	if _, err := s.lifecycleSend(LifecycleSend{ID: "T-1", Owner: "test", Turn: 2, Prompt: "turn two", Timeout: 5 * time.Second}); err != nil {
		t.Fatalf("send: %v", err)
	}
	seenSend := waitLifecycleStates(t, events, "T-1", func(ev []lifecycleChange) bool {
		return len(ev) > 0 && ev[len(ev)-1].Payload.State == LifecycleIdle
	})
	// A turn that settles before busy is marked can hide a middle hop, so the
	// send must leave idle through awaiting_prompt or busy and come back to
	// idle; both hops are not always observable on a fast agent.
	gotSend := lifecycleStates(seenSend)
	if !slices.Contains(gotSend, LifecycleAwaitingPrompt) && !slices.Contains(gotSend, LifecycleBusy) {
		t.Fatalf("after send transitions = %v, want awaiting_prompt or busy before idle", gotSend)
	}
	if gotSend[len(gotSend)-1] != LifecycleIdle {
		t.Fatalf("after send transitions = %v, want idle last", gotSend)
	}
	if seenSend[0].Payload.LifecycleSeq != seen[len(seen)-1].Payload.LifecycleSeq+1 {
		t.Fatalf("send seq %d after %d", seenSend[0].Payload.LifecycleSeq, seen[len(seen)-1].Payload.LifecycleSeq)
	}

	// Repeating turn 2 with the same prompt returns idempotently without re-pasting.
	resRepeat, err := s.lifecycleSend(LifecycleSend{ID: "T-1", Owner: "test", Turn: 2, Prompt: "turn two", Timeout: 5 * time.Second})
	if err != nil || resRepeat.Result != "reply:turn two" {
		t.Fatalf("idempotent send = %+v, err=%v", resRepeat, err)
	}
	if _, err := s.lifecycleSend(LifecycleSend{ID: "T-1", Owner: "test", Turn: 9, Prompt: "stale"}); err == nil {
		t.Fatal("mismatched turn number should fail")
	}

	// doDelegateResult resolves through the lifecycle record.
	rawRes, err := s.doDelegateResult(Request{Op: "delegate.result", SID: rec.PrimarySID()}, "", nil)
	if err != nil {
		t.Fatalf("doDelegateResult: %v", err)
	}
	if dr := rawRes.(DelegateResult); dr.Status != "completed" || dr.Result != "reply:turn two" {
		t.Fatalf("doDelegateResult = %+v", dr)
	}

	if _, err := s.lifecycleClose(LifecycleClose{ID: "T-1", Owner: "test"}); err != nil {
		t.Fatalf("close: %v", err)
	}
	seenClose := waitLifecycleStates(t, events, "T-1", func(ev []lifecycleChange) bool {
		return len(ev) > 0 && ev[len(ev)-1].Payload.State == LifecycleClosed
	})
	wantClose := []LifecycleState{LifecycleClosing, LifecycleClosed}
	if got := lifecycleStates(seenClose); !slices.Equal(got, wantClose) {
		t.Fatalf("after close transitions = %v, want %v", got, wantClose)
	}
	if len(s.lifecycleList(LifecycleFilter{Owner: "test", States: []LifecycleState{LifecycleClosed}})) != 1 {
		t.Fatalf("closed lifecycle is not a tombstone")
	}
}

// TestLifecycleIdempotentSpawn repeats a spawn with the same and with a
// changed spec, after the tombstone, with RecreateIfTerminal, and across
// tombstone TTL/cap eviction.
func TestLifecycleIdempotentSpawn(t *testing.T) {
	s := lifecycleTestServer(t)
	dir := t.TempDir()
	cmd, _ := testShell()
	op := shellLifecycle("IDEM-1", "test", dir, cmd)

	first, created, err := s.lifecycleSpawn(op)
	if err != nil || !created {
		t.Fatalf("first spawn: created=%v err=%v", created, err)
	}
	rec := s.lifecycleSnapshot(first)
	second, created, err := s.lifecycleSpawn(op)
	if err != nil || created {
		t.Fatalf("second spawn: created=%v err=%v", created, err)
	}
	if got := s.lifecycleSnapshot(second); got.TabID != rec.TabID || got.PrimarySID() != rec.PrimarySID() {
		t.Fatalf("second spawn made another tab: %+v, first %+v", got, rec)
	}
	if n := len(s.all()); n != 1 {
		t.Fatalf("%d sessions after two spawns, want 1", n)
	}

	other := op
	other.Panes = &LifecyclePaneSpec{Role: "primary", Label: "different"}
	_, _, err = s.lifecycleSpawn(other)
	var conflict *LifecycleConflictError
	if !errors.As(err, &conflict) {
		t.Fatalf("changed spec err = %v, want LifecycleConflictError", err)
	}

	// A tombstone answers a late retry: it does not resurrect the tab.
	if _, err := s.lifecycleClose(LifecycleClose{ID: "IDEM-1", Owner: "test"}); err != nil {
		t.Fatal(err)
	}
	third, created, err := s.lifecycleSpawn(op)
	if err != nil || created {
		t.Fatalf("spawn after close: created=%v err=%v", created, err)
	}
	if st := s.lifecycleStateOf(third); st != LifecycleClosed {
		t.Fatalf("spawn after close state = %s, want closed", st)
	}

	// RecreateIfTerminal explicitly replaces a terminal tombstone.
	recreate := op
	recreate.RecreateIfTerminal = true
	fourth, created, err := s.lifecycleSpawn(recreate)
	if err != nil || !created {
		t.Fatalf("recreate spawn: created=%v err=%v", created, err)
	}
	if got := s.lifecycleSnapshot(fourth); got.TabID == rec.TabID || got.State != LifecycleIdle {
		t.Fatalf("recreate record = %+v, old tab %s", got, rec.TabID)
	}
	if _, err := s.lifecycleClose(LifecycleClose{ID: "IDEM-1", Owner: "test"}); err != nil {
		t.Fatal(err)
	}

	// Expired tombstones (>24h) and tombstones past the 1,000 cap are evicted.
	s.lifecycleMu.Lock()
	s.lifecycles[lifecycleKey("test", "IDEM-1")].rec.UpdatedAt = time.Now().UTC().Add(-25 * time.Hour)
	now := time.Now().UTC()
	for i := range lifecycleTombstoneMax + 5 {
		id := fmt.Sprintf("CAP-%04d", i)
		s.lifecycles[lifecycleKey("cap", id)] = &lifecycleEntry{
			rec: &Lifecycle{
				ID: id, Owner: "cap", Kind: "shell", State: LifecycleClosed,
				CreatedAt: now, UpdatedAt: now.Add(time.Duration(i) * time.Millisecond),
			},
			wake: make(chan struct{}),
		}
	}
	s.lifecycleMu.Unlock()

	if _, err := s.lifecycleGet(LifecycleGet{ID: "IDEM-1", Owner: "test"}); err == nil {
		t.Fatal("tombstone older than 24h was not evicted")
	}
	if got := len(s.lifecycleList(LifecycleFilter{Owner: "cap"})); got != lifecycleTombstoneMax {
		t.Fatalf("tombstones after cap = %d, want %d", got, lifecycleTombstoneMax)
	}
}

// TestLifecycleConcurrentSpawn spawns one (owner, id) from many goroutines:
// one tab and one process are made, and every caller gets that instance.
func TestLifecycleConcurrentSpawn(t *testing.T) {
	s := lifecycleTestServer(t)
	cmd, _ := testShell()
	op := shellLifecycle("RACE-1", "test", t.TempDir(), cmd)

	const n = 8
	var wg sync.WaitGroup
	recs := make([]*Lifecycle, n)
	created := make([]bool, n)
	errs := make([]error, n)
	for i := range n {
		k := i
		wg.Add(1)
		go func() {
			defer wg.Done()
			e, made, err := s.lifecycleSpawn(op)
			created[k], errs[k] = made, err
			if e != nil {
				recs[k] = s.lifecycleSnapshot(e)
			}
		}()
	}
	wg.Wait()
	made := 0
	for i := range n {
		if errs[i] != nil {
			t.Fatalf("spawn %d: %v", i, errs[i])
		}
		if created[i] {
			made++
		}
		if recs[i] == nil || recs[i].TabID != recs[0].TabID {
			t.Fatalf("spawn %d returned %+v", i, recs[i])
		}
	}
	if made != 1 {
		t.Fatalf("%d spawns created a lifecycle, want 1", made)
	}
	if got := len(s.all()); got != 1 {
		t.Fatalf("%d sessions, want 1", got)
	}
	st := layout.Parse(s.layoutSnapshot())
	if len(st.Sessions) != 1 || len(st.Sessions[0].Tabs) != 1 {
		t.Fatalf("layout after concurrent spawns: %s", s.layoutSnapshot())
	}
}

// TestLifecycleRollbackOnSwallowedPrompt is the #1285 case: an undismissable
// startup notice swallows the paste, so spawn closes the tab it made, keeps
// the screen as evidence, and ends in failed. Also checks missing folder and
// early child exit rollbacks.
func TestLifecycleRollbackOnSwallowedPrompt(t *testing.T) {
	shortenDelegateTimings(t)
	s := lifecycleTestServer(t)
	projDir := t.TempDir()
	cfgDir := t.TempDir()
	t.Setenv("CLAUDE_CONFIG_DIR", cfgDir)
	fakeClaude(t, "overlay", projDir)

	events, stop := s.watchLifecycles(64)
	defer stop()

	e, created, err := s.lifecycleSpawn(LifecycleSpawn{
		ID: "ROLL-1", Owner: "test", Kind: "agent", Dir: projDir,
		Agent: LifecycleAgentSpec{ID: "claude"}, Prompt: "fix the overlay",
	})
	if err != nil || !created {
		t.Fatalf("spawn: created=%v err=%v", created, err)
	}
	rec := s.lifecycleSnapshot(e)
	if rec.State != LifecycleFailed || !rec.RolledBack {
		t.Fatalf("failed spawn record = %+v", rec)
	}
	if rec.ErrorCode != "prompt_blocked_by_notice" {
		t.Fatalf("error code = %q (%s)", rec.ErrorCode, rec.Error)
	}
	if !strings.Contains(rec.RawCapture, "Introducing") || !strings.Contains(rec.RawCapture, "esc to dismiss") {
		t.Fatalf("raw capture = %q", rec.RawCapture)
	}
	if _, err := s.session(rec.PrimarySID()); err == nil {
		t.Fatalf("the rolled back session %s runs", rec.PrimarySID())
	}
	st := layout.Parse(s.layoutSnapshot())
	for _, w := range st.Sessions {
		if w.ID == rec.ProjectID && len(w.Tabs) > 0 {
			t.Fatalf("the rolled back tab is in the layout: %s", s.layoutSnapshot())
		}
	}
	seen := waitLifecycleStates(t, events, "ROLL-1", func(ev []lifecycleChange) bool {
		return len(ev) > 0 && ev[len(ev)-1].Payload.State == LifecycleFailed
	})
	if last := seen[len(seen)-1]; !last.Payload.RolledBack || last.Payload.RawCapture == "" {
		t.Fatalf("failed event = %+v", last.Payload)
	}

	// Missing folder fails pre-ready with folder_missing and leaves no session.
	missingDir := filepath.Join(t.TempDir(), "does-not-exist")
	eMissing, _, err := s.lifecycleSpawn(shellLifecycle("ROLL-MISSING", "test", missingDir, nil))
	if err != nil {
		t.Fatal(err)
	}
	if got := s.lifecycleSnapshot(eMissing); got.State != LifecycleFailed || !got.RolledBack || got.ErrorCode != FolderMissing {
		t.Fatalf("missing folder record = %+v", got)
	}

	// Early child exit before prompt acceptance rolls back with child_exited_early.
	t.Setenv("FAKE_CLAUDE_MODE", "exit_early")
	eExit, _, err := s.lifecycleSpawn(LifecycleSpawn{
		ID: "ROLL-EXIT", Owner: "test", Kind: "agent", Dir: projDir,
		Agent: LifecycleAgentSpec{ID: "claude"}, Prompt: "hello",
	})
	if err != nil {
		t.Fatal(err)
	}
	if got := s.lifecycleSnapshot(eExit); got.State != LifecycleFailed || !got.RolledBack || got.ErrorCode != "child_exited_early" {
		t.Fatalf("early exit record = %+v", got)
	}
	if len(s.all()) != 0 {
		t.Fatalf("sessions left after rollbacks = %d, want 0", len(s.all()))
	}
}

// TestLifecycleMultiPaneAndRollbackCommitFailure verifies atomic multi-pane
// placement in a single layout commit, primary-only busy/idle tracking, full
// close of all panes, and commit-failure cleanup of all a.made processes.
func TestLifecycleMultiPaneAndRollbackCommitFailure(t *testing.T) {
	s := lifecycleTestServer(t)
	dir := t.TempDir()
	cmd, _ := testShell()
	splitSpec := &LifecyclePaneSpec{
		Split: &LifecycleSplit{
			Vertical: false,
			Ratio:    0.6,
			A:        &LifecyclePaneSpec{Role: "primary", Label: "main", Command: cmd},
			B:        &LifecyclePaneSpec{Role: "helper", Label: "logs", Command: cmd},
		},
	}

	revBefore := s.layoutRevision()
	e, created, err := s.lifecycleSpawn(LifecycleSpawn{
		ID: "MULTI-1", Owner: "test", Kind: "shell", Dir: dir,
		CreateProject: true, Space: "Work", Panes: splitSpec, WaitUntil: "ready",
	})
	if err != nil || !created {
		t.Fatalf("multi spawn: created=%v err=%v", created, err)
	}
	revAfter := s.layoutRevision()
	if revAfter != revBefore+1 {
		t.Fatalf("multi-pane placement took %d layout commits, want 1", revAfter-revBefore)
	}
	rec := s.lifecycleSnapshot(e)
	if rec.Space != "Work" || len(rec.Panes) != 2 || rec.PrimarySID() != rec.Panes[0].SID {
		t.Fatalf("multi-pane record = %+v", rec)
	}
	if got := len(s.all()); got != 2 {
		t.Fatalf("live sessions = %d, want 2", got)
	}

	// Closing the secondary pane via layout command leaves the lifecycle idle
	// on its primary pane.
	resCmd := s.apply(LayoutCommand{Op: "pane.close", SID: rec.Panes[1].SID})
	if resCmd.Code != "" {
		t.Fatalf("pane.close secondary: %+v", resCmd)
	}
	if st := s.lifecycleStateOf(e); st != LifecycleIdle {
		t.Fatalf("state after secondary pane closed = %s, want idle", st)
	}

	// Closing the lifecycle removes the remaining pane and tab.
	if _, err := s.lifecycleClose(LifecycleClose{ID: "MULTI-1", Owner: "test"}); err != nil {
		t.Fatal(err)
	}
	if got := len(s.all()); got != 0 {
		t.Fatalf("sessions after close = %d, want 0", got)
	}

	// Now force commit failure during a 2-pane split spawn: both started
	// processes in a.made must be killed with zero orphan sessions.
	old := applyHook
	applyHook = func() {
		s.mu.Lock()
		s.layoutRev++
		s.mu.Unlock()
	}
	t.Cleanup(func() { applyHook = old })

	failed, created, err := s.lifecycleSpawn(LifecycleSpawn{
		ID: "FAIL-1", Owner: "test", Kind: "shell", Dir: dir, Panes: splitSpec, WaitUntil: "ready",
	})
	if err != nil || !created {
		t.Fatalf("spawn: created=%v err=%v", created, err)
	}
	fRec := s.lifecycleSnapshot(failed)
	if fRec.State != LifecycleFailed || !fRec.RolledBack || fRec.TabID != "" {
		t.Fatalf("commit failure record = %+v", fRec)
	}
	if n := len(s.all()); n != 0 {
		t.Fatalf("%d orphan sessions after failed placement, want 0", n)
	}
}

// TestLifecycleBusyToFailed checks that a settled lifecycle whose turn
// failed stays open and failed, without a rollback.
func TestLifecycleBusyToFailed(t *testing.T) {
	shortenDelegateTimings(t)
	s := lifecycleTestServer(t)
	projDir := t.TempDir()
	cfgDir := t.TempDir()
	t.Setenv("CLAUDE_CONFIG_DIR", cfgDir)
	fakeClaude(t, "busy", projDir)

	e, _, err := s.lifecycleSpawn(LifecycleSpawn{
		ID: "FAIL-2", Owner: "test", Kind: "agent", Dir: projDir,
		Agent: LifecycleAgentSpec{ID: "claude"}, Prompt: "never answers",
	})
	if err != nil {
		t.Fatal(err)
	}
	if st := s.lifecycleStateOf(e); st != LifecycleBusy {
		t.Fatalf("state = %s, want busy", st)
	}
	s.lifecycleMu.Lock()
	run := e.run
	s.lifecycleMu.Unlock()
	run.finishTurn("failed", "", "the turn broke")
	s.lifecycleTurnDone(run, "failed")
	rec := s.lifecycleSnapshot(e)
	if rec.State != LifecycleFailed || rec.RolledBack || rec.Error == "" {
		t.Fatalf("failed turn record = %+v", rec)
	}
	if _, err := s.session(rec.PrimarySID()); err != nil {
		t.Fatalf("the settled session went with the turn: %v", err)
	}
}

// TestLifecycleReapSkipsTakenOver: reap closes idle and TTL-expired lifecycles
// in one batch commit, leaves async lifecycles without keep alone until
// explicit reap/ttl_ms, and skips any tab a human took over unless forced.
func TestLifecycleReapSkipsTakenOver(t *testing.T) {
	s := lifecycleTestServer(t)
	cmd, _ := testShell()
	taken, _, err := s.lifecycleSpawn(shellLifecycle("AQARA-1", "coord", t.TempDir(), cmd))
	if err != nil {
		t.Fatal(err)
	}
	spare, _, err := s.lifecycleSpawn(shellLifecycle("AQARA-2", "coord", t.TempDir(), cmd))
	if err != nil {
		t.Fatal(err)
	}
	ttlTask, _, err := s.lifecycleSpawn(LifecycleSpawn{
		ID: "AQARA-3", Owner: "coord", Kind: "shell", Dir: t.TempDir(),
		TTLMs: 500, WaitUntil: "ready", Panes: &LifecyclePaneSpec{Role: "primary", Command: cmd},
	})
	if err != nil {
		t.Fatal(err)
	}
	freshAsync, _, err := s.lifecycleSpawn(shellLifecycle("AQARA-4", "coord", t.TempDir(), cmd))
	if err != nil {
		t.Fatal(err)
	}

	// Async/idle without keep is not auto-reaped when neither TTLMs nor IdleFor expired.
	if r0, s0, err := s.lifecycleReap(LifecycleReap{LifecycleFilter: LifecycleFilter{Owner: "coord", Prefix: "AQARA-"}}); err != nil || len(r0) != 0 || len(s0) != 0 {
		t.Fatalf("premature reap = %v, %v, %v", r0, s0, err)
	}
	if st := s.lifecycleStateOf(freshAsync); st != LifecycleIdle {
		t.Fatalf("fresh idle state = %s, want idle", st)
	}

	takenRec := s.lifecycleSnapshot(taken)
	ss, err := s.session(takenRec.PrimarySID())
	if err != nil {
		t.Fatal(err)
	}
	ss.mu.Lock()
	ss.tookOverAt = time.Now()
	ss.mu.Unlock()
	for _, e := range []*lifecycleEntry{taken, spare, ttlTask} {
		s.lifecycleMu.Lock()
		e.rec.UpdatedAt = time.Now().UTC().Add(-time.Hour)
		s.lifecycleMu.Unlock()
	}

	// Reap with IdleFor=0 still reaps AQARA-3 via its explicit TTLMs.
	reapedTTL, _, err := s.lifecycleReap(LifecycleReap{LifecycleFilter: LifecycleFilter{Owner: "coord", Prefix: "AQARA-"}})
	if err != nil || !slices.Equal(reapedTTL, []string{"AQARA-3"}) {
		t.Fatalf("ttl reap = %v, %v", reapedTTL, err)
	}

	// Reap with IdleFor=1m sweeps AQARA-2 and AQARA-3's closed tombstone, skips AQARA-1 (taken over) and AQARA-4 (fresh).
	reaped, skipped, err := s.lifecycleReap(LifecycleReap{LifecycleFilter: LifecycleFilter{Owner: "coord", Prefix: "AQARA-"}, IdleFor: time.Minute})
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(skipped, []string{"AQARA-1"}) {
		t.Fatalf("skipped = %v, want [AQARA-1]", skipped)
	}
	if !slices.Equal(reaped, []string{"AQARA-2", "AQARA-3"}) {
		t.Fatalf("reaped = %v, want [AQARA-2 AQARA-3]", reaped)
	}
	if st := s.lifecycleStateOf(taken); st != LifecycleIdle {
		t.Fatalf("taken lifecycle state = %s", st)
	}
	if st := s.lifecycleStateOf(spare); st != LifecycleClosed {
		t.Fatalf("reaped lifecycle state = %s", st)
	}
	if st := s.lifecycleStateOf(freshAsync); st != LifecycleIdle {
		t.Fatalf("fresh lifecycle state = %s", st)
	}

	// Close without force also refuses a human-taken-over tab.
	if _, err := s.lifecycleClose(LifecycleClose{ID: "AQARA-1", Owner: "coord"}); err == nil {
		t.Fatal("close without force succeeded on taken-over tab")
	}

	if reaped, _, err := s.lifecycleReap(LifecycleReap{LifecycleFilter: LifecycleFilter{Owner: "coord", Prefix: "AQARA-"}, IdleFor: time.Minute, Force: true}); err != nil || !slices.Equal(reaped, []string{"AQARA-1", "AQARA-2"}) {
		t.Fatalf("forced reap = %v, %v", reaped, err)
	}
	if st := s.lifecycleStateOf(taken); st != LifecycleClosed {
		t.Fatalf("forced reap state = %s", st)
	}
}

// TestLifecycleTTLSweep: the server's background sweep closes the idle and
// failed lifecycles whose ttl_ms expired, leaves a fresh or taken-over one,
// and reaps nothing twice.
func TestLifecycleTTLSweep(t *testing.T) {
	s := lifecycleTestServer(t)
	cmd, _ := testShell()
	spawn := func(id string, ttl int64) *lifecycleEntry {
		e, _, err := s.lifecycleSpawn(LifecycleSpawn{
			ID: id, Owner: "coord", Kind: "shell", Dir: t.TempDir(), TTLMs: ttl,
			WaitUntil: "ready", Panes: &LifecyclePaneSpec{Role: "primary", Command: cmd},
		})
		if err != nil {
			t.Fatal(err)
		}
		if st := s.lifecycleStateOf(e); st != LifecycleIdle {
			t.Fatalf("%s state = %s, want idle", id, st)
		}
		return e
	}
	spawn("TTL-A", 500)
	fresh := spawn("TTL-B", time.Hour.Milliseconds())
	taken := spawn("TTL-C", 500)
	failed := spawn("TTL-D", 500)
	s.setLifecycleState(failed, LifecycleFailed, func(l *Lifecycle) { l.ErrorCode, l.Error = "turn_failed", "the turn broke" })

	rec := s.lifecycleSnapshot(taken)
	ss, err := s.session(rec.PrimarySID())
	if err != nil {
		t.Fatal(err)
	}
	ss.mu.Lock()
	ss.tookOverAt = time.Now()
	ss.mu.Unlock()

	reaped, skipped := s.sweepLifecycles(time.Now().UTC().Add(2 * time.Second))
	if !slices.Equal(reaped, []string{"TTL-A", "TTL-D"}) {
		t.Fatalf("reaped = %v, want [TTL-A TTL-D]", reaped)
	}
	if !slices.Equal(skipped, []string{"TTL-C"}) {
		t.Fatalf("skipped = %v, want [TTL-C]", skipped)
	}
	if st := s.lifecycleStateOf(fresh); st != LifecycleIdle {
		t.Fatalf("fresh state = %s, want idle", st)
	}
	if st := s.lifecycleStateOf(taken); st != LifecycleIdle {
		t.Fatalf("taken-over state = %s, want idle", st)
	}
	if again, _ := s.sweepLifecycles(time.Now().UTC().Add(2 * time.Second)); len(again) != 0 {
		t.Fatalf("second sweep reaped %v", again)
	}
}

// TestLifecycleTTLSweepKeepsWorktree: a sweep never forces a dirty worktree
// away; the record closes with the reason, as a close does.
func TestLifecycleTTLSweepKeepsWorktree(t *testing.T) {
	gitEnv(t)
	s := lifecycleTestServer(t)
	cmd, _ := testShell()
	main := t.TempDir()
	gitRun(t, main, "init")
	gitRun(t, main, "commit", "--allow-empty", "-m", "init")
	dirty := filepath.Join(t.TempDir(), "dirty")
	gitRun(t, main, "worktree", "add", "-b", "fix/ttl", dirty)
	if err := os.WriteFile(filepath.Join(dirty, "wip.txt"), []byte("wip"), 0o600); err != nil {
		t.Fatal(err)
	}
	e, _, err := s.lifecycleSpawn(LifecycleSpawn{
		ID: "TTL-WT", Owner: "coord", Kind: "shell", Dir: dirty, TTLMs: 500,
		WaitUntil: "ready", Panes: &LifecyclePaneSpec{Role: "primary", Command: cmd},
	})
	if err != nil {
		t.Fatal(err)
	}
	reaped, _ := s.sweepLifecycles(time.Now().UTC().Add(2 * time.Second))
	if !slices.Equal(reaped, []string{"TTL-WT"}) {
		t.Fatalf("reaped = %v, want [TTL-WT]", reaped)
	}
	if rec := s.lifecycleSnapshot(e); rec.State != LifecycleClosed || !strings.Contains(rec.Error, "worktree kept") || rec.RawCapture == "" {
		t.Fatalf("closed record = %+v, want a kept worktree and why", rec)
	}
	if _, err := os.Stat(dirty); err != nil {
		t.Fatalf("the dirty worktree went: %v", err)
	}
	if _, err := gitOut(main, "show-ref", "--verify", "refs/heads/fix/ttl"); err != nil {
		t.Fatalf("the branch went with the worktree: %v", err)
	}
}

// TestLifecycleUpgradeResume verifies handoff.Lifecycles across both a live
// in-flight agent turn (continuing transcript tailing from TranscriptOffset
// without losing IDs or completion) and an unattached session restore.
func TestLifecycleUpgradeResume(t *testing.T) {
	shortenDelegateTimings(t)
	s := lifecycleTestServer(t)
	projDir := t.TempDir()
	cfgDir := t.TempDir()
	sigFile := filepath.Join(t.TempDir(), "finish-turn")
	t.Setenv("CLAUDE_CONFIG_DIR", cfgDir)
	t.Setenv("FAKE_CLAUDE_SIGNAL", sigFile)
	fakeClaude(t, "busy", projDir)

	e, _, err := s.lifecycleSpawn(LifecycleSpawn{
		ID: "UP-LIVE", Owner: "test", Kind: "agent", Dir: projDir,
		Agent: LifecycleAgentSpec{ID: "claude"}, Prompt: "across upgrade",
	})
	if err != nil {
		t.Fatal(err)
	}
	// Wait briefly for tailDelegate to advance TranscriptOffset past the user row.
	deadline := time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) {
		if s.lifecycleSnapshot(e).Agent.TranscriptOffset > 0 {
			break
		}
		time.Sleep(15 * time.Millisecond)
	}
	rec := s.lifecycleSnapshot(e)
	if rec.State != LifecycleBusy || rec.Agent.TranscriptOffset <= 0 {
		t.Fatalf("before handoff = %+v", rec)
	}

	// Also include a lifecycle whose session is not handed over.
	s.lifecycleMu.Lock()
	s.lifecycles[lifecycleKey("test", "UP-COLD")] = &lifecycleEntry{
		rec: &Lifecycle{
			ID: "UP-COLD", Owner: "test", Kind: "agent", State: LifecycleBusy, Seq: 2,
			TabID: "tab-cold", ProjectID: "proj-cold",
			Panes: []LifecyclePane{{Role: "primary", SID: "missing-sid"}},
			Agent: LifecycleAgent{ID: "claude", Mode: "full", AgentSession: "c81d4e2e", TranscriptOffset: 18432},
		},
		wake: make(chan struct{}),
	}
	s.lifecycleMu.Unlock()

	raw, err := json.Marshal(s.lifecycleHandoff())
	if err != nil {
		t.Fatal(err)
	}
	var states []lifecycleState
	if err := json.Unmarshal(raw, &states); err != nil {
		t.Fatal(err)
	}

	// Hand the live session over to the resumed server and stop the old tailer.
	ss, err := s.session(rec.PrimarySID())
	if err != nil {
		t.Fatal(err)
	}
	s.forgetLifecycleRun(e)

	next := lifecycleTestServer(t)
	next.mu.Lock()
	next.sessions[ss.id] = ss
	next.order = append(next.order, ss.id)
	next.mu.Unlock()
	t.Cleanup(func() {
		next.mu.Lock()
		delete(next.sessions, ss.id)
		next.order = slices.DeleteFunc(next.order, func(id string) bool { return id == ss.id })
		next.mu.Unlock()
	})

	events, stop := next.watchLifecycles(32)
	defer stop()
	next.adoptLifecycles(states)

	gotLive, err := next.lifecycleGet(LifecycleGet{ID: "UP-LIVE", Owner: "test"})
	if err != nil {
		t.Fatal(err)
	}
	if gotLive.TabID != rec.TabID || gotLive.PrimarySID() != rec.PrimarySID() || gotLive.ProjectID != rec.ProjectID {
		t.Fatalf("resumed live ids = %+v, before %+v", gotLive, rec)
	}
	if gotLive.State != LifecycleBusy || gotLive.Agent.AgentSession != rec.Agent.AgentSession || gotLive.Agent.TranscriptOffset != rec.Agent.TranscriptOffset {
		t.Fatalf("resumed live state = %+v", gotLive)
	}

	// Signal the live agent process to finish its turn after the upgrade;
	// next's resumed tailer must pick up from TranscriptOffset and complete.
	if err := os.WriteFile(sigFile, []byte("ok"), 0o600); err != nil {
		t.Fatal(err)
	}
	waitLifecycleStates(t, events, "UP-LIVE", func(ev []lifecycleChange) bool {
		return len(ev) > 0 && ev[len(ev)-1].Payload.State == LifecycleIdle
	})
	afterTurn, err := next.lifecycleGet(LifecycleGet{ID: "UP-LIVE", Owner: "test"})
	if err != nil || afterTurn.Result != "reply:across upgrade" {
		t.Fatalf("after turn on upgraded server = %+v, err=%v", afterTurn, err)
	}

	gotCold, err := next.lifecycleGet(LifecycleGet{ID: "UP-COLD", Owner: "test"})
	if err != nil {
		t.Fatal(err)
	}
	if gotCold.State != LifecycleIdle || gotCold.Substatus != "restored" || gotCold.Agent.TranscriptOffset != 18432 {
		t.Fatalf("resumed cold record = %+v", gotCold)
	}
}

// TestLifecycleJournalRecovery: a run that did not stop cleanly leaves its
// lifecycles in the journal; the server after it keeps their ids, failing
// the ones that never reached ready and resting the settled ones.
func TestLifecycleJournalRecovery(t *testing.T) {
	s := lifecycleTestServer(t)
	s.journal = openJournal()
	t.Cleanup(func() { s.journal.close() })

	cmd, _ := testShell()
	if _, _, err := s.lifecycleSpawn(shellLifecycle("JR-1", "test", t.TempDir(), cmd)); err != nil {
		t.Fatal(err)
	}
	found := false
	for _, en := range readJournal() {
		if en.Event == eventLifecycle && en.Lifecycle != nil && en.Lifecycle.ID == "JR-1" {
			found = true
		}
	}
	if !found {
		t.Fatalf("the journal has no lifecycle entry: %+v", readJournal())
	}
	s.journal.close()

	entries := []journalEntry{
		{Event: eventStart},
		{Event: eventLifecycle, Lifecycle: &Lifecycle{ID: "PRE", Owner: "test", Kind: "agent", State: LifecycleAwaitingPrompt, Seq: 3}},
		{Event: eventLifecycle, Lifecycle: &Lifecycle{
			ID: "LIVE", Owner: "test", Kind: "agent", State: LifecycleBusy, Seq: 7, TabID: "tab-1",
			Panes: []LifecyclePane{{Role: "primary", SID: "sid-1"}}, Agent: LifecycleAgent{ID: "claude", AgentSession: "abc"},
		}},
	}
	next := lifecycleTestServer(t)
	next.recoverLifecycles(entries)
	pre, err := next.lifecycleGet(LifecycleGet{ID: "PRE", Owner: "test"})
	if err != nil || pre.State != LifecycleFailed || pre.ErrorCode != "server_restarted" {
		t.Fatalf("pre-ready recovery = %+v, %v", pre, err)
	}
	live, err := next.lifecycleGet(LifecycleGet{ID: "LIVE", Owner: "test"})
	if err != nil || live.State != LifecycleIdle || live.Substatus != "restored" || live.TabID != "tab-1" || live.Agent.AgentSession != "abc" {
		t.Fatalf("settled recovery = %+v, %v", live, err)
	}

	// stopRestart also recovers lifecycles, whereas a normal stop does not.
	restarted := lifecycleTestServer(t)
	restarted.recoverLifecycles(append(entries, journalEntry{Event: eventStop, Reason: stopRestart}))
	if _, err := restarted.lifecycleGet(LifecycleGet{ID: "LIVE", Owner: "test"}); err != nil {
		t.Fatalf("stopRestart should recover lifecycles: %v", err)
	}

	stopped := lifecycleTestServer(t)
	stopped.recoverLifecycles(append(entries, journalEntry{Event: eventStop, Reason: stopRequest}))
	if _, err := stopped.lifecycleGet(LifecycleGet{ID: "LIVE", Owner: "test"}); err == nil {
		t.Fatalf("a run that stopped cleanly recovered its lifecycles")
	}
}

// TestLifecycleCloseWorktree checks a close's worktree removal: a clean
// linked worktree goes while keeping its branch, a dirty one stays without
// --force with its reason recorded in Error and RawCapture while finishing
// closed, and the main checkout is never touched.
func TestLifecycleCloseWorktree(t *testing.T) {
	gitEnv(t)
	s := lifecycleTestServer(t)
	main := t.TempDir()
	gitRun(t, main, "init")
	gitRun(t, main, "commit", "--allow-empty", "-m", "init")
	cmd, _ := testShell()

	clean := filepath.Join(t.TempDir(), "clean")
	gitRun(t, main, "worktree", "add", "-b", "fix/clean", clean)
	if _, _, err := s.lifecycleSpawn(shellLifecycle("WT-1", "test", clean, cmd)); err != nil {
		t.Fatal(err)
	}
	rec, err := s.lifecycleClose(LifecycleClose{ID: "WT-1", Owner: "test"})
	if err != nil || rec.State != LifecycleClosed {
		t.Fatalf("close = %+v, %v", rec, err)
	}
	if _, err := os.Stat(clean); !os.IsNotExist(err) {
		t.Fatalf("the clean worktree is still there: %v", err)
	}
	if _, err := gitOut(main, "show-ref", "--verify", "refs/heads/fix/clean"); err != nil {
		t.Fatalf("the branch went with the worktree: %v", err)
	}

	dirty := filepath.Join(t.TempDir(), "dirty")
	gitRun(t, main, "worktree", "add", "-b", "fix/dirty", dirty)
	if err := os.WriteFile(filepath.Join(dirty, "wip.txt"), []byte("wip"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, _, err := s.lifecycleSpawn(shellLifecycle("WT-2", "test", dirty, cmd)); err != nil {
		t.Fatal(err)
	}
	rec, err = s.lifecycleClose(LifecycleClose{ID: "WT-2", Owner: "test"})
	if err != nil || rec.State != LifecycleClosed {
		t.Fatalf("close dirty = %+v, %v", rec, err)
	}
	if _, err := os.Stat(dirty); err != nil {
		t.Fatalf("the dirty worktree went: %v", err)
	}
	if !strings.Contains(rec.Error, "worktree kept") || rec.RawCapture == "" {
		t.Fatalf("dirty worktree error=%q raw_capture=%q", rec.Error, rec.RawCapture)
	}

	if _, _, err := s.lifecycleSpawn(shellLifecycle("WT-3", "test", main, cmd)); err != nil {
		t.Fatal(err)
	}
	if _, err := s.lifecycleClose(LifecycleClose{ID: "WT-3", Owner: "test"}); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(main, ".git")); err != nil {
		t.Fatalf("the main checkout went: %v", err)
	}
}

// TestLifecycleMove verifies moving a lifecycle tab across projects and
// spaces preserves ID, TabID, and PaneIDs while updating ProjectID and Space.
func TestLifecycleMove(t *testing.T) {
	s := lifecycleTestServer(t)
	dirA := t.TempDir()
	dirB := t.TempDir()
	cmd, _ := testShell()

	projB := s.apply(LayoutCommand{Op: "project.create", Dir: dirB, Name: "proj-b"})
	if projB.Code != "" {
		t.Fatalf("project.create: %+v", projB)
	}

	e, _, err := s.lifecycleSpawn(LifecycleSpawn{
		ID: "MV-1", Owner: "test", Kind: "shell", Dir: dirA,
		CreateProject: true, Panes: &LifecyclePaneSpec{Role: "primary", Command: cmd}, WaitUntil: "ready",
	})
	if err != nil {
		t.Fatal(err)
	}
	before := s.lifecycleSnapshot(e)
	toProj := projB.Space
	toSpace := "Infra"
	after, err := s.lifecycleMove(LifecycleMove{ID: "MV-1", Owner: "test", ProjectID: &toProj, Space: &toSpace})
	if err != nil {
		t.Fatalf("move: %v", err)
	}
	if after.TabID != before.TabID || after.PrimarySID() != before.PrimarySID() {
		t.Fatalf("move changed IDs: before=%+v after=%+v", before, after)
	}
	if after.ProjectID != projB.Space || after.Space != "Infra" || after.Seq != before.Seq+1 {
		t.Fatalf("move target = %+v, want project=%s space=Infra", after, projB.Space)
	}
}

// layoutSnapshot returns the layout the server keeps.
func (s *Server) layoutSnapshot() []byte {
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]byte(nil), s.layout...)
}
