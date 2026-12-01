//go:build darwin || linux || windows

package rex

import (
	"encoding/json"
	"sync"
	"testing"
	"time"
)

// TestResizeStatsOverServer verifies that SessionInfo.Resizes counts actual
// PTY resizes over the server protocol and ignores redundant same-size and
// non-authority/unfocused client resize requests.
func TestResizeStatsOverServer(t *testing.T) {
	old := resizeSettle.set(40 * time.Millisecond)
	t.Cleanup(func() { resizeSettle.set(old) })

	var mu sync.Mutex
	var calls [][2]int
	setResized(func(cols, rows int) {
		mu.Lock()
		calls = append(calls, [2]int{cols, rows})
		mu.Unlock()
	})
	t.Cleanup(func() { setResized(nil) })
	ptyCalls := func() int {
		mu.Lock()
		defer mu.Unlock()
		return len(calls)
	}

	s, c, sid := streamServer(t, nil)
	hello := func() *Client {
		t.Helper()
		pc := pipe(s, "")
		pc.keepalive = true
		if _, err := pc.Hello(); err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { pc.Close() })
		return pc
	}
	infoOf := func() SessionInfo {
		t.Helper()
		infos, err := c.List()
		if err != nil {
			t.Fatal(err)
		}
		for _, in := range infos {
			if in.ID == sid {
				return in
			}
		}
		t.Fatalf("session %s not listed", sid)
		return SessionInfo{}
	}

	if got := infoOf().Resizes; got != 0 || ptyCalls() != 0 {
		t.Fatalf("initial resizes=%d ptyCalls=%d, want 0", got, ptyCalls())
	}

	desk, phone := hello(), hello()
	// Same-size focused attach (session starts at 80x24) does not resize the PTY.
	dc, err := desk.AttachConn(Attach{SID: sid, Cols: 80, Rows: 24, Focused: true})
	if err != nil {
		t.Fatal(err)
	}
	defer dc.Close()
	if got := infoOf().Resizes; got != 0 || ptyCalls() != 0 {
		t.Fatalf("same-size attach: resizes=%d ptyCalls=%d, want 0", got, ptyCalls())
	}

	// Authority resizes to a new size -> Resizes increments to 1.
	if err := desk.Resize(sid, 100, 30); err != nil {
		t.Fatal(err)
	}
	waitSize(t, c, sid, "100x30")
	if got := infoOf().Resizes; got != 1 || ptyCalls() != 1 {
		t.Fatalf("after first resize: resizes=%d ptyCalls=%d, want 1", got, ptyCalls())
	}

	// Redundant same-size resize from authority does not increment Resizes.
	if err := desk.Resize(sid, 100, 30); err != nil {
		t.Fatal(err)
	}
	time.Sleep(3 * resizeSettle.get())
	if got := infoOf().Resizes; got != 1 || ptyCalls() != 1 {
		t.Fatalf("after redundant resize: resizes=%d ptyCalls=%d, want 1", got, ptyCalls())
	}

	// Unfocused non-authority client attaches and sends resizes -> ignored.
	pc, err := phone.AttachConn(Attach{SID: sid, Cols: 140, Rows: 50})
	if err != nil {
		t.Fatal(err)
	}
	defer pc.Close()
	if err := phone.Resize(sid, 150, 55); err != nil {
		t.Fatal(err)
	}
	time.Sleep(3 * resizeSettle.get())
	if got := infoOf().Resizes; got != 1 || ptyCalls() != 1 {
		t.Fatalf("after non-authority resize: resizes=%d ptyCalls=%d, want 1", got, ptyCalls())
	}

	// Dragging away and back to current size before settle does not resize.
	if err := desk.Resize(sid, 120, 40); err != nil {
		t.Fatal(err)
	}
	if err := desk.Resize(sid, 100, 30); err != nil {
		t.Fatal(err)
	}
	time.Sleep(3 * resizeSettle.get())
	if got := infoOf().Resizes; got != 1 || ptyCalls() != 1 {
		t.Fatalf("after cancelled drag: resizes=%d ptyCalls=%d, want 1", got, ptyCalls())
	}

	// Second real resize from authority -> Resizes increments to 2.
	if err := desk.Resize(sid, 110, 32); err != nil {
		t.Fatal(err)
	}
	waitSize(t, c, sid, "110x32")
	if got := infoOf().Resizes; got != 2 || ptyCalls() != 2 {
		t.Fatalf("after second resize: resizes=%d ptyCalls=%d, want 2", got, ptyCalls())
	}
}

// TestResizeStatsUpgradeHandoff verifies that Resizes is preserved in
// sessionState across upgrades and defaults to 0 for older handoffs.
func TestResizeStatsUpgradeHandoff(t *testing.T) {
	oldJSON := `{"id":"s1","shell":"sh","created":"2026-11-01T00:00:00Z","pid":1,"master":-1,"cols":80,"rows":24,"output":12,"bells":0,"lastOutput":"2026-11-01T00:00:00Z","lastInput":"2026-11-01T00:00:00Z","reaped":true,"exited":true,"code":0}`
	var oldState sessionState
	if err := json.Unmarshal([]byte(oldJSON), &oldState); err != nil {
		t.Fatal(err)
	}
	resumedOld, err := resumeSession(oldState, func() {})
	if err != nil {
		t.Fatal(err)
	}
	if got := resumedOld.info().Resizes; got != 0 {
		t.Fatalf("older handoff resizes=%d, want 0", got)
	}

	oldState.Resizes = 7
	resumed, err := resumeSession(oldState, func() {})
	if err != nil {
		t.Fatal(err)
	}
	if got := resumed.info().Resizes; got != 7 {
		t.Fatalf("resumed resizes=%d, want 7", got)
	}
	if st := resumed.state(); st.Resizes != 7 {
		t.Fatalf("state resizes=%d, want 7", st.Resizes)
	}
}
