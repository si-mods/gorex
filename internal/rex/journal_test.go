//go:build darwin || linux

package rex

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"syscall"
	"testing"
	"time"

	"gorex/internal/layout"
)

// testLayout is a layout of one workspace, its tab split by panes.
func testLayout(panes ...*layout.Node) json.RawMessage {
	root := panes[0]
	if len(panes) > 1 {
		root = &layout.Node{A: panes[0], B: panes[1], Vertical: true, Ratio: 0.5}
	}
	w := layout.Workspace{
		ID: "w1", Name: "icy-ridge",
		Layout: layout.Layout{Tabs: []layout.Tab{{Root: root}}},
	}
	b, _ := json.Marshal(layout.Store{Version: layout.Version, Sessions: []layout.Workspace{w}, Windows: []string{w.ID}})
	return b
}

// connectTest connects to a server of a directory of its own, and ends it
// when the test does.
func connectTest(t *testing.T) (*Client, Hello) {
	t.Helper()
	c, err := Connect()
	if err != nil {
		t.Fatal(err)
	}
	h, err := c.Hello()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		c.Shutdown()
		c.Close()
		waitStopped(t)
	})
	return c, h
}

// journalStopped tells whether the run before this one stopped cleanly: the
// last entry it left is a stop, not a layout it kept or a start.
func journalStopped(entries []journalEntry) bool {
	if len(entries) == 0 {
		return false
	}
	return entries[len(entries)-1].Event == eventStop
}

// waitListed polls the sessions of c, as a client does, until it lists
// every one of ids, which a server restores once it listens, and returns
// the list; it fails after a few seconds.
func waitListed(t *testing.T, c *Client, ids ...string) []SessionInfo {
	t.Helper()
	for deadline := time.Now().Add(10 * time.Second); ; time.Sleep(20 * time.Millisecond) {
		infos, err := c.List()
		if err != nil {
			t.Fatal(err)
		}
		listed := map[string]bool{}
		for _, in := range infos {
			listed[in.ID] = true
		}
		all := true
		for _, id := range ids {
			all = all && listed[id]
		}
		if all {
			return infos
		}
		if time.Now().After(deadline) {
			t.Fatalf("sessions %v not all back: %+v", ids, infos)
		}
	}
}

// waitStopped waits for the server to stop: its socket goes as it stops
// listening, and the lock of its directory once it is done, its stop
// recorded and its sessions ended.
func waitStopped(t *testing.T) {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for ; time.Now().Before(deadline); time.Sleep(10 * time.Millisecond) {
		c, err := ConnectExisting()
		if err != nil {
			break
		}
		c.Close()
	}
	for ; time.Now().Before(deadline); time.Sleep(10 * time.Millisecond) {
		f, err := os.OpenFile(filepath.Join(Dir(), "server.lock"), os.O_CREATE|os.O_RDWR, 0o600)
		if err != nil {
			t.Fatal(err)
		}
		err = lockFile(f)
		f.Close()
		if err == nil {
			return
		}
	}
	t.Fatal("the server answers still, or holds its lock")
}

// TestJournalKeepsLayouts checks that every layout the app sends is in the
// journal, the newest last, after the layout.json it also keeps.
func TestJournalKeepsLayouts(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("GOREX_DIR", dir)
	c, _ := connectTest(t)
	first := testLayout(&layout.Node{SID: "one", Dir: "/tmp"})
	second := testLayout(&layout.Node{SID: "two", Dir: dir})
	for _, l := range []json.RawMessage{first, second} {
		if err := c.SetLayout(l); err != nil {
			t.Fatal(err)
		}
	}
	entries := readJournal()
	if len(entries) == 0 || entries[0].Event != eventStart {
		t.Fatalf("the journal starts with %+v", entries)
	}
	if got := lastLayout(entries); string(got) != string(second) {
		t.Errorf("the last layout is %s, not %s", got, second)
	}
	if b, err := os.ReadFile(journalPath()); err != nil || len(b) == 0 {
		t.Fatalf("the journal on disk: %v", err)
	}
	if raw, err := c.Layout(); err != nil || string(raw) != string(second) {
		t.Errorf("the server keeps %s, %v", raw, err)
	}
}

