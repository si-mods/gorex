//go:build darwin || linux || windows

package rex

import (
	"strings"
	"testing"
	"time"
)

// TestLifecycleReapOpSkipsTakenOver sweeps through the "lifecycle.reap"
// op: a tab a human took over stays, and force reaps it.
func TestLifecycleReapOpSkipsTakenOver(t *testing.T) {
	s := lifecycleTestServer(t)
	cmd, _ := testShell()
	spawned, err := s.doLifecycleSpawn(Request{Op: "lifecycle.spawn", LifecycleSpawn: &LifecycleSpawnOptions{
		ID: "REAP-1", Owner: "test", Kind: "shell", Dir: t.TempDir(), WaitUntil: "ready",
		Panes: &LifecyclePaneSpec{Role: "primary", Command: cmd},
	}}, "", nil)
	if err != nil {
		t.Fatalf("spawn: %v", err)
	}
	rec := spawned.(LifecycleSpawnResult).Lifecycle
	e := s.lifecycleBySID(rec.PrimarySID())
	if e == nil {
		t.Fatal("the spawned lifecycle has no entry")
	}
	s.lifecycleMu.Lock()
	e.rec.TookOverAt = time.Now().UTC()
	s.lifecycleMu.Unlock()
	time.Sleep(5 * time.Millisecond)

	out, err := s.doLifecycleReap(Request{Op: "lifecycle.reap", LifecycleReap: &LifecycleReapOptions{
		Owner: "test", IdleForMs: 1,
	}}, "", nil)
	if err != nil {
		t.Fatalf("reap: %v", err)
	}
	res := out.(LifecycleReapResult)
	if len(res.Reaped) != 0 || len(res.Skipped) != 1 || res.Skipped[0] != "REAP-1" {
		t.Fatalf("reap took over = %+v, want it skipped", res)
	}
	if got := s.lifecycleStateOf(e); got != LifecycleIdle {
		t.Fatalf("skipped lifecycle state = %s, want idle", got)
	}

	out, err = s.doLifecycleReap(Request{Op: "lifecycle.reap", LifecycleReap: &LifecycleReapOptions{
		Owner: "test", IdleForMs: 1, Force: true,
	}}, "", nil)
	if err != nil {
		t.Fatalf("forced reap: %v", err)
	}
	res = out.(LifecycleReapResult)
	if len(res.Reaped) != 1 || res.Reaped[0] != "REAP-1" || len(res.Skipped) != 0 {
		t.Fatalf("forced reap = %+v", res)
	}
	if got := s.lifecycleStateOf(e); got != LifecycleClosed {
		t.Fatalf("reaped lifecycle state = %s, want closed", got)
	}
}

// TestLifecycleOpOwnerScoping checks that a remote peer's owner is
// namespaced: one peer neither reads nor reaps another's lifecycles.
func TestLifecycleOpOwnerScoping(t *testing.T) {
	s := lifecycleTestServer(t)
	cmd, _ := testShell()
	if _, err := s.doLifecycleSpawn(Request{Op: "lifecycle.spawn", LifecycleSpawn: &LifecycleSpawnOptions{
		ID: "SCOPE-1", Owner: "ci", Kind: "shell", Dir: t.TempDir(), WaitUntil: "ready",
		Panes: &LifecyclePaneSpec{Role: "primary", Command: cmd},
	}}, "alice", nil); err != nil {
		t.Fatalf("spawn as alice: %v", err)
	}
	rec, err := s.lifecycleGet(LifecycleGet{ID: "SCOPE-1", Owner: "peer:alice/ci"})
	if err != nil {
		t.Fatalf("the record is not namespaced: %v", err)
	}
	if rec.Owner != "peer:alice/ci" {
		t.Fatalf("owner = %q, want peer:alice/ci", rec.Owner)
	}

	out, err := s.doLifecycleList(Request{Op: "lifecycle.list", LifecycleList: &LifecycleListOptions{Owner: "ci"}}, "bob", nil)
	if err != nil {
		t.Fatalf("list as bob: %v", err)
	}
	if got := out.(LifecycleListResult).Lifecycles; len(got) != 0 {
		t.Fatalf("bob lists alice's lifecycles: %v", got)
	}
	if _, err := s.doLifecycleGet(Request{Op: "lifecycle.get", LifecycleGet: &LifecycleGetOptions{ID: "SCOPE-1", Owner: "ci"}}, "bob", nil); err == nil ||
		!strings.Contains(err.Error(), LifecycleCodeNotFound) {
		t.Fatalf("bob's get = %v, want lifecycle_not_found", err)
	}

	// The same peer's retry keeps its namespace, so it is idempotent.
	again, err := s.doLifecycleSpawn(Request{Op: "lifecycle.spawn", LifecycleSpawn: &LifecycleSpawnOptions{
		ID: "SCOPE-1", Owner: "ci", Kind: "shell", Dir: rec.Dir, WaitUntil: "ready",
		Panes: &LifecyclePaneSpec{Role: "primary", Command: cmd},
	}}, "alice", nil)
	if err != nil {
		t.Fatalf("alice's retry: %v", err)
	}
	if again.(LifecycleSpawnResult).Created {
		t.Fatal("alice's retry made a second lifecycle")
	}
}
