package rexapi

import (
	"encoding/json"
	"fmt"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

// newKeySession makes a session with one window, attaches to it, and
// returns the session and its first block.
func newKeySession(t *testing.T, c *testConn) (string, string) {
	t.Helper()
	res := callChecked(t, c, "session.create", map[string]any{
		"initial_windows": []any{map[string]any{"layout": blockLayout()}},
	})
	sid := res["session_id"].(string)
	windows := res["initial_windows"].([]any)
	block := windows[0].(map[string]any)["block_ids"].([]any)[0].(string)
	callChecked(t, c, "session.attach", map[string]any{"session_id": sid})
	return sid, block
}

// TestIdempotencySessionCreate: a retry with the same key returns the
// session the first call made and creates no second one.
func TestIdempotencySessionCreate(t *testing.T) {
	f := startFixture(t)
	f.setLayout(emptyStore())
	c := f.dialControl()
	c.hello(apiRevision)

	first := callChecked(t, c, "session.create", map[string]any{
		"label":           "once",
		"idempotency_key": "create-1",
	})
	second := callChecked(t, c, "session.create", map[string]any{
		"label":           "once",
		"idempotency_key": "create-1",
	})
	if first["session_id"] != second["session_id"] {
		t.Fatalf("retry made %v, want %v", second["session_id"], first["session_id"])
	}
	list := result(t, c.request("ls", "session.list", nil))
	if got := len(list["sessions"].([]any)); got != 1 {
		t.Fatalf("sessions = %d, want 1", got)
	}
}

// TestIdempotencyNewWindow: a retry returns the window and blocks the
// first call made, and bumps no layout revision.
func TestIdempotencyNewWindow(t *testing.T) {
	f := startFixture(t)
	f.setLayout(emptyStore())
	c := f.dialControl()
	c.hello(apiRevision)
	sid, _ := newKeySession(t, c)

	first := callChecked(t, c, "session.new_window", map[string]any{
		"session_id":      sid,
		"window_label":    "dev",
		"layout":          blockLayout(),
		"idempotency_key": "win-1",
	})
	before, err := f.desk.LayoutState()
	if err != nil {
		t.Fatal(err)
	}
	second := callChecked(t, c, "session.new_window", map[string]any{
		"session_id":      sid,
		"window_label":    "dev",
		"layout":          blockLayout(),
		"idempotency_key": "win-1",
	})
	after, err := f.desk.LayoutState()
	if err != nil {
		t.Fatal(err)
	}
	if second["window_id"] != first["window_id"] {
		t.Errorf("retry window = %v, want %v", second["window_id"], first["window_id"])
	}
	if after.Revision != before.Revision {
		t.Errorf("retry bumped layout revision from %d to %d", before.Revision, after.Revision)
	}
	view := result(t, c.request("v", "session.view", map[string]any{"session_id": sid}))
	if got := len(view["windows"].([]any)); got != 2 {
		t.Errorf("windows = %d, want 2", got)
	}
}

// TestIdempotencyNewSplit: a retry returns the split's blocks without
// creating more.
func TestIdempotencyNewSplit(t *testing.T) {
	f := startFixture(t)
	f.setLayout(emptyStore())
	c := f.dialControl()
	c.hello(apiRevision)
	sid, block := newKeySession(t, c)

	first := callChecked(t, c, "session.new_split", map[string]any{
		"session_id":      sid,
		"anchor_id":       block,
		"direction":       "horizontal",
		"side":            "after",
		"layout":          blockLayout(),
		"idempotency_key": "split-1",
	})
	before, err := f.desk.LayoutState()
	if err != nil {
		t.Fatal(err)
	}
	second := callChecked(t, c, "session.new_split", map[string]any{
		"session_id":      sid,
		"anchor_id":       block,
		"direction":       "horizontal",
		"side":            "after",
		"layout":          blockLayout(),
		"idempotency_key": "split-1",
	})
	after, err := f.desk.LayoutState()
	if err != nil {
		t.Fatal(err)
	}
	if after.Revision != before.Revision {
		t.Errorf("retry bumped layout revision from %d to %d", before.Revision, after.Revision)
	}
	got, want := second["block_ids"].([]any), first["block_ids"].([]any)
	if len(got) != len(want) {
		t.Fatalf("retry blocks = %v, want %v", got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Errorf("retry block %d = %v, want %v", i, got[i], want[i])
		}
	}
}

// TestIdempotencyNewBlock: a retry returns the tunnel block the first
// call made and adds no second one.
func TestIdempotencyNewBlock(t *testing.T) {
	f := startFixture(t)
	f.setLayout(emptyStore())
	c := f.dialControl()
	c.hello(apiRevision)
	sid, _ := newKeySession(t, c)

	payload := map[string]any{
		"session_id":      sid,
		"flavor":          tunnelFlavorDial,
		"options":         map[string]any{"host": "127.0.0.1", "port": 1},
		"idempotency_key": "block-1",
	}
	first := callChecked(t, c, "session.new_block", payload)
	second := callChecked(t, c, "session.new_block", payload)
	if first["block_id"] != second["block_id"] {
		t.Errorf("retry block = %v, want %v", second["block_id"], first["block_id"])
	}
	f.g.mu.Lock()
	tunnels := len(f.g.tunnels)
	f.g.mu.Unlock()
	if tunnels != 1 {
		t.Errorf("tunnels = %d, want 1", tunnels)
	}
}

// TestIdempotencyKeyPerMethod: the same key on another create method is
// a different call, as Rex keeps keys per method.
func TestIdempotencyKeyPerMethod(t *testing.T) {
	f := startFixture(t)
	f.setLayout(emptyStore())
	c := f.dialControl()
	c.hello(apiRevision)
	sid, _ := newKeySession(t, c)

	callChecked(t, c, "session.new_window", map[string]any{
		"session_id":      sid,
		"layout":          blockLayout(),
		"idempotency_key": "shared-1",
	})
	block := callChecked(t, c, "session.new_block", map[string]any{
		"session_id":      sid,
		"flavor":          tunnelFlavorDial,
		"options":         map[string]any{"host": "127.0.0.1", "port": 1},
		"idempotency_key": "shared-1",
	})
	if block["block_id"] == nil {
		t.Fatalf("new_block with a shared key did not create: %v", block)
	}
	view := result(t, c.request("v", "session.view", map[string]any{"session_id": sid}))
	if got := len(view["windows"].([]any)); got != 2 {
		t.Errorf("windows = %d, want 2", got)
	}
}

// TestIdempotencyFailureNotRemembered: a failed call leaves no entry, so
// a retry with its key runs again.
func TestIdempotencyFailureNotRemembered(t *testing.T) {
	f := startFixture(t)
	f.setLayout(emptyStore())
	c := f.dialControl()
	c.hello(apiRevision)
	sid, block := newKeySession(t, c)

	bad := failure(t, c.request("bad", "session.new_split", map[string]any{
		"session_id":      sid,
		"anchor_id":       block,
		"direction":       "sideways",
		"side":            "after",
		"layout":          blockLayout(),
		"idempotency_key": "split-retry",
	}))
	if bad["code"] != "bad_request" {
		t.Fatalf("bad split = %v, want bad_request", bad)
	}
	ok := callChecked(t, c, "session.new_split", map[string]any{
		"session_id":      sid,
		"anchor_id":       block,
		"direction":       "horizontal",
		"side":            "after",
		"layout":          blockLayout(),
		"idempotency_key": "split-retry",
	})
	if len(ok["block_ids"].([]any)) != 1 {
		t.Fatalf("retry made %v, want one block", ok["block_ids"])
	}
}

// TestIdempotencyReplayAfterClose: a replayed response is what the first
// call did, even when what it made has been closed since.
func TestIdempotencyReplayAfterClose(t *testing.T) {
	f := startFixture(t)
	f.setLayout(emptyStore())
	c := f.dialControl()
	c.hello(apiRevision)
	sid, _ := newKeySession(t, c)

	window := callChecked(t, c, "session.new_window", map[string]any{
		"session_id":      sid,
		"layout":          blockLayout(),
		"idempotency_key": "closed-1",
	})
	wid := window["window_id"].(string)
	callChecked(t, c, "session.close_window", map[string]any{"session_id": sid, "window_id": wid})

	again := callChecked(t, c, "session.new_window", map[string]any{
		"session_id":      sid,
		"layout":          blockLayout(),
		"idempotency_key": "closed-1",
	})
	if again["window_id"] != wid {
		t.Errorf("replay window = %v, want the closed %v", again["window_id"], wid)
	}
	view := result(t, c.request("v", "session.view", map[string]any{"session_id": sid}))
	if got := len(view["windows"].([]any)); got != 1 {
		t.Errorf("windows = %d, want 1 (the replay created none)", got)
	}
}

// TestIdempotencyKeyValidation: only a string of up to 128 bytes is a
// key; empty and null ask for nothing.
func TestIdempotencyKeyValidation(t *testing.T) {
	f := startFixture(t)
	f.setLayout(emptyStore())
	c := f.dialControl()
	c.hello(apiRevision)
	sid, _ := newKeySession(t, c)

	for _, tc := range []struct {
		name string
		key  any
	}{
		{"a number", 5},
		{"too long", string(make([]byte, maxIdempotencyKeyBytes+1))},
	} {
		res := failure(t, c.request(tc.name, "session.new_window", map[string]any{
			"session_id":      sid,
			"layout":          blockLayout(),
			"idempotency_key": tc.key,
		}))
		if res["code"] != "bad_request" {
			t.Errorf("%s: %v, want bad_request", tc.name, res)
		}
	}
	// Empty and null are no key: both calls create.
	for _, key := range []any{"", nil} {
		for range 2 {
			callChecked(t, c, "session.new_window", map[string]any{
				"session_id":      sid,
				"layout":          blockLayout(),
				"idempotency_key": key,
			})
		}
	}
	view := result(t, c.request("v", "session.view", map[string]any{"session_id": sid}))
	if got := len(view["windows"].([]any)); got != 5 {
		t.Errorf("windows = %d, want 5", got)
	}
}

// TestIdempotencyIgnoredElsewhere: a method that creates nothing ignores
// the member, whatever its type.
func TestIdempotencyIgnoredElsewhere(t *testing.T) {
	f := startFixture(t)
	f.setLayout(emptyStore())
	c := f.dialControl()
	c.hello(apiRevision)
	newKeySession(t, c)

	if res := result(t, c.request("list", "session.list", map[string]any{"idempotency_key": 5})); res == nil {
		t.Fatal("session.list with an ignored key answered nothing")
	}
}

// TestWelcomeIdempotencyLimit: the welcome publishes the longest key.
func TestWelcomeIdempotencyLimit(t *testing.T) {
	f := startFixture(t)
	c := f.dialControl()
	welcome := c.hello(apiRevision)
	limits := welcome["limits"].(map[string]any)
	if got := limits["max_idempotency_key_bytes"]; got != float64(maxIdempotencyKeyBytes) {
		t.Errorf("max_idempotency_key_bytes = %v, want %d", got, maxIdempotencyKeyBytes)
	}
}

// TestHelpListsIdempotencyKey: the help document describes the member on
// the create methods it works on, and on no other.
func TestHelpListsIdempotencyKey(t *testing.T) {
	doc := helpDocument(apiRevision, false)
	var methods []struct {
		Name  string `json:"name"`
		Input struct {
			Properties map[string]any `json:"properties"`
		} `json:"input_schema"`
	}
	if err := json.Unmarshal(doc["methods"], &methods); err != nil {
		t.Fatal(err)
	}
	found := map[string]bool{}
	for _, m := range methods {
		if _, ok := m.Input.Properties["idempotency_key"]; ok {
			found[m.Name] = true
		}
	}
	for name := range idempotencyMethods {
		if !found[name] {
			t.Errorf("%s has no idempotency_key in the help document", name)
		}
	}
	if found["session.set_label"] || found["session.list"] {
		t.Errorf("idempotency_key listed on a method that does not take it: %v", found)
	}
}

// TestIdempotencyCacheExpiryAndEviction: entries go after the window and
// when the cache is full.
func TestIdempotencyCacheExpiryAndEviction(t *testing.T) {
	var cache idempotencyCache
	now := time.Unix(1_000_000, 0)
	calls := 0
	run := func() (any, *apiError) { calls++; return map[string]any{"n": calls}, nil }
	key := idempotencyKey{principal: "p", method: "m", key: "k"}

	if _, aerr := cache.do(key, now, run); aerr != nil {
		t.Fatal(aerr)
	}
	if _, aerr := cache.do(key, now.Add(idempotencyTTL-time.Second), run); aerr != nil {
		t.Fatal(aerr)
	}
	if calls != 1 {
		t.Fatalf("calls = %d, want 1 while the entry lives", calls)
	}
	if _, aerr := cache.do(key, now.Add(idempotencyTTL+time.Second), run); aerr != nil {
		t.Fatal(aerr)
	}
	if calls != 2 {
		t.Fatalf("calls = %d, want 2 after the entry expired", calls)
	}

	cache = idempotencyCache{}
	for i := range idempotencyCap + 1 {
		k := idempotencyKey{principal: "p", method: "m", key: fmt.Sprintf("k%d", i)}
		if _, aerr := cache.do(k, now, run); aerr != nil {
			t.Fatal(aerr)
		}
	}
	before := calls
	oldest := idempotencyKey{principal: "p", method: "m", key: "k"}
	if _, aerr := cache.do(oldest, now, run); aerr != nil {
		t.Fatal(aerr)
	}
	if calls != before+1 {
		t.Error("the least recently used entry was not evicted")
	}
}

// TestIdempotencyCacheSingleFlight: two callers with one key run the call
// once and both get its result.
func TestIdempotencyCacheSingleFlight(t *testing.T) {
	var cache idempotencyCache
	now := time.Unix(1_000_000, 0)
	var calls atomic.Int32
	started := make(chan struct{})
	release := make(chan struct{})
	run := func() (any, *apiError) {
		if calls.Add(1) == 1 {
			close(started)
		}
		<-release
		return map[string]any{"n": 1}, nil
	}
	key := idempotencyKey{principal: "p", method: "m", key: "k"}

	var wg sync.WaitGroup
	results := make([]any, 2)
	for i := range results {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			payload, aerr := cache.do(key, now, run)
			if aerr != nil {
				t.Errorf("caller %d: %v", i, aerr)
				return
			}
			results[i] = payload
		}(i)
	}
	<-started
	close(release)
	wg.Wait()
	if calls.Load() != 1 {
		t.Fatalf("calls = %d, want 1", calls.Load())
	}
	first, _ := json.Marshal(results[0])
	second, _ := json.Marshal(results[1])
	if string(first) != string(second) {
		t.Errorf("results differ: %s and %s", first, second)
	}
}

// TestIdempotencyScope: a key belongs to a principal, not to a connection
// of it.
func TestIdempotencyScope(t *testing.T) {
	peer := func(pid int) map[string]any {
		return map[string]any{"kind": "peer", "transport": "unix", "uid": 501, "pid": pid, "display": "local"}
	}
	if idempotencyScope(peer(1)) != idempotencyScope(peer(2)) {
		t.Error("two connections of one local user have different scopes")
	}
	if idempotencyScope(peer(1)) == idempotencyScope(map[string]any{"kind": "anonymous", "remote_addr": "10.0.0.2"}) {
		t.Error("a local user and an anonymous caller share a scope")
	}
	a := map[string]any{"kind": "anonymous", "remote_addr": "10.0.0.2"}
	b := map[string]any{"kind": "anonymous", "remote_addr": "10.0.0.3"}
	if idempotencyScope(a) != idempotencyScope(b) {
		t.Error("anonymous callers should share one scope")
	}
	ts := func(node string) map[string]any {
		return map[string]any{"kind": "tailscale", "user_id": "7", "node": node, "remote_addr": "100.64.0.1"}
	}
	if idempotencyScope(ts("a")) == idempotencyScope(ts("b")) {
		t.Error("two tailnet nodes share a scope")
	}
}