// TestCrashRestoresSessions kills a server the way a crash does: the server
// that starts in its place starts the sessions of the last layout again, at
// the directories of their panes, with their ids, so that the windows find
// them where they were.
func TestCrashRestoresSessions(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("GOREX_DIR", dir)
	c, h := connectTest(t)
	one, err := c.Create(CreateOptions{Command: []string{"/bin/sh"}, Dir: "/tmp", Cols: 100, Rows: 30})
	if err != nil {
		t.Fatal(err)
	}
	two, err := c.Create(CreateOptions{Command: []string{"/bin/sh"}, Dir: dir, Cols: 80, Rows: 24})
	if err != nil {
		t.Fatal(err)
	}
	l := testLayout(
		&layout.Node{SID: one.ID, Dir: "/tmp", Cols: 100, Rows: 30},
		&layout.Node{SID: two.ID, Dir: dir, Cols: 80, Rows: 24},
	)
	if err := c.SetLayout(l); err != nil {
		t.Fatal(err)
	}
	c.Close()
	if err := syscall.Kill(h.PID, syscall.SIGKILL); err != nil {
		t.Fatal(err)
	}
	waitStopped(t)
	if journalStopped(readJournal()) {
		t.Fatal("the run that was killed left a stop record")
	}

	next, err := Connect()
	if err != nil {
		t.Fatal(err)
	}
	defer func() {
		next.Shutdown()
		next.Close()
	}()
	// The server starts them once it listens, as a client sees them come.
	infos := waitListed(t, next, one.ID, two.ID)
	got := map[string]SessionInfo{}
	for _, in := range infos {
		got[in.ID] = in
	}
	for _, want := range []struct {
		id  string
		dir string
	}{{one.ID, "/tmp"}, {two.ID, dir}} {
		in, ok := got[want.id]
		if !ok {
			t.Fatalf("session %s is not back: %+v", want.id, infos)
		}
		if in.Exited {
			t.Errorf("session %s came back exited", want.id)
		}
		// The directory of a process is the one it resolved to.
		got, _ := filepath.EvalSymlinks(in.Dir)
		wantDir, _ := filepath.EvalSymlinks(want.dir)
		if got != wantDir {
			t.Errorf("session %s is in %q, not %q", want.id, in.Dir, want.dir)
		}
	}
	if raw, err := next.Layout(); err != nil || string(raw) != string(l) {
		t.Errorf("the layout is %s, %v; not %s", raw, err, l)
	}
	// A session of the layout starts at its pane's size.
	for _, in := range infos {
		if in.ID == one.ID && (in.Cols != 100 || in.Rows != 30) {
			t.Errorf("session %s came back at %dx%d", in.ID, in.Cols, in.Rows)
		}
	}
}

// TestCleanStopStartsPanesAgain checks that a server that was told to stop
// leaves a record of it, its sessions ending with the run, as it said, and
// that the server after it gives the layout's panes, which it kept, new
// shells once it listens (restoreLost).
func TestCleanStopStartsPanesAgain(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("GOREX_DIR", dir)
	c, _ := connectTest(t)
	one, err := c.Create(CreateOptions{Command: []string{"/bin/sh"}, Dir: dir, Cols: 80, Rows: 24})
	if err != nil {
		t.Fatal(err)
	}
	l := testLayout(&layout.Node{SID: one.ID, Dir: dir, Cols: 80, Rows: 24})
	if err := c.SetLayout(l); err != nil {
		t.Fatal(err)
	}
	if err := c.Shutdown(); err != nil {
		t.Fatal(err)
	}
	waitStopped(t)
	entries := readJournal()
	if !journalStopped(entries) {
		t.Fatalf("no stop record in the journal: %+v", entries)
	}
	stop := entries[len(entries)-1]
	if stop.Reason != "request" || len(stop.Sessions) != 1 || stop.Sessions[0].ID != one.ID || stop.Sessions[0].Dir != dir {
		t.Errorf("the stop record is %+v", stop)
	}

	next, err := Connect()
	if err != nil {
		t.Fatal(err)
	}
	defer func() {
		next.Shutdown()
		next.Close()
	}()
	waitInfo(t, next, one.ID, "the pane's session again", func(in SessionInfo) bool { return !in.Exited })
}

// TestLayoutFromJournal checks that the journal of a run whose layout.json is
// gone still gives the server the layout it kept last.
func TestLayoutFromJournal(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("GOREX_DIR", dir)
	l := testLayout(&layout.Node{SID: "gone", Dir: dir})
	j := openJournal()
	j.started()
	j.layout(4, l)
	j.stopped("request", nil)
	j.close()

	c, err := Connect()
	if err != nil {
		t.Fatal(err)
	}
	defer func() {
		c.Shutdown()
		c.Close()
	}()
	if raw, err := c.Layout(); err != nil || string(raw) != string(l) {
		t.Fatalf("the layout is %s, %v; not %s", raw, err, l)
	}
}

// TestCompactJournal checks that a journal past its limit keeps its last
// entries, which say how the runs ended.
func TestCompactJournal(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("GOREX_DIR", dir)
	j := openJournal()
	last := ""
	for i := range journalKeep + 100 {
		b, _ := json.Marshal(map[string]int{"rev": i})
		last = string(b)
		j.layout(uint64(i), b)
	}
	j.stopped("request", nil)
	j.close()
	compactJournal(journalPath())
	entries := readJournal()
	if len(entries) > journalKeep || len(entries) == 0 {
		t.Fatalf("the journal kept %d entries", len(entries))
	}
	// What the last run left says how it ended, and keeps its last layout.
	if !journalStopped(entries) {
		t.Errorf("the compacted journal does not say how the run ended: %+v", entries)
	}
	if got := lastLayout(entries); string(got) != last {
		t.Errorf("the last layout is %s, not %s", got, last)
	}
	if st, err := os.Stat(journalPath()); err != nil || st.Size() == 0 {
		t.Fatalf("the compacted journal: %v", err)
	}
}

// TestJournalUpgradeFailed checks that a run whose upgrade failed records
// again: its stop record says the upgrade, and the layouts it keeps after
// come after the start it records once it goes on.
func TestJournalUpgradeFailed(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("GOREX_DIR", dir)
	j := openJournal()
	j.started()
	j.layout(1, testLayout(&layout.Node{SID: "one", Dir: dir}))
	// As stopForUpgrade and goOn do: the run stops for an upgrade, which
	// fails, and the run goes on.
	j.stopped("upgrade", nil)
	j.close()
	j.reopen()
	j.started()
	after := testLayout(&layout.Node{SID: "two", Dir: dir})
	j.layout(2, after)
	j.close()
	entries := readJournal()
	if len(entries) == 0 || journalStopped(entries) {
		t.Fatalf("the journal still says the run stopped: %+v", entries)
	}
	last := entries[len(entries)-1]
	if last.Event != eventLayout || last.Rev != 2 {
		t.Fatalf("the layout kept after the failed upgrade is not the journal's last entry: %+v", entries)
	}
	if got := lastLayout(entries); string(got) != string(after) {
		t.Errorf("the last layout is %s, not %s", got, after)
	}
}

// TestJournalChangedLayoutsOnly checks that a layout sent again is not
// journaled again: a run keeps each layout once.
func TestJournalChangedLayoutsOnly(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("GOREX_DIR", dir)
	c, _ := connectTest(t)
	l := testLayout(&layout.Node{SID: "one", Dir: dir})
	for range 3 {
		if err := c.SetLayout(l); err != nil {
			t.Fatal(err)
		}
	}
	n := 0
	for _, e := range readJournal() {
		if e.Event == eventLayout {
			n++
		}
	}
	if n != 1 {
		t.Errorf("the journal kept the same layout %d times", n)
	}
}

// TestJournalTornLine checks that a line a run cut short does not take the
// entry after it with it.
func TestJournalTornLine(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("GOREX_DIR", dir)
	torn := `{"at":"2026-10-29T00:00:00Z","event":"layout","layout":{"version":2`
	if err := os.WriteFile(journalPath(), []byte(torn), 0o600); err != nil {
		t.Fatal(err)
	}
	j := openJournal()
	j.started()
	j.close()
	entries := readJournal()
	if len(entries) != 1 || entries[0].Event != eventStart {
		t.Fatalf("the journal holds %+v", entries)
	}
}

// TestJournalOwners checks that the journal remembers which client created a
// session, the newest record of one last.
func TestJournalOwners(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("GOREX_DIR", dir)
	j := openJournal()
	j.session("a", "pc-one", "zsh", "/tmp", nil)
	j.session("b", "", "zsh", dir, nil)
	j.session("a", "pc-two", "zsh", "/tmp", nil)
	j.session("c", "pc-one", "zsh", dir, nil)
	j.close()
	owners := journalOwners(readJournal())
	if owners["a"] != "pc-two" || owners["b"] != "" || owners["c"] != "pc-one" || len(owners) != 3 {
		t.Fatalf("the owners are %+v", owners)
	}
}

// TestServeListensBeforeRestores checks that a server whose layout names
// sessions the run before lost answers at once, however slow their shells
// are to start, as a console's on Windows: it starts them in the
// background, and an attach to one waits for its own.
func TestServeListensBeforeRestores(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("GOREX_DIR", dir)
	var panes []*layout.Node
	for i := range 12 {
		panes = append(panes, &layout.Node{SID: fmt.Sprintf("lost%02d", i), Dir: dir})
	}
	store := layout.Store{Version: 2, Sessions: []layout.Workspace{{ID: "w1", Name: "w"}}, Windows: []string{"w1"}}
	for _, n := range panes {
		store.Sessions[0].Tabs = append(store.Sessions[0].Tabs, layout.Tab{ID: n.SID, Root: n})
	}
	// The window shows the last tab, whose session starts first.
	store.Sessions[0].Active = len(panes) - 1
	b, _ := json.Marshal(store)
	if err := os.WriteFile(filepath.Join(dir, "layout.json"), b, 0o600); err != nil {
		t.Fatal(err)
	}
	restoreHook = func() { time.Sleep(200 * time.Millisecond) }
	t.Cleanup(func() { restoreHook = nil })

	// The server runs in this process, so the hook is this process's.
	start := time.Now()
	done := make(chan struct{})
	go func() {
		defer close(done)
		Serve()
	}()
	c, err := dialUntil(time.Now().Add(5 * time.Second))
	if err != nil {
		t.Fatal(err)
	}
	client := newClient(c, dialSocket)
	defer func() {
		client.Shutdown()
		client.Close()
		<-done
	}()
	if _, err := client.Layout(); err != nil {
		t.Fatal(err)
	}
	// Long before the restores, of 2.4 s, end.
	if d := time.Since(start); d > time.Second {
		t.Errorf("the server answered %v after it started", d)
	}
	if infos, _ := client.List(); len(infos) == len(panes) {
		t.Error("every session ran before the server answered")
	}
	// An attach to the first tab's, restored last, waits for it, and gets it.
	s := client.Stream(panes[0].SID, 80, 24)
	defer s.Close()
	if err := s.Resize(80, 24); err != nil {
		t.Fatalf("attaching to a session restored late: %v", err)
	}
	waitInfo(t, client, panes[0].SID, "the session restored last", func(SessionInfo) bool { return true })
	for deadline := time.Now().Add(10 * time.Second); ; time.Sleep(50 * time.Millisecond) {
		infos, _ := client.List()
		if len(infos) == len(panes) {
			if infos[0].ID != panes[len(panes)-1].SID {
				t.Errorf("the first restored is %s, not the active tab's", infos[0].ID)
			}
			break
		} else if time.Now().After(deadline) {
			t.Fatalf("%d sessions restored, not %d", len(infos), len(panes))
		}
	}
}

// TestJournalEndsTheRun checks that a run's stop is its last entry: what
// comes after it — a layout, a session — is not kept, so that the run is not
// read as one that did not stop.
func TestJournalEndsTheRun(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("GOREX_DIR", dir)
	j := openJournal()
	j.layout(1, testLayout(&layout.Node{SID: "a", Dir: dir}))
	j.stopped("request", nil)
	j.layout(2, testLayout(&layout.Node{SID: "b", Dir: dir}))
	j.session("c", "", "zsh", dir, nil)
	j.close()
	entries := readJournal()
	if len(entries) != 2 || entries[1].Event != eventStop {
		t.Fatalf("the journal holds %+v", entries)
	}
	if !journalStopped(entries) {
		t.Error("the run's stop is not its last entry")
	}
}

// TestRestartRestoresSessions checks that a server restarted — stopped so
// that a new one takes its place — starts the sessions of its layout again,
// as one that crashed does, and that one quit ends them.
func TestRestartRestoresSessions(t *testing.T) {
	for _, tc := range []struct {
		name    string
		restart bool
		reason  string
	}{
		{name: "restart", restart: true, reason: stopRestart},
		{name: "quit", restart: false, reason: stopRequest},
	} {
		t.Run(tc.name, func(t *testing.T) {
			dir := t.TempDir()
			t.Setenv("GOREX_DIR", dir)
			c, err := Connect()
			if err != nil {
				t.Fatal(err)
			}
			h, err := c.Hello()
			if err != nil {
				t.Fatal(err)
			}
			one, err := c.Create(CreateOptions{Command: []string{"/bin/sh"}, Dir: dir, Cols: 80, Rows: 24})
			if err != nil {
				t.Fatal(err)
			}
			if err := c.SetLayout(testLayout(&layout.Node{SID: one.ID, Dir: dir, Cols: 80, Rows: 24})); err != nil {
				t.Fatal(err)
			}
			var next *Client
			if tc.restart {
				next, err = c.Restart(h.PID)
			} else {
				err = c.Shutdown()
				c.Close()
				waitStopped(t)
				if err == nil {
					next, err = Connect()
				}
			}
			if err != nil {
				t.Fatal(err)
			}
			defer func() {
				next.Shutdown()
				next.Close()
			}()
			entries := readJournal()
			var stop journalEntry
			for _, e := range entries {
				if e.Event == eventStop {
					stop = e
				}
			}
			if stop.Event != eventStop || stop.Reason != tc.reason {
				t.Fatalf("the stop record is %+v", stop)
			}
			// Either way the pane's session comes back: a restart's before
			// the server answers, a quit's as a new shell once it listens.
			waitInfo(t, next, one.ID, "the pane's session after "+tc.name, func(SessionInfo) bool { return true })
		})
	}
}

// TestStopToRestartRecordsRestart checks that StopToRestart stops the server
// as one a new server replaces: the journal records a stop for a restart,
// and the server after it starts the sessions of the layout again.
func TestStopToRestartRecordsRestart(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("GOREX_DIR", dir)
	c, err := Connect()
	if err != nil {
		t.Fatal(err)
	}
	one, err := c.Create(CreateOptions{Command: []string{"/bin/sh"}, Dir: dir, Cols: 80, Rows: 24})
	if err != nil {
		t.Fatal(err)
	}
	if err := c.SetLayout(testLayout(&layout.Node{SID: one.ID, Dir: dir, Cols: 80, Rows: 24})); err != nil {
		t.Fatal(err)
	}
	if err := c.StopToRestart(); err != nil {
		t.Fatal(err)
	}
	c.Close()
	waitStopped(t)
	entries := readJournal()
	stop := entries[len(entries)-1]
	if stop.Event != eventStop || stop.Reason != stopRestart {
		t.Fatalf("the stop record is %+v", stop)
	}
	next, err := Connect()
	if err != nil {
		t.Fatal(err)
	}
	defer func() {
		next.Shutdown()
		next.Close()
	}()
	infos := waitListed(t, next, one.ID)
	if len(infos) != 1 || infos[0].ID != one.ID || infos[0].Exited {
		t.Fatalf("the server after it has %+v", infos)
	}
}

// TestCrashRestoresSessionLabels checks that session labels set on creation
// and updated via SetLabels survive a SIGKILL crash via layout.jsonl
// (docs/invariants.md #2).
func TestCrashRestoresSessionLabels(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("GOREX_DIR", dir)
	c, h := connectTest(t)
	one, err := c.Create(CreateOptions{
		Command: []string{"/bin/sh"}, Dir: "/tmp", Cols: 80, Rows: 24,
		Labels: map[string]string{"owner": "ci", "drop": "soon"},
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := c.SetLabels(one.ID, map[string]string{"drop": "", "stage": "verify"}); err != nil {
		t.Fatal(err)
	}
	l := testLayout(&layout.Node{SID: one.ID, Dir: "/tmp", Cols: 80, Rows: 24})
	if err := c.SetLayout(l); err != nil {
		t.Fatal(err)
	}
	c.Close()
	if err := syscall.Kill(h.PID, syscall.SIGKILL); err != nil {
		t.Fatal(err)
	}
	waitStopped(t)

	next, err := Connect()
	if err != nil {
		t.Fatal(err)
	}
	defer func() {
		next.Shutdown()
		next.Close()
	}()
	infos := waitListed(t, next, one.ID)
	if len(infos) != 1 {
		t.Fatalf("restored sessions = %+v", infos)
	}
	got := infos[0].Labels
	if got["owner"] != "ci" || got["stage"] != "verify" || len(got) != 2 {
		t.Fatalf("restored labels = %+v, want owner=ci stage=verify", got)
	}
}
